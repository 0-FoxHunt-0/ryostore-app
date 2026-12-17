package ui

import (
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func settingsFixture(t *testing.T) *App {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	// pressing across the page reaches Open Style settings: no test may start
	// a real Ryoku Settings window on whoever's desktop runs it
	launch, available := startDetached, styleSettingsAvailable
	startDetached = func(string, ...string) error { return nil }
	// whether Ryoku Settings is installed must not decide a test
	styleSettingsAvailable = func() bool { return true }
	t.Cleanup(func() { startDetached, styleSettingsAvailable = launch, available })
	a := storefrontFixture(t)
	a.state = st
	a.detailList.Axis = layout.Vertical
	a.view = viewPreferences
	return a
}

// settingsDriver draws the Settings page with a real input router, so presses
// reach the controls as they do in the window.
type settingsDriver struct {
	a             *App
	router        input.Router
	now           time.Time
	width, height int
}

func newSettingsDriver(a *App, width, height int) *settingsDriver {
	d := &settingsDriver{a: a, now: time.Unix(1_000, 0), width: width, height: height}
	d.frame()
	d.frame()
	return d
}

func (d *settingsDriver) frame() layout.Dimensions {
	var ops op.Ops
	d.now = d.now.Add(16 * time.Millisecond)
	gtx := layout.Context{
		Ops: &ops, Now: d.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(d.width, d.height)), Source: d.router.Source(),
	}
	dims := d.a.settingsView(gtx)
	d.a.noticeLayer(gtx)
	d.router.Frame(&ops)
	return dims
}

func (d *settingsDriver) click(x, y int) {
	at := f32.Pt(float32(x), float32(y))
	d.router.Queue(pointer.Event{Kind: pointer.Move, Position: at, Source: pointer.Mouse})
	d.router.Queue(pointer.Event{Kind: pointer.Press, Position: at, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	d.frame()
	d.router.Queue(pointer.Event{Kind: pointer.Release, Position: at, Source: pointer.Mouse})
	d.frame()
	d.frame()
}

// controlColumn is where the far-edge controls sit in a 1000 px wide window: the
// 960 px column is centred, and its slab keeps 21 px inside its edge.
const controlColumn = 940

func stateOf(a *App) state.Data { return a.state.Data }

func TestEverySwitchOnTheSettingsPageSavesAtOnce(t *testing.T) {
	a := settingsFixture(t)
	a.host.Distro, a.selected = model.DistroNixOS, model.DistroNixOS
	launched := 0
	restore := startDetached
	startDetached = func(string, ...string) error { launched++; return nil }
	defer func() { startDetached = restore }()
	d := newSettingsDriver(a, 1000, 1500)

	for y := 0; y < d.height; y += 3 {
		before := stateOf(a)
		d.click(controlColumn, y)
		if !reflect.DeepEqual(before, stateOf(a)) {
			// the row that was pressed is 44 px tall: step clear of it
			y += 60
		}
	}

	if !a.state.Data.Appearance.ReducedMotion || !a.reducedMotion.Value {
		t.Error("Reduce motion did not apply when it was pressed")
	}
	choices := a.sourceChoices()
	if choices.Customisations || choices.Apps || choices.Flatpak || choices.Nix {
		t.Errorf("a source switch did not apply: %+v", choices)
	}
	saved, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Data.Sources == nil || saved.Data.Sources.Flatpak || !saved.Data.Appearance.ReducedMotion {
		t.Error("the changes were not written to the state file as they were made")
	}
	if len(a.settings.actions) < 4 {
		t.Errorf("each change must offer Undo, got %d", len(a.settings.actions))
	}
	if launched == 0 {
		t.Error("the Style plaque did nothing")
	}
}

func TestUndoRestoresOneChangeWhateverCameAfter(t *testing.T) {
	a := settingsFixture(t)
	a.host.Distro, a.selected = model.DistroNixOS, model.DistroNixOS
	d := newSettingsDriver(a, 1000, 1500)
	for y := 0; y < d.height; y += 3 {
		before := stateOf(a)
		d.click(controlColumn, y)
		if !reflect.DeepEqual(before, stateOf(a)) {
			y += 60
		}
	}
	ids := make([]int, 0, len(a.settings.actions))
	for id := range a.settings.actions {
		ids = append(ids, id)
	}
	// oldest first: each Undo must take back only its own change
	slices.Sort(ids)
	for _, id := range ids {
		a.settings.actions[id]()
	}
	if a.sourceChoices() != state.DefaultSources() || a.state.Data.Appearance.ReducedMotion || a.state.Data.PreferredProvider != "" {
		t.Fatalf("undoing every change did not restore the start: %+v %+v", a.sourceChoices(), a.state.Data)
	}
}

func TestAChangeThatCannotBeSavedIsTakenBack(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	// a directory where the temporary file would go makes every write fail,
	// whoever runs the test
	if err := os.MkdirAll(filepath.Join(base, "ryostore-app", "state.json.tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	a := &App{state: st}
	if a.saveSourceChoices(state.SourceChoices{Flatpak: true}) || a.saveReducedMotion(true) || a.savePreferredMethod(model.ProviderFlatpak) {
		t.Fatal("a change was reported saved although the file cannot be written")
	}
	if a.state.Data.Sources != nil || a.state.Data.Appearance.ReducedMotion || a.state.Data.PreferredProvider != "" || a.reducedMotion.Value {
		t.Fatal("a change that could not be saved stayed in effect")
	}
	if !a.statusBad || a.status == "" {
		t.Fatal("the failure was not reported")
	}
}

func TestNixSourcesSwitchOnWithoutNixAndSayWhatIsMissing(t *testing.T) {
	a := settingsFixture(t)
	a.host.Distro, a.selected = model.DistroArch, model.DistroArch
	t.Setenv("PATH", t.TempDir())
	off := state.SourceChoices{Customisations: true, Flatpak: true}
	a.state.Data.Sources, a.state.Data.SourcesExplicit = &off, true
	d := newSettingsDriver(a, 1000, 1500)
	for y := 0; y < d.height; y += 3 {
		before := stateOf(a)
		d.click(controlColumn, y)
		if !reflect.DeepEqual(before, stateOf(a)) {
			y += 60
		}
	}
	if c := a.sourceChoices(); !c.Apps || !c.Nix {
		t.Fatalf("Ryoku apps and Nixpkgs did not switch on: %+v", c)
	}
	if a.nixReady(d.now) {
		t.Fatal("Nix reads as installed with an empty PATH")
	}
}

func TestStyleButtonOpensRyokuSettings(t *testing.T) {
	a := settingsFixture(t)
	var got []string
	restore, restoreAvail := startDetached, styleSettingsAvailable
	startDetached = func(name string, args ...string) error { got = append([]string{name}, args...); return nil }
	styleSettingsAvailable = func() bool { return true }
	defer func() { startDetached, styleSettingsAvailable = restore, restoreAvail }()
	d := newSettingsDriver(a, 1000, 1500)
	for y := 0; y < 400 && got == nil; y += 3 {
		d.click(controlColumn, y)
	}
	if want := []string{"ryoku-shell", "hub", "open", "style"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Open Style settings ran %v, want %v", got, want)
	}

	styleSettingsAvailable = func() bool { return false }
	got = nil
	d = newSettingsDriver(a, 1000, 1500)
	for y := 0; y < 400; y += 3 {
		d.click(controlColumn, y)
	}
	if got != nil {
		t.Fatal("the Style plaque ran although Ryoku Settings is not here")
	}
}

func TestSettingsPageFitsEveryWidth(t *testing.T) {
	a := settingsFixture(t)
	a.host.Distro, a.selected = model.DistroNixOS, model.DistroNixOS
	for _, width := range []int{420, 640, 900, 1400, 2200} {
		d := newSettingsDriver(a, width, 900)
		dims := d.frame()
		if dims.Size.X != width {
			t.Fatalf("the list must span %d px, got %d", width, dims.Size.X)
		}
	}
}
