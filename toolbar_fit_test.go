package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A long path must compress the breadcrumb trail instead of pushing the
// fixed-width controls (sort, refresh, view menu) past the window's edge:
// the workbench column has to be allowed to shrink below its content width.
func TestToolbarFitsLongPath(t *testing.T) {
	a := newViewTestApp()
	a.settings.Sidebar = true
	a.sidebar = true
	a.sidebarWidth = defaultSettings().SidebarWidth
	a.tab().Path = `C:\Users\test\AppData\Local\Temp\very-long-parent-folder-name\CurrentFolder`
	a.tab().Name = "CurrentFolder"
	const minW = minWindowWidth - 15
	tt := ui.NewTester(a.view, minW, 600)
	defer tt.Close()
	for _, width := range []float32{minW, 1080, 1305, 1500} {
		tt.Resize(width, 600)
		// The breadcrumb learns the address width after the resize frame lays
		// it out, and folds or unfolds the trail on the next one.
		tt.Frame()
		address, ok := tt.AccessByRole(ui.RoleNavigation, "当前位置")
		if !ok || address.Bounds.W < 120 {
			t.Fatalf("width %.0f: address lost its space: %+v", width, address)
		}
		currentVisible := false
		for _, node := range tt.AccessAll() {
			if node.Name == "CurrentFolder" && node.Bounds.W > 0 &&
				node.Bounds.Y >= address.Bounds.Y && node.Bounds.Y+node.Bounds.H <= address.Bounds.Y+address.Bounds.H &&
				node.Bounds.X >= address.Bounds.X && node.Bounds.X+node.Bounds.W <= address.Bounds.X+address.Bounds.W {
				currentVisible = true
				break
			}
		}
		if !currentVisible {
			t.Fatalf("width %.0f: current folder is missing from the address", width)
		}
		more, ok := tt.Find("更多操作")
		if !ok || more.X+more.W < width-16 || more.X+more.W > width {
			t.Fatalf("width %.0f: more button isn't aligned with the right edge: %+v", width, more)
		}
		for _, label := range []string{"搜索 (Ctrl+F)", "排序方式，再次选择同一项切换升序降序", "刷新 (F5)"} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.X < address.Bounds.X+address.Bounds.W || r.X+r.W > more.X {
				t.Fatalf("width %.0f: %s overlaps the address or more button: %+v", width, label, r)
			}
		}
		// Each ancestor is either a direct link inside the address or listed in
		// the overflow menu; a wide enough address drops the menu entirely.
		ancestors := []string{"C:", "Users", "test", "AppData", "Local", "Temp", "very-long-parent-folder-name"}
		direct := map[string]bool{}
		for _, label := range ancestors {
			if r, ok := tt.AccessByRole(ui.RoleLink, label); ok && r.Bounds.W > 0 &&
				r.Bounds.X >= address.Bounds.X && r.Bounds.X+r.Bounds.W <= address.Bounds.X+address.Bounds.W {
				direct[label] = true
			}
		}
		var menu []string
		if _, hasMenu := tt.Find("上级路径"); hasMenu {
			if err := tt.Click("上级路径"); err != nil {
				t.Fatalf("width %.0f: ancestors aren't reachable: %v", width, err)
			}
			tt.Frame()
			for _, node := range tt.AccessAll() {
				if node.Role == ui.RoleMenuItem {
					menu = append(menu, node.Name)
				}
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
		}
		for _, label := range ancestors {
			if !direct[label] && !slices.Contains(menu, label) {
				t.Fatalf("width %.0f: ancestor %q is neither a direct link nor in the menu: direct=%v menu=%v",
					width, label, direct, menu)
			}
			if direct[label] && slices.Contains(menu, label) {
				t.Fatalf("width %.0f: ancestor %q is both a direct link and hidden in the menu", width, label)
			}
		}
		const parent = "very-long-parent-folder-name"
		if width == minW {
			if direct[parent] || !slices.Contains(menu, parent) {
				t.Fatalf("width %.0f: compact menu doesn't include the immediate parent: direct=%v menu=%v",
					width, direct[parent], menu)
			}
		} else if !direct[parent] {
			t.Fatalf("width %.0f: direct link to the immediate parent is missing", width)
		}
		if err := tt.Click("搜索 (Ctrl+F)"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		search, ok := tt.Find("搜索")
		if !ok || search.W < 100 || search.X < address.Bounds.X || search.X+search.W > address.Bounds.X+address.Bounds.W+26 {
			t.Fatalf("width %.0f: search doesn't fit in address area: %+v", width, search)
		}
		if after, _ := tt.Find("更多操作"); after != more {
			t.Fatalf("width %.0f: opening search moved the right-hand controls from %+v to %+v", width, more, after)
		}
		if err := tt.Click("收起搜索"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
}

// A path that fits in the address bar shows every ancestor as a link; it must
// not collapse some of them behind "…" just because there are more than two
// segments.
func TestWideBreadcrumbShowsFullPathWithoutOverflowMenu(t *testing.T) {
	a := newViewTestApp()
	tab := a.tab()
	tab.Path = `C:\Users\test\Pictures\视图\视频`
	tab.Name = "视频"
	tt := ui.NewTester(a.view, 1280, 800)
	defer tt.Close()
	// The first frame lays out the address width; the trail follows on the next.
	tt.Frame()
	address, ok := tt.AccessByRole(ui.RoleNavigation, "当前位置")
	if !ok || address.Bounds.W < 300 {
		t.Fatalf("address is too narrow for the test: %+v", address)
	}
	if _, ok := tt.Find("上级路径"); ok {
		t.Fatalf("a path that fits still shows the overflow menu: %q", tt.Texts())
	}
	ancestors := []string{"C:", "Users", "test", "Pictures", "视图"}
	lastRight := address.Bounds.X
	for _, label := range ancestors {
		r, ok := tt.AccessByRole(ui.RoleLink, label)
		if !ok || r.Bounds.W <= 0 {
			t.Fatalf("ancestor %q is not a direct link: %+v", label, r)
		}
		if r.Bounds.X < lastRight || r.Bounds.X < address.Bounds.X || r.Bounds.X+r.Bounds.W > address.Bounds.X+address.Bounds.W {
			t.Fatalf("ancestor %q is misplaced or clipped: %+v in %+v", label, r.Bounds, address.Bounds)
		}
		lastRight = r.Bounds.X + r.Bounds.W
	}
	currentFound := false
	for _, node := range tt.AccessAll() {
		if node.Name == "视频" && node.Bounds.W > 0 &&
			node.Bounds.X >= lastRight && node.Bounds.X+node.Bounds.W <= address.Bounds.X+address.Bounds.W &&
			node.Bounds.Y >= address.Bounds.Y && node.Bounds.Y+node.Bounds.H <= address.Bounds.Y+address.Bounds.H {
			currentFound = true
			break
		}
	}
	if !currentFound {
		t.Fatalf("current folder is not shown after the ancestors: %q", tt.Texts())
	}
}
