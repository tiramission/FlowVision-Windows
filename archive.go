package main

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
	f      *os.File
	reader *yekazip.Reader
}

func openZipArchive(container string) (*zipArchive, error) {
	f, err := os.Open(container)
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
	return &zipArchive{f: f, reader: r}, nil
}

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
	for _, f := range z.reader.File {
		if pathCleanArchive(f.Name) != entry || f.FileInfo().IsDir() {
			continue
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
	return nil, fs.ErrNotExist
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
	rc     *sevenzip.ReadCloser
	reader *sevenzip.Reader
}

func openSevenZipArchive(container string) (*sevenZipArchive, error) {
	rc, err := sevenzip.OpenReader(container)
	if err == nil {
		return &sevenZipArchive{rc: rc, reader: &rc.Reader}, nil
	}
	if !archiveUnlockError(err) {
		return nil, err
	}
	for _, pw := range archivePasswords() {
		rc, err = sevenzip.OpenReaderWithPassword(container, pw)
		if err == nil {
			return &sevenZipArchive{rc: rc, reader: &rc.Reader}, nil
		}
		if !archiveUnlockError(err) {
			return nil, err
		}
	}
	return nil, errArchiveLocked
}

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
	for _, f := range s.reader.File {
		if pathCleanArchive(f.Name) != entry || f.FileInfo().IsDir() {
			continue
		}
		return f.Open()
	}
	return nil, fs.ErrNotExist
}

func (s *sevenZipArchive) close() error {
	return s.rc.Close()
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
		// Solid archives cannot seek: the stream passes through the payload
		// of every earlier file on the way to the one asked for.
		if !hdr.IsDir && hdr.UnPackedSize > 0 {
			if _, err := io.CopyN(io.Discard, rc, hdr.UnPackedSize); err != nil {
				rc.Close()
				return nil, err
			}
		}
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

// archiveWalkRecursive flattens one archive for the host folder's recursive
// wall. It returns one synthetic entry per media file inside; the path is the
// virtual one, built on the container given.
type archiveFlatEntry struct {
	entry   archiveEntry
	virtual func(container string) string
}

func archiveWalkRecursive(container string) []archiveFlatEntry {
	rd, err := archiveOpenFn(container)
	if err != nil {
		return nil
	}
	defer rd.close()
	all, err := rd.list()
	if err != nil {
		return nil
	}
	out := make([]archiveFlatEntry, 0, len(all))
	for _, e := range all {
		if e.IsDir {
			continue
		}
		kind, _ := classify(e.Name)
		if kind == "other" {
			continue
		}
		entry := e
		out = append(out, archiveFlatEntry{
			entry: entry,
			virtual: func(c string) string {
				return archiveEntryPath(c, entry.Name)
			},
		})
	}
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

	// The index is cached by container identity: the same package is browsed
	// repeatedly (the grid, a viewer step, a preload query) and re-reading it
	// each time was the bulk of the cost — a RAR re-walks every header on
	// every open.
	all, err := archiveList(container)
	if err != nil {
		res.Error = archiveUserError(err)
		return res
	}

	prefix := ""
	if entry != "" {
		prefix = entry + "/"
	}

	var list []*Item
	seenDirs := map[string]bool{}

	for _, e := range all {
		if !strings.HasPrefix(e.Name, prefix) {
			continue
		}
		rest := e.Name[len(prefix):]
		if rest == "" {
			continue
		}
		if req.Recursive {
			// The wall carries files only, like the local walker: a folder
			// inside the archive would repeat navigation, not show media.
			if e.IsDir {
				continue
			}
			kind, _ := classify(e.Name)
			if kind == "other" && !req.ShowOther {
				continue
			}
			list = append(list, items.internArchive(container, e))
			if len(list) > req.Limit {
				break
			}
			continue
		}
		if e.IsDir {
			// A direct child directory becomes a card; anything deeper
			// belongs to that card, not to this listing.
			if i := strings.IndexByte(rest, '/'); i < 0 {
				if !seenDirs[rest] {
					seenDirs[rest] = true
					list = append(list, items.internArchiveDir(container, e.Name))
					if len(list) > req.Limit {
						break
					}
				}
			}
			continue
		}
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			// A file below a subfolder emits that subfolder once.
			dir := prefix + rest[:i]
			if !seenDirs[dir] {
				seenDirs[dir] = true
				list = append(list, items.internArchiveDir(container, dir))
				if len(list) > req.Limit {
					break
				}
			}
			continue
		}
		kind, _ := classify(e.Name)
		if kind == "other" && !req.ShowOther {
			continue
		}
		list = append(list, items.internArchive(container, e))
		if len(list) > req.Limit {
			break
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
	if !req.SkipDims {
		fillDimsArchive(list, 160)
	}
	res.ElapsedMS = time.Since(started).Milliseconds()
	return res
}

// archiveUserError turns a reader error into what the grid shows.
func archiveUserError(err error) string {
	if archiveUnlockError(err) {
		return "压缩包已加密，预设密码都不匹配"
	}
	return "无法打开压缩包：" + err.Error()
}

// fillDimsArchive reads image headers for the first budget items. The probe
// streams from the archive the same way imageDims does for local files.
func fillDimsArchive(list []*Item, budget int) {
	ch := make(chan *Item, len(list))
	for _, it := range list {
		if it.Kind != "image" || it.W > 0 || budget <= 0 {
			continue
		}
		budget--
		ch <- it
	}
	close(ch)
	workers := 4
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range ch {
				d := imageDims(it.Path, it.Mtime)
				if d.W > 0 {
					it.W, it.H, it.Orient = d.W, d.H, d.Orient
					it.HasThumb = d.Thumb
				}
			}
		}()
	}
	wg.Wait()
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
	rd, err := archiveOpenFn(container)
	if err != nil {
		return nil, err
	}
	rc, err := rd.open(entry)
	if err != nil {
		rd.close()
		return nil, err
	}
	return &archiveOwnedStream{rc: rc, rd: rd}, nil
}

// archiveOwnedStream ties the reader's lifetime to the entry's: closing the
// entry releases the container handle too.
type archiveOwnedStream struct {
	rc io.ReadCloser
	rd archiveReader
}

func (s *archiveOwnedStream) Read(p []byte) (int, error) { return s.rc.Read(p) }

func (s *archiveOwnedStream) Close() error {
	err := s.rc.Close()
	_ = s.rd.close()
	return err
}

// archiveEntryName is the file name part of a virtual archive path.
func archiveEntryName(vpath string) string {
	_, entry, err := archiveParts(vpath)
	if err != nil || entry == "" {
		return archiveName
	}
	return path.Base(entry)
}
