package ui

import (
	"image"
	"testing"

	"gioui.org/io/input"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func wholeEntry(t *testing.T, a *App, id string) desktopcatalog.Entry {
	t.Helper()
	for _, e := range a.desktopEntries {
		if e.Release.ID == id && e.Part == "" {
			return e
		}
	}
	t.Fatalf("no %s in the catalogue", id)
	return desktopcatalog.Entry{}
}

func TestMaker(t *testing.T) {
	a := treeFixture(t)
	nobody := desktopcatalog.Entry{}
	nobody.Release.ID = "nobody"
	iris := wholeEntry(t, a, "iris")
	for _, tc := range []struct {
		e      desktopcatalog.Entry
		name   string
		linked bool
	}{{wholeEntry(t, a, "arcane"), "aethctl", true}, {iris, iris.Release.Author, false}, {nobody, "", false}} {
		if name, linked := a.maker(tc.e); name != tc.name || linked != tc.linked {
			t.Errorf("%s is by %q (%v), want %q (%v)", tc.e.Release.ID, name, linked, tc.name, tc.linked)
		}
	}
}

func TestCardAction(t *testing.T) {
	a := treeFixture(t)
	e := wholeEntry(t, a, "glasspane")
	receipt := desktopcatalog.Receipt{Category: "subshells", ID: "glasspane", Version: e.Release.Version}
	for _, tc := range []struct {
		name     string
		receipts []desktopcatalog.Receipt
		want     cardAction
	}{
		{"not installed", nil, cardGet},
		{"the same version", []desktopcatalog.Receipt{receipt}, cardInstalled},
		{"an older version", []desktopcatalog.Receipt{{Category: "subshells", ID: "glasspane", Version: "0.0.1"}}, cardUpdate},
		{"an older one kept by something else", []desktopcatalog.Receipt{{Category: "subshells", ID: "glasspane", Version: "0.0.1", Source: "system"}}, cardInstalled},
	} {
		a.desktopReceipts = tc.receipts
		if got := a.cardAction(e); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The picture, the maker and the button each have their own place to press.
func TestTheCardHasThreeTargets(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	open := func() {
		a.navigate(viewDiscover)
		a.query.SetText("glasspane")
		w.frames()
	}
	open()
	var nested func(n input.SemanticNode, inside string)
	nested = func(n input.SemanticNode, inside string) {
		if n.Desc.Gestures&input.ClickGesture != 0 {
			if inside != "" {
				t.Errorf("%q lies inside %q", n.Desc.Label, inside)
			}
			inside = n.Desc.Label
		}
		for _, child := range n.Children {
			nested(child, inside)
		}
	}
	nested(w.router.AppendSemantics(nil)[0], "")

	w.click(t, "Glasspane")
	if a.desktopSelected != "glasspane:" {
		t.Errorf("the picture opened %q", a.desktopSelected)
	}
	open()
	w.click(t, "View submissions by aethctl")
	if a.view != viewCreators || a.creatorSelected != "aethctl" {
		t.Errorf("the maker opened %q on %s", a.creatorSelected, a.view)
	}
	open()
	w.click(t, "Get")
	if a.desktopSelected != "glasspane:" || a.desktopJob != "" {
		t.Errorf("the button opened %q and started %q", a.desktopSelected, a.desktopJob)
	}
	// iris names its author, who has no page here
	a.navigate(viewDiscover)
	a.query.SetText("iris")
	w.frames()
	if _, ok := w.find("View submissions by " + wholeEntry(t, a, "iris").Release.Author); ok {
		t.Error("a maker without a page can be pressed")
	}
}

// A desktop item that can be updated is told about and listed with the apps.
func TestDesktopUpdatesAreListed(t *testing.T) {
	a := treeFixture(t)
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "subshells", ID: "glasspane", Version: "0.0.1"}, {Category: "subshells", ID: "iris", Version: wholeEntry(t, a, "iris").Release.Version}}
	updates := func() (row treeRowSpec, ok bool) {
		for _, f := range a.tree() {
			for _, r := range f.rows {
				if r.id == viewUpdates {
					return r, true
				}
			}
		}
		return
	}
	if r, ok := updates(); !ok || r.count != 1 || !r.lit {
		t.Fatalf("the sidebar says %+v", r)
	}
	a.view = viewUpdates
	w := newStoreWindow(a, image.Pt(1280, 820))
	w.click(t, "Update")
	if a.desktopSelected != "glasspane:" {
		t.Fatalf("the update opened %q", a.desktopSelected)
	}
	if !a.saveSourceChoices(state.SourceChoices{Customisations: true}) {
		t.Fatal(a.status)
	}
	if r, ok := updates(); !ok || r.count != 1 || !a.viewEnabled(viewUpdates) {
		t.Fatalf("without software the updates are gone: %+v", r)
	}
}

// A part without a picture shows the desktop it comes from.
func TestAPartWithoutAPictureShowsItsDesktop(t *testing.T) {
	a := treeFixture(t)
	whole := wholeEntry(t, a, "glasspane")
	shown := 0
	for _, e := range a.desktopEntries {
		if e.Release.ID != "glasspane" || e.Part == "" {
			continue
		}
		got := a.pictured(e)
		if len(e.Artwork()) > 0 && got.ID() != e.ID() {
			t.Errorf("%s lost its own picture", e.ID())
		}
		if len(e.Artwork()) == 0 {
			shown++
			if got.ID() != whole.ID() {
				t.Errorf("%s shows %s", e.ID(), got.ID())
			}
		}
	}
	if shown == 0 {
		t.Fatal("every part has a picture, so this tests nothing")
	}
}
