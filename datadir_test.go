package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func writeDataTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readDataTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestResolveDataDirPortableBesideExecutable(t *testing.T) {
	exeDir := t.TempDir()
	exe := filepath.Join(exeDir, "FlowVision.exe")
	writeDataTestFile(t, exe, "exe")
	localBase := filepath.Join(t.TempDir(), "LocalAppData")
	root, installed := resolveDataDir(exe, "", localBase, t.TempDir())
	if installed {
		t.Fatal("a build outside the installer location must be portable")
	}
	if want := filepath.Join(exeDir, "data"); root != want {
		t.Fatalf("portable root = %q, want %q", root, want)
	}
}

func TestResolveDataDirSetupUsesLocalFlowVision(t *testing.T) {
	exeDir := t.TempDir()
	exe := filepath.Join(exeDir, "FlowVision.exe")
	writeDataTestFile(t, exe, "exe")
	localBase := filepath.Join(t.TempDir(), "LocalAppData")
	// InstallLocation is written by NSIS; tolerate quotes and case like MyGo's
	// own uninstall-entry check does.
	location := `"` + strings.ToUpper(exeDir) + `"`
	root, installed := resolveDataDir(exe, location, localBase, t.TempDir())
	if !installed {
		t.Fatal("the registered install location must select the setup data directory")
	}
	if want := filepath.Join(localBase, appDataFolderName); root != want {
		t.Fatalf("setup root = %q, want %q", root, want)
	}
	// A copied folder is no longer at InstallLocation and stays portable.
	otherDir := t.TempDir()
	otherExe := filepath.Join(otherDir, "FlowVision.exe")
	writeDataTestFile(t, otherExe, "exe")
	root, installed = resolveDataDir(otherExe, location, localBase, t.TempDir())
	if installed || root != filepath.Join(otherDir, "data") {
		t.Fatalf("copied executable resolved to %q installed=%v, want portable data", root, installed)
	}
}

func TestResolveDataDirGoRunUsesWorkingDirectory(t *testing.T) {
	wd := t.TempDir()
	work := filepath.Join(t.TempDir(), "go-build12345", "b001", "exe")
	exe := filepath.Join(work, "flowvision.exe")
	writeDataTestFile(t, exe, "exe")
	root, installed := resolveDataDir(exe, "", t.TempDir(), wd)
	if installed {
		t.Fatal("go run binary must not be treated as setup")
	}
	if want := filepath.Join(wd, portableDataFolderName); root != want {
		t.Fatalf("go run root = %q, want %q", root, want)
	}
}

func TestMigrateLegacyDataMovesEverythingIntoUnifiedRoot(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "Roaming", appDataFolderName)
	root := filepath.Join(base, "Local", appDataFolderName)
	writeDataTestFile(t, filepath.Join(legacy, "settings.json"), `{"theme":"dark"}`)
	writeDataTestFile(t, filepath.Join(legacy, "remote-credentials.json"), "sealed")
	writeDataTestFile(t, filepath.Join(legacy, "window-state.json"), `{"main":{}}`)
	writeDataTestFile(t, filepath.Join(legacy, "fonts", "custom.ttf"), "font")
	writeDataTestFile(t, filepath.Join(legacy, "logs", "flowvision.log"), "old log")
	// The old cache root is already the unified root; it must stay in place.
	writeDataTestFile(t, filepath.Join(root, "thumbs", "cached.jpg"), "thumb")
	writeDataTestFile(t, filepath.Join(root, "previews", "preview.jpg"), "preview")

	migrateLegacyData(legacy, root)

	for path, want := range map[string]string{
		filepath.Join(root, "settings.json"):           `{"theme":"dark"}`,
		filepath.Join(root, "remote-credentials.json"): "sealed",
		filepath.Join(root, "window-state.json"):       `{"main":{}}`,
		filepath.Join(root, "fonts", "custom.ttf"):     "font",
		filepath.Join(root, "logs", "flowvision.log"):  "old log",
		filepath.Join(root, "thumbs", "cached.jpg"):    "thumb",
		filepath.Join(root, "previews", "preview.jpg"): "preview",
	} {
		if got := readDataTestFile(t, path); got != want {
			t.Fatalf("%s = %q, want %q", path, got, want)
		}
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("empty legacy folder was left behind: %v", err)
	}
}

func TestMigrateLegacyDataKeepsNewerFilesOnConflict(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "Roaming", appDataFolderName)
	root := filepath.Join(base, "Local", appDataFolderName)
	writeDataTestFile(t, filepath.Join(legacy, "settings.json"), "legacy settings")
	writeDataTestFile(t, filepath.Join(legacy, "fonts", "same.ttf"), "legacy font")
	writeDataTestFile(t, filepath.Join(legacy, "fonts", "extra.ttf"), "extra font")
	writeDataTestFile(t, filepath.Join(root, "settings.json"), "current settings")
	writeDataTestFile(t, filepath.Join(root, "fonts", "same.ttf"), "current font")

	migrateLegacyData(legacy, root)

	if got := readDataTestFile(t, filepath.Join(root, "settings.json")); got != "current settings" {
		t.Fatalf("existing settings overwritten: %q", got)
	}
	if got := readDataTestFile(t, filepath.Join(root, "fonts", "same.ttf")); got != "current font" {
		t.Fatalf("existing font overwritten: %q", got)
	}
	if got := readDataTestFile(t, filepath.Join(root, "fonts", "extra.ttf")); got != "extra font" {
		t.Fatalf("non-conflicting font not migrated: %q", got)
	}
	if got := readDataTestFile(t, filepath.Join(legacy, "settings.json")); got != "legacy settings" {
		t.Fatalf("conflicting legacy file should remain untouched, got %q", got)
	}
}

func TestApplyDataPathsSharesOneRoot(t *testing.T) {
	root := t.TempDir()
	prevDir := appDataDir
	t.Cleanup(func() {
		appDataDir = prevDir
		for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathCache, mygo.PathLogs} {
			mygo.App.SetPath(name, "")
		}
	})
	applyDataPaths(root)

	userData, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		t.Fatal(err)
	}
	logs, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		t.Fatal(err)
	}
	if userData != root || cache != root {
		t.Fatalf("userData=%q cache=%q, want both %q", userData, cache, root)
	}
	if want := filepath.Join(root, "logs"); logs != want {
		t.Fatalf("logs=%q, want %q", logs, want)
	}
	if appDataDir != root {
		t.Fatalf("appDataDir=%q, want %q", appDataDir, root)
	}
}
