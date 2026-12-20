package main

import (
	"fmt"
	"testing"
	"time"
)

// 浏览驱动器根目录时，侧栏曾把每个已扫描层级都展开重建，一帧的工作量随
// 扫描到的目录数无限增长，窗口最终无响应。栈里能看到 folderNodeFor 顺着
// C:\ → C:\Users → C:\Users\jaign → … 一路递归下去。
//
// 这条用例铺一棵 8 层、每层 6 个目录的已扫描树，只展开根：节点数必须停在
// 根 + 一层，而且必须在毫秒级完成。
func TestFolderTreeBuildsOnlyOpenLevels(t *testing.T) {
	a := newViewTestApp()
	a.settings.Sidebar = true
	a.sidebar = true
	root := `C:\`

	// A scanned tree 8 levels deep, 6 folders per level.
	level := root
	for depth := 0; depth < 8; depth++ {
		var kids []TreeEntry
		for i := 0; i < 6; i++ {
			kid := level + fmt.Sprintf("d%d_%d", depth, i)
			if level != root {
				kid = level + `\` + fmt.Sprintf("d%d_%d", depth, i)
			}
			kids = append(kids, TreeEntry{Name: fmt.Sprintf("d%d_%d", depth, i), Path: kid, HasChildren: true})
		}
		a.treeLoaded[level] = true
		a.treeKids[level] = kids
		level = kids[0].Path
	}
	a.treeLoaded[level] = true
	a.treeKids[level] = nil
	a.tab().Path = root
	a.tab().Name = "C:"

	done := make(chan int, 1)
	go func() {
		roots := a.folderTreeRoots(cleanDisplayPath(root), "C:")
		count := 0
		var walk func(n folderNode)
		walk = func(n folderNode) {
			count++
			for _, k := range n.Kids {
				walk(k)
			}
		}
		for _, r := range roots {
			walk(r)
		}
		done <- count
	}()

	start := time.Now()
	select {
	case count := <-done:
		elapsed := time.Since(start)
		t.Logf("nodes built: %d in %v", count, elapsed)
		if elapsed > 2*time.Second {
			t.Fatalf("building the tree took %v for one open level", elapsed)
		}
		// The root plus its six children: a closed level below must not be built.
		if count > 8 {
			t.Fatalf("built %d nodes with only the root open — closed levels were expanded", count)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("building the folder tree hung")
	}
}
