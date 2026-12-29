package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSidebarTreeNavigationAfterScrolling(t *testing.T) {
	a := newViewTestApp()
	a.settings.Sidebar = true
	a.sidebar = true
	a.sidebarWidth = defaultSettings().SidebarWidth

	parent := t.TempDir()
	first := filepath.Join(parent, "LargeFolder")
	second := filepath.Join(parent, "SmallFolder")
	a.treeLoaded[parent] = true
	a.treeKids[parent] = []TreeEntry{
		{Name: "LargeFolder", Path: first, HasChildren: true},
		{Name: "SmallFolder", Path: second, HasChildren: true},
	}
	a.treeLoaded[first] = true
	a.treeLoaded[second] = true
	for i := range 45 {
		name := fmt.Sprintf("LargeChild%02d", i)
		path := filepath.Join(first, name)
		a.treeKids[first] = append(a.treeKids[first], TreeEntry{Name: name, Path: path})
		a.treeLoaded[path] = true
	}
	child := filepath.Join(second, "SmallChild")
	a.treeKids[second] = []TreeEntry{{Name: "SmallChild", Path: child}}
	a.treeLoaded[child] = true
	a.tab().Path, a.tab().Name = first, "LargeFolder"

	tt := ui.NewTester(a.view, 1100, 600)
	defer tt.Close()
	tt.Frame()
	treeID := func() uint64 {
		t.Helper()
		var id uint64
		for _, node := range tt.Access().Nodes {
			if node.Role != ui.RoleTree {
				continue
			}
			if id != 0 {
				t.Fatal("sidebar exposes multiple folder trees")
			}
			id = node.ID
		}
		if id == 0 {
			t.Fatal("sidebar folder tree is missing")
		}
		return id
	}
	initialTree := treeID()
	for range 3 {
		if maxY := a.sidebarScroll.MaxY(); maxY <= 0 {
			t.Fatalf("large tree should extend beyond the sidebar viewport, maxY=%v", maxY)
		} else {
			a.sidebarScroll.ScrollTo(0, maxY)
		}
		tt.Frame()
		a.tab().Path, a.tab().Name = second, "SmallFolder"
		refreshFrame(a, tt)
		for range 2 {
			if got := treeID(); got != initialTree {
				t.Fatalf("navigation replaced the sidebar tree: ID %v became %v", initialTree, got)
			}
			if got := a.sidebarScroll.Y(); got > a.sidebarScroll.MaxY() {
				t.Fatalf("scroll offset %v exceeds shortened sidebar height %v", got, a.sidebarScroll.MaxY())
			}
			header, ok := tt.Find("文件夹")
			if !ok {
				t.Fatalf("folder section heading missing: %q", tt.Texts())
			}
			nameCounts := map[string]int{}
			for _, row := range tt.AccessAll() {
				if row.Role != ui.RoleTreeItem {
					continue
				}
				if row.Bounds.H > 0 && row.Bounds.Y < header.Y+header.H {
					t.Fatalf("tree row overlaps the folder heading or section above it: %+v", row)
				}
				nameCounts[row.Name]++
			}
			if len(nameCounts) != 3 || nameCounts["LargeFolder"] != 1 ||
				nameCounts["SmallFolder"] != 1 || nameCounts["SmallChild"] != 1 {
				t.Fatalf("tree rows after switching to the smaller folder: %v", nameCounts)
			}
			root, _ := tt.AccessByRole(ui.RoleTreeItem, "SmallFolder")
			child, _ := tt.AccessByRole(ui.RoleTreeItem, "SmallChild")
			if !root.Selected || !root.Expanded || root.Level != 1 ||
				child.Level != 2 || child.Bounds.H == 0 || child.Bounds.Y < root.Bounds.Y+root.Bounds.H {
				t.Fatalf("current folder and child are out of order: root=%+v child=%+v", root, child)
			}
			tt.Frame()
		}
		a.tab().Path, a.tab().Name = first, "LargeFolder"
		refreshFrame(a, tt)
	}
}

func TestSidebarTreeScanUpdatesEmptyBranch(t *testing.T) {
	a := newViewTestApp()
	a.sidebar = true
	a.sidebarWidth = defaultSettings().SidebarWidth
	parent := t.TempDir()
	path := filepath.Join(parent, "PendingFolder")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	a.tab().Path, a.tab().Name = path, "PendingFolder"
	a.treeLoaded[parent] = true
	a.treeLoading[path] = true

	tt := ui.NewTester(a.view, 1100, 600)
	defer tt.Close()
	root, ok := tt.AccessByRole(ui.RoleTreeItem, "PendingFolder")
	if !ok || !root.Expandable {
		t.Fatalf("folder awaiting scan should have a disclosure arrow: %+v", root)
	}
	delete(a.treeLoading, path)
	a.ensureTree(path)
	deadline := time.Now().Add(2 * time.Second)
	for !a.treeLoaded[path] && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	root, ok = tt.AccessByRole(ui.RoleTreeItem, "PendingFolder")
	if !ok || root.Expandable || root.Expanded || !tt.HasText("没有子文件夹") {
		t.Fatalf("scan should show an empty folder without a disclosure arrow: %+v", root)
	}
}

// TestSidebarSelectedFolderRowHasRoundedCorners guards the tree row's chosen
// background: TreeBase paints it on the row, so it must be rounded like the
// other sidebar items. The pixel just inside the row's top-left corner has to
// keep showing the sidebar behind it while the fill still reaches the top edge
// a few pixels in.
func TestSidebarSelectedFolderRowHasRoundedCorners(t *testing.T) {
	a := newViewTestApp()
	a.sidebar = true
	a.sidebarWidth = defaultSettings().SidebarWidth
	parent := t.TempDir()
	other := filepath.Join(parent, "Travel")
	selected := filepath.Join(parent, "Selected")
	a.treeLoaded[parent] = true
	a.treeKids[parent] = []TreeEntry{
		{Name: "Travel", Path: other},
		{Name: "Selected", Path: selected},
	}
	a.tab().Path, a.tab().Name = selected, "Selected"

	tt := ui.NewTester(a.view, 640, 480)
	defer tt.Close()
	refreshFrame(a, tt)
	row, ok := tt.AccessByRole(ui.RoleTreeItem, "Selected")
	if !ok || !row.Selected {
		t.Fatalf("selected tree row = %+v ok=%v", row, ok)
	}
	img := tt.Image()
	x0, y0 := int(row.Bounds.X), int(row.Bounds.Y)
	h := int(row.Bounds.H)
	bg := img.RGBAAt(x0+1, y0-2)
	corner := img.RGBAAt(x0+1, y0+1)
	topEdge := img.RGBAAt(x0+8, y0+2)
	inside := img.RGBAAt(x0+8, y0+h/2)
	if inside == bg || topEdge == bg {
		t.Fatalf("selection fill missing: bg=%v topEdge=%v inside=%v", bg, topEdge, inside)
	}
	if dist2(corner, bg) >= dist2(corner, inside) {
		t.Fatalf("top-left corner of selected row is square: corner=%v background=%v fill=%v", corner, bg, inside)
	}
}

func dist2(a, b color.RGBA) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return dr*dr + dg*dg + db*db
}
