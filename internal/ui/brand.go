package ui

import (
	"bytes"
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

var ryokuMark = func() paint.ImageOp {
	data, err := officialIcons.ReadFile("assets/ryoku-mark.png")
	if err != nil {
		panic(err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return paint.NewImageOp(img)
}()

func (a *App) anyNavGroupOpen() bool {
	for _, g := range a.marketNavGroups() {
		if g.head.expanded {
			return true
		}
	}
	return false
}

func (a *App) collapseAllNavGroups() {
	if a.collapsedGroups == nil {
		a.collapsedGroups = map[string]bool{}
	}
	for _, id := range []string{"group:custom", "group:software", "group:library"} {
		a.collapsedGroups[id] = true
	}
	a.moreDesktopCategories = false
}

func (a *App) brand(gtx layout.Context, compact bool) layout.Dimensions {
	mark := func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp("Ryoku").Add(gtx.Ops)
		gtx.Constraints.Min = image.Pt(gtx.Dp(unit.Dp(26)), gtx.Dp(unit.Dp(26)))
		gtx.Constraints.Max = gtx.Constraints.Min
		return surface(gtx, color.NRGBA{R: 12, G: 13, B: 16, A: 255}, color.NRGBA{}, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(2)).Layout(gtx, widget.Image{Src: ryokuMark, Fit: widget.Contain, Position: layout.Center}.Layout)
		})
	}
	if compact {
		return layout.Center.Layout(gtx, mark)
	}
	anyOpen := a.anyNavGroupOpen()
	if anyOpen && a.collapseAllBtn.Clicked(gtx) {
		a.collapseAllNavGroups()
	}
	btnColor := colors.dim
	if anyOpen {
		btnColor = colors.subtle
		if a.collapseAllBtn.Hovered() {
			btnColor = colors.bright
		}
	}
	return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(mark),
			layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(heading(a.theme, unit.Sp(14), choose(engraved(), "RYOSTORE", "Ryostore"), colors.bright).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !desktopLook.Gloss || !engraved() {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(7)}.Layout(gtx, jpLabel(a.theme, unit.Sp(11), "商店", colors.dim).Layout)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !anyOpen {
					gtx = gtx.Disabled()
				}
				return a.collapseAllBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.LabelOp("Collapse all sections").Add(gtx.Ops)
					side := gtx.Dp(28)
					gtx.Constraints = layout.Exact(image.Pt(side, side))
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						iconSide := gtx.Dp(18)
						gtx.Constraints = layout.Exact(image.Pt(iconSide, iconSide))
						return navIcon(gtx, "collapse-all", btnColor)
					})
				})
			}),
		)
	})
}
