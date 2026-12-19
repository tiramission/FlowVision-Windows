package main

import (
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
	a.tab().Path = `C:\Users\jaign\AppData\Local\Temp\fv-arch\media\sub1`
	a.tab().Name = "sub1"
	const winW = 1305
	tt := ui.NewTester(a.view, winW, 842)
	tt.Frame()
	for _, label := range []string{
		"排序方式，再次选择同一项切换升序降序",
		"刷新 (F5)",
		"更多操作",
	} {
		r, ok := tt.Find(label)
		if !ok {
			if _, ok2 := tt.AccessByRole(ui.RolePopUpButton, label); ok2 {
				t.Fatalf("%s still has no text bounds lookup; adjust the test", label)
			}
			t.Fatalf("%s missing: %q", label, tt.Texts())
		}
		if r.X < 0 || r.X+r.W > winW {
			t.Fatalf("%s overflows the window: %+v", label, r)
		}
	}
}
