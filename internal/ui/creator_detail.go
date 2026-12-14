package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

const creatorPageSize = 12

// creatorItem is one submission: an application, which is drawn as a square
// tile, or one customisation, which keeps the media card it has everywhere
// else so its pictures are not cropped. group is what the filter chips match.
type creatorItem struct {
	key, group, name string
	app              *model.Application
	entry            *desktopcatalog.Entry
}

func (a *App) creatorItems(p creatorProfile, query string) []creatorItem {
	var items []creatorItem
	for _, app := range p.apps {
		if query != "" && !strings.Contains(app.SearchText(), query) {
			continue
		}
		app := app
		items = append(items, creatorItem{key: "app:" + app.ID, group: "apps", name: app.Name, app: &app})
	}
	all := append(append([]desktopcatalog.Entry(nil), p.desktop...), p.components...)
	for _, e := range desktopcatalog.Filter(all, "", query) {
		e := e
		items = append(items, creatorItem{key: e.ID(), group: e.Category, name: e.Name, entry: &e})
	}
	return items
}

// creatorTile is an application as a square tile.
func (a *App) creatorTile(gtx layout.Context, it creatorItem) layout.Dimensions {
	app := *it.app
	click := a.desktopClickable("creator-tile:" + it.key)
	if click.Clicked(gtx) {
		a.openDetail(app)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := withAlpha(colors.line, 160)
	if lit(gtx, click) {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(it.name + ", Application").Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return a.hoverLift(gtx, "ctile:"+it.key, click, func(gtx layout.Context) layout.Dimensions {
			return cardSurface(gtx, colors.surface, border, 8, 8, 18, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					side := gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(side, side))
							defer artClip(gtx, image.Pt(side, side)).Push(gtx.Ops).Pop()
							fill(gtx, colors.surface2)
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.applicationIcon(gtx, app, unit.Dp(float32(side)/max(gtx.Metric.PxPerDp, 1)*0.42))
							})
						}),
						layout.Rigid(layout.Spacer{Height: 10}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := heading(a.theme, 14, it.name, colors.bright)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := monoLabel(a.theme, 10, "Application", colors.subtle)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
					)
				})
			})
		})
	})
}

// creatorChip is a filter in the group row: quiet at rest, the accent when it
// is the one shown.
func (a *App) creatorChip(gtx layout.Context, id, text string, count int, on bool) layout.Dimensions {
	click := a.desktopClickable("creator-chip:x:" + id)
	if click.Clicked(gtx) {
		a.creatorFilter, a.creatorShown = id, creatorPageSize
		gtx.Execute(op.InvalidateCmd{})
	}
	bg, edge, ink := color.NRGBA{}, withAlpha(colors.line, 160), colors.subtle
	switch {
	case on:
		bg, edge, ink = colors.accent, colors.accent, colors.accentInk
	case lit(gtx, click):
		edge, ink = colors.accent, colors.bright
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(fmt.Sprintf("%s, %d", text, count)).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return cardSurface(gtx, bg, edge, 6, 6, 6, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := monoMediumLabel(a.theme, 11, fmt.Sprintf("%s  %02d", text, count), ink)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
	})
}

func (a *App) creatorDetail(gtx layout.Context, profiles []creatorProfile, query string) []layout.Widget {
	p := creatorProfile{name: a.creatorName}
	for _, profile := range profiles {
		if creatorKey(profile.name) == a.creatorSelected {
			p = profile
			break
		}
	}
	items := a.creatorItems(p, query)
	counts := map[string]int{}
	for _, it := range items {
		counts[it.group]++
	}
	if a.creatorShown <= 0 {
		a.creatorShown = creatorPageSize
	}
	if a.creatorFilter != "" && counts[a.creatorFilter] == 0 {
		a.creatorFilter = ""
	}
	var shown []creatorItem
	for _, it := range items {
		if a.creatorFilter == "" || it.group == a.creatorFilter {
			shown = append(shown, it)
		}
	}
	more := max(0, len(shown)-a.creatorShown)
	if more > 0 {
		shown = shown[:a.creatorShown]
	}

	var rows []layout.Widget
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		back := a.desktopPlaque("creators:back")
		gh := a.desktopPlaque("creator-github-head:" + creatorKey(p.name))
		if back.Clicked(gtx) {
			a.navigate(viewCreators)
			gtx.Execute(op.InvalidateCmd{})
		}
		if gh.Clicked(gtx) {
			openLink(creatorGitHubURL(p.name))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(button(a.theme, back, "←  All creators", false).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(button(a.theme, gh, "GitHub  ↗", false).Layout),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 18}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 72) }),
					layout.Rigid(layout.Spacer{Width: 16}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(heading(a.theme, 28, p.name, colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 6}.Layout),
							layout.Rigid(monoLabel(a.theme, 12, fmt.Sprintf("%s  ·  %s  ·  %d add-ons", submissions(p.total()), plural(len(p.apps), "app"), p.addons()), colors.subtle).Layout),
						)
					}),
				)
			}),
		)
	})

	if len(items) == 0 {
		return append(rows, func(gtx layout.Context) layout.Dimensions {
			return a.empty(gtx, "No matching submissions", "Try a different search or turn on the relevant source in Settings.")
		})
	}

	type chip struct{ id, text string }
	chips := []chip{{"", "All"}}
	if counts["apps"] > 0 {
		chips = append(chips, chip{"apps", "Apps"})
	}
	for _, c := range desktopcatalog.Categories {
		if counts[c.ID] > 0 {
			chips = append(chips, chip{c.ID, c.Label})
		}
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		if !engraved() {
			labels, tally, selected := make([]string, len(chips)), make([]int, len(chips)), 0
			for i, c := range chips {
				labels[i], tally[i] = c.text, counts[c.id]
				if c.id == a.creatorFilter {
					selected = i
				}
			}
			tally[0] = len(items)
			return layout.Inset{Top: 4, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.choiceChips(gtx, "creator", labels, tally, selected, func(i int) {
					a.creatorFilter, a.creatorShown = chips[i].id, creatorPageSize
				})
			})
		}
		var children []layout.Widget
		for _, c := range chips {
			c := c
			n := len(items)
			if c.id != "" {
				n = counts[c.id]
			}
			children = append(children, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.creatorChip(gtx, c.id, c.text, n, a.creatorFilter == c.id)
				})
			})
		}
		return wrapRow(gtx, children)
	})

	// a row holds one kind of tile: applications are square and a few more to
	// a row, customisations are the media cards of the rest of the store
	appCols := max(1, min(4, gtx.Constraints.Max.X/gtx.Dp(200)))
	entryCols := max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
	for start := 0; start < len(shown); {
		isApp := shown[start].app != nil
		cols := choose(isApp, appCols, entryCols)
		end := start
		for end < len(shown) && end-start < cols && (shown[end].app != nil) == isApp {
			end++
		}
		batch := shown[start:end]
		start = end
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, cols)
			for i := 0; i < cols; i++ {
				i := i
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if i >= len(batch) {
						return layout.Dimensions{}
					}
					if batch[i].entry != nil {
						return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.desktopTile(gtx, *batch[i].entry) })
					}
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.creatorTile(gtx, batch[i]) })
				}))
			}
			return layout.Flex{Alignment: layout.Start}.Layout(gtx, children...)
		})
	}
	if more > 0 {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			click := a.desktopPlaque("creator-more")
			if click.Clicked(gtx) {
				a.creatorShown += creatorPageSize
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Center.Layout(gtx, button(a.theme, click, fmt.Sprintf("Show %d more", more), false).Layout)
		})
	}
	return rows
}

// wrapRow lays widgets left to right at their own size, centred on their line,
// and starts a new line when the next one would pass the right edge.
func wrapRow(gtx layout.Context, widgets []layout.Widget) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	type placed struct {
		call    op.CallOp
		x, tall int
	}
	var line []placed
	x, y, height, width := 0, 0, 0, 0
	flush := func() {
		for _, p := range line {
			off := op.Offset(image.Pt(p.x, y+(height-p.tall)/2)).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			off.Pop()
		}
		y += height
		line, x, height = nil, 0, 0
	}
	for _, w := range widgets {
		rec := op.Record(gtx.Ops)
		d := w(gtx)
		call := rec.Stop()
		if x > 0 && x+d.Size.X > gtx.Constraints.Max.X {
			flush()
		}
		line = append(line, placed{call, x, d.Size.Y})
		x += d.Size.X
		height, width = max(height, d.Size.Y), max(width, x)
	}
	flush()
	return layout.Dimensions{Size: image.Pt(width, y)}
}
