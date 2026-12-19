package main

import (
	"fmt"
	"strings"
)

func (a *App) revealSelected() {
	t := a.tab()
	if t == nil {
		return
	}
	if it := t.selectedOne(); it != nil {
		if isRemotePath(it.Path) {
			a.showStatusNotice("网络位置不在资源管理器里显示")
			return
		}
		if isArchivePath(it.Path) {
			a.showStatusNotice("压缩包内没有可显示的文件")
			return
		}
		_ = (AppSvc{}).Reveal(it.Path)
		return
	}
	if isRemotePath(t.Path) {
		a.showStatusNotice("网络位置不在资源管理器里显示")
		return
	}
	if isArchivePath(t.Path) {
		// The archive itself is a real file; reveal its container.
		if container, _, err := archiveParts(t.Path); err == nil {
			_ = (AppSvc{}).Reveal(container)
		}
		return
	}
	_ = (AppSvc{}).OpenFolder(t.Path)
}

func (a *App) openSelectedExternal() {
	if it := a.tab().selectedOne(); it != nil {
		if err := (AppSvc{}).OpenExternal(it.Path); err != nil {
			a.showError(err.Error())
		}
	}
}

// copySelectedPath copies one path, or every selected path one per line. The
// selection bar offers it for a run too, because pasting a list of photos into
// another tool is the common reason to select several in the first place.
func (a *App) copySelectedPath() {
	t := a.tab()
	if t == nil {
		return
	}
	if it := t.selectedOne(); it != nil {
		_ = (AppSvc{}).CopyText(it.Path)
		a.showStatusNotice("已复制路径")
		return
	}
	selected := t.selectedItems()
	if len(selected) == 0 {
		return
	}
	paths := make([]string, 0, len(selected))
	for _, it := range selected {
		paths = append(paths, it.Path)
	}
	// Windows clipboard consumers expect CRLF between lines.
	_ = (AppSvc{}).CopyText(strings.Join(paths, "\r\n"))
	a.showStatusNotice(fmt.Sprintf("已复制 %d 条路径", len(paths)))
}

func (a *App) selectOnly(id string) {
	t := a.tab()
	if t == nil {
		return
	}
	t.Selected = map[string]bool{id: true}
	t.Anchor = id
	a.refresh()
}

func (a *App) toggleSelect(id string, add bool) {
	t := a.tab()
	if t == nil {
		return
	}
	if add {
		if t.Selected[id] {
			delete(t.Selected, id)
		} else {
			t.Selected[id] = true
		}
		t.Anchor = id
	} else {
		t.Selected = map[string]bool{id: true}
		t.Anchor = id
	}
	a.refresh()
}

// setMultiSelect turns the tab's multi-select mode on or off. Leaving the mode
// keeps the selection: the user switched modes to act on what is selected, not
// to throw it away.
func (a *App) setMultiSelect(on bool) {
	t := a.tab()
	if t == nil {
		return
	}
	t.MultiSelect = on
	if !on && len(t.Selected) == 0 {
		t.Anchor = ""
	}
	a.refresh()
}

// exitMultiSelect leaves the mode and clears what was selected.
func (a *App) exitMultiSelect() {
	t := a.tab()
	if t == nil {
		return
	}
	t.MultiSelect = false
	t.Selected = map[string]bool{}
	t.Anchor = ""
	a.refresh()
}

// selectSameKind extends the selection to every visible item of the same kind
// as the anchor, which is how "star all these videos" becomes one action.
func (a *App) selectSameKind() {
	t := a.tab()
	if t == nil {
		return
	}
	one := t.selectedOne()
	if one == nil && t.Anchor != "" {
		one = t.byID(t.Anchor)
	}
	if one == nil {
		return
	}
	for _, it := range t.Items {
		if it.Kind == one.Kind {
			t.Selected[it.ID] = true
		}
	}
	t.MultiSelect = true
	t.Anchor = one.ID
	a.refresh()
}

// invertSelection flips every visible item's selected state.
func (a *App) invertSelection() {
	t := a.tab()
	if t == nil {
		return
	}
	next := make(map[string]bool, len(t.Selected))
	for _, it := range t.Items {
		if !t.Selected[it.ID] {
			next[it.ID] = true
		}
	}
	t.Selected = next
	t.MultiSelect = true
	a.refresh()
}

func (a *App) selectRange(toID string) {
	t := a.tab()
	if t == nil {
		return
	}
	to := t.indexOf(toID)
	from := t.indexOf(t.Anchor)
	if from < 0 || to < 0 {
		t.Selected = map[string]bool{toID: true}
		t.Anchor = toID
		a.refresh()
		return
	}
	if from > to {
		from, to = to, from
	}
	t.Selected = map[string]bool{}
	for i := from; i <= to; i++ {
		t.Selected[t.Items[i].ID] = true
	}
	a.refresh()
}

func (a *App) selectAll() {
	t := a.tab()
	if t == nil {
		return
	}
	for _, it := range t.Items {
		t.Selected[it.ID] = true
	}
	if len(t.Items) > 0 {
		t.Anchor = t.Items[0].ID
	}
	t.MultiSelect = true
	a.refresh()
}

func (a *App) clearSelection() {
	if t := a.tab(); t != nil {
		t.Selected = map[string]bool{}
		t.MultiSelect = false
		t.Anchor = ""
	}
	a.refresh()
}

func isMediaKind(kind string) bool {
	return kind == "image" || kind == "video"
}

func mediaFilterMatch(it *Item, filter string) bool {
	if it == nil {
		return false
	}
	// Folders stay visible in every filtered view so the browser never
	// becomes a dead end: the folder remains the way to reach more media.
	// Archive cards belong to 全部 alone — the other three views are the
	// quiet media gallery the user asked for.
	switch filter {
	case "view":
		return it.Kind == "folder" || it.Kind == "image" || it.Kind == "video"
	case "image":
		return it.Kind == "folder" || it.Kind == "image"
	case "video":
		return it.Kind == "folder" || it.Kind == "video"
	}
	return true
}

func validMediaFilter(filter string) string {
	switch filter {
	case "view", "image", "video":
		return filter
	default:
		return "all"
	}
}

// activateItem is the one place a grid tile is opened: folders and archives
// navigate, images/videos enter the viewer, and other files go to their
// default app. A file on a share or inside a package is copied out first: the
// app can read those bytes even though Windows cannot.
func (a *App) activateItem(it *Item) {
	if it == nil {
		return
	}
	switch {
	case it.Kind == "folder":
		a.goTo(it.Path, true)
	case it.Kind == archiveKind:
		// A container opens into its own virtual folder.
		a.goTo(archiveRootPath(it.Path), true)
	case isMediaKind(it.Kind):
		a.openViewer(it)
	default:
		if err := (AppSvc{}).OpenExternal(it.Path); err != nil {
			a.showError(err.Error())
		}
	}
}
