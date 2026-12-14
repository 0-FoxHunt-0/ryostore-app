package ui

import (
	"image"
	"slices"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func TestDiscoverOrder(t *testing.T) {
	a := treeFixture(t)
	for _, tc := range []struct {
		name    string
		choices state.SourceChoices
		want    []string
	}{
		{"everything", state.SourceChoices{Customisations: true, Apps: true, Nix: true, Flatpak: true}, []string{"featured", "creators", "new", "ryoku", "devs", "creative", "gaming", "everyday"}},
		{"without desktop items", state.SourceChoices{Apps: true, Nix: true, Flatpak: true}, []string{"creators", "ryoku", "devs", "creative", "gaming", "everyday"}},
		{"only desktop items", state.SourceChoices{Customisations: true}, []string{"featured", "creators", "new"}},
	} {
		if !a.saveSourceChoices(tc.choices) {
			t.Fatal(a.status)
		}
		var got []string
		for _, s := range a.discoverSections() {
			got = append(got, s.id)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNewFromCreators(t *testing.T) {
	a := treeFixture(t)
	got := a.newest(a.featuredDesktopEntries())
	if len(got) != 3 {
		t.Fatalf("%d new items", len(got))
	}
	for i, e := range got {
		if e.Part != "" || acceptedAt(e.CreditID()).IsZero() {
			t.Errorf("%s is a part or has no date", e.ID())
		}
		if i > 0 && acceptedAt(e.CreditID()).After(acceptedAt(got[i-1].CreditID())) {
			t.Errorf("%s is newer than the one before it", e.ID())
		}
		for _, f := range a.featuredDesktopEntries() {
			if f.ID() == e.ID() {
				t.Errorf("%s is featured above", e.ID())
			}
		}
	}
	for _, e := range a.desktopEntries {
		if e.Part == "" && acceptedAt(e.CreditID()).After(acceptedAt(got[0].CreditID())) && !slices.ContainsFunc(a.featuredDesktopEntries(), sameEntry(e)) {
			t.Errorf("%s is newer than everything shown", e.ID())
		}
	}
}

func TestTheBannerNamesTheMaker(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	if _, ok := w.find("Get Arcane"); !ok {
		t.Error("the banner does not offer Arcane")
	}
	w.click(t, "View submissions by aethctl")
	if a.creatorSelected != "aethctl" {
		t.Fatalf("the banner's maker opened %q", a.creatorSelected)
	}
}

func TestSeeAllCreators(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 2400))
	w.click(t, "See all creators")
	if a.view != viewCreators {
		t.Fatalf("opened %s", a.view)
	}
}
