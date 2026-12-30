package app

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// 合成压缩包基准。所有内容在 b.TempDir() 里现场生成，不依赖私有照片或
// testdata/，默认测试路径也不会执行这些 Benchmark。

func benchJPEG(b *testing.B, w, h int, seed byte) []byte {
	b.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*3 + int(seed)) % 256),
				G: uint8((y*5 + int(seed)*2) % 256),
				B: uint8((x + y + int(seed)*3) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 84}); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

func benchZip(b *testing.B, jpegData []byte, count int, folders int) string {
	b.Helper()
	p := filepath.Join(b.TempDir(), "synthetic.zip")
	f, err := os.Create(p)
	if err != nil {
		b.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i := 0; i < count; i++ {
		folder := ""
		if folders > 1 {
			folder = "dir" + string(rune('a'+i%folders)) + "/"
		}
		w, err := zw.Create(folder + "img-" + itoaBench(i) + ".jpg")
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write(jpegData); err != nil {
			b.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	return p
}

func itoaBench(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func BenchmarkArchiveBrowseWarm(b *testing.B) {
	forgetAllArchiveIndexes()
	defer forgetAllArchiveIndexes()
	prevDir := archiveIndexDir
	archiveIndexDir = ""
	defer func() { archiveIndexDir = prevDir }()

	jpegData := benchJPEG(b, 640, 480, 1)
	p := benchZip(b, jpegData, 2000, 8)
	root := archiveRootPath(p)
	// Warm the in-memory index before timing the repeated Browse path.
	if res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 1000, Recursive: true, SkipDims: true}); res.Error != "" {
		b.Fatalf("warm browse: %s", res.Error)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := (FS{}).Browse(BrowseRequest{Path: root, Limit: 1000, Recursive: true, SkipDims: true})
		if res.Error != "" || res.Total != 1000 {
			b.Fatalf("browse: total=%d err=%s", res.Total, res.Error)
		}
	}
}

func BenchmarkArchiveIndexCold(b *testing.B) {
	prevDir := archiveIndexDir
	archiveIndexDir = ""
	defer func() { archiveIndexDir = prevDir }()
	defer forgetAllArchiveIndexes()

	jpegData := benchJPEG(b, 640, 480, 2)
	p := benchZip(b, jpegData, 2000, 8)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		forgetAllArchiveIndexes()
		if _, err := archiveList(p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkArchiveThumbImageZip(b *testing.B) {
	forgetAllArchiveIndexes()
	defer forgetAllArchiveIndexes()
	prevDir := archiveIndexDir
	archiveIndexDir = ""
	defer func() { archiveIndexDir = prevDir }()

	jpegData := benchJPEG(b, 1280, 960, 3)
	p := benchZip(b, jpegData, 8, 1)
	root := archiveRootPath(p)
	it := &Item{
		ID: "bench", Name: "img-0.jpg", Path: root + "/img-0.jpg", Kind: "image",
		Ext: ".jpg", Size: int64(len(jpegData)), Mtime: testModTime.Unix(),
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rendered, err := renderThumbArchive(it, 220)
		if err != nil || len(rendered.Data) == 0 {
			b.Fatalf("renderThumbArchive: %v", err)
		}
	}
}
