package ui

import (
	"fmt"
	"slices"
	"testing"

	"gioui.org/layout"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func treeFixture(t *testing.T) *App {
	t.Helper()
	a := sourceFixture(t)
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	a.desktopEntries = entries
	a.navigate(viewDiscover)
	return a
}

func TestEveryCategoryHasOnePlaceInTheTree(t *testing.T) {
	placed := slices.Concat(shellCategories, lookCategories, panelCategories)
	for _, c := range desktopcatalog.Categories {
		n := 0
		for _, id := range placed {
			if id == c.ID {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s has %d places in the tree", c.ID, n)
		}
	}
	if len(placed) != len(desktopcatalog.Categories) {
		t.Errorf("the tree names %d categories, the catalogue %d", len(placed), len(desktopcatalog.Categories))
	}
}

func TestEveryCatalogueEntryIsReachable(t *testing.T) {
	a := treeFixture(t)
	shown := map[string]bool{}
	for _, f := range a.tree() {
		for _, r := range f.rows {
			if !isDesktopView(r.view) {
				continue
			}
			for _, e := range desktopcatalog.BrowseFilter(a.desktopEntries, r.view[len(desktopPrefix):], "") {
				shown[e.ID()], shown[e.Release.ID] = true, true
			}
		}
	}
	for _, e := range a.desktopEntries {
		if !shown[e.ID()] && !shown[e.Release.ID] {
			t.Errorf("no row of the tree leads to %s", e.ID())
		}
	}
}

func TestTheTreeFollowsTheSources(t *testing.T) {
	a := treeFixture(t)
	for mask := range 16 {
		t.Run(fmt.Sprint(mask), func(t *testing.T) {
			next := state.SourceChoices{Customisations: mask&1 != 0, Apps: mask&2 != 0, Nix: mask&4 != 0, Flatpak: mask&8 != 0}
			if !a.saveSourceChoices(next) {
				t.Fatal(a.status)
			}
			folders := a.tree()
			if mask == 0 && len(folders) != 0 {
				t.Fatalf("%d folders with every source off", len(folders))
			}
			for _, f := range folders {
				if f.id != viewDiscover && len(f.rows) == 0 {
					t.Errorf("%s is empty", f.id)
				}
				for _, r := range f.rows {
					if !a.viewEnabled(r.view) {
						t.Errorf("%s leads to a page that is off", r.id)
						continue
					}
					a.openTreeRow(r)
					got, row, ok := a.openRow()
					if !ok || got.id != f.id || row.id != r.id || a.view != r.view || a.openFolder != f.id {
						t.Errorf("%s/%s opened %s/%s (%v) with %q open", f.id, r.id, got.id, row.id, ok, a.openFolder)
					}
				}
			}
		})
	}
}

func TestOneFolderIsOpenAtATime(t *testing.T) {
	a := treeFixture(t)
	a.toggleFolder("shells")
	a.toggleFolder("look")
	if a.openFolder != "look" {
		t.Fatalf("open: %q", a.openFolder)
	}
	a.toggleFolder("look")
	if a.openFolder != "" {
		t.Fatalf("a second press left %q open", a.openFolder)
	}
	a.navigate(desktopPrefix + "dock")
	if a.openFolder != "shells" {
		t.Fatalf("docks opened %q", a.openFolder)
	}
	a.openCreator("aethctl")
	if _, row, ok := a.openRow(); a.openFolder != "creators" || !ok || row.creator != "aethctl" {
		t.Fatalf("a creator opened %q, row %+v", a.openFolder, row)
	}
	a.navigate(desktopPrefix + "all")
	if _, _, ok := a.openRow(); a.openFolder != "creators" || ok {
		t.Fatalf("the page of everything belongs to no row, yet %q is open and ok is %v", a.openFolder, ok)
	}
	open := 0
	for _, row := range a.marketNavigation() {
		if row.expanded {
			open++
		}
	}
	if open != 1 {
		t.Fatalf("%d folders drawn open", open)
	}
}

func TestARefreshKeepsThePlace(t *testing.T) {
	a := treeFixture(t)
	a.navigate(desktopPrefix + "dock")
	a.desktopList.Position = layout.Position{First: 2, BeforeEnd: true}
	_, before, _ := a.openRow()
	another := desktopcatalog.Filter(a.desktopEntries, "dock", "")[0]
	another.Release.ID = "another-dock"
	a.desktopEntries = append(slices.Clone(a.desktopEntries), another)
	folder, after, ok := a.openRow()
	if !ok || folder.id != "shells" || a.openFolder != "shells" || after.id != before.id || a.desktopList.Position.First != 2 {
		t.Fatalf("the refresh moved the page: %s/%s, open %q, first %d", folder.id, after.id, a.openFolder, a.desktopList.Position.First)
	}
	if after.count != before.count+1 {
		t.Fatalf("count %d, want %d", after.count, before.count+1)
	}
}

// A shut Library shows that updates wait inside it.
func TestTheShutLibraryCarriesTheUpdates(t *testing.T) {
	a := treeFixture(t)
	app := model.Application{ID: "one", Name: "One", Categories: []string{"Test"}, Variants: map[model.Distro][]model.Variant{
		a.selected: {{Kind: model.ProviderFlatpak, Package: "one"}}}}
	library := func() marketNav {
		for _, row := range a.marketNavigation() {
			if row.id == "library" {
				return row
			}
		}
		t.Fatal("no library")
		return marketNav{}
	}
	if library().dot {
		t.Fatal("a dot without updates")
	}
	a.updates = []service.Update{{Installed: service.Installed{App: app}}}
	if !library().dot {
		t.Fatal("no dot with an update waiting")
	}
	a.toggleFolder("library")
	if library().dot {
		t.Fatal("the open folder shows its rows, not the dot")
	}
}
