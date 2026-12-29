package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// systemInterfaceFontFixture returns a real font installed with Windows to
// exercise file import and registration. It is read only; tests copy it into
// temporary folders.
func systemInterfaceFontFixture(t *testing.T) (string, string) {
	t.Helper()
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = os.Getenv("SystemRoot")
	}
	for _, name := range []string{"arial.ttf", "segoeui.ttf", "consola.ttf"} {
		path := filepath.Join(windir, "Fonts", name)
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			continue
		}
		if family := fontFamilyName(data); family != "" {
			return path, family
		}
	}
	t.Skip("no usable Windows system font file for import tests")
	return "", ""
}

func TestResolveInterfaceFontPreference(t *testing.T) {
	useShippedFont(t)
	def := defaultInterfaceFont()
	if def == "" {
		t.Fatal("shipped default family is empty")
	}
	if got := resolveInterfaceFontPreference(""); got != def {
		t.Fatalf("empty preference = %q, want shipped default %q", got, def)
	}
	if got := resolveInterfaceFontPreference("   "); got != def {
		t.Fatalf("blank preference = %q, want shipped default %q", got, def)
	}
	if got := resolveInterfaceFontPreference(fontPreferenceSystem); got != "" {
		t.Fatalf("system preference = %q, want empty platform font", got)
	}
	if got := resolveInterfaceFontPreference(strings.ToUpper(def)); got != def {
		t.Fatalf("case-folded registered preference = %q, want %q", got, def)
	}
	if got := resolveInterfaceFontPreference("Segoe UI"); got != "Segoe UI" {
		t.Fatalf("system family preference = %q, want Segoe UI", got)
	}
}

func TestInterfaceFontSummary(t *testing.T) {
	useShippedFont(t)
	prev := interfaceFont()
	defer setInterfaceFont(prev)
	setInterfaceFont(defaultInterfaceFont())
	if got := interfaceFontSummary(); !strings.Contains(got, "IPA Font License 1.0") {
		t.Fatalf("shipped summary = %q", got)
	}
	setInterfaceFont("")
	if got := interfaceFontSummary(); got != "系统默认" {
		t.Fatalf("system summary = %q", got)
	}
	setInterfaceFont("Segoe UI")
	if got := interfaceFontSummary(); got != "Segoe UI" {
		t.Fatalf("system family summary = %q", got)
	}
}

func TestSettingsInterfaceFontPersists(t *testing.T) {
	prevPath := settingsPath
	prev := getSettings()
	settingsPath = filepath.Join(t.TempDir(), "settings.json")
	defer func() {
		settingsPath = prevPath
		_ = saveSettings(prev)
		setInterfaceFont(resolveInterfaceFontPreference(prev.InterfaceFont))
	}()

	s := defaultSettings()
	s.InterfaceFont = "LXGW Neo XiHei"
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["interfaceFont"] != "LXGW Neo XiHei" {
		t.Fatalf("saved interfaceFont = %v", raw["interfaceFont"])
	}
	parsed, ok := parseSettings(data)
	if !ok || parsed.InterfaceFont != "LXGW Neo XiHei" {
		t.Fatalf("parseSettings interfaceFont = %q ok=%v", parsed.InterfaceFont, ok)
	}
	if got, ok := parseSettings([]byte(`{"interfaceFont":"  system  "}`)); !ok || got.InterfaceFont != "system" {
		t.Fatalf("whitespace preference = %q ok=%v", got.InterfaceFont, ok)
	}
	if old, ok := parseSettings([]byte(`{"theme":"dark"}`)); !ok || old.InterfaceFont != "" {
		t.Fatalf("older settings should default to the shipped font, got %q", old.InterfaceFont)
	}
	if got := defaultSettings().InterfaceFont; got != "" {
		t.Fatalf("default InterfaceFont = %q, want empty (shipped)", got)
	}
	editing := defaultSettings()
	changed := editing
	changed.InterfaceFont = fontPreferenceSystem
	if settingsEditingEqual(editing, changed) {
		t.Fatal("changing InterfaceFont must count as an unsaved edit")
	}
}

func TestImportInterfaceFontsRejectsInvalidFiles(t *testing.T) {
	src := t.TempDir()
	notFont := filepath.Join(src, "notes.txt")
	if err := os.WriteFile(notFont, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	badFont := filepath.Join(src, "broken.ttf")
	if err := os.WriteFile(badFont, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "fonts")
	selected, err := importInterfaceFonts(dst, []string{notFont, badFont})
	if selected != "" {
		t.Fatalf("selected = %q, want empty", selected)
	}
	if err == nil {
		t.Fatal("expected errors for invalid files")
	}
	msg := err.Error()
	if !strings.Contains(msg, "notes.txt") || !strings.Contains(msg, "仅支持") {
		t.Fatalf("message missing extension hint: %q", msg)
	}
	if !strings.Contains(msg, "broken.ttf") || !strings.Contains(msg, "无法识别") {
		t.Fatalf("message missing parse hint: %q", msg)
	}
	entries, readErr := os.ReadDir(dst)
	if readErr == nil && len(entries) != 0 {
		t.Fatalf("invalid files left %d entries in destination", len(entries))
	}
}

func TestImportLoadAndRemoveInterfaceFont(t *testing.T) {
	useShippedFont(t)
	src, family := systemInterfaceFontFixture(t)
	t.Cleanup(func() {
		if _, ok := registeredInterfaceFontFamily(family); ok {
			_ = removeInterfaceFont(family)
		}
	})
	dir := t.TempDir()
	selected, err := importInterfaceFonts(dir, []string{src})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if selected != family {
		t.Fatalf("selected = %q, want %q", selected, family)
	}
	entries := importedInterfaceFonts()
	if len(entries) != 1 || entries[0].Family != family {
		t.Fatalf("imported list = %+v", entries)
	}
	if !strings.HasPrefix(entries[0].Path, dir) {
		t.Fatalf("imported path %q is not under %q", entries[0].Path, dir)
	}
	original, _ := os.ReadFile(src)
	copied, err := os.ReadFile(entries[0].Path)
	if err != nil || string(copied) != string(original) {
		t.Fatalf("imported copy differs from source (err=%v)", err)
	}
	if got := resolveInterfaceFontPreference(strings.ToLower(family)); got != family {
		t.Fatalf("resolved imported preference = %q, want %q", got, family)
	}

	// A second import of the same family is refused and copies nothing.
	if again, err := importInterfaceFonts(dir, []string{src}); again != "" || err == nil {
		t.Fatalf("duplicate import = %q, %v", again, err)
	}

	// Simulate the next launch: empty in-memory list, same files on disk.
	interfaceFontMu.Lock()
	importedFontList = nil
	interfaceFontFile = nil
	interfaceFontMu.Unlock()
	forgetInterfaceFontFamily(family)
	loaded := loadImportedInterfaceFonts(dir)
	if len(loaded) != 1 {
		t.Fatalf("reloaded %d imported fonts, want 1", len(loaded))
	}
	if got := importedInterfaceFonts(); len(got) != 1 || got[0].Family != family {
		t.Fatalf("reloaded imported list = %+v", got)
	}

	if err := removeInterfaceFont(family); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(entries[0].Path); !os.IsNotExist(err) {
		t.Fatalf("font file still exists after remove: %v", err)
	}
	if len(importedInterfaceFonts()) != 0 {
		t.Fatal("imported list still has the removed font")
	}
	if _, ok := registeredInterfaceFontFamily(family); ok {
		t.Fatal("removed family still resolves as registered")
	}
	if err := removeInterfaceFont(family); err == nil {
		t.Fatal("removing a font twice should report an error")
	}
}

func TestSettingsShowsInterfaceFontRow(t *testing.T) {
	useShippedFont(t)
	a := newViewTestApp()
	a.openSettings()
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("界面字体") || !tt.HasText("随应用（LXGW Neo XiHei）") {
		t.Fatalf("interface font setting missing: %q", tt.Texts())
	}
	if err := tt.Click("随应用（LXGW Neo XiHei）"); err != nil {
		t.Fatalf("open font chooser: %v", err)
	}
	tt.Frame()
	if !tt.HasText("默认") || !tt.HasText("系统默认") || !tt.HasText("导入字体…") {
		t.Fatalf("font chooser missing entries: %q", tt.Texts())
	}
	if !tt.HasText("随应用字体 · LXGW Neo XiHei") {
		t.Fatalf("default font row missing: %q", tt.Texts())
	}
}

func TestFontPickerFiltersAndSelects(t *testing.T) {
	useShippedFont(t)
	prevPath := settingsPath
	prev := getSettings()
	settingsPath = filepath.Join(t.TempDir(), "settings.json")
	defer func() {
		settingsPath = prevPath
		_ = saveSettings(prev)
		setInterfaceFont(resolveInterfaceFontPreference(prev.InterfaceFont))
	}()

	a := newViewTestApp()
	a.openSettings()
	a.openFontPicker()
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("搜索字体") {
		t.Fatalf("font chooser search missing: %q", tt.Texts())
	}

	if err := tt.Click("搜索字体"); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("lxgw")
	tt.Frame()
	if !tt.HasText("随应用字体 · LXGW Neo XiHei") {
		t.Fatalf("filtered default row missing: %q", tt.Texts())
	}
	if tt.HasText("Arial") {
		t.Fatalf("system font rows should be filtered out: %q", tt.Texts())
	}
	a.fontPickerQuery = "不存在的字体名称"
	refreshFrame(a, tt)
	if !tt.HasText("没有匹配的字体") {
		t.Fatalf("empty filter message missing: %q", tt.Texts())
	}
	a.fontPickerQuery = ""
	refreshFrame(a, tt)

	if err := tt.Click("系统默认"); err != nil {
		t.Fatalf("select system default: %v", err)
	}
	tt.Frame()
	if a.draft.InterfaceFont != fontPreferenceSystem {
		t.Fatalf("draft InterfaceFont = %q, want system", a.draft.InterfaceFont)
	}
	if a.settings.InterfaceFont != "" {
		t.Fatal("selection should stay in the draft until saved")
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("close chooser: %v", err)
	}
	tt.Frame()
	if a.fontPickerOpen {
		t.Fatal("font chooser stayed open after 完成")
	}
	if !a.showSettings {
		t.Fatal("settings dialog should remain open under the chooser")
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	tt.Frame()
	if a.settings.InterfaceFont != fontPreferenceSystem {
		t.Fatalf("saved InterfaceFont = %q, want system", a.settings.InterfaceFont)
	}
	if interfaceFont() != "" {
		t.Fatalf("active interface font = %q, want platform font for system", interfaceFont())
	}
	if saved := getSettings().InterfaceFont; saved != fontPreferenceSystem {
		t.Fatalf("persisted settings InterfaceFont = %q, want system", saved)
	}
}

func TestFontPickerImportAndRemove(t *testing.T) {
	useShippedFont(t)
	src, family := systemInterfaceFontFixture(t)
	dir := t.TempDir()
	prevDir := interfaceFontImportDir
	interfaceFontImportDir = func() string { return dir }
	prevPath := settingsPath
	prevSettings := getSettings()
	settingsPath = ""
	defer func() {
		interfaceFontImportDir = prevDir
		settingsPath = prevPath
		_ = saveSettings(prevSettings)
		setInterfaceFont(resolveInterfaceFontPreference(prevSettings.InterfaceFont))
	}()
	t.Cleanup(func() {
		if _, ok := registeredInterfaceFontFamily(family); ok {
			_ = removeInterfaceFont(family)
		}
	})

	a := newViewTestApp()
	a.openSettings()
	a.openFontPicker()
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	tt.Frame()

	a.importPickedInterfaceFonts([]string{src})
	tt.Frame()
	if a.draft.InterfaceFont != family {
		t.Fatalf("import did not select %q: draft = %q", family, a.draft.InterfaceFont)
	}
	if !tt.HasText("导入的字体") || !tt.HasText(family) {
		t.Fatalf("imported font missing from chooser: %q", tt.Texts())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("import folder entries = %v, err = %v", entries, err)
	}
	if err := tt.Click("移除 " + family); err != nil {
		t.Fatalf("ask remove: %v", err)
	}
	tt.Frame()
	if a.fontPendingRemove != family {
		t.Fatalf("pending remove = %q, want %q", a.fontPendingRemove, family)
	}
	if !tt.HasText("确认移除 " + family) {
		t.Fatalf("confirm removal target missing: %q", tt.Texts())
	}
	if err := tt.Click("确认移除 " + family); err != nil {
		t.Fatalf("confirm remove: %v", err)
	}
	tt.Frame()
	if a.draft.InterfaceFont != "" {
		t.Fatalf("draft after removing active font = %q, want shipped default", a.draft.InterfaceFont)
	}
	if len(importedInterfaceFonts()) != 0 {
		t.Fatal("imported font remained in the list after removal")
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.Base(src))); !os.IsNotExist(err) {
		t.Fatalf("imported file still on disk: %v", err)
	}
	if _, ok := registeredInterfaceFontFamily(family); ok {
		t.Fatal("removed imported family still registered")
	}
}

func TestRemovingActiveImportedFontResetsSavedSetting(t *testing.T) {
	useShippedFont(t)
	src, family := systemInterfaceFontFixture(t)
	dir := t.TempDir()
	prevDir := interfaceFontImportDir
	interfaceFontImportDir = func() string { return dir }
	prevPath := settingsPath
	prevSettings := getSettings()
	settingsPath = filepath.Join(t.TempDir(), "settings.json")
	defer func() {
		interfaceFontImportDir = prevDir
		settingsPath = prevPath
		_ = saveSettings(prevSettings)
		setInterfaceFont(resolveInterfaceFontPreference(prevSettings.InterfaceFont))
	}()
	t.Cleanup(func() {
		if _, ok := registeredInterfaceFontFamily(family); ok {
			_ = removeInterfaceFont(family)
		}
	})

	if _, err := importInterfaceFonts(dir, []string{src}); err != nil {
		t.Fatal(err)
	}
	a := newViewTestApp()
	a.settings.InterfaceFont = family
	a.openSettings()
	a.openFontPicker()
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	tt.Frame()
	a.confirmRemoveInterfaceFont(family)
	tt.Frame()
	if a.settings.InterfaceFont != "" {
		t.Fatalf("saved InterfaceFont = %q after removing active imported font, want empty", a.settings.InterfaceFont)
	}
	if got := interfaceFont(); got != defaultInterfaceFont() {
		t.Fatalf("active family = %q, want shipped default %q", got, defaultInterfaceFont())
	}
	if a.settingsDirty() {
		t.Fatal("removing the saved font should not leave the draft dirty by itself")
	}
}
