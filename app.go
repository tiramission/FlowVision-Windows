package main

import (
	"strings"
)

func newApp() *App {
	a := &App{
		settings:             getSettings(),
		sidebar:              getSettings().Sidebar,
		thumbs:               map[string]*thumbEntry{},
		thumbLoad:            map[string]bool{},
		thumbQueue:           newThumbQueue(),
		treeOpen:             map[string]*bool{},
		treeRootOpen:         map[string]*bool{},
		treeLoaded:           map[string]bool{},
		treeLoading:          map[string]bool{},
		treeKids:             map[string][]TreeEntry{},
		viewerPreload:        map[string]*viewerPreloadEntry{},
		viewerPreloadLoading: map[string]bool{},
		viewerPreloadDesired: map[string]bool{},
	}
	a.sidebarWidth = a.settings.SidebarWidth
	a.places = (FS{}).Places()
	a.drives = (FS{}).Drives()
	a.restoreTabs()
	return a
}

// loadTab lists a folder in the background and applies the result on the main
// thread. Generation numbers keep a late answer from an old folder from
// overwriting a newer one.
func (a *App) loadTab(t *Tab, keepScroll bool) {
	if t == nil {
		return
	}
	t.Gen++
	gen := t.Gen
	t.Loading = true
	t.Err = ""
	path := t.Path
	// Inside an archive the wall is recursive by default: the folders in it
	// are as flat as the package's own listing, and one level at a time would
	// make every nested collection a separate click with nothing to see. The
	// first entry into one marks the tab's temporary override; the view menu
	// flips it without touching the global setting, and leaving the archive
	// drops it.
	if isArchivePath(path) && t.RecursiveOverride == nil {
		t.RecursiveOverride = &recursiveOverrideTrue
	}
	recursive := t.recursive(a.settings.Recursive)
	req := BrowseRequest{
		Path:       path,
		Recursive:  recursive,
		Sort:       t.Sort,
		Desc:       t.Desc,
		ShowHidden: a.settings.ShowHidden,
		ShowOther:  a.settings.ShowOther,
		Limit:      6000,
	}
	go func() {
		res := (FS{}).Browse(req)
		a.update(func() {
			if t.Gen != gen {
				return
			}
			t.Loading = false
			t.Loaded = true
			if res.Error != "" {
				t.Err = res.Error
				t.All, t.Items = nil, nil
				t.pendingSelect = ""
				a.refresh()
				return
			}
			t.Path = res.Path
			t.Name = res.Name
			t.Result = res
			t.All = res.Items
			t.refilter()
			if t.pendingSelect != "" {
				for _, cand := range t.Items {
					if strings.EqualFold(cand.Name, t.pendingSelect) {
						t.Selected = map[string]bool{cand.ID: true}
						t.Anchor = cand.ID
						break
					}
				}
				t.pendingSelect = ""
			}
			if a.pendingOpenPath != "" {
				want := a.pendingOpenPath
				a.pendingOpenPath = ""
				for _, cand := range t.Items {
					if strings.EqualFold(cleanDisplayPath(cand.Path), cleanDisplayPath(want)) {
						t.Selected = map[string]bool{cand.ID: true}
						t.Anchor = cand.ID
						a.openViewer(cand)
						break
					}
				}
			}
			if !keepScroll {
				// A new folder starts at the top, unless a restored tab had a
				// saved offset for this path.
				if t.Scroll.Y() < 0 {
					t.Scroll.ScrollTo(0, 0)
				}
			}
			if a.win != nil {
				a.setWindowTitle(t)
			}
			a.persist()
			a.refresh()
		})
	}()
}

func (a *App) newTab(path string) {
	if path == "" {
		path = startPath
	}
	t := newTab(a.nextID, path)
	a.nextID++
	t.Sort = a.settings.Sort
	t.Desc = a.settings.Desc
	if cur := a.tab(); cur != nil {
		t.Filter = validMediaFilter(cur.Filter)
	}
	a.tabs = append(a.tabs, t)
	a.active = len(a.tabs) - 1
	a.scrollActiveTab = true
	a.loadTab(t, false)
	a.persist()
}

func (a *App) persist() {
	if len(a.tabs) == 0 {
		return
	}
	tabs := make([]TabState, 0, len(a.tabs))
	for _, t := range a.tabs {
		if t.Path == "" {
			continue
		}
		tabs = append(tabs, TabState{Path: t.Path, Sort: t.Sort, Desc: t.Desc, Filter: validMediaFilter(t.Filter), Scroll: float64(t.Scroll.Y())})
	}
	a.settings.Tabs = tabs
	a.settings.ActiveTab = a.active
	if t := a.tab(); t != nil {
		a.settings.LastPath = t.Path
		a.settings.Sort = t.Sort
		a.settings.Desc = t.Desc
	}
	a.settings.Sidebar = a.sidebar
	a.settings.SidebarWidth = a.sidebarWidth
	_ = saveSettings(a.settings)
}
