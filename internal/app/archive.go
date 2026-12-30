package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sevenzip "github.com/bodgit/sevenzip"
	rardecode "github.com/nwaples/rardecode/v2"
	yekazip "github.com/yeka/zip"
)

// 压缩包是第三种虚拟位置，与收藏夹、远程位置同层：archive:// 包住一个本地
// 压缩文件，里面的目录树在浏览时展开。路径形如
//
//	archive://C:\pics\trip.zip/2024/beach.jpg
//
// 冒号后的第一段是磁盘上的容器文件，其余是包内路径，一律用正斜杠。压缩包
// 只读——应用没有任何改写它的界面——也不进收藏夹，收藏夹的条目需要指向一个
// 永远在原处的文件。

const (
	archiveScheme = "archive"
	archivePrefix = archiveScheme + "://"
	archiveName   = "压缩包"
	// archiveKind marks an Item as an openable archive, the way "folder"
	// marks a directory.
	archiveKind = "archive"
)

// archiveExts is what the grid treats as a navigable archive. Each format has
// its own reader below.
var archiveExts = map[string]bool{
	".zip": true, ".cbz": true,
	".7z": true, ".cb7": true,
	".rar": true, ".cbr": true,
}

// isArchivePath reports whether p is a virtual archive path.
func isArchivePath(p string) bool {
	return len(p) > len(archivePrefix) && strings.HasPrefix(strings.ToLower(p), archivePrefix)
}

// archiveParts splits an archive:// path into the container on disk and the
// entry inside it. The container keeps its backslashes; the entry is what the
// archive's own listing uses, with forward slashes.
func archiveParts(p string) (container, entry string, err error) {
	if !isArchivePath(p) {
		return "", "", fmt.Errorf("不是压缩包路径：%s", p)
	}
	rest := p[len(archivePrefix):]
	if rest == "" {
		return "", "", fmt.Errorf("压缩包路径缺少文件名")
	}
	// The container ends at the first forward slash. Windows paths never
	// contain one, so nothing on disk can be cut by accident.
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[:i], rest[i+1:], nil
	}
	return rest, "", nil
}

// archiveRootPath builds the virtual path of an archive's root.
func archiveRootPath(container string) string {
	return archivePrefix + filepath.Clean(container)
}

// archiveEntryPath builds the virtual path of an entry inside an archive.
func archiveEntryPath(container, entry string) string {
	entry = strings.Trim(entry, "/")
	if entry == "" {
		return archiveRootPath(container)
	}
	return archiveRootPath(container) + "/" + entry
}

// archiveParentPath walks one entry up inside the archive, or out of it: the
// parent of the archive root is the folder on disk holding the container.
func archiveParentPath(p string) string {
	container, entry, err := archiveParts(p)
	if err != nil {
		return p
	}
	if entry == "" {
		return filepath.Dir(container)
	}
	if i := strings.LastIndexByte(entry, '/'); i >= 0 {
		return archiveEntryPath(container, entry[:i])
	}
	return archiveRootPath(container)
}

// isArchiveFile reports whether a disk path is a container the app opens.
func isArchiveFile(p string) bool {
	return archiveExts[strings.ToLower(filepath.Ext(p))]
}

// ---------------------------------------------------------------- password list

// archivePasswords returns the configured password list, longest first: a
// specific passphrase is more likely intended than a short one, and trying it
// first costs one decrypt instead of a failed short guess. The slice is
// copied so callers cannot mutate settings.
func archivePasswords() []string {
	s := getSettings()
	out := make([]string, 0, len(s.ArchivePasswords))
	for _, p := range s.ArchivePasswords {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// archiveUnlockError reports whether err means "encrypted and the password did
// not open it" — the signal to try the next password on the list.
func archiveUnlockError(err error) bool {
	if err == nil {
		return false
	}
	// The libraries report this in several shapes: zip's ErrEncryption /
	// ErrUnsupportedMethod text, 7z "incorrect password", rardecode "password
	// required". Checking the words once keeps every reader simple. The
	// reader's own "密码不匹配" wraps the last failure, so it counts too.
	if errors.Is(err, errArchiveLocked) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"password", "encrypt", "decrypt", "cipher", "authentication failed", "crc", "密码"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// errArchiveLocked is the reader's own "no password worked" answer.
var errArchiveLocked = errors.New("压缩包密码不匹配")

// ------------------------------------------------------------------- readers

// archiveEntry is one file or folder inside an archive.
type archiveEntry struct {
	Name    string // slash-separated, no leading or trailing slash
	IsDir   bool
	Size    int64
	ModTime time.Time
}

// archiveReader is what one archive format provides. list walks the archive's
// index — the central directory or the packed header, never the payload — and
// open hands out one entry's stream. Passwords come from the settings list and
// are tried in order by the format readers themselves.
type archiveReader interface {
	list() ([]archiveEntry, error)
	open(entry string) (io.ReadCloser, error)
	close() error
}

// archiveOpenFn opens the reader for a container path; tests swap it.
var archiveOpenFn = archiveOpen

// archiveOpenStub reports whether the open seam is swapped. The stub answers
// from memory, so the disk check ahead of it does not apply.
var archiveOpenStubbed = func() bool { return false }

// stubArchiveOpen swaps the reader seam for fn and returns the restore func.
func stubArchiveOpen(fn func(string) (archiveReader, error)) func() {
	prev := archiveOpenFn
	stub := archiveOpenStubbed
	archiveOpenFn = fn
	archiveOpenStubbed = func() bool { return true }
	return func() {
		archiveOpenFn = prev
		archiveOpenStubbed = stub
	}
}

// archiveOpen picks the reader by extension.
func archiveOpen(container string) (archiveReader, error) {
	archiveStatsAdd(&archiveStats.opens, 1)
	switch strings.ToLower(filepath.Ext(container)) {
	case ".zip", ".cbz":
		return openZipArchive(container)
	case ".7z", ".cb7":
		return openSevenZipArchive(container)
	case ".rar", ".cbr":
		return openRarArchive(container)
	}
	return nil, fmt.Errorf("不支持的压缩包格式：%s", filepath.Ext(container))
}

// ---------------------------------------------------------------- zip

// zipArchive reads zip and cbz. The central directory is read on open; the
// payload is only touched when an entry is opened.
type zipArchive struct {
	f         *os.File
	reader    *yekazip.Reader
	byName    map[string]*yekazip.File
	encrypted bool
}

func openZipArchive(container string) (*zipArchive, error) {
	f, err := openFileSharedDelete(container)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	r, err := yekazip.NewReader(f, st.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	z := &zipArchive{f: f, reader: r, byName: make(map[string]*yekazip.File, len(r.File))}
	for _, entry := range r.File {
		if entry.Flags&0x1 != 0 {
			// Encrypted entries share mutable password state on the File;
			// keep them out of the shared reader pool.
			z.encrypted = true
		}
		name := pathCleanArchive(entry.Name)
		if name == "" || entry.FileInfo().IsDir() {
			continue
		}
		if _, exists := z.byName[name]; !exists {
			z.byName[name] = entry
		}
	}
	return z, nil
}

// sharedStreams reports whether open calls can run concurrently on this
// reader. Plain zip entries use ReadAt on the underlying os.File; encrypted
// ones mutate per-File password state in yeka/zip.
func (z *zipArchive) sharedStreams() bool { return !z.encrypted }

func (z *zipArchive) list() ([]archiveEntry, error) {
	out := make([]archiveEntry, 0, len(z.reader.File))
	for _, f := range z.reader.File {
		name := pathCleanArchive(f.Name)
		if name == "" {
			continue
		}
		// yeka/zip carries the MS-DOS fields; FileInfo() assembles them
		// into a time the same way the standard library does.
		out = append(out, archiveEntry{
			Name:    name,
			IsDir:   f.FileInfo().IsDir(),
			Size:    int64(f.UncompressedSize64),
			ModTime: f.FileInfo().ModTime(),
		})
	}
	return out, nil
}

func (z *zipArchive) open(entry string) (io.ReadCloser, error) {
	f := z.byName[entry]
	if f == nil {
		// Fallback for any zipArchive assembled outside openZipArchive.
		for _, candidate := range z.reader.File {
			if pathCleanArchive(candidate.Name) == entry && !candidate.FileInfo().IsDir() {
				f = candidate
				break
			}
		}
	}
	if f == nil {
		return nil, fs.ErrNotExist
	}
	// A plain archive opens without a password. An encrypted one works
	// down the settings list; the empty password is skipped because the
	// plain open above already answered for it.
	rc, err := f.Open()
	if err == nil {
		return rc, nil
	}
	if !archiveUnlockError(err) {
		return nil, err
	}
	for _, pw := range archivePasswords() {
		f.SetPassword(pw)
		rc, err = f.Open()
		if err == nil {
			return rc, nil
		}
		if !archiveUnlockError(err) {
			return nil, err
		}
	}
	return nil, errArchiveLocked
}

func (z *zipArchive) close() error {
	return z.f.Close()
}

// pathCleanArchive folds an archive's internal name into the shape every
// reader is compared by: forward slashes, no leading or trailing slash, no
// "./" prefixes.
func pathCleanArchive(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(name, "/")
	for strings.HasPrefix(name, "./") {
		name = name[2:]
	}
	name = strings.TrimSuffix(name, "/")
	if name == "." {
		return ""
	}
	return name
}

// ---------------------------------------------------------------- 7z

// sevenZipArchive reads 7z and cb7. The packed header is parsed on open, so a
// header-encrypted archive needs its password before anything else works.
type sevenZipArchive struct {
	f      *os.File
	reader *sevenzip.Reader
	byName map[string]*sevenzip.File
}

func wrapSevenZipArchive(f *os.File, reader *sevenzip.Reader) *sevenZipArchive {
	s := &sevenZipArchive{f: f, reader: reader, byName: make(map[string]*sevenzip.File, len(reader.File))}
	for _, entry := range reader.File {
		name := pathCleanArchive(entry.Name)
		if name == "" || entry.FileInfo().IsDir() {
			continue
		}
		if _, exists := s.byName[name]; !exists {
			s.byName[name] = entry
		}
	}
	return s
}

func openSevenZipArchive(container string) (*sevenZipArchive, error) {
	f, err := openFileSharedDelete(container)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	reader, err := sevenzip.NewReader(f, st.Size())
	if err == nil {
		return wrapSevenZipArchive(f, reader), nil
	}
	if !archiveUnlockError(err) {
		f.Close()
		return nil, err
	}
	for _, pw := range archivePasswords() {
		reader, err = sevenzip.NewReaderWithPassword(f, st.Size(), pw)
		if err == nil {
			return wrapSevenZipArchive(f, reader), nil
		}
		if !archiveUnlockError(err) {
			f.Close()
			return nil, err
		}
	}
	f.Close()
	return nil, errArchiveLocked
}

func (s *sevenZipArchive) sharedStreams() bool { return true }

func (s *sevenZipArchive) list() ([]archiveEntry, error) {
	out := make([]archiveEntry, 0, len(s.reader.File))
	for _, f := range s.reader.File {
		name := pathCleanArchive(f.Name)
		if name == "" {
			continue
		}
		out = append(out, archiveEntry{
			Name:    name,
			IsDir:   f.FileInfo().IsDir(),
			Size:    int64(f.UncompressedSize),
			ModTime: f.Modified, // zip: 文件头时间
		})
	}
	return out, nil
}

func (s *sevenZipArchive) open(entry string) (io.ReadCloser, error) {
	if f := s.byName[entry]; f != nil {
		return f.Open()
	}
	for _, f := range s.reader.File {
		if pathCleanArchive(f.Name) != entry || f.FileInfo().IsDir() {
			continue
		}
		return f.Open()
	}
	return nil, fs.ErrNotExist
}

func (s *sevenZipArchive) close() error {
	return s.f.Close()
}

// ---------------------------------------------------------------- rar

// rarArchive reads rar and cbr. rardecode has no index: the listing walks the
// headers of the whole archive once, and opening an entry re-walks from the
// start — solid archives cannot skip compressed blocks. The walk is cheap
// (header bytes only) next to the payload it returns.
type rarArchive struct {
	container string
	entries   []archiveEntry
	password  string
	// headerEncrypted marks an archive whose listing needed a password. Its
	// files open with the same one; trying the list again per open would
	// repeat work the archive already paid for.
	headerEncrypted bool
}

func openRarArchive(container string) (*rarArchive, error) {
	a := &rarArchive{container: container}
	list, err := listRar(container, "")
	if err == nil {
		a.entries = list
		return a, nil
	}
	if !archiveUnlockError(err) {
		return nil, err
	}
	a.headerEncrypted = true
	for _, pw := range archivePasswords() {
		list, err = listRar(container, pw)
		if err == nil {
			a.entries, a.password = list, pw
			return a, nil
		}
		if !archiveUnlockError(err) {
			return nil, err
		}
	}
	return nil, errArchiveLocked
}

// listRar reads every file header. File-level encryption does not stop the
// walk: only the header-encrypted archive needs the password here.
func listRar(container, password string) ([]archiveEntry, error) {
	var opts []rardecode.Option
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	rc, err := rardecode.OpenReader(container, opts...)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var out []archiveEntry
	for {
		hdr, err := rc.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := pathCleanArchive(hdr.Name)
		if name == "" {
			continue
		}
		out = append(out, archiveEntry{
			Name:    name,
			IsDir:   hdr.IsDir,
			Size:    hdr.UnPackedSize,
			ModTime: hdr.ModificationTime,
		})
	}
	return out, nil
}

func (r *rarArchive) list() ([]archiveEntry, error) {
	return r.entries, nil
}

func (r *rarArchive) open(entry string) (io.ReadCloser, error) {
	var opts []rardecode.Option
	if pw := r.rarPassword(); pw != "" {
		opts = append(opts, rardecode.Password(pw))
	}
	rc, err := rardecode.OpenReader(r.container, opts...)
	if err != nil {
		return nil, err
	}
	for {
		hdr, err := rc.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			rc.Close()
			return nil, err
		}
		if pathCleanArchive(hdr.Name) == entry && !hdr.IsDir {
			// The archive owns the file handle from here; closing the entry
			// closes both.
			return rc, nil
		}
		// Do not copy earlier payloads into io.Discard: rc.Next() already
		// skips non-solid blocks, and rardecode itself drains the decoded
		// data that a solid archive needs to pass through to reach this one.
		// The old manual skip forced every preceding file through the
		// decompressor a second time.
	}
	rc.Close()
	return nil, fs.ErrNotExist
}

// rarPassword is the password the archive opens with: the one that unlocked
// an encrypted header, or the first configured entry for file-level
// encryption.
func (r *rarArchive) rarPassword() string {
	if r.password != "" {
		return r.password
	}
	if pws := archivePasswords(); len(pws) > 0 {
		return pws[0]
	}
	return ""
}

func (r *rarArchive) close() error { return nil }

// rarArchive itself only holds the header snapshot and container path; each
// open() builds an independent rardecode reader, so sharing the object across
// pooled users is safe. The byte stream work is serialized by the archive gate.
func (r *rarArchive) sharedStreams() bool { return true }

// archiveWalkRecursive flattens one archive for the host folder's recursive
// wall. It returns one synthetic entry per media file inside; the path is the
// virtual one, built on the container given.
type archiveFlatEntry struct {
	entry   archiveEntry
	virtual func(container string) string
}

func archiveWalkRecursive(container string) []archiveFlatEntry {
	idx, err := archiveIndexFor(container)
	if err != nil {
		return nil
	}
	out := make([]archiveFlatEntry, 0, len(idx.entries))
	idx.tree.walkFiles("", func(e archiveEntry) bool {
		if e.IsDir {
			return true
		}
		kind, _ := classify(e.Name)
		if kind == "other" {
			return true
		}
		entry := e
		out = append(out, archiveFlatEntry{
			entry: entry,
			virtual: func(c string) string {
				return archiveEntryPath(c, entry.Name)
			},
		})
		return true
	})
	return out
}

// ---------------------------------------------------------------- browse

// archiveBrowse lists one folder inside an archive, the same shape as
// remoteBrowse: walk the index once, keep the direct children of the asked
// entry, inter them in the store so thumbnails and the viewer work unchanged.
// Recursive mode flattens media across the whole archive.
func archiveBrowse(req BrowseRequest) DirResult {
	started := time.Now()
	container, entry, err := archiveParts(req.Path)
	if err != nil {
		return DirResult{Path: req.Path, Error: err.Error()}
	}
	st, statErr := os.Stat(container)
	if statErr != nil && !archiveOpenStubbed() {
		return DirResult{Path: req.Path, Error: "压缩包文件不存在"}
	}
	if statErr == nil && st.IsDir() {
		return DirResult{Path: req.Path, Error: "这不是压缩包文件"}
	}
	res := DirResult{Path: req.Path, Name: displayName(req.Path)}
	if entry == "" {
		res.Parent = filepath.Dir(container)
	} else {
		res.Parent = archiveParentPath(req.Path)
	}

	// The index is cached by container identity and carries a prebuilt
	// directory tree, so browsing one subfolder no longer scans every entry
	// in the container. Dimensions come from persisted metadata or from the
	// visible card's thumbnail render; Browse itself never opens entries.
	idx, err := archiveIndexFor(container)
	if err != nil {
		res.Error = archiveUserError(err)
		return res
	}

	var list []*Item
	dimView := newArchiveDimView(container)
	appendFile := func(e archiveEntry) bool {
		kind, _ := classify(e.Name)
		if kind == "other" && !req.ShowOther {
			return true
		}
		it := items.internArchive(container, e)
		applyArchiveCachedDimView(dimView, e.Name, it)
		list = append(list, it)
		return len(list) <= req.Limit
	}
	if req.Recursive {
		// The wall carries files only, like the local walker: a folder
		// inside the archive would repeat navigation, not show media.
		idx.tree.walkFiles(entry, appendFile)
	} else if node := idx.tree.dir(entry); node != nil {
		for _, dir := range node.folders {
			list = append(list, items.internArchiveDir(container, dir))
			if len(list) > req.Limit {
				break
			}
		}
		if len(list) <= req.Limit {
			for _, e := range node.files {
				if !appendFile(e) {
					break
				}
			}
		}
	}

	if len(list) > req.Limit {
		list = list[:req.Limit]
		res.Truncated = true
	}
	sortItems(list, req.Sort, req.Desc)
	for _, it := range list {
		switch it.Kind {
		case "image":
			res.Images++
		case "video":
			res.Videos++
		case "folder":
			res.Folders++
		}
	}
	res.Items = list
	res.Total = len(list)
	res.ElapsedMS = time.Since(started).Milliseconds()
	archiveTracef("browse %s: %d items in %dms", req.Path, len(list), res.ElapsedMS)
	return res
}

// applyArchiveCachedDim fills an archive item's dimensions from the persisted
// metadata cache (or the in-memory dim cache) without opening the entry.
func applyArchiveCachedDim(container, entry string, it *Item) {
	applyArchiveCachedDimView(newArchiveDimView(container), entry, it)
}

func applyArchiveCachedDimView(view archiveDimView, entry string, it *Item) {
	if it == nil || it.Kind != "image" || it.W > 0 || it.H > 0 {
		return
	}
	if d, ok := view.get(entry); ok && d.W > 0 {
		it.W, it.H, it.Orient = d.W, d.H, d.Orient
		it.HasThumb = d.Thumb
		dimCache.Store(dimKey{it.Path, it.Mtime}, d)
	}
}

// archiveUserError turns a reader error into what the grid shows.
func archiveUserError(err error) string {
	if archiveUnlockError(err) {
		return "压缩包已加密，预设密码都不匹配"
	}
	return "无法打开压缩包：" + err.Error()
}

// ---------------------------------------------------------------- store

// internArchive records one entry from an archive listing. The virtual path is
// unique per container and entry, so the same cache and short-id scheme the
// local store uses apply; only the stat comes from the index.
func (s *Store) internArchive(container string, e archiveEntry) *Item {
	vpath := archiveEntryPath(container, e.Name)
	kind, ext := classify(e.Name)
	id := shortID(vpath)
	size, mtime := e.Size, e.ModTime.Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.byID[id]; ok {
		updated := *old
		updated.Name = path.Base(e.Name)
		updated.Path = vpath
		updated.Kind = kind
		updated.Ext = ext
		updated.Video = kind == "video"
		updated.Play = false
		dimsChanged := updated.Mtime != mtime || updated.Size != size || old.Kind != kind
		updated.Size = size
		updated.Mtime = mtime
		if dimsChanged {
			updated.W, updated.H, updated.Orient = 0, 0, 0
		}
		s.byID[id] = &updated
		out := updated
		return &out
	}
	it := &Item{
		ID: id, Name: path.Base(e.Name), Path: vpath, Kind: kind, Ext: ext,
		Size: size, Mtime: mtime, Video: false, Play: false,
	}
	s.byID[id] = it
	s.order = append(s.order, id)
	out := *it
	return &out
}

// internArchiveDir records a folder card inside an archive.
func (s *Store) internArchiveDir(container, dir string) *Item {
	vpath := archiveEntryPath(container, dir)
	id := shortID(vpath)
	s.mu.Lock()
	defer s.mu.Unlock()
	name := path.Base(dir)
	if old, ok := s.byID[id]; ok {
		updated := *old
		updated.Name = name
		updated.Path = vpath
		updated.Kind = "folder"
		updated.Video = false
		updated.Play = false
		s.byID[id] = &updated
		out := updated
		return &out
	}
	it := &Item{
		ID: id, Name: name, Path: vpath, Kind: "folder",
		Video: false, Play: false,
	}
	s.byID[id] = it
	s.order = append(s.order, id)
	out := *it
	return &out
}

// ---------------------------------------------------------------- streams

// archiveStream opens one entry inside an archive. Every decoder comes
// through here through openPathStream: images, EXIF, dimensions.
const archiveHeadBytes = 256 << 10

func archiveStream(vpath string) (io.ReadCloser, error) {
	container, entry, err := archiveParts(vpath)
	if err != nil {
		return nil, err
	}
	if entry == "" {
		return nil, fmt.Errorf("压缩包根不是文件")
	}
	// Per-container gate: RAR opens serialize, ZIP/7z allow a few parallel
	// entry streams.
	releaseGate := acquireArchiveGate(container)
	rd, releaseReader, err := acquireArchiveReader(container)
	if err != nil {
		releaseGate()
		return nil, err
	}
	rc, err := rd.open(entry)
	if err != nil {
		releaseReader()
		releaseGate()
		return nil, err
	}
	archiveStatsAdd(&archiveStats.streamOpens, 1)
	return &archiveOwnedStream{rc: rc, release: releaseReader, gate: releaseGate}, nil
}

// archiveOwnedStream ties the pooled reader reference and container gate to
// the entry stream's lifetime. Closing the entry releases all three.
type archiveOwnedStream struct {
	rc      io.ReadCloser
	release func()
	gate    func()
	once    sync.Once
	err     error
}

func (s *archiveOwnedStream) Read(p []byte) (int, error) {
	n, err := s.rc.Read(p)
	if n > 0 {
		archiveStatsAdd(&archiveStats.bytesRead, int64(n))
	}
	return n, err
}

func (s *archiveOwnedStream) Close() error {
	s.once.Do(func() {
		s.err = s.rc.Close()
		if s.release != nil {
			s.release()
		}
		if s.gate != nil {
			s.gate()
		}
	})
	return s.err
}

// archiveEntryName is the file name part of a virtual archive path.
func archiveEntryName(vpath string) string {
	_, entry, err := archiveParts(vpath)
	if err != nil || entry == "" {
		return archiveName
	}
	return path.Base(entry)
}
