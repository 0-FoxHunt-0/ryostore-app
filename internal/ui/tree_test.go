package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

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

func TestTreeKeys(t *testing.T) {
	rows := []marketNav{
		{id: "discover"},
		{id: "shells", heading: true, expanded: true}, {id: "subshells", depth: 1}, {id: "bar", depth: 1},
		{id: "look", heading: true},
	}
	for _, tc := range []struct {
		from       int
		key        key.Name
		to         int
		open, shut bool
	}{
		{from: 0, key: key.NameDownArrow, to: 1},
		{from: 0, key: key.NameUpArrow, to: -1}, // the search field
		{from: 4, key: key.NameDownArrow, to: 4},
		{from: 3, key: key.NameLeftArrow, to: 1},
		{from: 1, key: key.NameLeftArrow, to: 1, shut: true},
		{from: 4, key: key.NameLeftArrow, to: 4},
		{from: 4, key: key.NameRightArrow, to: 4, open: true},
		{from: 1, key: key.NameRightArrow, to: 2},
		{from: 2, key: key.NameRightArrow, to: 2},
		{from: 0, key: key.NameRightArrow, to: 0},
		{from: 3, key: key.NameHome, to: 0},
		{from: 0, key: key.NameEnd, to: 4},
	} {
		to, open, shut := treeStep(rows, tc.from, tc.key)
		if to != tc.to || open != tc.open || shut != tc.shut {
			t.Errorf("%s on %s: to %d open %v shut %v, want %d %v %v", tc.key, rows[tc.from].id, to, open, shut, tc.to, tc.open, tc.shut)
		}
	}
}

// storeWindow draws the whole store and answers the pointer and the keys.
type storeWindow struct {
	a      *App
	size   image.Point
	router input.Router
	now    time.Time
	step   time.Duration
}

func newStoreWindow(a *App, size image.Point) *storeWindow {
	a.reducedMotion.Value = true
	for _, l := range []*layout.List{&a.list, &a.detailList, &a.desktopList, &a.desktopDetailList, &a.creatorList, &a.storefrontList} {
		l.Axis = layout.Vertical
	}
	// pictures at hand, so nothing is fetched
	for _, app := range a.catalog.All() {
		a.images[app.ID] = paint.NewImageOp(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	}
	w := &storeWindow{a: a, size: size, now: time.Now(), step: time.Second}
	w.frames()
	return w
}

func (w *storeWindow) frames() {
	for range 3 {
		var ops op.Ops
		w.now = w.now.Add(w.step)
		w.a.layout(layout.Context{Ops: &ops, Now: w.now, Source: w.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(w.size)})
		w.router.Frame(&ops)
	}
}

func (w *storeWindow) press(keys ...key.Name) {
	for _, k := range keys {
		w.router.Queue(key.Event{Name: k, State: key.Press}, key.Event{Name: k, State: key.Release})
		w.frames()
	}
}

func (w *storeWindow) clickAt(at image.Point) {
	pt := f32.Pt(float32(at.X), float32(at.Y))
	w.router.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse})
	w.frames()
	w.router.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(-1, -1), Source: pointer.Mouse})
	w.frames()
}

// find is the first drawn thing to press with this label.
func (w *storeWindow) find(label string) (image.Rectangle, bool) {
	var walk func(node input.SemanticNode, seen image.Rectangle) (image.Rectangle, bool)
	walk = func(node input.SemanticNode, seen image.Rectangle) (image.Rectangle, bool) {
		seen = seen.Intersect(node.Desc.Bounds)
		if node.Desc.Label == label && node.Desc.Gestures&input.ClickGesture != 0 && !seen.Empty() {
			return seen, true
		}
		for _, child := range node.Children {
			if r, ok := walk(child, seen); ok {
				return r, true
			}
		}
		return image.Rectangle{}, false
	}
	return walk(w.router.AppendSemantics(nil)[0], image.Rectangle{Max: w.size})
}

func (w *storeWindow) click(t *testing.T, label string) {
	t.Helper()
	r, ok := w.find(label)
	if !ok {
		t.Fatalf("nothing called %q to press", label)
	}
	w.clickAt(r.Min.Add(r.Size().Div(2)))
}

// On a narrow window the folders are icons, and pressing one opens the tree.
func TestTheRailOpensTheTree(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(760, 600))
	for _, f := range a.tree() {
		if _, ok := w.find(f.title); !ok {
			t.Errorf("the rail has no %s", f.title)
		}
	}
	a.openFolder = "shells"
	w.frames()
	if _, ok := w.find("Docks"); ok {
		t.Error("the rail shows the pages of a folder")
	}
	w.click(t, "Look")
	if a.view != viewDiscover || a.openFolder != "look" {
		t.Fatalf("pressing a folder of the rail: view %q, open %q", a.view, a.openFolder)
	}
	w.click(t, "Rices")
	if a.view != desktopPrefix+"rice" {
		t.Fatalf("view %q", a.view)
	}
	if _, ok := w.find("Rices"); ok {
		t.Error("the tree stayed over the page")
	}
}

func TestTheTreeAnswersTheKeys(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1000, 600))
	focused := func() string {
		for id, click := range a.navButtons {
			if w.router.Source().Focused(&click.Clickable) {
				return id
			}
		}
		return ""
	}
	w.press("/")
	if !w.router.Source().Focused(&a.query.Editor) {
		t.Fatal("/ did not go to the search")
	}
	w.router.Source().Execute(key.FocusCmd{Tag: &a.navClick(viewDiscover).Clickable})
	w.frames()
	w.press(key.NameDownArrow, key.NameDownArrow, key.NameDownArrow, key.NameDownArrow)
	if focused() != "panels" {
		t.Fatalf("four down: %q", focused())
	}
	w.press(key.NameRightArrow)
	if a.openFolder != "panels" || focused() != "panels" {
		t.Fatalf("right: open %q, focus %q", a.openFolder, focused())
	}
	// the last page of the folder is past the window's foot
	for range len(panelCategories) {
		w.press(key.NameDownArrow)
	}
	if focused() != desktopPrefix+"cheatsheet" {
		t.Fatalf("down to the last page: %q", focused())
	}
	w.press(key.NameReturn)
	if a.view != desktopPrefix+"cheatsheet" {
		t.Fatalf("return opened %q", a.view)
	}
	w.press(key.NameLeftArrow, key.NameLeftArrow)
	if a.openFolder != "" || focused() != "panels" {
		t.Fatalf("left twice: open %q, focus %q", a.openFolder, focused())
	}
}

// A creator's number is what they submitted, as their list is ordered by it;
// the parts of a desktop don't count again.
func TestCreatorsCountWhatTheySubmitted(t *testing.T) {
	a := treeFixture(t)
	last := 1 << 30
	for _, f := range a.tree() {
		if f.id != "creators" {
			continue
		}
		for _, r := range f.rows[:len(f.rows)-1] {
			if r.creator == "aethctl" && r.count != 22 {
				t.Errorf("aethctl submitted 22 items, not %d", r.count)
			}
			if r.count > last {
				t.Errorf("%s with %d comes after %d", r.creator, r.count, last)
			}
			last = r.count
		}
	}
}
