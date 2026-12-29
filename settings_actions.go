package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) toggleSidebar() {
	a.sidebar = !a.sidebar
	a.settings.Sidebar = a.sidebar
	_ = saveSettings(a.settings)
	a.syncWindowMinimum()
	a.refresh()
}

// syncWindowMinimum keeps the native resize floor in step with a visible
// sidebar. Changing the sidebar width must not leave the right workbench below
// the width its tab row needs, and restoring an older window state should not
// resurrect the pre-split 720×460 floor.
func (a *App) syncWindowMinimum() {
	if a.win == nil {
		return
	}
	minW := windowMinWidth(a.sidebar, a.sidebarWidth)
	a.win.SetMinimumSize(minW, minWindowHeight)
	if a.maximized || a.fullscreen {
		return
	}
	b := a.win.Bounds()
	if b.Width > 0 && (b.Width < minW || b.Height < minWindowHeight) {
		a.win.SetSize(max(b.Width, minW), max(b.Height, minWindowHeight))
	}
}

func (a *App) toggleRecursive() {
	// Inside an archive the flip is the tab's temporary override, the same
	// switch the view menu offers; elsewhere it is the global setting.
	t := a.tab()
	if t != nil && isArchivePath(t.Path) {
		v := !t.recursive(a.settings.Recursive)
		t.RecursiveOverride = &v
	} else {
		a.settings.Recursive = !a.settings.Recursive
		_ = saveSettings(a.settings)
	}
	a.reloadActive()
}

func (a *App) toggleHidden() {
	a.settings.ShowHidden = !a.settings.ShowHidden
	_ = saveSettings(a.settings)
	// Folder trees depend on hidden entries; start them over.
	a.treeGen++
	a.treeLoaded = map[string]bool{}
	a.treeKids = map[string][]TreeEntry{}
	a.reloadActive()
}

func (a *App) setThumbSize(delta int) {
	n := a.settings.ThumbSize + delta
	if n < 96 {
		n = 96
	}
	if n > 480 {
		n = 480
	}
	a.settings.ThumbSize = n
	_ = saveSettings(a.settings)
	a.refresh()
}

func (a *App) openSettings() {
	a.fillSettingsDraft(a.settings)
	a.settingsUI.Query = ""
	a.fontPickerOpen = false
	a.fontPickerQuery = ""
	a.fontPendingRemove = ""
	a.fontErr = ""
	a.cacheInfo = thumbCacheInfo()
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	a.settingsModalOpen = true
	a.settingsConfirm = false
	a.settingsCloseAfter = nil
	a.showSettings = true
	a.refresh()
}

// settingsEditingEqual compares only the fields the settings surface can edit.
// Favorites, tabs and the last path are application state that happen to share
// the Settings file, not unsaved preference changes.
func settingsEditingEqual(a, b Settings) bool {
	return a.Theme == b.Theme &&
		a.InterfaceFont == b.InterfaceFont &&
		a.ThumbSize == b.ThumbSize &&
		a.GridGap == b.GridGap &&
		a.ShowCardNames == b.ShowCardNames &&
		a.Sort == b.Sort &&
		a.Desc == b.Desc &&
		a.ShowHidden == b.ShowHidden &&
		a.ShowOther == b.ShowOther &&
		a.Recursive == b.Recursive &&
		a.Sidebar == b.Sidebar &&
		a.SidebarWidth == b.SidebarWidth &&
		a.InfoPanel == b.InfoPanel &&
		a.ViewerAutoImmersive == b.ViewerAutoImmersive &&
		a.PlayVideo == b.PlayVideo &&
		a.LoopVideo == b.LoopVideo &&
		a.CacheLimitMB == b.CacheLimitMB &&
		a.ViewerPreload == b.ViewerPreload &&
		a.ViewerHoldZoom == b.ViewerHoldZoom &&
		a.ViewerHoldFit == b.ViewerHoldFit &&
		a.SidePrev == b.SidePrev &&
		a.SideNext == b.SideNext &&
		a.SidePrevHold == b.SidePrevHold &&
		a.SideNextHold == b.SideNextHold &&
		a.ThumbPrefetch == b.ThumbPrefetch &&
		a.ThumbPrefetchMax == b.ThumbPrefetchMax &&
		a.ShowPlaces == b.ShowPlaces &&
		a.ViewerAutoFullRes == b.ViewerAutoFullRes
}

func (a *App) settingsDirty() bool {
	return !settingsEditingEqual(a.settings, a.commitSettingsDraft())
}

// requestSettingsClose is the only path that closes the settings surface for
// a user action. A modal's X, Escape and backdrop click all arrive here; with
// no edits it closes at once, otherwise it asks before dropping the draft.
func (a *App) requestSettingsClose() {
	if !a.showSettings || a.settingsConfirm {
		return
	}
	if !a.settingsDirty() {
		a.closeSettingsNow()
		return
	}
	// Keep the editor behind the confirmation. The settings modal's own X,
	// Escape and backdrop handling flip the shared open flag before this runs;
	// restoring it here means the warning sits over the draft it is protecting
	// rather than over the browser page.
	a.settingsModalOpen = true
	a.settingsConfirm = true
	a.refresh()
}

// requestSettingsCloseAfter closes settings and runs an explicit follow-up,
// such as opening help or about. With pending edits the user decides first;
// continuing to edit cancels the follow-up.
func (a *App) requestSettingsCloseAfter(after func()) {
	a.settingsCloseAfter = after
	a.requestSettingsClose()
}

func (a *App) closeSettingsNow() {
	a.showSettings = false
	a.settingsModalOpen = false
	a.settingsConfirm = false
	a.fontPickerOpen = false
	a.fontPickerQuery = ""
	a.fontPendingRemove = ""
	a.fontErr = ""
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	after := a.settingsCloseAfter
	a.settingsCloseAfter = nil
	if after != nil {
		a.later(after)
	}
	a.refresh()
}

// fillSettingsDraft copies persisted settings into the editable draft. Controls
// bind to these retained fields, not to locals rebuilt every frame: a Changed
// notice arrives on the following build pass, when a local would already have
// been reset to the old value.
func (a *App) fillSettingsDraft(s Settings) {
	a.draft = s
	a.draft.Favorites = append([]Favorite(nil), s.Favorites...)
	a.draft.StarredPaths = append([]Favorite(nil), s.StarredPaths...)
	a.draft.Tabs = append([]TabState(nil), s.Tabs...)
	a.draftTheme = s.Theme
	a.draftSort = s.Sort
	a.draftThumbSize = float64(s.ThumbSize)
	a.draftGridGap = float64(s.GridGap)
	a.draftSidebarW = float64(s.SidebarWidth)
	a.draftCacheLimit = float64(s.CacheLimitMB)
	a.draftPrefetchMax = float64(s.ThumbPrefetchMax)
	a.draftPreload = float64(s.ViewerPreload)
	a.draftArchivePasswords = strings.Join(s.ArchivePasswords, "\n")
}

// commitSettingsDraft writes values owned by controls that need a numeric or
// keyed model back into the Settings copy before range checks and persistence.
func (a *App) commitSettingsDraft() Settings {
	a.draft.Theme = a.draftTheme
	a.draft.Sort = a.draftSort
	a.draft.ThumbSize = int(math.Round(a.draftThumbSize))
	a.draft.GridGap = int(math.Round(a.draftGridGap))
	a.draft.SidebarWidth = int(math.Round(a.draftSidebarW))
	a.draft.CacheLimitMB = int(math.Round(a.draftCacheLimit))
	a.draft.ThumbPrefetchMax = int(math.Round(a.draftPrefetchMax))
	a.draft.ViewerPreload = int(math.Round(a.draftPreload))
	a.draft.ArchivePasswords = parseArchivePasswords(a.draftArchivePasswords)
	return a.draft
}

func (a *App) resetSettingsDraft() {
	favorites := append([]Favorite(nil), a.draft.Favorites...)
	starred := append([]Favorite(nil), a.draft.StarredPaths...)
	tabs := append([]TabState(nil), a.draft.Tabs...)
	active := a.draft.ActiveTab
	lastPath := a.draft.LastPath
	passwords := append([]string(nil), a.draft.ArchivePasswords...)
	s := defaultSettings()
	s.Favorites = favorites
	s.StarredPaths = starred
	s.Tabs = tabs
	s.ActiveTab = active
	s.LastPath = lastPath
	s.ArchivePasswords = passwords
	a.fillSettingsDraft(s)
	a.refresh()
}

func (a *App) applySettings() {
	s := mergeSettings(defaultSettings(), a.commitSettingsDraft())
	a.settings = s
	a.sidebar = s.Sidebar
	a.sidebarWidth = s.SidebarWidth
	_ = saveSettings(s)
	setInterfaceFont(resolveInterfaceFontPreference(s.InterfaceFont))
	a.syncWindowMinimum()
	a.showSettings = false
	a.settingsModalOpen = false
	a.settingsConfirm = false
	a.fontPickerOpen = false
	a.fontPickerQuery = ""
	a.fontPendingRemove = ""
	a.fontErr = ""
	a.settingsCloseAfter = nil
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	if a.viewer.Open {
		a.scheduleViewerPreload()
	}
	a.applyTheme()
	if t := a.tab(); t != nil {
		t.Sort = s.Sort
		t.Desc = s.Desc
	}
	a.treeGen++
	a.treeLoaded = map[string]bool{}
	a.treeKids = map[string][]TreeEntry{}
	// A raised threshold or a switched-off feature must stop the fill that is
	// already running, not only the next one: reloadActive would leave the
	// current listing's queued work in place until it drained.
	if !s.ThumbPrefetch || s.ThumbPrefetchMax > 0 {
		a.cancelThumbPrefetch()
		a.dropTasksOfKind(taskKindFill)
	}
	a.reloadActive()
	// The active tab's sort is part of persisted tab state, not only the
	// defaults in Settings. Write it after the active tab has been updated.
	a.persist()
}

func (a *App) applyTheme() {
	// The headless tester has no application loop for Theme.SetSource to
	// notify; theme selection is a window concern, not a model concern.
	if a.win == nil {
		return
	}
	var src mygo.ThemeSource
	switch a.settings.Theme {
	case "light":
		src = mygo.ThemeLight
	case "dark":
		src = mygo.ThemeDark
	default:
		src = mygo.ThemeSystem
	}
	mygo.Theme.SetSource(src)
	a.refresh()
}

// uiTheme picks the native widget theme. It follows the desktop's accent and
// accessibility preferences while honoring the app's light/dark choice.
// The gallery palette keeps chrome warm and quiet around photographs; the
// viewer swaps to its own neutral darkroom palette.
func (a *App) uiTheme() *ui.Theme {
	c := ui.Current()
	if !a.themeDetected {
		a.systemDark = c.Theme().Dark
		a.themeDetected = true
	}
	dark := a.systemDark
	switch a.settings.Theme {
	case "dark":
		dark = true
	case "light":
		dark = false
	}
	// Hand the engine the same theme it already shows until one of its inputs
	// changes. A fresh *ui.Theme on every refresh reads as a theme change to
	// the engine, which then re-shapes and re-rasters every text on the frame
	// after it: a full layout pass the refresh did not need.
	key := themeCacheKey(dark)
	if a.themeCache != nil && a.themeKey == key {
		return a.themeCache
	}
	t := galleryPalette(dark)
	applyThemePreferences(t)
	a.themeCache, a.themeKey = t, key
	return t
}

// themeCacheKey names everything a palette is built from, so a cached theme is
// only reused while all of it is unchanged. The interface font is part of it.
func themeCacheKey(dark bool) string {
	p := ui.Current().Preferences()
	return fmt.Sprintf("%t|%s|%t|%g", dark, interfaceFont(), p.HighContrast, p.TextScale)
}

// darkroomTheme is the viewer's palette, built once per set of preferences for
// the same reason as uiTheme: the engine must keep seeing one theme while
// nothing about it changed.
func (a *App) darkroomTheme() *ui.Theme {
	key := themeCacheKey(true)
	if a.viewerTheme != nil && a.viewerKey == key {
		return a.viewerTheme
	}
	t := viewerPalette()
	applyThemePreferences(t)
	a.viewerTheme, a.viewerKey = t, key
	return t
}

func (a *App) clearCache() {
	_, _ = clearThumbCache()
	a.cacheInfo = thumbCacheInfo()
	for _, e := range a.thumbs {
		if e != nil && e.Bmp != nil {
			e.Bmp.ReleasePixels()
		}
	}
	a.thumbs = map[string]*thumbEntry{}
	a.thumbLoad = map[string]bool{}
	a.thumbBytes = 0
	a.cancelThumbPrefetch()
	if t := a.tab(); t != nil {
		// A manual clear should leave the cache empty until the user browses,
		// so mark the current listing as already filled.
		a.prefetchTab = t
		a.prefetchGen = t.Gen
		a.prefetchNext = len(t.All)
	}
	if a.thumbQueue != nil {
		a.thumbQueue.reset()
	}
	a.refresh()
}
