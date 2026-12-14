package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func listingHeroSize(gtx layout.Context) image.Point {
	width := gtx.Constraints.Max.X
	return image.Pt(width, (width*9+8)/16)
}

func (a *App) listingHero(gtx layout.Context, id, name, creator, version string, count int, slide func(layout.Context, int, widget.Fit) layout.Dimensions, controls ...layout.Widget) layout.Dimensions {
	size := listingHeroSize(gtx)
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{}
	}
	a.galleryIndex = max(0, min(a.galleryIndex, count-1))
	if count > 1 {
		if a.galleryPrevious.Clicked(gtx) {
			a.setGalleryIndex(a.galleryIndex-1, count, gtx.Now)
		}
		if a.galleryNext.Clicked(gtx) {
			a.setGalleryIndex(a.galleryIndex+1, count, gtx.Now)
		}
	}
	fit := widget.Fill
	gtx.Constraints = layout.Exact(size)
	return surface(gtx, colors.surface2, color.NRGBA{}, 0, func(gtx layout.Context) layout.Dimensions {
		draw := func(index int) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
				return slide(gtx, index, fit)
			}
		}
		a.gallerySlide(gtx, draw(max(0, min(a.galleryFrom, count-1))), draw(a.galleryIndex))
		// The scrim is darkest at the lower edge, leaving the upper artwork intact.
		featherScrim(gtx, size, color.NRGBA{A: 170}, 0.01, 0.25, true)
		white := color.NRGBA{R: 250, G: 248, B: 244, A: 255}
		meta := color.NRGBA{R: 224, G: 221, B: 215, A: 255}
		layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				if count > 1 {
					gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-heroCarouselWidth(gtx, size.X, count)-gtx.Dp(8))
				}
				titleSize := 34
				if size.X < gtx.Dp(520) {
					titleSize = 22
				}
				title := heading(a.theme, unit.Sp(titleSize), name, white)
				title.MaxLines = 1
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title.Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.heroAttribution(gtx, id, creator, version, meta)
				}))
			})
		})
		layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Top: 12, Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{}
				if len(controls) > 0 && controls[0] != nil {
					children = append(children, layout.Rigid(controls[0]))
				}
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }))

				if len(controls) > 1 && controls[1] != nil {
					children = append(children, layout.Rigid(layout.Spacer{Width: 8}.Layout), layout.Rigid(controls[1]))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})

		if count > 1 {
			layout.SE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Inset{Right: 16, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.heroCarousel(gtx, id, size.X, count, white)
				})
			})
		}
		return layout.Dimensions{Size: size}
	})
}

func heroCarouselWidth(gtx layout.Context, width, count int) int {
	if width < gtx.Dp(520) || count > 8 {
		return gtx.Dp(144)
	}
	return gtx.Dp(unit.Dp(100 + 24*count))
}

func (a *App) heroCarousel(gtx layout.Context, id string, width, count int, ink color.NRGBA) layout.Dimensions {
	size := image.Pt(heroCarouselWidth(gtx, width, count), gtx.Dp(48))
	gtx.Constraints = layout.Exact(size)
	arrow := func(click *kit.Click, icon, name string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(40), gtx.Dp(40)))
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(name).Add(gtx.Ops)
				fg := ink
				if lit(gtx, click) {
					fg = colors.accent
					kit.FillPart(gtx, sharedTheme, image.Rectangle{Max: gtx.Constraints.Min}, choose(engraved(), 5, sharedTheme.Spec().Corner.IconButton), color.NRGBA{R: 255, G: 255, B: 255, A: 28})
				}
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
					return iconFor(icon, false).Layout(gtx, fg)
				})
			})
		}
	}
	return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(arrow(&a.galleryPrevious, "collapse", "Previous screenshot")),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if width < gtx.Dp(520) || count > 8 {
					return layout.Center.Layout(gtx, monoLabel(a.theme, 11, fmt.Sprintf(choose(engraved(), "%02d / %02d", "%d of %d"), a.galleryIndex+1, count), ink).Layout)
				}
				children := make([]layout.FlexChild, 0, count)
				for i := 0; i < count; i++ {
					i := i
					children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						click := a.galleryThumbButton(id, i)
						if click.Clicked(gtx) {
							a.setGalleryIndex(i, count, gtx.Now)
							gtx.Execute(op.InvalidateCmd{})
						}
						return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							semantic.LabelOp(fmt.Sprintf("Screenshot %d of %d", i+1, count)).Add(gtx.Ops)
							semantic.SelectedOp(i == a.galleryIndex).Add(gtx.Ops)
							slot := image.Pt(gtx.Constraints.Min.X, gtx.Dp(40))
							w, h := gtx.Dp(6), gtx.Dp(6)
							fg := withAlpha(ink, 155)
							if i == a.galleryIndex {
								w, fg = gtx.Dp(16), ink
							}
							if lit(gtx, click) {
								fg = colors.accent
							}
							x, y := (slot.X-w)/2, (slot.Y-h)/2
							paint.FillShape(gtx.Ops, fg, clip.UniformRRect(image.Rect(x, y, x+w, y+h), h/2).Op(gtx.Ops))
							return layout.Dimensions{Size: slot}
						})
					}))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
			}),
			layout.Rigid(arrow(&a.galleryNext, "expand", "Next screenshot")),
		)
	})
}

func (a *App) heroControl(gtx layout.Context, plaque *kit.Plaque, text string) layout.Dimensions {
	if !engraved() {
		// a see-through button needs a plane of its own over a picture
		return surface(gtx, colors.bg, color.NRGBA{}, sharedTheme.Spec().Corner.Button, button(a.theme, plaque, text, false).Layout)
	}
	click := &plaque.Click
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(text).Add(gtx.Ops)
		bg := color.NRGBA{A: 140}
		if lit(gtx, click) {
			bg.A = 220
		}
		return cutPanel(gtx, bg, color.NRGBA{R: 255, G: 255, B: 255, A: 35}, 5, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, label(a.theme, 13, text, color.NRGBA{R: 255, G: 255, B: 255, A: 255}).Layout)
		})
	})
}

func (a *App) officialShowcaseApps() []model.Application {
	return a.curatedApps([]string{"ryoku:ryotunes", "ryoku:ryomanager", "ryoku:ryoport", "ryoku:waifu2x-ncnn-vulkan", "ryoku:qmk-hid", "ryoku:ryostore", "ryoku:ryoku-settings", "ryoku:ryoku-hub"})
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
			return a.appTiles(gtx, apps, false)
		}),
	)
}
