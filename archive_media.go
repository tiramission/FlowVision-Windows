package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Media Foundation plays files, not streams: a zip entry's deflate stream has
// no length and cannot seek, and the player needs both. Archive video is
// therefore extracted to a temporary file, played or probed from there, and
// the file is deleted when its reader is done. Images never take this path —
// they decode from the stream directly.
//
// Every caller gets its own copy: thumbnail workers run concurrently, and a
// shared file would be swapped out from under a ffmpeg that is still reading
// it. The cost is bounded by how many archive videos are on screen at once.

var archiveVideoMu sync.Mutex
var archiveVideoLive = map[string]string{} // temp path -> vpath

// archiveVideoExtract writes one entry to a temporary file. cleanup deletes
// it; the caller must run it exactly once when done reading.
func archiveVideoExtract(vpath string) (path string, cleanup func(), err error) {
	_, entry, err := archiveParts(vpath)
	if err != nil || entry == "" {
		return "", nil, fmt.Errorf("不是压缩包内的文件")
	}
	src, err := archiveStream(vpath)
	if err != nil {
		return "", nil, err
	}
	defer src.Close()

	tmp, err := os.CreateTemp("", archiveVideoPrefix+"*"+strings.ToLower(filepath.Ext(entry)))
	if err != nil {
		return "", nil, err
	}
	name := tmp.Name()
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		_ = os.Remove(name)
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return "", nil, err
	}
	archiveVideoMu.Lock()
	archiveVideoLive[name] = vpath
	archiveVideoMu.Unlock()
	return name, func() {
		archiveVideoMu.Lock()
		delete(archiveVideoLive, name)
		archiveVideoMu.Unlock()
		_ = os.Remove(name)
	}, nil
}

// dropArchiveVideos deletes every extraction still alive: the viewer closed
// and no card is decoding, so nothing should outlive this moment.
func dropArchiveVideos() {
	archiveVideoMu.Lock()
	paths := make([]string, 0, len(archiveVideoLive))
	for p := range archiveVideoLive {
		paths = append(paths, p)
	}
	archiveVideoLive = map[string]string{}
	archiveVideoMu.Unlock()
	for _, p := range paths {
		_ = os.Remove(p)
	}
}

const archiveVideoPrefix = "flowvision-archive-"

// archiveEntryExtract writes one entry to a temporary file and returns its
// path, leaving the file in place. Unlike archiveVideoExtract there is no
// cleanup handle: the file is handed to another program (the shell's default
// handler, or the clipboard) that reads it on its own schedule, so the copy
// has to outlive this call. Files are named after the entry so the receiving
// application shows a sensible title, and the whole set is dropped when the
// app exits.
func archiveEntryExtract(vpath string) (string, error) {
	_, entry, err := archiveParts(vpath)
	if err != nil || entry == "" {
		return "", fmt.Errorf("不是压缩包内的文件")
	}
	src, err := archiveStream(vpath)
	if err != nil {
		return "", err
	}
	defer src.Close()

	dir, err := os.MkdirTemp("", archiveEntryPrefix+"*")
	if err != nil {
		return "", err
	}
	// The entry's own name is the last segment: the path inside the package
	// must not become a directory tree under %TEMP%.
	name := entry
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if name == "" || name == "." || name == ".." {
		name = "entry"
	}
	path := filepath.Join(dir, filepath.Base(name))
	f, err := os.Create(path)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		_ = os.RemoveAll(dir)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	archiveEntryMu.Lock()
	archiveEntryDirs[dir] = vpath
	archiveEntryMu.Unlock()
	return path, nil
}

var archiveEntryMu sync.Mutex
var archiveEntryDirs = map[string]string{} // temp dir -> vpath

// dropArchiveEntryCopies deletes every extracted entry copy. Called when the
// app exits; the files exist only to be handed to another program.
func dropArchiveEntryCopies() {
	archiveEntryMu.Lock()
	dirs := make([]string, 0, len(archiveEntryDirs))
	for d := range archiveEntryDirs {
		dirs = append(dirs, d)
	}
	archiveEntryDirs = map[string]string{}
	archiveEntryMu.Unlock()
	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}

const archiveEntryPrefix = "flowvision-entry-"
