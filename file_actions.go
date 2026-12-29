package main

import (
	"path/filepath"
	"sort"
	"strings"
)

func (a *App) beginRename() {
	if a.tabReadOnly() {
		a.showStatusNotice("网络位置是只读的，不能重命名")
		return
	}
	it := a.tab().selectedOne()
	if it == nil {
		return
	}
	a.renameTarget = it
	a.renameDraft = it.Name
	a.renameErr = ""
	a.renameOpen = true
	a.refresh()
}

func renameName(it *Item, typed string) (string, string) {
	name := strings.TrimSpace(typed)
	// A folder has no extension to preserve; a name containing a dot is
	// still a complete folder name.
	if it == nil || it.Kind == "folder" {
		return name, ""
	}
	oldExt := filepath.Ext(it.Name)
	if oldExt != "" && filepath.Ext(name) == "" {
		name += oldExt
	}
	if oldExt != "" && !strings.EqualFold(filepath.Ext(name), oldExt) {
		return name, "扩展名不能修改"
	}
	return name, ""
}

func (a *App) commitRename() {
	it := a.renameTarget
	if it == nil {
		a.renameOpen = false
		a.refresh()
		return
	}
	name := strings.TrimSpace(a.renameDraft)
	if name == "" || name == it.Name {
		a.renameOpen = false
		a.refresh()
		return
	}
	var errMsg string
	name, errMsg = renameName(it, name)
	if errMsg != "" {
		a.renameErr = errMsg
		a.refresh()
		return
	}
	newPath, err := (AppSvc{}).Rename(it.Path, name)
	if err != nil {
		a.renameErr = err.Error()
		a.refresh()
		return
	}
	a.renameOpen = false
	a.renameErr = ""
	// Select the renamed file once the new listing arrives.
	newName := filepath.Base(newPath)
	if t := a.tab(); t != nil {
		t.pendingSelect = newName
		a.invalidateTree(filepath.Dir(newPath))
	}
	a.reloadActive()
}

func (a *App) beginNewFolder() {
	if a.tabReadOnly() {
		a.showStatusNotice("网络位置是只读的，不能新建文件夹")
		return
	}
	a.newFolderOpen = true
	a.newFolderDraft = "新建文件夹"
	a.newFolderErr = ""
	a.refresh()
}

func (a *App) commitNewFolder() {
	t := a.tab()
	if t == nil {
		a.newFolderOpen = false
		a.refresh()
		return
	}
	_, err := (AppSvc{}).NewFolder(t.Path, a.newFolderDraft)
	if err != nil {
		a.newFolderErr = err.Error()
		a.refresh()
		return
	}
	a.newFolderOpen = false
	a.newFolderErr = ""
	a.invalidateTree(t.Path)
	a.reloadActive()
}

func (a *App) askDelete(permanent bool) {
	if a.tabReadOnly() {
		a.showStatusNotice("网络位置是只读的，不能删除文件")
		return
	}
	if len(a.tab().Selected) == 0 {
		return
	}
	a.confirmPermanent = permanent
	a.confirmDeleteOpen = true
	a.refresh()
}

func (a *App) doDelete() {
	t := a.tab()
	if t == nil {
		a.confirmDeleteOpen = false
		a.refresh()
		return
	}
	permanent := a.confirmPermanent
	ids := make([]string, 0, len(t.Selected))
	for id := range t.Selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	failed := []string{}
	for _, id := range ids {
		it, ok := items.Get(id)
		if !ok {
			continue
		}
		if err := (AppSvc{}).Delete(it.Path, permanent); err != nil {
			failed = append(failed, it.Name+": "+err.Error())
		}
	}
	a.confirmDeleteOpen = false
	// A deleted file may have been collected; the sidebar count must not keep
	// counting it.
	a.invalidateLiveFavorites()
	a.invalidateTree(t.Path)
	a.reloadActive()
	if len(failed) > 0 {
		a.errorMsg = strings.Join(failed, "\n")
	}
}

func (a *App) showError(msg string) {
	a.errorMsg = msg
	a.refresh()
}
