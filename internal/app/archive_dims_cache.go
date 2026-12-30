package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 压缩包元数据的持久化缓存。索引（条目列表）和图片尺寸分两个文件保存，
// 与缩略图缓存一起放在统一缓存目录下的 archive-index/ 子目录里。
//
// 文件名本身由「容器路径 + mtime + size + 密码列表指纹」哈希得到：压缩包
// 或密码配置一变，旧文件自然不会再命中，也不需要扫描目录做失效判断。
// 缓存版本写进文件头，格式升级或文件损坏时直接重建。

const (
	archiveIndexCacheVersion = 1
	archiveDiskMaxFiles      = 64
	archiveDiskMaxFileBytes  = 8 << 20
)

var archiveIndexDir string

// archiveDimSaveDelay 是尺寸缓存落盘的合并窗口。一张图片解码完成后立即
// 写整个映射太频繁，延迟一小段时间把同批尺寸一次性写入。
var archiveDimSaveDelay = 1500 * time.Millisecond

func archivePasswordFingerprint() string {
	pws := archivePasswords()
	h := sha256.New()
	for _, pw := range pws {
		h.Write([]byte(pw))
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:8])
}

// archiveCacheIdentity returns the stat-based cache key plus the opaque
// filename hash that also covers the configured password list.
func archiveCacheIdentity(container string) (key archiveIndexKey, id string, ok bool) {
	key, ok = archiveIndexKeyFor(container)
	if !ok {
		return archiveIndexKey{}, "", false
	}
	h := sha256.New()
	h.Write([]byte(key.container))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(key.mtime, 10)))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(key.size, 10)))
	h.Write([]byte{0})
	h.Write([]byte(archivePasswordFingerprint()))
	sum := h.Sum(nil)
	return key, hex.EncodeToString(sum[:16]), true
}

func archiveIndexDiskEnabled() bool {
	return archiveIndexDir != "" && !archiveOpenStubbed()
}

func archiveDiskPath(prefix, id string) string {
	return filepath.Join(archiveIndexDir, prefix+id+".gob")
}

func trimArchiveDiskDir(prefix string, max int) {
	entries, err := os.ReadDir(archiveIndexDir)
	if err != nil {
		return
	}
	type fileInfo struct {
		path string
		mod  time.Time
	}
	var files []fileInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) || !strings.HasSuffix(e.Name(), ".gob") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{filepath.Join(archiveIndexDir, e.Name()), info.ModTime()})
	}
	if len(files) <= max {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files[:len(files)-max] {
		_ = os.Remove(f.path)
	}
}

func writeArchiveCacheFile(path string, data []byte) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".flowvision-cache-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return
	}
	_ = os.Remove(path)
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
	}
}

// ---------------------------------------------------------------- index file

type archiveDiskIndex struct {
	Version      int
	Container    string
	Mtime        int64
	Size         int64
	PasswordHash string
	Entries      []archiveEntry
}

func loadArchiveDiskIndex(id string, key archiveIndexKey) ([]archiveEntry, bool) {
	if !archiveIndexDiskEnabled() {
		return nil, false
	}
	data, err := os.ReadFile(archiveDiskPath("idx-", id))
	if err != nil {
		return nil, false
	}
	var disk archiveDiskIndex
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&disk); err != nil {
		_ = os.Remove(archiveDiskPath("idx-", id))
		return nil, false
	}
	if disk.Version != archiveIndexCacheVersion || disk.Container != key.container ||
		disk.Mtime != key.mtime || disk.Size != key.size ||
		disk.PasswordHash != archivePasswordFingerprint() || disk.Entries == nil {
		return nil, false
	}
	archiveStatsAdd(&archiveStats.diskIndexHits, 1)
	return disk.Entries, true
}

func saveArchiveDiskIndex(id string, key archiveIndexKey, entries []archiveEntry) {
	if !archiveIndexDiskEnabled() || entries == nil {
		return
	}
	disk := archiveDiskIndex{
		Version:      archiveIndexCacheVersion,
		Container:    key.container,
		Mtime:        key.mtime,
		Size:         key.size,
		PasswordHash: archivePasswordFingerprint(),
		Entries:      entries,
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&disk); err != nil || buf.Len() > archiveDiskMaxFileBytes {
		return
	}
	writeArchiveCacheFile(archiveDiskPath("idx-", id), buf.Bytes())
	archiveStatsAdd(&archiveStats.diskIndexSaves, 1)
	trimArchiveDiskDir("idx-", archiveDiskMaxFiles)
}

// ---------------------------------------------------------------- dims file

type archiveDimRecord struct {
	W, H, Orient int
	Thumb        bool
}

type archiveDiskDims struct {
	Version int
	Items   map[string]archiveDimRecord
}

var archiveDimsCache = struct {
	mu    sync.Mutex
	byID  map[string]map[string]archiveDimRecord
	dirty map[string]bool
	timer *time.Timer
}{byID: map[string]map[string]archiveDimRecord{}, dirty: map[string]bool{}}

func loadArchiveDimsFile(id string) map[string]archiveDimRecord {
	if !archiveIndexDiskEnabled() {
		return map[string]archiveDimRecord{}
	}
	data, err := os.ReadFile(archiveDiskPath("dims-", id))
	if err != nil {
		return map[string]archiveDimRecord{}
	}
	var disk archiveDiskDims
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&disk); err != nil ||
		disk.Version != archiveIndexCacheVersion || disk.Items == nil {
		_ = os.Remove(archiveDiskPath("dims-", id))
		return map[string]archiveDimRecord{}
	}
	archiveStatsAdd(&archiveStats.diskDimsHits, 1)
	return disk.Items
}

func ensureArchiveDimsLoaded(id string) {
	archiveDimsCache.mu.Lock()
	if _, ok := archiveDimsCache.byID[id]; ok {
		archiveDimsCache.mu.Unlock()
		return
	}
	archiveDimsCache.mu.Unlock()

	items := loadArchiveDimsFile(id)

	archiveDimsCache.mu.Lock()
	if _, ok := archiveDimsCache.byID[id]; !ok {
		archiveDimsCache.byID[id] = items
	}
	archiveDimsCache.mu.Unlock()
}

// archiveDimView amortizes the stat/hash work of archiveCacheIdentity over all
// entries of one container during a single Browse or recursive walk.
type archiveDimView struct {
	id string
	ok bool
}

func newArchiveDimView(container string) archiveDimView {
	_, id, ok := archiveCacheIdentity(container)
	if ok {
		ensureArchiveDimsLoaded(id)
	}
	return archiveDimView{id: id, ok: ok}
}

func (v archiveDimView) get(entry string) (dimInfo, bool) {
	if !v.ok || entry == "" {
		return dimInfo{}, false
	}
	archiveDimsCache.mu.Lock()
	defer archiveDimsCache.mu.Unlock()
	rec, found := archiveDimsCache.byID[v.id][entry]
	if !found || rec.W <= 0 || rec.H <= 0 {
		return dimInfo{}, false
	}
	return dimInfo{W: rec.W, H: rec.H, Orient: rec.Orient, Thumb: rec.Thumb}, true
}

// archiveCachedDim returns the persisted dimensions of one archive entry.
func archiveCachedDim(container, entry string) (dimInfo, bool) {
	return newArchiveDimView(container).get(entry)
}

// rememberArchiveDim stores dimensions learned from a probe or decode so a
// later browse can paint the card at the right aspect without opening the
// entry again. Disk persists are coalesced by archiveDimSaveDelay.
func rememberArchiveDim(container, entry string, d dimInfo) {
	if d.W <= 0 || d.H <= 0 || entry == "" || !isArchiveFile(container) {
		return
	}
	if _, id, ok := archiveCacheIdentity(container); ok {
		ensureArchiveDimsLoaded(id)
		rec := archiveDimRecord{W: d.W, H: d.H, Orient: d.Orient, Thumb: d.Thumb}
		archiveDimsCache.mu.Lock()
		if items := archiveDimsCache.byID[id]; items != nil {
			if old, exists := items[entry]; !exists || old != rec {
				items[entry] = rec
				archiveDimsCache.dirty[id] = true
				if archiveIndexDiskEnabled() && archiveDimsCache.timer == nil {
					archiveDimsCache.timer = time.AfterFunc(archiveDimSaveDelay, flushArchiveDimsCache)
				}
			}
		}
		archiveDimsCache.mu.Unlock()
	}
}

// flushArchiveDimsCache writes every dirty dims map to disk now.
func flushArchiveDimsCache() {
	archiveDimsCache.mu.Lock()
	if archiveDimsCache.timer != nil {
		archiveDimsCache.timer.Stop()
		archiveDimsCache.timer = nil
	}
	type job struct {
		id    string
		items map[string]archiveDimRecord
	}
	var jobs []job
	if archiveIndexDiskEnabled() {
		for id := range archiveDimsCache.dirty {
			if items := archiveDimsCache.byID[id]; items != nil {
				cp := make(map[string]archiveDimRecord, len(items))
				for k, v := range items {
					cp[k] = v
				}
				jobs = append(jobs, job{id: id, items: cp})
			}
		}
	}
	archiveDimsCache.dirty = map[string]bool{}
	archiveDimsCache.mu.Unlock()

	for _, j := range jobs {
		disk := archiveDiskDims{Version: archiveIndexCacheVersion, Items: j.items}
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(&disk); err != nil || buf.Len() > archiveDiskMaxFileBytes {
			continue
		}
		writeArchiveCacheFile(archiveDiskPath("dims-", j.id), buf.Bytes())
		archiveStatsAdd(&archiveStats.diskDimsSaves, 1)
		trimArchiveDiskDir("dims-", archiveDiskMaxFiles)
	}
}

// resetArchiveDimsMemory empties only the in-memory half, keeping disk files
// intact so persistence can be tested across a simulated restart.
func resetArchiveDimsMemory() {
	archiveDimsCache.mu.Lock()
	if archiveDimsCache.timer != nil {
		archiveDimsCache.timer.Stop()
		archiveDimsCache.timer = nil
	}
	archiveDimsCache.byID = map[string]map[string]archiveDimRecord{}
	archiveDimsCache.dirty = map[string]bool{}
	archiveDimsCache.mu.Unlock()
}

// clearArchiveMetadataDisk deletes persisted index/dims files. Called by the
// settings "clear cache" action alongside thumbnails/previews.
func clearArchiveMetadataDisk() bool {
	if archiveIndexDir == "" {
		return false
	}
	entries, err := os.ReadDir(archiveIndexDir)
	if err != nil {
		return false
	}
	removed := false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if os.Remove(filepath.Join(archiveIndexDir, e.Name())) == nil {
			removed = true
		}
	}
	resetArchiveDimsMemory()
	return removed
}
