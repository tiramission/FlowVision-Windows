package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gridCell is one tile of the waterfall. X/Y are in the content box's
// coordinates; scrolling moves the viewport, not the cells.
type gridCell struct {
	It    *Item
	X, Y  float32
	W     float32
	ImgH  float32
	CardH float32
}

func (c gridCell) height() float32 { return c.CardH }

type gridLayout struct {
	Cells    []gridCell
	TotalH   float32
	Width    float32
	Cols     int
	Gap      float32
	Captions bool
}

// buildWaterfall distributes items into the shortest column, using the image
// headers' aspect ratios. Columns share the width equally, as Photos' grid
// does; a row of short panoramas therefore leaves the next row higher up.
// Captions controls whether each tile leaves room for a file name below its
// picture; hiding them packs the cards together for an edge-to-edge wall.
func buildWaterfall(items []*Item, width float32, target, gap int, captions bool) gridLayout {
	if width < 80 {
		width = 80
	}
	if target < 48 {
		target = 48
	}
	g := float32(gap)
	cols := int((width + g) / (float32(target) + g))
	if cols < 1 {
		cols = 1
	}
	if cols > 12 {
		cols = 12
	}
	colW := (width - g*float32(cols-1)) / float32(cols)
	if colW < 40 {
		colW = 40
	}
	captionH := float32(2)
	if captions {
		captionH = 33
	}
	colY := make([]float32, cols)
	out := gridLayout{Width: width, Cols: cols, Gap: g, Captions: captions}
	out.Cells = make([]gridCell, 0, len(items))
	for _, it := range items {
		aspect := itemAspect(it)
		imgH := colW / aspect
		if imgH < 48 {
			imgH = 48
		}
		if it.Kind == "folder" || it.Kind == "other" || it.Kind == archiveKind {
			// Folders, generic files and archives have no thumbnail to show.
			// Letting them take a full-width square turns a single-column
			// narrow window into one giant placeholder card, so keep their
			// preview at the current thumbnail scale instead.
			limit := float32(target)
			if it.Kind == "other" {
				limit *= 0.68
			}
			if imgH > limit {
				imgH = limit
			}
		}
		if imgH > colW*3.2 {
			imgH = colW * 3.2
		}
		cellCaptionH := captionH
		if it.Kind == "folder" || it.Kind == archiveKind {
			// A folder has no thumbnail; its name is the only way to tell
			// two folders apart, so keep that label even in immersive mode.
			// An archive card is the same shape: the caption space belongs to
			// the card face, so the name sits on it instead of floating
			// outside the tile.
			cellCaptionH = 33
		}
		col := 0
		for i := 1; i < cols; i++ {
			if colY[i] < colY[col]-0.5 {
				col = i
			}
		}
		cell := gridCell{
			It:    it,
			X:     float32(col) * (colW + g),
			Y:     colY[col],
			W:     colW,
			ImgH:  imgH,
			CardH: imgH + cellCaptionH,
		}
		out.Cells = append(out.Cells, cell)
		colY[col] += cell.height() + g
	}
	for _, y := range colY {
		if y > out.TotalH {
			out.TotalH = y
		}
	}
	if out.TotalH > 0 {
		out.TotalH -= g
	}
	return out
}

func itemAspect(it *Item) float32 {
	if it.W > 0 && it.H > 0 {
		a := float32(it.W) / float32(it.H)
		if a < 0.2 {
			return 0.2
		}
		if a > 5 {
			return 5
		}
		return a
	}
	if it.Kind == "video" {
		return 16.0 / 9.0
	}
	return 1
}

func (g gridLayout) hit(x, y float32) (int, bool) {
	for i, c := range g.Cells {
		if x >= c.X && x <= c.X+c.W && y >= c.Y && y <= c.Y+c.height() {
			return i, true
		}
	}
	return 0, false
}

func (g gridLayout) center(i int) (float32, float32) {
	if i < 0 || i >= len(g.Cells) {
		return 0, 0
	}
	c := g.Cells[i]
	return c.X + c.W/2, c.Y + c.height()/2
}

func (g gridLayout) nearestFrom(i int, dx, dy float32) int {
	if len(g.Cells) == 0 {
		return -1
	}
	if i < 0 || i >= len(g.Cells) {
		return 0
	}
	cx, cy := g.center(i)
	best := -1
	bestScore := float32(math.MaxFloat32)
	for j, c := range g.Cells {
		if j == i {
			continue
		}
		x, y := c.X+c.W/2, c.Y+c.height()/2
		along := (x-cx)*dx + (y-cy)*dy
		if along <= 4 {
			continue
		}
		cross := float32(math.Abs(float64((x-cx)*dy - (y-cy)*dx)))
		score := along + cross*1.8
		if score < bestScore {
			bestScore = score
			best = j
		}
	}
	return best
}

// gridLayoutFor returns the waterfall layout of the tab, recomputed on every
// revision and waking its readers only when the layout itself changed.
func (a *App) gridLayoutFor(tab *Tab, width *ui.Memo[float32]) *ui.Memo[gridLayout] {
	return ui.NewMemoFunc(func() gridLayout {
		a.viewRev.Get()
		return buildWaterfall(tab.Items, width.Get(), a.settings.ThumbSize, a.settings.GridGap, a.settings.ShowCardNames)
	}, sameGridLayout)
}

func sameGridLayout(x, y gridLayout) bool {
	if len(x.Cells) != len(y.Cells) || x.TotalH != y.TotalH || x.Width != y.Width ||
		x.Cols != y.Cols || x.Gap != y.Gap || x.Captions != y.Captions {
		return false
	}
	for i := range x.Cells {
		p, q := x.Cells[i], y.Cells[i]
		if p.It != q.It || p.X != q.X || p.Y != q.Y || p.W != q.W || p.ImgH != q.ImgH || p.CardH != q.CardH {
			return false
		}
	}
	return true
}

func (a *App) gridView(tab *Tab) {
	c := ui.Current()
	width := a.memo(func() float32 {
		w := a.workbenchWidth(c.Size().Get().Width) - 32
		if w < 120 {
			w = 120
		}
		return w
	})
	layout := a.gridLayoutFor(tab, width)

	// The scroll viewport spans the whole workbench and clips at its edges:
	// the top and bottom margins live on the grid box, inside the scrollable
	// content. That keeps the first row clear of the floating chrome while
	// letting later rows slide underneath the glass bars and show through.
	// The scrollbar keeps clear of the same floating bars: the content may
	// pass under the title/toolbar and status capsule, but the track and its
	// thumb stay within the unobstructed band between them.
	scroll := ui.ScrollView().Key("media-grid-scroll").Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).
		TrackScroll(tab.Scroll).
		ScrollbarInsets(s.Pad(gridTopInset, 4, gridBottomInset, 0))
	scroll.Children(func() {
		// Keep the hit-test box at least as tall as the visible area between
		// the chrome so a secondary click below the last row still reaches the
		// grid's context menu instead of falling through to the scroll surface.
		box := ui.Box().Key("media-grid").
			Style(s.Margin(gridTopInset, 16, gridBottomInset, 16), s.Height(func() float32 {
				minH := c.Size().Get().Height - 2*shellInset - gridTopInset - gridBottomInset
				if h := layout.Get().TotalH; h > minH {
					return h
				}
				return minH
			})).
			Focusable().Role(ui.RoleList).
			Label(a.memo(func() string { return fmt.Sprintf("%s，%d 项", tab.Name, len(tab.Items)) }))
		box.Ref(&a.gridFocusHandle)
		box.OnFileDragOver(func(over bool) {
			a.gridDragOver = over
			a.refresh()
		})
		box.OnFileDrop(func(files []string) {
			if len(files) > 0 {
				first := files[0]
				a.later(func() { a.openPathArgument(first) })
			}
		})

		// The hover index is kept on the app so a redraw reads the same value;
		// a move that changes it asks for a revision.
		box.OnPointerMove(func(x, y float32) {
			idx := -1
			if i, ok := layout.Peek().hit(x, y); ok {
				idx = i
			}
			if idx != a.gridHover {
				a.gridHover = idx
				a.refresh()
			}
		})
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			a.drawGrid(p, r, layout.Peek(), p.Theme(), a.gridHover)
			if a.gridDragOver {
				p.Fill(r, s.Palette.Selection, 10)
			}
		})
		// The canvas follows the revision: selection, hover, a thumbnail
		// arriving or a stretched card repaint the grid in place.
		ui.Effect(func() {
			a.viewRev.Get()
			layout.Get()
			box.Repaint()
		})

		// The pointer is in the content box's coordinates, which include the
		// scroll offset, so hit testing needs no adjustment.
		box.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerRelease || ev.Button != 0 {
				return
			}
			a.gridMenuOpen = false
			x, y := ev.X, ev.Y
			if idx, ok := layout.Peek().hit(x, y); ok {
				it := layout.Peek().Cells[idx].It
				mods := ev.Mods
				switch {
				case mods&ui.Shift != 0 && tab.Anchor != "":
					// Shift extends from the anchor, and doing so is itself a
					// multi-selection: enter the mode rather than making the
					// user press Ctrl+M first.
					tab.MultiSelect = true
					a.selectRange(it.ID)
				case mods&ui.Cmd != 0:
					// Ctrl+click builds a selection one tile at a time, which is
					// the other way into multi-select.
					tab.MultiSelect = true
					a.toggleSelect(it.ID, true)
				case tab.MultiSelect:
					// Already in the mode: a plain click toggles too, so a run
					// of photos is one click each.
					a.toggleSelect(it.ID, true)
				default:
					a.selectOnly(it.ID)
				}
			}
		})
		box.OnPointer(func(ev ui.PointerEvent) {
			switch {
			case ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2:
				if idx, ok := layout.Peek().hit(ev.X, ev.Y); ok {
					it := layout.Peek().Cells[idx].It
					a.later(func() { a.activateItem(it) })
				}
			case ev.Kind == ui.PointerPress && ev.Button == 1:
				b := box.Bounds()
				a.resolveGridContextAt(tab, layout.Peek(), ev.X, ev.Y)
				a.openGridMenu(b.X+ev.X, b.Y+ev.Y, false)
			}
		})

		openKeyboardMenu := func() {
			a.resolveGridContextSelection(tab)
			b := box.Bounds()
			ax, ay := a.gridMenuKeyboardAnchor(tab, layout.Peek(), b)
			a.openGridMenu(ax, ay, true)
		}
		box.OnShortcut(0, ui.KeyContextMenu, openKeyboardMenu)
		box.OnShortcut(ui.Shift, ui.KeyF10, openKeyboardMenu)

		box.OnShortcut(0, ui.KeyEnter, func() {
			if it := tab.selectedOne(); it != nil {
				a.later(func() { a.activateItem(it) })
			}
		})
		box.OnShortcut(0, ui.KeyDelete, func() {
			if a.settings.ShowOther || len(tab.Selected) > 0 {
				a.later(func() { a.askDelete(false) })
			}
		})
		box.OnShortcut(ui.Cmd, ui.KeyA, func() { a.later(a.selectAll) })
		// Multi-select has its own mode, so it also has its own key: Ctrl+M
		// enters, Escape leaves and clears.
		box.OnShortcut(ui.Cmd, ui.KeyM, func() {
			a.later(func() {
				if tab.MultiSelect {
					a.exitMultiSelect()
					return
				}
				a.setMultiSelect(true)
			})
		})
		box.OnShortcut(0, ui.KeyEscape, func() { a.later(a.clearSelection) })
		// Space stars the selected tile, matching the viewer's shortcut. It
		// used to open the item, which duplicated Enter and left no keyboard
		// way to favorite from the grid.
		box.OnShortcut(0, ui.KeySpace, func() {
			if tab.selectedOne() != nil {
				a.later(a.toggleItemFavorites)
			}
		})
		box.OnShortcut(0, ui.KeyF2, func() {
			if tab.selectedOne() != nil {
				a.later(a.beginRename)
			}
		})
		box.OnShortcut(ui.Shift, ui.KeyLeft, func() {
			a.extendGridSelection(tab, layout.Peek(), -1, 0)
		})
		box.OnShortcut(ui.Shift, ui.KeyRight, func() {
			a.extendGridSelection(tab, layout.Peek(), 1, 0)
		})
		box.OnShortcut(ui.Shift, ui.KeyUp, func() {
			a.extendGridSelection(tab, layout.Peek(), 0, -1)
		})
		box.OnShortcut(ui.Shift, ui.KeyDown, func() {
			a.extendGridSelection(tab, layout.Peek(), 0, 1)
		})
		box.OnShortcut(0, ui.KeyLeft, func() {
			a.moveGridSelection(tab, layout.Peek(), -1, 0)
		})
		box.OnShortcut(0, ui.KeyRight, func() {
			a.moveGridSelection(tab, layout.Peek(), 1, 0)
		})
		box.OnShortcut(0, ui.KeyUp, func() {
			a.moveGridSelection(tab, layout.Peek(), 0, -1)
		})
		box.OnShortcut(0, ui.KeyDown, func() {
			a.moveGridSelection(tab, layout.Peek(), 0, 1)
		})
		box.OnShortcut(0, ui.KeyHome, func() {
			a.selectGridIndex(tab, layout.Peek(), 0)
		})
		box.OnShortcut(0, ui.KeyEnd, func() {
			a.selectGridIndex(tab, layout.Peek(), len(layout.Peek().Cells)-1)
		})
	})

	// Asking for the thumbnails of the cards in view follows the same inputs
	// the old per-frame build read: the revision, the layout, the scroll
	// position and the window height.
	ui.Effect(func() {
		a.viewRev.Get()
		l := layout.Get()
		winH := c.Size().Get().Height
		viewTop := tab.Scroll.Y()
		viewBottom := viewTop + winH
		viewCenter := viewTop + winH/2
		a.noteGridActivity(tab)
		a.thumbFrame++
		frame := a.thumbFrame
		for _, cell := range l.Cells {
			if cell.Y+cell.height() < viewTop-160 || cell.Y > viewBottom+160 {
				continue
			}
			if cell.It.Kind == "image" || cell.It.Kind == "video" {
				cardCenter := cell.Y + cell.height()/2
				a.ensureThumb(cell.It, a.settings.ThumbSize, math.Abs(float64(cardCenter-viewCenter)), frame)
			}
		}
		a.endThumbFrame(frame)
		a.pumpThumbPrefetch(tab)
	})
}

func tabIndex(tabs []*Tab, want *Tab) int {
	for i, t := range tabs {
		if t == want {
			return i
		}
	}
	return -1
}

func (a *App) contextOne() *Item {
	if len(a.contextIDs) != 1 {
		return nil
	}
	id := a.contextIDs[0]
	if t := a.tab(); t != nil {
		if idx := t.indexOf(id); idx >= 0 {
			return t.Items[idx]
		}
	}
	it, _ := items.Get(id)
	return it
}

func (a *App) drawGrid(p *ui.Painter, r ui.Rect, layout gridLayout, th *ui.Theme, hover int) {
	for i, cell := range layout.Cells {
		it := cell.It
		card := ui.Rect{X: r.X + cell.X, Y: r.Y + cell.Y, W: cell.W, H: cell.height()}
		imgR := ui.Rect{X: card.X + 1, Y: card.Y + 1, W: card.W - 2, H: cell.ImgH}
		selected := false
		if t := a.tab(); t != nil {
			selected = t.Selected[it.ID]
		}
		// Photographs are the tile. Only folders and file placeholders need a
		// card face; images/videos sit directly on the gallery canvas so the
		// eye reads the picture, not a white rectangle around it.
		imageTile := it.Kind == "image" || it.Kind == "video"
		// Non-photo tiles are translucent glass panels over the ambient gallery
		// canvas: a tinted face with an inset preview and a hairline edge, so
		// folders, archives and file placeholders read as the same material as
		// the floating bars.
		cardFace := th.Surface.Alpha(.72)
		cardBorder := th.Border.Alpha(.65)
		borderWidth := float32(1)
		if selected {
			cardBorder = th.Accent.Alpha(.92)
			borderWidth = 2
		}
		if i == hover {
			if imageTile {
				p.Shadow(imgR, 14, 0, 4, 16, 0, s.RGBA(0, 0, 0, .13))
			} else {
				cardFace = th.SurfaceHover.Alpha(.86)
				p.Shadow(card, 10, 0, 3, 10, 0, s.RGBA(0, 0, 0, .10))
			}
			if !selected {
				cardBorder = th.Accent.Alpha(.35)
				borderWidth = 1
			}
		}
		if !imageTile {
			p.Fill(card, cardFace, tileRadius)
		}

		if it.Kind == "folder" {
			// A folder is a quiet tile in the same visual family as a photo:
			// one outer surface, one inset preview, and the caption underneath.
			// The old card border made it read as a card inside a card; the inset
			// preview is what gives the folder its file-like weight.
			inner := th.SurfaceHover.Alpha(.78)
			if i == hover {
				inner = th.Surface.Alpha(.78)
			}
			p.Fill(imgR, inner, tileRadius)
			side := float32(44)
			iconY := imgR.Y + (imgR.H-side)/2 - 8
			p.Icon(lucide.Folder(), ui.Rect{X: imgR.X + (imgR.W-side)/2, Y: iconY, W: side, H: side}, th.Accent.Alpha(.86))
			label := "文件夹"
			text := shapeInterfaceText(p, label, 10.5, 500, 0)
			p.Text(text, imgR.X+(imgR.W-text.Width)/2, iconY+side+4, th.TextMuted.Alpha(.9))
		} else if it.Kind == "image" || it.Kind == "video" {
			bmp := a.thumb(it, a.settings.ThumbSize)
			if bmp != nil {
				p.Clip(imgR, thumbnailRadius, func() {
					p.Image(bmp, imgR, ui.Cover)
				})
			} else {
				p.Fill(imgR, th.SurfaceHover.Alpha(.78), thumbnailRadius)
				icon := lucide.Image()
				if it.Kind == "video" {
					icon = lucide.Film()
				}
				side := float32(30)
				p.Icon(icon, ui.Rect{X: imgR.X + (imgR.W-side)/2, Y: imgR.Y + (imgR.H-side)/2, W: side, H: side}, th.TextMuted.Alpha(.78))
			}
			if it.Kind == "video" {
				// A play mark alone: it says "video" without a word, and its
				// geometry is arithmetic, so no font or script can knock it off
				// centre. A label beside it had to be nudged by a factor
				// measured from the interface font, which broke as soon as the
				// user chose another one.
				g := videoBadgeGeometry(ui.Rect{X: imgR.X + 8, Y: imgR.Y + 8})
				p.Fill(g.Pill, s.RGBA(0, 0, 0, 150), g.Pill.H/2)
				p.Icon(lucide.Play(), g.Icon, s.RGBA(255, 255, 255, 240))
			}
		} else if it.Kind == archiveKind {
			// A container is drawn in the folder's visual family: the same tile
			// face, the same icon-with-label composition, its own icon. The
			// label says what the icon alone may not — a generic document
			// shape could be anything — while the card's caption underneath
			// carries the name.
			inner := th.SurfaceHover.Alpha(.78)
			if i == hover {
				inner = th.Surface.Alpha(.78)
			}
			p.Fill(imgR, inner, tileRadius)
			side := float32(44)
			iconY := imgR.Y + (imgR.H-side)/2 - 8
			p.Icon(lucide.FileArchive(), ui.Rect{X: imgR.X + (imgR.W-side)/2, Y: iconY, W: side, H: side}, th.Accent.Alpha(.86))
			label := "压缩包"
			text := shapeInterfaceText(p, label, 10.5, 500, 0)
			p.Text(text, imgR.X+(imgR.W-text.Width)/2, iconY+side+4, th.TextMuted.Alpha(.9))
		} else {
			p.Fill(imgR, th.SurfaceHover.Alpha(.72), tileRadius)
			ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(it.Name)), ".")
			if ext == "" {
				ext = "文件"
			}
			icon := lucide.File()
			side := float32(30)
			p.Icon(icon, ui.Rect{X: imgR.X + (imgR.W-side)/2, Y: imgR.Y + (imgR.H-side)/2 - 8, W: side, H: side}, th.TextMuted)
			text := shapeInterfaceText(p, ext, 12, 600, 0)
			p.Text(text, imgR.X+(imgR.W-text.Width)/2, imgR.Y+imgR.H/2+10, th.TextMuted)
		}
		captionY := imgR.Y + imgR.H + 8
		hasCaption := layout.Captions || it.Kind == "folder" || it.Kind == archiveKind
		if hasCaption && imgR.W > 14 {
			// Folder and archive cards name themselves whatever the caption
			// setting says: an unnamed tile that opens somewhere reads as a
			// dead end, and two archives differ only by their names.
			caption := ui.Rect{X: imgR.X + 7, Y: captionY, W: imgR.W - 14, H: 21}
			p.Clip(caption, 0, func() {
				color := th.Text.Alpha(.88)
				if selected {
					color = th.Accent
				}
				text := shapeInterfaceText(p, it.Name, 11, 400, caption.W)
				p.Text(text, caption.X, caption.Y, color)
			})
		} else if !hasCaption && i == hover && r.W > 36 {
			// With captions hidden the wall stays clean, but a hovered tile
			// still needs to say which file it is before it is opened.
			const padX, size, weight = float32(10), float32(11), 500
			// The whole name shows: the pill may grow past the tile, centred on
			// it, because a hovered tile is the one thing the eye is on and a
			// half name is no name. It still stays inside the gallery, and only
			// a name too long even for that is shortened.
			maxW := r.W - 16
			text := shapeInterfaceText(p, it.Name, size, weight, maxW-padX*2)
			pillW := min(text.Width+padX*2, maxW)
			// Centred on the tile, then clamped inside the gallery so a tile at
			// the edge does not push its name off screen.
			x := imgR.X + (imgR.W-pillW)/2
			if x < r.X+8 {
				x = r.X + 8
			}
			if right := r.X + r.W - 8; x+pillW > right {
				x = right - pillW
			}
			pill := ui.Rect{X: x, Y: imgR.Y + imgR.H - 34, W: max(0, pillW), H: 25}
			p.Fill(pill, s.RGBA(10, 10, 11, 176), 8)
			// The label is centred on the pill's ink, not its top edge: a
			// hand-tuned offset left it low once the font was pinned.
			p.Text(text, pill.X+padX, pill.Y+textCentreOffset(pill.H, text, size), s.RGBA(255, 255, 255, 240))
		}

		if imageTile {
			// Selection hugs the picture, not an invisible caption card.
			if selected {
				p.Border(imgR, th.Accent.Alpha(.92), 2, 8)
			}
		} else if borderWidth > 0 {
			p.Border(card, cardBorder, borderWidth, tileRadius)
		}
		if selected {
			badgeBase := card
			if imageTile {
				badgeBase = imgR
			}
			badge := ui.Rect{X: badgeBase.X + badgeBase.W - 28, Y: badgeBase.Y + 8, W: 22, H: 22}
			p.Fill(badge, th.Accent.Alpha(.88), 10)
			p.Icon(lucide.Check(), ui.Rect{X: badge.X + 6, Y: badge.Y + 6, W: 10, H: 10}, s.RGBA(255, 255, 255, 255))
		}
	}
}

func (a *App) moveGridSelection(tab *Tab, layout gridLayout, dx, dy float32) {
	cur := -1
	if tab.Anchor != "" {
		cur = tab.indexOf(tab.Anchor)
	}
	if cur < 0 {
		a.selectGridIndex(tab, layout, 0)
		return
	}
	if idx := layout.nearestFrom(cur, dx, dy); idx >= 0 {
		a.selectGridIndex(tab, layout, idx)
	}
}

// extendGridSelection grows the selection from its anchor to the tile one step
// away, entering multi-select on the way. The anchor stays put, so repeated
// Shift+arrow walks the run rather than dragging it along.
func (a *App) extendGridSelection(tab *Tab, layout gridLayout, dx, dy float32) {
	anchor := -1
	if tab.Anchor != "" {
		anchor = tab.indexOf(tab.Anchor)
	}
	if anchor < 0 {
		a.selectGridIndex(tab, layout, 0)
		return
	}
	// The step starts from the moving end of the run, not from the anchor:
	// stepping from the anchor twice would select the same neighbour again.
	edge := anchor
	if tab.MultiSelect && len(tab.Selected) > 1 {
		for i, it := range tab.Items {
			if tab.Selected[it.ID] && i != anchor {
				edge = i
			}
		}
	}
	next := layout.nearestFrom(edge, dx, dy)
	if next < 0 || next >= len(tab.Items) {
		return
	}
	tab.MultiSelect = true
	a.selectRangeKeepingAnchor(tab, tab.Items[next].ID)
}

// selectRangeKeepingAnchor selects the span between the anchor and to, without
// moving the anchor itself.
func (a *App) selectRangeKeepingAnchor(tab *Tab, toID string) {
	to := tab.indexOf(toID)
	from := tab.indexOf(tab.Anchor)
	if from < 0 || to < 0 {
		return
	}
	if from > to {
		from, to = to, from
	}
	tab.Selected = map[string]bool{}
	for i := from; i <= to; i++ {
		tab.Selected[tab.Items[i].ID] = true
	}
	a.refresh()
}

func (a *App) selectGridIndex(tab *Tab, layout gridLayout, idx int) {
	if idx < 0 || idx >= len(layout.Cells) || idx >= len(tab.Items) {
		return
	}
	it := tab.Items[idx]
	// Moving with the arrow keys replaces the selection, as it does in a file
	// list; Shift+arrow is handled separately and extends from the anchor.
	tab.Selected = map[string]bool{it.ID: true}
	tab.Anchor = it.ID
	_, cy := layout.center(idx)
	height := float32(700)
	if a.win != nil {
		if _, h := a.win.ContentSize(); h > 0 {
			height = float32(h)
		}
	}
	y := cy - height/2
	if y < 0 {
		y = 0
	}
	tab.Scroll.ScrollTo(0, y)
	a.refresh()
}

// badgeGeometry is where the video badge lands, shared by the painter and the
// tests. Its pill is a circle around the play mark: with no label to size
// against, the badge needs no text measurement at all.
type badgeGeometry struct {
	Pill ui.Rect
	Icon ui.Rect
}

// videoBadgeGeometry lays out the video badge at origin. The mark is centred
// in a round pill by plain arithmetic, so it cannot drift with the interface
// font, the display scale or the text direction.
func videoBadgeGeometry(origin ui.Rect) badgeGeometry {
	const side, iconSide = float32(24), float32(12)
	pill := ui.Rect{X: origin.X, Y: origin.Y, W: side, H: side}
	return badgeGeometry{
		Pill: pill,
		Icon: ui.Rect{
			X: pill.X + (side-iconSide)/2,
			Y: pill.Y + (side-iconSide)/2,
			W: iconSide,
			H: iconSide,
		},
	}
}
