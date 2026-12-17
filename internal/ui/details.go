package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) galleryThumbButton(id string, index int) *kit.Click {
	if a.galleryThumbButtons == nil {
		a.galleryThumbButtons = map[string]*kit.Click{}
	}
	key := fmt.Sprintf("%s:%d", id, index)
	click := a.galleryThumbButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.galleryThumbButtons[key] = click
	}
	return click
}

func (a *App) appCategoryLabel(item model.Application) string {
	if item.Ecosystem != nil && !item.Ecosystem.Independent {
		return "Ryoku"
	}
	if len(item.Categories) > 0 && item.Categories[0] != "" {
		return item.Categories[0]
	}
	return "Application"
}

func (a *App) similarApplications(item model.Application, n int) []model.Application {
	var from []model.Application
	if item.Ecosystem != nil {
		from = append(a.officialShowcaseApps(), a.curatedApps(communityApps)...)
	} else if a.catalog != nil {
		from = a.catalog.BrowseFor(a.selected, "", a.appCategoryLabel(item), a.browseProviders(), false).Apps
	}
	var out []model.Application
	for _, other := range from {
		if len(out) < n && other.ID != item.ID && !bundledApp(other.ID) && a.softwareVisible(other) && (item.Ecosystem != nil || other.Ecosystem == nil) {
			out = append(out, other)
		}
	}
	return out
}

func (a *App) applicationDetail(gtx layout.Context, item model.Application) layout.Dimensions {
	if a.backButton.Clicked(gtx) {
		a.selectedID = ""
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	a.loadMetadata(item)
	a.updateMethodSelection(gtx, item)
	selected, ok := a.variantSelection[item.ID]
	if variants := item.Variants[a.selected]; !ok || selected < 0 || selected >= len(variants) {
		selected = a.defaultVariant(item)
		a.variantSelection[item.ID] = selected
	}
	shown, pictures := a.enriched(item), a.appPictures(item)
	p := product{
		id: item.ID, name: shown.Name, summary: shown.Summary, about: shown.Description,
		icon:     func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 88) },
		maker:    func(gtx layout.Context) layout.Dimensions { return a.appMaker(gtx, shown) },
		pictures: len(pictures),
		picture:  func(i int, _ bool) (paint.ImageOp, bool) { return a.screenshot(item.ID, pictures[i]) },
		buy:      func(gtx layout.Context) layout.Dimensions { return a.appBuy(gtx, item, selected) },
		facts:    a.appFacts(item, selected),
		back:     &a.backButton, list: &a.detailList, start: a.appDetailMotionStart,
	}
	if others := a.similarApplications(item, tileColumns(gtx)); len(others) > 0 {
		title := "More " + strings.ToLower(a.appCategoryLabel(item)) + " apps"
		if item.Ecosystem != nil {
			title = "More made for Ryoku"
		} else if a.appCategoryLabel(item) == "Application" {
			title = "More apps"
		}
		p.more = append(p.more, discoverSection{id: "kin", title: title, build: func(gtx layout.Context) layout.Dimensions {
			return cellGrid(gtx, tileColumns(gtx), len(others), func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, others[i]) })
		}})
	}
	return a.productPage(gtx, p)
}

// appPictures are the numbers of an app's screenshots, without those that could
// not be fetched.
func (a *App) appPictures(item model.Application) []int {
	if item.Ecosystem != nil {
		return a.screenshotIndices(item.ID)
	}
	n := min(4, len(item.Screenshots))
	if data, ok := a.metadataFor(item.ID); ok {
		n = max(n, min(4, len(data.Screenshots)))
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	var out []int
	for i := range n {
		if _, here := a.screenshots[item.ID][i]; here || a.imageFailedAt[imageAssetKey(item.ID, "screenshot", i)].IsZero() {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) appMaker(gtx layout.Context, item model.Application) layout.Dimensions {
	var children []layout.FlexChild
	switch name := strings.TrimSpace(item.Developer); {
	case item.Ecosystem != nil && item.Ecosystem.Independent:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.makerLink(gtx, "app:"+item.ID, name, colors.bright)
		}))
	case name != "":
		l := label(a.theme, 13, "By "+name, colors.bright)
		l.MaxLines = 1
		children = append(children, layout.Rigid(l.Layout))
	}
	if a.teamApp(item) {
		children = append(children, layout.Rigid(layout.Spacer{Width: 10}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.teamBadge(gtx, false) }))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (a *App) appFacts(item model.Application, selected int) []kit.Fact {
	facts := []kit.Fact{{Label: "Category", Value: a.appCategoryLabel(item)}}
	if name, ok := strings.CutPrefix(item.ID, "ryoku:"); ok && item.Ecosystem != nil && a.counts.enabled {
		if n := a.counts.totals["apps/"+name]; n >= 5 {
			facts = append(facts, kit.Fact{Label: "Reported installs", Value: formatCount(int(n-n%5)) + "+"})
		}
	}
	if variants := item.Variants[a.selected]; selected >= 0 && selected < len(variants) {
		v := variants[selected]
		if v.Version != "" {
			facts = append(facts, kit.Fact{Label: "Version", Value: v.Version, Mono: engraved()})
		}
		from := sourceName(v)
		facts = append(facts, kit.Fact{Label: "Comes from", Value: strings.ToUpper(from[:1]) + from[1:]})
		if v.Package != "" && !catalog.CommunityVariant(v) {
			facts = append(facts, kit.Fact{Label: "Package", Value: v.Package, Mono: engraved()})
		}
	}
	return facts
}

// appBuy is what can be done with an app: its buttons, then where it comes from
// when there is a choice.
func (a *App) appBuy(gtx layout.Context, item model.Application, selected int) layout.Dimensions {
	if j := a.activeJob(item.ID); j != nil {
		return a.jobNote(gtx, j)
	}
	variants := item.Variants[a.selected]
	var children []layout.FlexChild
	add := func(w layout.Widget) {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: 10}.Layout))
		}
		children = append(children, layout.Rigid(w))
	}
	say := func(text string) {
		if text != "" {
			add(label(a.theme, 13, text, colors.subtle).Layout)
		}
	}
	act := func(plaque *kit.Plaque, text string, primary, enabled bool, press func()) {
		if enabled && plaque.Clicked(gtx) {
			press()
			gtx.Execute(op.InvalidateCmd{})
		}
		add(func(gtx layout.Context) layout.Dimensions { return a.wideButton(gtx, plaque, text, primary, enabled) })
	}
	control := func(action string) *kit.Plaque { return a.managementControl("page:"+item.ID, action) }
	site := func(primary bool) {
		if item.Homepage != "" {
			act(control("site"), choose(strings.HasPrefix(item.Homepage, "https://github.com/"), "GitHub  ↗", "Website  ↗"), primary, true, func() { openLink(item.Homepage) })
		}
	}

	fits := selected >= 0 && selected < len(variants)
	switch {
	case !fits:
		if item.Ecosystem != nil && item.Ecosystem.Independent && len(variants) > 0 {
			say("Install Nix from the store's Settings first, then come back here.")
		} else if item.Ecosystem != nil {
			say(item.Ecosystem.Reason)
		} else {
			say("No source you turned on has this app for your computer.")
		}
	case variants[selected].Kind == model.ProviderNixConfig:
		act(&a.actionButton, choose(a.showConfig, "Hide the lines to add", "Show the lines to add"), true, true, func() { a.showConfig = !a.showConfig })
		if a.showConfig {
			add(func(gtx layout.Context) layout.Dimensions { return a.nixConfigGuide(gtx, variants[selected]) })
		}
	case a.isChecking(item.ID):
		act(&a.actionButton, "Checking…", true, false, nil)
	case a.service.VariantInstalled(item.ID, selected):
		if command, ok := launchCommand(item, variants[selected]); ok {
			act(control("open"), "Open", true, true, func() { a.launchApplication(item.Name, command) })
		}
		if a.hasUpdate(item.ID, selected) {
			act(control("update"), "Update", true, true, func() { a.changeApp(item, selected, provider.Update) })
		}
		act(control("remove"), "Remove", false, true, func() { a.changeApp(item, selected, provider.Remove) })
	case !a.methodAvailable(variants[selected]):
		act(&a.actionButton, "Install", true, false, nil)
		say(choose(variants[selected].Kind == model.ProviderNixProfile, "This needs Nix. Install it from the store's Settings, then come back here.", "Your computer cannot use this source yet. Choose another one below."))
	default:
		act(&a.actionButton, "Install", true, true, func() { a.changeApp(item, selected, provider.Install) })
	}
	site(false)
	if j := a.jobFor(item.ID); j != nil && j.state == jobFailed {
		add(label(a.theme, 13, a.jobText(j)+". "+transactionError(j.err, j.output), colors.bad).Layout)
	}
	if fits {
		say(variants[selected].Notes)
	}
	if !a.teamApp(item) {
		add(func(gtx layout.Context) layout.Dimensions { return a.outsideNote(gtx, "Not made by the Ryoku team.") })
	}
	var from []int
	for i, v := range variants {
		if a.variantEnabled(v) {
			from = append(from, i)
		}
	}
	if len(from) > 1 {
		add(label(a.theme, 12, "Where to get it", colors.subtle).Layout)
		for _, i := range from {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: choose(i == from[0], layout.Inset{Top: 8}.Top, 0)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.methodOption(gtx, item, i, i == selected) })
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// bundledApps come with every Ryoku desktop, so the store does not offer them.
// They stay in the catalogue for what is already installed.
var bundledApps = []string{"ryoku:ryomanager", "ryoku:ryostore", "ryoku:ryoku-settings", "ryoku:ryoku-hub", "ryoku:waifu2x-ncnn-vulkan"}

func bundledApp(id string) bool { return slices.Contains(bundledApps, id) }

func (a *App) openDetail(item model.Application) {
	if !a.softwareVisible(item) {
		return
	}
	a.dropGalleries()
	a.selectedID, a.desktopSelected = item.ID, ""
	a.navigationExpanded = a.navigationExpanded && !a.narrow
	a.galleryIndex, a.galleryFrom = 0, 0
	a.galleryMotionStart = time.Time{}
	a.galleryList.Position = layout.Position{}
	a.appDetailMotionStart = time.Now()
	if a.variantSelection == nil {
		a.variantSelection = map[string]int{}
	}
	a.variantSelection[item.ID] = a.preferredVariant(item)
	a.showConfig = false
	a.detailList.Position = layout.Position{}
	a.inspect(item)
	a.loadMetadata(item)
}
