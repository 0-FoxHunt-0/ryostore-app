package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

const creatorPageSize = 12

// creatorParts is the kind that holds the parts of desktops. They come with the
// whole, so they are only listed when asked for.
const creatorParts = "parts"

// creatorGroup is one kind of submission on a contributor's profile.
type creatorGroup struct {
	id, title string
	items     []desktopcatalog.Entry
	apps      []model.Application
}

func (g creatorGroup) size() int { return len(g.items) + len(g.apps) }

func (a *App) creatorGroups(p creatorProfile) []creatorGroup {
	var out []creatorGroup
	var own, ports []desktopcatalog.Entry
	for _, e := range arrange(p.desktop, "", orderNewest) {
		if e.Release.Origin == "upstream" && !strings.EqualFold(e.Release.Author, p.name) {
			ports = append(ports, e)
		} else {
			own = append(own, e)
		}
	}
	for _, c := range desktopcatalog.Categories {
		if items := desktopcatalog.Filter(own, c.ID, ""); len(items) > 0 {
			out = append(out, creatorGroup{id: c.ID, title: c.Label, items: items})
		}
	}
	if len(ports) > 0 {
		out = append(out, creatorGroup{id: "ports", title: "Ports", items: ports})
	}
	if len(p.apps) > 0 {
		out = append(out, creatorGroup{id: "apps", title: "Apps", apps: p.apps})
	}
	if len(p.components) > 0 {
		out = append(out, creatorGroup{id: creatorParts, title: "Parts", items: p.components})
	}
	return out
}

// craft says in words what a creator makes.
func (a *App) craft(p creatorProfile) string {
	var kinds []string
	for _, g := range a.creatorGroups(p) {
		switch g.id {
		case creatorParts:
		case "fastfetch":
			kinds = append(kinds, "Fastfetch styles")
		default:
			kinds = append(kinds, strings.ToLower(g.title))
		}
	}
	if len(kinds) == 0 {
		return ""
	}
	text := kinds[0]
	if last := len(kinds) - 1; last > 0 {
		text = strings.Join(kinds[:last], ", ") + " and " + kinds[last]
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

func (a *App) creatorDetail(gtx layout.Context, profiles []creatorProfile) []layout.Widget {
	p := creatorProfile{name: a.creatorName}
	if i := slices.IndexFunc(profiles, func(p creatorProfile) bool { return creatorKey(p.name) == a.creatorSelected }); i >= 0 {
		p = profiles[i]
	}
	groups := a.creatorGroups(p)
	chosen := slices.IndexFunc(groups, func(g creatorGroup) bool { return g.id == a.creatorFilter })
	if chosen < 0 {
		a.creatorFilter = ""
	}
	choose := func(i int) {
		a.creatorFilter, a.creatorShown = "", creatorPageSize
		if i >= 0 {
			a.creatorFilter = groups[i].id
		}
		a.creatorList.Position = layout.Position{}
		gtx.Execute(op.InvalidateCmd{})
	}

	rows := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return a.creatorHead(gtx, p, groups, chosen, choose) }}
	if len(groups) == 0 {
		return append(rows, func(gtx layout.Context) layout.Dimensions {
			return a.empty(gtx, "Nothing to show", "Their submissions come from a source that is turned off in Settings.")
		})
	}
	cols := tileColumns(gtx)
	cell := func(g creatorGroup) func(gtx layout.Context, i int) layout.Dimensions {
		return func(gtx layout.Context, i int) layout.Dimensions {
			if g.apps != nil {
				return a.appCard(gtx, g.apps[i])
			}
			return a.desktopTile(gtx, g.items[i])
		}
	}
	list := func(g creatorGroup, n int) {
		for start := 0; start < n; start += cols {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions { return cellRow(gtx, cols, start, n, cell(g)) })
		}
	}
	more := func(id, text string, press func()) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			click := a.desktopPlaque("creator-more:" + id)
			if click.Clicked(gtx) {
				press()
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, button(a.theme, click, text, false).Layout)
			})
		})
	}

	if chosen >= 0 {
		g := groups[chosen]
		n := min(g.size(), cmp.Or(a.creatorShown, creatorPageSize))
		list(g, n)
		if left := g.size() - n; left > 0 {
			more(g.id, fmt.Sprintf("Show %d more", left), func() { a.creatorShown = n + creatorPageSize })
		}
		return rows
	}
	whole := slices.DeleteFunc(slices.Clone(groups), func(g creatorGroup) bool { return g.id == creatorParts })
	for i, g := range whole {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, g.title, kit.Ordinal(i+1, len(whole)))
			})
		})
		list(g, min(g.size(), searchShown))
		if g.size() > searchShown {
			more(g.id, fmt.Sprintf("Show all %d", g.size()), func() { choose(i) })
		}
	}
	return rows
}

// creatorHead is who the contributor is and a tab for each kind of submission.
func (a *App) creatorHead(gtx layout.Context, p creatorProfile, groups []creatorGroup, chosen int, choose func(int)) layout.Dimensions {
	github := a.desktopPlaque("creator-github-head:" + creatorKey(p.name))
	if github.Clicked(gtx) {
		openLink(creatorGitHubURL(p.name))
	}
	tabs, counts := []string{"Everything"}, []int{p.items()}
	for _, g := range groups {
		tabs, counts = append(tabs, g.title), append(counts, g.size())
	}
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 112) }),
					layout.Rigid(layout.Spacer{Width: 16}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(heading(a.theme, 28, p.name, colors.bright).Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !a.onTeam(p.name) {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.teamBadge(gtx, false) })
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: 4}.Layout),
							layout.Rigid(label(a.theme, 14, a.craft(p), colors.subtle).Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Rigid(button(a.theme, github, "GitHub  ↗", false).Layout),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(groups) < 2 {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.choiceChips(gtx, "creator", tabs, counts, chosen+1, func(i int) { choose(i - 1) })
				})
			}),
		)
	})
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
