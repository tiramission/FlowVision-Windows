package main

import (
	"os"
	"path/filepath"
	"testing"
)

// 压缩包条目能被解出来交给外部程序，文件名保留条目名。
func TestArchiveEntryExtract(t *testing.T) {
	files := map[string][]byte{
		"sub/photo.jpg": {0xFF, 0xD8, 0xFF, 0xE0, 'x', 'y'},
	}
	p := writeTestZip(t, files)
	vpath := archiveRootPath(p) + "/sub/photo.jpg"

	out, err := archiveEntryExtract(vpath)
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

	a, err := archiveEntryExtract(root + "/a.jpg")
	if err != nil {
		t.Fatalf("extract a: %v", err)
	}
	b, err := archiveEntryExtract(root + "/b.jpg")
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
	out, err := archiveEntryExtract(archiveRootPath(p) + "/a.jpg")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	dropArchiveEntryCopies()
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("extracted copy still on disk: %v", err)
	}
}
