//go:build windows

package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestWICThumbBytesUsesScaledDecode(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3000, 2000))
	for y := 0; y < 2000; y++ {
		for x := 0; x < 3000; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 7 % 256),
				G: uint8(y * 5 % 256),
				B: uint8((x + y) * 3 % 256),
				A: 255,
			})
		}
	}
	var src bytes.Buffer
	if err := jpeg.Encode(&src, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatal(err)
	}

	before := wicScaledDecodes.Load()
	rendered, err := wicThumbBytes(src.Bytes(), dimInfo{W: 3000, H: 2000, Orient: 1}, 220)
	if err != nil {
		t.Fatalf("wicThumbBytes: %v", err)
	}
	if wicScaledDecodes.Load() == before {
		t.Fatal("memory-stream WIC decode did not use the scaled transform")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(rendered.Data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Height != 220 {
		t.Fatalf("card height = %d, want 220", cfg.Height)
	}
}

func TestArchiveThumbnailUsesWICMemoryStream(t *testing.T) {
	forgetAllArchiveIndexes()
	defer forgetAllArchiveIndexes()

	// Build a clean gradient JPEG large enough to trigger DCT scaling.
	img := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1600; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 5 % 256),
				G: uint8(y * 7 % 256),
				B: uint8((x + y) * 3 % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	restore := stubArchiveOpen(func(container string) (archiveReader, error) {
		return &fakeArchiveReader{
			entries: []archiveEntry{{Name: "big.jpg", Size: int64(len(data)), ModTime: testModTime}},
			files:   map[string][]byte{"big.jpg": data},
		}, nil
	})
	defer restore()

	root := archiveRootPath(`C:\pics\wic.zip`)
	it := &Item{
		ID: "big", Name: "big.jpg", Path: root + "/big.jpg", Kind: "image",
		Ext: ".jpg", Size: int64(len(data)), Mtime: testModTime.Unix(),
	}
	before := wicScaledDecodes.Load()
	rendered, err := renderThumbArchive(it, 220)
	if err != nil {
		t.Fatalf("renderThumbArchive: %v", err)
	}
	if rendered.Dims.W != 1600 || rendered.Dims.H != 1200 {
		t.Fatalf("dims = %dx%d, want 1600x1200", rendered.Dims.W, rendered.Dims.H)
	}
	if wicScaledDecodes.Load() == before {
		t.Fatal("archive thumbnail did not take the WIC memory-stream scaled path")
	}
	if len(rendered.Data) == 0 {
		t.Fatal("no card produced")
	}
}
