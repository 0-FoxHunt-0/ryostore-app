package ui

import (
	"image"
	"strings"
	"testing"
)

func TestACreatorsItemsByKind(t *testing.T) {
	a := treeFixture(t)
	a.openCreator("aethctl")
	var maker creatorProfile
	for _, p := range a.creatorProfiles() {
		if p.name == "aethctl" {
			maker = p
		}
	}
	whole, parts := 0, 0
	for _, g := range a.creatorGroups(maker) {
		if g.id == creatorParts {
			parts = len(g.items)
			continue
		}
		whole += len(g.items) + len(g.apps)
		for _, e := range g.items {
			if e.Part != "" {
				t.Errorf("the part %s stands among whole items", e.ID())
			}
		}
	}
	if whole != maker.items() || parts != len(maker.components) {
		t.Fatalf("%d whole items and %d parts, want %d and %d", whole, parts, maker.items(), len(maker.components))
	}

	w := newStoreWindow(a, image.Pt(1280, 2400))
	said := w.labels()
	if !strings.Contains(said, "Everything (22)") || !strings.Contains(said, "RyoManager") {
		t.Error("the page does not begin with everything")
	}
	w.click(t, "Show all 14")
	if a.creatorFilter != "fastfetch" {
		t.Fatalf("shows %q", a.creatorFilter)
	}
	if said := w.labels(); strings.Contains(said, "RyoManager") || !strings.Contains(said, "Show 2 more") {
		t.Error("the page shows other kinds, or all at once")
	}
	w.click(t, "Show 2 more")
	if said := w.labels(); strings.Contains(said, "more\n") {
		t.Error("there is still more")
	}
	// another creator begins with everything again
	a.openCreator("dodo986")
	if a.creatorFilter != "" {
		t.Error("the choice went with us to another creator")
	}
}
