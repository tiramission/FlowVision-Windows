//go:build !windows

package app

import "os"

func openFileSharedDelete(name string) (*os.File, error) {
	return os.Open(name)
}
