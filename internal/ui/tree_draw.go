package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// The measures of Ryoku Settings' tree (ryoku/hub/quickshell/components/nav).
const (
	treeFolderHeight = unit.Dp(34)
	treeRowHeight    = unit.Dp(30)
	treeGuide        = unit.Dp(16)
	treeIndent       = unit.Dp(26)
)

func (a *App) navGroupProgress(gtx layout.Context, id string, open bool) float32 {
	if a.navGroupMotion == nil {
		a.navGroupMotion = map[string]*anim.Tween{}
	}
	tween := a.navGroupMotion[id]
	if tween == nil {
		tween = &anim.Tween{Ease: ease}
		a.navGroupMotion[id] = tween
	}
	tween.Duration = took(220*time.Millisecond, sharedTheme.Motion.Unfold)
	target := choose[float32](open, 1, 0)
	tween.Set(gtx, target)
	if a.motionReduced() {
		return target
	}
	return tween.Value(gtx)
}

// animatedMarketNavigation is the sidebar's list while folders open and close.
func (a *App) animatedMarketNavigation(gtx layout.Context, rail bool) []animatedNavRow {
	return a.treeLines(rail, func(id string, open bool) float32 { return a.navGroupProgress(gtx, id, open) })
}

func (a *App) navClick(id string) *kit.Click {
	if a.navButtons == nil {
		a.navButtons = map[string]*kit.Click{}
	}
	click := a.navButtons[id]
	if click == nil {
		click = new(kit.Click)
		a.navButtons[id] = click
	}
	return click
}

// treeStep is where a key takes the focus from line from, and whether it opens
// or shuts the folder there. -1 is the search field above the tree.
func treeStep(rows []marketNav, from int, k key.Name) (to int, open, shut bool) {
	row := rows[from]
	switch k {
	case key.NameUpArrow:
		return from - 1, false, false
	case key.NameDownArrow:
		return min(from+1, len(rows)-1), false, false
	case key.NameHome:
		return 0, false, false
	case key.NameEnd:
		return len(rows) - 1, false, false
	case key.NameRightArrow:
		if row.heading && !row.expanded {
			return from, true, false
		}
		if row.heading {
			return from + 1, false, false
		}
	case key.NameLeftArrow:
		if row.heading {
			return from, false, row.expanded
		}
		for i := from; row.depth > 0 && i >= 0; i-- {
			if rows[i].heading {
				return i, false, false
			}
		}
	}
	return from, false, false
}

// treeKeys lets the arrows walk the tree. It returns the line that took the
// focus, or -1.
func (a *App) treeKeys(gtx layout.Context, rows []marketNav) int {
	moved := -1
	for i, row := range rows {
		focus := &a.navClick(row.id).Clickable
		for {
			e, ok := gtx.Event(key.Filter{Focus: focus, Name: key.NameUpArrow}, key.Filter{Focus: focus, Name: key.NameDownArrow},
				key.Filter{Focus: focus, Name: key.NameLeftArrow}, key.Filter{Focus: focus, Name: key.NameRightArrow},
				key.Filter{Focus: focus, Name: key.NameHome}, key.Filter{Focus: focus, Name: key.NameEnd})
			if !ok {
				break
			}
			press, ok := e.(key.Event)
			if !ok || press.State != key.Press {
				continue
			}
			to, open, shut := treeStep(rows, i, press.Name)
			switch {
			case open && a.narrowRail:
				a.openTreeOver(row.id)
			case open, shut:
				a.toggleFolder(row.id)
			case to < 0:
				a.focusSearch(gtx)
			case to != i:
				moved = to
				gtx.Execute(key.FocusCmd{Tag: &a.navClick(rows[to].id).Clickable})
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	return moved
}

// openTreeOver opens the whole sidebar from the narrow rail, at one folder.
func (a *App) openTreeOver(folder string) {
	a.collapsed, a.navigationExpanded = false, true
	a.openFolder = folder
}

func (a *App) marketNavRows(gtx layout.Context, compact bool) layout.Dimensions {
	a.syncMotion()
	a.narrowRail = compact
	a.navigationList.Axis = layout.Vertical
	type visibleNavRow struct {
		animatedNavRow
		baseHeight, height int
	}
	var rows []visibleNavRow
	folding := false
	offsets := []int{0}
	lines := a.animatedMarketNavigation(gtx, compact)
	navs := make([]marketNav, len(lines))
	for i, line := range lines {
		navs[i] = line.nav
	}
	focused := a.treeKeys(gtx, navs)
	for _, r := range lines {
		base := gtx.Dp(choose(compact, 44, choose(r.nav.depth == 0, treeFolderHeight, treeRowHeight)))
		if !engraved() {
			base = gtx.Dp(unit.Dp(sharedTheme.Spec().Size.NavHeight)) + gtx.Dp(2)
		}
		height := base
		if r.scale < 0.999 {
			folding = true
			height = int(math.Round(float64(base) * float64(r.scale)))
		}
		if height <= 0 {
			continue
		}
		rows = append(rows, visibleNavRow{r, base, height})
		offsets = append(offsets, offsets[len(offsets)-1]+height)
	}
	if focused >= 0 && focused < len(rows) {
		pos := &a.navigationList.Position
		top, view := offsets[min(pos.First, len(rows))]+pos.Offset, gtx.Constraints.Max.Y
		if offsets[focused] < top {
			pos.First, pos.Offset = focused, 0
		} else if offsets[focused+1] > top+view {
			pos.First, pos.Offset = 0, offsets[focused+1]-view
		}
		pos.BeforeEnd = true
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		for i, row := range rows {
			if !row.nav.selected {
				continue
			}
			first := min(max(a.navigationList.Position.First, 0), len(rows))
			scroll := offsets[first] + a.navigationList.Position.Offset
			left := 0
			if engraved() && row.nav.depth > 0 {
				left = gtx.Dp(treeIndent)
			}
			bottom := offsets[i+1]
			if !engraved() {
				bottom -= gtx.Dp(2)
			}
			// while folders move under it the mark stays on its row
			a.navSelection.draw(gtx, left, float32(offsets[i]), float32(bottom), scroll, folding || a.motionReduced())
			break
		}
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return a.scrollList(gtx, &a.navigationList, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
			entry := rows[index]
			click := a.navClick(entry.nav.id)
			if entry.scale >= 0.5 && click.Clicked(gtx) {
				if entry.nav.heading && compact {
					a.openTreeOver(entry.nav.id)
				} else if entry.nav.heading {
					a.toggleFolder(entry.nav.id)
				} else {
					a.openTreeRow(entry.nav.row)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			size := image.Pt(gtx.Constraints.Max.X, entry.height)
			rowGTX := gtx
			rowGTX.Constraints = layout.Exact(image.Pt(size.X, entry.baseHeight))
			if !engraved() {
				rowGTX.Constraints = layout.Exact(image.Pt(size.X, entry.baseHeight-gtx.Dp(2)))
			}
			if entry.scale < 0.999 {
				defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
				defer paint.PushOpacity(gtx.Ops, entry.scale*entry.scale).Pop()
				defer op.Offset(image.Pt(0, -int(float32(entry.baseHeight-entry.height)*0.25))).Push(gtx.Ops).Pop()
			}
			a.treeRow(rowGTX, click, entry.animatedNavRow, compact)
			return layout.Dimensions{Size: size}
		})
	})
}

func (a *App) navRowHoverLean(gtx layout.Context, id string, lit bool) int {
	if a.motionReduced() {
		return 0
	}
	if a.navHoverLean == nil {
		a.navHoverLean = map[string]*anim.Tween{}
	}
	tw := a.navHoverLean[id]
	if tw == nil {
		tw = &anim.Tween{Duration: 180 * time.Millisecond, Ease: ease}
		a.navHoverLean[id] = tw
	}
	tw.Set(gtx, choose[float32](lit, 1, 0))
	return int(math.Round(float64(gtx.Dp(2)) * float64(tw.Value(gtx))))
}

// treeRow draws one line: a folder as number, name, leader, gloss and count, a
// page as a name hung on its folder's guide. The other styles draw navRow.
func (a *App) treeRow(gtx layout.Context, click *kit.Click, line animatedNavRow, compact bool) layout.Dimensions {
	row := line.nav
	if !engraved() {
		return a.navRow(gtx, click, navRowSpec{
			id: row.id, title: row.title, count: choose(row.heading, "", row.trailing), creator: row.creator, compact: compact, selected: row.selected,
			leaf: row.depth > 0, folds: row.heading, dot: row.dot, turn: line.expandProgress, marked: true,
		})
	}
	size := gtx.Constraints.Max
	hovered := lit(gtx, click)
	on := row.selected || row.heading && (row.holds || row.expanded)
	ink, quiet := colors.bright, colors.dim
	switch {
	case row.selected:
		ink, quiet = colors.accent, colors.accent
	case on:
		quiet = colors.accent
	case row.depth > 0 && !hovered:
		ink = colors.subtle
	}
	lean := 0
	if !compact {
		lean = a.navRowHoverLean(gtx, row.id, hovered && !row.selected)
	}
	hair := max(1, gtx.Dp(1))
	left := 0
	if row.depth > 0 {
		left = gtx.Dp(treeIndent)
		guide := blendColor(colors.rail, choose(row.holds, colors.accent, colors.subtle), choose(row.holds, 0.45, 0.23))
		x, middle := gtx.Dp(treeGuide), size.Y/2
		paint.FillShape(gtx.Ops, guide, clip.Rect(image.Rect(x, 0, x+hair, choose(row.last, middle, size.Y))).Op())
		paint.FillShape(gtx.Ops, chooseColor(row.selected, colors.accent, guide), clip.Rect(image.Rect(x, middle, x+gtx.Dp(8), middle+hair)).Op())
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(row.title).Add(gtx.Ops)
		semantic.SelectedOp(row.selected).Add(gtx.Ops)
		if hovered {
			wash := chooseColor(row.selected, blendColor(colors.rail, colors.accent, 0.12), colors.surface2)
			kit.Fill(gtx, sharedTheme, image.Rect(left, 0, size.X, size.Y), gtx.Dp(8), wash)
		}
		// place draws w at x in the middle of the line and returns its width
		place := func(x, room int, w layout.Widget) int {
			if room <= 0 {
				return 0
			}
			ctx := gtx
			ctx.Constraints = layout.Constraints{Max: image.Pt(room, size.Y)}
			rec := op.Record(gtx.Ops)
			d := w(ctx)
			call := rec.Stop()
			defer op.Offset(image.Pt(x, (size.Y-d.Size.Y)/2)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			return d.Size.X
		}
		// ends draws w against the line's end and returns where it starts
		ends := func(end int, w layout.Widget) int {
			ctx := gtx
			ctx.Constraints = layout.Constraints{Max: image.Pt(max(0, end), size.Y)}
			rec := op.Record(gtx.Ops)
			d := w(ctx)
			call := rec.Stop()
			defer op.Offset(image.Pt(end-d.Size.X, (size.Y-d.Size.Y)/2)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			return end - d.Size.X
		}
		icon := func(id string, edge unit.Dp, turn float32) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(edge)
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				middle := f32.Pt(float32(side)/2, float32(side)/2)
				defer op.Affine(f32.Affine2D{}.Rotate(middle, turn*math.Pi/2)).Push(gtx.Ops).Pop()
				return navIcon(gtx, id, chooseColor(compact || row.heading && hovered, ink, quiet))
			}
		}
		if compact {
			side := gtx.Dp(22)
			place((size.X-side)/2, side, icon(row.id, 22, 0))
			if row.dot {
				a.treeDot(gtx, image.Pt((size.X+side)/2, (size.Y-side)/2))
			}
			return layout.Dimensions{Size: size}
		}
		end := size.X - gtx.Dp(10)
		if row.dot {
			a.treeDot(gtx, image.Pt(end-gtx.Dp(4), size.Y/2))
			end -= gtx.Dp(16)
		} else if row.trailing != "" {
			end = ends(end, monoLabel(a.theme, 10, row.trailing, chooseColor(row.lit, colors.accent, colors.dim)).Layout) - gtx.Dp(8)
		}
		if row.depth > 0 {
			x := left + gtx.Dp(8) + lean
			if row.creator != "" {
				x += place(x, end-x, func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, row.creator, 18) }) + gtx.Dp(8)
			}
			name := label(a.theme, 13, row.title, ink)
			if row.selected {
				name = mediumLabel(a.theme, 13, row.title, ink)
			}
			name.MaxLines = 1
			place(x, end-x, name.Layout)
			return layout.Dimensions{Size: size}
		}
		if row.heading {
			place(gtx.Dp(8), gtx.Dp(16), icon("expand", 16, line.expandProgress))
		}
		x := gtx.Dp(28) + lean
		x += place(x, end-x, monoMediumLabel(a.theme, 10, row.numeral, quiet).Layout) + gtx.Dp(9)
		if row.gloss != "" && desktopLook.Gloss {
			end = ends(end, jpLabel(a.theme, 11, row.gloss, quiet).Layout) - gtx.Dp(8)
		}
		style := sharedTheme.T.Group
		x += place(x, end-x, func(gtx layout.Context) layout.Dimensions {
			return kit.LayoutSpacedCaps(gtx, sharedTheme, style, ink, 1.2, row.title)
		}) + gtx.Dp(9)
		if end-x > gtx.Dp(6) {
			leader := blendColor(colors.rail, colors.subtle, choose(hovered || row.expanded, 0.45, 0.23))
			paint.FillShape(gtx.Ops, leader, clip.Rect(image.Rect(x, size.Y/2, end, size.Y/2+hair)).Op())
		}
		return layout.Dimensions{Size: size}
	})
}

// treeDot marks a shut folder that holds something to act on.
func (a *App) treeDot(gtx layout.Context, middle image.Point) {
	r := gtx.Dp(4)
	box := image.Rectangle{Min: middle.Sub(image.Pt(r, r)), Max: middle.Add(image.Pt(r, r))}
	if engraved() {
		kit.Fill(gtx, sharedTheme, box, r, colors.accent)
		return
	}
	paint.FillShape(gtx.Ops, colors.accent, clip.Ellipse(box).Op(gtx.Ops))
}
