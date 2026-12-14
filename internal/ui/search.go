package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// searchGroups are the headings over what a search found.
var searchGroups = [3]string{"For your desktop", "Apps", "Creators"}

// searchShown is how many of a group are on show before "Show all".
const searchShown = 6

type searchResult struct {
	items    []desktopcatalog.Entry
	apps     []model.Application
	creators []creatorProfile
}

// ranks are how close the best name in each group comes to the words.
func (r searchResult) ranks(q string) [3]int {
	out := [3]int{3, 3, 3}
	if len(r.items) > 0 {
		out[0] = nameRank(r.items[0].Name, q)
	}
	if len(r.apps) > 0 {
		out[1] = nameRank(r.apps[0].Name, q)
	}
	if len(r.creators) > 0 {
		out[2] = nameRank(r.creators[0].name, q)
	}
	return out
}

// order is the groups with the closest name first.
func (r searchResult) order(q string) [3]int {
	ranks, out := r.ranks(q), [3]int{0, 1, 2}
	slices.SortStableFunc(out[:], func(x, y int) int { return ranks[x] - ranks[y] })
	return out
}

// searching is true while results lie over the page the search began on.
func (a *App) searching() bool {
	return strings.TrimSpace(a.query.Text()) != "" && a.view != viewWelcome && a.marketplaceEnabled() && a.selectedID == "" && a.desktopSelected == ""
}

// followSearch shows the results for new words, from an item's page as well.
func (a *App) followSearch() {
	if a.query.Text() == a.lastQuery {
		return
	}
	a.lastQuery = a.query.Text()
	a.searchList.Position = layout.Position{}
	a.searchOpen = [3]bool{}
	if strings.TrimSpace(a.lastQuery) != "" {
		a.selectedID, a.desktopSelected, a.pending = "", "", nil
	}
}

// nameRank puts the name that was typed first, then the names that start so.
func nameRank(name, query string) int {
	name = strings.ToLower(name)
	switch {
	case name == query:
		return 0
	case strings.HasPrefix(name, query):
		return 1
	}
	return 2
}

// search looks through everything the chosen sources offer. The last answer is
// kept until the words, the sources or a catalogue change.
func (a *App) search(text string) searchResult {
	q := strings.ToLower(strings.TrimSpace(text))
	key := fmt.Sprint(a.catalogEpoch, len(a.desktopEntries), a.sourceChoices(), a.advanced.Value, a.selected, "\x00", q)
	if key == a.foundFor {
		return a.found
	}
	var out searchResult
	if q != "" {
		out = searchResult{items: a.searchItems(q), apps: a.searchApps(q)}
		for _, p := range a.creatorProfiles() {
			if strings.Contains(creatorKey(p.name), q) {
				out.creators = append(out.creators, p)
			}
		}
		slices.SortStableFunc(out.creators, func(x, y creatorProfile) int { return nameRank(x.name, q) - nameRank(y.name, q) })
	}
	a.foundFor, a.found = key, out
	return out
}

func (a *App) searchItems(q string) []desktopcatalog.Entry {
	if !a.sourceChoices().Customisations {
		return nil
	}
	words := strings.Fields(q)
	var out []desktopcatalog.Entry
	for _, e := range desktopcatalog.BrowseFilter(a.desktopEntries, "", "") {
		text := strings.Join([]string{e.Name, e.Release.Name, e.Release.Summary, e.Part}, " ")
		// a bar stands for its whole collection, the other parts come with theirs
		if e.Part == "" || e.Part == "bar" {
			text += " " + e.Release.Author + " " + makerLogin(e)
		}
		text = strings.ToLower(text)
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(x, y desktopcatalog.Entry) int {
		if c := nameRank(x.Name, q) - nameRank(y.Name, q); c != 0 {
			return c
		}
		if (x.Part == "") != (y.Part == "") {
			return choose(x.Part == "", -1, 1)
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out
}

func (a *App) searchApps(q string) []model.Application {
	if !a.softwareEnabled() || a.catalog == nil {
		return nil
	}
	var out []model.Application
	if a.sourceChoices().Apps {
		for _, item := range append(catalog.RyokuApplications(), a.curatedApps(communityApps)...) {
			if strings.Contains(item.SearchText(), q) {
				out = append(out, item)
			}
		}
	}
	out = append(out, a.catalog.BrowseFilteredFor(a.selected, q, "All", a.browseProviders(), false, func(item model.Application) bool {
		return item.Ecosystem == nil && a.softwareVisible(item)
	}).Apps...)
	slices.SortStableFunc(out, func(x, y model.Application) int { return nameRank(x.Name, q) - nameRank(y.Name, q) })
	return out
}

// openBestResult opens the result whose name comes closest to the words.
func (a *App) openBestResult(now time.Time) {
	q, found := strings.ToLower(strings.TrimSpace(a.query.Text())), a.search(a.query.Text())
	best := found.order(q)[0]
	if found.ranks(q)[best] == 3 {
		return
	}
	switch best {
	case 0:
		a.openDesktopEntry(found.items[0], now)
	case 1:
		a.openDetail(found.apps[0])
	case 2:
		a.openCreator(found.creators[0].name)
	}
}

func (a *App) searchBox(gtx layout.Context) layout.Dimensions {
	for a.searching() {
		ev, ok := gtx.Event(key.Filter{Focus: &a.query.Editor, Name: key.NameReturn}, key.Filter{Focus: &a.query.Editor, Name: key.NameEnter})
		if !ok {
			break
		}
		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			a.openBestResult(gtx.Now)
			// Escape then belongs to the page that opened
			gtx.Execute(key.FocusCmd{})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	a.query.Placeholder, a.query.Hint = "Search Ryostore", "/"
	if a.searchAsked {
		a.searchAsked = false
		a.query.Focus(gtx)
	}
	return a.query.Layout(gtx, sharedTheme)
}

func (a *App) searchPage(gtx layout.Context) layout.Dimensions {
	text := strings.TrimSpace(a.query.Text())
	found := a.search(text)
	if len(found.items)+len(found.apps)+len(found.creators) == 0 {
		hint := "Try a shorter word."
		if !a.softwareEnabled() {
			hint += " Apps are turned off in Settings, so they were not searched."
		} else if !a.sourceChoices().Customisations {
			hint += " Desktop items are turned off in Settings, so they were not searched."
		}
		return a.empty(gtx, "Nothing found for “"+text+"”", hint)
	}
	wide := tileColumns(gtx)
	var rows []layout.Widget
	group := func(at, n, cols int, cell func(gtx layout.Context, i int) layout.Dimensions) {
		if n == 0 {
			return
		}
		top := choose[unit.Dp](len(rows) > 0, 20, 0)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: top, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, searchGroups[at], fmt.Sprint(n))
			})
		})
		shown := choose(a.searchOpen[at], n, min(n, searchShown))
		for start := 0; start < shown; start += cols {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions { return cellRow(gtx, cols, start, shown, cell) })
		}
		if shown < n {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				all := a.desktopPlaque("search-all:" + searchGroups[at])
				if all.Clicked(gtx) {
					a.searchOpen[at] = true
					gtx.Execute(op.InvalidateCmd{})
				}
				return layout.W.Layout(gtx, button(a.theme, all, fmt.Sprintf("Show all %d", n), false).Layout)
			})
		}
	}
	for _, at := range found.order(strings.ToLower(text)) {
		switch at {
		case 0:
			group(at, len(found.items), wide, func(gtx layout.Context, i int) layout.Dimensions { return a.desktopTile(gtx, found.items[i]) })
		case 1:
			group(at, len(found.apps), wide, func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, found.apps[i]) })
		case 2:
			group(at, len(found.creators), wide, func(gtx layout.Context, i int) layout.Dimensions {
				return a.creatorLine(gtx, found.creators[i])
			})
		}
	}
	a.searchList.Axis = layout.Vertical
	return a.scrollList(gtx, &a.searchList, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return rows[i](gtx)
	})
}

// cellRow is one line of a grid of n cells, from the cell at start.
func cellRow(gtx layout.Context, cols, start, n int, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	children := make([]layout.FlexChild, 0, 2*cols)
	for i := start; i < start+cols; i++ {
		if i > start {
			children = append(children, layout.Rigid(layout.Spacer{Width: 10}.Layout))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if i >= n {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			return cell(gtx, i)
		}))
	}
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Flex{}.Layout(gtx, children...) })
}

func cellGrid(gtx layout.Context, cols, n int, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	var rows []layout.FlexChild
	for start := 0; start < n; start += cols {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return cellRow(gtx, cols, start, n, cell) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// creatorLine is a creator on one line: picture, name and how much they made.
func (a *App) creatorLine(gtx layout.Context, p creatorProfile) layout.Dimensions {
	click := a.desktopClickable("creator-line:" + creatorKey(p.name))
	if click.Clicked(gtx) {
		a.openCreator(p.name)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := withAlpha(colors.line, 160)
	if lit(gtx, click) {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp("View submissions by " + p.name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return a.hoverLift(gtx, "creator-line:"+creatorKey(p.name), click, func(gtx layout.Context) layout.Dimensions {
			return cardSurface(gtx, colors.surface, border, 8, 8, 18, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 44) }),
						layout.Rigid(layout.Spacer{Width: 12}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							name, made := heading(a.theme, 15, p.name, colors.bright), monoLabel(a.theme, 11, plural(p.items(), "item"), colors.subtle)
							name.MaxLines, made.MaxLines = 1, 1
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name.Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(made.Layout))
						}),
					)
				})
			})
		})
	})
}
