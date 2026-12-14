package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// labels are all the words on show to a screen reader.
func (w *storeWindow) labels() string {
	var out []string
	var walk func(input.SemanticNode)
	walk = func(node input.SemanticNode) {
		out = append(out, node.Desc.Label)
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(w.router.AppendSemantics(nil)[0])
	return strings.Join(out, "\n")
}

func TestSearchFindsItemsAppsAndCreators(t *testing.T) {
	a := treeFixture(t)
	for _, view := range []string{viewDiscover, viewUpdates, desktopPrefix + "dock"} {
		a.navigate(view)
		a.query.SetText("glasspane")
		found := a.search(a.query.Text())
		if len(found.items) == 0 || found.items[0].Name != "Glasspane" || found.items[0].Part != "" {
			t.Fatalf("from %s: %d items, the first is not Glasspane itself", view, len(found.items))
		}
		if found := a.search("blender"); len(found.apps) == 0 || found.apps[0].ID != "blender" {
			t.Fatalf("from %s: Blender not found first", view)
		}
		found = a.search("  AETHCTL ")
		if len(found.creators) != 1 || found.creators[0].name != "aethctl" {
			t.Fatalf("from %s: creators %v", view, found.creators)
		}
		theirs := 0
		for _, e := range found.items {
			if makerLogin(e) == "aethctl" {
				theirs++
			}
		}
		if theirs != len(found.creators[0].desktop) || theirs != len(found.items) {
			t.Fatalf("from %s: %d of %d items by aethctl, who made %d", view, theirs, len(found.items), len(found.creators[0].desktop))
		}
		if order := found.order("aethctl"); order[0] != 2 {
			t.Fatalf("from %s: the creator who was named is not on top: %v", view, order)
		}
		if order := a.search("glasspane").order("glasspane"); order != [3]int{0, 1, 2} {
			t.Fatalf("from %s: groups in the order %v", view, order)
		}
		if a.view != view || !a.searching() {
			t.Fatalf("searching from %s moved to %s", view, a.view)
		}
	}
}

func TestSearchKeepsToTheSources(t *testing.T) {
	a := treeFixture(t)
	if !a.saveSourceChoices(state.SourceChoices{Flatpak: true}) {
		t.Fatal(a.status)
	}
	if found := a.search("glasspane"); len(found.items)+len(found.creators) != 0 {
		t.Error("customisation is off, yet its items are found")
	}
	if !a.saveSourceChoices(state.SourceChoices{Customisations: true}) {
		t.Fatal(a.status)
	}
	if found := a.search("blender"); len(found.apps) != 0 {
		t.Error("software is off, yet an app is found")
	}
}

func TestClearingTheSearchGoesBack(t *testing.T) {
	a := treeFixture(t)
	a.navigate(desktopPrefix + "fastfetch")
	w := newStoreWindow(a, image.Pt(1000, 700))
	a.desktopList.Position = layout.Position{First: 3, BeforeEnd: true}
	w.frames()
	a.query.SetText("glasspane")
	w.frames()
	if a.view != desktopPrefix+"fastfetch" {
		t.Fatalf("typing opened %q", a.view)
	}
	a.query.SetText("")
	w.frames()
	if a.view != desktopPrefix+"fastfetch" || a.desktopList.Position.First != 3 {
		t.Fatalf("back at %q, line %d", a.view, a.desktopList.Position.First)
	}
}

func TestOpeningAResultAndGoingBack(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	a.query.SetText("glasspane")
	w.frames()
	a.query.Focus(layout.Context{Source: w.router.Source()})
	w.frames()
	w.press(key.NameReturn)
	if a.desktopSelected != "glasspane:" {
		t.Fatalf("Return opened %q", a.desktopSelected)
	}
	if a.searching() {
		t.Fatal("the results cover the item")
	}
	a.desktopSelected = ""
	w.frames()
	if !a.searching() || a.query.Text() != "glasspane" || a.view != viewDiscover {
		t.Fatalf("going back lost the results: %q on %q", a.query.Text(), a.view)
	}
	// typing on an item's page searches again
	a.desktopSelected = "glasspane:"
	w.frames()
	a.query.SetText("tansu")
	w.frames()
	if a.desktopSelected != "" || !a.searching() {
		t.Fatal("new words did not show new results")
	}
}

func TestNothingFoundSaysSo(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	a.query.SetText("zzzz")
	w.frames()
	said := w.labels()
	if !strings.Contains(said, `Nothing found for “zzzz”`) {
		t.Error("the page does not say that nothing was found")
	}
	// the sidebar has a row for Apps and for Creators as well
	headings := func() (n [3]int) {
		for _, line := range strings.Split(w.labels(), "\n") {
			if at := slices.Index(searchGroups[:], line); at >= 0 {
				n[at]++
			}
		}
		return n
	}
	none := headings()
	if none != [3]int{0, 1, 1} {
		t.Errorf("a heading over nothing: %v", none)
	}
	a.query.SetText("lhenr1que")
	w.frames()
	if got := headings(); got != [3]int{1, 1, 2} {
		t.Errorf("a search that finds a creator and no apps shows the wrong headings: %v", got)
	}
}

// An item keeps the page it was opened from, so going back goes back.
func TestAnItemIsOpenedOverItsPage(t *testing.T) {
	a := treeFixture(t)
	for _, view := range []string{viewDiscover, desktopPrefix + "installed", viewCreators} {
		a.navigate(view)
		a.openDesktopEntry(desktopcatalog.Filter(a.desktopEntries, "subshells", "glasspane")[0], newStoreWindow(a, image.Pt(1280, 820)).now)
		if a.view != view || a.desktopSelected != "glasspane:" {
			t.Errorf("from %s: %s on %s", view, a.desktopSelected, a.view)
		}
	}
}

// The field is drawn only once the sidebar is wide enough, some frames later.
func TestSearchIsFocusedWhileTheSidebarOpens(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		for _, width := range []int{760, 1280} {
			for _, how := range []string{"/", "icon"} {
				a := treeFixture(t)
				a.collapsed = true
				w := newStoreWindow(a, image.Pt(width, 600))
				a.reducedMotion.Value = reduced
				w.step = 16 * time.Millisecond
				w.frames()
				if how == "/" {
					w.press("/")
				} else {
					w.click(t, "Search")
				}
				for range 20 {
					w.frames()
				}
				if !w.router.Source().Focused(&a.query.Editor) {
					t.Errorf("%s at %d, reduced motion %v: typing goes nowhere", how, width, reduced)
				}
			}
		}
	}
}

// On a narrow window the results stand beside the sidebar, not under it.
func TestResultsStayClearOfTheSidebar(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(760, 600))
	w.press("/")
	a.query.SetText("glasspane")
	w.frames()
	r, ok := w.find("Glasspane")
	if !ok || r.Min.X < 268 {
		t.Fatalf("the first result is at %v", r)
	}
	if !strings.Contains(w.labels(), "glasspane") && !strings.Contains(strings.ToLower(a.currentSheetMeta().where), "glasspane") {
		t.Error("the page does not say what was searched")
	}
	w.click(t, "Glasspane")
	if a.desktopSelected != "glasspane:" {
		t.Fatalf("pressing a result opened %q", a.desktopSelected)
	}
	if a.navigationExpanded {
		t.Error("the sidebar lies over the item")
	}
}
