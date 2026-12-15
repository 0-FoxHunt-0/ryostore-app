package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/op/paint"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

func givePictures(a *App, e desktopcatalog.Entry, size image.Point) {
	art := map[int]paint.ImageOp{}
	for i := range e.Artwork() {
		art[i] = paint.NewImageOp(image.NewNRGBA(image.Rectangle{Max: size}))
	}
	a.screenshots[desktopArtworkID(e)], a.screenshots[desktopArtworkID(e)+smallPicture] = art, art
}

func TestAnItemsPage(t *testing.T) {
	a := treeFixture(t)
	e := wholeEntry(t, a, "glasspane")
	givePictures(a, e, image.Pt(64, 36))
	for _, size := range []image.Point{{800, 4000}, {1280, 4000}, {1908, 4000}} {
		a.openDesktopEntry(e, time.Now())
		w := newStoreWindow(a, size)
		said := w.labels()
		for _, words := range []string{e.Name, e.Release.Summary, "Version", "Ryoku team", "What is inside", "More by aethctl", "More subshells"} {
			if !strings.Contains(said, words) {
				t.Errorf("%v: the page does not say %q", size, words)
			}
		}
		for _, name := range []string{"Install", "← Back", "View submissions by aethctl"} {
			if _, ok := w.find(name); !ok {
				if _, ok = w.find(strings.TrimPrefix(name, "← ")); !ok {
					t.Errorf("%v: no %q to press", size, name)
				}
			}
		}
		n := len(e.Artwork())
		w.press(key.NameLeftArrow)
		if a.galleryIndex != n-1 {
			t.Errorf("%v: left went to picture %d of %d", size, a.galleryIndex+1, n)
		}
		w.click(t, "Next picture")
		if a.galleryIndex != 0 {
			t.Errorf("%v: next went to picture %d", size, a.galleryIndex+1)
		}
		w.click(t, "Show picture 2 of "+strings.Fields(plural(n, "x"))[0])
		if a.galleryIndex != 1 {
			t.Errorf("%v: the strip went to picture %d", size, a.galleryIndex+1)
		}
		w.press(key.NameEscape)
		if a.desktopSelected != "" {
			t.Errorf("%v: Escape stayed", size)
		}
	}
}

func TestAnAppsPage(t *testing.T) {
	a := treeFixture(t)
	a.checking = map[string]bool{"blender": true, "community:tendril": true, "ryoku:ryotunes": true}
	a.state.Data.Sources = &state.SourceChoices{Apps: true, Nix: true, Flatpak: true}
	pictures := map[string]int{"community:tendril": 6, "ryoku:ryotunes": 4}
	for id, want := range map[string][]string{
		"blender":           {"Not made by the Ryoku team", "Comes from", "Where to get it"},
		"community:tendril": {"Ryoku team", "aethctl", "More made for Ryoku"},
		"ryoku:ryotunes":    {"Ryoku team"},
	} {
		item, _ := a.catalog.App(id)
		a.navigate(viewBrowse)
		a.openDetail(item)
		w := newStoreWindow(a, image.Pt(1280, 3000))
		said := w.labels()
		for _, words := range want {
			if !strings.Contains(said, words) {
				t.Errorf("%s: the page does not say %q", id, words)
			}
		}
		if n := pictures[id]; n != 0 && a.galleryCount != n {
			t.Errorf("%s: %d pictures to turn, want %d", id, a.galleryCount, n)
		}
	}
}

// What comes with every Ryoku desktop is not for getting, but someone who has
// it listed as installed can still open it.
func TestBundledAppsAreNotOffered(t *testing.T) {
	a := treeFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Apps: true, Nix: true, Flatpak: true}
	a.navigate(viewBrowse)
	a.source = "nix-flake"
	a.ensureDiscoverCache()
	var ids []string
	for _, item := range a.discoverApps {
		ids = append(ids, item.ID)
	}
	for _, p := range a.promotions() {
		ids = append(ids, p.id)
	}
	for _, p := range a.creatorProfiles() {
		for _, item := range p.apps {
			ids = append(ids, item.ID)
		}
	}
	for _, item := range a.search("ryo").apps {
		ids = append(ids, item.ID)
	}
	for _, id := range bundledApps {
		if slices.Contains(ids, id) {
			t.Errorf("%s is offered", id)
		}
		if _, ok := a.catalog.App(id); !ok {
			t.Errorf("%s left the catalogue", id)
		}
	}
	if !slices.Contains(ids, "ryoku:ryotunes") {
		t.Error("Ryotunes is gone too")
	}
}

func TestTheSmallestSharpCopyIsFetched(t *testing.T) {
	got := cardURLs([]string{"a/image-1_orig.png", "a/image-1_1248x920@1.png", "a/image-1_224x165@1.png", "a/image-1_752x555@1.png"})
	if got[0] != "a/image-1_752x555@1.png" || len(got) != 4 {
		t.Fatalf("%v", got)
	}
}

func TestAnItemsPageCreditsTheOriginal(t *testing.T) {
	var opened []string
	browser := openLink
	openLink = func(url string) { opened = append(opened, url) }
	defer func() { openLink = browser }()

	a := treeFixture(t)
	for id, want := range map[string]struct {
		says []string
		link string
	}{
		"iris":   {[]string{"Based on iNiR by snowarch", "snowarch and iNiR contributors", "GPL-3.0-only"}, "https://github.com/snowarch/iNiR"},
		"python": {[]string{"Based on serpantinum by ilyamiro", "AGPL-3.0-or-later"}, "https://github.com/ilyamiro/serpantinum"},
		"chroma": {[]string{"Made by aethctl", "MIT"}, "https://github.com/aethctl/chroma-shell"},
		"arcane": {[]string{"Made for Ryoku by aethctl", "GPL-3.0-or-later"}, ""},
	} {
		for _, size := range []image.Point{{800, 5000}, {1280, 5000}} {
			opened = nil
			a.openDesktopEntry(wholeEntry(t, a, id), time.Now())
			w := newStoreWindow(a, size)
			said := w.labels()
			for _, words := range want.says {
				if !strings.Contains(said, words) {
					t.Errorf("%s %v: the page does not say %q", id, size, words)
				}
			}
			if strings.Contains(said, "Based on") != strings.HasPrefix(want.says[0], "Based on") {
				t.Errorf("%s: wrong about what it is based on", id)
			}
			expect := []string{"https://github.com/Ryoku-dev/ryostore-app/blob/main/content/subshells/" + id + "/LICENSE"}
			w.click(t, "Read the licence  ↗")
			name := "See the original  ↗"
			if !strings.HasPrefix(want.says[0], "Based on") {
				name = "See the project  ↗"
			}
			if _, ok := w.find(name); ok != (want.link != "") {
				t.Errorf("%s: link to the original: %v", id, ok)
			} else if ok {
				w.click(t, name)
				expect = append(expect, want.link)
			}
			if !slices.Equal(opened, expect) {
				t.Errorf("%s: opened %v", id, opened)
			}
		}
	}
}

func TestTeamAndOriginReadIndependently(t *testing.T) {
	a := treeFixture(t)
	valentines := desktopcatalog.Entry{Category: "subshells", Name: "Valentines", Release: desktopcatalog.Release{
		ID: "valentines", Name: "Valentines", Version: "2.0.0", Author: "dodo986", Origin: "ryoku-original", Official: true, StoreBase: storeorigin.UnstableBase,
	}}
	a.desktopEntries = append(a.desktopEntries, valentines)
	a.navigate(desktopPrefix + "subshells")
	w := newStoreWindow(a, image.Pt(1280, 940))
	if labels := w.labels(); !strings.Contains(labels, "View submissions by dodo986") || !strings.Contains(labels, "Original") || !strings.Contains(labels, "Upstream") {
		t.Error("missing credit or origin on subshell cards")
	}
	w.click(t, "Valentines")
	if labels := w.labels(); !strings.Contains(labels, "Made by the Ryoku team") || !strings.Contains(labels, "Made for Ryoku by dodo986") || strings.Contains(labels, "Community submission") {
		t.Error("the Valentines page does not recognize its creator")
	}
	a.openDesktopEntry(wholeEntry(t, a, "iris"), time.Now())
	w.frames()
	if labels, _, _ := strings.Cut(w.labels(), "What is inside"); !strings.Contains(labels, "Upstream") || !strings.Contains(labels, "Maintained by the Ryoku team") || strings.Contains(labels, "Made by the Ryoku team") {
		t.Errorf("wrong Shima attribution: %s", labels)
	}
}
