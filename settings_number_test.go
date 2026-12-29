package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func scrollSettingsUntil(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for range 12 {
		if tt.HasText(text) {
			return
		}
		tt.Wheel(ui.Point{X: 780, Y: 460}, 0, 380, false, 0)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	}
	t.Fatalf("settings never showed %q", text)
}

func TestSettingsPreloadStepperInteraction(t *testing.T) {
	a := newViewTestApp()
	a.openSettings()
	a.settingsUI.Category = "viewer"
	tt := ui.NewTester(a.view, 1320, 900)
	defer tt.Close()
	tt.Frame()
	scrollSettingsUntil(t, tt, "预加载相邻图片")

	label := "前后各预加载（张）"
	base := a.draftPreload
	if err := tt.Click("增加"); err != nil {
		t.Fatalf("click 增加: %v", err)
	}
	tt.Frame()
	if a.draftPreload != base+1 {
		t.Fatalf("after 增加 draftPreload = %v, want %v", a.draftPreload, base+1)
	}
	if err := tt.Click("减少"); err != nil {
		t.Fatalf("click 减少: %v", err)
	}
	tt.Frame()
	if a.draftPreload != base {
		t.Fatalf("after 减少 draftPreload = %v, want %v", a.draftPreload, base)
	}

	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("5")
	tt.Frame()
	if a.draftPreload != 5 {
		t.Fatalf("after typing 5 draftPreload = %v", a.draftPreload)
	}
	tt.Key(0, ui.KeyUp)
	if a.draftPreload != 6 {
		t.Fatalf("after Up draftPreload = %v, want 6", a.draftPreload)
	}
	tt.Key(0, ui.KeyDown)
	if a.draftPreload != 5 {
		t.Fatalf("after Down draftPreload = %v, want 5", a.draftPreload)
	}

	// A value outside 0..8 is ignored while typing; leaving the field puts
	// the last valid value back into the box.
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("99")
	tt.Frame()
	if a.draftPreload != 5 {
		t.Fatalf("out-of-range typing changed draftPreload to %v", a.draftPreload)
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	field, ok := tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		t.Fatalf("text field %q missing from access tree", label)
	}
	if field.Value != "5" {
		t.Fatalf("field value after blur = %q, want restored 5", field.Value)
	}

	// Stepping to the upper bound disables the plus button.
	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("8")
	tt.Frame()
	if a.draftPreload != 8 {
		t.Fatalf("typed max draftPreload = %v, want 8", a.draftPreload)
	}
	_ = tt.Click("增加")
	tt.Frame()
	if a.draftPreload != 8 {
		t.Fatalf("增加 past max changed draftPreload to %v", a.draftPreload)
	}
	if err := tt.Click("减少"); err != nil {
		t.Fatalf("click 减少 at max: %v", err)
	}
	tt.Frame()
	if a.draftPreload != 7 {
		t.Fatalf("减少 from max draftPreload = %v, want 7", a.draftPreload)
	}
}

func TestSettingsCacheLimitStepperUsesHundreds(t *testing.T) {
	a := newViewTestApp()
	a.openSettings()
	a.settingsUI.Category = "system"
	a.settingsUI.Query = "缓存上限"
	tt := ui.NewTester(a.view, 1320, 900)
	defer tt.Close()
	tt.Frame()

	label := "缓存上限（MB）"
	base := a.draftCacheLimit
	if err := tt.Click("增加"); err != nil {
		t.Fatalf("click 增加: %v", err)
	}
	tt.Frame()
	if a.draftCacheLimit != base+100 {
		t.Fatalf("after 增加 draftCacheLimit = %v, want %v", a.draftCacheLimit, base+100)
	}
	if err := tt.Click("减少"); err != nil {
		t.Fatalf("click 减少: %v", err)
	}
	tt.Frame()
	if a.draftCacheLimit != base {
		t.Fatalf("after 减少 draftCacheLimit = %v, want %v", a.draftCacheLimit, base)
	}

	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("2500")
	tt.Frame()
	if a.draftCacheLimit != 2500 {
		t.Fatalf("typed cache limit = %v, want 2500", a.draftCacheLimit)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, label)
	if !ok || field.Value != "2500" {
		t.Fatalf("cache field = %+v ok=%v", field, ok)
	}
}

func TestSettingsPrefetchStepperDisablesWithSwitch(t *testing.T) {
	a := newViewTestApp()
	a.openSettings()
	a.settingsUI.Category = "system"
	tt := ui.NewTester(a.view, 1320, 900)
	defer tt.Close()
	tt.Frame()
	scrollSettingsUntil(t, tt, "后台预加载整个文件夹")

	plus, ok := tt.AccessByRole(ui.RoleButton, "增加")
	if !ok || plus.Disabled {
		t.Fatalf("prefetch plus before switching off = %+v ok=%v", plus, ok)
	}
	if err := tt.Click("后台预加载整个文件夹"); err != nil {
		t.Fatalf("turn prefetch off: %v", err)
	}
	tt.Frame()
	if a.draft.ThumbPrefetch {
		t.Fatal("prefetch switch stayed on")
	}
	plus, ok = tt.AccessByRole(ui.RoleButton, "增加")
	if !ok || !plus.Disabled {
		t.Fatalf("prefetch plus after switching off = %+v ok=%v", plus, ok)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "超过多少张不再补载")
	if !ok || !field.Disabled {
		t.Fatalf("prefetch field after switching off = %+v ok=%v", field, ok)
	}
	if err := tt.Click("后台预加载整个文件夹"); err != nil {
		t.Fatalf("turn prefetch on: %v", err)
	}
	tt.Frame()
	if !a.draft.ThumbPrefetch {
		t.Fatal("prefetch switch stayed off")
	}
	plus, ok = tt.AccessByRole(ui.RoleButton, "增加")
	if !ok || plus.Disabled {
		t.Fatalf("prefetch plus after switching on = %+v ok=%v", plus, ok)
	}
}
