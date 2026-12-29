package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The interface fonts and where they come from:
//
//   - the app ships LXGW Neo XiHei under resources/fonts (IPA Font License
//     1.0, used unmodified and under its own name), which is the default;
//   - the settings page lets the reader pick the system font or any imported
//     font, and import .ttf/.otf/.ttc files into the user data fonts/ folder.
//
// Every file is registered under the family its own name table declares, so a
// file can be replaced or deleted without a code change. A preference of ""
// means the shipped default, "system" the platform's own font, and any other
// value a family name. A missing system family falls back in DirectWrite; an
// imported family that disappeared is treated the same way.

// fontPreferenceSystem selects the platform's interface font.
const fontPreferenceSystem = "system"

type importedInterfaceFont struct {
	Family string
	Path   string
}

var (
	interfaceFontMu      sync.Mutex
	interfaceFontName    string
	interfaceFontFile    []string
	defaultFontFamily    string
	importedFontList     []importedInterfaceFont
	registeredFontLookup = map[string]string{} // lowercased family -> canonical family
)

// interfaceFont is the family the interface should use, or "" for the
// platform's own font.
func interfaceFont() string {
	interfaceFontMu.Lock()
	defer interfaceFontMu.Unlock()
	return interfaceFontName
}

func setInterfaceFont(name string) {
	interfaceFontMu.Lock()
	interfaceFontName = name
	interfaceFontMu.Unlock()
}

// defaultInterfaceFont is the family shipped with the app (the first font in
// resources/fonts), or "" when the build ships none.
func defaultInterfaceFont() string {
	interfaceFontMu.Lock()
	defer interfaceFontMu.Unlock()
	return defaultFontFamily
}

// interfaceFontFiles is what the app registered, for the about window and for
// diagnostics.
func interfaceFontFiles() []string {
	interfaceFontMu.Lock()
	defer interfaceFontMu.Unlock()
	return append([]string(nil), interfaceFontFile...)
}

// importedInterfaceFonts lists the fonts imported into the user data fonts/
// folder, so the settings dialog can offer and remove them.
func importedInterfaceFonts() []importedInterfaceFont {
	interfaceFontMu.Lock()
	defer interfaceFontMu.Unlock()
	return append([]importedInterfaceFont(nil), importedFontList...)
}

func registeredInterfaceFontFamily(family string) (string, bool) {
	interfaceFontMu.Lock()
	defer interfaceFontMu.Unlock()
	name, ok := registeredFontLookup[strings.ToLower(strings.TrimSpace(family))]
	return name, ok
}

func rememberInterfaceFontFamily(family string) {
	interfaceFontMu.Lock()
	registeredFontLookup[strings.ToLower(strings.TrimSpace(family))] = family
	interfaceFontMu.Unlock()
}

func forgetInterfaceFontFamily(family string) {
	interfaceFontMu.Lock()
	delete(registeredFontLookup, strings.ToLower(strings.TrimSpace(family)))
	interfaceFontMu.Unlock()
}

// resolveInterfaceFontPreference turns a stored preference into the family
// passed to the theme: "" is the shipped default, "system" is the platform
// font, and any other value a family the app or the system provides.
func resolveInterfaceFontPreference(pref string) string {
	pref = strings.TrimSpace(pref)
	switch pref {
	case "":
		return defaultInterfaceFont()
	case fontPreferenceSystem:
		return ""
	}
	if family, ok := registeredInterfaceFontFamily(pref); ok {
		return family
	}
	return pref
}

// fontSearchDirs lists where shipped fonts live: fonts/ in the app's resource
// directory, which is the repository's resources/fonts under `go test` and the
// executable's fonts/ once built by `mygo build`.
func fontSearchDirs() []string {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil || dir == "" {
		return nil
	}
	return []string{filepath.Join(dir, "fonts")}
}

// importedFontDir is where fonts imported from the settings page live:
// FlowVision/fonts in the user data directory (%AppData%\FlowVision on
// Windows), read again on every launch.
func importedFontDir() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "fonts")
}

// loadInterfaceFonts registers every font file in dirs under the family it
// declares and returns the paths it could register. The first font registered
// becomes the interface font.
func loadInterfaceFonts(dirs []string) []string {
	var loaded []string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !isFontFile(e.Name()) {
				continue
			}
			path := filepath.Join(dir, e.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				logf("font %s: %v", e.Name(), err)
				continue
			}
			family := fontFamilyName(data)
			if family == "" {
				logf("font %s: no family name", e.Name())
				continue
			}
			existing, dup := registeredInterfaceFontFamily(family)
			if !dup {
				if err := ui.RegisterFont(data, family); err != nil {
					logf("font %s: %v", e.Name(), err)
					continue
				}
				rememberInterfaceFontFamily(family)
				existing = family
			}
			loaded = append(loaded, path)
			interfaceFontMu.Lock()
			if defaultFontFamily == "" {
				defaultFontFamily = existing
			}
			if interfaceFontName == "" {
				interfaceFontName = existing
			}
			interfaceFontMu.Unlock()
		}
	}
	return loaded
}

// loadImportedInterfaceFonts registers the fonts in dir (the user data fonts/
// folder) and lists them as removable imports. Families already provided by
// the app are skipped; a copy left in the import folder cannot shadow the
// shipped font.
func loadImportedInterfaceFonts(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var loaded []string
	for _, e := range entries {
		if e.IsDir() || !isFontFile(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			logf("font %s: %v", e.Name(), err)
			continue
		}
		family := fontFamilyName(data)
		if family == "" {
			logf("font %s: no family name", e.Name())
			continue
		}
		if existing, dup := registeredInterfaceFontFamily(family); dup {
			logf("font %s: family %q is already registered", e.Name(), existing)
			continue
		}
		if err := ui.RegisterFont(data, family); err != nil {
			logf("font %s: %v", e.Name(), err)
			continue
		}
		rememberInterfaceFontFamily(family)
		interfaceFontMu.Lock()
		importedFontList = append(importedFontList, importedInterfaceFont{Family: family, Path: path})
		interfaceFontMu.Unlock()
		loaded = append(loaded, path)
	}
	return loaded
}

func isFontFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ttf", ".otf", ".ttc":
		return true
	}
	return false
}

// initFonts registers the shipped and imported fonts before any window exists,
// so the first frame already uses the saved preference.
func initFonts() {
	var loaded []string
	loaded = append(loaded, loadInterfaceFonts(fontSearchDirs())...)
	if dir := importedFontDir(); dir != "" {
		loaded = append(loaded, loadImportedInterfaceFonts(dir)...)
	}
	interfaceFontMu.Lock()
	interfaceFontFile = loaded
	interfaceFontMu.Unlock()
	setInterfaceFont(resolveInterfaceFontPreference(getSettings().InterfaceFont))
}

// importFontErrors joins several failed files into one user-facing message.
func importFontErrors(errs []string) error {
	if len(errs) == 0 {
		return nil
	}
	return errors.New(strings.Join(errs, "；"))
}

// uniqueFontDestination returns a path in dir for base that leaves existing
// files alone, adding -2, -3 and so on when needed.
func uniqueFontDestination(dir, base string) string {
	dest := filepath.Join(dir, base)
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		return dest
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 2; ; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
}

// importInterfaceFonts copies font files into dir (the imported-fonts folder),
// registers each under the family its name table declares and returns the
// first newly imported family. Existing families and unreadable files are
// reported without aborting the remaining files.
func importInterfaceFonts(dir string, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	if dir == "" {
		return "", errors.New("找不到用户数据目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("无法创建字体目录：%v", err)
	}
	selected := ""
	var errs []string
	for _, src := range paths {
		base := filepath.Base(src)
		if !isFontFile(base) {
			errs = append(errs, fmt.Sprintf("%s：仅支持 .ttf、.otf、.ttc 字体文件", base))
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s：无法读取（%v）", base, err))
			continue
		}
		family := fontFamilyName(data)
		if family == "" {
			errs = append(errs, fmt.Sprintf("%s：无法识别字体名称", base))
			continue
		}
		if existing, dup := registeredInterfaceFontFamily(family); dup {
			errs = append(errs, fmt.Sprintf("%s：字体已存在（%s）", base, existing))
			continue
		}
		dest := uniqueFontDestination(dir, base)
		tmp, err := os.CreateTemp(dir, ".import-*.tmp")
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s：无法写入字体目录（%v）", base, err))
			continue
		}
		tmpName := tmp.Name()
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(tmpName)
			errs = append(errs, fmt.Sprintf("%s：无法写入字体目录", base))
			continue
		}
		if err := os.Chmod(tmpName, 0o644); err != nil {
			logf("font %s: chmod: %v", base, err)
		}
		if err := os.Rename(tmpName, dest); err != nil {
			_ = os.Remove(tmpName)
			errs = append(errs, fmt.Sprintf("%s：无法保存到字体目录（%v）", base, err))
			continue
		}
		if err := ui.RegisterFont(data, family); err != nil {
			_ = os.Remove(dest)
			errs = append(errs, fmt.Sprintf("%s：无法注册字体（%v）", base, err))
			continue
		}
		rememberInterfaceFontFamily(family)
		interfaceFontMu.Lock()
		importedFontList = append(importedFontList, importedInterfaceFont{Family: family, Path: dest})
		interfaceFontFile = append(interfaceFontFile, dest)
		interfaceFontMu.Unlock()
		if selected == "" {
			selected = family
		}
	}
	return selected, importFontErrors(errs)
}

// removeInterfaceFont deletes one imported font file and drops it from the
// list the settings dialog offers. DirectWrite keeps fonts registered for the
// life of the process, so a removed family stops being offered immediately and
// is gone from the registry on the next launch.
func removeInterfaceFont(family string) error {
	interfaceFontMu.Lock()
	idx := -1
	for i, f := range importedFontList {
		if strings.EqualFold(f.Family, family) {
			idx = i
			break
		}
	}
	if idx < 0 {
		interfaceFontMu.Unlock()
		return fmt.Errorf("未找到已导入的字体：%s", family)
	}
	entry := importedFontList[idx]
	importedFontList = append(importedFontList[:idx], importedFontList[idx+1:]...)
	files := interfaceFontFile[:0]
	for _, p := range interfaceFontFile {
		if !strings.EqualFold(p, entry.Path) {
			files = append(files, p)
		}
	}
	interfaceFontFile = files
	interfaceFontMu.Unlock()
	if err := os.Remove(entry.Path); err != nil && !os.IsNotExist(err) {
		interfaceFontMu.Lock()
		importedFontList = append(importedFontList, entry)
		interfaceFontMu.Unlock()
		return fmt.Errorf("无法删除字体文件：%v", err)
	}
	forgetInterfaceFontFamily(entry.Family)
	return nil
}

// interfaceFontPreferenceLabel is what the settings row shows for a stored
// preference.
func interfaceFontPreferenceLabel(pref string) string {
	pref = strings.TrimSpace(pref)
	switch pref {
	case "":
		if family := defaultInterfaceFont(); family != "" {
			return "随应用（" + family + "）"
		}
		return "随应用"
	case fontPreferenceSystem:
		return "系统默认"
	}
	return pref
}

// interfaceFontSummary names the font in use and where it came from, for the
// about window.
func interfaceFontSummary() string {
	active := interfaceFont()
	if active == "" {
		return "系统默认"
	}
	if def := defaultInterfaceFont(); def != "" && strings.EqualFold(active, def) {
		return active + "（IPA Font License 1.0）"
	}
	for _, f := range importedInterfaceFonts() {
		if strings.EqualFold(f.Family, active) {
			return active + "（已导入）"
		}
	}
	return active
}

// fontFamilyName returns the family name an sfnt font declares in its name
// table, preferring the typographic family (ID 16) over the legacy family
// (ID 1), and a Windows English record over the others. It returns "" when the
// data is not a readable sfnt font.
func fontFamilyName(data []byte) string {
	const (
		nameIDFamily            = 1
		nameIDTypographicFamily = 16
	)
	base := 0
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		// A font collection: read the first font's offset table.
		if len(data) < 16 {
			return ""
		}
		base = int(binary.BigEndian.Uint32(data[12:16]))
	}
	if base+12 > len(data) {
		return ""
	}
	numTables := int(binary.BigEndian.Uint16(data[base+4 : base+6]))
	var nameOff, nameLen int
	found := false
	for i := 0; i < numTables; i++ {
		rec := base + 12 + i*16
		if rec+16 > len(data) {
			break
		}
		if string(data[rec:rec+4]) == "name" {
			nameOff = int(binary.BigEndian.Uint32(data[rec+8 : rec+12]))
			nameLen = int(binary.BigEndian.Uint32(data[rec+12 : rec+16]))
			found = true
			break
		}
	}
	if !found || nameLen < 6 || nameOff+nameLen > len(data) {
		return ""
	}
	n := data[nameOff : nameOff+nameLen]
	count := int(binary.BigEndian.Uint16(n[2:4]))
	strOff := int(binary.BigEndian.Uint16(n[4:6]))
	best, bestScore := "", -1
	for i := 0; i < count; i++ {
		rec := 6 + i*12
		if rec+12 > len(n) {
			break
		}
		platform := binary.BigEndian.Uint16(n[rec : rec+2])
		lang := binary.BigEndian.Uint16(n[rec+4 : rec+6])
		id := binary.BigEndian.Uint16(n[rec+6 : rec+8])
		length := int(binary.BigEndian.Uint16(n[rec+8 : rec+10]))
		off := strOff + int(binary.BigEndian.Uint16(n[rec+10:rec+12]))
		if length == 0 || off+length > len(n) || (id != nameIDFamily && id != nameIDTypographicFamily) {
			continue
		}
		var text string
		switch platform {
		case 3: // Windows: UTF-16BE
			u := make([]uint16, length/2)
			for j := range u {
				u[j] = binary.BigEndian.Uint16(n[off+j*2:])
			}
			text = string(utf16.Decode(u))
		case 0, 1: // Unicode or Macintosh Roman; ASCII covers the family names
			text = string(n[off : off+length])
		default:
			continue
		}
		text = strings.TrimSpace(strings.TrimRight(text, "\x00"))
		if text == "" {
			continue
		}
		score := 0
		if id == nameIDTypographicFamily {
			score += 100
		} else {
			score += 50
		}
		if platform == 3 {
			score += 20
		}
		if lang == 0x0409 {
			score += 10
		}
		if score > bestScore {
			best, bestScore = text, score
		}
	}
	return best
}
