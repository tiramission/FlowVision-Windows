package main

import (
	"fmt"
	"math"
	"strings"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsModal presents the full settings catalog in the in-tree searchable
// Settings surface. All controls bind to retained draft fields; this keeps an
// edit alive across the rebuild that delivers its Changed notice.
func (a *App) settingsModal() {
	c := ui.Current()
	if !a.showSettings || !a.settingsModalOpen {
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Peek()
	winW, winH := sz.Width, sz.Height
	w := min(float32(880), winW-64)
	h := min(float32(700), winH-96)
	if w < 520 {
		w = min(winW, 520)
	}
	if h < 360 {
		h = min(winH, 360)
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.settingsModalOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.settingsModalOpen, func(panel ui.Element) {
		// The panel clips its own corners: the settings sidebar paints a
		// translucent background across its full height, and without a clip of
		// its own it squared off the dialog's top-left corner.
		// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(w), s.Height(h), s.Radius(14), s.Overflow(s.Clip)).Key("settings-panel").Children(func() {
			components.Settings(&a.settingsUI, a.settingsCategories(), components.SettingsOptions{
				Title:             "设置",
				SearchLabel:       "搜索设置",
				SearchPlaceholder: "搜索设置项",
				CategoryLabel:     "设置分类",
				ResultsTitle:      "搜索结果",
				EmptyText:         "没有匹配的设置",
				CloseLabel:        "取消",
				Narrow:            w < 700,
				Close:             a.requestSettingsClose,
				HeaderActions:     a.settingsHeaderActions,
				HideSidebar:       false,
				HideSearch:        false,
			})
		})
	})
	// The X button and the modal's own Escape/backdrop handling both close the
	// element before a callback can intervene. If a draft is pending, reopen the
	// editor through the confirmation instead of dropping it silently.
	if !a.settingsModalOpen {
		a.requestSettingsClose()
	}
}

func (a *App) settingsDiscardModal() {
	if !a.settingsConfirm {
		return
	}
	wasOpen := a.settingsConfirm

	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.settingsConfirm in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.settingsConfirm, func(panel ui.Element) {
		ui.Column().Style(s.Width(450), s.Gap(11)).Children(func() {
			dialogHeader(lucide.CircleAlert(), "放弃未保存的修改？", "本次修改不会生效。")
			components.Text("设置尚未保存。继续编辑会保留当前草稿；放弃修改将恢复上次保存的值。").
				FontSize(12).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.settingsConfirm, a.settingsCloseAfter, a.settingsModalOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("继续编辑", components.ButtonSecondary).OnClick(func() {
					a.settingsConfirm = false
					a.settingsCloseAfter = nil
					a.settingsModalOpen = true
					a.refresh()
				})
				components.Button("放弃修改", components.ButtonPrimary).OnClick(func() {
					a.settingsConfirm = false
					a.closeSettingsNow()
				})
			})
		})
	})
	// Dismissing the warning with Escape or a backdrop click keeps editing.
	// Any follow-up that was queued before the warning (such as opening help)
	// must not fire later from the retained draft.
	if wasOpen && !a.settingsConfirm && a.showSettings && a.settingsModalOpen {
		a.settingsCloseAfter = nil
	}
	// Escape or a backdrop click on the confirmation returns to the editor,
	// which is the safe outcome: the draft stays alive.
	if !a.settingsConfirm && a.showSettings && !a.settingsModalOpen {
		a.settingsCloseAfter = nil
		a.settingsModalOpen = true
		a.refresh()
	}
}

func (a *App) settingsHeaderActions() {
	c := ui.Current()
	th := c.Theme()
	// The heading's text sits optically higher than its buttons. Lift the
	// action group as one unit so the badge and both buttons share the title's
	// baseline without changing the heading height.
	// TODO(mygo 1.0): .Gap(th.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin(-th.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.AlignSelf(s.Center), s.NoShrink(true), s.Gap(th.Space(2)), s.Margin(-th.Space(1.5), 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.settingsDirty() {
			// Badge opts itself into start alignment; wrap it so the action
			// row can center it with the buttons.
			ui.Row().Style(s.AlignSelf(s.Center), s.NoShrink(true)).Children(func() {
				components.Badge("未保存", components.BadgeOptions{Tone: components.BadgeWarning})
			})
		}
		components.Button("恢复默认", components.ButtonGhost).OnClick(func() {
			a.resetSettingsDraft()
		})
		components.Button("保存", components.ButtonPrimary).OnClick(func() {
			a.later(a.applySettings)
		})
	})
}

func (a *App) settingsCategories() []components.SettingsCategory {
	return []components.SettingsCategory{
		{
			ID: "appearance", Title: "外观",
			Description: "主题、缩略图尺寸与侧边栏",
			Leading:     a.settingsCategoryIcon("appearance", lucide.Palette()),
			Groups: []components.SettingsGroup{
				{
					ID: "theme", Title: "主题与布局",
					Items: []components.SettingsItem{
						{
							ID: "theme", Title: "主题",
							Description: "跟随系统，或固定为浅色 / 深色",
							Keywords:    []string{"theme", "dark", "light", "主题", "深色", "浅色"},
							Leading:     settingsIcon(lucide.Monitor()),
							Build:       a.themeSetting,
						},
						{
							ID: "thumbs", Title: "缩略图宽度",
							Description: "网格视图里的缩略图尺寸",
							Keywords:    []string{"thumbnail", "thumb", "缩略图"},
							Leading:     settingsIcon(lucide.Image()),
							Stacked:     true,
							Build: func() {
								a.settingsSlider(&a.draftThumbSize, 96, 480, 8, "缩略图宽度", "px")
							},
						},
						{
							ID: "grid-gap", Title: "网格间距",
							Description: "缩略图之间的空隙",
							Keywords:    []string{"grid", "gap", "间距"},
							Leading:     settingsIcon(lucide.Grid3x3()),
							Stacked:     true,
							Build: func() {
								a.settingsSlider(&a.draftGridGap, 0, 24, 2, "网格间距", "px")
							},
						},
						{
							ID: "card-names", Title: "显示卡片文件名",
							Description: "关闭后卡片只保留画面，瀑布流更沉浸",
							Keywords:    []string{"caption", "filename", "name", "文件名", "卡片"},
							Leading:     settingsIcon(lucide.Type()),
							Build: func() {
								components.Switch(&a.draft.ShowCardNames, "显示卡片文件名", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
					},
				},
				{
					ID: "sidebar-group", Title: "侧边栏",
					Items: []components.SettingsItem{
						{
							ID: "sidebar", Title: "显示侧边栏",
							Description: "显示左侧收藏、位置和目录树；滑块调整展开宽度",
							Keywords:    []string{"sidebar", "width", "侧边栏", "宽度"},
							Leading:     settingsIcon(lucide.PanelLeft()),
							Stacked:     true,
							Build: func() {
								ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
										a.settingsSlider(&a.draftSidebarW, 160, 520, 4, "侧边栏宽度", "px")
									})
									components.Switch(&a.draft.Sidebar, "显示侧边栏", components.SwitchOptions{HideLabel: true, Compact: true})
								})
							},
						},
						{
							ID: "places", Title: "显示「位置」栏",
							Description: "侧边栏里的用户目录、桌面、图片等固定入口；只用收藏和驱动器导航时可以关掉",
							Keywords:    []string{"sidebar", "places", "位置", "侧边栏", "用户目录"},
							Leading:     settingsIcon(lucide.PanelLeft()),
							Build: func() {
								components.Switch(&a.draft.ShowPlaces, "显示「位置」栏", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
					},
				},
			},
		},
		{
			ID: "browsing", Title: "浏览",
			Description: "网格里列出什么、按什么顺序",
			Leading:     a.settingsCategoryIcon("browsing", lucide.FolderOpen()),
			Groups: []components.SettingsGroup{
				{
					ID: "filter", Title: "显示内容",
					Items: []components.SettingsItem{
						{
							ID: "hidden", Title: "显示隐藏文件",
							Description: "包含以点开头或带隐藏属性的文件",
							Keywords:    []string{"hidden", "隐藏"},
							Leading:     settingsIcon(lucide.EyeOff()),
							Build: func() {
								components.Switch(&a.draft.ShowHidden, "显示隐藏文件", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "other", Title: "显示非图片文件",
							Description: "在图片网格里同时列出文档、压缩包等文件",
							Keywords:    []string{"files", "other", "非图片"},
							Leading:     settingsIcon(lucide.FileText()),
							Build: func() {
								components.Switch(&a.draft.ShowOther, "显示非图片文件", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "recursive", Title: "递归扫描子文件夹",
							Description: "最多向下扫描 5 层，适合整理照片库",
							Keywords:    []string{"recursive", "folder", "递归", "子文件夹"},
							Leading:     settingsIcon(lucide.FolderTree()),
							Build: func() {
								components.Switch(&a.draft.Recursive, "递归扫描子文件夹", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "archive-passwords", Title: "压缩包预设密码",
							Description: "打开加密压缩包时按顺序尝试，一行一条",
							Keywords:    []string{"archive", "password", "zip", "7z", "rar", "密码", "压缩包"},
							Leading:     settingsIcon(lucide.FileArchive()),
							Build:       a.archivePasswordsSetting,
						},
					},
				},
				{
					ID: "sorting", Title: "排序",
					Items: []components.SettingsItem{
						{
							ID: "sort", Title: "排序方式",
							Description: "应用到当前标签页，并作为新标签页的默认值",
							Keywords:    []string{"sort", "order", "排序"},
							Leading:     settingsIcon(lucide.ArrowUpDown()),
							Build:       a.sortSetting,
						},
						{
							ID: "desc", Title: "降序排列",
							Description: "名称从 Z 到 A，日期从新到旧",
							Keywords:    []string{"descending", "降序"},
							Leading:     settingsIcon(lucide.ArrowDownWideNarrow()),
							Build: func() {
								components.Switch(&a.draft.Desc, "降序排列", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
					},
				},
			},
		},
		{
			ID: "viewer", Title: "查看器",
			Description: "打开图片和视频时的显示、载入与操作",
			Leading:     a.settingsCategoryIcon("viewer", lucide.Expand()),
			Groups: []components.SettingsGroup{
				{
					ID: "viewer-info", Title: "显示与载入",
					Items: []components.SettingsItem{
						{
							ID: "viewer-auto-immersive", Title: "打开时自动沉浸",
							Description: "直接铺满窗口看图；关闭后以带标题栏的窗口打开，仍可按 F11 切换",
							Keywords:    []string{"immersive", "fullscreen", "auto", "沉浸", "全屏", "自动"},
							Leading:     settingsIcon(lucide.Fullscreen()),
							Build: func() {
								components.Switch(&a.draft.ViewerAutoImmersive, "打开时自动沉浸", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "info-panel", Title: "默认显示信息面板",
							Description: "窗口化查看器显示尺寸、路径和元数据；沉浸时隐藏",
							Keywords:    []string{"info", "metadata", "信息", "元数据"},
							Leading:     settingsIcon(lucide.Info()),
							Build: func() {
								components.Switch(&a.draft.InfoPanel, "默认显示信息面板", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "viewer-preload", Title: "预加载相邻图片",
							Description: "打开图片时预先解码前后各若干张的 2560 预览（不是原图），切换更快；0 关闭，同时关闭悬停预取",
							Keywords:    []string{"preload", "cache", "预加载", "缓存", "相邻", "悬停", "2560"},
							Leading:     settingsIcon(lucide.Images()),
							Stacked:     true,
							Build: func() {
								ui.Row().Style(s.Gap(8)).Children(func() {
									// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
									components.NumberInput(&a.draftPreload, 0, 8, 1).
										Label("前后各预加载（张）").Width(180)
									components.Text("张").FontSize(10.5).TextColor(s.Palette.TextMuted)
									ui.Spacer()
									components.Text("2560 预览 · 默认 2 张").FontSize(10).TextColor(s.Palette.TextMuted)
								})
							},
						},
						{
							ID: "viewer-auto-fullres", Title: "自动载入当前图原图",
							Description: "相邻预览完成后在后台解码这张的原图，按 1 或放大到 100% 立即可用；只处理当前这张，切图即放弃，超大图会多占内存",
							Keywords:    []string{"fullres", "original", "原图", "1:1", "100%", "实际大小", "像素"},
							Leading:     settingsIcon(lucide.Maximize2()),
							Build: func() {
								components.Switch(&a.draft.ViewerAutoFullRes, "自动载入当前图原图", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "viewer-hold-zoom", Title: "长按左键",
							Description: "按住时临时放大到 100% 并可以拖动，松开回到原来的缩放",
							Keywords:    []string{"long press", "长按", "100%", "原图", "缩放", "拖动"},
							Leading:     settingsIcon(lucide.MousePointerClick()),
							Build: func() {
								a.viewerHoldZoomSetting()
							},
						},
						{
							ID: "viewer-hold-fit", Title: "长按右键",
							Description: "按住时临时缩放到适合窗口，松开回到原来的缩放",
							Keywords:    []string{"long press", "长按", "适合", "适应", "缩放", "右键"},
							Leading:     settingsIcon(lucide.Minimize2()),
							Build: func() {
								a.viewerHoldFitSetting()
							},
						},
					},
				},
				{
					ID: "video", Title: "视频播放",
					Items: []components.SettingsItem{
						{
							ID: "autoplay", Title: "打开视频时自动播放",
							Description: "关闭后，查看器会停在视频第一帧",
							Keywords:    []string{"video", "play", "视频", "播放"},
							Leading:     settingsIcon(lucide.Play()),
							Build: func() {
								components.Switch(&a.draft.PlayVideo, "打开视频时自动播放", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
						{
							ID: "loop", Title: "循环播放视频",
							Description: "播放到结尾后从头继续",
							Keywords:    []string{"video", "loop", "视频", "循环"},
							Leading:     settingsIcon(lucide.Repeat()),
							Build: func() {
								components.Switch(&a.draft.LoopVideo, "循环播放视频", components.SwitchOptions{HideLabel: true, Compact: true})
							},
						},
					},
				},
				{
					ID: "side-buttons", Title: "鼠标侧键",
					Items: []components.SettingsItem{
						{
							ID: "side-map", Title: "查看器侧键",
							Description: "侧键在查看器里切换上一张 / 下一张；单击和长按可分别配置快捷键",
							Keywords:    []string{"mouse", "side", "button", "back", "forward", "侧键", "鼠标", "快捷键", "单击", "长按"},
							Leading:     settingsIcon(lucide.MousePointer2()),
							Stacked:     true,
							Build:       a.sideButtonSetting,
						},
					},
				},
			},
		},
		{
			ID: "system", Title: "缓存与更新",
			Description: "磁盘占用、版本与帮助",
			Leading:     a.settingsCategoryIcon("system", lucide.Database()),
			Groups: []components.SettingsGroup{
				{
					ID: "cache", Title: "缩略图缓存",
					Items: []components.SettingsItem{
						{
							ID: "thumb-prefetch", Title: "后台预加载整个文件夹",
							Description: "可见卡片加载完后继续把当前文件夹剩余的缩略图存进磁盘缓存；只写缓存不占内存，切换文件夹或关闭开关即停止",
							Keywords:    []string{"prefetch", "preload", "background", "预加载", "后台", "整目录"},
							Leading:     settingsIcon(lucide.Download()),
							Stacked:     true,
							Build: func() {
								// One row: the switch, then the threshold it
								// governs as a sentence with the field as its
								// number. The item's own title already names the
								// feature, so neither the switch nor the field
								// repeats it.
								ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
									components.Switch(&a.draft.ThumbPrefetch, "后台预加载整个文件夹",
										components.SwitchOptions{HideLabel: true, Compact: true})
									components.Text("超过").FontSize(11).TextColor(s.Palette.TextMuted)
									components.NumberInput(&a.draftPrefetchMax, 0, 10000, 50).
										Label("超过多少张不再补载").Width(104).
										Disabled(!a.draft.ThumbPrefetch)
									components.Text("张不补载").FontSize(11).TextColor(s.Palette.TextMuted)
									ui.Spacer()
									components.Text(a.prefetchMaxHint()).FontSize(10.5).
										TextColor(s.Palette.TextMuted.Alpha(.85)).SingleLine()
								})
							},
						},
						{
							ID: "cache-limit", Title: "缓存上限",
							Description: fmt.Sprintf("网格缩略图与查看器预览共用一个额度，当前占用 %s；超出上限后按最近使用清理", (MediaSvc{}).FormatSize(a.cacheInfo.Bytes)),
							Keywords:    []string{"cache", "disk", "缓存", "磁盘"},
							Leading:     settingsIcon(lucide.HardDrive()),
							Stacked:     true,
							Build: func() {
								limit := float64(a.draft.CacheLimitMB) * 1024 * 1024
								ratio := 0.0
								if limit > 0 {
									ratio = float64(a.cacheInfo.Bytes) / limit
								}
								ui.Column().Style(s.Width(340), s.Gap(6)).Children(func() {
									ui.Row().Style(s.Gap(8)).Children(func() {
										components.NumberInput(&a.draftCacheLimit, 200, 20000, 100).
											Label("缓存上限（MB）").Width(150)
										components.Text("MB").FontSize(10.5).TextColor(s.Palette.TextMuted)
										ui.Spacer()
										components.Text(fmt.Sprintf("已用 %d%%", int(math.Round(min(ratio, 1)*100)))).
											FontSize(10.5).TextColor(s.Palette.TextMuted)
									})
									components.Progress(ratio).Label("缓存占用率").Style(s.Height(3))
									if ratio > 1 {
										components.Text("已超过上限，下次启动或浏览时会清理旧缩略图。").
											FontSize(10).TextColor(s.Palette.Danger)
									}
								})
							},
						},
						{
							ID: "cache-clear", Title: "清理缩略图",
							Description: fmt.Sprintf("%d 个缓存文件（thumbs 网格缩略图 + previews 查看器预览）；清理后会在浏览时重新生成", a.cacheInfo.Files),
							Keywords:    []string{"clear", "cache", "清理", "缓存"},
							Leading:     settingsIcon(lucide.BrushCleaning()),
							Stacked:     true,
							Build: func() {
								ui.Row().Style(s.Gap(8)).Children(func() {
									components.Button("清除缓存", components.ButtonSecondary).OnClick(func() {
										a.clearCache()
									})
									components.Button("打开缓存文件夹", components.ButtonOutline).OnClick(func() {
										_ = (AppSvc{}).OpenFolder(a.cacheInfo.Dir)
									})
								})
							},
						},
					},
				},
				{
					ID: "version", Title: "版本与帮助",
					Items: []components.SettingsItem{
						{
							ID: "version", Title: "当前版本",
							Description: fmt.Sprintf("v%s · 从 GitHub Release 获取签名更新", appVersion()),
							Keywords:    []string{"version", "update", "版本", "更新"},
							Leading:     settingsIcon(lucide.CloudDownload()),
							Build: func() {
								components.Button("检查更新", components.ButtonSecondary).OnClick(func() {
									a.checkForUpdates()
								})
							},
						},
						{
							ID: "shortcuts", Title: "快捷键参考",
							Description: "按场景查看浏览、网格、图片和视频查看器的全部快捷键",
							Keywords:    []string{"shortcut", "help", "keyboard", "快捷键", "帮助"},
							Leading:     settingsIcon(lucide.Keyboard()),
							Build: func() {
								components.Button("打开快捷键参考", components.ButtonSecondary).OnClick(func() {
									a.requestSettingsCloseAfter(a.openHelp)
								})
							},
						},
						{
							ID: "about", Title: "关于 FlowVision",
							Description: "GPL-3.0 · Go / MyGo 原生界面",
							Keywords:    []string{"about", "关于", "license"},
							Leading:     settingsIcon(lucide.Info()),
							Build: func() {
								components.Button("查看关于", components.ButtonGhost).OnClick(func() {
									a.requestSettingsCloseAfter(func() { a.showAbout = true; a.refresh() })
								})
							},
						},
					},
				},
			},
		},
	}
}

// archivePasswordsSetting is the multiline editor for the password list. One
// line is one password; the options carry the mode so styling matches it, and
// Lines gives the box room for a short list.
func (a *App) archivePasswordsSetting() {
	box := components.TextBox(&a.draftArchivePasswords, components.TextBoxOptions{Multiline: true})
	// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
	box.Label("压缩包预设密码").Placeholder("每行一条密码").FillWidth()
}

// parseArchivePasswords splits the editor's text into the stored list. Blank
// lines and surrounding spaces are dropped; the order is the try order.
func parseArchivePasswords(text string) []string {
	out := []string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

func (a *App) viewerHoldZoomSetting() {
	sel := components.Select(&a.draft.ViewerHoldZoom)
	sel.Trigger.Width(180).Label("长按左键")
	sel.Trigger.Children(func() {
		components.Text(viewerHoldZoomName(a.draft.ViewerHoldZoom)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, key := range []string{"peek", "jump", "off"} {
			key := key
			item := sel.Item(key)
			item.Children(func() {
				components.Text(viewerHoldZoomName(key)).SingleLine()
			})
		}
	})
}

func (a *App) viewerHoldFitSetting() {
	sel := components.Select(&a.draft.ViewerHoldFit)
	sel.Trigger.Width(180).Label("长按右键")
	sel.Trigger.Children(func() {
		components.Text(viewerHoldFitName(a.draft.ViewerHoldFit)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, key := range []string{"peek", "fit", "off"} {
			key := key
			item := sel.Item(key)
			item.Children(func() {
				components.Text(viewerHoldFitName(key)).SingleLine()
			})
		}
	})
}

func viewerHoldFitName(key string) string {
	switch key {
	case "fit":
		return "适合窗口，保持"
	case "off":
		return "关闭"
	default:
		return "临时适合，松开恢复"
	}
}

func viewerHoldZoomName(key string) string {
	switch key {
	case "jump":
		return "放大到 100%，保持"
	case "off":
		return "关闭"
	default:
		return "临时放大，松开恢复"
	}
}

func (a *App) themeSetting() {
	sel := components.Select(&a.draftTheme)
	sel.Trigger.Width(180).Label("主题")
	sel.Trigger.Children(func() {
		components.Text(themeName(a.draftTheme)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, key := range []string{"system", "light", "dark"} {
			key := key
			item := sel.Item(key)
			item.Children(func() {
				components.Text(themeName(key)).SingleLine()
			})
		}
	})
}

func (a *App) sortSetting() {
	sel := components.Select(&a.draftSort)
	sel.Trigger.Width(160).Label("排序方式")
	sel.Trigger.Children(func() {
		components.Text(sortLabel(a.draftSort)).SingleLine()
	})
	sel.Popup(func(panel ui.Element) {
		for _, key := range []string{"name", "date", "size", "type"} {
			key := key
			item := sel.Item(key)
			item.Children(func() {
				components.Text(sortLabel(key)).SingleLine()
			})
		}
	})
}

func (a *App) settingsSlider(value *float64, lo, hi, step float64, label, unit string) {
	ui.Row().Style(s.Width(340), s.Gap(8), s.Align(s.Center)).Children(func() {
		components.Slider(value, lo, hi, components.SliderOptions{Step: step}).Label(label).
			Grow(1).MinWidth(0)
		// TODO(mygo 1.0): .Background(s.Palette.Background.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(s.Palette.Border.Alpha(.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(58), s.Height(22), s.Radius(7), s.Background(s.Palette.Background.Alpha(.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border.Alpha(.4)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			components.Text(fmt.Sprintf("%d %s", int(math.Round(*value)), unit)).
				FontSize(10.5).FontWeight(500).TextColor(s.Palette.TextMuted)
		})
	})
}

// settingsCategoryIcon keeps the settings navigation consistent with the main
// sidebar: active categories carry the accent, while inactive ones stay muted.
func (a *App) settingsCategoryIcon(id string, icon *ui.SVG) func(float32) {
	return func(size float32) {
		color := s.Palette.TextMuted.Alpha(.9)
		if a.settingsUI.Category == id {
			color = s.Palette.Accent
		}
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		components.Icon(icon).Style(s.Width(size), s.Height(size), s.TextColor(color))
	}
}

// prefetchMaxHint says what the ceiling means for the folder being viewed.
func (a *App) prefetchMaxHint() string {
	n := int(math.Round(a.draftPrefetchMax))
	switch {
	case !a.draft.ThumbPrefetch:
		return "已关闭"
	case n <= 0:
		return "不限张数"
	}
	return fmt.Sprintf("最多 %d 张", n)
}
