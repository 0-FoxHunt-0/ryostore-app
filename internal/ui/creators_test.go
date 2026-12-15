package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func TestCreatorDirectoryUsesSubmissionPRs(t *testing.T) {
	a := storefrontFixture(t)
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	a.desktopEntries = entries
	profiles := a.creatorProfiles()
	expected := map[string]int{"aethctl": 21, "dodo986": 4, "feelyourwarmth": 2, "neur0map": 3, "lhenr1que": 1, "eduardoaugustolb": 1}
	if len(profiles) != len(expected) {
		t.Fatalf("unexpected profiles: %d", len(profiles))
	}
	for _, p := range profiles {
		if len(p.desktop)+len(p.apps) != expected[p.name] {
			t.Fatalf("incorrect submission count for %s: %d", p.name, len(p.desktop)+len(p.apps))
		}
		for _, e := range p.desktop {
			credit, ok := submissionFor(e.CreditID())
			if e.Part != "" || !ok || credit.Login != p.name || credit.PR <= 0 {
				t.Fatalf("invalid submission: %s", e.ID())
			}
		}
	}
	for _, p := range profiles {
		for _, app := range p.apps {
			want := "neur0map"
			if app.Ecosystem.Independent {
				want = app.Developer
			}
			if p.name != want {
				t.Fatalf("wrong application credit for %s: %s", app.ID, p.name)
			}
		}
		for _, e := range p.components {
			c, ok := submissionFor(e.CreditID())
			if !ok || c.Login != p.name || e.Part == "" {
				t.Fatalf("wrong component credit: %s", e.ID())
			}
		}
		if p.name == "aethctl" && len(desktopcatalog.Filter(p.components, "bar", "")) == 0 {
			t.Fatal("missing creator bars")
		}
	}
	for _, id := range []string{"iris", "nomarchy", "python", "qsbar"} {
		if _, ok := submissionFor("desktop:" + id); ok {
			t.Fatalf("unverified import has PR attribution: %s", id)
		}
	}
	for _, id := range []string{"desktop:glasspane", "desktop:glasspane:artwork-hash"} {
		c, ok := submissionFor(id)
		if !ok || c.Login != "aethctl" || c.PR != 16 {
			t.Fatal("incorrect Glasspane attribution")
		}
	}
}

func TestCreatorLinkAndProfileNavigation(t *testing.T) {
	a := storefrontFixture(t)
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	a.desktopEntries = entries
	a.view = desktopPrefix + "subshells"
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(900, 750))}
	a.desktopClickable("maker:test").Click()
	a.makerLink(gtx, "test", "aethctl", colors.bright)
	if a.view != viewCreators || a.creatorSelected != "aethctl" {
		t.Fatal("creator link did not navigate")
	}
	if d := a.creatorPage(gtx); d.Size.X <= 0 || d.Size.Y <= 0 {
		t.Fatalf("profile layout: %v", d.Size)
	}
	for _, e := range entries {
		if e.Release.ID == "glasspane" && e.Part == "" {
			a.openDesktopEntry(e, gtx.Now)
			if a.view != viewCreators || a.desktopSelected != e.ID() {
				t.Fatal("opening submission lost creator context")
			}
			a.desktopBack.Clickable.Click()
			a.desktopDetail(gtx, e)
			if a.desktopSelected != "" || a.creatorSelected != "aethctl" {
				t.Fatal("back did not preserve profile")
			}
			break
		}
	}
	a.navigate(viewDiscover)
	if a.creatorSelected != "" {
		t.Fatal("creator filter leaked into Discover")
	}
}

func TestCreatorProfilesHideSecondaryCategories(t *testing.T) {
	a := storefrontFixture(t)
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	a.desktopEntries = entries
	hidden := map[string]bool{"colorscheme": true, "launcher": true, "desktopWidgets": true, "dock": true, "notification": true, "preset": true, "lockscreen": true, "wallpaperPicker": true, "sidebar": true, "osd": true, "clipboard": true, "overview": true}
	for _, p := range a.creatorProfiles() {
		for _, e := range append(p.desktop, p.components...) {
			if hidden[e.Category] {
				t.Fatalf("hidden category in profile: %s", e.Category)
			}
		}
	}
	for _, id := range []string{"subshells", "bar", "fastfetch", "settings", "powerMenu", "recording", "polkit", "cheatsheet"} {
		if !creatorCategoryVisible(id) {
			t.Fatalf("unexpected hidden category: %s", id)
		}
	}
	if len(desktopcatalog.Filter(a.desktopEntries, "colorscheme", "")) == 0 {
		t.Fatal("normal catalogue lost colour themes")
	}
}

func TestEveryCreditedCreatorHasBundledAvatar(t *testing.T) {
	a := storefrontFixture(t)
	for _, credit := range submissionCredits {
		if credit.Login == "" && credit.SubmittedBy != "" {
			continue // A catalogue import has no linked creator.
		}
		avatar, ok := creatorAvatars[creatorKey(credit.Login)]
		if !ok || avatar.Size() != image.Pt(256, 256) {
			t.Fatalf("missing or invalid GitHub avatar: %s", credit.Login)
		}
		for _, side := range []unit.Dp{48, 80} {
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(300, 200)}}
			d := a.creatorAvatar(gtx, credit.Login, side)
			if d.Size != image.Pt(int(side), int(side)) {
				t.Fatalf("incorrect avatar layout: %v", d.Size)
			}
		}
	}
}

func TestTheHighlightedCreatorChangesByWeek(t *testing.T) {
	profile := func(name string, items int) creatorProfile {
		return creatorProfile{name: name, desktop: make([]desktopcatalog.Entry, items), components: make([]desktopcatalog.Entry, 9)}
	}
	profiles := []creatorProfile{profile("Dee", 5), profile("bo", 3), profile("ann", 4), profile("cy", 2)}
	monday := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	var order []string
	for week := range 6 {
		start := monday.AddDate(0, 0, 7*week)
		first, ok := featuredCreator(profiles, start)
		last, _ := featuredCreator(profiles, start.AddDate(0, 0, 7).Add(-time.Second))
		away, _ := featuredCreator(profiles, start.In(time.FixedZone("far", 14*3600)))
		if !ok || first.name != last.name || first.name != away.name {
			t.Fatalf("week %d goes from %q to %q, elsewhere %q", week, first.name, last.name, away.name)
		}
		order = append(order, first.name)
	}
	for i, name := range order {
		if name == "cy" {
			t.Error("a creator with two items was highlighted")
		}
		if i >= 3 && name != order[i-3] || i > 0 && name == order[i-1] {
			t.Errorf("the turns are uneven: %v", order)
		}
	}
	if _, ok := featuredCreator([]creatorProfile{profile("cy", 2)}, monday); ok {
		t.Error("nobody has three items, yet one is highlighted")
	}
}

func TestTheCreatorsPageInOrder(t *testing.T) {
	a := treeFixture(t)
	a.navigate(viewCreators)
	var ids []string
	for _, s := range a.creatorSections(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)) {
		ids = append(ids, s.id)
	}
	if want := []string{"everyone", "highlight", "make"}; !slices.Equal(ids, want) {
		t.Fatalf("%v, want %v", ids, want)
	}
	w := newStoreWindow(a, image.Pt(1280, 2000))
	said := w.labels()
	for _, words := range []string{"This week's creator", "Made by the Ryoku team", "Make something for Ryoku"} {
		if !strings.Contains(said, words) {
			t.Errorf("the page does not say %q", words)
		}
	}
	w.click(t, "View submissions by lhenr1que")
	if a.creatorSelected != "lhenr1que" {
		t.Fatalf("opened %q", a.creatorSelected)
	}
}

func TestTheHighlightHasItemsOfItsOwn(t *testing.T) {
	app := creatorProfile{name: "apps-only", apps: make([]model.Application, 5)}
	if p, ok := featuredCreator([]creatorProfile{app}, time.Now()); ok {
		t.Errorf("%s is highlighted with nothing to show", p.name)
	}
	a := treeFixture(t)
	for week := range 4 {
		now := time.Date(2026, 12, 14+7*week, 12, 0, 0, 0, time.UTC)
		p, ok := featuredCreator(a.creatorProfiles(), now)
		if !ok {
			t.Fatal("nobody is highlighted")
		}
		for _, e := range a.newest(highlighted(p)) {
			for _, other := range highlighted(p) {
				if e.ID() == other.ID() {
					t.Errorf("week %d: %s is shown twice", week, e.Name)
				}
			}
		}
	}
}
