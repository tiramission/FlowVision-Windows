package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// UpdatePhase is the state of the in-app updater panel.
type UpdatePhase int

const (
	UpdateIdle UpdatePhase = iota
	UpdateChecking
	UpdateAvailable
	UpdateDownloading
	UpdateReady
	UpdateCurrent
	UpdateError
	UpdateDisabled
)

func (p UpdatePhase) String() string {
	switch p {
	case UpdateChecking:
		return "checking"
	case UpdateAvailable:
		return "available"
	case UpdateDownloading:
		return "downloading"
	case UpdateReady:
		return "ready"
	case UpdateCurrent:
		return "current"
	case UpdateError:
		return "error"
	case UpdateDisabled:
		return "disabled"
	default:
		return "idle"
	}
}

// checkForUpdates opens the custom updater panel and starts a signed MyGo
// updater check. It is the single entry point for the title bar, menu and
// settings page.
func (a *App) checkForUpdates() {
	a.beginUpdateCheck(true)
}

func (a *App) beginUpdateCheck(show bool) {
	a.cancelUpdate()
	a.updateGen++
	gen := a.updateGen
	a.updatePhase = UpdateChecking
	a.updateVersion = ""
	a.updateNotes = ""
	a.updateDate = time.Time{}
	a.updateErr = ""
	a.updateProgress = 0
	a.updateDownloaded = 0
	a.updateTotal = 0
	if show {
		a.showAbout = false
		a.showHelp = false
		a.updateOpen = true
		a.refresh()
	}
	if !mygo.Updater.Enabled() {
		if show {
			a.updatePhase = UpdateDisabled
			a.updateErr = "此构建没有可用的更新源，或安装目录不可写。"
			a.refresh()
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.updateCancel = cancel
	go func() {
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		a.update(func() {
			if a.updateGen != gen {
				return
			}
			a.updateCancel = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				logf("update check: %v", err)
				if show {
					a.updatePhase = UpdateError
					a.updateErr = updateCheckErrorText(err)
					a.updateOpen = true
					a.refresh()
				}
				return
			}
			if up == nil {
				logf("update check: up to date (%s)", appVersion())
				if show {
					a.updatePhase = UpdateCurrent
					a.updateOpen = true
					a.refresh()
				}
				return
			}
			logf("update check: %s -> %s", appVersion(), up.Version)
			a.updateAvailable = up
			a.updateVersion = up.Version
			a.updateNotes = up.Notes
			a.updateDate = up.Date
			a.updatePhase = UpdateAvailable
			a.updateOpen = true
			a.refresh()
		})
	}()
}

// startUpdateAutoCheck keeps the old plugin's background behavior: check once
// after launch, and open the custom panel only when a newer version exists.
func (a *App) startUpdateAutoCheck() {
	if a.updateAutoStarted {
		return
	}
	a.updateAutoStarted = true
	if !mygo.Updater.Enabled() {
		return
	}
	go func() {
		time.Sleep(2 * time.Second)
		a.update(func() {
			if a.win == nil {
				return
			}
			a.beginUpdateCheck(false)
		})
	}()
}

func (a *App) installUpdate() {
	if a.updateAvailable == nil || a.updatePhase == UpdateDownloading || a.updatePhase == UpdateReady {
		return
	}
	a.updateGen++
	gen := a.updateGen
	up := a.updateAvailable
	a.updatePhase = UpdateDownloading
	a.updateProgress = -1
	a.updateDownloaded = 0
	a.updateTotal = 0
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	a.updateCancel = cancel
	a.refresh()
	go func() {
		defer cancel()
		var last time.Time
		lastPct := -1
		err := up.Install(ctx, func(downloaded, total int64) {
			pct := -1
			if total > 0 {
				pct = int(float64(downloaded) / float64(total) * 100)
			}
			now := time.Now()
			if pct == lastPct && now.Sub(last) < 75*time.Millisecond {
				return
			}
			last, lastPct = now, pct
			a.update(func() {
				if a.updateGen != gen {
					return
				}
				a.updateDownloaded = downloaded
				a.updateTotal = total
				if total > 0 {
					a.updateProgress = float64(downloaded) / float64(total)
				} else {
					a.updateProgress = -1
				}
				a.refresh()
			})
		})
		a.update(func() {
			if a.updateGen != gen {
				return
			}
			a.updateCancel = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				logf("update install: %v", err)
				a.updatePhase = UpdateError
				a.updateErr = updateInstallErrorText(err)
				a.updateOpen = true
				a.refresh()
				return
			}
			a.updatePhase = UpdateReady
			a.updateProgress = 1
			a.updateOpen = true
			a.refresh()
		})
	}()
}

// cancelUpdate invalidates late callbacks and stops an in-flight download.
func (a *App) cancelUpdate() {
	a.updateGen++
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	a.updateAvailable = nil
	a.updatePhase = UpdateIdle
	a.updateProgress = 0
	a.updateDownloaded = 0
	a.updateTotal = 0
}

func updateCheckErrorText(err error) string {
	switch {
	case errors.Is(err, mygo.ErrUpdatesDisabled):
		return "此构建不支持自我更新。请使用从 GitHub Release 安装的版本。"
	case errors.Is(err, context.DeadlineExceeded):
		return "检查更新超时，请检查网络或系统代理后重试。"
	default:
		return "无法连接更新服务，请检查网络或系统代理后重试。"
	}
}

func updateInstallErrorText(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "下载更新超时，当前版本未受影响。请稍后重试。"
	case errors.Is(err, mygo.ErrUpdatesDisabled):
		return "当前安装位置不可写，无法覆盖应用文件。"
	default:
		return "更新下载或安装失败，当前版本未受影响。请稍后重试。"
	}
}

// debugUpdateUI drives the panel states for screenshots and layout checks.
func (a *App) debugUpdateUI(state string) {
	a.cancelUpdate()
	a.updateOpen = true
	a.updatePhase = UpdateAvailable
	a.updateVersion = "1.2.9"
	a.updateNotes = "### 新增\n\n- 图片查看器新增一键居中，滚轮缩放以鼠标位置为锚点。\n- 更新窗口改为应用内中文界面。\n\n### 修复\n\n- 整理 README 与仓库简介，移除过时的 WebView2 描述。"
	a.updateDate = time.Now()
	a.updateAvailable = &mygo.Update{Version: a.updateVersion, Notes: a.updateNotes, Date: a.updateDate}
	switch state {
	case "closed":
		a.updateOpen = false
		a.updatePhase = UpdateIdle
		a.updateVersion = ""
		a.updateAvailable = nil
	case "current":
		a.updatePhase = UpdateCurrent
		a.updateVersion = ""
		a.updateDate = time.Time{}
		a.updateAvailable = nil
	case "error":
		a.updatePhase = UpdateError
		a.updateErr = "无法连接更新服务，请检查网络或系统代理后重试。"
		a.updateDate = time.Time{}
		a.updateAvailable = nil
		a.updateVersion = ""
	case "disabled":
		a.updatePhase = UpdateDisabled
		a.updateDate = time.Time{}
		a.updateAvailable = nil
		a.updateVersion = ""
	case "checking":
		a.updatePhase = UpdateChecking
		a.updateVersion = ""
		a.updateDate = time.Time{}
		a.updateAvailable = nil
	case "downloading":
		a.updatePhase = UpdateDownloading
		a.updateProgress = .42
		a.updateDownloaded = 3_485_184
		a.updateTotal = 8_298_240
	case "ready":
		a.updatePhase = UpdateReady
		a.updateProgress = 1
	}
	a.refresh()
}

func updateSize(n int64) string {
	if n <= 0 {
		return "—"
	}
	return (MediaSvc{}).FormatSize(n)
}

func (a *App) updateModal() {
	c := ui.Current()
	sig := a.openSignal(&a.updateOpen)
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		th := c.Theme()
		ui.Column().Style(s.Width(560), s.Gap(12)).Children(func() {
			dialogHeader(lucide.CloudDownload(), "软件更新", "MyGo 更新服务 · 签名校验 · 增量下载")
			a.updateVersionRow(th)
			// The body and the buttons belong to the update's phase: another
			// phase makes them anew, while the progress inside a download is
			// bound and repaints in place.
			ui.DynamicOn(a.memo(func() string { return a.updatePhaseName() }).Get, func(string) {
				a.updateBody(th)
				a.updateActions()
			})
		})
	})
	// A closed update dialog stops whatever it was doing.
	ui.Watch(sig.Get, func(v, prev bool) {
		if v == prev || v {
			return
		}
		a.cancelUpdate()
	})
}

// updatePhaseName names the update's phase as a key the body and buttons
// follow.
func (a *App) updatePhaseName() string {
	return fmt.Sprintf("%d|%s|%s", a.updatePhase, a.updateVersion, a.updateErr)
}

func (a *App) updateVersionRow(th *ui.Theme) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		components.Text("当前版本").FontSize(10.5).TextColor(th.Text.Alpha(.55))
		components.Badge("v" + appVersion())
		ui.Show(a.memo(func() bool { return a.updateVersion != "" }), func() {
			components.Text("→").FontSize(12).TextColor(th.TextMuted)
			components.Badge(a.memo(func() string { return "v" + a.updateVersion }),
				components.BadgeOptions{Tone: components.BadgeAccent})
		})
		ui.Spacer()
		if !a.updateDate.IsZero() {
			components.Text(a.updateDate.Local().Format("2006-01-02")).
				FontSize(10).TextColor(th.Text.Alpha(.45))
		}
	})
}

func (a *App) updateBody(th *ui.Theme) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch a.updatePhase {
	case UpdateChecking:
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(10), s.Align(s.Center)).Children(func() {
			components.Spinner(components.SpinnerSpokes).Style(s.Width(20), s.Height(20)).Label("正在检查更新")
			ui.Column().Style(s.Gap(2)).Children(func() {
				components.Text("正在检查新版本…").FontSize(12).Bold()
				components.Text("向 GitHub Release 请求签名清单，并校验当前平台的最新版本。").
					FontSize(10.5).TextColor(th.TextMuted)
			})
		})
	case UpdateAvailable:
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.Sparkles()).Style(s.Width(18), s.Height(18), s.TextColor(th.Accent))
			ui.Column().Style(s.Gap(2)).Children(func() {
				components.Text("发现新版本 v" + a.updateVersion).FontSize(13).Bold()
				components.Text("更新包已签名；安装失败时当前版本不会被改动。").
					FontSize(10.5).TextColor(th.TextMuted)
			})
		})
		updateNotesCard(th, a.updateNotes)
	case UpdateDownloading:
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			components.Text("正在下载更新…").FontSize(12).Bold()
			progress := a.memo(func() float64 { return a.updateProgress })
			components.ProgressMemo(progress).Label("更新下载进度")
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				components.Text(a.memo(func() string {
					if a.updateTotal > 0 {
						return fmt.Sprintf("%d%% · %s / %s",
							int(a.updateProgress*100), updateSize(a.updateDownloaded), updateSize(a.updateTotal))
					}
					return "正在准备增量补丁…"
				})).FontSize(10.5).TextColor(th.TextMuted)
				ui.Spacer()
				components.Text("可取消，当前程序不会被提前替换").FontSize(10).TextColor(th.Text.Alpha(.45))
			})
		})
	case UpdateReady:
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(10), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.CircleCheck()).Style(s.Width(24), s.Height(24), s.TextColor(th.Success))
			ui.Column().Style(s.Gap(2)).Children(func() {
				components.Text("更新已安装").FontSize(13).Bold()
				components.Text("重启后会运行 v" + a.updateVersion + "；当前窗口仍运行旧版本。").
					FontSize(10.5).TextColor(th.TextMuted)
			})
		})
	case UpdateCurrent:
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(10), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.CircleCheck()).Style(s.Width(20), s.Height(20), s.TextColor(th.Success))
			ui.Column().Style(s.Gap(2)).Children(func() {
				components.Text("已是最新版本").FontSize(12).Bold()
				components.Text("FlowVision v" + appVersion() + " 已与 GitHub Release 保持一致。").
					FontSize(10.5).TextColor(th.TextMuted)
			})
		})
	case UpdateError:
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(10), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.CircleAlert()).Style(s.Width(20), s.Height(20), s.TextColor(th.Danger))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				components.Text("更新未完成").FontSize(12).Bold()
				components.Text(a.updateErr).FontSize(10.5).TextColor(th.TextMuted)
			})
		})
	case UpdateDisabled:
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(10), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.CircleAlert()).Style(s.Width(20), s.Height(20), s.TextColor(th.Warning))
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				components.Text("此构建不能自我更新").FontSize(12).Bold()
				components.Text("开发构建、直接 go build 的产物或只读安装目录不会写入更新公钥。请使用 GitHub Release 的安装包。").
					FontSize(10.5).TextColor(th.TextMuted)
			})
		})
	case UpdateIdle:
		components.Text("准备检查更新。").FontSize(10.5).TextColor(th.TextMuted)
	}
}

func updateNotesCard(th *ui.Theme, notes string) {
	// TODO(mygo 1.0): .BorderColor(th.Border.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(th.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(s.Fill), s.Padding(12, 10), s.Radius(10), s.BorderWidth(1), s.BorderColor(th.Border.Alpha(.7)), s.Background(th.Surface)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			components.Text("发布说明").FontSize(10.5).Bold().TextColor(th.TextMuted)
			if notes == "" {
				components.Text("此版本未提供发布说明。").FontSize(10.5).TextColor(th.TextMuted)
				return
			}
			ui.ScrollView().Style(s.Height(164)).Scrollbars(true).Children(func() {
				markdown.View(notes, nil).Style(s.Width(s.Fill))
			})
		})
	})
}

func (a *App) updateActions() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
		switch a.updatePhase {
		case UpdateChecking:
			components.Button("取消", components.ButtonSecondary).
				OnClick(func() { a.updateOpen = false })
		case UpdateAvailable:
			components.Button("稍后", components.ButtonSecondary).
				OnClick(func() { a.updateOpen = false })
			components.Button("下载并安装", components.ButtonPrimary).
				OnClick(func() { a.later(a.installUpdate) })
		case UpdateDownloading:
			components.Button("取消下载", components.ButtonSecondary).
				OnClick(func() { a.updateOpen = false })
		case UpdateReady:
			components.Button("稍后重启", components.ButtonSecondary).
				OnClick(func() { a.updateOpen = false })
			components.Button("立即重启", components.ButtonPrimary).
				OnClick(func() { a.later(func() { mygo.App.Relaunch() }) })
		case UpdateError:
			components.Button("关闭", components.ButtonSecondary).
				OnClick(func() { a.updateOpen = false })
			components.Button("重试", components.ButtonPrimary).
				OnClick(func() { a.later(func() { a.beginUpdateCheck(true) }) })
		default:
			components.Button("关闭", components.ButtonSecondary).
				OnClick(func() { a.updateOpen = false })
		}
	})
}
