package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 压缩包的索引缓存。一个包在一次浏览里会被解析好几次：网格加载一次，查看器
// 步进一次，跨包预取查询又一次；每次都重新打开容器、重新读中央目录或扫文件
// 头。RAR 尤其贵——rardecode 没有索引，每次都要从头扫完全部文件头。
//
// 缓存按「容器路径 + 修改时间 + 大小」做键：包被替换或重新压缩时 mtime 变，
// 旧条目自然失效，不需要显式失效逻辑。条目本身只是一份 archiveEntry 切片，
// 一万个文件约 1 MB，八个包也就几 MB。

const archiveIndexCacheMax = 8

type archiveIndexKey struct {
	container string // 小写，便于比较
	mtime     int64
	size      int64
}

type archiveIndexEntry struct {
	entries []archiveEntry
	at      int64
}

var archiveIndexCache = struct {
	mu    sync.Mutex
	items map[archiveIndexKey]*archiveIndexEntry
}{items: map[archiveIndexKey]*archiveIndexEntry{}}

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

// archiveList returns the container's index, reading it once and reusing it
// until the file changes. The returned slice is shared: callers must not
// modify it.
func archiveList(container string) ([]archiveEntry, error) {
	key, ok := archiveIndexKeyFor(container)
	if ok {
		archiveIndexCache.mu.Lock()
		if e := archiveIndexCache.items[key]; e != nil {
			e.at = time.Now().UnixNano()
			entries := e.entries
			archiveIndexCache.mu.Unlock()
			return entries, nil
		}
		archiveIndexCache.mu.Unlock()
	}

	// The read happens outside the lock: two goroutines racing on the same
	// new container may both parse it, which is cheaper than serializing every
	// open behind one mutex.
	rd, err := archiveOpenFn(container)
	if err != nil {
		return nil, err
	}
	defer rd.close()
	entries, err := rd.list()
	if err != nil {
		return nil, err
	}
	if !ok {
		// Not stat-able: the listing is still valid for this call, but there
		// is nothing stable to key it by.
		return entries, nil
	}
	archiveIndexCache.mu.Lock()
	archiveIndexCache.items[key] = &archiveIndexEntry{entries: entries, at: time.Now().UnixNano()}
	if len(archiveIndexCache.items) > archiveIndexCacheMax {
		archiveIndexEvictLocked()
	}
	archiveIndexCache.mu.Unlock()
	return entries, nil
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
	key, ok := archiveIndexKeyFor(container)
	archiveIndexCache.mu.Lock()
	defer archiveIndexCache.mu.Unlock()
	if ok {
		delete(archiveIndexCache.items, key)
		return
	}
	lower := strings.ToLower(filepath.Clean(container))
	for k := range archiveIndexCache.items {
		if k.container == lower {
			delete(archiveIndexCache.items, k)
		}
	}
}

// forgetAllArchiveIndexes empties the cache. Tests use it to keep one case's
// containers from answering another's.
func forgetAllArchiveIndexes() {
	archiveIndexCache.mu.Lock()
	archiveIndexCache.items = map[archiveIndexKey]*archiveIndexEntry{}
	archiveIndexCache.mu.Unlock()
}
