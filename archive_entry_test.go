package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// 压缩包条目能被复制出来交给外部程序，文件名保留条目名。
func TestArchiveEntryExtract(t *testing.T) {
	files := map[string][]byte{
		"sub/photo.jpg": {0xFF, 0xD8, 0xFF, 0xE0, 'x', 'y'},
	}
	p := writeTestZip(t, files)
	vpath := archiveRootPath(p) + "/sub/photo.jpg"

	out, err := streamToTemp(vpath)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	defer dropArchiveEntryCopies()

	if base := filepath.Base(out); base != "photo.jpg" {
		t.Fatalf("extracted name = %q, want photo.jpg", base)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != string(files["sub/photo.jpg"]) {
		t.Fatalf("content mismatch: %q", data)
	}
}

// 解出来的副本不会因为下一次解压而消失。
func TestArchiveEntryCopiesAreIndependent(t *testing.T) {
	files := map[string][]byte{"a.jpg": {1, 2, 3}, "b.jpg": {4, 5, 6}}
	p := writeTestZip(t, files)
	root := archiveRootPath(p)
	defer dropArchiveEntryCopies()

	a, err := streamToTemp(root + "/a.jpg")
	if err != nil {
		t.Fatalf("extract a: %v", err)
	}
	b, err := streamToTemp(root + "/b.jpg")
	if err != nil {
		t.Fatalf("extract b: %v", err)
	}
	if a == b {
		t.Fatal("two entries shared one extracted file")
	}
	if data, err := os.ReadFile(a); err != nil || string(data) != string(files["a.jpg"]) {
		t.Fatalf("a was clobbered: %q err=%v", data, err)
	}
}

// dropArchiveEntryCopies 之后文件确实没了。
func TestDropArchiveEntryCopies(t *testing.T) {
	p := writeTestZip(t, map[string][]byte{"a.jpg": {1}})
	out, err := streamToTemp(archiveRootPath(p) + "/a.jpg")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	dropArchiveEntryCopies()
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("extracted copy still on disk: %v", err)
	}
}

// 远程路径同样能复制出来：smb:// 没有本地文件，但内容读得到。
func TestStreamToTempRemote(t *testing.T) {
	payload := []byte{9, 8, 7, 6, 5}
	prev := remoteOpenFn
	remoteOpenFn = func(ctx context.Context, p string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(payload)), nil
	}
	t.Cleanup(func() {
		remoteOpenFn = prev
		dropArchiveEntryCopies()
	})

	out, err := streamToTemp(`smb://server/share/photos/pic.jpg`)
	if err != nil {
		t.Fatalf("streamToTemp: %v", err)
	}
	if base := filepath.Base(out); base != "pic.jpg" {
		t.Fatalf("name = %q, want pic.jpg", base)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("content = %v, want %v", data, payload)
	}
}

// tempBaseName 只取最后一段，不会在 %TEMP% 下重建目录树。
func TestTempBaseName(t *testing.T) {
	cases := map[string]string{
		`archive://C:\a.zip/dir/photo.jpg`: "photo.jpg",
		`smb://server/share/dir/pic.png`:   "pic.png",
		`C:\pics\a.jpg`:                    "a.jpg",
		`archive://C:\a.zip/`:              "entry",
	}
	for in, want := range cases {
		if got := tempBaseName(in); got != want {
			t.Fatalf("tempBaseName(%q) = %q, want %q", in, got, want)
		}
	}
}

// 远程图片走「打开」时会被复制到临时文件，内容一致，名字保留。
func TestRemoteStreamCopiesToTemp(t *testing.T) {
	payload := []byte{0xFF, 0xD8, 'r', 'e', 'm'}
	prev := remoteOpenFn
	remoteOpenFn = func(ctx context.Context, p string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(payload)), nil
	}
	t.Cleanup(func() {
		remoteOpenFn = prev
		dropArchiveEntryCopies()
	})

	out, err := streamToTemp(`webdav://host/dav/photo.jpg`)
	if err != nil {
		t.Fatalf("streamToTemp: %v", err)
	}
	if filepath.Base(out) != "photo.jpg" {
		t.Fatalf("name = %q", filepath.Base(out))
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("content = %v", got)
	}
}
