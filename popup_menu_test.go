package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSidebarContextMenuUsesGlassPopover guards the migration from the native
// system context menu to the window-drawn glass menu on sidebar rows: the
// pointer path opens the custom popover (not the native one), and its action
// still runs after the menu close frame.
func TestSidebarContextMenuUsesGlassPopover(t *testing.T) {
	a := favoritesApp()
	a.settings.Sidebar = true
	a.settings.ShowPlaces = false
	a.sidebar = true
	a.sidebarWidth = 248
	real := filepath.Join(t.TempDir(), "a.jpg")
	writePNG(t, real, 8, 8)
	a.settings.Favorites = []Favorite{{Path: real, Name: "a.jpg", Kind: "image"}}
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	label := favoritesName + " (1)"
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("favorites row missing: %q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if !a.popupMenu.open {
		t.Fatalf("custom popover did not open: %q", tt.Texts())
	}
	if got := tt.Menu(); len(got) != 0 {
		t.Fatalf("native menu opened instead of the glass popover: %v", got)
	}
	if !tt.HasText("打开收藏夹") || !tt.HasText("清空收藏夹") {
		t.Fatalf("popover rows missing: %q", tt.Texts())
	}
	if err := tt.Click("清空收藏夹"); err != nil {
		t.Fatalf("click popover action: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.popupMenu.open {
		t.Fatal("popover stayed open after choosing an action")
	}
	if len(a.settings.Favorites) != 0 {
		t.Fatalf("action did not run: favorites = %+v", a.settings.Favorites)
	}
}

// TestSidebarContextMenuKeyboardOpensPopover checks the keyboard path (menu
// key / Shift+F10) still reaches the custom popover, not the empty native
// placeholder that claims the gesture.
func TestSidebarContextMenuKeyboardOpensPopover(t *testing.T) {
	for _, tc := range []struct {
		name string
		mod  ui.Modifiers
		key  ui.Key
	}{
		{"menu-key", 0, ui.KeyContextMenu},
		{"shift-f10", ui.Shift, ui.KeyF10},
	} {
		a := favoritesApp()
		a.settings.Sidebar = true
		a.settings.ShowPlaces = false
		a.sidebar = true
		tt := ui.NewTester(a.view, 1280, 800)
		tt.Frame()
		if _, ok := tt.Find(favoritesName); !ok {
			t.Fatalf("%s: favorites row missing: %q", tc.name, tt.Texts())
		}
		// Focus the row directly; clicking it would navigate while testing a
		// menu that never leaves the current folder.
		if err := tt.Focus(favoritesName); err != nil {
			t.Fatalf("%s: focus row: %v", tc.name, err)
		}
		tt.Frame()
		tt.Key(tc.mod, tc.key)
		tt.Frame()
		if !a.popupMenu.open || !tt.HasText("打开收藏夹") {
			t.Fatalf("%s: keyboard did not open the glass popover: open=%v texts=%q", tc.name, a.popupMenu.open, tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.popupMenu.open {
			t.Fatalf("%s: escape did not close the popover", tc.name)
		}
	}
}
