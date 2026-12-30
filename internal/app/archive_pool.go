package app

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 压缩包容器句柄池与按容器限流。
//
// 以前每个条目操作（尺寸探测、EXIF、缩略图流）都重新打开容器：ZIP 重读
// 中央目录、7z 重解压头、RAR 重扫文件头。索引本身已经单独缓存，这里再把
// 可以安全并发打开条目的 reader 留一小段时间复用：
//   - ZIP 的 *os.File ReadAt 可以并发，未加密时可共享；加密 ZIP 的
//     SetPassword 会改 File 状态，标记为不可共享，每次单独打开。
//   - 7z 的 folder reader 内部有互斥保护的池，可以并发 open。
//   - RAR 的 rarArchive 只是路径和头的快照，每次 open 自己建 rardecode
//     读取器，因此对象本身可以共享（字节级的跳过仍由 rardecode 完成）。
//
// 池中的 reader 用引用计数保护：空闲超过 TTL 或在释放后引用归零才关闭，
// 避免 Windows 上文件句柄在仍被流读取时被关掉。

var archivePoolTTL = 20 * time.Second
var archivePoolMax = 4

type archivePoolSession struct {
	container string
	id        string
	rd        archiveReader
	refs      int
	lastUsed  time.Time
	closed    bool // removed from the pool; close once refs reaches zero
}

var archivePool = struct {
	mu       sync.Mutex
	sessions map[string]*archivePoolSession
	timer    *time.Timer
}{sessions: map[string]*archivePoolSession{}}

type archiveSharedReader interface {
	sharedStreams() bool
}

func archiveReaderShared(rd archiveReader) bool {
	if s, ok := rd.(archiveSharedReader); ok {
		return s.sharedStreams()
	}
	return false
}

func archivePoolReleaseSession(s *archivePoolSession) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			closeNow := false
			archivePool.mu.Lock()
			if s.refs > 0 {
				s.refs--
			}
			s.lastUsed = time.Now()
			if s.refs == 0 && s.closed {
				closeNow = true
			}
			archivePool.mu.Unlock()
			if closeNow {
				_ = s.rd.close()
			}
		})
	}
}

func archivePoolScheduleLocked() {
	if archivePool.timer != nil || len(archivePool.sessions) == 0 {
		return
	}
	archivePool.timer = time.AfterFunc(archivePoolTTL, archivePoolSweep)
}

func archivePoolSweep() {
	var closing []archiveReader
	now := time.Now()
	archivePool.mu.Lock()
	archivePool.timer = nil
	for key, s := range archivePool.sessions {
		if s.refs == 0 && now.Sub(s.lastUsed) >= archivePoolTTL {
			s.closed = true
			delete(archivePool.sessions, key)
			closing = append(closing, s.rd)
		}
	}
	archivePoolScheduleLocked()
	archivePool.mu.Unlock()
	for _, rd := range closing {
		_ = rd.close()
	}
}

// archivePoolTrimLocked evicts the oldest idle sessions until the pool fits.
func archivePoolTrimLocked(now time.Time) []archiveReader {
	var closing []archiveReader
	for len(archivePool.sessions) > archivePoolMax {
		var victimKey string
		var victim *archivePoolSession
		var oldest time.Time
		for key, s := range archivePool.sessions {
			if s.refs != 0 {
				continue
			}
			if victim == nil || s.lastUsed.Before(oldest) {
				victim, victimKey, oldest = s, key, s.lastUsed
			}
		}
		if victim == nil {
			break
		}
		victim.closed = true
		delete(archivePool.sessions, victimKey)
		closing = append(closing, victim.rd)
	}
	_ = now
	return closing
}

// acquireArchiveReader hands out a reader plus a release function that must
// be called exactly once when the caller is done with it and any streams it
// opened. Test stubs bypass the pool so each stub call keeps its old lifetime.
func acquireArchiveReader(container string) (archiveReader, func(), error) {
	openFresh := func() (archiveReader, func(), error) {
		rd, err := archiveOpenFn(container)
		if err != nil {
			return nil, nil, err
		}
		var once sync.Once
		return rd, func() { once.Do(func() { _ = rd.close() }) }, nil
	}
	if archiveOpenStubbed() {
		return openFresh()
	}
	_, id, ok := archiveCacheIdentity(container)
	if !ok {
		return openFresh()
	}

	archivePool.mu.Lock()
	if s := archivePool.sessions[id]; s != nil && !s.closed {
		s.refs++
		s.lastUsed = time.Now()
		archivePool.mu.Unlock()
		return s.rd, archivePoolReleaseSession(s), nil
	}
	archivePool.mu.Unlock()

	rd, err := archiveOpenFn(container)
	if err != nil {
		return nil, nil, err
	}
	if !archiveReaderShared(rd) {
		var once sync.Once
		return rd, func() { once.Do(func() { _ = rd.close() }) }, nil
	}

	archivePool.mu.Lock()
	if s := archivePool.sessions[id]; s != nil && !s.closed {
		// Another goroutine opened the same container while we were outside
		// the lock. Keep the pooled one and discard the duplicate.
		s.refs++
		s.lastUsed = time.Now()
		archivePool.mu.Unlock()
		_ = rd.close()
		return s.rd, archivePoolReleaseSession(s), nil
	}
	s := &archivePoolSession{
		container: container,
		id:        id,
		rd:        rd,
		refs:      1,
		lastUsed:  time.Now(),
	}
	archivePool.sessions[id] = s
	closing := archivePoolTrimLocked(s.lastUsed)
	archivePoolScheduleLocked()
	archivePool.mu.Unlock()
	for _, old := range closing {
		_ = old.close()
	}
	return rd, archivePoolReleaseSession(s), nil
}

// closeArchivePool shuts down every idle session and any session that becomes
// idle later. Used at app exit and by cache-reset tests.
func closeArchivePool() {
	var closing []archiveReader
	archivePool.mu.Lock()
	if archivePool.timer != nil {
		archivePool.timer.Stop()
		archivePool.timer = nil
	}
	for key, s := range archivePool.sessions {
		delete(archivePool.sessions, key)
		s.closed = true
		if s.refs == 0 {
			closing = append(closing, s.rd)
		}
	}
	archivePool.mu.Unlock()
	for _, rd := range closing {
		_ = rd.close()
	}
}

// ------------------------------------------------------- per-container gate

const (
	archiveGateZipConcurrency = 4
	archiveGateRarConcurrency = 1
)

type archiveGate struct {
	ch chan struct{}
}

var archiveGates = struct {
	mu sync.Mutex
	m  map[string]*archiveGate
}{m: map[string]*archiveGate{}}

func archiveGateLimit(container string) int {
	switch strings.ToLower(filepath.Ext(container)) {
	case ".rar", ".cbr":
		return archiveGateRarConcurrency
	default:
		return archiveGateZipConcurrency
	}
}

// acquireArchiveGate limits concurrent entry streams per container. RAR is
// serialized because every open rescans from the start and solid archives
// would amplify the work; ZIP and 7z allow a small group of parallel streams.
func acquireArchiveGate(container string) func() {
	if archiveOpenStubbed() {
		return func() {}
	}
	key := strings.ToLower(filepath.Clean(container))
	limit := archiveGateLimit(container)
	archiveGates.mu.Lock()
	g := archiveGates.m[key]
	if g == nil {
		g = &archiveGate{ch: make(chan struct{}, limit)}
		archiveGates.m[key] = g
	}
	archiveGates.mu.Unlock()
	g.ch <- struct{}{}
	var once sync.Once
	return func() { once.Do(func() { <-g.ch }) }
}
