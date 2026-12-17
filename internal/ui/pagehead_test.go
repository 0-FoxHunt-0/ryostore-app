package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func TestEverySubmissionHasItsDate(t *testing.T) {
	if len(submissionCredits) == 0 {
		t.Fatal("no submissions")
	}
	for id := range submissionCredits {
		if at := acceptedAt(id); at.IsZero() || at.After(time.Now()) {
			t.Errorf("%s was accepted at %v", id, at)
		}
	}
	if !acceptedAt("desktop:iris").IsZero() {
		t.Error("an import without a submission has a date")
	}
}

func TestArrange(t *testing.T) {
	entry := func(id, name string) desktopcatalog.Entry {
		e := desktopcatalog.Entry{Category: "subshells", Name: name}
		e.Release.ID, e.Release.Name = id, name
		return e
	}
	in := []desktopcatalog.Entry{entry("iris", "Shima"), entry("chroma", "Chroma"), entry("glasspane", "Glasspane"), entry("tansu", "Tansu"), entry("arcane", "arcane")}
	names := func(entries []desktopcatalog.Entry) (out []string) {
		for _, e := range entries {
			out = append(out, e.Name)
		}
		return out
	}
	before := names(in)
	for _, tc := range []struct {
		maker string
		order itemOrder
		want  []string
	}{
		{"", orderNewest, []string{"arcane", "Glasspane", "Tansu", "Chroma", "Shima"}},
		{"", orderName, []string{"arcane", "Chroma", "Glasspane", "Shima", "Tansu"}},
		{"", orderMaker, []string{"arcane", "Chroma", "Glasspane", "Tansu", "Shima"}},
		{"aethctl", orderNewest, []string{"arcane", "Glasspane", "Chroma"}},
	} {
		if got := names(arrange(in, tc.maker, tc.order)); !slices.Equal(got, tc.want) {
			t.Errorf("maker %q, order %d: %v, want %v", tc.maker, tc.order, got, tc.want)
		}
	}
	if !slices.Equal(names(in), before) {
		t.Error("the catalogue itself was put in another order")
	}
}

func TestEveryPageSaysWhatItHolds(t *testing.T) {
	a := treeFixture(t)
	seen := map[string]string{}
	for _, f := range a.tree() {
		for _, r := range f.rows {
			s := pageSentence(r.view, r.source, r.category)
			if s == "" {
				t.Errorf("%s says nothing", r.id)
			}
			if other, ok := seen[s]; ok {
				t.Errorf("%s and %s say the same", r.id, other)
			}
			seen[s] = r.id
		}
	}
}

func TestTheMenusGoBackOnANewPage(t *testing.T) {
	a := treeFixture(t)
	a.navigate(desktopPrefix + "subshells")
	a.pageMaker, a.pageOrder = "aethctl", orderName
	a.navigate(desktopPrefix + "dock")
	if a.pageMaker != "" || a.pageOrder != orderNewest {
		t.Fatalf("maker %q, order %d", a.pageMaker, a.pageOrder)
	}
}

func TestInstalledHoldsAppsAndDesktop(t *testing.T) {
	a := treeFixture(t)
	a.desktopReceipts = []desktopcatalog.Receipt{{ID: "arcane", Category: "subshells"}}
	a.navigate(viewInstalled)
	w := newStoreWindow(a, image.Pt(1280, 820))
	if _, row, ok := a.openRow(); !ok || row.id != viewInstalled {
		t.Fatalf("row %q", row.id)
	}
	w.click(t, "Desktop")
	if a.view != desktopPrefix+"installed" {
		t.Fatalf("Desktop opened %q", a.view)
	}
	if f, row, ok := a.openRow(); !ok || f.id != "library" || row.id != viewInstalled {
		t.Fatalf("row %s/%s", f.id, row.id)
	}
	w.click(t, "Apps")
	if a.view != viewInstalled {
		t.Fatalf("Apps opened %q", a.view)
	}
	if !a.saveSourceChoices(state.SourceChoices{Customisations: true}) {
		t.Fatal(a.status)
	}
	a.navigate(desktopPrefix + "installed")
	w.frames()
	if _, ok := w.find("Desktop"); ok {
		t.Error("one kind of thing needs no switch")
	}
}

func TestEscapeShutsAMenu(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(a *App) *kit.Picker
	}{
		{"order", func(a *App) *kit.Picker { a.navigate(desktopPrefix + "subshells"); return &a.orderPicker }},
		{"origin", func(a *App) *kit.Picker { a.navigate(desktopPrefix + "subshells"); return &a.originPicker }},
		{"maker", func(a *App) *kit.Picker { a.navigate(desktopPrefix + "subshells"); return &a.makerPicker }},
		{"category", func(a *App) *kit.Picker { a.navigate(viewBrowse); return &a.categoryPicker }},
	} {
		a := treeFixture(t)
		p := tc.open(a)
		w := newStoreWindow(a, image.Pt(1280, 820))
		view, creator := a.view, a.creatorSelected
		p.Show()
		w.frames()
		w.press(key.NameEscape)
		if p.Open() {
			t.Errorf("%s: Escape left the menu open", tc.name)
		}
		if a.view != view || a.creatorSelected != creator {
			t.Errorf("%s: Escape also left the page", tc.name)
		}
		// a menu left open on another page does not keep Escape for itself
		p.Show()
		w.frames()
		a.navigate(viewDiscover)
		a.query.SetText("glasspane")
		w.frames()
		w.press(key.NameEscape)
		if a.searching() {
			t.Errorf("%s: a menu out of sight swallowed Escape", tc.name)
		}
	}
}

func TestTheMakerMenuAndTheCountAgree(t *testing.T) {
	a := treeFixture(t)
	a.navigate(desktopPrefix + "subshells")
	a.pageMaker = "aethctl"
	w := newStoreWindow(a, image.Pt(1280, 820))
	if words := strings.ToLower(w.labels()); !strings.Contains(words, "·  1 creator") {
		t.Errorf("one maker's page counts others: %q", words)
	}
	a.pageMaker = "somebody who left"
	a.catalogEpoch++
	w.frames()
	if a.pageMaker != "" || len(a.arranged) == 0 {
		t.Errorf("a maker who is gone leaves %d items (%q)", len(a.arranged), a.pageMaker)
	}
}

// Installed opens on the kind there is something of.
func TestInstalledOpensWhereSomethingIs(t *testing.T) {
	a := treeFixture(t)
	app, _ := a.catalog.App("blender")
	desktop := []desktopcatalog.Receipt{{ID: "arcane", Category: "subshells"}}
	for _, tc := range []struct {
		name     string
		apps     []service.Installed
		receipts []desktopcatalog.Receipt
		want     string
	}{
		{"nothing", nil, nil, viewInstalled},
		{"only an app", []service.Installed{{App: app}}, nil, viewInstalled},
		{"only a desktop item", nil, desktop, desktopPrefix + "installed"},
		{"both", []service.Installed{{App: app}}, desktop, viewInstalled},
	} {
		a.installed, a.desktopReceipts = tc.apps, tc.receipts
		a.navigate(viewDiscover)
		a.openFolder = "library"
		w := newStoreWindow(a, image.Pt(1280, 820))
		w.router.Queue(key.Event{Name: "5", Modifiers: key.ModCtrl, State: key.Press})
		w.frames()
		if a.view != tc.want {
			t.Errorf("%s: Ctrl+5 opened %s", tc.name, a.view)
		}
		a.navigate(viewDiscover)
		a.openFolder = "library"
		w.frames()
		w.click(t, "Installed")
		if _, row, ok := a.openRow(); a.view != tc.want || !ok || row.id != viewInstalled {
			t.Errorf("%s: the sidebar opened %s", tc.name, a.view)
		}
	}
}

func TestOriginFilterUsesCreatorsAndResetsOnNavigation(t *testing.T) {
	a := treeFixture(t)
	a.navigate(desktopPrefix + "subshells")
	a.pageOrigin = "Upstream"
	ports := a.arrangedEntries("subshells")
	if len(ports) == 0 || slices.Contains(a.arrangedMakers, "neur0map") || !slices.Contains(a.arrangedMakers, "ilyamiro") {
		t.Fatalf("upstream makers %v", a.arrangedMakers)
	}
	for _, e := range ports {
		if e.Release.Origin != "upstream" {
			t.Errorf("upstream list included %s", e.ID())
		}
	}
	a.pageMaker = "ilyamiro"
	if got := a.arrangedEntries("subshells"); len(got) != 1 || got[0].Release.ID != "python" {
		t.Fatal("Python is missing from its author's filter")
	}
	a.pageOrigin = "Original"
	originals := a.arrangedEntries("subshells")
	if len(originals) == 0 || a.pageMaker != "" {
		t.Fatal("stale author filter")
	}
	for _, e := range originals {
		if e.Release.Origin != "ryoku-original" {
			t.Errorf("originals included %s", e.ID())
		}
	}
	a.navigate(desktopPrefix + "dock")
	if a.pageOrigin != "" {
		t.Fatal("origin filter leaked to Docks")
	}
}
