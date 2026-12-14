package ui

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func TestAppsByRyokuDevs(t *testing.T) {
	a := treeFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Apps: true}
	row := func() (out treeRowSpec, ok bool) {
		for _, f := range a.tree() {
			for _, r := range f.rows {
				if r.id == viewDevApps {
					return r, true
				}
			}
		}
		return
	}
	r, ok := row()
	if !ok || r.count != 2 {
		t.Fatalf("the sidebar says %+v", r)
	}
	a.openTreeRow(r)
	for _, size := range []image.Point{{760, 2400}, {1280, 1600}} {
		said := newStoreWindow(a, size).labels()
		for _, words := range []string{"By Ryoku devs", "Tendril", "Valen", "View submissions by aethctl", "View submissions by dodo986", "Made by the Ryoku team"} {
			if !strings.Contains(said, words) {
				t.Errorf("%v: the page does not say %q", size, words)
			}
		}
	}
	for _, item := range a.curatedApps(communityApps) {
		if item.Ecosystem == nil || !item.Ecosystem.Independent {
			t.Fatalf("independent project exposed as official: %+v", item)
		}
		if _, ok := a.artwork(item.ID); !ok {
			t.Fatalf("missing bundled icon: %s", item.ID)
		}
		if want := map[string]int{"community:tendril": 6, "community:valen": 4}[item.ID]; len(a.screenshotIndices(item.ID)) != want {
			t.Fatalf("wrong gallery size for %s", item.ID)
		}
		i := slices.IndexFunc(a.creatorProfiles(), func(p creatorProfile) bool { return p.name == item.Developer })
		if i < 0 || !slices.ContainsFunc(a.creatorProfiles()[i].apps, func(other model.Application) bool { return other.ID == item.ID }) {
			t.Errorf("%s is not on the page of %s", item.Name, item.Developer)
		}
	}
	for _, item := range catalog.RyokuApplications() {
		if item.Ecosystem.Independent {
			t.Fatalf("official catalogue contains community project: %s", item.ID)
		}
	}
	if got := a.search("Valen").apps; len(got) == 0 || got[0].ID != "community:valen" {
		t.Fatalf("a search does not find a community project: %+v", got)
	}
	a.state.Data.Sources = &state.SourceChoices{Customisations: true}
	if _, ok := row(); ok || a.viewEnabled(viewDevApps) {
		t.Fatal("the page is there with apps turned off")
	}
}

func TestCommunityInstallMethods(t *testing.T) {
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Apps: true}
	for _, app := range catalog.CommunityApplications() {
		if !app.Supports(a.selected) {
			continue
		}
		variants := app.Variants[a.selected]
		if len(variants) != 1 || !catalog.CommunityVariant(variants[0]) || !a.variantEnabled(variants[0]) {
			t.Fatalf("missing independent Nix install method: %s", app.ID)
		}
		if variants[0].Official {
			t.Fatal("independent package marked official")
		}
		a.state.Data.Sources = &state.SourceChoices{Nix: true, Flatpak: true}
		if a.variantEnabled(variants[0]) {
			t.Fatal("disabled Ryoku Apps still permits community installation")
		}
		a.state.Data.Sources = &state.SourceChoices{Apps: true}
	}
}
