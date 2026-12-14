package ui

import (
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func storefrontFixture(t *testing.T) *App {
	t.Helper()
	// the style worn by whoever runs the tests must not decide them
	newDesktopFiles(t).wear()
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return &App{catalog: c, service: service.New(c), state: &state.Store{}, selected: model.DistroNixOS, theme: newTheme(), source: sourceAll, category: "All", view: viewBrowse,
		cardButtons: map[string]*kit.Click{}, images: map[string]paint.ImageOp{}, screenshots: map[string]map[int]paint.ImageOp{}}
}

// officialSource is the Ryoku flake, or Ryoku's own repository when the tests run
// on a Ryoku desktop.
func officialSource(v model.Variant) bool {
	return v.Official && (v.Kind == model.ProviderNixProfile && v.FlakeRef == catalog.HyperionAppsFlake || v.Channel == "ryoku")
}

func TestOfficialSearchUsesHyperionProvider(t *testing.T) {
	a := storefrontFixture(t)
	a.query.SetText("Ryotunes")
	a.ensureDiscoverCache()
	if len(a.discoverApps) == 0 || a.discoverApps[0].ID != "ryoku:ryotunes" {
		t.Fatal("official name match was not surfaced")
	}
	for _, variants := range a.discoverApps[0].Variants {
		for _, v := range variants {
			if !officialSource(v) {
				t.Fatal("search offered a legacy provider")
			}
		}
	}
}

func TestPreferredProviderFallbackExplanation(t *testing.T) {
	if preferredFallbackText(model.ProviderFlatpak, model.ProviderFlatpak) != "" {
		t.Fatal("unexpected fallback")
	}
	if preferredFallbackText(model.ProviderFlatpak, model.ProviderNixProfile) == "" {
		t.Fatal("fallback must be explained")
	}
}

func TestEmbeddedTypographyAndArtwork(t *testing.T) {
	for _, name := range []string{"SpaceGrotesk-Regular.ttf", "SpaceGrotesk-SemiBold.ttf"} {
		if data, err := typeAssets.ReadFile("assets/" + name); err != nil || len(data) == 0 {
			t.Fatal("missing static font", name)
		}
	}
	a := storefrontFixture(t)
	for _, id := range []string{"ryoku:ryotunes", "ryoku:ryomanager"} {
		a.loadLocalPreview(id)
		if _, ok := a.screenshot(id, 0); !ok {
			t.Fatal("missing authentic preview", id)
		}
	}
}

func TestGallerySkipsFailedScreenshotSlots(t *testing.T) {
	a := storefrontFixture(t)
	a.screenshots["example"] = map[int]paint.ImageOp{2: {}, 5: {}}
	indices := a.screenshotIndices("example")
	if len(indices) != 2 || indices[0] != 2 || indices[1] != 5 {
		t.Fatalf("invalid loaded screenshot ordering: %v", indices)
	}
}

func TestUnavailableHostSourceCanBrowseButNotInstall(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	a := storefrontFixture(t)
	visible := map[string]bool{}
	for _, source := range a.visibleSources() {
		visible[source.ID] = true
	}
	if !visible["flatpak"] || !visible["nix-profile"] {
		t.Fatal("missing tool hid software catalogue")
	}
	if a.methodAvailable(model.Variant{Kind: model.ProviderFlatpak}) || a.methodAvailable(model.Variant{Kind: model.ProviderNixProfile}) {
		t.Fatal("unavailable tool allowed installation")
	}
	if visible["dnf"] || visible["pacman"] || visible["xbps"] || visible["appimage"] {
		t.Fatal("irrelevant provider exposed")
	}
}

func TestDeclarativePreferenceSelectsGuidanceWithoutAHelper(t *testing.T) {
	a := storefrontFixture(t)
	a.state.Data.PreferredProvider = model.ProviderNixConfig
	item, ok := a.catalog.App("gimp")
	if !ok {
		t.Fatal("missing GIMP")
	}
	selected := a.defaultVariant(item)
	if selected < 0 || item.Variants[model.DistroNixOS][selected].Kind != model.ProviderNixConfig {
		t.Fatal("declarative preference was ignored")
	}
	if a.pending != nil {
		t.Fatal("selecting a preference must not create a transaction")
	}
}

func TestCarouselWrapAndReducedMotion(t *testing.T) {
	a := storefrontFixture(t)
	const count = 3
	a.reducedMotion.Value = true
	a.selectPromo(-1, count, time.Now())
	if a.promoIndex != count-1 || !a.promoStart.IsZero() {
		t.Fatal("manual wrap or reduced motion failed")
	}
	a.selectPromo(a.promoIndex+1, count, time.Now())
	if a.promoIndex != 0 {
		t.Fatal("carousel did not wrap forwards")
	}
}

func TestSkipSetupPreservesExistingPreferences(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	st.Data.PreferredProvider = model.ProviderNixProfile
	st.Data.Appearance.ReducedMotion = true
	a := &App{state: st, welcome: true}
	a.skipOnboarding()
	restored, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	if !restored.Data.WelcomeDone || restored.Data.PreferredProvider != model.ProviderNixProfile || !restored.Data.Appearance.ReducedMotion {
		t.Fatal("skip setup changed saved preferences")
	}
}

func TestSuppliedScreenshotsKeepTheirSize(t *testing.T) {
	a := storefrontFixture(t)
	a.loadLocalPreview("ryoku:ryotunes")
	if got := a.screenshotIndices("ryoku:ryotunes"); len(got) != 4 {
		t.Fatalf("expected all four supplied screenshots, got %v", got)
	}
	for i := 0; i < 4; i++ {
		shot, ok := a.screenshot("ryoku:ryotunes", i)
		if !ok || shot.Size().X < 1400 || shot.Size().Y < 980 {
			t.Fatalf("missing or resized source %d: %v", i, shot.Size())
		}
	}
}

func TestMethodSelectionUpdatesBeforeDetailLayout(t *testing.T) {
	a := storefrontFixture(t)
	a.variantSelection = map[string]int{"test": 0}
	a.providerButtons = map[string]*kit.Click{}
	item := model.Application{ID: "test", Variants: map[model.Distro][]model.Variant{model.DistroNixOS: {
		{Kind: model.ProviderNixConfig, Package: "first"}, {Kind: model.ProviderNixConfig, Package: "second"},
	}}}
	a.pending = &provider.Plan{AppID: item.ID}
	a.showConfig = true
	var ops op.Ops
	gtx := layout.Context{Ops: &ops}
	a.methodControl(item, 1).Click()
	a.updateMethodSelection(gtx, item)
	if a.variantSelection[item.ID] != 1 || a.pending != nil || a.showConfig {
		t.Fatal("selection and action state were not updated in the input frame")
	}
	a.busy = true
	a.methodControl(item, 0).Click()
	a.updateMethodSelection(gtx, item)
	if a.variantSelection[item.ID] != 1 {
		t.Fatal("selection changed during a transaction")
	}
}

func TestHyperionAppsOnNativeHostWithExistingNixChoice(t *testing.T) {
	a := storefrontFixture(t)
	a.selected = model.DistroArch
	a.host.Distro = model.DistroArch
	a.state.Data.Sources = &state.SourceChoices{Nix: true}
	a.source = "nix-flake"
	a.ensureDiscoverCache()
	if len(a.discoverApps) != 8 {
		t.Fatalf("expected eight Hyperion apps, got %d", len(a.discoverApps))
	}
	if !a.sourceChoices().Apps {
		t.Fatal("previous native Nix selection did not enable the official catalogue")
	}
	for _, app := range a.discoverApps {
		if app.Ecosystem.Status == "Bundled" || app.Ecosystem.Status == "Installed" {
			if len(app.Variants) != 0 {
				t.Fatal("bundled app has an installation method")
			}
			continue
		}
		variants := app.Variants[a.selected]
		if len(variants) == 0 || slices.ContainsFunc(variants, func(v model.Variant) bool { return !officialSource(v) }) {
			t.Fatalf("missing Hyperion install on native host: %s", app.ID)
		}
	}
}
