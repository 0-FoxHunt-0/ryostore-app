package ui

import (
	"fmt"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
)

// The store's sidebar is a file tree: folders, one open at a time, and the
// pages inside them. Pages read their place, name and number from it too.

type treeFolder struct {
	id, numeral, title, gloss string
	rows                      []treeRowSpec // none for Discover, which is a page itself
}

type treeRowSpec struct {
	id, view, title  string
	source, category string // for the rows that open viewBrowse
	creator          string // for the rows that open a creator's page
	count            int    // -1 hides it
	lit              bool   // the count asks for something
}

// Where each desktop category lives. A category of the catalogue that is in
// none of these can't be found: TestEveryCategoryHasOnePlaceInTheTree.
var (
	shellCategories = []string{"subshells", "bar", "dock", "launcher", "desktopWidgets", "sidebar", "overview"}
	lookCategories  = []string{"rice", "colorscheme", "lockscreen", "fastfetch", "preset"}
	panelCategories = []string{"settings", "notification", "wallpaperPicker", "osd", "powerMenu", "clipboard", "recording", "polkit", "cheatsheet"}
)

func (a *App) tree() []treeFolder {
	if !a.marketplaceEnabled() {
		return nil
	}
	choices := a.sourceChoices()
	folders := []treeFolder{{id: viewDiscover, numeral: "00", title: "Discover", gloss: "発見"}}
	add := func(id, numeral, title, gloss string, rows []treeRowSpec) {
		if len(rows) > 0 {
			folders = append(folders, treeFolder{id, numeral, title, gloss, rows})
		}
	}
	if a.viewEnabled(viewCreators) {
		var rows []treeRowSpec
		for _, p := range a.creatorProfiles() {
			rows = append(rows, treeRowSpec{id: "creator:" + creatorKey(p.name), view: viewCreators, title: p.name, creator: p.name, count: p.items()})
		}
		rows = append(rows, treeRowSpec{id: "creators:all", view: viewCreators, title: "All creators", count: len(rows)})
		add("creators", "01", "Creators", "作者", rows)
	}
	if choices.Customisations {
		add("shells", "02", "Shells", "外殻", a.categoryRows(shellCategories))
		add("look", "03", "Look", "外観", a.categoryRows(lookCategories))
		add("panels", "04", "Panels", "盤面", a.categoryRows(panelCategories))
	}
	var apps []treeRowSpec
	app := func(on bool, id, title, source, category string) {
		if on {
			apps = append(apps, treeRowSpec{id: "software:" + id, view: viewBrowse, title: title, source: source, category: category, count: -1})
		}
	}
	app(choices.Apps, "apps", "Ryoku apps", "nix-flake", "All")
	app(choices.Nix, "nix", "Nixpkgs", "nix-profile", "All")
	app(choices.Flatpak, "flatpak", "Flatpak", "flatpak", "All")
	// Ryoku's own apps have no such categories, so these wait for a big source
	big := choices.Nix || choices.Flatpak
	app(big, "creative", "Creative", sourceAll, "Graphics")
	app(big, "gaming", "Gaming", sourceAll, "Gaming")
	app(big, "development", "Development", sourceAll, "Development")
	add("apps", "05", "Apps", "応用", apps)

	installed := 0
	if choices.Customisations {
		installed = len(a.desktopReceipts)
	}
	if a.softwareEnabled() {
		installed += a.visibleInstalledCount(false)
	}
	library := []treeRowSpec{{id: viewInstalled, view: a.installedPage(), title: "Installed", count: orHidden(installed)}}
	if a.viewEnabled(viewUpdates) {
		updates := a.visibleInstalledCount(true) + len(a.desktopUpdates())
		library = append(library, treeRowSpec{id: viewUpdates, view: viewUpdates, title: "Updates", count: orHidden(updates), lit: updates > 0})
	}
	add("library", "06", "Library", "書庫", library)
	return folders
}

func orHidden(n int) int {
	if n == 0 {
		return -1
	}
	return n
}

// categoryRows leaves out a category with nothing in it, except Rices, whose
// page says how to share the first one.
func (a *App) categoryRows(ids []string) []treeRowSpec {
	counts := a.categoryCounts()
	var rows []treeRowSpec
	for _, id := range ids {
		if counts[id] == 0 && id != "rice" {
			continue
		}
		title := desktopViewLabel(desktopPrefix + id)
		if id == "launcher" {
			title = "Launchers"
		}
		rows = append(rows, treeRowSpec{id: desktopPrefix + id, view: desktopPrefix + id, title: title, count: orHidden(counts[id])})
	}
	return rows
}

func (a *App) categoryCounts() map[string]int {
	a.countEntries()
	return a.entryCounts
}

// pictured is the entry whose picture stands for e: a part without one shows
// the desktop it comes from.
func (a *App) pictured(e desktopcatalog.Entry) desktopcatalog.Entry {
	if len(e.Artwork()) == 0 {
		a.countEntries()
		if whole, ok := a.wholeEntries[e.ProductCategory()+"/"+e.Release.ID]; ok {
			return whole
		}
	}
	return e
}

// countEntries keeps what is asked for many times a frame and only changes with
// the catalogue.
func (a *App) countEntries() {
	same := len(a.countedEntries) == len(a.desktopEntries) && (len(a.desktopEntries) == 0 || &a.countedEntries[0] == &a.desktopEntries[0])
	if a.entryCounts == nil || !same {
		a.entryCounts, a.countedEntries = map[string]int{}, a.desktopEntries
		for _, e := range desktopcatalog.BrowseFilter(a.desktopEntries, "", "") {
			a.entryCounts[e.Category]++
		}
		a.wholeEntries = map[string]desktopcatalog.Entry{}
		for _, e := range a.desktopEntries {
			if e.Part == "" {
				a.wholeEntries[e.ProductCategory()+"/"+e.Release.ID] = e
			}
		}
	}
}

// openRow is the tree's row for the page on show. Discover has no row but is in
// the tree; Settings and the page of everything are not.
func (a *App) openRow() (treeFolder, treeRowSpec, bool) { return a.openRowOf(a.tree()) }

func (a *App) openRowOf(folders []treeFolder) (treeFolder, treeRowSpec, bool) {
	for _, f := range folders {
		if f.id == a.view && len(f.rows) == 0 {
			return f, treeRowSpec{id: f.id, view: f.id, title: f.title, count: -1}, true
		}
		for _, r := range f.rows {
			if a.showsRow(r) {
				return f, r, true
			}
		}
	}
	return treeFolder{}, treeRowSpec{}, false
}

func (a *App) showsRow(r treeRowSpec) bool {
	switch r.view {
	case viewBrowse:
		// a source's row stays chosen while its categories are looked through
		return a.view == viewBrowse && a.source == r.source && (r.source != sourceAll || a.category == r.category)
	case viewCreators:
		return a.view == viewCreators && creatorKey(r.creator) == a.creatorSelected
	}
	return a.view == r.view || r.id == viewInstalled && (a.view == viewInstalled || a.view == desktopPrefix+"installed")
}

// installedPage is the page Installed opens on: the apps, unless there are only
// desktop items.
func (a *App) installedPage() string {
	customisations := a.sourceChoices().Customisations
	if !a.softwareEnabled() || customisations && len(a.desktopReceipts) > 0 && a.visibleInstalledCount(false) == 0 {
		return desktopPrefix + "installed"
	}
	return viewInstalled
}

func (a *App) openTreeRow(r treeRowSpec) {
	if r.creator != "" {
		a.openCreator(r.creator)
		return
	}
	a.navigate(r.view)
	if r.view == viewBrowse {
		a.source, a.category = r.source, r.category
	}
	a.followPage()
}

// followPage opens the folder of the page on show. A page outside the tree, or
// Discover, leaves the folders as they are.
func (a *App) followPage() {
	if f, _, ok := a.openRow(); ok && len(f.rows) > 0 {
		a.openFolder = f.id
	}
}

func (a *App) toggleFolder(id string) {
	if a.openFolder == id {
		id = ""
	}
	a.openFolder = id
}

// marketNav is one line of the sidebar.
type marketNav struct {
	id, title, numeral, gloss, trailing string
	heading, expanded                   bool // a folder
	depth                               int
	selected                            bool // the page on show, or the shut folder that holds it
	holds                               bool // a folder, or a row of the folder, that holds the page
	lit, dot, last                      bool
	creator                             string
	row                                 treeRowSpec
}

type animatedNavRow struct {
	nav            marketNav
	scale          float32
	expandProgress float32
}

// treeLines are the lines to draw. The narrow rail has room for the folders
// only; progress says how far a folder is open.
func (a *App) treeLines(rail bool, progress func(id string, open bool) float32) []animatedNavRow {
	var lines []animatedNavRow
	folders := a.tree()
	openIn, openRow, ok := a.openRowOf(folders)
	for _, f := range folders {
		holds := ok && openIn.id == f.id
		if len(f.rows) == 0 {
			lines = append(lines, animatedNavRow{nav: marketNav{id: f.id, title: f.title, numeral: f.numeral, gloss: f.gloss, selected: holds, holds: holds, row: treeRowSpec{id: f.id, view: f.id}}, scale: 1})
			continue
		}
		open := a.openFolder == f.id && !rail
		unfolded := progress(f.id, open)
		head := marketNav{id: f.id, title: f.title, numeral: f.numeral, gloss: f.gloss, heading: true, expanded: open, holds: holds, selected: holds && !open}
		if !open {
			head.trailing = fmt.Sprint(len(f.rows))
			if f.id == "creators" {
				head.trailing = fmt.Sprint(len(f.rows) - 1)
			}
			for _, r := range f.rows {
				if r.lit {
					head.dot, head.trailing = true, ""
				}
			}
		}
		lines = append(lines, animatedNavRow{nav: head, scale: 1, expandProgress: unfolded})
		if unfolded <= 0.001 {
			continue
		}
		for i, r := range f.rows {
			line := marketNav{id: r.id, title: r.title, depth: 1, selected: open && holds && r.id == openRow.id, holds: holds, lit: r.lit, last: i == len(f.rows)-1, creator: r.creator, row: r}
			if r.count >= 0 {
				line.trailing = fmt.Sprint(r.count)
			}
			lines = append(lines, animatedNavRow{nav: line, scale: unfolded})
		}
	}
	return lines
}

// marketNavigation is what the sidebar lists, at rest.
func (a *App) marketNavigation() []marketNav {
	var rows []marketNav
	for _, line := range a.treeLines(false, func(_ string, open bool) float32 { return choose[float32](open, 1, 0) }) {
		rows = append(rows, line.nav)
	}
	return rows
}
