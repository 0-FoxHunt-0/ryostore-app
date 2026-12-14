package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
)

func TestCreatorDirectoryUsesSubmissionPRs(t *testing.T) {
	a := storefrontFixture(t)
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	a.desktopEntries = entries
	profiles := a.creatorProfiles()
	expected := map[string]int{"aethctl": 22, "dodo986": 3, "feelyourwarmth": 2, "neur0map": 9, "lhenr1que": 1, "eduardoaugustolb": 1}
	if len(profiles) != len(expected) {
		t.Fatalf("unexpected profiles: %d", len(profiles))
	}
	for _, p := range profiles {
		if len(p.desktop)+len(p.apps) != expected[p.name] {
			t.Fatalf("incorrect submission count for %s", p.name)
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
			if app.ID == "ryoku:ryomanager" || app.ID == "ryoku:ryostore" {
				want = "aethctl"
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
	a.desktopClickable("creator-link:desktop:glasspane:aethctl").Click()
	a.creatorLink(gtx, "desktop:glasspane", "aethctl", colors.bright)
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
