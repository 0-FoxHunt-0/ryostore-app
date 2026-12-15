package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
)

var categorySentences = map[string]string{
	"subshells":       "A whole desktop in one install: bar, panels and settings that belong together.",
	"bar":             "The strip along the edge of your screen, with your workspaces, clock and status.",
	"dock":            "Your open and pinned apps, one press away.",
	"launcher":        "Find and open apps by typing.",
	"desktopWidgets":  "Small things that live on your wallpaper.",
	"sidebar":         "Panels that slide in from the side of the screen.",
	"overview":        "Every window and workspace at a glance.",
	"rice":            "A finished look for the whole desktop, from wallpaper to window borders.",
	"colorscheme":     "Colours for every part of the desktop at once.",
	"lockscreen":      "What your computer shows while it is locked.",
	"fastfetch":       "How your terminal introduces your computer.",
	"preset":          "Ready-made settings for the desktop you already have.",
	"settings":        "The panel where a shell keeps its own options.",
	"notification":    "How messages from your apps appear.",
	"wallpaperPicker": "Look through your wallpapers and change them.",
	"osd":             "The sign that appears when you change the volume or the brightness.",
	"powerMenu":       "Lock, sleep, restart and shut down.",
	"clipboard":       "What you copied earlier, ready to paste again.",
	"recording":       "Record your screen.",
	"polkit":          "The window that asks for your password.",
	"cheatsheet":      "Every keyboard shortcut on one page.",
	"all":             "Everything for your desktop in one list.",
	"installed":       "Subshells, bars and other desktop items on this computer.",
}

// pageSentence says in one line what a page holds.
func pageSentence(view, source, category string) string {
	switch {
	case isDesktopView(view):
		return categorySentences[strings.TrimPrefix(view, desktopPrefix)]
	case view == viewCreators:
		return "Meet the people who create original work and bring upstream projects to Ryoku."
	case view == viewDevApps:
		return "What people on the Ryoku team make on their own."
	case view == viewDownloads:
		return "What the store is doing, and what it did since you opened it."
	case view == viewInstalled:
		return "Apps on this computer that the store can open, update and remove."
	case view == viewUpdates:
		return "Newer versions that are ready to install."
	case view != viewBrowse:
		return ""
	}
	switch source {
	case "nix-flake":
		return "Made for Ryoku and kept up to date with it."
	case "nix-profile":
		return "The Nix collection, one of the largest there is."
	case "flatpak":
		return "Apps from Flathub that work the same on every Linux."
	}
	switch category {
	case "Graphics":
		return "Draw, edit photos and design."
	case "Gaming":
		return "Games, launchers and the tools to play them."
	case "Development":
		return "Editors, languages and tools for writing software."
	}
	return "Every app from the sources you turned on."
}

type itemOrder int

const (
	orderNewest itemOrder = iota
	orderName
	orderMaker
)

var orderNames = []string{"Newest first", "By name", "By creator"}

// acceptedAt is the day an item's submission was accepted, or zero.
func acceptedAt(id string) time.Time {
	credit, _ := submissionFor(id)
	at, _ := time.Parse(time.DateOnly, credit.Accepted)
	return at
}

// makerLogin is a verified submission account. It may belong to a porter.
func makerLogin(e desktopcatalog.Entry) string {
	credit, _ := submissionFor(e.CreditID())
	return credit.Login
}

func makerName(e desktopcatalog.Entry) string {
	if e.Release.Author != "" && e.ProductCategory() == "subshells" {
		return e.Release.Author
	}
	if login := makerLogin(e); login != "" {
		return login
	}
	return e.Release.Author
}

func originLabel(e desktopcatalog.Entry) string {
	switch e.Release.Origin {
	case "ryoku-original":
		return "Original"
	case "upstream":
		return "Upstream"
	}
	return ""
}

func makersOf(entries []desktopcatalog.Entry) []string {
	var makers []string
	for _, e := range entries {
		if m := makerName(e); m != "" && !slices.Contains(makers, m) {
			makers = append(makers, m)
		}
	}
	slices.SortFunc(makers, func(x, y string) int { return cmp.Compare(creatorKey(x), creatorKey(y)) })
	return makers
}

// arrange keeps one maker's items, or everyone's, in an order. What has no date
// or no maker comes last.
func arrange(entries []desktopcatalog.Entry, maker string, order itemOrder) []desktopcatalog.Entry {
	out := make([]desktopcatalog.Entry, 0, len(entries))
	for _, e := range entries {
		if maker == "" || creatorKey(makerName(e)) == creatorKey(maker) {
			out = append(out, e)
		}
	}
	type sortKey struct {
		at          time.Time
		maker, name string
	}
	keys := make(map[string]sortKey, len(out))
	for _, e := range out {
		keys[e.ID()] = sortKey{acceptedAt(e.CreditID()), creatorKey(makerName(e)), strings.ToLower(e.Name)}
	}
	slices.SortStableFunc(out, func(x, y desktopcatalog.Entry) int {
		a, b := keys[x.ID()], keys[y.ID()]
		switch order {
		case orderNewest:
			if c := b.at.Compare(a.at); c != 0 {
				return c
			}
		case orderMaker:
			if (a.maker == "") != (b.maker == "") {
				return choose(a.maker == "", 1, -1)
			}
			if c := cmp.Compare(a.maker, b.maker); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.name, b.name)
	})
	return out
}

// pageFacts are what a page tells its head about itself.
type pageFacts struct {
	count    string
	art      *desktopcatalog.Entry
	controls []layout.Widget
}

// breadcrumb is where the page is in the tree, over Lithic's ruler, whose mark
// shows how far down the page is read.
func (a *App) breadcrumb(gtx layout.Context) layout.Dimensions {
	if a.selectedID != "" || a.desktopSelected != "" || a.view == viewPreferences && !a.searching() {
		return layout.Dimensions{}
	}
	meta := a.currentSheetMeta()
	if !engraved() {
		if !strings.Contains(meta.where, "/") {
			return layout.Dimensions{}
		}
		return layout.Inset{Bottom: 6}.Layout(gtx, label(a.theme, 12, meta.where, colors.subtle).Layout)
	}
	return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if meta.number == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 14}.Layout(gtx, monoLabel(a.theme, 11, "§ "+meta.number, colors.accent).Layout)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := monoLabel(a.theme, 11, caps(meta.where), colors.subtle)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.sheetRuler.Layout(gtx, sharedTheme, max(0, a.sheetScrollProgress()))
			}),
		)
	})
}

// pageHead is a page's title, what it holds and its controls.
func (a *App) pageHead(gtx layout.Context, facts pageFacts) layout.Dimensions {
	title := desktopViewLabel(a.view)
	switch _, row, ok := a.openRow(); {
	case a.view == viewCreators:
		title = "Creators"
	case ok:
		title = row.title
	case a.view == viewBrowse:
		title = "All apps"
	}
	art := facts.art != nil && len(facts.art.Artwork()) > 0 && gtx.Constraints.Max.X >= gtx.Dp(820)
	return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(heading(a.theme, 28, title, colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 4}.Layout),
							layout.Rigid(label(a.theme, 14, pageSentence(a.view, a.source, a.category), colors.subtle).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if facts.count == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 10}.Layout(gtx, monoLabel(a.theme, 11, caps(facts.count), colors.subtle).Layout)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !art {
							return layout.Dimensions{}
						}
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(200), gtx.Dp(112)))
						defer artClip(gtx, gtx.Constraints.Max).Push(gtx.Ops).Pop()
						return a.cardPicture(gtx, *facts.art, gtx.Constraints.Max)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(facts.controls) == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return controlRow(gtx, facts.controls)
				})
			}),
		)
	})
}

// controlRow lays controls side by side and starts a new line when one no
// longer fits.
func controlRow(gtx layout.Context, controls []layout.Widget) layout.Dimensions {
	spaced := make([]layout.Widget, len(controls))
	for i, w := range controls {
		spaced[i] = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 10, Bottom: 6}.Layout(gtx, w)
		}
	}
	return wrapRow(gtx, spaced)
}

// headed is a list that starts with the page's head, so a small window keeps
// its room for the items.
func (a *App) headed(gtx layout.Context, l *layout.List, facts pageFacts, n int, row layout.ListElement) layout.Dimensions {
	return a.scrollList(gtx, l, n+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i == 0 {
			gtx.Constraints.Min.Y = 0
			return a.pageHead(gtx, facts)
		}
		return row(gtx, i-1)
	})
}

// headedEmpty is the same for a page with nothing to list.
func (a *App) headedEmpty(gtx layout.Context, facts pageFacts, title, detail string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.pageHead(gtx, facts) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return a.empty(gtx, title, detail) }),
	)
}

// picker is a menu of w dp that calls chosen with the option taken.
func (a *App) picker(p *kit.Picker, w unit.Dp, options []string, selected int, chosen func(int)) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(w), 0), Max: image.Pt(gtx.Dp(w), gtx.Constraints.Max.Y)}
		d := p.Layout(gtx, sharedTheme, "", options, selected)
		a.menuOpen = a.menuOpen || p.Open()
		if i, ok := p.Changed(gtx); ok {
			chosen(i)
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
}

// makerMenus are the filters and sort menu over a list of desktop items.
func (a *App) makerMenus() []layout.Widget {
	makers := a.arrangedMakers
	var menus []layout.Widget
	if len(a.arrangedOrigins) > 1 {
		options := append([]string{"All origins"}, a.arrangedOrigins...)
		menus = append(menus, a.picker(&a.originPicker, 150, options, slices.Index(a.arrangedOrigins, a.pageOrigin)+1, func(i int) {
			a.pageOrigin, a.pageMaker = choose(i == 0, "", options[i]), ""
			a.desktopList.Position = layout.Position{}
		}))
	}
	if len(makers) > 1 || a.pageMaker != "" {
		options := append([]string{"Any creator"}, makers...)
		menus = append(menus, a.picker(&a.makerPicker, 190, options, slices.Index(makers, a.pageMaker)+1, func(i int) {
			a.pageMaker = choose(i == 0, "", options[i])
			a.desktopList.Position = layout.Position{}
		}))
	}
	return append(menus, a.picker(&a.orderPicker, 170, orderNames, int(a.pageOrder), func(i int) { a.pageOrder = itemOrder(i) }))
}

func itemCount(entries []desktopcatalog.Entry, makers int) string {
	text := plural(len(entries), "item")
	if makers > 0 {
		text += "  ·  " + plural(makers, "creator")
	}
	return text
}

// installedSwitch goes between installed apps and installed desktop items when
// both kinds are turned on.
func (a *App) installedSwitch() []layout.Widget {
	if !a.softwareEnabled() || !a.sourceChoices().Customisations {
		return nil
	}
	return []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		a.installedKind.Labels = []string{"Apps", "Desktop"}
		a.installedKind.Selected = choose(a.view == viewInstalled, 0, 1)
		d := a.installedKind.Layout(gtx, sharedTheme)
		if i, ok := a.installedKind.Changed(); ok {
			a.navigate(choose(i == 0, viewInstalled, desktopPrefix+"installed"))
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}}
}

func thousands(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return thousands(n/1000) + fmt.Sprintf(",%03d", n%1000)
}
