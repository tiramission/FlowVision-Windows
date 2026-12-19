package main

import (
	"fmt"
	"os"
	"strings"
)

// toggleFavoritePath adds an image or video to the favorites folder, or
// removes it when it is already there.
func (a *App) toggleFavoritePath(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	if a.isFavorite(path) {
		a.removeFavorite(path)
		return
	}
	if isArchivePath(path) {
		// A favorite points at a file that must stay where it is; an entry
		// inside a container cannot outlive the archive being moved, and the
		// archive itself is not a picture.
		a.showStatusNotice("压缩包暂不支持收藏")
		return
	}
	kind, _ := classify(path)
	if !isMediaKind(kind) {
		a.showStatusNotice("收藏夹只收图片和视频")
		return
	}
	fav := Favorite{Path: path, Name: displayName(path), Kind: kind}
	if !isRemotePath(path) {
		if st, err := os.Stat(path); err == nil {
			fav.Size = st.Size()
			fav.Mtime = st.ModTime().Unix()
		}
	}
	a.settings.Favorites = append(a.settings.Favorites, fav)
	_ = saveSettings(a.settings)
	a.invalidateLiveFavorites()
	a.showStatusNotice("已加入收藏夹")
	a.refreshFavoritesTab()
	a.refresh()
}

// toggleItemFavorites collects the selected images and videos, or removes them
// when all of them are already collected. A mixed selection adds the missing
// ones, which is what a user pressing the same button twice expects to undo.
func (a *App) toggleItemFavorites() {
	t := a.tab()
	if t == nil {
		return
	}
	if isArchivePath(t.Path) {
		a.showStatusNotice("压缩包暂不支持收藏")
		return
	}
	media := make([]*Item, 0, len(t.Selected))
	for _, it := range t.selectedItems() {
		if isMediaKind(it.Kind) {
			media = append(media, it)
		}
	}
	if len(media) == 0 {
		a.showStatusNotice("收藏夹只收图片和视频")
		return
	}
	allSaved := true
	for _, it := range media {
		if !a.isFavorite(it.Path) {
			allSaved = false
			break
		}
	}
	if allSaved {
		for _, it := range media {
			a.removeFavorite(it.Path)
		}
		a.showStatusNotice(fmt.Sprintf("已移出收藏夹 %d 项", len(media)))
		return
	}
	added := 0
	for _, it := range media {
		if a.isFavorite(it.Path) {
			continue
		}
		a.settings.Favorites = append(a.settings.Favorites, favoriteFromItem(it))
		added++
	}
	_ = saveSettings(a.settings)
	a.invalidateLiveFavorites()
	a.showStatusNotice(fmt.Sprintf("已加入收藏夹 %d 项", added))
	a.refreshFavoritesTab()
}

// removeFavorite drops one entry. The filter copies instead of reusing the
// backing array: an in-place append would leave the stored settings holding a
// longer slice of the same array, and the next save would resurrect the entry.
func (a *App) removeFavorite(path string) {
	out := make([]Favorite, 0, len(a.settings.Favorites))
	for _, f := range a.settings.Favorites {
		if !sameFavorite(f, path) {
			out = append(out, f)
		}
	}
	a.settings.Favorites = out
	_ = saveSettings(a.settings)
	a.invalidateLiveFavorites()
	a.refreshFavoritesTab()
	a.refresh()
}

// refreshFavoritesTab reloads the virtual folder when it is on screen. Its
// listing comes from settings, not from the disk, so nothing else would tell
// the grid that an entry was added or removed.
func (a *App) refreshFavoritesTab() {
	if t := a.tab(); t != nil && isFavoritesPath(t.Path) {
		a.loadTab(t, true)
	}
}

func (a *App) isFavorite(path string) bool {
	for _, f := range a.settings.Favorites {
		if sameFavorite(f, path) {
			return true
		}
	}
	return false
}
