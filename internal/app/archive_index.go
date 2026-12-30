package app

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 压缩包的索引缓存。一个包在一次浏览里会被解析好几次：网格加载一次，查看器
// 步进一次，跨包预取查询又一次；每次都重新打开容器、重新读中央目录或扫文件
// 头。RAR 尤其贵——rardecode 没有索引，每次都要从头扫完全部文件头。
//
// 缓存分三层：
//   - 内存 LRU：按「容器路径 + 修改时间 + 大小」做键，保存条目切片和预建的
//     目录树，浏览时不再扫描全量条目。
//   - 磁盘缓存：同样的键再加上密码列表指纹，统一数据目录里的 archive-index/
//     子目录保存 gob 文件，重启后仍然命中；版本不符或损坏的文件会自愈重建。
//   - singleflight：同一容器同时被多个协程请求时只解析一次，其余等待结果。

const archiveIndexCacheMax = 8

type archiveIndexKey struct {
	container string // 小写，便于比较
	mtime     int64
	size      int64
}

// archiveTreeDir is the prebuilt directory tree for one archive. files keeps
// non-directory entries in archive order; folders lists direct child
// directories in first-seen order. Walking a subtree only touches its own
// branch instead of scanning every entry in the container.
type archiveTreeDir struct {
	folders []string
	files   []archiveEntry
}

type archiveTree struct {
	dirs map[string]*archiveTreeDir
}

func newArchiveTree(entries []archiveEntry) *archiveTree {
	t := &archiveTree{dirs: map[string]*archiveTreeDir{"": {}}}
	for _, e := range entries {
		if e.Name == "" {
			continue
		}
		if e.IsDir {
			t.ensureDir(pathCleanArchive(e.Name))
			continue
		}
		parent := path.Dir(e.Name)
		if parent == "." {
			parent = ""
		}
		d := t.ensureDir(parent)
		d.files = append(d.files, e)
	}
	return t
}

func (t *archiveTree) ensureDir(full string) *archiveTreeDir {
	full = pathCleanArchive(full)
	if full == "" || full == "/" {
		return t.dirs[""]
	}
	if d, ok := t.dirs[full]; ok {
		return d
	}
	parent := path.Dir(full)
	if parent == "." || parent == "/" {
		parent = ""
	}
	pd := t.ensureDir(parent)
	d := &archiveTreeDir{}
	t.dirs[full] = d
	pd.folders = append(pd.folders, full)
	return d
}

func (t *archiveTree) dir(name string) *archiveTreeDir {
	if t == nil {
		return nil
	}
	return t.dirs[pathCleanArchive(name)]
}

// walkFiles visits every non-directory entry below dir. Returning false stops
// the walk immediately.
func (t *archiveTree) walkFiles(dir string, fn func(archiveEntry) bool) {
	if t == nil {
		return
	}
	d := t.dir(dir)
	if d == nil {
		return
	}
	var walk func(*archiveTreeDir) bool
	walk = func(cur *archiveTreeDir) bool {
		for _, e := range cur.files {
			if !fn(e) {
				return false
			}
		}
		for _, folder := range cur.folders {
			child := t.dirs[folder]
			if child == nil {
				continue
			}
			if !walk(child) {
				return false
			}
		}
		return true
	}
	walk(d)
}

type archiveIndexEntry struct {
	entries []archiveEntry
	tree    *archiveTree
	id      string
	at      int64
}

func newArchiveIndexEntry(entries []archiveEntry, id string) *archiveIndexEntry {
	return &archiveIndexEntry{
		entries: entries,
		tree:    newArchiveTree(entries),
		id:      id,
		at:      time.Now().UnixNano(),
	}
}

type archiveIndexCall struct {
	done  chan struct{}
	entry *archiveIndexEntry
	err   error
}

var archiveIndexCache = struct {
	mu    sync.Mutex
	items map[archiveIndexKey]*archiveIndexEntry
}{items: map[archiveIndexKey]*archiveIndexEntry{}}

var archiveIndexFlights = struct {
	mu sync.Mutex
	m  map[string]*archiveIndexCall
}{m: map[string]*archiveIndexCall{}}

// archiveIndexKeyFor stats the container and builds the cache key. A container
// that cannot be stat'ed has no cache: the open below will report the real
// error.
func archiveIndexKeyFor(container string) (archiveIndexKey, bool) {
	st, err := os.Stat(container)
	if err != nil {
		return archiveIndexKey{}, false
	}
	return archiveIndexKey{
		container: strings.ToLower(filepath.Clean(container)),
		mtime:     st.ModTime().UnixNano(),
		size:      st.Size(),
	}, true
}

func archiveIndexStore(key archiveIndexKey, e *archiveIndexEntry) {
	archiveIndexCache.mu.Lock()
	archiveIndexCache.items[key] = e
	if len(archiveIndexCache.items) > archiveIndexCacheMax {
		archiveIndexEvictLocked()
	}
	archiveIndexCache.mu.Unlock()
}

func archiveIndexLookup(key archiveIndexKey) *archiveIndexEntry {
	archiveIndexCache.mu.Lock()
	defer archiveIndexCache.mu.Unlock()
	e := archiveIndexCache.items[key]
	if e != nil {
		e.at = time.Now().UnixNano()
	}
	return e
}

// archiveList returns the container's index, reading it once and reusing it
// until the file changes. The returned slice is shared: callers must not
// modify it.
func archiveList(container string) ([]archiveEntry, error) {
	e, err := archiveIndexFor(container)
	if err != nil {
		return nil, err
	}
	return e.entries, nil
}

// archiveIndexFor returns the cached index entry including its prebuilt tree.
func archiveIndexFor(container string) (*archiveIndexEntry, error) {
	key, id, ok := archiveCacheIdentity(container)
	if !ok {
		e, err := readArchiveIndex(container, archiveIndexKey{}, "", false)
		return e, err
	}
	if e := archiveIndexLookup(key); e != nil {
		archiveStatsAdd(&archiveStats.listCacheHits, 1)
		return e, nil
	}

	// Singleflight per cache identity. A waiter uses the result from the
	// goroutine that actually parsed or loaded the container.
	archiveIndexFlights.mu.Lock()
	if c := archiveIndexFlights.m[id]; c != nil {
		archiveIndexFlights.mu.Unlock()
		archiveStatsAdd(&archiveStats.listFlightWaits, 1)
		<-c.done
		return c.entry, c.err
	}
	call := &archiveIndexCall{done: make(chan struct{})}
	archiveIndexFlights.m[id] = call
	archiveIndexFlights.mu.Unlock()

	e, err := readArchiveIndex(container, key, id, true)

	archiveIndexFlights.mu.Lock()
	call.entry, call.err = e, err
	delete(archiveIndexFlights.m, id)
	close(call.done)
	archiveIndexFlights.mu.Unlock()
	return e, err
}

// readArchiveIndex loads an index from memory/disk or parses the container.
// cacheable is false for paths that cannot be stat'ed (including test stubs):
// the listing is still returned for this call but not stored.
func readArchiveIndex(container string, key archiveIndexKey, id string, cacheable bool) (*archiveIndexEntry, error) {
	if cacheable {
		if e := archiveIndexLookup(key); e != nil {
			archiveStatsAdd(&archiveStats.listCacheHits, 1)
			return e, nil
		}
		if entries, ok := loadArchiveDiskIndex(id, key); ok {
			e := newArchiveIndexEntry(entries, id)
			archiveIndexStore(key, e)
			archiveTracef("hit disk index %s (%d entries)", container, len(entries))
			return e, nil
		}
	}

	started := time.Now()
	rd, release, err := acquireArchiveReader(container)
	if err != nil {
		return nil, err
	}
	entries, err := rd.list()
	release()
	if err != nil {
		return nil, err
	}
	archiveStatsAdd(&archiveStats.listsParsed, 1)
	e := newArchiveIndexEntry(entries, id)
	if cacheable {
		archiveIndexStore(key, e)
		saveArchiveDiskIndex(id, key, entries)
		archiveTracef("parsed index %s (%d entries) in %dms", container, len(entries), time.Since(started).Milliseconds())
	}
	return e, nil
}

// archiveIndexEvictLocked drops the least recently used container. The cache
// holds at most archiveIndexCacheMax + 1 entries between calls, which is close
// enough that a precise LRU is not worth the bookkeeping.
func archiveIndexEvictLocked() {
	var oldestKey archiveIndexKey
	var oldestAt int64 = 1<<63 - 1
	for key, e := range archiveIndexCache.items {
		if e.at < oldestAt {
			oldestAt, oldestKey = e.at, key
		}
	}
	if oldestKey.container != "" {
		delete(archiveIndexCache.items, oldestKey)
	}
}

// forgetArchiveIndex drops one container's cached index, for the tests and for
// a forced reload after an error.
func forgetArchiveIndex(container string) {
	key, id, ok := archiveCacheIdentity(container)
	if ok && id != "" && archiveIndexDir != "" {
		_ = os.Remove(archiveDiskPath("idx-", id))
	}
	archiveIndexCache.mu.Lock()
	defer archiveIndexCache.mu.Unlock()
	if ok {
		delete(archiveIndexCache.items, key)
		return
	}
	// The file may have disappeared or the stat failed: drop every in-memory
	// cache entry whose container matches the requested path.
	lower := strings.ToLower(filepath.Clean(container))
	for k := range archiveIndexCache.items {
		if k.container == lower {
			delete(archiveIndexCache.items, k)
		}
	}
}

// forgetAllArchiveIndexes empties the in-memory caches and closes pooled
// readers. Tests use it to keep one case's containers from answering another's.
// Persistent disk files are left alone (they are keyed and reloaded on demand).
func forgetAllArchiveIndexes() {
	archiveIndexCache.mu.Lock()
	archiveIndexCache.items = map[archiveIndexKey]*archiveIndexEntry{}
	archiveIndexCache.mu.Unlock()
	resetArchiveDimsMemory()
	closeArchivePool()
}
