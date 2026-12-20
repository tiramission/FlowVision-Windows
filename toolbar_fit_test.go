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
		if err := tt.Click("上级路径"); err != nil {
			t.Fatalf("width %.0f: ancestors aren't reachable: %v", width, err)
		}
		menu := tt.Menu()
		if !slices.Contains(menu, "Temp") {
			t.Fatalf("width %.0f: ancestor missing from the menu: %v", width, menu)
		}
		const parent = "very-long-parent-folder-name"
		if width == minW {
			if !slices.Contains(menu, parent) {
				t.Fatalf("compact menu doesn't include the immediate parent: %v", menu)
			}
		} else if _, ok := tt.AccessByRole(ui.RoleLink, parent); !ok {
			t.Fatalf("width %.0f: direct link to the immediate parent is missing", width)
		}
		tt.CloseMenu()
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
