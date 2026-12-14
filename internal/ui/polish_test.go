package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/metadata"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func TestSetupBranches(t *testing.T) {
	for _, tc := range []struct {
		d                 model.Distro
		custom, apps, nix bool
	}{
		{model.DistroNixOS, true, true, true},
		{model.DistroNixOS, false, true, true},
		{model.DistroNixOS, true, false, false},
		{model.DistroNixOS, false, false, false},
		{model.DistroArch, true, true, false},
	} {
		t.Run(string(tc.d)+choose(tc.custom, "-custom", "")+choose(tc.apps, "-apps", ""), func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("PATH", t.TempDir())
			st, err := state.Open()
			if err != nil {
				t.Fatal(err)
			}
			entries, err := desktopcatalog.Load()
			if err != nil {
				t.Fatal(err)
			}
			a := &App{state: st, welcome: true, view: viewWelcome, desktopEntries: entries}
			a.host.Distro = tc.d
			a.selected = tc.d
			a.loadSetupChoices()
			a.setupChoice(tc.custom)
			if a.welcomeStep != 1 {
				t.Fatal("wrong second step")
			}
			a.setupChoice(tc.apps)
			if tc.d != model.DistroNixOS && tc.apps {
				if a.welcomeStep != 2 || !a.welcome {
					t.Fatal("missing optional Nix step")
				}
				a.setupChoice(false)
			}
			saved, err := state.Open()
			if err != nil {
				t.Fatal(err)
			}
			c := saved.Data.Sources
			if c == nil || c.Customisations != tc.custom || c.Flatpak != tc.apps || c.Nix != tc.nix || c.Apps != tc.nix {
				t.Fatalf("incorrect choices: %+v", c)
			}
			custom, software := false, false
			for _, row := range a.marketNavigation() {
				if row.id == "shells" {
					custom = true
				}
				if row.id == "apps" {
					software = true
				}
			}
			if custom != tc.custom || software != tc.apps {
				t.Fatal("disabled section still visible")
			}
			if !tc.nix && a.providerEnabled(model.ProviderNixProfile) {
				t.Fatal("Nix provider remained enabled")
			}
			if a.providerEnabled(model.ProviderAppImage) {
				t.Fatal("unrequested provider exposed")
			}
		})
	}
}

func TestPromotionalBannerFits(t *testing.T) {
	a := storefrontFixture(t)
	a.desktopEntries, _ = desktopcatalog.Load()
	for _, width := range []int{460, 680, 1080} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, 650)}}
		d := a.promotionalBanner(gtx)
		if d.Size.X != width || d.Size.Y > 440 {
			t.Fatalf("banner at %d: %v", width, d.Size)
		}
	}
	for _, c := range desktopcatalog.Categories {
		if navigationIcons[desktopPrefix+c.ID] == nil {
			t.Fatalf("missing category icon %s", c.ID)
		}
	}
}

func TestPromotionAutoCycleAndManualReset(t *testing.T) {
	a := storefrontFixture(t)
	old := desktopLook.ReduceMotion
	desktopLook.ReduceMotion = false
	defer func() { desktopLook.ReduceMotion = old }()
	now := time.Unix(100, 0)
	if got := a.advancePromotion(now, 3, true); !got.Equal(now.Add(5 * time.Second)) {
		t.Fatal("incorrect initial deadline")
	}
	a.advancePromotion(now.Add(4*time.Second), 3, true)
	if a.promoIndex != 0 {
		t.Fatal("advanced too early")
	}
	a.advancePromotion(now.Add(5*time.Second), 3, true)
	if a.promoIndex != 1 {
		t.Fatal("did not advance")
	}
	a.selectPromo(2, 3, now.Add(7*time.Second))
	a.advancePromotion(now.Add(10*time.Second), 3, true)
	if a.promoIndex != 2 {
		t.Fatal("manual selection did not reset deadline")
	}
	a.advancePromotion(now.Add(12*time.Second), 3, true)
	if a.promoIndex != 0 {
		t.Fatal("did not wrap")
	}
	a.promoPaused = true
	if !a.advancePromotion(now.Add(time.Minute), 3, true).IsZero() || a.promoIndex != 0 {
		t.Fatal("paused promotion advanced")
	}
	a.promoPaused = false
	a.reducedMotion.Value = true
	if !a.advancePromotion(now.Add(time.Minute), 3, true).IsZero() {
		t.Fatal("reduced motion scheduled autoplay")
	}
}

func TestNavigationGroupAnimationAndDesktopLayouts(t *testing.T) {
	a := storefrontFixture(t)
	oldReduce := desktopLook.ReduceMotion
	desktopLook.ReduceMotion = false
	defer func() { desktopLook.ReduceMotion = oldReduce }()
	a.syncMotion()
	a.desktopEntries, _ = desktopcatalog.Load()
	a.openFolder = "shells"

	now := time.Unix(200, 0)
	frame := func(ts time.Time) []animatedNavRow {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Now:         ts,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Min: image.Pt(240, 600), Max: image.Pt(240, 600)},
		}
		a.marketNavRows(gtx, false)
		return a.animatedMarketNavigation(gtx, false)
	}

	// Initial frame snaps open immediately without animating from 0.
	rows := frame(now)
	if len(rows) == 0 {
		t.Fatal("expected initial navigation rows")
	}

	// Close the folder and sample halfway through the 220ms transition.
	a.toggleFolder("shells")
	frame(now.Add(10 * time.Millisecond))
	mid := frame(now.Add(110 * time.Millisecond))
	var head, barChild animatedNavRow
	for _, r := range mid {
		if r.nav.id == "shells" {
			head = r
		}
		if r.nav.id == desktopPrefix+"bar" {
			barChild = r
		}
	}
	if head.expandProgress <= 0 || head.expandProgress >= 1 {
		t.Fatalf("expected midpoint expandProgress in (0,1), got %v", head.expandProgress)
	}
	if barChild.scale <= 0 || barChild.scale >= 1 {
		t.Fatalf("expected midpoint child scale in (0,1), got %v", barChild.scale)
	}

	// After 250ms, collapsed children are removed from animated list.
	done := frame(now.Add(260 * time.Millisecond))
	for _, r := range done {
		if r.nav.id == desktopPrefix+"bar" {
			t.Fatal("collapsed child remained visible after animation finished")
		}
	}

	// Verify redesigned Installed components classification, sorting, & layout.
	a.desktopReceipts = []desktopcatalog.Receipt{
		{Category: "subshells", ID: "arcane", Name: "Arcane", Version: "1.0.1", Parts: []string{"bar/arcane", "desktopWidgets/arcane"}},
		{Category: "subshells", ID: "caelestia", Name: "Caelestia", Version: "2.2.1"},
		{Category: "subshells", ID: "dynamic-island", Name: "Dynamic Island", Version: "0.0.1"},
		{Category: "barstyles", ID: "legacy-bar", Name: "Legacy Bar", Version: "0.1.0"},
		{Category: "subshells", ID: "custom-unknown", Name: "Custom Local", Version: "0.1.0"},
	}
	prepared := a.prepareInstalledReceipts("")
	if len(prepared) != 5 || prepared[0].name != "Arcane" || prepared[4].name != "Legacy Bar" {
		t.Fatalf("unexpected A-Z receipt sort: %+v", prepared)
	}
	byID := map[string]installedReceiptItem{}
	for _, it := range prepared {
		byID[it.receipt.ID] = it
	}
	if byID["arcane"].baseBucket != "components" || len(byID["arcane"].partLabels) != 2 {
		t.Fatalf("expected arcane as component collection with 2 labels, got %+v", byID["arcane"])
	}
	if byID["caelestia"].baseBucket != "subshells" || !byID["caelestia"].isFullShell {
		t.Fatalf("expected caelestia as full subshell, got %+v", byID["caelestia"])
	}
	if !byID["dynamic-island"].hasUpdate || byID["dynamic-island"].baseBucket != "subshells" {
		t.Fatalf("expected dynamic-island to flag update under subshells, got %+v", byID["dynamic-island"])
	}
	if byID["legacy-bar"].baseBucket != "legacy" || byID["custom-unknown"].baseBucket != "other" {
		t.Fatalf("expected legacy/other buckets, got %+v / %+v", byID["legacy-bar"], byID["custom-unknown"])
	}
	a.installedDesktopReverse = true
	rev := a.prepareInstalledReceipts("")
	if rev[0].name != "Legacy Bar" || rev[4].name != "Arcane" {
		t.Fatalf("unexpected Z-A receipt sort: %+v", rev)
	}
	a.installedDesktopReverse = false

	for _, width := range []int{460, 960} {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Min: image.Pt(width, 700), Max: image.Pt(width, 700)},
		}
		d := a.desktopInstalled(gtx)
		if d.Size.X != width || d.Size.Y <= 0 {
			t.Fatalf("desktopInstalled at %d: unexpected dims %v", width, d.Size)
		}
		for _, e := range a.desktopEntries {
			if e.Release.ID == "arcane" && e.Part == "" {
				var detailOps op.Ops
				dgtx := layout.Context{
					Ops:         &detailOps,
					Now:         now,
					Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Constraints{Min: image.Pt(width, 700), Max: image.Pt(width, 700)},
				}
				dd := a.desktopDetail(dgtx, e)
				if dd.Size.X != width || dd.Size.Y <= 0 {
					t.Fatalf("desktopDetail at %d: unexpected dims %v", width, dd.Size)
				}
				break
			}
		}
	}
}

func TestSheetChromeAndMaximalism(t *testing.T) {
	a := storefrontFixture(t)
	a.desktopEntries, _ = desktopcatalog.Load()

	oldLook := desktopLook
	oldColors := colors
	oldTheme := sharedTheme
	defer func() {
		desktopLook = oldLook
		colors = oldColors
		sharedTheme = oldTheme
	}()

	desktopLook.Gloss = true
	// Verify sheetPageMeta across views.
	a.navigate(viewDiscover)
	m := a.currentSheetMeta()
	if m.number != "00" || m.where != "Discover" || m.gloss != "発見" {
		t.Fatalf("unexpected Discover meta: %+v", m)
	}
	a.navigate(desktopPrefix + "subshells")
	m = a.currentSheetMeta()
	if m.number != "02.1" || m.gloss != "殻" || m.where != "Shells / Subshells" {
		t.Fatalf("unexpected Subshells meta: %+v", m)
	}
	a.desktopSelected = "arcane:"
	m = a.currentSheetMeta()
	if m.where != "Shells / Subshells / Arcane" {
		t.Fatalf("unexpected detail meta: %+v", m)
	}
	a.navigate("desktop:installed")
	m = a.currentSheetMeta()
	if m.number != "06.1" || m.where != "Library / Installed" {
		t.Fatalf("unexpected Installed desktop meta: %+v", m)
	}

	// Verify framedSheet and ruledSectionHead across viewport sizes.
	a.navigate(viewDiscover)
	now := time.Unix(300, 0)
	for _, size := range []image.Point{{460, 700}, {900, 760}, {1280, 840}} {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Min: size, Max: size},
		}
		d := a.framedSheet(gtx)
		if d.Size != size {
			t.Fatalf("framedSheet at %v: got %v", size, d.Size)
		}
		var secOps op.Ops
		sgtx := layout.Context{
			Ops:         &secOps,
			Now:         now,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, 200)},
		}
		sd := a.ruledSectionHead(sgtx, "Featured subshells", "01 / 06")
		if sd.Size.X != size.X || sd.Size.Y <= 0 {
			t.Fatalf("ruledSectionHead at %v: got %v", size, sd.Size)
		}
	}
}

func TestYouTubeDetailLayoutAndTransitionChoreography(t *testing.T) {
	a := storefrontFixture(t)
	a.desktopEntries, _ = desktopcatalog.Load()
	oldReduce := desktopLook.ReduceMotion
	desktopLook.ReduceMotion = false
	defer func() { desktopLook.ReduceMotion = oldReduce }()
	a.syncMotion()

	var arcane, arcaneBar desktopcatalog.Entry
	for _, e := range a.desktopEntries {
		if e.Release.ID == "arcane" && e.Part == "" {
			arcane = e
		}
		if e.Release.ID == "arcane" && e.Part != "" && arcaneBar.Part == "" {
			arcaneBar = e
		}
	}
	if arcane.Release.ID == "" || arcaneBar.Part == "" {
		t.Fatal("missing arcane entries in catalogue")
	}

	now := time.Unix(400, 0)
	a.openDesktopEntry(arcane, now)
	if a.desktopSelected != arcane.ID() || !a.detailMotionStart.Equal(now) {
		t.Fatalf("openDesktopEntry did not set selection/motion: %q %v", a.desktopSelected, a.detailMotionStart)
	}

	// Render YouTube two-column detail (1180px) and narrow stacked detail (460px) for collection and part.
	for _, entry := range []desktopcatalog.Entry{arcane, arcaneBar} {
		a.openDesktopEntry(entry, now)
		for _, width := range []int{460, 1180} {
			var dops op.Ops
			gtx := layout.Context{
				Ops:         &dops,
				Now:         now.Add(120 * time.Millisecond),
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Constraints{Min: image.Pt(width, 760), Max: image.Pt(width, 760)},
			}
			d := a.desktopDetail(gtx, entry)
			if d.Size.X != width || d.Size.Y <= 0 {
				t.Fatalf("desktopDetail(%s) at %d: unexpected dims %v", entry.ID(), width, d.Size)
			}
		}
	}
}

func TestAppDetailDossierAndAppWideMotion(t *testing.T) {
	a := storefrontFixture(t)
	a.checking = map[string]bool{}
	a.images = map[string]paint.ImageOp{}
	a.screenshots = map[string]map[int]paint.ImageOp{}
	a.imageLoading = map[string]bool{}
	a.imageFailedAt = map[string]time.Time{}
	a.metadata = map[string]metadata.FlathubApp{}
	a.metadataLoading = map[string]bool{}
	a.metadataFailedAt = map[string]time.Time{}
	a.cardButtons = map[string]*kit.Click{}
	oldReduce := desktopLook.ReduceMotion
	desktopLook.ReduceMotion = false
	defer func() { desktopLook.ReduceMotion = oldReduce }()
	a.syncMotion()

	item := model.Application{
		ID:         "ryoku:ryotunes",
		Name:       "Ryotunes",
		Developer:  "Ryoku",
		Summary:    "Desktop music player",
		Categories: []string{"Audio"},
		Variants: map[model.Distro][]model.Variant{
			a.selected: {
				{Kind: model.ProviderNixFlake, Package: "ryotunes", Version: "1.0.0"},
				{Kind: model.ProviderFlatpak, Package: "dev.ryoku.Ryotunes", Version: "1.0.0"},
			},
		},
	}
	a.openDetail(item)
	a.loadLocalPreview(item.ID)
	now := time.Unix(500, 0)
	a.appDetailMotionStart = now

	// Verify applicationDetail renders cleanly in narrow (460px) and wide two-column (1180px) modes.
	for _, width := range []int{460, 1180} {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now.Add(120 * time.Millisecond),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Min: image.Pt(width, 760), Max: image.Pt(width, 760)},
		}
		d := a.applicationDetail(gtx, item)
		if d.Size.X != width || d.Size.Y <= 0 {
			t.Fatalf("applicationDetail at %d: unexpected dims %v", width, d.Size)
		}
	}

	// Verify gallerySlide and setGalleryIndex choreography.
	a.setGalleryIndex(2, 4, now)
	if a.galleryIndex != 2 || a.galleryFrom != 0 || a.galleryDir != 1 {
		t.Fatalf("unexpected gallery slide state: idx=%d from=%d dir=%d", a.galleryIndex, a.galleryFrom, a.galleryDir)
	}
	var gops op.Ops
	ggtx := layout.Context{
		Ops:         &gops,
		Now:         now.Add(140 * time.Millisecond),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Min: image.Pt(400, 225), Max: image.Pt(400, 225)},
	}
	fromCalled, toCalled := false, false
	a.gallerySlide(ggtx,
		func(gtx layout.Context) layout.Dimensions {
			fromCalled = true
			return layout.Dimensions{Size: image.Pt(400, 225)}
		},
		func(gtx layout.Context) layout.Dimensions {
			toCalled = true
			return layout.Dimensions{Size: image.Pt(400, 225)}
		},
	)
	if !fromCalled || !toCalled {
		t.Fatalf("expected gallerySlide to render both slides mid-transition: from=%v to=%v", fromCalled, toCalled)
	}
}
