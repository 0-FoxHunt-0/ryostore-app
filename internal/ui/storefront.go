package ui

import (
	"image"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) cardClick(item model.Application) *kit.Click {
	click := a.cardButtons[item.ID]
	if click == nil {
		click = new(kit.Click)
		a.cardButtons[item.ID] = click
	}
	return click
}

func (a *App) applicationIcon(gtx layout.Context, item model.Application, size unit.Dp) layout.Dimensions {
	a.loadIcon(item)
	gtx.Constraints.Min = image.Pt(gtx.Dp(size), gtx.Dp(size))
	gtx.Constraints.Max = gtx.Constraints.Min
	if icon, ok := a.artwork(item.ID); ok {
		return widget.Image{Src: icon, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	return layout.Center.Layout(gtx, heading(a.theme, unit.Sp(18), initials(item.Name), colors.subtle).Layout)
}

func (a *App) curatedApps(ids []string) []model.Application {
	apps := make([]model.Application, 0, len(ids))
	if a.catalog == nil {
		return apps
	}
	for _, id := range ids {
		if item, ok := a.catalog.App(id); ok && a.softwareVisible(item) {
			apps = append(apps, item)
		}
	}
	return apps
}

// discoverSection is a block of the front page under its own heading; one
// without a title draws its own.
type discoverSection struct {
	id, title string
	build     layout.Widget
	all       string // what "See all" names
	open      func()
}

func (a *App) cards(entries []desktopcatalog.Entry) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return cellGrid(gtx, choose(len(entries) <= 3, min(3, tileColumns(gtx)), tileColumns(gtx)), len(entries), func(gtx layout.Context, i int) layout.Dimensions { return a.desktopTile(gtx, entries[i]) })
	}
}

func (a *App) discoverSections() []discoverSection {
	var out []discoverSection
	if featured := a.featuredDesktopEntries(); a.sourceChoices().Customisations && len(featured) > 0 {
		out = append(out, discoverSection{"featured", "Featured subshells", a.cards(featured), "subshells", func() { a.navigate(desktopPrefix + "subshells") }})
	}
	if a.spotBoard().Shown(time.Now()) {
		out = append(out, discoverSection{id: "sponsored", title: "Sponsored", build: a.sponsoredRow})
	}
	if makers := a.creatorProfiles(); len(makers) > 0 {
		cols := creatorColumns
		out = append(out, discoverSection{"creators", "Creators", func(gtx layout.Context) layout.Dimensions {
			return cellGrid(gtx, cols(gtx), min(cols(gtx), len(makers)), func(gtx layout.Context, i int) layout.Dimensions { return a.creatorCard(gtx, makers[i]) })
		}, "creators", func() { a.navigate(viewCreators) }})
	}
	if fresh := a.newest(a.featuredDesktopEntries()); len(fresh) > 0 {
		out = append(out, discoverSection{id: "new", title: "New from creators", build: a.cards(fresh)})
	}
	if len(a.officialShowcaseApps()) > 0 {
		out = append(out, discoverSection{id: "ryoku", build: a.officialShowcase})
	}
	if apps := a.curatedApps(communityApps); len(apps) > 0 {
		out = append(out, discoverSection{"devs", "By Ryoku devs", func(gtx layout.Context) layout.Dimensions {
			return cellGrid(gtx, max(1, min(2, gtx.Constraints.Max.X/gtx.Dp(420))), len(apps), func(gtx layout.Context, i int) layout.Dimensions { return a.devAppTile(gtx, apps[i]) })
		}, "apps by Ryoku devs", func() { a.navigate(viewDevApps) }})
	}
	for _, spec := range []struct {
		id, title string
		ids       []string
	}{
		{"creative", "Creative tools", []string{"krita", "inkscape", "kdenlive", "obs-studio", "audacity", "io.github.mifi.losslesscut"}},
		{"gaming", "Gaming", []string{"com.valvesoftware.Steam", "net.lutris.Lutris", "com.heroicgameslauncher.hgl", "com.usebottles.bottles", "org.prismlauncher.PrismLauncher", "godot"}},
		{"everyday", "Everyday software", []string{"firefox", "libreoffice", "md.obsidian.Obsidian", "thunderbird", "com.vscodium.codium", "dev.zed.Zed"}},
	} {
		if apps := a.curatedApps(spec.ids); len(apps) > 0 {
			out = append(out, discoverSection{id: spec.id, title: spec.title, build: func(gtx layout.Context) layout.Dimensions {
				return a.appTiles(gtx, apps)
			}})
		}
	}
	return out
}

func sameEntry(e desktopcatalog.Entry) func(desktopcatalog.Entry) bool {
	return func(other desktopcatalog.Entry) bool { return e.ID() == other.ID() }
}

// newest are the three whole items accepted last, without those shown already.
func (a *App) newest(shown []desktopcatalog.Entry) []desktopcatalog.Entry {
	if !a.sourceChoices().Customisations {
		return nil
	}
	var out []desktopcatalog.Entry
	for _, e := range a.desktopEntries {
		if e.Part == "" && !acceptedAt(e.CreditID()).IsZero() && !slices.ContainsFunc(shown, sameEntry(e)) {
			out = append(out, e)
		}
	}
	out = arrange(out, "", orderNewest)
	return out[:min(3, len(out))]
}

func (a *App) editorialStorefront(gtx layout.Context) layout.Dimensions {
	a.loadSpots(gtx.Now)
	sections := a.discoverSections()
	return a.scrollList(gtx, &a.storefrontList, len(sections)+1, func(gtx layout.Context, index int) layout.Dimensions {
		return layout.Inset{Bottom: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.staggerReveal(gtx, a.motionStart, index, 0, 14, 280*time.Millisecond, 42*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
				if index == 0 {
					return a.promotionalBanner(gtx)
				}
				return a.section(gtx, sections[index-1], index, len(sections))
			})
		})
	})
}

func (a *App) section(gtx layout.Context, s discoverSection, at, of int) layout.Dimensions {
	mark := ""
	if of > 0 {
		mark = kit.Ordinal(at, of)
	}
	if s.title == "" {
		return s.build(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.sectionHead(gtx, s, mark) }),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(s.build),
	)
}

func (a *App) sectionHead(gtx layout.Context, s discoverSection, mark string) layout.Dimensions {
	if s.open == nil {
		return a.ruledSectionHead(gtx, s.title, mark)
	}
	all := a.desktopPlaque("discover-all:" + s.id)
	if all.Clicked(gtx) {
		s.open()
		gtx.Execute(op.InvalidateCmd{})
	}
	button := marketButton{theme: a.theme, plaque: all, text: "See all " + s.all, quiet: true, small: true, Inset: layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return a.ruledSectionHead(gtx, s.title, mark) }),
		layout.Rigid(layout.Spacer{Width: 12}.Layout),
		layout.Rigid(button.Layout),
	)
}

func (a *App) navigate(view string) {
	if !a.viewEnabled(view) {
		view = a.landingView()
	}
	if a.view != view {
		a.promoDeadline = time.Time{}
		a.motionStart = time.Now()
	}
	a.motionFrom = a.view
	a.view = view
	a.query.SetText("")
	a.lastQuery = ""
	a.source = sourceAll
	a.category = "All"
	a.pageMaker, a.pageOrigin, a.pageOrder = "", "", orderNewest
	a.selectedID = ""
	a.desktopSelected = ""
	a.creatorSelected = ""
	a.creatorName = ""
	a.creatorList.Position = layout.Position{}
	a.desktopList.Position = layout.Position{}
	a.desktopDetailList.Position = layout.Position{}
	a.showConfig = false
	a.list.Position = layout.Position{}
	a.storefrontList.Position = layout.Position{}
	a.detailList.Position = layout.Position{}
	a.sourcesOpen = false
	a.followPage()
	if a.narrow {
		a.navigationExpanded = false
	}
	if a.softwareEnabled() && (view == viewInstalled || view == viewUpdates) {
		a.startScan(view == viewUpdates)
	}
}
