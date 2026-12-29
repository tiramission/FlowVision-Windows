package main

import (
	"strconv"
	"strings"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type fontChoiceGroup string

const (
	fontGroupDefault  fontChoiceGroup = "default"
	fontGroupImported fontChoiceGroup = "imported"
	fontGroupSystem   fontChoiceGroup = "system"
)

// fontChoice is one row in the interface-font chooser. Value is the stored
// preference ("" shipped default, "system" platform font, or a family name);
// Family is what the preview text is drawn with ("" follows the theme).
type fontChoice struct {
	Value    string
	Family   string
	Name     string
	Group    fontChoiceGroup
	Imported bool
}

const fontPreviewSample = "AaBbCc 中文预览 123"

// pickInterfaceFontFiles opens the system file picker for importable fonts. A
// variable so tests can answer without a native dialog.
var pickInterfaceFontFiles = func() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      mainWin,
		Title:       "导入界面字体",
		ButtonLabel: "导入",
		Multiple:    true,
		Filters: []mygo.FileFilter{
			{Name: "字体文件", Extensions: []string{"ttf", "otf", "ttc"}},
		},
	})
}

// interfaceFontImportDir is where import copies land. A variable so tests can
// point it at a temporary folder instead of the user's data directory.
var interfaceFontImportDir = importedFontDir

// sameFontPreference compares two stored interface font choices without
// caring about family name case.
func sameFontPreference(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" || a == fontPreferenceSystem || b == fontPreferenceSystem {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// buildInterfaceFontChoices lists the defaults, the imported fonts and the
// system's families in the order the chooser shows them.
func buildInterfaceFontChoices() []fontChoice {
	choices := make([]fontChoice, 0, 16)
	defaultName := "随应用字体"
	if family := defaultInterfaceFont(); family != "" {
		defaultName += " · " + family
	}
	choices = append(choices,
		fontChoice{
			Value:  "",
			Family: defaultInterfaceFont(),
			Name:   defaultName,
			Group:  fontGroupDefault,
		},
		fontChoice{
			Value:  fontPreferenceSystem,
			Family: "Segoe UI",
			Name:   "系统默认",
			Group:  fontGroupDefault,
		},
	)
	seen := map[string]bool{}
	if family := defaultInterfaceFont(); family != "" {
		seen[strings.ToLower(family)] = true
	}
	for _, f := range importedInterfaceFonts() {
		family := strings.TrimSpace(f.Family)
		if family == "" {
			continue
		}
		lower := strings.ToLower(family)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		choices = append(choices, fontChoice{
			Value:    family,
			Family:   family,
			Name:     family,
			Group:    fontGroupImported,
			Imported: true,
		})
	}
	// Registered app families are already represented above (the shipped
	// default and the imported list); the remaining families are the system's.
	for _, f := range ui.FontFamilies() {
		if f.Registered {
			continue
		}
		name := strings.TrimSpace(f.Name)
		if name == "" || strings.HasPrefix(name, "@") {
			continue
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		choices = append(choices, fontChoice{
			Value:  name,
			Family: name,
			Name:   name,
			Group:  fontGroupSystem,
		})
	}
	return choices
}

func (a *App) openFontPicker() {
	if !a.showSettings {
		return
	}
	a.fontPickerQuery = ""
	a.fontErr = ""
	a.fontPendingRemove = ""
	a.rebuildFontChoices()
	a.fontPickerOpen = true
	a.refresh()
}

func (a *App) rebuildFontChoices() {
	a.fontChoices = buildInterfaceFontChoices()
	a.fontPickerRev++
}

func (a *App) selectInterfaceFont(value string) {
	if a.draft.InterfaceFont == value {
		return
	}
	a.draft.InterfaceFont = value
	a.fontErr = ""
	a.refresh()
}

// startImportInterfaceFonts opens the picker off the UI thread and applies the
// chosen files back on it. The native dialog blocks until dismissed, so it
// must not run in the click handler.
func (a *App) startImportInterfaceFonts() {
	if a.fontImporting {
		return
	}
	a.fontImporting = true
	a.fontErr = ""
	a.refresh()
	go func() {
		paths, err := pickInterfaceFontFiles()
		a.update(func() {
			a.fontImporting = false
			if err != nil {
				a.fontErr = "无法打开字体选择窗口：" + err.Error()
				a.refresh()
				return
			}
			if len(paths) == 0 {
				a.refresh()
				return
			}
			a.importPickedInterfaceFonts(paths)
		})
	}()
}

func (a *App) importPickedInterfaceFonts(paths []string) {
	family, err := importInterfaceFonts(interfaceFontImportDir(), paths)
	if family != "" {
		a.draft.InterfaceFont = family
		a.fontPendingRemove = ""
	}
	if err != nil {
		a.fontErr = err.Error()
	} else {
		a.fontErr = ""
	}
	a.rebuildFontChoices()
	a.refresh()
}

func (a *App) confirmRemoveInterfaceFont(family string) {
	a.fontPendingRemove = ""
	if err := removeInterfaceFont(family); err != nil {
		a.fontErr = err.Error()
		a.rebuildFontChoices()
		a.refresh()
		return
	}
	if sameFontPreference(a.draft.InterfaceFont, family) {
		a.draft.InterfaceFont = ""
	}
	if sameFontPreference(a.settings.InterfaceFont, family) {
		a.settings.InterfaceFont = ""
		_ = saveSettings(a.settings)
		setInterfaceFont(resolveInterfaceFontPreference(a.settings.InterfaceFont))
	}
	a.fontErr = ""
	a.rebuildFontChoices()
	a.refresh()
}

func (a *App) fontPickerModal() {
	sig := a.openSignal(&a.fontPickerOpen)
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		ui.Column().Style(s.Width(560), s.Gap(11)).Children(func() {
			dialogHeader(lucide.Type(), "界面字体", "选择后会写入设置草稿，保存设置后生效")
			query := components.TextBox(&a.fontPickerQuery, components.TextBoxOptions{LeadingIcon: lucide.Search()})
			query.Label("搜索字体")
			query.Placeholder("搜索字体名称")
			query.AutoFocus()
			key := a.memo(func() string {
				return a.fontPickerQuery + "\x00" + strconv.Itoa(a.fontPickerRev)
			})
			components.ScrollView(components.ScrollViewOptions{}).
				Style(s.Width(s.Fill), s.Height(330)).
				Children(func() {
					ui.DynamicOn(key.Get, func(string) { a.fontPickerList() })
				})
			ui.Show(a.memo(func() bool { return a.fontErr != "" }), func() {
				components.Text(a.memo(func() string { return a.fontErr })).
					FontSize(11).TextColor(s.Palette.Danger).Style(s.Wrap(true))
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				components.Button("导入字体…", components.ButtonSecondary).OnClick(func() {
					a.later(a.startImportInterfaceFonts)
				})
				ui.Spacer()
				components.Text("支持 .ttf / .otf / .ttc，保存到用户数据目录").
					FontSize(10).TextColor(s.Palette.TextMuted).SingleLine()
				components.Button("完成", components.ButtonPrimary).OnClick(func() {
					a.fontPickerOpen = false
					a.fontPickerQuery = ""
					a.fontErr = ""
					a.fontPendingRemove = ""
					a.refresh()
				})
			})
		})
	})
}

func (a *App) fontPickerList() {
	query := strings.ToLower(strings.TrimSpace(a.fontPickerQuery))
	matches := func(ch fontChoice) bool {
		if query == "" {
			return true
		}
		return strings.Contains(strings.ToLower(ch.Name), query) ||
			strings.Contains(strings.ToLower(ch.Value), query)
	}
	sections := []struct {
		group fontChoiceGroup
		title string
	}{
		{fontGroupDefault, "默认"},
		{fontGroupImported, "导入的字体"},
		{fontGroupSystem, "系统字体"},
	}
	type visibleSection struct {
		title   string
		choices []fontChoice
	}
	var visible []visibleSection
	for _, sec := range sections {
		var rows []fontChoice
		for _, ch := range a.fontChoices {
			if ch.Group == sec.group && matches(ch) {
				rows = append(rows, ch)
			}
		}
		if len(rows) > 0 {
			visible = append(visible, visibleSection{title: sec.title, choices: rows})
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		if len(visible) == 0 {
			components.Text("没有匹配的字体").FontSize(11).TextColor(s.Palette.TextMuted).
				Style(s.Padding(8, 4))
			return
		}
		for _, sec := range visible {
			components.Text(sec.title).FontSize(10.5).FontWeight(500).
				TextColor(s.Palette.TextMuted).SingleLine().
				Style(s.Padding(6, 4, 2, 4))
			for _, ch := range sec.choices {
				a.fontPickerRow(ch)
			}
		}
	})
}

func (a *App) fontPickerRow(ch fontChoice) {
	selected := a.memo(func() bool { return sameFontPreference(a.draft.InterfaceFont, ch.Value) })
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		row := ui.ButtonBase().Label(ch.Name).Style(
			s.Grow(1), s.MinWidth(0), s.MinHeight(46), s.Padding(6, 8), s.Radius(8),
			s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if selected.Get() {
					return s.LightDark(s.Palette.Accent.Alpha(.24), s.Palette.Accent.Alpha(.30))
				}
				return s.Color{}
			}),
			s.Background(func() s.Color {
				if selected.Get() {
					return s.LightDark(s.Palette.Accent.Alpha(.11), s.Palette.Accent.Alpha(.17))
				}
				return s.Color{}
			}),
			s.Hover(s.Background(s.LightDark(s.Palette.Text.Alpha(.045), s.Palette.Text.Alpha(.07)))),
			s.Focused(s.Background(s.LightDark(s.Palette.Text.Alpha(.045), s.Palette.Text.Alpha(.07)))),
			s.TextColor(s.Palette.Text),
		)
		row.Children(func() {
			preview := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1))
			if ch.Family != "" {
				preview.Style(s.Font(ch.Family))
			}
			preview.Children(func() {
				components.Text(ch.Name).FontSize(13).SingleLine().Ellipsis("…")
				components.Text(fontPreviewSample).FontSize(10.5).TextColor(s.Palette.TextMuted).
					SingleLine().Ellipsis("…")
			})
			ui.Show(selected, func() {
				components.Icon(lucide.Check()).Style(
					s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(s.Palette.Accent))
			})
		})
		row.OnClick(func() {
			a.selectInterfaceFont(ch.Value)
		})
		if !ch.Imported {
			return
		}
		ui.Show(a.memo(func() bool { return a.fontPendingRemove != ch.Value }), func() {
			components.Button("移除", components.ButtonGhost).
				Style(s.Padding(4, 8), s.FontSize(10.5)).
				Label("移除 " + ch.Name).
				OnClick(func() {
					a.fontPendingRemove = ch.Value
					a.refresh()
				})
		})
		ui.Show(a.memo(func() bool { return a.fontPendingRemove == ch.Value }), func() {
			ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
				components.Button("取消", components.ButtonSecondary).
					Style(s.Padding(4, 8), s.FontSize(10.5)).
					OnClick(func() {
						a.fontPendingRemove = ""
						a.refresh()
					})
				components.Button("移除", components.ButtonPrimary).
					Style(s.Padding(4, 8), s.FontSize(10.5)).
					Label("确认移除 " + ch.Name).
					OnClick(func() {
						a.later(func() { a.confirmRemoveInterfaceFont(ch.Value) })
					})
			})
		})
	})
}
