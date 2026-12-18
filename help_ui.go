package main

import (
	"fmt"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	helpFilterAll = iota
	helpFilterBrowse
	helpFilterImage
	helpFilterVideo
)

type helpShortcut struct {
	keys string
	what string
}

type helpSection struct {
	title  string
	icon   *ui.SVG
	filter int
	items  []helpShortcut
}

func (a *App) openHelp() {
	a.helpFilter = helpFilterAll
	a.showHelp = true
	a.refresh()
}

// helpViewportHeight uses the available window height instead of locking the
// shortcut cards to a short fixed viewport, while keeping enough room for the
// dialog header, filters and footer on smaller windows.
func helpViewportHeight() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Peek()
	winH := sz.Height
	h := winH - 260
	if h < 340 {
		h = 340
	}
	if h > 500 {
		h = 500
	}
	return h
}

func (a *App) helpSections() []helpSection {
	return []helpSection{
		{
			title: "浏览与标签", icon: lucide.FolderOpen(), filter: helpFilterBrowse,
			items: []helpShortcut{
				{"Ctrl+O", "打开文件夹"},
				{"Ctrl+T", "新建标签页"},
				{"Ctrl+W", "关闭标签页"},
				{"Ctrl+[", "返回上一个位置"},
				{"Ctrl+Up", "上一级文件夹"},
				{"Ctrl+Left / Right", "上一个 / 下一个文件夹"},
				{"Ctrl+B", "显示 / 隐藏侧边栏"},
				{"Ctrl+R", "递归扫描"},
				{"Ctrl+= / -", "放大 / 缩小缩略图"},
				{"Ctrl+,", "打开设置"},
			},
		},
		{
			title: "网格与文件", icon: lucide.LayoutGrid(), filter: helpFilterBrowse,
			items: []helpShortcut{
				{"双击", "打开文件夹或查看器"},
				{"Enter", "打开选中的文件夹或图片"},
				{"Space", "收藏 / 取消收藏选中项"},
				{"方向键", "在网格中选择"},
				{"Ctrl+M", "进入 / 退出多选（多选时单击即切换选中）"},
				{"Ctrl+F", "搜索当前文件夹"},
				{"F2", "重命名"},
				{"Delete", "移到回收站"},
				{"Ctrl+Delete", "永久删除"},
				{"Ctrl+A", "全选"},
				{"Esc", "取消选择 / 关闭查看器"},
				{"F5", "刷新当前文件夹"},
				{"F1", "打开快捷键参考"},
			},
		},
		{
			title: "图片查看器", icon: lucide.Image(), filter: helpFilterImage,
			items: []helpShortcut{
				{"左 / 右", "上一张 / 下一张"},
				{"鼠标侧键", "单击 / 长按切换上一张或下一张（可在设置配置）"},
				{"+ / -", "放大 / 缩小"},
				{"滚轮 / 触控板", "指针在图片内时缩放，以指针为锚点"},
				{"R / Shift+R", "顺时针 / 逆时针旋转"},
				{"0", "适合窗口"},
				{"1", "100% 原始像素"},
				{"C", "图片居中"},
				{"长按左键", "指针在图片内时按指针位置到 100%；已到 100% 不再放大"},
				{"长按右键", "适应窗口并居中，不受指针位置影响"},
				{"I", "显示 / 隐藏信息面板"},
				{"Space", "收藏 / 取消收藏当前图片"},
				{"Shift+Space", "收藏 / 取消收藏当前视频"},
				{"双击画面", "进入 / 退出沉浸"},
			},
		},
		{
			title: "视频与窗口", icon: lucide.Film(), filter: helpFilterVideo,
			items: []helpShortcut{
				{"Space", "播放 / 暂停"},
				{"J / L", "后退 / 前进 10 秒"},
				{"Shift+Left / Right", "后退 / 前进 10 秒"},
				{"M", "静音 / 恢复声音"},
				{"双击画面", "进入 / 退出沉浸"},
				{"F11", "查看器沉浸 / 主窗口全屏"},
				{"鼠标到上下边缘", "显示查看器浮层"},
				{"Esc", "关闭查看器"},
			},
		},
	}
}

func (a *App) helpModal() {
	c := ui.Current()
	if !a.showHelp {
		return
	}

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW := c.Size().Peek().Width
	width := min(float32(820), winW-48)
	if width < 560 {
		width = min(winW, 560)
	}
	total := 0
	for _, section := range a.helpSections() {
		total += len(section.items)
	}
	subtitle := fmt.Sprintf("共 %d 项 · 按场景分组 · F1 可随时打开", total)
	if a.helpFilter == helpFilterAll || a.helpFilter == helpFilterBrowse {
		subtitle += " · 可滚动"
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.showHelp in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.showHelp, func(panel ui.Element) {
		// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(width), s.Gap(11)).Children(func() {
			dialogHeader(lucide.Keyboard(), "快捷键与手势", subtitle)
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, f := range []struct {
					label  string
					filter int
				}{
					{"全部", helpFilterAll},
					{"浏览", helpFilterBrowse},
					{"图片查看器", helpFilterImage},
					{"视频与窗口", helpFilterVideo},
				} {
					f := f
					style := components.ButtonGhost
					if a.helpFilter == f.filter {
						style = components.ButtonSecondary
					}
					button := components.Button(f.label, style)
					// TODO(mygo 1.0): this handler changes a.helpFilter, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					button.OnClick(func() {
						a.helpFilter = f.filter
						a.refresh()
					})
				}
			})
			ui.Divider()
			// TODO(mygo 1.0): .Height(helpViewportHeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(helpViewportHeight())).Children(func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.helpFilter == helpFilterAll {
						if width < 700 {
							// At narrow widths the two shortcut columns would leave
							// keycaps too little room, so stack the cards instead.
							ui.Column().Style(s.Gap(12)).Children(func() {
								for _, section := range a.helpSections() {
									a.helpSectionCard(section)
								}
							})
						} else {
							ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
									a.helpSectionCard(a.helpSections()[0])
									a.helpSectionCard(a.helpSections()[1])
								})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
									a.helpSectionCard(a.helpSections()[2])
									a.helpSectionCard(a.helpSections()[3])
								})
							})
						}
					} else {
						ui.Column().Style(s.Gap(12)).Children(func() {
							for _, section := range a.helpSections() {
								if section.filter == a.helpFilter {
									a.helpSectionCard(section)
								}
							}
						})
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.helpFilter == helpFilterAll || a.helpFilter == helpFilterBrowse {
					// The all and browse views can overflow the viewport. MyGo only
					// shows scrollbars on hover, so fade the last rows into the
					// dialog background as a quiet cue that there is more below.
					// TODO(mygo 1.0): .Gradient(s.Palette.Background.Alpha(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(18), ui.GradientFill(ui.LinearGradient{From: s.Palette.
						Background.Alpha(0), To: s.Palette.
						Background.Alpha(.9), Angle: 180})).IgnoreInput(true)

				}
			})
			ui.Divider()
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				components.Icon(lucide.Info()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				components.Text("侧键单击和长按可在 设置 → 控制 中分别配置；查看器沉浸在主窗口内，浮层只在鼠标到达上下边缘时出现。").
					FontSize(10.5).TextColor(s.Palette.TextMuted).Grow(1)
				// TODO(mygo 1.0): this handler changes a.showHelp, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("关闭", components.ButtonPrimary).OnClick(func() {
					a.showHelp = false
				})
			})
		})
	})
}

func (a *App) helpSectionCard(section helpSection) {
	// TODO(mygo 1.0): .BorderColor(s.Palette.Border.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(13), s.Gap(9), s.Radius(12), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border.Alpha(.7))).Children(func() {
		ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(25), s.Height(25), s.Radius(7), s.Background(s.Palette.Accent.Alpha(.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				components.Icon(section.icon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
			})
			components.Text(section.title).FontSize(12.5).Bold()
			ui.Spacer()
			components.Text(fmt.Sprintf("%d 项", len(section.items))).FontSize(10).TextColor(s.Palette.TextMuted)
		})
		ui.Column().Style(s.Gap(1)).Children(func() {
			for _, item := range section.items {
				helpShortcutRow(item.keys, item.what)
			}
		})
	})
}

func helpShortcutRow(keys, what string) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(25), s.Gap(10)).Children(func() {
		components.Text(what).FontSize(11.5).TextColor(s.Palette.Text.Alpha(.84)).Grow(1).Wrap()
		// TODO(mygo 1.0): .Background(s.Palette.SurfaceHover.Alpha(.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(s.Palette.Border.Alpha(.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Padding(3, 7), s.Radius(5), s.Background(s.Palette.SurfaceHover.Alpha(.65)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border.Alpha(.65))).Children(func() {
			components.Text(keys).FontSize(10.5).FontWeight(600).SingleLine()
		})
	})
}
