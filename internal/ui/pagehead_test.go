package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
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
			if r.creator != "" {
				continue
			}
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
