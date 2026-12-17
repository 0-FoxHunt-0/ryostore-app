package ui

import (
	"cmp"
	"image"
	"regexp"
	"slices"
	"strconv"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// appCard is an app over its own screenshot, which fades into the card under
// the words. Its button lies beside the rest, not inside it.
func (a *App) appCard(gtx layout.Context, item model.Application) layout.Dimensions {
	click, get := a.cardClick(item), a.managementControl("card:"+item.ID, "get")
	if click.Clicked(gtx) {
		a.openDetail(item)
		gtx.Execute(op.InvalidateCmd{})
	}
	size := image.Pt(gtx.Constraints.Max.X, 0)
	size.Y = max(gtx.Dp(190), min(gtx.Dp(300), size.X*58/100))
	border := mediaBorder()
	if lit(gtx, click) {
		border = colors.accent
	}
	inset := gtx.Dp(14)
	gtx.Constraints = layout.Exact(size)
	return a.hoverLift(gtx, "app:"+item.ID, click, func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
			side := gtx
			side.Constraints = layout.Constraints{Max: size}
			record := op.Record(gtx.Ops)
			button := a.appCardButton(side, item, get)
			call := record.Stop()
			click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(item.Name + ", " + item.Summary).Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				pictured := a.appBackdrop(gtx, size, item)
				words := gtx
				words.Constraints = layout.Constraints{Max: image.Pt(size.X-2*inset-button.Size.X-gtx.Dp(12), size.Y)}
				record := op.Record(gtx.Ops)
				d := layout.Flex{Alignment: layout.Middle}.Layout(words,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !pictured {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 44) })
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						name, line := heading(a.theme, 16, item.Name, colors.bright), label(a.theme, 12, item.Summary, colors.subtle)
						name.MaxLines, line.MaxLines = 1, 2
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(name.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !a.teamApp(item) {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.teamBadge(gtx, true) })
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: 3}.Layout),
							layout.Rigid(line.Layout),
						)
					}),
				)
				wordsCall := record.Stop()
				defer op.Offset(image.Pt(inset, size.Y-inset-d.Size.Y)).Push(gtx.Ops).Pop()
				wordsCall.Add(gtx.Ops)
				return layout.Dimensions{Size: size}
			})
			defer op.Offset(image.Pt(size.X-inset-button.Size.X, size.Y-inset-button.Size.Y)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: size}
		})
	})
}

// appCardButton gets an app, updates it or says that it is here.
func (a *App) appCardButton(gtx layout.Context, item model.Application, get *kit.Plaque) layout.Dimensions {
	if j := a.activeJob(item.ID); j != nil {
		return a.jobMark(gtx, j, 92)
	}
	update := slices.IndexFunc(a.updates, func(u service.Update) bool { return u.App.ID == item.ID && a.installedSourceEnabled(u.Installed) })
	action := choose(update >= 0, cardUpdate, choose(a.appInstalled(item.ID), cardInstalled, cardGet))
	if item.Ecosystem != nil && !item.Supports(a.selected) {
		l := label(a.theme, 12, item.Ecosystem.Status, colors.subtle)
		return l.Layout(gtx)
	}
	if get.Clicked(gtx) {
		switch action {
		case cardUpdate:
			a.changeApp(a.updates[update].App, a.updates[update].VariantIndex, provider.Update)
		case cardInstalled:
			a.openDetail(item)
		default:
			a.getApp(item)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return a.cardButton(get, action).Layout(gtx)
}

// appBackdrop is an app's first screenshot, kept as sharp as it came. Without one
// it is the icon, large on a plate, and false.
func (a *App) appBackdrop(gtx layout.Context, size image.Point, item model.Application) bool {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	art, ok := a.appPicture(gtx, item)
	if !ok {
		paint.Fill(gtx.Ops, blendColor(colors.surface, colors.accent, 0.10))
		if engraved() {
			bounds := image.Rectangle{Max: size}
			kit.Hatch(gtx.Ops, clip.Rect(bounds).Path(), bounds, gtx.Dp(12), gtx.Dp(1), withAlpha(colors.line, 120))
		}
		a.fadeToCard(gtx, size, 0.30)
		gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y*66/100))
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 72) })
		return false
	}
	paint.Fill(gtx.Ops, colors.surface2)
	if art.Size().X*5 >= size.X*4 {
		widget.Image{Src: art, Fit: widget.Cover, Position: layout.N}.Layout(gtx)
	} else {
		fitPicture(gtx, size, art)
	}
	a.fadeToCard(gtx, size, 0.28)
	return true
}

// fadeToCard lets the foot of a picture run into the card, so words on it are
// read as easily as on the card itself. solid is how much of it is all card.
func (a *App) fadeToCard(gtx layout.Context, size image.Point, solid float64) {
	// twice, for one alone ends in a step: the eye tells the last two shades apart
	for range 2 {
		featherScrim(gtx, size, colors.surface, solid, 0.85, true)
	}
	featherScrim(gtx, size, withAlpha(colors.surface, 36), 0.99, 1, true)
}

var sizedPicture = regexp.MustCompile(`_(\d+)x\d+@`)

// cardURLs puts the smallest copy that still fills a card first. Flathub keeps
// several of each screenshot and names their size.
func cardURLs(urls []string) []string {
	width := func(url string) int {
		if m := sizedPicture.FindStringSubmatch(url); m != nil {
			if w, _ := strconv.Atoi(m[1]); w >= 600 {
				return w
			}
		}
		return 1 << 20
	}
	out := slices.Clone(urls)
	slices.SortStableFunc(out, func(x, y string) int { return cmp.Compare(width(x), width(y)) })
	return out
}

// lingers is true once something has been on show for a moment. What a fast
// scroll passes by is not worth fetching.
func (a *App) lingers(gtx layout.Context, id string) bool {
	const moment = 180 * time.Millisecond
	if a.seenAt == nil || len(a.seenAt) > 4000 {
		a.seenAt = map[string]time.Time{}
	}
	first, ok := a.seenAt[id]
	if !ok {
		first = gtx.Now
		a.seenAt[id] = first
	}
	if at := first.Add(moment); gtx.Now.Before(at) {
		gtx.Execute(op.InvalidateCmd{At: at})
		return false
	}
	return true
}

func (a *App) appTiles(gtx layout.Context, apps []model.Application) layout.Dimensions {
	return cellGrid(gtx, min(3, tileColumns(gtx)), len(apps), func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, apps[i]) })
}

// devAppsPage lists what people on the Ryoku team make on their own.
func (a *App) devAppsPage(gtx layout.Context) layout.Dimensions {
	apps := a.curatedApps(communityApps)
	makers := map[string]bool{}
	for _, item := range apps {
		makers[creatorKey(item.Developer)] = true
	}
	facts := pageFacts{count: plural(len(apps), "app") + "  ·  " + plural(len(makers), "creator")}
	cols := max(1, min(2, gtx.Constraints.Max.X/gtx.Dp(420)))
	rows := (len(apps) + cols - 1) / cols
	return a.headed(gtx, &a.list, facts, rows+1, func(gtx layout.Context, row int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		if row == rows {
			return layout.Inset{Top: 8}.Layout(gtx, a.makeStrip)
		}
		return cellRow(gtx, cols, row*cols, len(apps), func(gtx layout.Context, i int) layout.Dimensions { return a.devAppTile(gtx, apps[i]) })
	})
}

// devAppTile shows an app in full: its picture whole, and who makes it.
func (a *App) devAppTile(gtx layout.Context, item model.Application) layout.Dimensions {
	click, get := a.cardClick(item), a.managementControl("card:"+item.ID, "get")
	if click.Clicked(gtx) {
		a.openDetail(item)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := choose(lit(gtx, click), colors.accent, mediaBorder())
	return a.hoverLift(gtx, "dev:"+item.ID, click, func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.LabelOp(item.Name + ", " + item.Summary).Add(gtx.Ops)
						pointer.CursorPointer.Add(gtx.Ops)
						size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.X*9/16)
						defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
						paint.Fill(gtx.Ops, colors.surface2)
						if art, ok := a.appPicture(gtx, item); ok {
							return wholePicture(gtx, size, art)
						}
						return layout.Dimensions{Size: size}
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						name, line := heading(a.theme, 20, item.Name, colors.bright), label(a.theme, 13, item.Summary, colors.subtle)
						name.MaxLines, line.MaxLines = 1, 2
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 56) }),
							layout.Rigid(layout.Spacer{Width: 14}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(name.Layout),
									layout.Rigid(layout.Spacer{Height: 2}.Layout),
									layout.Rigid(line.Layout),
									layout.Rigid(layout.Spacer{Height: 6}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.appMaker(gtx, item) }),
								)
							}),
							layout.Rigid(layout.Spacer{Width: 12}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.appCardButton(gtx, item, get) }),
						)
					})
				}),
			)
		})
	})
}
