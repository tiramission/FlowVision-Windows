package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsCatalogGrouping pins the reorganized settings information
// architecture: every preference still lives under the expected category, and
// the cards follow the same group order the page presents.
func TestSettingsCatalogGrouping(t *testing.T) {
	a := newViewTestApp()
	type groupSpec struct {
		title string
		items []string
	}
	want := []struct {
		category string
		groups   []groupSpec
	}{
		{
			category: "appearance",
			groups: []groupSpec{
				{"界面", []string{"theme", "interface-font"}},
				{"网格", []string{"thumbs", "grid-gap", "card-names"}},
				{"侧边栏", []string{"sidebar", "places"}},
			},
		},
		{
			category: "browsing",
			groups: []groupSpec{
				{"文件显示", []string{"hidden", "other", "recursive"}},
				{"排序", []string{"sort", "desc"}},
				{"压缩包", []string{"archive-passwords"}},
			},
		},
		{
			category: "viewer",
			groups: []groupSpec{
				{"显示与载入", []string{"viewer-auto-immersive", "info-panel", "viewer-preload", "viewer-auto-fullres"}},
				{"视频播放", []string{"autoplay", "loop"}},
				{"鼠标操作", []string{"viewer-hold-zoom", "viewer-hold-fit", "side-map"}},
			},
		},
		{
			category: "system",
			groups: []groupSpec{
				{"缩略图缓存", []string{"thumb-prefetch", "cache-limit", "cache-clear"}},
				{"版本与帮助", []string{"version", "shortcuts", "about"}},
			},
		},
	}
	categories := a.settingsCategories()
	if len(categories) != len(want) {
		t.Fatalf("categories = %d, want %d", len(categories), len(want))
	}
	seenItems := map[string]string{}
	for ci, wantCategory := range want {
		category := categories[ci]
		if category.ID != wantCategory.category {
			t.Fatalf("category %d = %q, want %q", ci, category.ID, wantCategory.category)
		}
		if category.Description == "" {
			t.Fatalf("category %q has no description", category.ID)
		}
		if len(category.Groups) != len(wantCategory.groups) {
			t.Fatalf("category %q groups = %d, want %d", category.ID, len(category.Groups), len(wantCategory.groups))
		}
		for gi, wantGroup := range wantCategory.groups {
			group := category.Groups[gi]
			if group.Title != wantGroup.title {
				t.Fatalf("category %q group %d = %q, want %q", category.ID, gi, group.Title, wantGroup.title)
			}
			if len(group.Items) != len(wantGroup.items) {
				t.Fatalf("group %q items = %d, want %d", group.Title, len(group.Items), len(wantGroup.items))
			}
			for ii, wantItem := range wantGroup.items {
				item := group.Items[ii]
				if item.ID != wantItem {
					t.Fatalf("group %q item %d = %q, want %q", group.Title, ii, item.ID, wantItem)
				}
				if item.Title == "" || item.Build == nil {
					t.Fatalf("item %q is missing its title or control", item.ID)
				}
				if prev, dup := seenItems[item.ID]; dup {
					t.Fatalf("item %q appears under both %q and %q", item.ID, prev, category.ID)
				}
				seenItems[item.ID] = category.ID
			}
		}
	}
	if len(seenItems) != 28 {
		t.Fatalf("settings catalog has %d preferences, want 28", len(seenItems))
	}
}

// TestSettingsNarrowSelectorStaysCompact guards the narrow fallback: the
// category menu is a compact dropdown rather than a full-width bar, and it
// still switches pages inside the dialog.
func TestSettingsNarrowSelectorStaysCompact(t *testing.T) {
	a := newViewTestApp()
	a.openSettings()
	tt := ui.NewTester(a.view, 760, 500)
	defer tt.Close()
	tt.Frame()
	trigger, ok := tt.AccessByRole(ui.RolePopUpButton, "设置分类")
	if !ok {
		t.Fatalf("narrow category selector missing: %q", tt.Texts())
	}
	if trigger.Bounds.W > 260 {
		t.Fatalf("narrow category selector width = %.0f, want compact dropdown", trigger.Bounds.W)
	}
	tt.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	tt.Frame()
	if err := tt.Click("浏览"); err != nil {
		t.Fatalf("open browsing from narrow selector: %v", err)
	}
	tt.Frame()
	if a.settingsUI.Category != "browsing" {
		t.Fatalf("narrow selector did not switch category: %q", a.settingsUI.Category)
	}
	if !tt.HasText("文件显示") || !tt.HasText("压缩包") {
		t.Fatalf("narrow browsing page missing groups: %q", tt.Texts())
	}
}
