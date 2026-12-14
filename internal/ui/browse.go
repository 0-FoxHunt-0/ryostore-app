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
	facts := pageFacts{count: thousands(a.discoverCount) + choose(a.discoverCount == 1, " app", " apps"), controls: []layout.Widget{a.sourcesButton, a.categoryMenu()}}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.pageHead(gtx, facts) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Stack{}.Layout(gtx,
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = gtx.Constraints.Max
					if len(a.discoverApps) == 0 && len(a.communityPromotions()) == 0 {
						return a.empty(gtx, "No matches", "Try a different category or source.")
					}
					return a.appGrid(gtx, a.discoverApps)
				}),
				layout.Stacked(func(gtx layout.Context) layout.Dimensions {
					if !a.sourcesOpen {
						return layout.Dimensions{}
					}
					if a.sourceDismiss.Clicked(gtx) {
						a.sourcesOpen = false
					}
					a.sourceDismiss.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} })
					return a.sourcePopover(gtx)
				}),
			)
		}),
	)
}

func (a *App) sourcesButton(gtx layout.Context) layout.Dimensions {
	if a.filtersButton.Clicked(gtx) {
		a.sourcesOpen = !a.sourcesOpen
		if a.sourcesOpen {
			a.sourcePopoverMotion = gtx.Now
		}
	}
	return button(a.theme, &a.filtersButton, "Sources", false).Layout(gtx)
}

func (a *App) categoryMenu() layout.Widget {
	cats := a.discoverCats
	at := slices.IndexFunc(cats, func(cat string) bool { return strings.EqualFold(a.category, cat) })
	if at < 0 {
		cats, at = append(slices.Clone(cats), a.category), len(cats)
	}
	labels := slices.Clone(cats)
	for i, cat := range labels {
		if cat == "All" {
			labels[i] = "Every category"
		}
	}
	return a.picker(&a.categoryPicker, 210, labels, at, func(i int) {
		a.category = cats[i]
		a.list.Position = layout.Position{}
		a.motionStart = time.Now()
	})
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
