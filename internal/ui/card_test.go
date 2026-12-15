package ui

import (
	"image"
	"strings"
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
	if j := a.jobFor("glasspane:"); a.desktopSelected != "" || j == nil || j.verb != "install" {
		t.Errorf("the button opened %q and started %+v", a.desktopSelected, j)
	} else {
		a.settle(t, j)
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
	if j := a.jobFor("glasspane:"); j == nil || j.verb != "update" {
		t.Fatalf("the update started %+v", j)
	} else {
		a.settle(t, j)
	}
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "subshells", ID: "glasspane", Version: "0.0.1"}}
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

// Having one part of a desktop is not having the desktop: an update must stay
// with the part, and the desktop is still there to get.
func TestAPartIsNotTheWholeDesktop(t *testing.T) {
	a := treeFixture(t)
	arcane := wholeEntry(t, a, "arcane")
	for _, r := range []desktopcatalog.Receipt{
		{Category: "subshells", ID: "arcane", Name: "Arcane", Version: "0.0.1", Parts: []string{"launcher/arcane-grimoire"}},
		{Category: "barstyles", ID: "arcane", Name: "Arcane", Version: "0.0.1"},
	} {
		a.desktopReceipts = []desktopcatalog.Receipt{r}
		part := "launcher/arcane-grimoire"
		if r.Category == "barstyles" {
			part = "bar"
		}
		updates := a.desktopUpdates()
		if len(updates) != 1 || updates[0].Part != part {
			t.Fatalf("%s: the update is %+v, want the part %s", r.Category, updates, part)
		}
		if parts, err := desktopcatalog.InstallParts(updates[0]); err != nil || len(parts) != 1 || parts[0] != part {
			t.Fatalf("%s: the update asks for %v (%v)", r.Category, parts, err)
		}
		if got := a.desktopAction(updates[0]); got.action != "Update" {
			t.Errorf("%s: the part's page says %q", r.Category, got.action)
		}
		if got := a.cardAction(arcane); got != cardGet {
			t.Errorf("%s: the desktop's card says %v", r.Category, got)
		}
		if got := a.desktopAction(arcane); got.action != "Install" || got.verb != "install" || !got.showRemove || !strings.Contains(got.message, "part") {
			t.Errorf("%s: the desktop's page says %+v", r.Category, got)
		}
	}
	// parts the catalogue dropped have nothing to update to
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "subshells", ID: "arcane", Version: "0.0.1", Parts: []string{"dock/gone"}}}
	if updates := a.desktopUpdates(); len(updates) != 0 {
		t.Errorf("a part that is gone has an update: %v", updates[0].ID())
	}
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "subshells", ID: "arcane", Version: "0.0.1", Parts: []string{"bar", "desktop"}}}
	if updates := a.desktopUpdates(); len(updates) != 1 || updates[0].Part != "" || a.cardAction(arcane) != cardUpdate {
		t.Errorf("the whole desktop is not updated as a whole: %v", updates)
	}
}

func TestAnUpdateIsListedOnce(t *testing.T) {
	a := treeFixture(t)
	a.desktopReceipts = []desktopcatalog.Receipt{
		{Category: "barstyles", ID: "arcane", Version: "0.0.1"},
		{Category: "subshells", ID: "arcane", Version: "0.0.1", Parts: []string{"bar"}},
	}
	if updates := a.desktopUpdates(); len(updates) != 1 {
		t.Fatalf("%d updates for one bar", len(updates))
	}
}

// Nobody's address belongs on a page.
func TestAuthorsHaveNoAddress(t *testing.T) {
	a := treeFixture(t)
	for _, e := range a.desktopEntries {
		if strings.Contains(e.Release.Author, "@") {
			t.Errorf("%s shows %q", e.ID(), e.Release.Author)
		}
	}
}

func TestUpstreamCredits(t *testing.T) {
	a := treeFixture(t)
	for id, want := range map[string]string{"ii-p3drovfx": "P3DROVFX, Scrimas, vaguesyntax, end-4", "iris": "snowarch and iNiR contributors", "python": "ilyamiro", "tansu": "Blapples", "ricelin": "Gakuseei"} {
		e := wholeEntry(t, a, id)
		if name, linked := a.maker(e); name != want || linked || e.Release.Origin != "upstream" {
			t.Errorf("%s shows %q (linked %v, origin %q)", id, name, linked, e.Release.Origin)
		}
		for _, part := range a.desktopEntries {
			if part.Release.ID == id && part.Part != "" {
				if name, _ := a.maker(part); name != want {
					t.Errorf("%s credits %q", part.ID(), name)
					break
				}
			}
		}
	}
	for _, profile := range a.creatorProfiles() {
		if profile.name == "neur0map" {
			for _, e := range profile.desktop {
				if e.Release.Origin == "upstream" {
					t.Errorf("bulk import credited as creation: %s", e.ID())
				}
			}
		}
	}
}
