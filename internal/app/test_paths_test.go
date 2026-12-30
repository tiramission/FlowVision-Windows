package app

import (
	"os"
	"path/filepath"
)

// repoPath resolves a path relative to the repository root so tests can open
// resources/ and testdata/ wherever `go test` runs the package.
func repoPath(parts ...string) string {
	dir, err := os.Getwd()
	if err == nil {
		for {
			if st, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !st.IsDir() {
				all := append([]string{dir}, parts...)
				return filepath.Join(all...)
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return filepath.Join(parts...)
}
