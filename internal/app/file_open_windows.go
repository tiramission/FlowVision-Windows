//go:build windows

package app

import (
	"os"

	"golang.org/x/sys/windows"
)

// openFileSharedDelete opens a read-only handle that also allows delete and
// rename sharing. A pooled archive reader keeps its file handle open between
// operations; without FILE_SHARE_DELETE, Windows would refuse to delete or
// replace that archive (and TempDir cleanup in tests would fail).
func openFileSharedDelete(name string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(
		p,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	return os.NewFile(uintptr(h), name), nil
}
