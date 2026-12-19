package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Tab is one folder open in the window. The grid, the search field and the
// scroll position all belong to a tab, so switching tabs restores them.
type Tab struct {
	ID   int
	Path string
	Name string
	Sort string
	Desc bool
	// Filter narrows the grid to a view, images or videos while keeping
	// folders navigable. "" and "all" show every kind, archives included.
	Filter string
	// RecursiveOverride is the tab's temporary answer to "flat or recursive".
	// nil follows the settings; inside an archive it starts at true, because
	// a package opens to its whole wall at once, and the view menu flips the
	// override without touching the global setting. The pointer is the
	// tri-state: a plain bool cannot say "not overridden".
	RecursiveOverride *bool
	Query             string
	// AppliedQuery is the query the filtered Items were built from. The search
	// field writes Query as the user types; comparing the two catches an edit
	// even when a widget's Changed flag has already been consumed.
	AppliedQuery string
	Scroll       *ui.ScrollState
	History      []string
	Loading      bool
	Loaded       bool
	Err          string
	Result       DirResult
	All          []*Item
	Items        []*Item
	Selected     map[string]bool
	Anchor       string
	// MultiSelect turns a plain click into a toggle. The grid starts in
	// single-select mode so clicking a photo never leaves a selection bar
	// hovering over the folder; multi-select is entered from the context menu.
	MultiSelect bool
	// pendingSelect names a file to select once the next listing arrives; it is
	// used after a rename, where the grid is still showing the pre-rename rows.
	pendingSelect string
	Gen           int
}

func newTab(id int, path string) *Tab {
	return &Tab{
		ID:       id,
		Path:     path,
		Name:     displayName(path),
		Sort:     "name",
		Filter:   "all",
		Selected: map[string]bool{},
		Scroll:   ui.NewScrollState(),
	}
}

// recursiveOverrideTrue backs the archive default: the same bool every time,
// so the override pointer has something to point at without allocating.
var recursiveOverrideTrue = true

// recursive answers what this tab's wall should use: the override when one is
// set, the global setting otherwise.
func (t *Tab) recursive(global bool) bool {
	if t.RecursiveOverride != nil {
		return *t.RecursiveOverride
	}
	return global
}

func (t *Tab) refilter() {
	q := strings.ToLower(strings.TrimSpace(t.Query))
	t.AppliedQuery = t.Query
	// Only the unrestricted views skip the loop; the archive filter has its
	// own match rule and runs through it like the solo media filters.
	if q == "" && (t.Filter == "" || t.Filter == "all") {
		t.Items = t.All
	} else {
		itemsOut := make([]*Item, 0, len(t.All))
		for _, it := range t.All {
			if q != "" && !strings.Contains(strings.ToLower(it.Name), q) {
				continue
			}
			if !mediaFilterMatch(it, t.Filter) {
				continue
			}
			itemsOut = append(itemsOut, it)
		}
		t.Items = itemsOut
	}
	for id := range t.Selected {
		found := false
		for _, it := range t.Items {
			if it.ID == id {
				found = true
				break
			}
		}
		if !found {
			delete(t.Selected, id)
		}
	}
	if t.Anchor != "" && !t.hasID(t.Anchor) {
		t.Anchor = ""
	}
}

func (t *Tab) hasID(id string) bool {
	for _, it := range t.Items {
		if it.ID == id {
			return true
		}
	}
	return false
}

func (t *Tab) indexOf(id string) int {
	for i, it := range t.Items {
		if it.ID == id {
			return i
		}
	}
	return -1
}

func (t *Tab) selectedItems() []*Item {
	out := make([]*Item, 0, len(t.Selected))
	for _, it := range t.Items {
		if t.Selected[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

func (t *Tab) selectedOne() *Item {
	if len(t.Selected) != 1 {
		return nil
	}
	for _, it := range t.Items {
		if t.Selected[it.ID] {
			return it
		}
	}
	return nil
}

func (a *App) restoreTabs() {
	s := a.settings
	for _, st := range s.Tabs {
		if st.Path == "" {
			continue
		}
		if stt, err := os.Stat(st.Path); err != nil || !stt.IsDir() {
			continue
		}
		t := newTab(a.nextID, st.Path)
		a.nextID++
		if st.Sort != "" {
			t.Sort = st.Sort
		}
		t.Desc = st.Desc
		t.Filter = validMediaFilter(st.Filter)
		if st.Scroll > 0 {
			t.Scroll.ScrollTo(0, float32(st.Scroll))
		}
		a.tabs = append(a.tabs, t)
		if len(a.tabs) > 12 {
			break
		}
	}
	if len(a.tabs) == 0 {
		a.tabs = append(a.tabs, newTab(a.nextID, startPath))
		a.nextID++
	}
	a.active = s.ActiveTab
	if a.active < 0 || a.active >= len(a.tabs) {
		a.active = 0
	}
}

// setWindowTitle names the window after the tab. A share shows its full
// address: "PHOTOS" alone does not say which machine it came from.
func (a *App) setWindowTitle(t *Tab) {
	if a.win == nil || t == nil {
		return
	}
	// A share shows its alias when it has one and its address otherwise: the
	// alias is what the user named it, and the address is the fallback that
	// still says which machine it came from. An archive shows the container's
	// path, which is what "trip.zip" alone does not say.
	name := t.Name
	if isArchivePath(t.Path) {
		name = t.Path
	} else if isRemotePath(t.Path) {
		if alias := remoteAliasForPath(t.Path); alias != "" {
			name = alias
		} else {
			name = t.Path
		}
	}
	a.win.SetTitle(name + " — FlowVision")
}

func (a *App) reloadActive() {
	a.loadTab(a.tab(), false)
}

func (a *App) activateTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.active = i
	a.scrollActiveTab = true
	t := a.tabs[i]
	if !t.Loaded && !t.Loading {
		a.loadTab(t, false)
	} else if t.Loaded {
		if a.win != nil {
			a.setWindowTitle(t)
		}
	}
	a.persist()
	a.refresh()
}

func (a *App) closeTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	if len(a.tabs) == 1 {
		// Keep one tab alive; closing the last one returns to the Pictures
		// folder rather than quitting under the user.
		a.goTo(resolveStartPath(), false)
		return
	}
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	} else if a.active > i {
		a.active--
	}
	if a.active < 0 {
		a.active = 0
	}
	a.scrollActiveTab = true
	if t := a.tab(); t != nil && !t.Loaded {
		a.loadTab(t, false)
	}
	a.persist()
	a.refresh()
}

func (a *App) goTo(path string, pushHistory bool) {
	t := a.tab()
	if t == nil || path == "" {
		return
	}
	path = cleanDisplayPath(path)
	// A container's disk path opens its virtual root: the tree, the grid and
	// the CLI all hand goTo the file, and every one of them means "browse the
	// archive".
	if !isArchivePath(path) && isArchiveFile(path) {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			path = archiveRootPath(path)
		}
	}
	if strings.EqualFold(path, t.Path) && t.Loaded {
		return
	}
	if pushHistory && t.Path != "" {
		t.History = append(t.History, t.Path)
		if len(t.History) > 40 {
			t.History = t.History[len(t.History)-40:]
		}
	}
	t.Path = path
	t.Name = displayName(path)
	t.Selected = map[string]bool{}
	t.Anchor = ""
	// Multi-select is a mode for the folder being viewed. Carrying it into the
	// next folder would make the first click there toggle instead of select.
	t.MultiSelect = false
	t.pendingSelect = ""
	// The recursive override belongs to the place being viewed: entering a
	// fresh archive starts it at recursive again, leaving one drops the
	// override and follows the setting. Moving between two archives re-arms
	// the default rather than carrying the user's last flip over.
	t.RecursiveOverride = nil
	t.Scroll.ScrollTo(0, 0)
	a.loadTab(t, false)
}

func (a *App) goBack() {
	t := a.tab()
	if t == nil || len(t.History) == 0 {
		return
	}
	path := t.History[len(t.History)-1]
	t.History = t.History[:len(t.History)-1]
	t.Path = path
	t.Name = displayName(path)
	t.Selected = map[string]bool{}
	t.Anchor = ""
	t.MultiSelect = false
	t.pendingSelect = ""
	t.Scroll.ScrollTo(0, 0)
	a.loadTab(t, false)
}

func (a *App) up() {
	t := a.tab()
	if t == nil {
		return
	}
	res := (FS{}).Parent(t.Path)
	if res.Found && !strings.EqualFold(res.Path, t.Path) {
		a.goTo(res.Path, true)
	}
}

func (a *App) sibling(dir int) {
	t := a.tab()
	if t == nil {
		return
	}
	res := (FS{}).Sibling(t.Path, dir, a.settings.ShowHidden)
	if res.Found && res.Path != "" && !strings.EqualFold(res.Path, t.Path) {
		a.goTo(res.Path, true)
	}
}

func (a *App) openPathArgument(path string) {
	path = strings.Trim(path, `"`)
	if isRemotePath(path) {
		// A virtual path has no os.Stat and no file name to select.
		a.goTo(path, true)
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		path = strings.TrimSpace(path)
		st, err = os.Stat(path)
	}
	if err != nil {
		return
	}
	// A container from the command line opens into its own virtual folder.
	if !st.IsDir() && isArchiveFile(path) {
		a.goTo(archiveRootPath(path), true)
		return
	}
	want := path
	var selectName string
	if !st.IsDir() {
		want = filepath.Dir(path)
		selectName = filepath.Base(path)
	}
	want = cleanDisplayPath(want)
	for i, t := range a.tabs {
		if strings.EqualFold(t.Path, want) {
			a.active = i
			if selectName != "" {
				if t.Loaded {
					t.Selected = map[string]bool{}
					for _, it := range t.Items {
						if strings.EqualFold(it.Name, selectName) {
							t.Selected[it.ID] = true
							t.Anchor = it.ID
							break
						}
					}
				} else {
					t.pendingSelect = selectName
				}
			}
			a.refresh()
			return
		}
	}
	a.newTab(want)
	if selectName != "" {
		if t := a.tab(); t != nil {
			t.pendingSelect = selectName
		}
	}
}

func (a *App) pickFolder() {
	start := ""
	if t := a.tab(); t != nil {
		start = t.Path
	}
	go func() {
		path, err := (AppSvc{}).PickFolder(start)
		if err != nil || path == "" {
			return
		}
		a.update(func() {
			if a.tab() == nil {
				a.newTab(path)
				return
			}
			a.goTo(path, true)
		})
	}()
}

// byID finds a visible item by its stable id.
func (t *Tab) byID(id string) *Item {
	for _, it := range t.Items {
		if it.ID == id {
			return it
		}
	}
	return nil
}
