package ui

import (
	"image"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type promotion struct {
	title, description, action, id string
	desktop                        *desktopcatalog.Entry
	app                            *model.Application
}

func (a *App) promotions() []promotion {
	var out []promotion
	if a.sourceChoices().Customisations {
		for _, id := range []string{"arcane", "tansu", "iris", "chroma"} {
			for _, e := range a.desktopEntries {
				if e.Part != "" || e.Release.ID != id || len(e.Artwork()) == 0 {
					continue
				}
				out = append(out, promotion{title: e.Name, description: e.Release.Summary, action: choose(a.cardAction(e) == cardInstalled, "View", a.cardAction(e).String()) + " " + e.Name, id: "desktop:" + id, desktop: &e})
				break
			}
		}
	}
	if a.sourceChoices().Apps {
		for _, item := range a.curatedApps([]string{"ryoku:ryotunes", "ryoku:ryomanager"}) {
			out = append(out, promotion{title: item.Name, description: item.Summary, action: "View application", id: item.ID, app: &item})
		}
	}
	if len(out) == 0 && a.softwareEnabled() {
		out = append(out, promotion{title: "Find your next favourite.", description: "Explore the software available from your enabled sources.", action: "Browse applications"})
	}
	return out
}

const promoInterval = 5 * time.Second

func (a *App) selectPromo(index, n int, now time.Time) {
	if n == 0 {
		return
	}
	index = (index%n + n) % n
	a.promoDeadline = now.Add(promoInterval)
	if index == a.promoIndex {
		return
	}
	a.promoFrom = a.promoIndex
	a.promoIndex = index
	a.promoStart = now
	if a.motionReduced() {
		a.promoStart = time.Time{}
	}
}

func (a *App) promotionArt(gtx layout.Context, p promotion) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	artID := p.id
	if p.desktop != nil {
		artID = desktopArtworkID(*p.desktop)
		urls := p.desktop.Artwork()
		if len(urls) > 0 && a.win != nil {
			a.loadDesktopArtwork(artID, 0, urls[0], *p.desktop)
		}
	} else if p.app != nil {
		a.loadLocalPreview(p.id)
	}
	if art, ok := a.screenshot(artID, 0); ok {
		return widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	}
	fill(gtx, colors.surface2)
	return layout.Dimensions{Size: size}
}

func (a *App) advancePromotion(now time.Time, n int, active bool) time.Time {
	if n < 2 || !active || a.promoPaused || a.motionReduced() {
		a.promoDeadline = time.Time{}
		return time.Time{}
	}
	if a.promoDeadline.IsZero() {
		a.promoDeadline = now.Add(promoInterval)
	}
	if !now.Before(a.promoDeadline) {
		a.selectPromo(a.promoIndex+1, n, now)
	}
	return a.promoDeadline
}

func (a *App) promoIcon(gtx layout.Context, click *kit.Click, id, name string) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(name).Add(gtx.Ops)
		size := gtx.Constraints.Min
		fg := colors.bright
		if lit(gtx, click) {
			kit.FillPart(gtx, sharedTheme, image.Rectangle{Max: size}, choose(engraved(), 5, sharedTheme.Spec().Corner.IconButton), withAlpha(colors.bg, 145))
			fg = colors.accent
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(21), gtx.Dp(21)))
			return iconFor(id, false).Layout(gtx, fg)
		})
	})
}

func (a *App) promoControls(gtx layout.Context, size image.Point, count int) {
	if count < 2 {
		return
	}
	side := gtx.Dp(34)
	for i, click := range []*kit.Click{&a.promoPrev, &a.promoNext} {
		x := gtx.Dp(8)
		id, name := "collapse", "Previous promotion"
		if i == 1 {
			x = size.X - side - gtx.Dp(8)
			id, name = "expand", "Next promotion"
		}
		off := op.Offset(image.Pt(x, (size.Y-side)/2)).Push(gtx.Ops)
		ctx := gtx
		ctx.Constraints = layout.Exact(image.Pt(side, side))
		a.promoIcon(ctx, click, id, name)
		off.Pop()
	}
	if a.promoDotMorph == nil {
		a.promoDotMorph = map[int]*anim.Tween{}
	}
	minW := float32(gtx.Dp(6))
	maxW := float32(gtx.Dp(28))
	gap := gtx.Dp(6)
	padX := gtx.Dp(4)
	widths := make([]int, count)
	totalWidth := 0
	for i := 0; i < count; i++ {
		tw := a.promoDotMorph[i]
		if tw == nil {
			tw = &anim.Tween{Ease: ease}
			a.promoDotMorph[i] = tw
		}
		tw.Duration = took(280*time.Millisecond, sharedTheme.Spec().Motion.Spatial)
		target := float32(0)
		if i == a.promoIndex {
			target = 1
		}
		tw.Set(gtx, target)
		morph := target
		if !a.motionReduced() {
			morph = tw.Value(gtx)
		}
		widths[i] = int(minW+(maxW-minW)*morph+0.5) + padX*2
		totalWidth += widths[i]
		if i < count-1 {
			totalWidth += gap
		}
	}
	barH := gtx.Dp(26)
	off := op.Offset(image.Pt((size.X-totalWidth)/2, size.Y-gtx.Dp(32))).Push(gtx.Ops)
	ctx := gtx
	ctx.Constraints = layout.Exact(image.Pt(totalWidth, barH))
	controls := make([]layout.FlexChild, 0, count*2)
	for i := 0; i < count; i++ {
		i := i
		if i > 0 {
			controls = append(controls, layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout))
		}
		controls = append(controls, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(widths[i], barH))
			return a.promoDots[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp("Select promotion " + string(rune('1'+i))).Add(gtx.Ops)
				semantic.SelectedOp(i == a.promoIndex).Add(gtx.Ops)
				sz := gtx.Constraints.Min
				pillW := max(1, sz.X-padX*2)
				pillH := max(2, gtx.Dp(4))
				x0 := (sz.X - pillW) / 2
				y0 := (sz.Y - pillH) / 2
				morph := float32(0)
				if i == a.promoIndex {
					morph = 1
				}
				if !a.motionReduced() {
					morph = a.promoDotMorph[i].Value(gtx)
				}
				track := blendColor(withAlpha(colors.bright, 115), withAlpha(colors.accent, 85), float64(morph))
				if a.promoDots[i].Hovered() && i != a.promoIndex {
					track = withAlpha(colors.bright, 200)
				}
				dotCorner := choose(engraved(), 2/max(gtx.Metric.PxPerDp, 1), sharedTheme.Spec().Corner.Progress)
				kit.FillPart(gtx, sharedTheme, image.Rect(x0, y0, x0+pillW, y0+pillH), dotCorner, track)
				if i == a.promoIndex {
					fillW := pillW
					if !a.promoDeadline.IsZero() && !a.motionReduced() {
						rem := a.promoDeadline.Sub(gtx.Now)
						frac := max(0, min(1, 1-float32(rem)/float32(promoInterval)))
						fillW = max(gtx.Dp(4), int(float32(pillW)*frac+0.5))
						gtx.Execute(op.InvalidateCmd{})
					}
					kit.FillPart(gtx, sharedTheme, image.Rect(x0, y0, x0+fillW, y0+pillH), dotCorner, colors.accent)
				}
				return layout.Dimensions{Size: sz}
			})
		}))
	}
	layout.Flex{Alignment: layout.Middle}.Layout(ctx, controls...)
	off.Pop()
}

func (a *App) promotionalBanner(gtx layout.Context) layout.Dimensions {
	return a.renderPromotionalBanner(gtx, a.promotions(), "discover", a.view == viewDiscover)
}

func (a *App) renderPromotionalBanner(gtx layout.Context, items []promotion, group string, active bool) layout.Dimensions {
	if len(items) == 0 {
		return layout.Dimensions{}
	}
	for _, item := range items {
		group += "\x00" + item.id
	}
	if group != a.promoGroup {
		a.promoGroup = group
		a.promoIndex, a.promoFrom = 0, 0
		a.promoStart, a.promoDeadline = time.Time{}, time.Time{}
		a.promoDots = nil
		a.promoDotMorph = nil
	}
	a.promoIndex %= len(items)
	if a.promoPrev.Clicked(gtx) {
		a.selectPromo(a.promoIndex-1, len(items), gtx.Now)
	}
	if a.promoNext.Clicked(gtx) {
		a.selectPromo(a.promoIndex+1, len(items), gtx.Now)
	}
	if a.promoPause.Clicked(gtx) {
		a.promoPaused = !a.promoPaused
		a.promoDeadline = time.Time{}
	}
	if a.promoDots == nil {
		a.promoDots = map[int]*kit.Click{}
	}
	for i := range items {
		if a.promoDots[i] == nil {
			a.promoDots[i] = new(kit.Click)
		}
		if a.promoDots[i].Clicked(gtx) {
			a.selectPromo(i, len(items), gtx.Now)
		}
	}
	p := items[a.promoIndex]
	if a.promoOpen.Clicked(gtx) {
		if p.desktop != nil {
			a.openDesktopEntry(*p.desktop, gtx.Now)
		} else if p.app != nil {
			a.openDetail(*p.app)
		} else {
			a.navigate(viewBrowse)
		}
	}
	hovered := a.promoOpen.Hovered() || a.promoPrev.Hovered() || a.promoNext.Hovered() || a.promoPause.Hovered()
	if p.desktop != nil {
		hovered = hovered || a.desktopClickable("maker:banner:"+p.id).Hovered()
	}
	for i := range items {
		hovered = hovered || a.promoDots[i].Hovered()
	}
	deadline := a.advancePromotion(gtx.Now, len(items), !hovered && active && a.selectedID == "")
	if !deadline.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: deadline})
	}
	p = items[a.promoIndex]
	width := gtx.Constraints.Max.X
	height := min(gtx.Dp(340), max(gtx.Dp(280), width*35/100))
	if width < gtx.Dp(520) {
		height = gtx.Dp(330)
	}
	size := image.Pt(width, min(height, gtx.Constraints.Max.Y))
	gtx.Constraints = layout.Exact(size)
	return mediaSurface(gtx, colors.surface2, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		paintArt := func(item promotion) { a.promotionArt(gtx, item) }
		fade := float32(1)
		if !a.promoStart.IsZero() && !a.motionReduced() {
			t := float32(gtx.Now.Sub(a.promoStart)) / float32(took(320*time.Millisecond, sharedTheme.Spec().Motion.Spatial))
			if t >= 1 {
				a.promoStart = time.Time{}
			} else {
				fade = ease(max(0, t))
				paintArt(items[a.promoFrom%len(items)])
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		func() { defer paint.PushOpacity(gtx.Ops, fade).Pop(); paintArt(p) }()
		base := blendColor(colors.surface2, colors.accent, 0.14)
		featherScrim(gtx, size, base, 0.20, 1.0, false)
		featherScrim(gtx, size, withAlpha(colors.bg, 110), 0, 0.95, true)
		textWidth := min(size.X-gtx.Dp(42), max(gtx.Dp(270), size.X*52/100))
		textGTX := gtx
		textGTX.Constraints = layout.Constraints{Max: image.Pt(textWidth, max(0, size.Y-gtx.Dp(40))), Min: image.Pt(textWidth, 0)}
		layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			textGTX.Ops = gtx.Ops
			if fade < 1 {
				defer paint.PushOpacity(gtx.Ops, fade).Pop()
				dy := int(float32(gtx.Dp(14)) * (1 - fade))
				defer op.Offset(image.Pt(0, dy)).Push(gtx.Ops).Pop()
			}
			return layout.Inset{Left: unit.Dp(50), Right: 12, Top: 12, Bottom: 24}.Layout(textGTX, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if p.app == nil || p.app.Ecosystem == nil || !p.app.Ecosystem.Independent {
							return layout.Dimensions{}
						}
						return layout.Inset{Bottom: 8}.Layout(gtx, mediumLabel(a.theme, 12, "By "+p.app.Developer+" · Independent project", colors.bright).Layout)
					}),
					layout.Rigid(heading(a.theme, 36, p.title, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(label(a.theme, 14, p.description, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 22}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(button(a.theme, &a.promoOpen, p.action, true).Layout),
							layout.Rigid(layout.Spacer{Width: 14}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if p.desktop == nil {
									return layout.Dimensions{}
								}
								return a.makerLine(gtx, "banner:"+p.id, *p.desktop, colors.bright)
							}),
						)
					}),
				)
			})
		})
		a.promoControls(gtx, size, len(items))
		drawCornerTicks(gtx, size, colors.strong)
		return layout.Dimensions{Size: size}
	})
}

// communityApps are independent projects by people who work on Ryoku.
var communityApps = []string{"community:tendril", "community:valen"}

func (a *App) communityPromotions() []promotion {
	if a.view != viewBrowse || a.source != "nix-flake" || !a.sourceChoices().Apps {
		return nil
	}
	if a.category != "" && a.category != "All" && a.category != "Ryoku" {
		return nil
	}
	var items []promotion
	for _, app := range a.curatedApps(communityApps) {
		items = append(items, promotion{title: app.Name, description: app.Summary, action: "View application", id: app.ID, app: &app})
	}
	return items
}

func (a *App) communityFooter(gtx layout.Context, items []promotion) layout.Dimensions {
	return layout.Inset{Top: 24, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(heading(a.theme, 22, "Made by Ryoku devs", colors.bright).Layout),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(label(a.theme, 13, "Independent projects from the people behind Ryoku.", colors.subtle).Layout),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.renderPromotionalBanner(gtx, items, "community", true)
			}),
		)
	})
}
