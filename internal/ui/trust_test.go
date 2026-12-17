package ui

import (
	"encoding/json"
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
	"github.com/Ryoku-dev/ryostore-app/internal/team"
)

func TestWhoIsOnTheTeam(t *testing.T) {
	a := treeFixture(t)
	for id, want := range map[string]bool{"glasspane": true, "iris": true, "qsbar": true, "caelestia": false, "dynamic-island": false, "clockwork-tape": false} {
		if got := a.teamItem(wholeEntry(t, a, id)); got != want {
			t.Errorf("%s by the team: %v", id, got)
		}
	}
	// the list decides, not the program
	a.team = team.List{"lhenr1que": true}
	if a.teamItem(wholeEntry(t, a, "glasspane")) || !a.teamItem(wholeEntry(t, a, "caelestia")) {
		t.Error("GitHub's answer is not used")
	}
}

func TestAnOutsideItemAsksFirst(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	get := func(id string) {
		a.navigate(viewDiscover)
		a.query.SetText(id)
		w.frames()
		w.click(t, "Get")
	}
	get("caelestia")
	if !a.asking.Dialog.Open || len(a.jobs) != 0 {
		t.Fatalf("asked %v, %d jobs", a.asking.Dialog.Open, len(a.jobs))
	}
	if said := w.labels(); !strings.Contains(said, "Caelestia is by caelestia-dots contributors. This is a community submission.") {
		t.Error("the question does not say who made it")
	}
	w.press(key.NameEscape)
	if a.asking.Dialog.Open || len(a.jobs) != 0 || !a.searching() {
		t.Fatalf("Escape: open %v, %d jobs, searching %v", a.asking.Dialog.Open, len(a.jobs), a.searching())
	}
	get("caelestia")
	w.click(t, "Install")
	if len(a.jobs) != 1 || a.jobs[0].entry.Release.ID != "caelestia" {
		t.Fatalf("agreeing started %d jobs", len(a.jobs))
	}
	get("glasspane")
	if a.asking.Dialog.Open || len(a.jobs) != 2 {
		t.Fatalf("a team item: asked %v, %d jobs", a.asking.Dialog.Open, len(a.jobs))
	}
	for _, j := range a.jobs {
		a.settle(t, j)
	}
}

func TestWhatAnAppsQuestionSays(t *testing.T) {
	a := treeFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Apps: true, Nix: true, Flatpak: true}
	ask := func(id string, op provider.Operation) string {
		item, ok := a.catalog.App(id)
		if !ok {
			t.Fatal(id)
		}
		v := item.Variants[a.selected][0]
		return a.appQuestion(item, provider.Plan{Variant: v, Operation: op})
	}
	if got := ask("blender", provider.Install); !strings.Contains(got, "did not make or check Blender") {
		t.Errorf("Blender: %q", got)
	}
	if got := ask("ryoku:ryotunes", provider.Install); strings.Contains(got, "did not") {
		t.Errorf("Ryotunes: %q", got)
	}
	if got := ask("community:tendril", provider.Install); !strings.Contains(got, "aethctl is on the Ryoku team") {
		t.Errorf("Tendril: %q", got)
	}
	if got := ask("blender", provider.Remove); strings.Contains(got, "did not make") {
		t.Errorf("removing Blender: %q", got)
	}
	if a.teamApp(model.Application{Name: "x", Developer: "aethctl"}) {
		t.Error("an app from Flathub wears the badge because of its maker's name")
	}
}

func TestTheQuestionIsInTheMiddleOfTheWindow(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	a.getDesktop(wholeEntry(t, a, "caelestia"))
	w.frames()
	r, ok := w.find("Cancel")
	if !ok || r.Min.X < 440 || r.Max.X > 1000 {
		t.Fatalf("Cancel is at %v", r)
	}
}

func TestOnlyRyokusOwnPackagesAreCalledSo(t *testing.T) {
	a := treeFixture(t)
	for id, want := range map[string]bool{"blender": false, "ryoku:ryotunes": true} {
		item, _ := a.catalog.App(id)
		for _, variants := range item.Variants {
			for _, v := range variants {
				if got := sourceName(v) == "Ryoku's own packages"; got != want {
					t.Errorf("%s through %s %s comes from %s", id, v.Kind, v.Channel, sourceName(v))
				}
			}
		}
	}
}

// The catalogue from the internet says who made what in its own words. Only the
// one that came with the program is believed.
func TestNobodyCanCallThemselvesTheTeam(t *testing.T) {
	a := treeFixture(t)
	mallory := wholeEntry(t, a, "caelestia")
	mallory.Release.ID = "new-thing"
	for _, author := range []string{"Mallory, Ryoku Team", "neur0map"} {
		mallory.Release.Author = author
		if a.teamItem(mallory) {
			t.Errorf("%q is taken for the team", author)
		}
	}
	iris := wholeEntry(t, a, "iris")
	iris.Release.StoreBase = "https://example.org"
	if !a.teamItem(iris) {
		t.Error("a newer Iris lost its badge")
	}
}

func TestAPartDoesNotAgreeToTheWhole(t *testing.T) {
	a := treeFixture(t)
	e := wholeEntry(t, a, "caelestia")
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "subshells", ID: "caelestia", Version: e.Release.Version, Parts: []string{"bar"}}}
	a.getDesktop(e)
	if !a.asking.Dialog.Open || len(a.jobs) != 0 {
		t.Errorf("asked %v, %d jobs", a.asking.Dialog.Open, len(a.jobs))
	}
}

func TestNewTeamSubmissionAndUntrustedMirror(t *testing.T) {
	a := treeFixture(t)
	var r desktopcatalog.Release
	if err := json.Unmarshal([]byte(`{"id":"new-shell","name":"New","author":"dodo986","origin":"ryoku-original","official":true}`), &r); err != nil {
		t.Fatal(err)
	}
	r.StoreBase = storeorigin.UnstableBase
	e := desktopcatalog.Entry{Category: "subshells", Release: r}
	if !a.teamItem(e) {
		t.Fatal("an approved new release needs no embedded PR entry")
	}
	e.Release.StoreBase = "https://mirror.example"
	if a.teamItem(e) {
		t.Fatal("a mirror granted its own team badge")
	}
	e.Release.ID = "valentines"
	if a.teamItem(e) {
		t.Fatal("a mirror reused a verified login")
	}
	e.Release.StoreBase = storeorigin.UnstableBase
	if name, linked := a.maker(e); name != "dodo986" || !linked || !a.teamItem(e) {
		t.Fatalf("Valentines credit = %q, linked = %v, team = %v", name, linked, a.teamItem(e))
	}
}

// A release only the unstable track has asks first on a stable machine, even
// from the team and even as an update, and says why.
func TestAnUnstableReleaseAlwaysAsks(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	unstable := func(id string) desktopcatalog.Entry {
		for i := range a.desktopEntries {
			if a.desktopEntries[i].Release.ID == id {
				a.desktopEntries[i].Release.Unstable = true
			}
		}
		return wholeEntry(t, a, id)
	}
	glasspane := unstable("glasspane")
	if !a.teamItem(glasspane) {
		t.Fatal("glasspane is not a team item")
	}
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "subshells", ID: "glasspane", Name: "glasspane", Version: "0.0.1", Parts: []string{"desktop"}}}
	if a.cardAction(glasspane) != cardUpdate {
		t.Fatal("glasspane is not an update")
	}
	if got := a.desktopAction(glasspane).message; !strings.Contains(got, "unstable track") {
		t.Errorf("the page says %q", got)
	}
	a.getDesktop(glasspane)
	w.frames()
	if !a.asking.Dialog.Open || len(a.jobs) != 0 || !strings.Contains(w.labels(), "has not been marked stable yet") {
		t.Fatalf("asked %v, %d jobs: %s", a.asking.Dialog.Open, len(a.jobs), w.labels())
	}
	w.click(t, "Install")
	if len(a.jobs) != 1 || a.jobs[0].entry.Release.ID != "glasspane" {
		t.Fatalf("agreeing started %d jobs", len(a.jobs))
	}
	a.settle(t, a.jobs[0])
}

// New community items reach catalogue unstable first, so on a stable machine
// they are the unstable-only items: the trust warning must still show.
func TestAnUnstableCommunityItemKeepsTheTrustWarning(t *testing.T) {
	a := treeFixture(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	for i := range a.desktopEntries {
		if a.desktopEntries[i].Release.ID == "caelestia" {
			a.desktopEntries[i].Release.Unstable = true
		}
	}
	caelestia := wholeEntry(t, a, "caelestia")
	if a.teamItem(caelestia) || a.cardAction(caelestia) != cardGet {
		t.Fatal("caelestia is not a new community item")
	}
	a.getDesktop(caelestia)
	w.frames()
	said := w.labels()
	if !a.asking.Dialog.Open || len(a.jobs) != 0 || !strings.Contains(said, "has not been marked stable yet") || !strings.Contains(said, "This is a community submission.") {
		t.Fatalf("asked %v, %d jobs: %s", a.asking.Dialog.Open, len(a.jobs), said)
	}
	w.click(t, "Install")
	if len(a.jobs) != 1 || a.jobs[0].entry.Release.ID != "caelestia" {
		t.Fatalf("agreeing started %d jobs", len(a.jobs))
	}
	a.settle(t, a.jobs[0])
}
