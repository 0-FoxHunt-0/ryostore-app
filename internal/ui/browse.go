package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) browse(gtx layout.Context) layout.Dimensions {
	if a.query.Text() != a.lastQuery {
		a.lastQuery = a.query.Text()
		a.list.Position = layout.Position{}
	}
	a.ensureDiscoverCache()
	return layout.Stack{Alignment: layout.NE}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(a.categoryControls),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(a.discoverApps) == 0 && len(a.communityPromotions()) == 0 {
						return a.empty(gtx, "No matches", "Try a different name, category or source.")
					}
					return a.appGrid(gtx, a.discoverApps)
				}),
			)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !a.sourcesOpen {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Stack{Alignment: layout.NE}.Layout(gtx,
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					if a.sourceDismiss.Clicked(gtx) {
						a.sourcesOpen = false
					}
					return a.sourceDismiss.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} })
				}),
				layout.Stacked(a.sourcePopover),
			)
		}),
	)
}

func (a *App) sourcePopover(gtx layout.Context) layout.Dimensions {
	if !a.motionReduced() && !a.sourcePopoverMotion.IsZero() {
		t := float32(gtx.Now.Sub(a.sourcePopoverMotion)) / float32(took(200*time.Millisecond, sharedTheme.Motion.MenuIn))
		if t >= 1 {
			a.sourcePopoverMotion = time.Time{}
		} else {
			t = max(0, t)
			v := ease(t)
			dy := -int(float32(gtx.Dp(10)) * (1 - v))
			defer paint.PushOpacity(gtx.Ops, anim.EaseOutCubic(t)).Pop()
			defer op.Offset(image.Pt(0, dy)).Push(gtx.Ops).Pop()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	width := min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(340)))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	gtx.Constraints.Min.Y = 0
	a.sourceSurface.Clicked(gtx)
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		kit.OverlaySurface(gtx, sharedTheme, image.Rectangle{Max: size})
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return a.sourceSurface.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(heading(a.theme, unit.Sp(16), "Installation sources", colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
					layout.Rigid(a.sourceRail),
					layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dims := a.switchLine(gtx, &a.advanced, "Advanced sources")
						if a.advanced.Changed() {
							a.source = sourceAll
							a.invalidateDiscoverCache()
							a.refreshCatalogStats()
						}
						return dims
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
					layout.Rigid(label(a.theme, unit.Sp(11), "Compatible with this system. Esc to close.", colors.subtle).Layout),
				)
			})
		})
	})
}

// switchLine is a switch at the end of its words.
func (a *App) switchLine(gtx layout.Context, toggle *kit.Toggle, text string) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, label(a.theme, 13, text, colors.bright).Layout),
		layout.Rigid(layout.Spacer{Width: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, sharedTheme) }),
	)
	call := record.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(text).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}

func (a *App) categoryControls(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(18)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				cats := a.discoverCats
				if !a.moreCategories {
					var selected []string
					for _, wanted := range []string{"All", "Development", "Graphics", "Gaming"} {
						for _, cat := range cats {
							if strings.EqualFold(cat, wanted) {
								selected = append(selected, cat)
								break
							}
						}
					}
					cats = selected
				}
				gtx.Constraints.Max.Y = gtx.Dp(unit.Dp(38))
				return a.browseCatTabStrip(gtx, cats)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.moreCategoriesButton.Clicked(gtx) {
					a.moreCategories = !a.moreCategories
				}
				return small(a.theme, &a.moreCategoriesButton, choose(a.moreCategories, "Fewer", "More categories"), false)(gtx)
			}),
		)
	})
}

func (a *App) browseCatTabStrip(gtx layout.Context, cats []string) layout.Dimensions {
	if len(cats) == 0 {
		return layout.Dimensions{}
	}
	choose := func(cat string) {
		if !strings.EqualFold(a.category, cat) {
			a.category = cat
			a.list.Position = layout.Position{}
			a.browseCatMotion = gtx.Now
		}
	}
	if !engraved() {
		selected := max(0, slices.IndexFunc(cats, func(cat string) bool { return strings.EqualFold(a.category, cat) }))
		return a.choiceChips(gtx, "categories", cats, nil, selected, func(i int) { choose(cats[i]) })
	}
	type measuredCat struct {
		call        op.CallOp
		left, width int
		height      int
		hovered     bool
		active      bool
	}
	measured := make([]measuredCat, len(cats))
	x := 0
	gap := gtx.Dp(6)
	maxH := 0
	activeLeft, activeRight := 0, 0
	foundActive := false

	for i, cat := range cats {
		if a.categoryButtons[cat] == nil {
			a.categoryButtons[cat] = new(kit.Click)
		}
		click := a.categoryButtons[cat]
		if click.Clicked(gtx) {
			choose(cat)
			gtx.Execute(op.InvalidateCmd{})
		}
		active := strings.EqualFold(a.category, cat)
		hovered := lit(gtx, click)
		fg := colors.subtle
		if active {
			fg = colors.accent
		} else if hovered {
			fg = colors.bright
		}
		rec := op.Record(gtx.Ops)
		tabGTX := gtx
		tabGTX.Constraints.Min = image.Point{}
		dims := click.Layout(tabGTX, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 12, cat, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
		call := rec.Stop()
		measured[i] = measuredCat{
			call:    call,
			left:    x,
			width:   dims.Size.X,
			height:  dims.Size.Y,
			hovered: hovered,
			active:  active,
		}
		if dims.Size.Y > maxH {
			maxH = dims.Size.Y
		}
		if active {
			activeLeft = x
			activeRight = x + dims.Size.X
			foundActive = true
		}
		x += dims.Size.X
		if i < len(cats)-1 {
			x += gap
		}
	}

	return a.categoryList.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		for _, m := range measured {
			bounds := image.Rect(m.left, 0, m.left+m.width, maxH)
			cut := min(gtx.Dp(6), min(bounds.Dx(), bounds.Dy())/2)
			bg := colors.surface
			if m.hovered && !m.active {
				bg = colors.surface2
			}
			kit.Fill(gtx, sharedTheme, bounds, cut, bg)
			kit.Stroke(gtx, sharedTheme, bounds, cut, max(1, gtx.Dp(1)), colors.line)
		}
		if foundActive && maxH > 0 {
			a.browseCatTabSel.draw(gtx, float32(activeLeft), float32(activeRight), maxH, a.motionReduced())
		}
		for _, m := range measured {
			off := op.Offset(image.Pt(m.left, max(0, (maxH-m.height)/2))).Push(gtx.Ops)
			m.call.Add(gtx.Ops)
			off.Pop()
		}
		return layout.Dimensions{Size: image.Pt(x, maxH)}
	})
}
