package app

import (
	"archive/zip"
	"bytes"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	yekazip "github.com/yeka/zip"
)

// writeTestZip builds a zip on disk with the given name → content pairs. A
// nil content makes a directory entry.
func writeTestZip(t *testing.T, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "test.zip")
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		name = strings.ReplaceAll(name, "\\", "/")
		if data == nil {
			_, err := w.Create(strings.ReplaceAll(name, "\\", "/") + "/")
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func testZipListing(files map[string][]byte) func(string) (archiveReader, error) {
	var entries []archiveEntry
	for name, data := range files {
		name = pathCleanArchive(name)
		if name == "" {
			continue
		}
		e := archiveEntry{Name: name}
		if data == nil {
			e.IsDir = true
		} else {
			e.Size = int64(len(data))
			e.ModTime = testModTime
		}
		entries = append(entries, e)
	}
	return func(container string) (archiveReader, error) {
		return &fakeArchiveReader{entries: entries, files: files}, nil
	}
}

var testModTime = time.Unix(1700000000, 0)

// fakeArchiveReader answers from a map, so the browse shape is tested without
// touching the compression libraries.
type fakeArchiveReader struct {
	entries []archiveEntry
	files   map[string][]byte
}

func (f *fakeArchiveReader) list() ([]archiveEntry, error) { return f.entries, nil }

func (f *fakeArchiveReader) open(entry string) (io.ReadCloser, error) {
	data, ok := f.files[entry]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *fakeArchiveReader) close() error { return nil }

func TestArchiveBrowseBuildsItems(t *testing.T) {
	files := map[string][]byte{
		"a.jpg":     []byte("jpeg"),
		"clip.mp4":  []byte("mp4"),
		"notes.txt": []byte("text"),
		"sub":       nil,
		"sub/b.png": []byte("png"),
	}
	restore := stubArchiveOpen(testZipListing(files))
	defer restore()

	root := archiveRootPath(`C:\pics\test.zip`)
	res := archiveBrowse(BrowseRequest{Path: root, Limit: 100, ShowOther: true})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if res.Parent != `C:\pics` {
		t.Fatalf("parent = %q, want C:\\pics", res.Parent)
	}
	var names []string
	for _, it := range res.Items {
		names = append(names, it.Name)
	}
	want := []string{"sub", "a.jpg", "clip.mp4", "notes.txt"}
	if len(names) != len(want) {
		t.Fatalf("items = %v, want %v", names, want)
	}
	for i, w := range want {
		if names[i] != w {
			t.Fatalf("items = %v, want %v", names, want)
		}
	}
	// The subfolder card navigates into the archive.
	for _, it := range res.Items {
		if it.Name == "sub" {
			if it.Kind != "folder" {
				t.Fatalf("sub kind = %s", it.Kind)
			}
			if it.Path != root+"/sub" {
				t.Fatalf("sub path = %s", it.Path)
			}
		}
		if it.Name == "clip.mp4" && (it.Kind != "video" || it.Video) {
			t.Fatalf("clip kind/video = %s/%v", it.Kind, it.Video)
		}
	}
}

func TestArchiveBrowseNestedListing(t *testing.T) {
	files := map[string][]byte{
		"2024/a.jpg":      []byte("jpeg"),
		"2024/deep/b.jpg": []byte("jpeg"),
		"top.jpg":         []byte("jpeg"),
	}
	restore := stubArchiveOpen(testZipListing(files))
	defer restore()

	root := archiveRootPath(`C:\pics\test.zip`)
	res := archiveBrowse(BrowseRequest{Path: root + "/2024", Limit: 100})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if res.Parent != root {
		t.Fatalf("parent = %q, want root", res.Parent)
	}
	// 2024 shows its own image and the deep folder card; top.jpg stays out.
	counts := map[string]int{}
	for _, it := range res.Items {
		counts[it.Name]++
		if it.Name == "top.jpg" {
			t.Fatal("top.jpg leaked into the 2024 listing")
		}
	}
	if counts["a.jpg"] != 1 || counts["deep"] != 1 || len(res.Items) != 2 {
		t.Fatalf("items = %d, want a.jpg + deep", len(res.Items))
	}
}

func TestArchiveBrowseRecursiveFlattens(t *testing.T) {
	files := map[string][]byte{
		"a.jpg":        []byte("jpeg"),
		"sub/b.png":    []byte("png"),
		"sub/deep.png": []byte("png"),
		"notes.txt":    []byte("text"),
	}
	restore := stubArchiveOpen(testZipListing(files))
	defer restore()

	root := archiveRootPath(`C:\pics\test.zip`)
	res := archiveBrowse(BrowseRequest{Path: root, Limit: 100, Recursive: true})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	// The wall carries media only: a.jpg, b.png, deep.png. notes.txt is
	// hidden because ShowOther is off.
	if len(res.Items) != 3 {
		for _, it := range res.Items {
			t.Logf("item: %s (%s)", it.Name, it.Kind)
		}
		t.Fatalf("items = %d, want 3", len(res.Items))
	}
	for _, it := range res.Items {
		if it.Kind != "image" {
			t.Fatalf("%s kind = %s", it.Name, it.Kind)
		}
		if !isArchivePath(it.Path) {
			t.Fatalf("%s path is not virtual: %s", it.Name, it.Path)
		}
	}
}

func TestArchiveBrowseRecursiveShowsOther(t *testing.T) {
	files := map[string][]byte{
		"notes.txt": []byte("text"),
		"a.jpg":     []byte("jpeg"),
	}
	restore := stubArchiveOpen(testZipListing(files))
	defer restore()

	root := archiveRootPath(`C:\pics\test.zip`)
	res := archiveBrowse(BrowseRequest{Path: root, Limit: 100, Recursive: true, ShowOther: true})
	if len(res.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(res.Items))
	}
}

func TestArchiveParts(t *testing.T) {
	container, entry, err := archiveParts(`archive://C:\pics\trip.zip/2024/beach.jpg`)
	if err != nil {
		t.Fatal(err)
	}
	if container != `C:\pics\trip.zip` {
		t.Fatalf("container = %q", container)
	}
	if entry != "2024/beach.jpg" {
		t.Fatalf("entry = %q", entry)
	}
	if _, _, err := archiveParts(`C:\pics\trip.zip`); err == nil {
		t.Fatal("plain path accepted")
	}
	if p := archiveParentPath(`archive://C:\pics\trip.zip/2024/beach.jpg`); p != `archive://C:\pics\trip.zip/2024` {
		t.Fatalf("parent = %q", p)
	}
	if p := archiveParentPath(`archive://C:\pics\trip.zip/2024`); p != `archive://C:\pics\trip.zip` {
		t.Fatalf("parent = %q", p)
	}
	if p := archiveParentPath(`archive://C:\pics\trip.zip`); p != `C:\pics` {
		t.Fatalf("parent = %q, want the disk folder", p)
	}
}

func TestArchiveClassifyMarksContainers(t *testing.T) {
	kind, _ := classify("trip.zip")
	if kind != archiveKind {
		t.Fatalf("zip kind = %s", kind)
	}
	kind, _ = classify("book.cbz")
	if kind != archiveKind {
		t.Fatalf("cbz kind = %s", kind)
	}
	kind, _ = classify("movie.mp4")
	if kind != "video" {
		t.Fatalf("mp4 kind = %s", kind)
	}
}

func TestMediaFilterMatchArchive(t *testing.T) {
	zipItem := &Item{Kind: archiveKind, Name: "a.zip"}
	imgItem := &Item{Kind: "image", Name: "a.jpg"}
	vidItem := &Item{Kind: "video", Name: "a.mp4"}
	folderItem := &Item{Kind: "folder", Name: "sub"}
	// 全部 shows everything, archives included.
	if !mediaFilterMatch(zipItem, "all") {
		t.Fatal("all filter dropped the archive")
	}
	// 视图 is the media gallery: pictures and videos, folders kept. An
	// archive card belongs to 全部 alone.
	if !mediaFilterMatch(imgItem, "view") || !mediaFilterMatch(vidItem, "view") || !mediaFilterMatch(folderItem, "view") {
		t.Fatal("view filter dropped media or folder")
	}
	if mediaFilterMatch(zipItem, "view") {
		t.Fatal("view filter showed an archive card")
	}
	// The solo filters keep folders, not archive cards.
	if !mediaFilterMatch(imgItem, "image") || !mediaFilterMatch(folderItem, "image") {
		t.Fatal("image filter dropped image or folder")
	}
	if mediaFilterMatch(zipItem, "image") || mediaFilterMatch(vidItem, "image") {
		t.Fatal("image filter showed an archive or a video")
	}
	if !mediaFilterMatch(vidItem, "video") || !mediaFilterMatch(folderItem, "video") {
		t.Fatal("video filter dropped video or folder")
	}
	if mediaFilterMatch(zipItem, "video") || mediaFilterMatch(imgItem, "video") {
		t.Fatal("video filter showed an archive or an image")
	}
}

func TestValidMediaFilter(t *testing.T) {
	if validMediaFilter("view") != "view" {
		t.Fatal("view filter not valid")
	}
	if validMediaFilter("nonsense") != "all" {
		t.Fatal("invalid filter not folded to all")
	}
}

func TestArchivePasswordsParse(t *testing.T) {
	got := parseArchivePasswords(" alpha \n\nbeta\r\ngamma\n")
	if len(got) != 3 || got[0] != "alpha" || got[1] != "beta" || got[2] != "gamma" {
		t.Fatalf("passwords = %q", got)
	}
	if len(parseArchivePasswords("")) != 0 {
		t.Fatal("empty text produced entries")
	}
}

func TestZipReaderRealArchive(t *testing.T) {
	// The real zip path: build an actual container, open it with the real
	// reader, and list it. This is the only test that exercises the format
	// library; the shape tests above stub the seam.
	files := map[string][]byte{
		"a.jpg":     {0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10},
		"sub/b.png": {0x89, 0x50, 0x4E, 0x47},
		"sub":       nil,
	}
	p := writeTestZip(t, files)

	rd, err := archiveOpen(p)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.close()

	all, err := rd.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("entries = %d, want 3", len(all))
	}
	rc, err := rd.open("a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	buf := make([]byte, 6)
	if _, err := io.ReadFull(rc, buf); err != nil {
		t.Fatal(err)
	}
	if buf[0] != 0xFF || buf[1] != 0xD8 {
		t.Fatalf("content mismatch: %x", buf)
	}
	if _, err := rd.open("missing.jpg"); err == nil {
		t.Fatal("missing entry opened")
	}
}

func TestArchiveBrowseRealZip(t *testing.T) {
	files := map[string][]byte{
		"photos/a.jpg": {0xFF, 0xD8},
		"photos/b.jpg": {0xFF, 0xD8},
		"notes.txt":    {0x74},
	}
	p := writeTestZip(t, files)
	res := (FS{}).Browse(BrowseRequest{Path: archiveRootPath(p), Limit: 100})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if res.Folders != 1 || res.Images != 0 {
		t.Fatalf("folders=%d images=%d, want 1/0 (photos card only)", res.Folders, res.Images)
	}
	res2 := (FS{}).Browse(BrowseRequest{Path: archiveRootPath(p) + "/photos", Limit: 100})
	if res2.Error != "" {
		t.Fatalf("browse error: %s", res2.Error)
	}
	if res2.Images != 2 {
		t.Fatalf("images = %d, want 2", res2.Images)
	}
	if res2.Parent != archiveRootPath(p) {
		t.Fatalf("parent = %s", res2.Parent)
	}
	// W 键 walks out of the archive to the folder on disk.
	if nav := (FS{}).Parent(archiveRootPath(p)); !nav.Found || nav.Path != filepath.Dir(p) {
		t.Fatalf("parent nav = %v", nav)
	}
}

func TestArchiveSiblingWalksContainers(t *testing.T) {
	// A lone package has no sibling to move to; the walk stays put.
	files := map[string][]byte{"a.jpg": {0xFF, 0xD8}}
	p := writeTestZip(t, files)
	root := archiveRootPath(p)
	nav := (FS{}).Sibling(root, 1, false)
	if nav.Found {
		t.Fatalf("sibling of a lone package moved: %v", nav)
	}
}

func TestRecursiveWalkIncludesArchiveMedia(t *testing.T) {
	// A folder holding an archive: recursive mode flattens the archive's
	// media into the wall, so the wall behaves the same with or without it.
	files := map[string][]byte{
		"inner/a.jpg": {0xFF, 0xD8},
		"inner/b.png": {0x89, 0x50},
	}
	zipPath := writeTestZip(t, files)
	// The zip was written into a temp dir; copy it next to a real folder so
	// the walk finds it.
	dir := t.TempDir()
	p := filepath.Join(dir, "trip.zip")
	data, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}

	res := (FS{}).Browse(BrowseRequest{Path: dir, Limit: 100, Recursive: true})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if res.Images != 2 {
		t.Fatalf("images = %d, want the archive's two", res.Images)
	}
	for _, it := range res.Items {
		if it.Kind == "image" && !isArchivePath(it.Path) {
			t.Fatalf("%s is not a virtual path: %s", it.Name, it.Path)
		}
	}
}

func TestZipReaderAESPasswordOrder(t *testing.T) {
	// An AES-encrypted zip: the plain open fails, the right password opens
	// it, a wrong one is reported as an unlock error so the caller can keep
	// walking the list.
	p := filepath.Join(t.TempDir(), "secret.zip")
	var buf bytes.Buffer
	w := yekazip.NewWriter(&buf)
	h := &yekazip.FileHeader{Name: "secret.txt", Method: yekazip.Deflate}
	h.SetEncryptionMethod(yekazip.AES256Encryption)
	h.SetPassword("letmein")
	fw, err := w.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("top secret")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	rd, err := archiveOpen(p)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.close()
	rc, err := rd.open("secret.txt")
	if err == nil {
		rc.Close()
		t.Fatal("encrypted entry opened without a password")
	}
	// With no passwords configured the reader reports the mismatch after the
	// list is exhausted; the message is itself an unlock error, so a caller
	// that keeps trying knows why it stopped.
	if !archiveUnlockError(err) {
		t.Fatalf("open error is not an unlock error: %v", err)
	}
}

func TestZipReaderWrongPasswordRound(t *testing.T) {
	// The reader works down the settings list; a wrong first entry must not
	// stop the right second one.
	p := filepath.Join(t.TempDir(), "secret2.zip")
	var buf bytes.Buffer
	w := yekazip.NewWriter(&buf)
	h := &yekazip.FileHeader{Name: "k.txt", Method: yekazip.Store}
	h.SetEncryptionMethod(yekazip.AES128Encryption)
	h.SetPassword("second")
	fw, err := w.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	prev := getSettings().ArchivePasswords
	settingsMu.Lock()
	settingsData.ArchivePasswords = []string{"wrong-one", "second"}
	settingsMu.Unlock()
	defer func() {
		settingsMu.Lock()
		settingsData.ArchivePasswords = prev
		settingsMu.Unlock()
	}()

	rd, err := archiveOpen(p)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.close()
	rc, err := rd.open("k.txt")
	if err != nil {
		t.Fatalf("open with list: %v", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil || string(data) != "payload" {
		t.Fatalf("read = %q, %v", data, err)
	}
}

func TestTreeListsArchivesBesideFolders(t *testing.T) {
	// The sidebar's 文件夹 section lists folders and archives together: a
	// container opens like a folder, so it belongs in the same list with its
	// own icon flag.
	dir := t.TempDir()
	write := func(name string, files map[string][]byte) {
		p := writeTestZip(t, files)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pics.zip", map[string][]byte{"a.jpg": {0xFF, 0xD8}})
	write("book.zip", map[string][]byte{"b.jpg": {0xFF, 0xD8}})
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	entries := (FS{}).Tree(dir, false)
	var archives, folders int
	for _, e := range entries {
		if e.Archive {
			archives++
			if e.HasChildren {
				t.Fatalf("archive %s marked with children", e.Name)
			}
			if !e.HasMedia {
				t.Fatalf("archive %s not marked as media", e.Name)
			}
		} else {
			folders++
			if e.Name != "sub" {
				t.Fatalf("unexpected folder row %s", e.Name)
			}
		}
	}
	if archives != 2 || folders != 1 {
		t.Fatalf("archives=%d folders=%d, want 2/1", archives, folders)
	}
}

func TestGoToContainerOpensRoot(t *testing.T) {
	// goTo hands the disk path of a container; it must land on the virtual
	// root, not on a plain file listing.
	files := map[string][]byte{"a.jpg": {0xFF, 0xD8}}
	p := writeTestZip(t, files)
	if isArchivePath(p) {
		t.Fatal("test setup: disk path is already virtual")
	}
	// cleanDisplayPath leaves it alone; the root mapping is what goTo does.
	root := archiveRootPath(p)
	if !isArchivePath(root) {
		t.Fatal("root path is not virtual")
	}
	// And browsing the root shows the archive's contents, not the file.
	res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 10})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if res.Total != 1 {
		t.Fatalf("items = %d, want the archive's one", res.Total)
	}
}

func TestArchiveBrowseDefaultsRecursive(t *testing.T) {
	// loadTab forces recursive inside an archive; the request builder is the
	// thing under test, through the same flag the tab load uses.
	files := map[string][]byte{
		"a.jpg":     {0xFF, 0xD8},
		"sub/b.jpg": {0xFF, 0xD8},
		"sub/c.jpg": {0xFF, 0xD8},
	}
	restore := stubArchiveOpen(testZipListing(files))
	defer restore()

	// The recursive browse shape (what loadTab sends inside an archive)
	// flattens every level.
	root := archiveRootPath(`C:\pics\test.zip`)
	res := archiveBrowse(BrowseRequest{Path: root, Limit: 100, Recursive: true})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if res.Total != 3 {
		t.Fatalf("recursive total = %d, want 3", res.Total)
	}
	// Non-recursive shows the root image and the sub folder card.
	res2 := archiveBrowse(BrowseRequest{Path: root, Limit: 100})
	if res2.Total != 2 || res2.Folders != 1 || res2.Images != 1 {
		t.Fatalf("flat total=%d folders=%d images=%d, want 2/1/1", res2.Total, res2.Folders, res2.Images)
	}
}

func TestSiblingAcrossArchives(t *testing.T) {
	// Inside a package, the sibling walk moves through the folder's
	// containers and folders in name order: enc.zip → sub → next package.
	dir := t.TempDir()
	write := func(name string, files map[string][]byte) {
		p := writeTestZip(t, files)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a-first.zip", map[string][]byte{"a.jpg": {0xFF, 0xD8}})
	write("c-third.zip", map[string][]byte{"c.jpg": {0xFF, 0xD8}})
	if err := os.Mkdir(filepath.Join(dir, "b-folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	// b-folder holds one picture so the walk lands there too.
	png := filepath.Join(dir, "b-folder", "x.jpg")
	if err := os.WriteFile(png, []byte{0xFF, 0xD8, 0xFF, 0xE0}, 0o644); err != nil {
		t.Fatal(err)
	}

	first := archiveRootPath(filepath.Join(dir, "a-first.zip"))
	// Forward from the first package lands on the folder.
	res := (FS{}).Sibling(first, 1, false)
	if !res.Found || !strings.EqualFold(res.Path, filepath.Join(dir, "b-folder")) {
		t.Fatalf("next after first = %v", res)
	}
	// Forward again lands on the third package's virtual root.
	res2 := (FS{}).Sibling(res.Path, 1, false)
	if !res2.Found || res2.Path != archiveRootPath(filepath.Join(dir, "c-third.zip")) {
		t.Fatalf("next after folder = %v", res2)
	}
	// Back from the third returns to the folder.
	res3 := (FS{}).Sibling(res2.Path, -1, false)
	if !res3.Found || !strings.EqualFold(res3.Path, filepath.Join(dir, "b-folder")) {
		t.Fatalf("prev from third = %v", res3)
	}
}

func TestRecursiveOverrideTriState(t *testing.T) {
	tr := &Tab{}
	// No override: the global setting answers.
	if tr.recursive(false) || !tr.recursive(true) {
		t.Fatal("nil override must follow the global")
	}
	// Overridden on: recursive even when the setting is off.
	tr.RecursiveOverride = &recursiveOverrideTrue
	if !tr.recursive(false) {
		t.Fatal("true override must force recursive")
	}
	// Overridden off: flat even when the setting is on.
	off := false
	tr.RecursiveOverride = &off
	if tr.recursive(true) {
		t.Fatal("false override must force flat")
	}
}

func TestFavoritesBreadcrumbHasNoRoot(t *testing.T) {
	// The favorites folder is a place of its own: the breadcrumb must not
	// invent a hierarchy above it, and the old volume fallback turned the
	// missing drive letter into a "/" crumb that opened the C:\ root.
	labels, paths := breadcrumbItems(favoritesPath, favoritesName)
	if len(labels) != 1 || labels[0] != favoritesName {
		t.Fatalf("labels = %v, want [%q]", labels, favoritesName)
	}
	if len(paths) != 1 || paths[0] != favoritesPath {
		t.Fatalf("paths = %v, want [%q]", paths, favoritesPath)
	}
	// A Windows path still gets its full trail.
	winLabels, _ := breadcrumbItems(`C:\Users\jaign\Pictures`, "")
	if len(winLabels) < 3 || winLabels[0] != "C:" {
		t.Fatalf("windows labels = %v", winLabels)
	}
}

func TestViewerPreloadSkipsAcrossArchives(t *testing.T) {
	// A package's neighbours are not prefetched: the decode would be keyed by
	// this browse's items while the viewer enters through its own listing,
	// and the cost used to sit on the UI thread.
	a := newViewTestApp()
	a.settings.Recursive = false

	// Build a real package and open it in the viewer.
	files := map[string][]byte{
		"a.jpg": {0xFF, 0xD8},
		"b.jpg": {0xFF, 0xD8},
	}
	p := writeTestZip(t, files)
	// Headless view tests have no window; the preload path still answers
	// through the items helper, which is what decides whether a neighbour is
	// queued at all.
	media := make([]*Item, 0)
	root := archiveRootPath(p)
	res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 10, Recursive: true})
	for _, it := range res.Items {
		media = append(media, it)
	}
	if len(media) != 2 {
		t.Fatalf("package items = %d, want 2", len(media))
	}
	// Point the tab at the package and ask for cross-folder neighbours.
	a.tabs = []*Tab{{Path: root, Name: "t", Loaded: true}}
	// The item list is what viewerPreloadItems walks; fill it from the browse.
	a.tabs[0].Items = media
	a.tabs[0].All = media
	out := a.preloadAcrossFolder(a.tabs[0], 1, 2)
	if len(out) != 0 {
		t.Fatalf("cross-package preload returned %d items, want 0", len(out))
	}
	// A plain folder still preloads across (the lightweight path stays).
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "x.jpg"), []byte{0xFF, 0xD8}, 0o644); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "y.jpg"), []byte{0xFF, 0xD8}, 0o644); err != nil {
		t.Fatal(err)
	}
	ft := &Tab{Path: folder, Loaded: true}
	ft.Items = []*Item{{ID: "x", Name: "x.jpg", Path: filepath.Join(folder, "x.jpg"), Kind: "image"}}
	ft.All = ft.Items
	got := a.preloadAcrossFolder(ft, 1, 2)
	if len(got) != 1 {
		t.Fatalf("cross-folder preload returned %d items, want 1", len(got))
	}
}

func TestArchiveIndexIsCached(t *testing.T) {
	// The same package is browsed repeatedly; the index must be read once and
	// reused until the file changes.
	forgetAllArchiveIndexes()
	files := map[string][]byte{
		"a.jpg":     {0xFF, 0xD8},
		"sub/b.png": {0x89, 0x50},
	}
	p := writeTestZip(t, files)

	opens := 0
	prev := archiveOpenFn
	archiveOpenFn = func(container string) (archiveReader, error) {
		opens++
		return prev(container)
	}
	defer func() {
		archiveOpenFn = prev
		forgetAllArchiveIndexes()
	}()

	root := archiveRootPath(p)
	for i := 0; i < 3; i++ {
		res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100, SkipDims: true})
		if res.Error != "" {
			t.Fatalf("browse %d error: %s", i, res.Error)
		}
	}
	if opens != 1 {
		t.Fatalf("container opened %d times for 3 browses, want 1", opens)
	}

	// A newer mtime invalidates: rewriting the file is a different package.
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	_ = (FS{}).Browse(BrowseRequest{Path: root, Limit: 100, SkipDims: true})
	if opens != 2 {
		t.Fatalf("container opened %d times after the file changed, want 2", opens)
	}
}

func TestArchiveSkipDimsLeavesSizesUnread(t *testing.T) {
	// Archive Browse never opens entries synchronously: dimensions arrive with
	// the visible card's thumbnail render or from persisted metadata. Both
	// SkipDims and the normal path must return zero dimensions for fresh items.
	forgetAllArchiveIndexes()
	defer forgetAllArchiveIndexes()
	jpegData := encodeTestJPEG(t, 64, 48, color.RGBA{200, 100, 50, 255})
	files := map[string][]byte{"a.jpg": jpegData, "b.jpg": jpegData}
	p := writeTestZip(t, files)
	root := archiveRootPath(p)

	skipped := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100, SkipDims: true})
	if skipped.Error != "" {
		t.Fatalf("browse error: %s", skipped.Error)
	}
	for _, it := range skipped.Items {
		if it.Kind == "image" && it.W != 0 {
			t.Fatalf("%s got dimensions %dx%d despite SkipDims", it.Name, it.W, it.H)
		}
	}
	// The normal path must be just as fast: dimensions are no longer probed
	// during Browse (the old fillDimsArchive opened every entry).
	full := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100})
	if full.Error != "" {
		t.Fatalf("browse error: %s", full.Error)
	}
	for _, it := range full.Items {
		if it.Kind == "image" && (it.W != 0 || it.H != 0) {
			t.Fatalf("%s got synchronous dimensions %dx%d from Browse", it.Name, it.W, it.H)
		}
	}
	// An explicit metadata probe still works and reports the real size.
	if len(full.Items) == 0 {
		t.Fatal("no items returned")
	}
	d := imageDims(full.Items[0].Path, full.Items[0].Mtime)
	if d.W != 64 || d.H != 48 {
		t.Fatalf("imageDims = %dx%d, want 64x48", d.W, d.H)
	}
}
