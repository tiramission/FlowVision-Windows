package components

import (
	"strings"

	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SettingsState is application-owned presentation state, independent of setting values.
// An empty or unknown Category selects the first category. Searching preserves Category.
type SettingsState struct {
	Category string
	Query    string
}

// SettingsCategory describes a navigation destination. IDs must be nonempty and
// unique among siblings; keep them stable across localization and rebuilds.
// Image, such as a project logo, replaces Icon in the navigation when set.
type SettingsCategory struct {
	ID, Title, Section, Description string
	Icon                            *ui.SVG
	Image                           ui.ImageSource
	// Leading replaces Image and Icon with application-built, non-interactive
	// sidebar content. It follows SidebarItemWithLeading's builder contract
	// and is not built in the narrow category selector or during metadata search.
	Leading func(size float32)
	// Placeholder, when set, shows application-built, non-interactive
	// content, such as an empty section's note, in the sidebar in place of
	// the category's navigation item, keeping its Section's heading and
	// actions. Such a category has no page and is never selected, searched
	// or offered by the narrow category selector. It follows Build's rules.
	Placeholder func()
	Groups      []SettingsGroup
}

// SettingsGroup groups related items. Title may be empty for an unheaded group.
// Actions optionally builds trailing controls on the group's header row, such
// as a refresh button; like Build, it runs on the UI thread only when the
// header is visible and must not start background work during rendering.
// Actions are not searched.
type SettingsGroup struct {
	ID, Title string
	Items     []SettingsItem
	Actions   func()
}

// SettingsItem describes a searchable row. Build runs synchronously on the UI
// thread only when visible. Applications own values, accessible control labels,
// persistence and effects; Build must not start background work during rendering.
// IDs must be nonempty and unique within the group.
//
// DescriptionContent optionally replaces Description's text with inline text
// elements, such as Text and a ButtonLink, built into the description's
// paragraph and styled like it. Only text elements belong in it; like Build,
// it runs only when visible. Description is still what search matches, so
// give it the same words.
type SettingsItem struct {
	ID, Title, Description string
	Keywords               []string
	Build                  func()
	DescriptionContent     func()
	// Leading builds content before the title and description, such as an
	// icon, avatar or status indicator.
	Leading func()
	// Stacked places Build below the text across the row's width, for wide
	// controls such as text boxes, sliders and option lists. Narrow layouts
	// always stack.
	Stacked bool
	// Content replaces the whole row with application-built content spanning
	// its width, such as a profile card, preview, banner or list; Leading,
	// Build and the displayed title and description are not used. Title,
	// Description and Keywords remain the row's search metadata. Like Build,
	// it runs only when visible.
	Content func()
}

// SettingsOptions controls presentation without imposing a window or dialog.
// Empty text fields use the built-in words. Narrow is supplied by the host from
// its allocated width (not the window width); it replaces the sidebar with a
// category selector and stacks each row's control below its text.
type SettingsOptions struct {
	Narrow                                                                        bool
	Title, SearchLabel, SearchPlaceholder, CategoryLabel, ResultsTitle, EmptyText string
	// HeaderActions builds optional trailing actions beside the close button.
	HeaderActions func()
	// SectionActions builds optional trailing controls on a section's
	// sidebar heading, such as an add button, for each nonempty Section; it
	// may build nothing for a section. The narrow category selector shows the
	// selected category's section actions beside it, so there a section of
	// only Placeholder categories has none. It follows Build's rules.
	// A section shows only while a category belongs to it.
	SectionActions func(section string)
	// Close, when set, shows a trailing close button that calls it, for hosts
	// that present Settings in a dialog or window. CloseLabel overrides its
	// accessible name; empty uses the built-in words. Nil omits the button.
	Close      func()
	CloseLabel string
	// HideSearch removes the search field; Query is then ignored.
	HideSearch bool
	// HideSidebar removes category navigation, both the sidebar and the narrow
	// category selector, and shows every category on one page, each under its
	// title when there are several. To navigate from application UI instead,
	// pass only the selected category.
	HideSidebar bool
}

// SettingsResult identifies an item by slice indices in the supplied catalog.
// Results are valid only for that catalog snapshot and preserve declaration order.
type SettingsResult struct{ Category, Group, Item int }

// SearchSettings searches every category using case-insensitive, whitespace-
// separated terms. Every term must occur in the combined category, group, title,
// description or keywords. An empty query returns all items. No builders run.
func SearchSettings(categories []SettingsCategory, query string) []SettingsResult {
	terms := strings.Fields(strings.ToLower(query))
	var results []SettingsResult
	for ci, category := range categories {
		if category.Placeholder != nil {
			continue
		}
		for gi, group := range category.Groups {
			for ii, item := range group.Items {
				haystack := strings.ToLower(strings.Join([]string{category.Title, category.Section, category.Description, group.Title, item.Title, item.Description, strings.Join(item.Keywords, " ")}, " "))
				match := true
				for _, term := range terms {
					if !strings.Contains(haystack, term) {
						match = false
						break
					}
				}
				if match {
					results = append(results, SettingsResult{ci, gi, ii})
				}
			}
		}
	}
	return results
}

// Settings builds a bounded, scrollable settings surface using application-owned
// state and definitions. Place it in a parent with a finite height. It fills its
// parent, and can be embedded in Dialog, Shell content, or a standalone window.
// The host supplies the background or material; navigation adds a subtle tint.
// Use a keyed parent to distinguish multiple instances. state must not be nil.
// Navigation clears Query; clearing Query alone restores the selected category.
func Settings(state *SettingsState, categories []SettingsCategory, opts SettingsOptions) ui.Element {
	c := ui.Current()
	words := localized()
	if state == nil {
		panic("components.Settings: nil state")
	}
	if opts.Title == "" {
		opts.Title = words.Settings
	}
	if opts.SearchLabel == "" {
		opts.SearchLabel = words.SearchSettings
	}
	if opts.SearchPlaceholder == "" {
		opts.SearchPlaceholder = words.SearchSettingsPlaceholder
	}
	if opts.CategoryLabel == "" {
		opts.CategoryLabel = words.SettingsCategory
	}
	if opts.ResultsTitle == "" {
		opts.ResultsTitle = words.SearchResults
	}
	if opts.EmptyText == "" {
		opts.EmptyText = words.NoSettings
	}
	if opts.CloseLabel == "" {
		opts.CloseLabel = words.CloseSettings
	}
	selected := -1
	for i, category := range categories {
		if category.ID == state.Category && category.Placeholder == nil {
			selected = i
			break
		}
	}
	for i := 0; selected < 0 && i < len(categories); i++ {
		if categories[i].Placeholder == nil {
			selected = i
			state.Category = categories[i].ID
		}
	}
	t := c.Theme()
	// The settings surface is itself a glass dialog, so its chrome and cards
	// are light washes over that material rather than opaque theme fills;
	// otherwise the glass only survives as a thin ring around the panel.
	sidebarTint, bodyTint := SettingsChromeColors()
	cardBg, cardBorder := GlassCardColors()
	wellBg, wellBorder := GlassWellColors()
	hairline := GlassHairline()
	search := func() {
		TextBox(&state.Query, TextBoxOptions{LeadingIcon: lucide.Search()}).
			Label(opts.SearchLabel).
			Placeholder(opts.SearchPlaceholder).
			Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(32), s.Padding(0, 10, 0, 10), s.Radius(8))
	}
	query := state.Query
	if opts.HideSearch {
		query = ""
	}
	searching := strings.TrimSpace(query) != ""
	// all shows every category: search results, or a page without navigation.
	all := searching || opts.HideSidebar

	// A quiet page header: the category's name and one-line description sit on
	// the left, while the host's actions and the close button anchor the right.
	pageHeader := func(title, description string) {
		ui.Row().Style(
			s.Width(s.Fill), s.MinWidth(0), s.Padding(16, 24, 14, 24),
			s.Gap(16), s.Align(s.Center),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				Text(title).FontSize(t.Rem(1.25)).Bold().SingleLine().Ellipsis("…")
				if description != "" {
					Text(description).FontSize(t.Rem(.9)).TextColor(s.Palette.TextMuted).Wrap()
				}
			})
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				if opts.HeaderActions != nil {
					opts.HeaderActions()
				}
				if opts.Close != nil {
					IconButton(lucide.X(), opts.CloseLabel, IconButtonPlain).OnClick(func() {
						opts.Close()
					})
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(hairline))
	}

	// Navigation rows share one compact shape: rounded selected pill, a fixed
	// icon slot and a single line that yields to ellipsis on long labels.
	navItem := func(i int, category SettingsCategory) {
		selectedRow := selected == i
		item := ui.ButtonBase().Key(category.ID).Label(category.Title)
		item.Style(
			s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(36),
			s.Padding(2, 10), s.Radius(8),
			s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
			s.Background(s.Transparent), s.TextColor(s.Palette.Text),
			s.Hover(s.Background(s.Palette.Text.Alpha(.055))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(.10))),
		)
		if selectedRow {
			item.Style(
				s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent),
				s.Hover(s.Background(s.Palette.Selection)),
			)
		}
		item.Children(func() {
			switch {
			case category.Leading != nil:
				category.Leading(16)
			case category.Image != nil:
				ui.ImageSize(category.Image)
			case category.Icon != nil:
				Icon(category.Icon).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			}
			label := Text(category.Title).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").FontSize(t.Rem(.96))
			if selectedRow {
				label.FontWeight(600)
			}
			_ = label
		})
		item.OnClick(func() {
			state.Category = category.ID
			selected = i
			state.Query = ""
			Touch()
		})
	}

	buildSidebar := func() {
		ui.Column().Style(
			s.Width(232), s.Height(s.Fill), s.NoShrink(true),
			s.Background(sidebarTint),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 16, 8, 16)).Children(func() {
				Text(opts.Title).FontSize(t.Rem(1.25)).Bold().SingleLine().Ellipsis("…")
			})
			if !opts.HideSearch {
				ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 14)).Children(search)
			}
			ScrollView(ScrollViewOptions{}).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, 10, 12, 10), s.Gap(2)).Children(func() {
					for start := 0; start < len(categories); {
						section := categories[start].Section
						end := start + 1
						for end < len(categories) && categories[end].Section == section {
							end++
						}
						items := func() {
							for i := start; i < end; i++ {
								category := categories[i]
								if category.Placeholder != nil {
									ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(1, 2)).Children(func() {
										category.Placeholder()
									})
									continue
								}
								navItem(i, category)
							}
						}
						if section != "" {
							Text(section).FontSize(t.Rem(.8)).FontWeight(600).
								TextColor(s.Palette.TextMuted.Alpha(.85)).
								Padding(10, 10, 4, 10).SingleLine().Ellipsis("…")
							items()
						} else {
							ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(2)).Children(items)
						}
						start = end
					}
				})
			})
		})
	}

	buildItem := func(categoryID, groupID string, item SettingsItem) {
		key := struct{ Category, Group, Item string }{categoryID, groupID, item.ID}
		if item.Content != nil {
			ui.Column().Key(key).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(14, 16)).Children(func() {
				item.Content()
			})
			return
		}
		head := func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Shrink(1), s.MinWidth(0), s.Align(s.Center), s.Gap(12),
			).Children(func() {
				if item.Leading != nil {
					ui.Box().Style(
						s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(8),
						s.Background(wellBg), s.BorderWidth(1), s.BorderColor(wellBorder),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						item.Leading()
					})
				}
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					if item.Title != "" {
						Text(item.Title).FontSize(t.Rem(1)).FontWeight(500).Wrap()
					}
					switch {
					case item.DescriptionContent != nil:
						ui.RichText(func() { item.DescriptionContent() }).Style(s.Width(s.Fill), s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.875)), s.Wrap(true))
					case item.Description != "":
						Text(item.Description).TextColor(s.Palette.TextMuted).FontSize(t.Rem(.875)).Wrap()
					}
				})
			})
		}
		if opts.Narrow || item.Stacked {
			ui.Column().Key(key).Style(
				s.Width(s.Fill), s.MinWidth(0), s.Padding(14, 16), s.Gap(10),
			).Children(func() {
				head()
				if item.Build != nil {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, 0, 0, 42)).Children(func() {
						item.Build()
					})
				}
			})
			return
		}
		ui.Row().Key(key).Style(
			s.Width(s.Fill), s.MinWidth(0), s.Padding(12, 16), s.Gap(16), s.Align(s.Center),
		).Children(func() {
			head()
			if item.Build != nil {
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
					item.Build()
				})
			}
		})
	}

	buildGroup := func(group SettingsGroup, rows []SettingsResult) {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
			if group.Title != "" || group.Actions != nil {
				ui.Row().Style(
					s.Width(s.Fill), s.MinWidth(0), s.Padding(0, 2, 0, 2),
					s.Align(s.Center), s.Gap(8),
				).Children(func() {
					if group.Title != "" {
						Text(group.Title).FontSize(t.Rem(.9)).FontWeight(600).
							TextColor(s.Palette.TextMuted.Alpha(.95)).
							Grow(1).MinWidth(0).Wrap()
					} else {
						ui.Spacer()
					}
					if group.Actions != nil {
						group.Actions()
					}
				})
			}
			ui.Column().Style(
				s.Width(s.Fill), s.MinWidth(0),
				s.Background(cardBg), s.Radius(10),
				s.BorderWidth(1), s.BorderColor(cardBorder),
				s.Overflow(s.Clip),
			).Children(func() {
				for ri, result := range rows {
					category := categories[result.Category]
					group := category.Groups[result.Group]
					item := group.Items[result.Item]
					if ri > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Padding(0, 16, 0, 58)).Children(func() {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(cardBorder))
						})
					}
					buildItem(category.ID, group.ID, item)
				}
			})
		})
	}

	return ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Gap(0)).Children(func() {
		if !opts.Narrow && !opts.HideSidebar {
			buildSidebar()
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(hairline))
		}
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0),
		).Children(func() {
			title := opts.Title
			description := ""
			if !opts.Narrow && !opts.HideSidebar && selected >= 0 {
				title = categories[selected].Title
				description = categories[selected].Description
			}
			if searching {
				title = opts.ResultsTitle
				description = ""
			}
			pageHeader(title, description)

			selector := opts.Narrow && !opts.HideSidebar && selected >= 0
			inlineSearch := (opts.Narrow || opts.HideSidebar) && !opts.HideSearch
			if selector || inlineSearch {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 16, 12, 16), s.Gap(8),
				).Children(func() {
					if selector {
						ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
							section := categories[selected].Section
							sel := Select(&state.Category).Glass()
							sel.Trigger.Label(opts.CategoryLabel).Width(220).Shrink(0).MinWidth(0).Children(func() {
								Text(categories[selected].Title).SingleLine()
							})
							sel.Arrow()
							sel.Popup(func(panel ui.Element) {
								for _, category := range categories {
									if category.Placeholder != nil {
										continue
									}
									sel.Item(category.ID).Label(category.Title).Children(func() {
										Text(category.Title)
									})
								}
							})
							if false {
								state.Query = ""
								for i := range categories {
									if categories[i].ID == state.Category {
										selected = i
									}
								}
							}
							if section != "" && opts.SectionActions != nil {
								opts.SectionActions(section)
							}
						})
					}
					if inlineSearch {
						ui.Row().Style(s.Width(s.Fill), s.MinWidth(0)).Children(search)
					}
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(hairline))
			}

			results := SearchSettings(categories, query)
			visible := make([]SettingsResult, 0, len(results))
			for _, result := range results {
				if !all && result.Category != selected {
					continue
				}
				visible = append(visible, result)
			}
			ScrollView(ScrollViewOptions{}).Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(bodyTint),
			).Children(func() {
				ui.Column().Key(state.Category).Style(
					s.Width(s.Fill), s.MinWidth(0), s.Padding(18, 24, 24, 24), s.Gap(18),
				).Children(func() {
					if opts.Narrow && !searching && !opts.HideSidebar && selected >= 0 && categories[selected].Description != "" {
						Text(categories[selected].Description).FontSize(t.Rem(.9)).
							TextColor(s.Palette.TextMuted).Wrap()
					}
					lastCategory := -1
					for i := 0; i < len(visible); {
						result := visible[i]
						category := categories[result.Category]
						if result.Category != lastCategory {
							if searching || (all && len(categories) > 1) {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(2, 0, 0, 0)).Children(func() {
									Text(category.Title).FontSize(t.Rem(1.05)).Bold().Wrap()
									if category.Description != "" {
										Text(category.Description).FontSize(t.Rem(.9)).TextColor(s.Palette.TextMuted).Wrap()
									}
								})
							}
							lastCategory = result.Category
						}
						end := i + 1
						for end < len(visible) && visible[end].Category == result.Category && visible[end].Group == result.Group {
							end++
						}
						buildGroup(category.Groups[result.Group], visible[i:end])
						i = end
					}
					if len(visible) == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Padding(28), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							Text(opts.EmptyText).TextColor(s.Palette.TextMuted).Wrap()
						})
					}
				})
			})
		})
	})
}
