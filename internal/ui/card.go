package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type cardAction int

const (
	cardGet cardAction = iota
	cardInstalled
	cardUpdate
)

func (c cardAction) String() string { return [...]string{"Get", "Installed", "Update"}[c] }

func (a *App) cardAction(e desktopcatalog.Entry) cardAction {
	action := cardGet
	for _, r := range a.desktopReceipts {
		if !r.HoldsAll(e) {
			continue
		}
		if r.Source == "" && storeorigin.Newer(e.Release.Version, r.Version) {
			return cardUpdate
		}
		action = cardInstalled
	}
	return action
}

// A profile link belongs on a byline only when the submitter is the creator.
func (a *App) maker(e desktopcatalog.Entry) (name string, linked bool) {
	name = makerName(e)
	return name, name != "" && strings.EqualFold(name, makerLogin(e))
}

func (a *App) originBadge(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	text := originLabel(e)
	if text == "" {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	fill := blendColor(colors.surface, colors.bright, 0.12)
	if e.Release.Origin == "ryoku-original" {
		fill = blendColor(colors.surface, colors.accent, 0.24)
	}
	return statusBadge(gtx, a.theme, text, colors.bright, fill)
}

// unstableBadge marks a release only the unstable track has.
func (a *App) unstableBadge(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if !e.Release.Unstable {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	return statusBadge(gtx, a.theme, "Unstable", colors.gold, blendColor(colors.surface, colors.gold, 0.16))
}

// partOf says what a part is: on its category's page where it comes from, and
// anywhere else which kind it is.
func (a *App) partOf(e desktopcatalog.Entry) string {
	if e.Part == "" {
		return ""
	}
	if a.view != desktopPrefix+e.Category || a.searching() {
		return desktopViewLabel(desktopPrefix + e.Category)
	}
	if strings.Contains(strings.ToLower(e.Name), strings.ToLower(e.Release.Name)) {
		return ""
	}
	return e.Release.Name
}

// cardButton gets, updates or only says that the item is here.
func (a *App) cardButton(plaque *kit.Plaque, action cardAction) marketButton {
	return marketButton{theme: a.theme, plaque: plaque, text: action.String(), primary: action == cardUpdate, quiet: action == cardInstalled, small: true, Inset: layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}}
}

// desktopTile is the card of a desktop item. Its picture, its maker and its
// button are three targets side by side.
func (a *App) desktopTile(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	click, get := a.desktopClickable(e.ID()), a.desktopPlaque("card:"+e.ID())
	action := a.cardAction(e)
	pressed := get.Clicked(gtx)
	if click.Clicked(gtx) || pressed && (action == cardInstalled || e.Release.DownloadPaused) {
		a.openDesktopEntry(e, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	} else if pressed {
		a.getDesktop(e)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := mediaBorder()
	if lit(gtx, click) {
		border = colors.accent
	}
	gtx.Constraints.Min.Y = 0
	return a.hoverLift(gtx, "tile:"+e.ID(), click, func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.LabelOp(e.Name).Add(gtx.Ops)
						pointer.CursorPointer.Add(gtx.Ops)
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								dims := a.cardPicture(gtx, e, image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.X*9/16))
								if n := a.reportedInstalls(e); n != "" {
									gtx.Constraints = layout.Exact(dims.Size)
									layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.UniformInset(sharedTheme.Sp.S2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, n+" reported installs", colors.bright, colors.surface)
										})
									})
								}
								return dims
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: 12, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									title := e.Name
									if part := a.partOf(e); part != "" {
										title += " · " + part
									}
									name := heading(a.theme, 16, title, colors.bright)
									name.MaxLines = 1
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Flexed(1, name.Layout),
										layout.Rigid(layout.Spacer{Width: 8}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !e.Release.Unstable {
												return layout.Dimensions{}
											}
											return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.unstableBadge(gtx, e) })
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return a.originBadge(gtx, e)
										}),
									)
								})
							}),
						)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 10, Left: 12, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.makerLine(gtx, "card:"+e.ID(), e, colors.subtle) }),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if e.Release.Origin == "upstream" || !a.teamItem(e) {
												return layout.Dimensions{}
											}
											return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.teamBadge(gtx, true) })
										}),
									)
								})
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if j := a.activeJob(e.ID()); j != nil {
									return a.jobMark(gtx, j, 92)
								}
								return a.cardButton(get, action).Layout(gtx)
							}),
						)
					})
				}),
			)
		})
	})
}

// makerLine is a maker's picture and name, and the way to their page if they
// have one.
func (a *App) makerLine(gtx layout.Context, id string, e desktopcatalog.Entry, ink color.NRGBA) layout.Dimensions {
	name, linked := a.maker(e)
	if !linked {
		l := label(a.theme, 12, name, ink)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	return a.makerLink(gtx, id, name, ink)
}

func (a *App) makerLink(gtx layout.Context, id, name string, ink color.NRGBA) layout.Dimensions {
	click := a.desktopClickable("maker:" + id)
	if click.Clicked(gtx) {
		a.openCreator(name)
		gtx.Execute(op.InvalidateCmd{})
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp("View submissions by " + name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		if lit(gtx, click) {
			ink = colors.accent
		}
		l := label(a.theme, 12, name, ink)
		l.MaxLines = 1
		return layout.Inset{Top: 4, Bottom: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, name, 20) }),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(l.Layout),
			)
		})
	})
}

// tileRow is one line of cards, from the card at start.
func (a *App) tileRow(gtx layout.Context, entries []desktopcatalog.Entry, cols, start int) layout.Dimensions {
	return cellRow(gtx, cols, start, len(entries), func(gtx layout.Context, i int) layout.Dimensions {
		return a.staggerReveal(gtx, a.motionStart, i, 0, 16, 280*time.Millisecond, 32*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
			return a.desktopTile(gtx, entries[i])
		})
	})
}

// tileColumns is how many cards stand side by side.
func tileColumns(gtx layout.Context) int {
	if gtx.Constraints.Max.X >= gtx.Dp(1400) {
		return 4
	}
	return max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
}

// desktopUpdates are the installed items the catalogue has a newer version of.
func (a *App) desktopUpdates() []desktopcatalog.Entry {
	if !a.sourceChoices().Customisations {
		return nil
	}
	var out []desktopcatalog.Entry
	for _, r := range a.desktopReceipts {
		if item := a.classifyReceipt(r); item.hasUpdate && !slices.ContainsFunc(out, sameEntry(item.entry)) {
			out = append(out, item.entry)
		}
	}
	return out
}
