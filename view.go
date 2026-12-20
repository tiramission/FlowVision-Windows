package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// view builds the window's view once. State lives in the app's fields; what
// the view shows is bound through memos over viewRev, so refresh() wakes only
// the values that changed instead of remaking the tree.
func (a *App) view() {
	c := ui.Current()
	// Each window's view makes its own revision: a signal belongs to the
	// window that made it, and a second Tester on the same app needs its own.
	if a.viewRev == nil || a.viewRevOwner != c {
		a.viewRev = ui.NewSignal(0)
		a.viewRevOwner = c
		a.frameLoop = nil
	}
	// Controls inside internal/components edit the app's plain fields and call
	// components.Touch to ask for a frame; this is that hook.
	components.Touch = a.refresh
	components.Press = func(down bool) {
		a.viewMu.Lock()
		a.pointerDown = down
		a.viewMu.Unlock()
	}
	// The window's theme follows the viewer: the darkroom has its own palette,
	// the gallery its light or dark one.
	ui.Effect(func() {
		a.viewRev.Get()
		if a.viewer.Open {
			vt := viewerPalette()
			applyThemePreferences(vt)
			c.SetTheme(vt)
		} else {
			c.SetTheme(a.uiTheme())
		}
	})
	// One frame loop for the window's life: worker results and refresh
	// requests are applied on the thread making the frame.
	if a.frameLoop == nil {
		a.frameLoop = ui.OnFrame(func(ui.Frame) bool {
			// The debug watchdog reads this to tell a stuck UI thread from an
			// idle one (hang_watchdog.go).
			beat()
			a.drainModel()
			a.applyTick()
			return true
		})
	}
	// A refresh asked for while the view is being built is applied after it.
	a.viewMu.Lock()
	a.buildingView = true
	a.viewMu.Unlock()
	defer func() {
		a.viewMu.Lock()
		a.buildingView = false
		again := a.refreshPending
		a.refreshPending = false
		a.viewMu.Unlock()
		if again {
			a.bumpView()
		}
	}()
	// The viewer owns the whole window while it is open. Showing only its
	// branch keeps the normal chrome's hit targets — most notably the maximize
	// button's snap-layout zone under the info icon — out of the window.
	ui.Show(a.memo(func() bool { return a.viewer.Open }), func() {
		a.viewerOverlay()
	}, func() {
		a.shell()
	})
}

// memo derives a value from the app's fields, recomputed when refresh() bumps
// viewRev; its readers wake only when the value changed.
func (a *App) memo[T comparable](fn func() T) *ui.Memo[T] {
	return ui.NewMemo(func() T {
		a.viewRev.Get()
		return fn()
	})
}

// openSignal returns the signal for a dialog's or menu's open field. The field
// stays the app's truth: refresh copies it into the signal, and a dismissal
// (Escape, a press outside), which writes the signal false, copies it back.
func (a *App) openSignal(p *bool) *ui.Signal[bool] {
	sig := components.BindBool(p)
	ui.Watch(sig.Get, func(v, prev bool) {
		if v == prev || v {
			return
		}
		if *p {
			*p = false
			a.refresh()
		}
	})
	return sig
}

// memoS is memo for a slice, equal deciding whether it changed.
func (a *App) memoS[T any](fn func() []T, equal func(a, b []T) bool) *ui.Memo[[]T] {
	return ui.NewMemoFunc(func() []T {
		a.viewRev.Get()
		return fn()
	}, equal)
}

func (a *App) shell() {
	if a.sidebarScroll == nil {
		a.sidebarScroll = ui.NewScrollState()
	}
	if a.tabScroll == nil {
		a.tabScroll = ui.NewScrollState()
	}
	a.viewShortcuts()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		// The sidebar is a genuine left column, not a strip below the title
		// bar. Its surface and hairline run the full height of the window,
		// while the workbench owns the title bar, toolbar, content and status.
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			ui.Show(a.memo(func() bool { return a.sidebar }), func() {
				a.sidebarView()
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				a.titleBar()
				a.toolbar()
				a.content()
				a.statusBar()
			})
		})
		// Draw the shell's internal grid at one level. Letting each panel paint
		// its own edge made the vertical sidebar rule change width where the
		// header, navigation and footer met it, and put the footer/status
		// dividers on two different y positions. These overlays join at exact
		// coordinates and sit above every surface.
		a.shellHairlines()
	})
	a.selectionBar()
	a.gridMenuOverlay()
	a.viewMenuOverlay()
	a.selectMenuOverlay()
	// Dialogs bound to signals of their own.
	a.renameModal()
	a.newFolderModal()
	a.deleteModal()
	a.errorModal()
	a.aboutModal()
	a.settingsModal()
	a.settingsDiscardModal()
	a.helpModal()
	a.updateModal()
	a.remoteDialog()
	a.tasksOverlay()
	a.runPending()
}

const titleBarHeight float32 = 48

// The browse toolbar is one command row under the tab strip. It replaces the
// previous two-row title/search stack, giving the media canvas more height.
const toolbarHeight float32 = 52

// The sidebar footer and the workbench status bar share one height so their
// top hairlines form a single full-width line, not two steps.
const bottomBarHeight float32 = 40

// On the minimum window the default 248 DIP sidebar would take over a quarter
// of the width. Keep a deliberately narrow sidebar, but collapse the ordinary
// range and any wide setting that would leave too little workbench beside it.
// A wide 520 DIP sidebar still gets its stored width once the window can spare
// both it and a comfortable command row.
func (a *App) sidebarLayoutWidth(windowW float32) float32 {
	if !a.sidebar {
		return 0
	}
	w := float32(a.sidebarWidth)
	if windowW > 0 && w > compactSidebarMax &&
		(windowW < compactSidebarThreshold || windowW < w+compactSidebarWorkbench) {
		w = compactSidebarMax
	}
	return w
}

// shellHairlines paints the frame's internal joints after all panels. A
// 1 DIP line at the sidebar edge runs continuously through the brand header,
// navigation, footer and status bar; the title-bar and bottom dividers run the
// full width. Painting these here avoids child borders fighting over the same
// corner pixels.
func (a *App) shellHairlines() {
	// Resolve the hairline against the panel surface once. Drawing a translucent
	// rule twice at a T-junction darkened the joint by another alpha step; an
	// opaque pre-blended color keeps every segment the same weight.
	c := ui.Current()
	hair := func() s.Color {
		th := c.Theme()
		return th.Border.Alpha(.55).Over(th.Surface)
	}
	winW := func() float32 { return c.Size().Get().Width }
	winH := func() float32 { return c.Size().Get().Height }
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(titleBarHeight), s.Height(1), s.Background(hair)).PassThrough(true)
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(func() float32 { return winH() - bottomBarHeight }), s.Height(1), s.Background(hair)).PassThrough(true)
	ui.Show(a.memo(func() bool { return a.sidebar }), func() {
		ui.Box().Style(s.Position(s.Absolute),
			s.Left(func() float32 { return a.sidebarLayoutWidth(winW()) - 1 }),
			s.Top(0), s.Width(1), s.Height(winH), s.Background(hair)).PassThrough(true)
	})
}

// brandContent draws the app mark and wordmark. It is shared by the sidebar
// header and the collapsed-sidebar title bar so the identity stays in the same
// visual language in both layouts.
func (a *App) brandContent() {
	ui.Box().Style(s.Width(28), s.Height(28), s.Radius(9), s.Background(s.Palette.Accent.Alpha(.13)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		components.Icon(lucide.Images).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
	})
	components.Text("FlowVision").FontSize(13).FontWeight(600).SingleLine()
}

// brandHeader is the 48 DIP header at the top of the full-height sidebar. The
// shared shell divider below it continues into the workbench title bar; its
// right edge meets the sidebar's full-height vertical hairline.
func (a *App) brandHeader() {
	ui.Row().Style(s.Height(titleBarHeight), s.Width(s.Fill), s.Background(s.Palette.Surface), s.Padding(0, 0, 0, 16), s.Gap(9), s.Align(s.Center)).DragWindow().
		Children(func() { a.brandContent() })
}

// titleBar is the workbench's title bar. With the sidebar open, the brand lives
// in the sidebar header and this row starts at the sidebar's right hairline; with
// the sidebar collapsed the brand returns here and the row spans the window.
func (a *App) titleBar() {
	bar := ui.Row().Style(s.Height(titleBarHeight), s.Width(s.Fill), s.Background(s.Palette.Surface), s.Gap(8), s.Align(s.Center)).DragWindow()
	bar.Style(s.When(a.memo(func() bool { return !a.sidebar }), s.Padding(0, 0, 0, 12)))
	bar.Children(func() {
		// With the sidebar collapsed the brand returns here and the strip spans
		// the window.
		ui.Show(a.memo(func() bool { return !a.sidebar }), func() {
			brand := ui.Row().Style(s.Height(titleBarHeight), s.Gap(9), s.Padding(0, 6, 0, 0), s.Align(s.Center)).DragWindow()
			brand.Children(func() { a.brandContent() })
			ui.Box().Style(s.Width(1), s.Height(22), s.Background(s.Palette.Border), s.Margin(0, 4))
			components.IconButton(lucide.PanelLeftOpen(), "展开侧栏 (Ctrl+B)", components.IconButtonPlain).
				OnClick(a.toggleSidebar)
		})
		a.tabStrip()
		a.windowControls()
	})
}

// windowControls draws the minimize, maximize/restore, fullscreen/exit and
// close buttons that replace the hidden system buttons. They sit at the far
// right of the title bar, full height, as native caption buttons do. The
// glyphs follow the window's state by swapping branches, so the app tracks
// the state through OnMaximize/OnUnmaximize only to bump its revision.
func (a *App) windowControls() {
	minimize := func() {
		if a.win != nil {
			a.win.Minimize()
		}
	}
	maximize := func() {
		if a.win == nil {
			return
		}
		if a.maximized {
			a.win.Unmaximize()
		} else {
			a.win.Maximize()
		}
	}
	ui.Row().Style(s.Height(titleBarHeight), s.Gap(0)).Children(func() {
		a.windowControl(lucide.Minus(), "最小化", false, false, minimize)
		// Maximize and restore share one button; fullscreen is a separate mode,
		// so it is not folded into maximize.
		ui.Show(a.memo(func() bool { return !a.fullscreen }), func() {
			a.windowControl(lucide.Square(), "最大化", false, true, maximize)
		})
		ui.Show(a.memo(func() bool { return a.fullscreen }), func() {
			a.windowControl(lucide.Minimize2(), "退出全屏 (F11)", false, false, a.toggleWindowFullscreen)
		})
		ui.Show(a.memo(func() bool { return !a.fullscreen }), func() {
			a.windowControl(lucide.Fullscreen(), "全屏 (F11)", false, false, a.toggleWindowFullscreen)
		})
		a.windowControl(lucide.X(), "关闭", true, false, func() {
			if a.win != nil {
				a.win.Close()
			}
		})
	})
}

func (a *App) windowControl(icon *ui.SVG, label string, danger, maximize bool, action func()) {
	b := ui.ButtonBase().Label(label).Style(
		s.Width(46), s.Height(titleBarHeight), s.Padding(0), s.Radius(0),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.Text.Alpha(.08))),
		s.Pressed(s.Background(s.Palette.Text.Alpha(.14))),
	)
	if danger {
		b.Style(
			s.Hover(s.Background(s.Palette.Danger), s.TextColor(s.RGB(255, 255, 255))),
			s.Pressed(s.Background(s.RGB(196, 43, 28))),
		)
	}
	b.Children(func() {
		if maximize {
			// One button draws the restore glyph while the window is maximized.
			ui.Show(a.memo(func() bool { return a.maximized }), func() {
				components.Icon(lucide.Copy()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			}, func() {
				components.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		components.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
	if maximize {
		b.MaximizeButton()
	}
	if action != nil {
		b.OnClick(func() { a.later(action) })
	}
}

// viewShortcuts keeps the original single-letter browsing keys and the
// refresh/find keys working while the focus is outside a text field.
func (a *App) viewShortcuts() {
	ui.Shortcut(0, ui.KeyW, func() { a.up() })
	ui.Shortcut(0, ui.KeyS, func() { a.goBack() })
	ui.Shortcut(0, ui.KeyA, func() { a.sibling(-1) })
	ui.Shortcut(0, ui.KeyD, func() { a.sibling(1) })
	ui.Shortcut(0, ui.KeyF5, func() { a.loadTab(a.tab(), false) })
	ui.Shortcut(0, ui.KeyF1, a.openHelp)
	ui.Shortcut(0, ui.KeyF11, func() { a.toggleWindowFullscreen() })
	ui.Shortcut(ui.Ctrl, ui.KeyF, func() {
		a.searchOpen = true
		a.focusSearch = true
		a.refresh()
	})
}

func (a *App) sidebarView() {
	c := ui.Current()
	side := ui.Column().Style(
		s.Width(func() float32 { return a.sidebarLayoutWidth(c.Size().Get().Width) }),
		s.Height(s.Fill), s.Background(s.Palette.Surface))
	side.Children(func() {
		// The sidebar owns the app mark at the top of its full-height column.
		// The workbench title bar starts to its right, so the tab row and its
		// left hairline share one continuous boundary instead of two offsets.
		a.brandHeader()
		// The scroll tracks its place, which ScrollIntoView needs: a container
		// that does not keep where it was would jump back on every rebuild.
		// Width(Fill) matters: a scroll view without it sizes itself to its
		// content, so every row inside was as wide as its own label and the
		// rest of the row took no clicks.
		ui.ScrollView().Key("sidebar-scroll").TrackScroll(a.sidebarScroll).
			Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.Padding(8, 6, 8, 8)).Children(func() {
			components.Sidebar().Children(func() {
				components.SidebarSection("收藏", func() {
					// The favorites folder collects files; the rows below it
					// keep folders. One section, because both answer "where do
					// I go back to".
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						ui.For(a.memoS(a.sideFavoritesRows, slices.Equal), func(r sideRow) string { return r.Key }, a.sideRow)
					})
					ui.Show(a.memo(func() bool {
						return len(a.settings.StarredPaths) == 0 && len(a.liveFavorites()) == 0
					}), func() {
						components.Text("右键图片或视频加入收藏夹，点路径栏的星标收藏文件夹").
							FontSize(10.5).TextColor(s.Palette.TextMuted).Padding(2, 6).SingleLine()
					})
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						ui.For(a.memoS(a.sideStarredRows, slices.Equal), func(r sideRow) string { return r.Key }, a.sideRow)
					})
				})

				ui.Show(a.memo(func() bool { return a.settings.ShowPlaces }), func() {
					components.SidebarSection("位置", func() {
						ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
							ui.For(a.memoS(a.sidePlaceRows, slices.Equal), func(r sideRow) string { return r.Key }, a.sideRow)
						})
					})
				})

				components.SidebarSection("驱动器", func() {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						ui.For(a.memoS(a.sideDriveRows, slices.Equal), func(r sideRow) string { return r.Key }, a.sideRow)
					})
				})

				components.SidebarSectionWithActions("远程", func() {
					components.IconButton(lucide.Plus(), "添加远程位置", components.IconButtonCompact).
						OnClick(func() { a.later(a.openRemoteDialog) })
				}, func() {
					ui.Show(a.memo(func() bool { return len(a.settings.RemoteShares) == 0 }), func() {
						components.Text(`添加 SMB 或 WebDAV 共享，例如 smb://nas/photos`).FontSize(10.5).
							TextColor(s.Palette.TextMuted).Padding(2, 6).SingleLine().Ellipsis("…")
					})
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						ui.For(a.memoS(a.sideRemoteRows, slices.Equal), func(r sideRow) string { return r.Key }, a.sideRow)
					})
				})

				components.SidebarSectionWithActions("文件夹", func() {
					ui.Show(a.memo(func() bool {
						t := a.tab()
						if t == nil {
							return false
						}
						p := cleanDisplayPath(t.Path)
						return a.treeLoaded[p] && len(a.treeKids[p]) > 0
					}), func() {
						n := a.memo(func() int {
							t := a.tab()
							if t == nil {
								return 0
							}
							return len(a.treeKids[cleanDisplayPath(t.Path)])
						})
						chip := components.Text(a.memo(func() string { return fmt.Sprintf("%d 项", n.Get()) })).
							FontSize(9.5).FontWeight(600).TextColor(s.Palette.TextMuted.Alpha(.78)).
							Padding(0, 5).Radius(4).Background(s.Palette.Text.Alpha(.04)).Shrink(0)
						chip.Element.Tooltip(a.memo(func() string {
							return fmt.Sprintf("当前文件夹有 %d 个子文件夹", n.Get())
						}))
					})
					components.IconButton(lucide.RefreshCw(), "刷新文件夹树", components.IconButtonCompact).
						OnClick(func() {
							if t := a.tab(); t != nil {
								a.invalidateTree(t.Path)
							}
						})
				}, func() {
					a.sidebarFolders()
				})
			})
		})

		ui.Row().Style(s.Height(bottomBarHeight), s.Padding(7, 8, 7, 8), s.Gap(2), s.Background(s.Palette.Surface)).
			Children(func() {
				components.IconButton(lucide.SlidersHorizontal(), "设置", components.IconButtonPlain).
					OnClick(a.openSettings)
				components.IconButton(lucide.Keyboard(), "快捷键帮助", components.IconButtonPlain).
					OnClick(a.openHelp)
				ui.Spacer()
				components.IconButton(lucide.PanelLeftClose(), "收起侧栏 (Ctrl+B)", components.IconButtonPlain).
					OnClick(a.toggleSidebar)
				components.Text("v"+appVersion()).FontSize(9.5).TextColor(s.Palette.TextMuted.Alpha(.75)).Padding(0, 4)
			})
	})
}

// sideRow is one navigation row of the sidebar sections. The list memos give
// tables of these, and For remakes only the rows whose row changed — the two
// whose Active flipped when the tab moved, or the one renamed.
type sideRow struct {
	Kind     string // favorites | starred | place | drive | remote
	Key      string
	Name     string
	Path     string
	IconKind string // the place's icon kind for a place row
	Active   bool
	Count    int
	Share    remoteShare
	Tip      string
}

// sideFavoritesRows is the single entry to the virtual favorites folder.
func (a *App) sideFavoritesRows() []sideRow {
	// Count what the folder would actually show, not what the settings hold:
	// a collected file that has since been deleted is already hidden from the
	// grid, and a count that disagrees with it reads as a bug.
	count := len(a.liveFavorites())
	active := false
	if t := a.tab(); t != nil {
		active = isFavoritesPath(t.Path) && !a.viewer.Open
	}
	label := favoritesName
	if count > 0 {
		label = fmt.Sprintf("%s (%d)", favoritesName, count)
	}
	return []sideRow{{
		Kind: "favorites", Key: "sidebar-favorites", Name: label,
		Path: favoritesPath, Active: active, Count: count,
		Tip: "收藏夹 · 只收图片和视频",
	}}
}

// sideStarredRows is the 收藏 list: folders kept as places.
func (a *App) sideStarredRows() []sideRow {
	starred := a.settings.StarredPaths
	if len(starred) == 0 {
		return nil
	}
	out := make([]sideRow, 0, len(starred))
	tab := a.tab()
	for _, f := range starred {
		active := tab != nil && strings.EqualFold(cleanDisplayPath(f.Path), cleanDisplayPath(tab.Path))
		out = append(out, sideRow{
			Kind: "starred", Key: "starred-" + favoriteKey(f.Path), Name: favoriteLabel(f),
			Path: f.Path, Active: active, Tip: f.Path,
		})
	}
	return out
}

func (a *App) sidePlaceRows() []sideRow {
	out := make([]sideRow, 0, len(a.places))
	tab := a.tab()
	for _, p := range a.places {
		active := tab != nil && strings.EqualFold(cleanDisplayPath(p.Path), cleanDisplayPath(tab.Path))
		// A favorite and a built-in location can point at the same folder.
		// Keep both rows available, but let the favorite carry the active
		// highlight so the sidebar never shows two identical current
		// locations at once.
		if active && a.isFavorite(p.Path) {
			active = false
		}
		out = append(out, sideRow{
			Kind: "place", Key: p.Path, Name: p.Name, Path: p.Path, IconKind: p.Icon,
			Active: active, Tip: p.Path,
		})
	}
	return out
}

func (a *App) sideDriveRows() []sideRow {
	out := make([]sideRow, 0, len(a.drives))
	tab := a.tab()
	for _, p := range a.drives {
		active := tab != nil && strings.EqualFold(cleanDisplayPath(p.Path), cleanDisplayPath(tab.Path))
		if active && a.isFavorite(p.Path) {
			active = false
		}
		out = append(out, sideRow{
			Kind: "drive", Key: p.Path, Name: displayName(p.Path), Path: p.Path,
			Active: active, Tip: p.Path,
		})
	}
	return out
}

func (a *App) sideRemoteRows() []sideRow {
	shares := a.settings.RemoteShares
	if len(shares) == 0 {
		return nil
	}
	out := make([]sideRow, 0, len(shares))
	tab := a.tab()
	for _, share := range shares {
		root := remoteRoot(share)
		active := tab != nil && strings.EqualFold(remoteShareKey(tab.Path), remoteShareKey(root))
		// The row shows the alias when there is one and the address otherwise;
		// the tooltip always carries the address, so a short name never hides
		// where it actually points.
		name := remoteAlias(share)
		tooltip := root + "\n远程位置（只读）"
		if name == "" {
			name = strings.TrimPrefix(strings.TrimPrefix(root, remoteSMB+"://"), remoteWebDAV+"://")
		} else {
			tooltip = name + "\n" + root + "\n远程位置（只读）"
		}
		out = append(out, sideRow{
			Kind: "remote", Key: root, Name: name, Path: root, Share: share,
			Active: active, Tip: tooltip,
		})
	}
	return out
}

// sideRow builds one navigation row of a sidebar section.
func (a *App) sideRow(r sideRow) {
	var icon *ui.SVG
	switch r.Kind {
	case "favorites":
		icon = lucide.Star()
	case "starred":
		icon = lucide.FolderBookmark()
	case "place":
		icon = placeIcon(r.IconKind)
	case "drive":
		icon = lucide.HardDrive()
	case "remote":
		icon = remoteProtocolIcon(r.Share.Protocol)
	default:
		icon = lucide.Folder()
	}
	row := components.SidebarItemWithLeading(r.Name, r.Active, func(size float32) {
		color := s.Palette.TextMuted.Alpha(.9)
		if r.Kind == "favorites" && r.Count > 0 {
			color = s.Palette.Accent.Alpha(.72)
		}
		if r.Active {
			color = s.Palette.Accent
		}
		components.Icon(icon).Style(s.Width(size), s.Height(size), s.TextColor(color))
	})
	row.Key(r.Key).Tooltip(r.Tip)
	switch r.Kind {
	case "favorites":
		row.OnClick(func() { a.goTo(favoritesPath, true) })
		components.ContextMenu(row.Element, func(m *components.Menu) {
			// The action goes on the item itself. A menu's build runs when the
			// menu opens, so a flag set as the item is chosen is never read back
			// by the build that would act on it.
			m.Item("打开收藏夹").OnClick(func() { a.later(func() { a.goTo(favoritesPath, true) }) })
			m.Item("清空收藏夹").Disabled(r.Count == 0).OnClick(func() { a.later(a.clearFavorites) })
		})
	case "starred":
		path := r.Path
		row.OnClick(func() { a.goTo(path, true) })
		components.ContextMenu(row.Element, func(m *components.Menu) {
			m.Item("打开").OnClick(func() { a.later(func() { a.goTo(path, true) }) })
			m.Item("在资源管理器中显示").OnClick(func() { a.later(func() { _ = (AppSvc{}).OpenFolder(path) }) })
			m.Item("取消收藏").OnClick(func() { a.later(func() { a.toggleStarredPath(path) }) })
		})
	case "remote":
		share, root := r.Share, r.Path
		row.OnClick(func() { a.goTo(root, true) })
		components.ContextMenu(row.Element, func(m *components.Menu) {
			m.Item("打开").OnClick(func() { a.later(func() { a.goTo(root, true) }) })
			m.Item("编辑连接…").OnClick(func() { a.later(func() { a.editRemoteShare(share) }) })
			m.Item("断开连接").OnClick(func() { a.later(func() { a.disconnectRemoteShare(share) }) })
			m.Item("移除").OnClick(func() { a.later(func() { a.removeRemoteShare(share) }) })
		})
	default:
		row.OnClick(func() { a.goTo(r.Path, true) })
	}
}

// clearFavorites empties the virtual folder.
func (a *App) clearFavorites() {
	if len(a.settings.Favorites) == 0 {
		return
	}
	n := len(a.settings.Favorites)
	a.settings.Favorites = nil
	_ = saveSettings(a.settings)
	a.invalidateLiveFavorites()
	a.showStatusNotice(fmt.Sprintf("已清空收藏夹（%d 项）", n))
	if t := a.tab(); t != nil && isFavoritesPath(t.Path) {
		a.reloadActive()
	}
	a.refresh()
}

func placeIcon(kind string) *ui.SVG {
	switch kind {
	case "home":
		return lucide.House()
	case "pictures":
		return lucide.Images()
	case "desktop":
		return lucide.Monitor()
	case "downloads":
		return lucide.Download()
	case "documents":
		return lucide.FileText()
	case "videos":
		return lucide.Video()
	}
	return lucide.Folder()
}

// sidebarFolders renders the current folder as the root of a real tree. The
// previous section listed only the root's children, so the folder the section
// belonged to had no visible row and the first child looked like a stray item.
// folderNode is one row of the sidebar's 文件夹 tree. Path is the row's
// identity: two branches holding a folder of the same name stay distinct, and
// the expansion state is keyed by it.
type folderNode struct {
	Path    string
	Name    string
	Archive bool
	// Root marks the folder being browsed: always open, and its children are
	// the section's subject.
	Root bool
	// Kids are the scanned children, nil until the folder has been read.
	Kids []folderNode
}

func (a *App) sidebarFolders() {
	// The tree belongs to the folder being browsed: another folder makes it
	// anew; inside, the roots follow the scans and the rows bind selection
	// and expansion.
	ui.DynamicOn(a.memo(func() string {
		t := a.tab()
		if t == nil {
			return ""
		}
		return cleanDisplayPath(t.Path) + "\x00" + t.Name
	}).Get, func(key string) {
		tab := a.tab()
		if tab == nil || key == "" {
			a.folderTreeNote("没有打开的文件夹", false, 4)
			return
		}
		a.folderTree(tab)
	})
}

func sameFolderNodes(x, y []folderNode) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		a, b := x[i], y[i]
		if a.Path != b.Path || a.Name != b.Name || a.Archive != b.Archive || a.Root != b.Root || !sameFolderNodes(a.Kids, b.Kids) {
			return false
		}
	}
	return true
}

func (a *App) folderTree(tab *Tab) {
	p := cleanDisplayPath(tab.Path)
	a.ensureTree(p)
	rootName := tab.Name
	if rootName == "" {
		rootName = displayName(p)
	}
	// The folder and the ones beside it in one list, in the order the file
	// system gives them: pinning the current folder to the top made the
	// section read as a tree with a root, when it is a row of places to
	// switch between. The current folder keeps its disclosure arrow and its
	// sub folders; the others are leaves, because their own children would
	// turn the section into a directory listing.
	roots := ui.NewMemoFunc(func() []folderNode {
		a.viewRev.Get()
		return a.folderTreeRoots(p, rootName)
	}, sameFolderNodes)

	// The tree owns the disclosure arrows and the assistive-technology states
	// that go with them. The app's own open flags stay the truth: the set is
	// filled from them, and a row the user toggles writes back into them.
	tree := ui.TreeBase(roots,
		func(n folderNode) string { return n.Path },
		func(n folderNode) []folderNode { return n.Kids },
		func(n folderNode, r ui.TreeRow) { a.folderTreeRow(n, r) },
	)
	if a.treeExpanded == nil {
		a.treeExpanded = ui.NewSet[string]()
	}
	set := a.treeExpanded
	walk := func(fn func(n folderNode)) {
		var w func(n folderNode)
		w = func(n folderNode) {
			fn(n)
			for _, kid := range n.Kids {
				w(kid)
			}
		}
		for _, n := range roots.Peek() {
			w(n)
		}
	}
	// fill copies the app's open flags into the set, touching only what
	// differs.
	fill := func() {
		want := map[string]bool{}
		walk(func(n folderNode) {
			if n.Root || len(n.Kids) > 0 {
				if a.folderNodeOpen(n) {
					want[n.Path] = true
				}
			}
		})
		for k := range want {
			if !set.PeekHas(k) {
				set.Add(k)
			}
		}
		for _, k := range set.PeekKeys() {
			if !want[k] {
				set.Delete(k)
			}
		}
	}
	fill()
	tree.Expanded(set)
	// The tree's own chosen style is a solid accent block; the sidebar's
	// language is a quiet tint with the normal text, as the navigation rows
	// above use.
	tree.SelectionColor(ui.Current().Theme().Selection)
	// A row the user toggles writes back into the app's flags.
	ui.WatchFunc(set.Keys, func(keys, _ []string) {
		open := map[string]bool{}
		for _, k := range keys {
			open[k] = true
		}
		for _, n := range roots.Peek() {
			func() {
				var sync func(n folderNode)
				sync = func(n folderNode) {
					if n.Root || len(n.Kids) > 0 {
						a.setFolderNodeOpen(n.Path, open[n.Path])
					}
					for _, kid := range n.Kids {
						sync(kid)
					}
				}
				sync(n)
			}()
		}
	}, slices.Equal)
	// The flags are the truth: a revision that changed them refills the set.
	ui.Effect(func() {
		a.viewRev.Get()
		fill()
	})
	// The row's own start: the indentation and the arrow, which takes its
	// press to itself so a click on it toggles instead of opening the folder.
	// The row being browsed is the tree's selection, so assistive technology
	// reads it as the chosen item rather than only as a tinted row.
	sel := ui.NewSignal("")
	tree.Select(sel)
	// The selection is the folder being browsed, which changes as tabs and
	// folders do: the signal follows it.
	ui.Effect(func() {
		want := ""
		for _, n := range roots.Get() {
			if a.folderNodeSelected(n) {
				want = n.Path
				break
			}
		}
		if sel.Peek() != want {
			sel.Set(want)
		}
	})
	tree.RowHeight(26).Style(s.Width(s.Fill), s.MinWidth(0))
	// The current folder says so when it holds nothing: an empty section with
	// no explanation reads as a failure to load.
	ui.Show(a.memo(func() bool {
		for _, n := range roots.Get() {
			if n.Root && a.treeLoaded[p] && len(n.Kids) == 0 {
				return true
			}
		}
		return false
	}), func() {
		a.folderTreeNote("没有子文件夹", false, 4+14)
	})
}

// folderTreeRoots builds the tree's top level: the current folder among its
// siblings, or alone when there is no parent to list from.
func (a *App) folderTreeRoots(p, rootName string) []folderNode {
	entries, ok, _ := a.folderRowEntries(p, rootName)
	if !ok {
		// No parent to list from (a drive root): the folder is the whole tree.
		// It keeps its arrow until its scan says it holds nothing.
		rootHasKids := !a.treeLoaded[p] || len(a.treeKids[p]) > 0
		return []folderNode{a.folderNodeFor(TreeEntry{Path: p, Name: rootName, HasChildren: rootHasKids}, true)}
	}
	// Inside an archive the current row is its tree row: Parent lands on the
	// folder on disk, the archive sits there as a leaf, and the virtual path
	// matches none of the listings. Recognise it by the container it came
	// from and highlight that row instead of prepending a duplicate.
	currentIsArchive := isArchivePath(p)
	currentContainer := ""
	if currentIsArchive {
		if c2, _, err := archiveParts(p); err == nil {
			currentContainer = strings.ToLower(filepath.Clean(c2))
		}
	}
	out := make([]folderNode, 0, len(entries))
	for _, e := range entries {
		switch {
		case !currentIsArchive && strings.EqualFold(cleanDisplayPath(e.entry.Path), p):
			// The current folder is the section's root. Its arrow shows while
			// its own scan is still landing, and goes away once the scan says it
			// holds no folder: an empty section must not claim expandability.
			rootHasKids := !a.treeLoaded[p] || len(a.treeKids[p]) > 0
			out = append(out, a.folderNodeFor(TreeEntry{Path: p, Name: rootName, HasChildren: rootHasKids}, true))
		case currentIsArchive && e.entry.Archive && currentContainer != "" &&
			strings.EqualFold(strings.ToLower(filepath.Clean(e.entry.Path)), currentContainer):
			// The archive being browsed is this row; the breadcrumb carries the
			// path inside it, the tree shows the container.
			out = append(out, a.folderNodeFor(e.entry, true))
		default:
			// The current folder can arrive here too: folderRowEntries lists it
			// among its siblings, and its own path is what the row is. It is the
			// section's root either way, so it gets its children and its arrow.
			if !currentIsArchive && strings.EqualFold(cleanDisplayPath(e.entry.Path), p) {
				rootHasKids := !a.treeLoaded[p] || len(a.treeKids[p]) > 0
				out = append(out, a.folderNodeFor(TreeEntry{Path: p, Name: rootName, HasChildren: rootHasKids}, true))
				continue
			}
			// A sibling opens no group: its own children would turn the section
			// into a directory listing. It keeps the arrow its scan reports,
			// which is what assistive technology reads as expandable.
			sib := folderNode{Path: e.entry.Path, Name: e.entry.Name, Archive: e.entry.Archive}
			if e.entry.HasChildren {
				sib.Kids = []folderNode{}
			}
			out = append(out, sib)
		}
	}
	return out
}

// folderNodeFor builds one row of the tree with the children it shows right
// now.
//
// Children are built only for a row that is open. A closed row keeps an empty,
// non-nil slice: MyGo draws a disclosure arrow for a node whose slice is not
// nil, which is what assistive technology reads as expandable, and that is all
// a closed row needs. Building every scanned level regardless of whether it was
// open made each frame walk the whole scanned tree — on a deep folder such as
// C:\ that is unbounded work per frame, and the window stopped responding.
func (a *App) folderNodeFor(e TreeEntry, root bool) folderNode {
	p := cleanDisplayPath(e.Path)
	n := folderNode{Path: e.Path, Name: e.Name, Archive: e.Archive, Root: root}
	if root {
		a.ensureTree(p)
	}
	kids := a.treeKids[p]
	if !a.treeLoaded[p] || len(kids) == 0 {
		// Not read yet, or it holds nothing. A row known to have children keeps
		// its arrow, and the scan fills the children in on a later frame.
		if e.HasChildren {
			n.Kids = []folderNode{}
		}
		if !a.treeLoaded[p] {
			a.ensureTree(p)
		}
		return n
	}
	// A row that is closed shows no children, and no deeper level is built:
	// that is what keeps a frame's work bounded. The slice stays empty rather
	// than nil, so the row keeps its arrow and stays expandable.
	if !a.folderNodeOpen(n) {
		n.Kids = []folderNode{}
		return n
	}
	n.Kids = make([]folderNode, 0, len(kids))
	for _, kid := range kids {
		n.Kids = append(n.Kids, a.folderNodeFor(kid, false))
	}
	return n
}

// folderNodeOpen reports whether a node shows its children.
func (a *App) folderNodeOpen(n folderNode) bool {
	p := cleanDisplayPath(n.Path)
	if n.Root {
		return *a.treeRootOpenPtr(p)
	}
	return *a.treeOpenPtr(p)
}

// setFolderNodeOpen records a row the user opened or closed.
func (a *App) setFolderNodeOpen(path string, open bool) {
	p := cleanDisplayPath(path)
	if v, ok := a.treeRootOpen[p]; ok {
		*v = open
		return
	}
	if v, ok := a.treeOpen[p]; ok {
		*v = open
		return
	}
	v := open
	a.treeOpen[p] = &v
}

// folderTreeRow draws one row of the tree: the arrow the tree supplies, the
// folder icon, and the name, over the row's own selection and hover faces.
func (a *App) folderTreeRow(n folderNode, r ui.TreeRow) {
	p := cleanDisplayPath(n.Path)
	sel := a.memo(func() bool { return a.folderNodeSelected(n) })
	// The indentation and the disclosure arrow live in the row itself, before
	// the icon. TreeBase's Prefix puts its element beside the row's content
	// instead of before it, so a row that fills its width kept starting at the
	// same x at every depth and the hierarchy was invisible.
	indent := 14 * float32(r.Depth())
	row := ui.Row().Key(n.Path).Style(
		s.Grow(1), s.MinWidth(0), s.Height(26), s.Gap(5), s.Align(s.Center),
		s.Radius(6), s.PaddingStart(4+indent), s.PaddingEnd(8),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Text.Alpha(.035))),
	).Label(n.Name).FocusRing(true)

	row.Children(func() {
		// The arrow's ink follows the selection: accent while this row is the
		// folder being browsed, muted otherwise.
		arrowInk := a.memo(func() s.Color {
			if sel.Get() {
				return s.Palette.Accent
			}
			return s.Palette.TextMuted.Alpha(.85)
		})
		if r.HasChildren() {
			// The arrow toggles the row and takes the press itself.
			arrow := func(open bool) {
				ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true)).
					OnClick(func() {
						a.setFolderNodeOpen(n.Path, !a.folderNodeOpen(n))
						r.Toggle()
						a.refresh()
					}).
					Draw(func(p *ui.Painter, rr ui.Rect) {
						drawFolderTreeArrow(p, rr, open, arrowInk.Get())
					})
			}
			ui.Show(func() bool { return r.Expanded() }, func() {
				arrow(true)
			}, func() {
				arrow(false)
			})
		} else {
			// Keep the icon aligned with the rows that have an arrow.
			ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true))
		}
		color := func() s.Color {
			if sel.Get() {
				return s.Palette.Accent
			}
			return s.Palette.TextMuted.Alpha(.9)
		}
		icon := func(svg *ui.SVG) {
			components.Icon(svg).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(color))
		}
		label := ui.Row().Style(
			s.Grow(1), s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Radius(4),
		)
		label.Children(func() {
			switch {
			case n.Archive:
				// A container keeps its own icon: it is not a folder, and the
				// open/closed pair would pretend its children live in the tree.
				icon(lucide.FileArchive())
			case n.Root:
				icon(lucide.FolderOpen())
			default:
				ui.Show(func() bool { return r.Expanded() }, func() {
					icon(lucide.FolderOpen())
				}, func() {
					icon(lucide.Folder())
				})
			}
			components.Text(n.Name).FontSize(11.5).SingleLine().Shrink(1).MinWidth(0).Ellipsis("…")
		})
	})
	row.Tooltip(p)
	// One press handler for the whole row, split by where it landed: the band
	// the arrow occupies toggles the branch, the rest opens the folder. Reading
	// the position keeps the two apart even though the label spans the row.
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerRelease || ev.Button != 0 {
			return
		}
		if r.HasChildren() && ev.X < 14*float32(r.Depth())+18 {
			// The row's children are built from the app's open flag, so the
			// flag is what the toggle has to move: letting the tree's own set
			// drive it would need the children to already be there, and a
			// closed row carries none.
			open := a.folderNodeOpen(n)
			a.setFolderNodeOpen(n.Path, !open)
			r.Toggle()
			a.refresh()
			return
		}
		if n.Root {
			// The current folder collapses in place rather than navigating to
			// itself.
			v := a.treeRootOpenPtr(p)
			*v = !*v
			a.refresh()
			return
		}
		a.goTo(n.Path, true)
	})
}

// folderNodeSelected reports whether a node is the folder being browsed. Inside
// an archive the container row stands in for the virtual path.
func (a *App) folderNodeSelected(n folderNode) bool {
	t := a.tab()
	if t == nil {
		return false
	}
	p := cleanDisplayPath(n.Path)
	tp := cleanDisplayPath(t.Path)
	if strings.EqualFold(p, tp) {
		return true
	}
	if isArchivePath(tp) {
		if c2, _, err := archiveParts(tp); err == nil {
			return strings.EqualFold(p, filepath.Clean(c2))
		}
	}
	return false
}

// folderRowEntry is one row of the 文件夹 section: the current folder, or a
// folder beside it.
type folderRowEntry struct {
	entry TreeEntry
}

// folderRowEntries lists the current folder and its siblings together, sorted
// by name as the file system lists them. ok is false when there is no parent
// to list from, as at a drive root.
func (a *App) folderRowEntries(path, name string) ([]folderRowEntry, bool, bool) {
	p := cleanDisplayPath(path)
	res := (FS{}).Parent(p)
	if !res.Found {
		return nil, false, false
	}
	parent := cleanDisplayPath(res.Path)
	if strings.EqualFold(parent, p) {
		return nil, false, false
	}
	a.ensureTree(parent)
	kids := a.treeKids[parent]
	if len(kids) == 0 {
		// The parent is still being read, or it holds only this folder: show
		// the folder alone rather than an empty section. complete says the
		// siblings are known, so centring can wait for them.
		return []folderRowEntry{{entry: TreeEntry{Path: p, Name: name}}},
			true, a.treeLoaded[parent]
	}
	out := make([]folderRowEntry, 0, len(kids))
	seen := false
	// Browsing inside an archive, the current row is the container itself: a
	// virtual path never matches the disk listing, so match through the
	// container and let the tree row below highlight it.
	currentContainer := ""
	if isArchivePath(p) {
		if c2, _, err := archiveParts(p); err == nil {
			currentContainer = strings.ToLower(filepath.Clean(c2))
		}
	}
	for _, kid := range kids {
		if strings.EqualFold(cleanDisplayPath(kid.Path), p) {
			seen = true
		} else if currentContainer != "" && kid.Archive &&
			strings.EqualFold(strings.ToLower(filepath.Clean(kid.Path)), currentContainer) {
			seen = true
		}
		out = append(out, folderRowEntry{entry: kid})
	}
	if !seen {
		// The scan does not know this folder yet, so it cannot be placed among
		// its siblings: list it first rather than lose it.
		out = append([]folderRowEntry{{entry: TreeEntry{Path: p, Name: name}}}, out...)
	}
	return out, true, true
}

// folderTreeCount adds the immediate child count to the section heading. A
// single count is easier to scan than a longer "N subfolders" sentence, so the
// hover tooltip spells it out.
func (a *App) folderTreeCount(t *Tab) {
	p := cleanDisplayPath(t.Path)
	if !a.treeLoaded[p] {
		return
	}
	n := len(a.treeKids[p])
	if n == 0 {
		return
	}

	chip := components.Text(fmt.Sprintf("%d 项", n)).
		FontSize(9.5).FontWeight(600).TextColor(s.Palette.TextMuted.Alpha(.78)).
		Padding(0, 5).Radius(4).Background(s.Palette.Text.Alpha(.04)).Shrink(0)
	chip.Tooltip(fmt.Sprintf("当前文件夹有 %d 个子文件夹", n))
}

// folderTreeNote is the quiet loading/empty row inside a tree, aligned under
// the child folder icons rather than floating at the section edge.
func (a *App) folderTreeNote(text string, loading bool, padStart float32) {
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(26), s.PaddingStart(padStart), s.PaddingEnd(8), s.Gap(6), s.Align(s.Center))
	row.Children(func() {
		if loading {
			components.Spinner(components.SpinnerRing).Style(s.Width(12), s.Height(12)).Label(text)
		} else {
			components.Icon(lucide.Folder()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted.Alpha(.62)))
		}
		components.Text(text).FontSize(10.5).TextColor(s.Palette.TextMuted.Alpha(.88)).
			SingleLine().Shrink(1).MinWidth(0).Ellipsis("…")
	})
}

func drawFolderTreeArrow(p *ui.Painter, r ui.Rect, open bool, color s.Color) {
	var path ui.Path
	if open {
		path.MoveTo(r.X+r.W*.32, r.Y+r.H*.4).
			LineTo(r.X+r.W*.5, r.Y+r.H*.6).
			LineTo(r.X+r.W*.68, r.Y+r.H*.4)
	} else {
		path.MoveTo(r.X+r.W*.4, r.Y+r.H*.32).
			LineTo(r.X+r.W*.6, r.Y+r.H*.5).
			LineTo(r.X+r.W*.4, r.Y+r.H*.68)
	}
	p.StrokePath(&path, 1.2, color)
}

// tabItem is one tab as the strip shows it: the row is keyed by the tab's ID
// and made anew when its name or chosen state changes.
type tabItem struct {
	ID     int
	Name   string
	Active bool
}

func (a *App) tabItems() []tabItem {
	out := make([]tabItem, 0, len(a.tabs))
	for i, t := range a.tabs {
		out = append(out, tabItem{ID: t.ID, Name: t.Name, Active: i == a.active})
	}
	return out
}

func (a *App) tabIndexByID(id int) int {
	for i, t := range a.tabs {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (a *App) tabStrip() {
	strip := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(titleBarHeight), s.Align(s.Center))
	// In the split layout the first tab card starts at the same inset as the
	// content column, instead of floating away from the sidebar hairline.
	strip.Style(s.When(a.memo(func() bool { return a.sidebar }), s.Padding(0, 0, 0, 16)))
	strip.Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(titleBarHeight)).Children(func() {
			ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(s.Fill)).Scrollbars(false).DragWindow().
				TrackScroll(a.tabScroll).Children(func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					ui.For(a.memoS(a.tabItems, slices.Equal), func(t tabItem) int { return t.ID }, func(t tabItem) {
						a.tabRow(t)
					})
				})
			})
			// A clipped tab should fade into the title bar instead of ending in a
			// hard cut when the tab strip scrolls.
			ui.Show(func() bool { return a.tabScroll.X() > 1 }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(36), s.Height(titleBarHeight), ui.GradientFill(ui.LinearGradient{From: s.Palette.
					Surface, To: s.Transparent, Angle: 90})).PassThrough(true)
			})
			ui.Show(func() bool { return a.tabScroll.MaxX()-a.tabScroll.X() > 1 }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Width(36), s.Height(titleBarHeight), ui.GradientFill(ui.LinearGradient{From: s.Transparent, To: s.Palette.
					Surface, Angle: 90})).PassThrough(true)
			})
		})
		// The native menu is keyboard-only once the app draws its own title
		// bar, so keep the update command visible in the title bar. A newer
		// version tints the icon until the user opens or dismisses the panel.
		// The new-tab action stays next to the tab strip; both use the same
		// plain 30×30 face, so the old raised capsule no longer dominates the
		// title bar.
		components.IconButton(lucide.Plus(), "新建标签页 (Ctrl+T)", components.IconButtonPlain).
			Style(s.Width(30), s.Height(30)).Tooltip("新建标签页 (Ctrl+T)").
			OnClick(func() { a.later(func() { a.newTab("") }) })
		updateBtn := components.IconButton(lucide.CloudDownload(), "检查更新", components.IconButtonPlain).
			Style(s.Width(30), s.Height(30)).Tooltip("从 GitHub Release 检查签名更新")
		updateBtn.Style(s.When(a.memo(func() bool { return a.updateAvailable != nil }), s.TextColor(s.Palette.Accent)))
		updateBtn.OnClick(a.checkForUpdates)
	})
}

// tabRow is one tab of the strip. The row is keyed by the tab's ID, so moving
// between tabs remakes only the two rows whose chosen state changed.
func (a *App) tabRow(t tabItem) {
	box := ui.Row().Key(t.ID).Focusable().Style(s.Height(34), s.Gap(7), s.Padding(0, 10), s.PaddingEnd(6), s.Radius(9), s.Align(s.Center))
	box.Style(s.Hover(s.Background(s.Palette.Text.Alpha(.035))))
	if t.Active {
		box.Style(
			s.Background(s.Palette.SurfaceHover.Alpha(.55)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.62)),
		)
	}
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if t.Active {
			p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + r.H - 2, W: r.W - 20, H: 2}, s.Palette.Accent, 1)
		}
	})
	box.Children(func() {
		fgText := s.Palette.TextMuted
		fgIcon := s.Palette.TextMuted.Alpha(.82)
		if t.Active {
			fgText = s.Palette.Text
			fgIcon = s.Palette.Accent
		}
		components.Icon(lucide.FolderOpen()).Style(s.Width(13), s.Height(13), s.TextColor(fgIcon))
		weight := 400
		if t.Active {
			weight = 600
		}
		components.Text(t.Name).SingleLine().MaxWidth(168).FontSize(12).
			TextColor(fgText).FontWeight(weight)
		close := a.tabCloseButton(t.Name, t.Active)
		close.OnClick(func() {
			id := t.ID
			a.later(func() {
				if i := a.tabIndexByID(id); i >= 0 {
					a.closeTab(i)
				}
			})
		})
	})
	box.OnClick(func() {
		if i := a.tabIndexByID(t.ID); i >= 0 {
			a.activateTab(i)
		}
	})
	if t.Active && a.scrollActiveTab {
		a.scrollActiveTab = false
		box.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
}

// tabCloseButton is deliberately quieter than a normal button: a tab row with
// five bordered close buttons reads as a row of tiny input fields.
func (a *App) tabCloseButton(tabName string, active bool) ui.Element {
	b := ui.ButtonBase().Label("关闭标签页 "+tabName).Tooltip("关闭标签页").
		Style(
			s.Width(18), s.Height(18), s.Padding(0), s.Radius(5),
			s.Hover(s.Background(s.Palette.Text.Alpha(.07))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(.13))),
		)
	fg := s.Palette.TextMuted.Alpha(.52)
	if active {
		fg = s.Palette.TextMuted.Alpha(.8)
	}
	b.Children(func() {
		components.Icon(lucide.X()).Style(
			s.Width(11), s.Height(11), s.TextColor(fg),
			s.Hover(s.TextColor(s.Palette.Text)),
		)
	})
	return b
}

func (a *App) toolbar() {
	c := ui.Current()
	// The command row belongs to the active tab: the search field and the sort
	// select bind to that tab's fields, so the row is keyed by the tab and is
	// made anew when another tab becomes active; inside it everything follows
	// signals.
	ui.DynamicOn(a.memo(func() int {
		if t := a.tab(); t != nil {
			return t.ID
		}
		return -1
	}).Get, func(id int) {
		tab := a.tab()
		if tab == nil || id < 0 {
			return
		}
		a.toolbarFor(c, tab)
	})
}

func filterIndexOf(filter string) int {
	switch filter {
	case "view":
		return 1
	case "image":
		return 2
	case "video":
		return 3
	}
	return 0
}

func (a *App) toolbarFor(c *ui.Context, tab *Tab) {
	compact := a.memo(func() bool { return c.Size().Get().Width < 1120 })
	searchVisible := a.memo(func() bool {
		return !compact.Get() || a.searchOpen || tab.Query != "" || a.focusSearch
	})
	// A text edit reaches the field through the input's signal; folding it
	// into the filtered list is done when the query moves.
	query := a.memo(func() string { return tab.Query })
	ui.Effect(func() {
		if query.Get() != tab.AppliedQuery {
			tab.refilter()
			a.refresh()
		}
	})

	divider := func() {
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(s.Palette.Border.Alpha(.55)), s.Margin(2, 6))
	}

	ui.Row().Style(s.Height(toolbarHeight), s.Width(s.Fill), s.Padding(0, 14), s.Gap(4), s.Align(s.Center),
		s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border.Alpha(.5)), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		back := components.IconButton(lucide.ArrowLeft(), "返回", components.IconButtonPlain)
		back.Disabled(a.memo(func() bool { return len(tab.History) == 0 }))
		back.OnClick(func() { a.goBack() })
		components.IconButton(lucide.ArrowUp(), "上一级", components.IconButtonPlain).
			OnClick(a.up)
		divider()

		// The lead of the command row: the breadcrumb trail, a spacer while a
		// compact window shows search, or the folder name when there is no
		// trail to show.
		type lead int
		const (
			leadCrumbs lead = iota
			leadSpacer
			leadName
		)
		leadKind := a.memo(func() lead {
			crumbs, _ := breadcrumbItems(tab.Path, tab.Name)
			if len(crumbs) > 0 && !compact.Get() {
				return leadCrumbs
			}
			if compact.Get() && searchVisible.Get() {
				return leadSpacer
			}
			return leadName
		})
		ui.Show(a.memo(func() bool { return leadKind.Get() == leadCrumbs }), func() {
			a.toolbarCrumbs(tab)
		})
		ui.Show(a.memo(func() bool { return leadKind.Get() == leadSpacer }), func() {
			ui.Spacer()
		})
		ui.Show(a.memo(func() bool { return leadKind.Get() == leadName }), func() {
			components.Text(a.memo(func() string { return tab.Name })).FontSize(13).FontWeight(600).
				SingleLine().Ellipsis("…")
		})

		// Star the folder being viewed. This keeps a place, unlike the
		// favorites folder, which collects images and videos.
		ui.Show(a.memo(func() bool {
			p := tab.Path
			return p != "" && !isFavoritesPath(p) && !isRemotePath(p) && !isArchivePath(p)
		}), func() {
			ui.Show(a.memo(func() bool { return a.isStarredPath(tab.Path) }), func() {
				button := components.IconButton(lucide.Star(), "取消收藏此路径", components.IconButtonPlain)
				button.Style(s.TextColor(s.Palette.Accent))
				button.OnClick(func() {
					p := tab.Path
					a.later(func() { a.toggleStarredPath(p) })
				})
			}, func() {
				button := components.IconButton(lucide.Star(), "收藏此路径", components.IconButtonPlain)
				button.OnClick(func() {
					p := tab.Path
					a.later(func() { a.toggleStarredPath(p) })
				})
			})
		})

		a.toolbarSearch(tab, compact, searchVisible)
		a.toolbarFilter(tab)
		a.toolbarSort(tab, compact)
		divider()
		// Refresh sits outside the overflow menu: it is the one action used
		// repeatedly while browsing, and hiding it behind a menu made a folder
		// refresh a two-step operation.
		components.IconButton(lucide.RefreshCw(), "刷新 (F5)", components.IconButtonPlain).
			OnClick(func() {
				a.later(func() { a.loadTab(tab, false) })
			})
		a.buildViewMenuButton()
		ui.Show(a.memo(func() bool { return !a.sidebar }), func() {
			components.IconButton(lucide.Settings(), "设置", components.IconButtonPlain).
				OnClick(a.openSettings)
		})
	})
}

// toolbarCrumbs is the path trail, made anew as the folder changes.
func (a *App) toolbarCrumbs(tab *Tab) {
	ui.DynamicOn(a.memo(func() string { return tab.Path + "\x00" + tab.Name }).Get, func(string) {
		crumbs, paths := breadcrumbItems(tab.Path, tab.Name)
		if len(crumbs) == 0 {
			return
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
			ui.Breadcrumbs(crumbs, func(i int) {
				if i >= 0 && i < len(paths) {
					path := paths[i]
					a.later(func() { a.goTo(path, true) })
				}
			}).Style(s.Width(s.Fill), s.MinWidth(0)).Label("当前位置：" + tab.Path)
		})
	})
}

// toolbarSearch is the search field, the button that shows it in a compact
// window, and the buttons beside it.
func (a *App) toolbarSearch(tab *Tab, compact, searchVisible *ui.Memo[bool]) {
	ui.Show(a.memo(func() bool { return !searchVisible.Get() }), func() {
		components.IconButton(lucide.Search(), "搜索 (Ctrl+F)", components.IconButtonPlain).
			OnClick(func() {
				a.searchOpen = true
				a.focusSearch = true
				a.refresh()
			})
	})
	ui.Show(searchVisible, func() {
		ui.Box().Key(fmt.Sprintf("search-%d", tab.ID)).Style(
			s.Width(a.memo(func() float32 {
				if compact.Get() {
					return 150
				}
				return 230
			})), s.MinWidth(120)).Children(func() {
			placeholder := a.memo(func() string {
				if isArchivePath(tab.Path) {
					return "搜索此压缩包"
				}
				if isRemotePath(tab.Path) {
					return "搜索此远程位置"
				}
				if tab.recursive(a.settings.Recursive) {
					return "搜索（含子文件夹）"
				}
				return "搜索此文件夹"
			})
			box := components.TextBox(&tab.Query, components.TextBoxOptions{LeadingIcon: lucide.Search()})
			box.Label("搜索").Style(s.Width(s.Fill)).Ref(&a.searchHandle)
			components.SetPlaceholder(box, placeholder)
		})
		// A focus request (Ctrl+F, or the compact search button) is served
		// once the field exists.
		ui.Effect(func() {
			if a.memo(func() bool { return a.focusSearch }).Get() {
				a.focusSearch = false
				a.searchHandle.Focus()
			}
		})
		ui.Show(a.memo(func() bool { return tab.Query != "" }), func() {
			components.IconButton(lucide.X(), "清除搜索", components.IconButtonCompact).
				OnClick(func() {
					tab.Query = ""
					tab.refilter()
					if compact.Get() {
						a.searchOpen = false
					}
					a.refresh()
				})
		}, func() {
			ui.Show(compact, func() {
				components.IconButton(lucide.X(), "收起搜索", components.IconButtonCompact).
					OnClick(func() {
						a.searchOpen = false
						a.refresh()
					})
			})
		})
	})
}

// toolbarFilter is the segmented media filter: 全部 is everything the folder
// holds; 视图 is the quiet gallery: pictures and videos, folders kept for
// navigation.
func (a *App) toolbarFilter(tab *Tab) {
	index := filterIndexOf(tab.Filter)
	values := []string{"all", "view", "image", "video"}
	tabs := components.Tabs(&index, components.TabsSegmented, "全部", "视图", "图片", "视频")
	// Segmented tabs align to the top of their track by default. The command
	// row centers its controls, so opt the track into the row's center line.
	tabs.List.Style(s.AlignSelf(s.Center))
	tabs.List.Label("显示内容，文件夹始终保留")
	// The chosen segment follows the tab's filter, so a filter set elsewhere
	// (the empty state's 显示全部) moves it too.
	want := a.memo(func() int { return filterIndexOf(tab.Filter) })
	ui.Effect(func() {
		if v := want.Get(); tabs.Sig.Peek() != v {
			tabs.Sig.Set(v)
		}
	})
	// A click on a segment picks the filter.
	ui.Watch(tabs.Sig.Get, func(v, prev int) {
		if v == prev || v < 0 || v >= len(values) {
			return
		}
		a.later(func() { a.setMediaFilter(tab, values[v]) })
	})
}

// toolbarSort is the sort field and direction in one control: one row per
// field, and the direction is a property of the field already in use.
// Choosing the field that is already sorted flips it, the way a column header
// does in a file list; choosing another switches to it, ascending.
func (a *App) toolbarSort(tab *Tab, compact *ui.Memo[bool]) {
	sortSel := components.Select(&tab.Sort)
	sortSel.Trigger.Style(s.Width(a.memo(func() float32 {
		if compact.Get() {
			return 92
		}
		return 104
	}))).Label("排序方式，再次选择同一项切换升序降序")
	sortSel.Trigger.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.Show(a.memo(func() bool { return tab.Desc }), func() {
				components.Icon(lucide.ArrowDown()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}, func() {
				components.Icon(lucide.ArrowUp()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
			components.Text(a.memo(func() string { return sortLabel(tab.Sort) })).Grow(1).MinWidth(0).
				SingleLine().FontSize(12).TextColor(s.Palette.Text)
		})
	})
	sortSel.Arrow()
	sortSel.Popup(func(panel ui.Element) {
		// The field is read as the options open: choosing it is what flips the
		// direction, and the select has already written the new one by then.
		beforeSort := tab.Sort
		for _, key := range []string{"name", "date", "size", "type"} {
			key := key
			item := sortSel.Item(key)
			item.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					components.Text(sortLabel(key)).Grow(1).SingleLine()
					if key == tab.Sort {
						// The direction belongs to the field in use, so it
						// shows on that row only.
						ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
							components.Text(sortDirectionLabel(tab.Desc)).FontSize(10).
								TextColor(s.Palette.TextMuted)
							components.Icon(sortDirectionIcon(tab.Desc)).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.
								TextMuted))
						})
					}
				})
			})
			item.OnClick(func() {
				// The select writes the new field into tab.Sort; choosing the
				// field already in use changes nothing there, so that click is
				// what flips the direction.
				if key == beforeSort {
					a.later(func() {
						tab.Desc = !tab.Desc
						a.persist()
						a.loadTab(tab, true)
					})
					return
				}
				a.later(func() {
					tab.Sort, tab.Desc = key, false
					a.persist()
					a.loadTab(tab, true)
				})
			})
		}
	})
}

// breadcrumbItems turns a Windows path into labels and the absolute path each
// ancestor link should open. The final item is the current folder and is not
// interactive, matching components.Breadcrumbs.
func breadcrumbItems(path, name string) ([]string, []string) {
	path = cleanDisplayPath(path)
	if path == "" || path == "." {
		return nil, nil
	}
	if isFavoritesPath(path) {
		// The favorites folder is one place with nothing above it: a crumb
		// trail would offer a root link that resolves to nowhere sensible,
		// and the volume fallback below turned it into C:\.
		return []string{favoritesName}, []string{favoritesPath}
	}
	if isRemotePath(path) {
		return remoteBreadcrumbItems(path, name)
	}
	if isArchivePath(path) {
		return archiveBreadcrumbItems(path)
	}
	volume := filepath.VolumeName(path)
	root := volume
	if root == "" {
		root = string(filepath.Separator)
	} else if !strings.HasSuffix(root, string(filepath.Separator)) {
		root += string(filepath.Separator)
	}
	rootLabel := volume
	if rootLabel == "" {
		rootLabel = string(filepath.Separator)
	}
	rest := strings.TrimPrefix(path, root)
	rest = strings.Trim(rest, string(filepath.Separator))
	labels := []string{rootLabel}
	paths := []string{root}
	if rest != "" {
		current := root
		for _, segment := range strings.Split(rest, string(filepath.Separator)) {
			if segment == "" {
				continue
			}
			current = filepath.Join(current, segment)
			labels = append(labels, segment)
			paths = append(paths, current)
		}
	}
	if name != "" && len(labels) > 1 {
		labels[len(labels)-1] = name
	}
	return labels, paths
}

// archiveBreadcrumbItems splits archive://C:\pics\a.zip/2024/beach into the
// container file and the folders inside it. The first crumb is the folder on
// disk holding the archive; the archive itself and every entry below follow.
func archiveBreadcrumbItems(path string) ([]string, []string) {
	container, entry, err := archiveParts(path)
	if err != nil {
		return nil, nil
	}
	labels := []string{filepath.Base(filepath.Dir(container))}
	paths := []string{filepath.Dir(container)}
	labels = append(labels, filepath.Base(container))
	paths = append(paths, archiveRootPath(container))
	if entry != "" {
		current := archiveRootPath(container)
		for _, segment := range strings.Split(entry, "/") {
			if segment == "" {
				continue
			}
			current = current + "/" + segment
			labels = append(labels, segment)
			paths = append(paths, current)
		}
	}
	return labels, paths
}

// remoteBreadcrumbItems splits smb://nas/photos/2024 into a scheme root and
// the folders below it. The share is part of the root link: a NAS has nothing
// to show above it, and listing one would be another network round trip.
// remoteBreadcrumbItems splits a virtual path into crumbs, starting at the
// share's own root rather than at its host.
//
// The first crumb must be the share root: "webdav://host:5005" on its own is
// not a location the app can open — it is above the share, and clicking it
// produced "远程位置已不存在". The crumb is labelled with the alias when the
// share has one, so the address stays out of the toolbar.
func remoteBreadcrumbItems(path, name string) ([]string, []string) {
	share, ok := remoteShareForPath(path)
	if !ok {
		// An unsaved path: show it whole rather than inventing a hierarchy.
		return []string{path}, []string{path}
	}
	root := remoteRoot(share)
	rootLabel := remoteAlias(share)
	if rootLabel == "" {
		rootLabel = root
	}
	labels := []string{rootLabel}
	paths := []string{root}
	// Everything below the share root becomes its own crumb. The base path is
	// part of the root, so it must not appear again here.
	rest := strings.Trim(strings.TrimPrefix(strings.TrimSuffix(path, "/"), root), "/")
	if rest != "" {
		current := root
		for _, segment := range strings.Split(rest, "/") {
			if segment == "" {
				continue
			}
			current += "/" + segment
			labels = append(labels, unescapeRemoteName(segment))
			paths = append(paths, current)
		}
	}
	if name != "" && len(labels) > 1 {
		labels[len(labels)-1] = name
	}
	return labels, paths
}

func (a *App) setMediaFilter(tab *Tab, filter string) {
	filter = validMediaFilter(filter)
	if tab == nil || tab.Filter == filter {
		return
	}
	tab.Filter = filter
	tab.refilter()
	a.persist()
	a.refresh()
}

func sortLabel(key string) string {
	switch key {
	case "date":
		return "日期"
	case "size":
		return "大小"
	case "type":
		return "类型"
	}
	return "名称"
}

func sortKey(label string) string {
	switch label {
	case "日期":
		return "date"
	case "大小":
		return "size"
	case "类型":
		return "type"
	}
	return "name"
}

func (a *App) content() {
	ui.DynamicOn(a.memo(func() int {
		if t := a.tab(); t != nil {
			return t.ID
		}
		return -1
	}).Get, func(id int) {
		tab := a.tab()
		if tab == nil || id < 0 {
			emptyState(lucide.FolderOpen(), "没有打开的文件夹", "", func() {
				components.Button("选择文件夹", components.ButtonPrimary).OnClick(a.pickFolder)
			})
			return
		}
		a.contentFor(tab)
	})
}

// contentFor is the body below the toolbar for one tab: loading, an error, the
// empty states, or the grid. Each is a branch on the tab's state.
func (a *App) contentFor(tab *Tab) {
	ui.Show(a.memo(func() bool { return tab.Loading }), func() {
		loadingState()
	})
	ui.Show(a.memo(func() bool { return !tab.Loading && tab.Err != "" }), func() {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
			components.Icon(lucide.ImageOff()).Style(s.Width(30), s.Height(30), s.TextColor(s.Palette.TextMuted))
			components.Text(a.memo(func() string { return tab.Err })).TextColor(s.Palette.Text).MaxWidth(520).Center()
			components.Button("重试", components.ButtonSecondary).OnClick(func() { a.loadTab(tab, false) })
		})
	})
	ui.Show(a.memo(func() bool { return !tab.Loading && tab.Err == "" && len(tab.Items) == 0 }), func() {
		a.emptyBrowseState(tab)
	})
	ui.Show(a.memo(func() bool { return !tab.Loading && tab.Err == "" && len(tab.Items) > 0 }), func() {
		a.gridView(tab)
	})
}

func (a *App) emptyBrowseState(tab *Tab) {
	ui.Show(a.memo(func() bool { return tab.Query != "" }), func() {
		emptyState(lucide.SearchX(), "没有匹配的内容", "换个关键词，或清除当前筛选后再看。", func() {
			ui.Row().Style(s.Gap(8), s.Justify(s.Center)).Children(func() {
				components.Button("清除搜索", components.ButtonSecondary).OnClick(func() {
					tab.Query = ""
					tab.refilter()
					a.refresh()
				})
				ui.Show(a.memo(func() bool { return tab.Filter != "all" }), func() {
					components.Button("显示全部", components.ButtonSecondary).OnClick(func() {
						a.setMediaFilter(tab, "all")
					})
				})
			})
		})
	})
	ui.Show(a.memo(func() bool {
		return tab.Query == "" && (tab.Filter == "image" || tab.Filter == "video" || tab.Filter == "view")
	}), func() {
		ui.DynamicOn(a.memo(func() string { return tab.Filter }).Get, func(filter string) {
			kind, icon := "图片", lucide.Images()
			switch filter {
			case "video":
				kind, icon = "视频", lucide.Video()
			case "view":
				kind, icon = "媒体", lucide.Images()
			}
			emptyState(icon, "没有可显示的"+kind, "当前仅展示"+kind+"；文件夹仍会保留，方便继续导航。", func() {
				components.Button("显示全部", components.ButtonSecondary).OnClick(func() {
					a.setMediaFilter(tab, "all")
				})
			})
		})
	})
	ui.Show(a.memo(func() bool {
		return tab.Query == "" && tab.Filter != "image" && tab.Filter != "video" && tab.Filter != "view"
	}), func() {
		emptyState(lucide.Images(), "此文件夹没有可显示的内容", "把图片、视频或文件夹拖进来，或选择其他文件夹。", func() {
			ui.Row().Style(s.Gap(8), s.Justify(s.Center)).Children(func() {
				components.Button("选择文件夹", components.ButtonSecondary).OnClick(a.pickFolder)
				components.Button("重新读取", components.ButtonSecondary).OnClick(func() {
					a.loadTab(tab, false)
				})
			})
		})
	})
}

func loadingState() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		components.Spinner(components.SpinnerRing).Style(s.Width(30), s.Height(30)).Label("正在读取")
		components.Text("正在读取…").FontSize(13).TextColor(s.Palette.TextMuted)
	})
}

func emptyState(icon *ui.SVG, title, detail string, action func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Box().Style(s.Width(64), s.Height(64), s.Radius(18), s.Background(s.Palette.Accent.Alpha(.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent.Alpha(.14)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			components.Icon(icon).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.Accent.Alpha(.88)))
		})
		components.Text(title).FontSize(14).FontWeight(600).TextColor(s.Palette.Text).Center()
		if detail != "" {
			components.Text(detail).FontSize(11.5).TextColor(s.Palette.TextMuted).MaxWidth(460).Center()
		}
		if action != nil {
			action()
		}
	})
}

// selectionBar is the floating action bar for a multi-select run. It appears
// only in multi-select mode: a single click selects one tile for the keyboard
// and the context menu, and a bar following every click was noise.
// selectionBarKey is what the bar's action list depends on: one tile or
// several, whether the folder is read-only, and whether every media file is
// already starred.
type selectionBarKey struct {
	one, readOnly, allFavorite bool
}

func (a *App) selectionBar() {
	c := ui.Current()
	ui.Show(a.memo(func() bool {
		tab := a.tab()
		if tab == nil || !tab.MultiSelect || len(tab.Selected) == 0 {
			return false
		}
		return !(a.showSettings || a.showHelp || a.showAbout || a.updateOpen || a.errorMsg != "" ||
			a.renameOpen || a.newFolderOpen || a.confirmDeleteOpen || a.viewer.Open)
	}), func() {
		ui.Overlay(func() {
			ui.Row().Style(s.Position(s.Absolute),
				s.Left(func() float32 { return a.sidebarLayoutWidth(c.Size().Get().Width) }),
				s.Width(func() float32 {
					w := c.Size().Get().Width
					return w - a.sidebarLayoutWidth(w)
				}),
				s.Bottom(bottomBarHeight+12), s.Height(52), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					// The count alone says how many, not what: a run of videos
					// and a run of folders read the same. One short breakdown
					// answers the question the actions beside it are about to
					// act on.
					ui.Box().Style(s.Padding(9, 4), s.Radius(pillRadius), s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.8))).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							components.Text(a.memo(func() string {
								n := 0
								if tab := a.tab(); tab != nil {
									n = len(tab.Selected)
								}
								return fmt.Sprintf("已选 %d 项", n)
							})).FontSize(11).FontWeight(600).TextColor(s.Palette.Text)
							ui.Show(a.memo(func() bool {
								tab := a.tab()
								return tab != nil && selectionBreakdown(tab) != ""
							}), func() {
								components.Text(a.memo(func() string {
									tab := a.tab()
									if tab == nil {
										return ""
									}
									return selectionBreakdown(tab)
								})).FontSize(10).TextColor(s.Palette.TextMuted).SingleLine()
							})
						})
					})
					ui.DynamicOn(a.memo(func() selectionBarKey {
						tab := a.tab()
						if tab == nil {
							return selectionBarKey{}
						}
						return selectionBarKey{one: tab.selectedOne() != nil, readOnly: a.tabReadOnly(), allFavorite: a.selectionAllFavorited(tab)}
					}).Get, func(k selectionBarKey) {
						one := (*Item)(nil)
						if tab := a.tab(); tab != nil {
							one = tab.selectedOne()
						}
						favLabel, favIcon := "收藏", lucide.Star
						if k.allFavorite {
							favLabel, favIcon = "取消收藏", lucide.StarOff
						}
						// "Open" and "Locate" only make sense for one tile, so
						// they disappear in a multi-selection instead of sitting
						// there greyed out: a bar of disabled buttons reads as a
						// broken toolbar.
						items := make([]components.FloatingButtonGroupItem, 0, 8)
						if k.one {
							items = append(items, components.FloatingButtonGroupItem{ID: "open", Label: "打开", Icon: lucide.ExternalLink})
						}
						items = append(items,
							components.FloatingButtonGroupItem{ID: "favorite", Label: favLabel, Icon: favIcon},
							components.FloatingButtonGroupItem{ID: "copy", Label: "复制路径", Icon: lucide.Copy},
						)
						if !k.readOnly {
							if k.one {
								items = append(items, components.FloatingButtonGroupItem{ID: "reveal", Label: "定位", Icon: lucide.Locate})
							}
							items = append(items,
								components.FloatingButtonGroupItem{Separator: true},
								components.FloatingButtonGroupItem{ID: "delete", Label: "删除", Icon: lucide.Trash, Shortcut: "Delete"},
							)
						}
						items = append(items, components.FloatingButtonGroupItem{ID: "clear", Label: "取消选择", Icon: lucide.X, Shortcut: "Esc"})
						group := components.FloatingButtonGroup("选中项操作", components.FloatingButtonGroupRaised, ui.Horizontal, items)
						group.OnChoose = func(id string) {
							switch id {
							case "open":
								if one != nil {
									it := one
									a.later(func() { a.activateItem(it) })
								}
							case "favorite":
								a.later(a.toggleItemFavorites)
							case "reveal":
								a.later(a.revealSelected)
							case "copy":
								a.later(a.copySelectedPath)
							case "delete":
								a.later(func() { a.askDelete(false) })
							case "clear":
								a.later(a.exitMultiSelect)
							}
						}
					})
				})
			})
		})
	})
}

// selectionAllFavorited reports whether every selected media file is already
// starred, which decides whether the bar's button adds or removes.
func (a *App) selectionAllFavorited(tab *Tab) bool {
	media := 0
	for _, it := range tab.selectedItems() {
		if !isMediaKind(it.Kind) {
			continue
		}
		media++
		if !a.isFavorite(it.Path) {
			return false
		}
	}
	return media > 0
}

func (a *App) statusBarCount() string {
	tab := a.tab()
	if tab == nil {
		return ""
	}
	count := fmt.Sprintf("%d 项", len(tab.Items))
	filtered := tab.Query != "" || (tab.Filter != "" && tab.Filter != "all")
	if filtered && len(tab.Items) != len(tab.All) {
		count = fmt.Sprintf("%d / %d 项", len(tab.Items), len(tab.All))
	}
	return count
}

func (a *App) statusBarCounts() string {
	tab := a.tab()
	if tab == nil {
		return ""
	}
	counts := fmt.Sprintf("%d 图片 · %d 视频", countKind(tab.Items, "image"), countKind(tab.Items, "video"))
	if n := countKind(tab.Items, "folder"); n > 0 {
		counts += fmt.Sprintf(" · %d 文件夹", n)
	}
	return counts
}

func (a *App) statusBar() {
	ui.Show(a.memo(func() bool { return a.tab() != nil }), func() {
		ui.Row().Style(s.Height(bottomBarHeight), s.Padding(0, 14), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Surface)).
			Children(func() {
				components.Text(a.memo(a.statusBarCount)).FontSize(11).TextColor(s.Palette.TextMuted).AlignSelf(s.Center)
				components.Text(a.memo(a.statusBarCounts)).FontSize(11).TextColor(s.Palette.TextMuted).AlignSelf(s.Center)
				ui.Show(a.memo(func() bool {
					tab := a.tab()
					return tab != nil && tab.Result.Truncated
				}), func() {
					components.Text("已截断").FontSize(11).TextColor(s.Palette.TextMuted).AlignSelf(s.Center)
				})
				ui.Spacer()
				a.taskChip()
				// The badge follows the tab's own answer, not just the global
				// setting: inside an archive the override is what is on.
				ui.Show(a.memo(func() bool {
					tab := a.tab()
					return tab != nil && tab.recursive(a.settings.Recursive)
				}), func() {
					components.Badge("递归", components.BadgeOptions{Tone: components.BadgeWarning}).
						Style(s.AlignSelf(s.Center))
				})
				ui.Show(a.memo(func() bool { return a.settings.ShowHidden }), func() {
					components.Badge("隐藏", components.BadgeOptions{Tone: components.BadgeNeutral}).
						Style(s.AlignSelf(s.Center))
				})
				// The favorites folder is read-only for a different reason than
				// a share, and the badge should say which.
				ui.Show(a.memo(func() bool {
					tab := a.tab()
					return tab != nil && isFavoritesPath(tab.Path)
				}), func() {
					components.Badge("虚拟目录", components.BadgeOptions{Tone: components.BadgeNeutral}).
						Style(s.AlignSelf(s.Center))
				})
				ui.Show(a.memo(func() bool {
					tab := a.tab()
					return tab != nil && !isFavoritesPath(tab.Path) && isArchivePath(tab.Path)
				}), func() {
					components.Badge("压缩包 · 只读", components.BadgeOptions{Tone: components.BadgeNeutral}).
						Style(s.AlignSelf(s.Center))
				})
				ui.Show(a.memo(func() bool {
					tab := a.tab()
					return tab != nil && !isFavoritesPath(tab.Path) && !isArchivePath(tab.Path) && a.tabReadOnly()
				}), func() {
					components.Badge("网络 · 只读", components.BadgeOptions{Tone: components.BadgeNeutral}).
						Style(s.AlignSelf(s.Center))
				})
				ui.Show(a.memo(func() bool { return a.statusNoticeText() != "" }), func() {
					components.Text(a.memo(a.statusNoticeText)).FontSize(10.5).TextColor(s.Palette.Danger).
						AlignSelf(s.Center).SingleLine().Ellipsis("…")
				})
				components.Text("F1 快捷键").FontSize(10).TextColor(s.Palette.TextMuted.Alpha(.88)).
					AlignSelf(s.Center)
			})
	})
}

func countKind(items []*Item, kind string) int {
	n := 0
	for _, it := range items {
		if it.Kind == kind {
			n++
		}
	}
	return n
}

// selectionBreakdown summarises a multi-selection by kind, skipping zero counts
// so the pill stays short: "3 图片 · 1 视频".
func selectionBreakdown(tab *Tab) string {
	if tab == nil || len(tab.Selected) < 2 {
		return ""
	}
	images, videos, folders, others := 0, 0, 0, 0
	for _, it := range tab.selectedItems() {
		switch it.Kind {
		case "image":
			images++
		case "video":
			videos++
		case "folder":
			folders++
		default:
			others++
		}
	}
	parts := make([]string, 0, 4)
	add := func(n int, label string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, label))
		}
	}
	add(images, "图片")
	add(videos, "视频")
	add(folders, "文件夹")
	add(others, "其他")
	return strings.Join(parts, " · ")
}

// sortDirectionLabel names the two orders for the sort menu.
func sortDirectionLabel(desc bool) string {
	if desc {
		return "降序"
	}
	return "升序"
}

// sortDirectionIcon is the arrow the sort control shows for an order.
func sortDirectionIcon(desc bool) *ui.SVG {
	if desc {
		return lucide.ArrowDown()
	}
	return lucide.ArrowUp()
}
