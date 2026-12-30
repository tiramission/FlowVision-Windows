package app

import (
	"image/color"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestArchivePersistentIndexAcrossRestart(t *testing.T) {
	prevDir := archiveIndexDir
	archiveIndexDir = t.TempDir()
	forgetAllArchiveIndexes()
	defer func() {
		archiveIndexDir = prevDir
		forgetAllArchiveIndexes()
	}()

	p := writeTestZip(t, map[string][]byte{
		"a.jpg":     {0xFF, 0xD8},
		"sub/b.png": {0x89, 0x50},
	})
	var opens atomic.Int64
	prevOpen := archiveOpenFn
	archiveOpenFn = func(container string) (archiveReader, error) {
		opens.Add(1)
		return prevOpen(container)
	}
	defer func() { archiveOpenFn = prevOpen }()

	root := archiveRootPath(p)
	res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100, SkipDims: true})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if got := opens.Load(); got != 1 {
		t.Fatalf("first browse opened container %d times, want 1", got)
	}

	// Simulate a restart: only the persistent archive-index directory and the
	// container remain; the in-memory cache and pooled readers are gone.
	forgetAllArchiveIndexes()
	res2 := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100, SkipDims: true})
	if res2.Error != "" {
		t.Fatalf("second browse error: %s", res2.Error)
	}
	if res2.Total != 2 {
		t.Fatalf("second browse total = %d, want 2", res2.Total)
	}
	if got := opens.Load(); got != 1 {
		t.Fatalf("disk index should avoid reopening container, opens=%d", got)
	}
	if st := snapshotArchiveStats(); st.DiskIndexHits == 0 {
		t.Fatal("persistent index hit was not recorded")
	}
}

func TestArchiveDimsPersistAcrossRestart(t *testing.T) {
	prevDir := archiveIndexDir
	archiveIndexDir = t.TempDir()
	forgetAllArchiveIndexes()
	defer func() {
		archiveIndexDir = prevDir
		forgetAllArchiveIndexes()
	}()
	resetArchiveStats()

	jpegData := encodeTestJPEG(t, 64, 48, color.RGBA{200, 100, 50, 255})
	p := writeTestZip(t, map[string][]byte{"photo.jpg": jpegData})
	root := archiveRootPath(p)
	var opens atomic.Int64
	prevOpen := archiveOpenFn
	archiveOpenFn = func(container string) (archiveReader, error) {
		opens.Add(1)
		return prevOpen(container)
	}
	defer func() { archiveOpenFn = prevOpen }()

	res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100})
	if res.Error != "" {
		t.Fatalf("browse error: %s", res.Error)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(res.Items))
	}
	it := res.Items[0]
	if it.W != 0 || it.H != 0 {
		t.Fatalf("fresh archive Browse returned sync dimensions %dx%d", it.W, it.H)
	}
	rendered, err := renderThumbArchive(it, 160)
	if err != nil {
		t.Fatalf("renderThumbArchive: %v", err)
	}
	if len(rendered.Data) == 0 || rendered.Dims.W != 64 || rendered.Dims.H != 48 {
		t.Fatalf("rendered dims = %dx%d data=%d, want 64x48", rendered.Dims.W, rendered.Dims.H, len(rendered.Data))
	}
	flushArchiveDimsCache()

	// Restart: the index and the dimensions both come from disk, so Browse
	// paints the correct aspect without opening the container at all.
	forgetAllArchiveIndexes()
	before := opens.Load()
	res2 := (FS{}).Browse(BrowseRequest{Path: root, Limit: 100})
	if res2.Error != "" {
		t.Fatalf("second browse error: %s", res2.Error)
	}
	if got := opens.Load(); got != before {
		t.Fatalf("cached browse reopened container: opens %d -> %d", before, got)
	}
	if len(res2.Items) != 1 || res2.Items[0].W != 64 || res2.Items[0].H != 48 {
		t.Fatalf("cached dims = %+v, want 64x48", res2.Items)
	}
	if st := snapshotArchiveStats(); st.DiskDimsHits == 0 {
		t.Fatal("persistent dims hit was not recorded")
	}
}

func TestArchiveIndexSingleFlight(t *testing.T) {
	forgetAllArchiveIndexes()
	defer forgetAllArchiveIndexes()

	p := writeTestZip(t, map[string][]byte{"a.jpg": {0xFF, 0xD8}})
	var opens atomic.Int64
	files := map[string][]byte{"a.jpg": {0xFF, 0xD8}}
	restore := stubArchiveOpen(func(container string) (archiveReader, error) {
		opens.Add(1)
		time.Sleep(40 * time.Millisecond)
		return &fakeArchiveReader{
			entries: []archiveEntry{{Name: "a.jpg", Size: 2}},
			files:   files,
		}, nil
	})
	defer restore()

	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			entries, err := archiveList(p)
			if err != nil {
				errCh <- err
				return
			}
			if len(entries) != 1 || entries[0].Name != "a.jpg" {
				errCh <- io.ErrUnexpectedEOF
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent archiveList failed: %v", err)
	}
	if got := opens.Load(); got != 1 {
		t.Fatalf("concurrent list opened container %d times, want 1", got)
	}
}

type entryCountingArchiveReader struct {
	fakeArchiveReader
	entryOpens *atomic.Int64
}

func (c *entryCountingArchiveReader) open(entry string) (io.ReadCloser, error) {
	c.entryOpens.Add(1)
	return c.fakeArchiveReader.open(entry)
}

func TestArchiveThumbnailOpensEntryOnce(t *testing.T) {
	forgetAllArchiveIndexes()
	defer forgetAllArchiveIndexes()

	jpegData := encodeTestJPEG(t, 64, 48, color.RGBA{10, 120, 220, 255})
	var entryOpens atomic.Int64
	restore := stubArchiveOpen(func(container string) (archiveReader, error) {
		base := &fakeArchiveReader{
			entries: []archiveEntry{{Name: "photo.jpg", Size: int64(len(jpegData)), ModTime: testModTime}},
			files:   map[string][]byte{"photo.jpg": jpegData},
		}
		return &entryCountingArchiveReader{fakeArchiveReader: *base, entryOpens: &entryOpens}, nil
	})
	defer restore()

	root := archiveRootPath(`C:\pics\single.zip`)
	it := &Item{
		ID: "photo", Name: "photo.jpg", Path: root + "/photo.jpg", Kind: "image",
		Ext: ".jpg", Size: int64(len(jpegData)), Mtime: testModTime.Unix(),
	}
	rendered, err := renderThumbArchive(it, 160)
	if err != nil {
		t.Fatalf("renderThumbArchive: %v", err)
	}
	if len(rendered.Data) == 0 {
		t.Fatal("no thumbnail data")
	}
	if rendered.Dims.W != 64 || rendered.Dims.H != 48 {
		t.Fatalf("dims = %dx%d, want 64x48", rendered.Dims.W, rendered.Dims.H)
	}
	if got := entryOpens.Load(); got != 1 {
		t.Fatalf("thumbnail opened archive entry %d times, want 1", got)
	}
}

func TestArchiveVideoThumbSkipsLargeEntry(t *testing.T) {
	before := snapshotArchiveStats()
	root := archiveRootPath(`C:\pics\big.zip`)
	it := &Item{
		ID: "movie", Name: "movie.mp4", Path: root + "/movie.mp4", Kind: "video",
		Ext: ".mp4", Size: archiveVideoThumbMaxBytes + 1,
	}
	if _, err := videoFrame(it, 160); err == nil {
		t.Fatal("large archive video should not extract a thumbnail")
	}
	after := snapshotArchiveStats()
	if after.VideoExtracts != before.VideoExtracts {
		t.Fatalf("large archive video was extracted: %d -> %d", before.VideoExtracts, after.VideoExtracts)
	}
}

func TestPrefetchSkipsArchiveEntries(t *testing.T) {
	prevThumb, prevPreview, prevSlots := thumbDir, previewDir, thumbSlots
	defer func() {
		thumbDir, previewDir, thumbSlots = prevThumb, prevPreview, prevSlots
	}()
	thumbDir = t.TempDir()
	previewDir = thumbDir
	thumbSlots = make(chan struct{}, 4)

	root := archiveRootPath(`C:\pics\a.zip`)
	archived := []*Item{
		{ID: "arc1", Name: "a.jpg", Path: root + "/a.jpg", Kind: "image", Ext: ".jpg", Size: 10},
		{ID: "arc2", Name: "clip.mp4", Path: root + "/clip.mp4", Kind: "video", Ext: ".mp4", Size: 10},
	}
	tab := &Tab{ID: 1, Path: t.TempDir(), Loaded: true, Gen: 1, All: archived, Items: archived}
	a := newPrefetchTestApp(t, tab)
	a.pumpThumbPrefetch(tab)
	if a.prefetchActive != 0 || len(a.thumbLoad) != 0 {
		t.Fatalf("recursive prefetch queued archive media: active=%d load=%d", a.prefetchActive, len(a.thumbLoad))
	}
	if task := a.thumbQueue.popNow(); task != nil {
		t.Fatalf("archive media task %q was queued", task.key)
	}

	archiveTab := &Tab{ID: 2, Path: root, Loaded: true, Gen: 1, All: archived, Items: archived}
	a2 := newPrefetchTestApp(t, archiveTab)
	a2.pumpThumbPrefetch(archiveTab)
	if a2.prefetchActive != 0 || len(a2.thumbLoad) != 0 {
		t.Fatalf("archive tab queued background fill: active=%d load=%d", a2.prefetchActive, len(a2.thumbLoad))
	}
}
