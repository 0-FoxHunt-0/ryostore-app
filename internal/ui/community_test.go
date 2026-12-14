package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func TestCommunityPromotionsScope(t *testing.T) {
	a := storefrontFixture(t)
	a.source = "nix-flake"
	a.state.Data.Sources = &state.SourceChoices{Apps: true}
	items := a.communityPromotions()
	if len(items) != 2 || items[0].id != "community:tendril" || items[1].id != "community:valen" {
		t.Fatalf("unexpected promotions: %+v", items)
	}
	for _, item := range items {
		if item.app == nil || item.app.Ecosystem == nil || !item.app.Ecosystem.Independent {
			t.Fatalf("independent project exposed as official: %+v", item)
		}
		a.loadIcon(*item.app)
		if _, ok := a.artwork(item.id); !ok {
			t.Fatalf("missing bundled icon: %s", item.id)
		}
		a.loadLocalPreview(item.id)
		want := 6
		if item.id == "community:valen" {
			want = 4
		}
		if len(a.screenshotIndices(item.id)) != want {
			t.Fatalf("wrong gallery size for %s", item.id)
		}
		if _, ok := a.screenshot(item.id, 0); !ok {
			t.Fatalf("missing bundled screenshot: %s", item.id)
		}
	}
	for _, item := range catalog.RyokuApplications() {
		if item.Ecosystem.Independent {
			t.Fatalf("official catalogue contains community project: %s", item.ID)
		}
	}
	if got := a.search("Valen").apps; len(got) == 0 || got[0].ID != "community:valen" {
		t.Fatalf("a search does not find a community project: %+v", got)
	}
	a.source = sourceAll
	if len(a.communityPromotions()) != 0 {
		t.Fatal("community footer leaked into Browse all")
	}
	a.source = "nix-flake"
	a.view = viewDiscover
	if len(a.communityPromotions()) != 0 {
		t.Fatal("community footer leaked into Discover")
	}
	a.view = viewBrowse
	a.state.Data.Sources = &state.SourceChoices{}
	if len(a.communityPromotions()) != 0 {
		t.Fatal("community footer ignored disabled Apps source")
	}
}

func TestCommunityFooterFits(t *testing.T) {
	a := storefrontFixture(t)
	a.source = "nix-flake"
	a.state.Data.Sources = &state.SourceChoices{Apps: true}
	for _, width := range []int{460, 680, 1080} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, 480)}}
		d := a.communityFooter(gtx, a.communityPromotions())
		if d.Size.X != width || d.Size.Y > 480 || d.Size.Y == 0 {
			t.Fatalf("footer at %d: %v", width, d.Size)
		}
	}
}

func TestCommunityInstallMethods(t *testing.T) {
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Apps: true}
	for _, app := range catalog.CommunityApplications() {
		if !app.Supports(a.selected) {
			continue
		}
		variants := app.Variants[a.selected]
		if len(variants) != 1 || !catalog.CommunityVariant(variants[0]) || !a.variantEnabled(variants[0]) {
			t.Fatalf("missing independent Nix install method: %s", app.ID)
		}
		if variants[0].Official {
			t.Fatal("independent package marked official")
		}
		a.state.Data.Sources = &state.SourceChoices{Nix: true, Flatpak: true}
		if a.variantEnabled(variants[0]) {
			t.Fatal("disabled Ryoku Apps still permits community installation")
		}
		a.state.Data.Sources = &state.SourceChoices{Apps: true}
	}
}
