package main

import (
	"path/filepath"
)

func (a *App) invalidateTree(dir string) {
	a.treeGen++
	a.treeLoaded[cleanDisplayPath(dir)] = false
	delete(a.treeKids, cleanDisplayPath(dir))
	invalidateMedia(dir)
	a.refresh()
}

// treeRootOpenPtr returns the stable expansion flag of the current folder at
// the top of the sidebar folder tree. A newly visited root starts expanded so
// its children are visible without an extra click; collapsing it is remembered
// for that folder until the app exits.
func (a *App) treeRootOpenPtr(path string) *bool {
	p := filepath.Clean(path)
	if a.treeRootOpen == nil {
		a.treeRootOpen = map[string]*bool{}
	}
	if v, ok := a.treeRootOpen[p]; ok {
		return v
	}
	v := true
	a.treeRootOpen[p] = &v
	return &v
}

// treeOpenPtr returns the stable open flag of a folder in the sidebar tree.
func (a *App) treeOpenPtr(path string) *bool {
	p := filepath.Clean(path)
	if v, ok := a.treeOpen[p]; ok {
		return v
	}
	v := false
	a.treeOpen[p] = &v
	return &v
}

func (a *App) ensureTree(path string) {
	p := cleanDisplayPath(path)
	if a.treeLoaded[p] || a.treeLoading[p] {
		return
	}
	a.treeLoading[p] = true
	gen := a.treeGen
	hidden := a.settings.ShowHidden
	// The tree reads these maps during reactive layout as well as view
	// construction. Publish scans on the frame thread in a Tester too.
	post := a.queueModel
	if a.win != nil {
		post = a.win.Update
	}
	go func() {
		kids := (FS{}).Tree(p, hidden)
		post(func() {
			delete(a.treeLoading, p)
			if a.treeGen != gen {
				return
			}
			a.treeLoaded[p] = true
			a.treeKids[p] = kids
			a.refresh()
		})
	}()
}
