package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func (a *App) officialShowcaseApps() []model.Application {
	return a.curatedApps([]string{"ryoku:ryotunes", "ryoku:ryoport", "ryoku:qmk-hid"})
}

func (a *App) officialShowcase(gtx layout.Context) layout.Dimensions {
	apps := a.officialShowcaseApps()
	if len(apps) == 0 {
		return layout.Dimensions{}
	}
	feature := apps[0]
	click := a.desktopPlaque("showcase:official")
	if click.Clicked(gtx) {
		a.openDetail(feature)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			size := image.Pt(width, min(gtx.Dp(270), max(gtx.Dp(210), width*3/10)))
			gtx.Constraints = layout.Exact(size)
			return mediaSurface(gtx, colors.surface2, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
				a.loadLocalPreview(feature.ID)
				if art, ok := a.screenshot(feature.ID, 0); ok {
					w := size.X * 70 / 100
					deferClip := clip.Rect{Max: size}.Push(gtx.Ops)
					off := op.Offset(image.Pt(size.X-w, 0)).Push(gtx.Ops)
					ctx := gtx
					ctx.Constraints = layout.Exact(image.Pt(w, size.Y))
					widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(ctx)
					off.Pop()
					deferClip.Pop()
				}
				featherScrim(gtx, size, colors.surface2, 0.32, 0.92, false)
				featherScrim(gtx, size, withAlpha(colors.bg, 120), 0, 0.95, true)
				layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Constraints{Max: image.Pt(min(size.X, gtx.Dp(430)), size.Y)}
					return layout.Inset{Left: 22, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !engraved() {
									return layout.Dimensions{}
								}
								return layout.Inset{Bottom: 10}.Layout(gtx, monoMediumLabel(a.theme, 11, "HYPERION", colors.accent).Layout)
							}),
							layout.Rigid(heading(a.theme, 30, "Built for Ryoku", colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 8}.Layout),
							layout.Rigid(label(a.theme, 13, "Official applications, built for the desktop.", colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 14}.Layout),
							layout.Rigid(button(a.theme, click, "Explore "+feature.Name, engraved()).Layout),
						)
					})
				})
				drawCornerTicks(gtx, size, colors.strong)
				return layout.Dimensions{Size: size}
			})
		}),
		layout.Rigid(layout.Spacer{Height: choose(engraved(), unit.Dp(8), 20)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, "Ryoku applications", "")
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.appTiles(gtx, apps)
		}),
	)
}
