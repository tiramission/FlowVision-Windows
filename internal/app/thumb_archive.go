package app

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"io"
)

// archiveWICMaxBytes bounds the copy of one compressed archive entry handed
// to WIC's in-memory decoder. Entries at or below this size are read once into
// memory: dimensions, EXIF and the scaled decode all come from that copy.
// Bigger entries keep the bounded-memory streaming Go path.
const archiveWICMaxBytes = 64 << 20

// renderThumbArchive decodes one image inside an archive in a single pass.
// Previously a card opened the container three times (imageDims, image.Decode
// via openItemFile, and a preview's readExif) and decoded the full-resolution
// pixels with the pure Go codec. Now:
//   - one archive stream per card;
//   - dimensions and EXIF come from the same prefix;
//   - a sufficiently large EXIF thumbnail answers immediately;
//   - WIC gets a memory stream for a DCT-scaled decode on Windows, with the
//     pure Go decoder as fallback from the very same bytes;
//   - discovered dimensions are cached in memory and on disk for later browses.
func renderThumbArchive(it *Item, size int) (thumbRender, error) {
	if it == nil {
		return thumbRender{}, fmt.Errorf("empty archive item")
	}
	archiveStatsAdd(&archiveStats.thumbRenders, 1)

	if it.Size > 0 && it.Size <= archiveWICMaxBytes {
		rc, err := archiveStream(it.Path)
		if err != nil {
			return thumbRender{}, err
		}
		data, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			return thumbRender{}, readErr
		}
		return renderArchiveImageBytes(it, data, size)
	}

	// Large entry (or unknown size): stream the prefix and then the rest
	// without holding the whole compressed file in memory.
	rc, err := archiveStream(it.Path)
	if err != nil {
		return thumbRender{}, err
	}
	defer rc.Close()
	head, err := io.ReadAll(io.LimitReader(rc, archiveHeadBytes))
	if err != nil {
		return thumbRender{}, err
	}
	d := probeDimsFromHead(head, it.Path)
	if d.W > 0 {
		storeArchiveDims(it, d)
	}
	if r, err := embeddedRenderFromHead(it, head, d, size); err == nil {
		r.Dims = d
		return r, nil
	}
	if d.W > 0 && d.H > 0 && d.W*d.H > 150_000_000 {
		return thumbRender{}, fmt.Errorf("image too large to thumbnail")
	}
	src, _, err := image.Decode(io.MultiReader(bytes.NewReader(head), rc))
	if err != nil {
		return thumbRender{}, err
	}
	if d.W <= 0 || d.H <= 0 {
		d = dimInfo{W: src.Bounds().Dx(), H: src.Bounds().Dy()}
	}
	if d.W*d.H > 150_000_000 {
		return thumbRender{}, fmt.Errorf("image too large to thumbnail")
	}
	storeArchiveDims(it, d)
	return encodeArchiveThumb(src, d, size)
}

func renderArchiveImageBytes(it *Item, data []byte, size int) (thumbRender, error) {
	head := data
	if len(head) > archiveHeadBytes {
		head = head[:archiveHeadBytes]
	}
	d := probeDimsFromHead(head, it.Path)
	if d.W > 0 {
		storeArchiveDims(it, d)
	}
	if r, err := embeddedRenderFromHead(it, head, d, size); err == nil {
		if d.W > 0 {
			r.Dims = d
		}
		return r, nil
	}

	// WIC can decode directly from the compressed bytes and use DCT scaling
	// for JPEG. It is tried first when dimensions are known; unusual formats
	// fall through to the Go decoder on the same byte slice.
	if d.W > 0 && d.H > 0 {
		if r, err := wicThumbBytes(data, d, size); err == nil && len(r.Data) > 0 {
			r.Dims = d
			return r, nil
		}
		if d.W*d.H > 150_000_000 {
			return thumbRender{}, fmt.Errorf("image too large to thumbnail")
		}
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return thumbRender{}, err
	}
	if d.W <= 0 || d.H <= 0 {
		d = dimInfo{W: src.Bounds().Dx(), H: src.Bounds().Dy()}
	}
	if d.W*d.H > 150_000_000 {
		return thumbRender{}, fmt.Errorf("image too large to thumbnail")
	}
	storeArchiveDims(it, d)
	return encodeArchiveThumb(src, d, size)
}

func encodeArchiveThumb(src image.Image, d dimInfo, size int) (thumbRender, error) {
	dst := thumbnailImage(src, d, size)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 84}); err != nil {
		return thumbRender{}, err
	}
	return thumbRender{Data: buf.Bytes(), Img: dst, Dims: d}, nil
}

func storeArchiveDims(it *Item, d dimInfo) {
	if it == nil || d.W <= 0 || d.H <= 0 {
		return
	}
	dimCache.Store(dimKey{it.Path, it.Mtime}, d)
	if container, entry, err := archiveParts(it.Path); err == nil {
		rememberArchiveDim(container, entry, d)
	}
}
