package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func sourceFixture(t *testing.T) *App {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := storefrontFixture(t)
	// The installed scan runs flatpak, which writes into the temp cache; cleanups
	// run last-first, so this waits for it before the temp dirs go.
	a.scanCh = make(chan scanResult, 2)
	t.Cleanup(func() {
		if a.scanBusy {
			select {
			case <-a.scanCh:
			case <-time.After(45 * time.Second):
			}
		}
	})
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	a.state = st
	a.host.Distro = model.DistroNixOS
	a.view = viewPreferences
	return a
}

func TestSourceChoicesHideInstalledCategories(t *testing.T) {
	a := sourceFixture(t)
	a.desktopReceipts = []desktopcatalog.Receipt{{ID: "arcane", Category: "subshells"}}
	official := catalog.RyokuApplications()[0]
	newApp := func(id string, kinds ...model.ProviderKind) model.Application {
		app := model.Application{ID: id, Name: id, Categories: []string{"Test"}, Variants: map[model.Distro][]model.Variant{}}
		for _, kind := range kinds {
			app.Variants[a.selected] = append(app.Variants[a.selected], model.Variant{Kind: kind, Package: id})
		}
		return app
	}
	flat := newApp("visibility-flat", model.ProviderFlatpak)
	nix := newApp("visibility-nix", model.ProviderNixProfile)
	mixed := newApp("visibility-mixed", model.ProviderFlatpak, model.ProviderNixProfile)
	a.catalog.Merge([]model.Application{flat, nix, mixed})
	a.installed = []service.Installed{{App: flat}, {App: nix}, {App: mixed}, {App: mixed, VariantIndex: 1}, {App: official}}
	for _, entry := range a.installed {
		a.updates = append(a.updates, service.Update{Installed: entry})
	}
	for mask := 0; mask < 16; mask++ {
		t.Run(fmt.Sprint(mask), func(t *testing.T) {
			next := state.SourceChoices{Customisations: mask&1 != 0, Apps: mask&2 != 0, Nix: mask&4 != 0, Flatpak: mask&8 != 0}
			if !a.saveSourceChoices(next) {
				t.Fatal(a.status)
			}
			software := next.Apps || next.Nix || next.Flatpak
			nav := map[string]bool{}
			for _, f := range a.tree() {
				nav[f.id] = true
				for _, r := range f.rows {
					nav[r.id] = true
				}
			}
			for id, want := range map[string]bool{
				viewDiscover:    next.Customisations || software,
				"look":          next.Customisations,
				"apps":          software,
				"library":       next.Customisations || software,
				viewUpdates:     next.Customisations || software,
				"software:apps": next.Apps, "software:nix": next.Nix, "software:flatpak": next.Flatpak,
				viewCreators: next.Customisations || next.Apps,
			} {
				if nav[id] != want {
					t.Errorf("%s visible=%v want %v", id, nav[id], want)
				}
			}
			if len(a.desktopReceipts) != 1 || len(a.installed) != 5 {
				t.Fatal("source change removed installed data")
			}
			expected := 0
			for _, enabled := range []bool{next.Apps, next.Flatpak, next.Nix, next.Flatpak || next.Nix} {
				if enabled {
					expected++
				}
			}
			if got := a.visibleInstalledCount(false); got != expected || a.visibleInstalledCount(true) != expected {
				t.Fatalf("installed/update count = %d/%d, want %d", got, a.visibleInstalledCount(true), expected)
			}
			for _, tc := range []struct {
				app  model.Application
				want bool
			}{{official, next.Apps}, {flat, next.Flatpak}, {nix, next.Nix}, {mixed, next.Nix || next.Flatpak}} {
				if a.softwareVisible(tc.app) != tc.want || a.appInstalled(tc.app.ID) != tc.want {
					t.Errorf("wrong visibility for %s", tc.app.ID)
				}
			}
			if a.variantEnabled(official.Variants[a.selected][0]) != next.Apps {
				t.Fatal("official app availability incorrectly depends on Nixpkgs toggle")
			}
			a.view, a.source, a.category = viewBrowse, sourceAll, "All"
			want := 0
			if next.Flatpak {
				want++
			}
			if next.Nix {
				want++
			}
			if next.Flatpak || next.Nix {
				want++
			}
			if got := len(a.search("visibility-").apps); got != want {
				t.Fatalf("%d search results, want %d", got, want)
			}
			found := false
			for _, app := range a.search("Ryotunes").apps {
				if app.ID == official.ID {
					found = true
				}
			}
			if found != next.Apps {
				t.Fatal("official search leaked or omitted application")
			}
			if !next.Customisations {
				a.navigate("desktop:installed")
				if a.view != a.landingView() {
					t.Fatal("disabled desktop page reachable")
				}
			}
			if !software {
				a.navigate(viewInstalled)
				if a.view != a.landingView() {
					t.Fatal("disabled software page reachable")
				}
			}
			if !next.Customisations && !software && a.landingView() != viewPreferences {
				t.Fatal("no-source state must open Preferences")
			}
			a.navigate(viewPreferences)
		})
	}
}

func TestNativeExplicitSourceChoicesPersist(t *testing.T) {
	a := sourceFixture(t)
	a.selected, a.host.Distro = model.DistroArch, model.DistroArch
	next := state.SourceChoices{Nix: true}
	if !a.saveSourceChoices(next) {
		t.Fatal(a.status)
	}
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	a.state = st
	if got := a.sourceChoices(); got != next {
		t.Fatalf("explicit native selection overwritten: %+v", got)
	}
	a.source = "nix-flake"
	a.ensureDiscoverCache()
	if len(a.discoverApps) != 0 {
		t.Fatal("disabled Ryoku apps remained searchable")
	}
}

func TestSourceChoiceSaveFailureRollsBack(t *testing.T) {
	a := sourceFixture(t)
	old := a.sourceChoices()
	dir := filepath.Join(os.Getenv("XDG_STATE_HOME"), "ryostore-app")
	if err := os.WriteFile(dir, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.saveSourceChoices(state.SourceChoices{}) || a.sourceChoices() != old || !a.statusBad {
		t.Fatal("failed save mutated settings")
	}
}

func TestPreferenceFlatpakSwitchSavesImmediately(t *testing.T) {
	a := settingsFixture(t)
	a.host.Distro, a.selected = model.DistroNixOS, model.DistroNixOS
	d := newSettingsDriver(a, 1000, 1500)
	flatpakAt := -1
	for y := 0; y < d.height && flatpakAt < 0; y += 3 {
		before := stateOf(a)
		d.click(controlColumn, y)
		if a.sourceChoices().Flatpak {
			if !reflect.DeepEqual(before, stateOf(a)) {
				// another switch went; step clear of its row
				y += 60
			}
			continue
		}
		flatpakAt = y
	}
	if flatpakAt < 0 {
		t.Fatal("no press on the page turned Flatpak off")
	}
	st, err := state.Open()
	if err != nil || st.Data.Sources == nil || st.Data.Sources.Flatpak {
		t.Fatalf("toggle was not immediately saved: %v", err)
	}
	d.click(controlColumn, flatpakAt)
	if !a.sourceChoices().Flatpak {
		t.Fatal("second click did not re-enable Flatpak")
	}
}
