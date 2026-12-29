package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows/registry"
)

const (
	// appDataFolderName is the single per-user folder of setup installs, and
	// the folder name under %APPDATA% older installers used for settings.
	appDataFolderName = "FlowVision"
	// portableDataFolderName sits beside the executable of non-setup builds.
	portableDataFolderName = "data"
	// appUninstallKey matches mygo.json's identifier and the entry that the
	// MyGo installer writes to Settings > Apps.
	appUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\com.flowvision.windows`
)

// appDataDir is the resolved data directory, for logging and diagnostics.
// dataDirWarning records a portable folder that could not be used so it can be
// logged once the logger points at a usable folder.
var (
	appDataDir     string
	dataDirWarning string
)

// prepareDataDir points every MyGo per-user path at one directory before any
// of them is used:
//
//   - setup installs use %LOCALAPPDATA%\FlowVision and absorb the old
//     %APPDATA%\FlowVision files (settings, fonts, logs, credentials, window
//     state) on first start, so existing users keep their configuration;
//   - every other build is portable and uses "data" beside the executable, or
//     beside the working directory for temporary `go run` / `go test` binaries.
//
// Settings, fonts, logs, remote credentials, window state and the thumbnail /
// preview buckets all live below this directory.
func prepareDataDir() {
	exe, err := mygo.App.Path(mygo.PathExe)
	if err != nil {
		dataDirWarning = "locate executable: " + err.Error()
		return
	}
	localBase, err := os.UserCacheDir()
	if err != nil {
		dataDirWarning = "locate local app data: " + err.Error()
		return
	}
	wd, _ := os.Getwd()
	installLocation, _ := setupInstallLocation()
	root, installed := resolveDataDir(exe, installLocation, localBase, wd)
	if !installed {
		if err := os.MkdirAll(root, 0o755); err != nil {
			// The executable can sit in a read-only folder (Program Files, a
			// mounted image). Keep the app usable instead of starting without
			// writable settings or cache.
			fallback := filepath.Join(localBase, appDataFolderName)
			if mkErr := os.MkdirAll(fallback, 0o755); mkErr == nil {
				dataDirWarning = "cannot create portable data folder " + root + " (" + err.Error() + "); using " + fallback
				root = fallback
			} else {
				dataDirWarning = "cannot create data folder " + root + ": " + err.Error()
				return
			}
		}
	} else if err := os.MkdirAll(root, 0o755); err != nil {
		dataDirWarning = "cannot create data folder " + root + ": " + err.Error()
	}
	if installed {
		if roamingBase, err := os.UserConfigDir(); err == nil {
			migrateLegacyData(filepath.Join(roamingBase, appDataFolderName), root)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "logs"), 0o755); err != nil {
		dataDirWarning = "cannot create logs folder: " + err.Error()
	}
	applyDataPaths(root)
}

// resolveDataDir chooses the one data directory for this executable. A build is
// the setup version only when its directory is the InstallLocation registered
// for the app under HKCU\...\Uninstall\com.flowvision.windows; a copied folder
// or an extracted portable archive therefore stays portable.
func resolveDataDir(exe, installLocation, localBase, wd string) (root string, installed bool) {
	exeDir := executableDir(exe)
	if sameExecutableDir(installLocation, exeDir) {
		return filepath.Join(localBase, appDataFolderName), true
	}
	if isGoBuildTempDir(exeDir) && wd != "" {
		exeDir = wd
	}
	return filepath.Join(exeDir, portableDataFolderName), false
}

func executableDir(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe)
}

// isGoBuildTempDir reports whether dir is under the temporary tree where `go
// run` and `go test` place executables ($WORK/b001/exe).
func isGoBuildTempDir(dir string) bool {
	for d, i := dir, 0; i < 3; d, i = filepath.Dir(d), i+1 {
		if strings.HasPrefix(filepath.Base(d), "go-build") {
			return true
		}
	}
	return false
}

// setupInstallLocation reads the folder the MyGo installer registered for this
// app. A missing key or value means no setup install exists for this user.
func setupInstallLocation() (string, bool) {
	key, err := registry.OpenKey(registry.CURRENT_USER, appUninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer key.Close()
	location, _, err := key.GetStringValue("InstallLocation")
	if err != nil || strings.TrimSpace(location) == "" {
		return "", false
	}
	return location, true
}

func sameExecutableDir(location, dir string) bool {
	location = strings.Trim(strings.TrimSpace(location), `"`)
	if location == "" || !filepath.IsAbs(location) || !filepath.IsAbs(dir) {
		return false
	}
	location, dir = filepath.Clean(location), filepath.Clean(dir)
	if strings.EqualFold(location, dir) {
		return true
	}
	locInfo, locErr := os.Stat(location)
	dirInfo, dirErr := os.Stat(dir)
	return locErr == nil && dirErr == nil && os.SameFile(locInfo, dirInfo)
}

func applyDataPaths(root string) {
	appDataDir = root
	mygo.App.SetPath(mygo.PathUserData, root)
	mygo.App.SetPath(mygo.PathCache, root)
	mygo.App.SetPath(mygo.PathLogs, filepath.Join(root, "logs"))
}

// migrateLegacyData moves a pre-unification %APPDATA%\FlowVision tree into the
// unified data directory. Files already present in the new directory win;
// anything that cannot be moved stays in the legacy folder for a later retry.
func migrateLegacyData(legacy, root string) {
	legacy, root = filepath.Clean(legacy), filepath.Clean(root)
	if legacy == "" || root == "" || strings.EqualFold(legacy, root) {
		return
	}
	info, err := os.Stat(legacy)
	if err != nil || !info.IsDir() {
		return
	}
	mergeMoveTree(legacy, root)
	if entries, err := os.ReadDir(legacy); err == nil && len(entries) == 0 {
		_ = os.Remove(legacy)
	}
}

func mergeMoveTree(src, dst string) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
				if err := os.Rename(from, to); err == nil {
					continue
				}
			}
			if info, err := os.Stat(to); err == nil && info.IsDir() {
				mergeMoveTree(from, to)
				if rest, err := os.ReadDir(from); err == nil && len(rest) == 0 {
					_ = os.Remove(from)
				}
			}
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		moveLegacyFile(from, to)
	}
}

func moveLegacyFile(from, to string) bool {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return false
	}
	if err := os.Rename(from, to); err == nil {
		return true
	}
	// %APPDATA% and %LOCALAPPDATA% can live on different volumes when a
	// profile redirects one of them; copy then remove in that case.
	in, err := os.Open(from)
	if err != nil {
		return false
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return false
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(to)
		return false
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(to)
		return false
	}
	_ = os.Remove(from)
	return true
}
