package desktopcatalog

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestImportedCatalogue(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(Filter(entries, "subshells", "")); got != 22 {
		t.Fatalf("collections: %d", got)
	}
	for category, count := range map[string]int{"bar": 21, "colorscheme": 394, "launcher": 15, "desktopWidgets": 8, "dock": 9, "fastfetch": 41} {
		if got := len(Filter(entries, category, "")); got != count {
			t.Fatalf("%s: %d", category, got)
		}
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.ID()] {
			t.Fatalf("duplicate %s", e.ID())
		}
		seen[e.ID()] = true
		if e.Release.ID == "glasspane" {
			for _, art := range e.Artwork() {
				if !strings.HasPrefix(art, "media/glasspane/") {
					t.Fatal("incorrect Glasspane artwork exposed")
				}
			}
		}
	}
	gp := Filter(entries, "subshells", "glasspane")
	if len(gp) != 1 || gp[0].Release.Metadata.ComponentsOnly || gp[0].Release.DownloadPaused {
		t.Fatal("Glasspane collection lost")
	}
	if len(Filter(entries, "launcher", "glasspane")) != 1 {
		t.Fatal("launcher not indexed")
	}
}

func TestInvalidRegistryRejected(t *testing.T) {
	for _, raw := range []string{`{}`, `{"subshells":[{"id":"../escape"}]}`, `{"subshells":[{"id":"x","name":"x","version":"1","path":"subshells/x","manifest":"manifest.json","manifestSha256":"bad"}]}`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestFastfetchIdentityAndReceiptIsolation(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var shell, fetch Entry
	for _, e := range entries {
		if e.Release.ID == "chroma" && e.Part == "" {
			if e.Category == "fastfetch" {
				fetch = e
			} else {
				shell = e
			}
		}
	}
	if fetch.ID() == shell.ID() || fetch.Name == "" || shell.Name == "" {
		t.Fatal("category collision")
	}
	r := Receipt{ID: "chroma", Category: "fastfetch"}
	if !r.Holds(fetch) || r.Holds(shell) {
		t.Fatal("fastfetch receipt matched a subshell")
	}
	for _, e := range Filter(entries, "fastfetch", "") {
		if e.Release.ID == "vector" || e.Release.ID == "terminal-84" {
			t.Fatal("delisted style returned")
		}
	}
}

func TestStorefrontBarsAndSubshellsAreSeparate(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	bars := map[string]bool{
		"chroma": true, "dynamic-island": true, "karuma": true, "orbit": true, "qsbar": true, "ricelin": true,
	}
	shells := map[string]bool{
		"arcane": true, "caelestia": true, "end-4-pc": true, "glasspane": true, "gokko": true, "hakuspace": true, "ii-p3drovfx": true, "imi": true, "iris": true, "lumania": true, "minflair": true, "nomarchy": true, "oxta": true, "python": true, "tansu": true, "sukunabikona": true,
	}
	for category, want := range map[string]map[string]bool{"bar": bars, "subshells": shells} {
		got := BrowseFilter(entries, category, "")
		if len(got) != len(want) {
			t.Fatalf("%s has %d listings, want %d", category, len(got), len(want))
		}
		for _, e := range got {
			if !want[e.Release.ID] {
				t.Fatalf("unexpected %s in %s", e.Release.ID, category)
			}
			if len(BrowseFilter(entries, category, e.Release.Name)) == 0 {
				t.Fatalf("search lost %s", e.Name)
			}
		}
	}
	for _, e := range BrowseFilter(entries, "", "") {
		if (e.Category == "subshells" && bars[e.Release.ID]) || (e.Category == "bar" && shells[e.Release.ID]) {
			t.Fatalf("duplicate storefront listing: %s", e.ID())
		}
	}
	for _, category := range []string{"colorscheme", "launcher", "desktopWidgets", "dock", "fastfetch", "preset"} {
		if len(BrowseFilter(entries, category, "")) != len(Filter(entries, category, "")) {
			t.Fatalf("changed unrelated category %s", category)
		}
	}
	if len(Filter(entries, "bar", "glasspane")) != 1 || len(Filter(entries, "subshells", "orbit")) != 1 {
		t.Fatal("underlying install and receipt entries were lost")
	}
}

func TestMorphStorefrontAndLegacyIdentity(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	shells := BrowseFilter(entries, "subshells", "Morph")
	if len(shells) != 1 || shells[0].Name != "Morph" || shells[0].Release.ID != "sukunabikona" {
		t.Fatalf("Morph storefront identity: %+v", shells)
	}
	if len(BrowseFilter(entries, "bar", "Morph")) != 0 {
		t.Fatal("Morph is duplicated in Bars")
	}
	if len(Filter(entries, "bar", "Morph")) != 1 {
		t.Fatal("existing adaptive bar component was lost")
	}
	receipt := Receipt{ID: "sukunabikona", Category: "subshells", Version: "1.2.0"}
	if !receipt.Holds(shells[0]) {
		t.Fatal("legacy receipt no longer matches Morph")
	}
}

func TestLegacyLockscreensRemainAvailable(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(`clockwork-tape dog-samurai enfield field forest genshin girl-coffee girl-pillow last-of-us man-bicycle material-you material-you-dark minecraft nier-automata ninja-gaiden nothing nothing-interface osu osumania pdp11-panel pixel-coffee pixel-cyberpunk pixel-dusk-city pixel-emerald pixel-hollowknight pixel-munchlax pixel-night-city pixel-rainyroom pixel-sakura pixel-skyscrapers pixel-waterfall r1999-1 r1999-2 star-rail sword terminal terraria windows-7 winter women-umbrella world-machine wuwa`)
	standalone := map[string]Entry{}
	for _, e := range BrowseFilter(entries, "lockscreen", "") {
		if e.ProductCategory() == "lockscreens" {
			standalone[e.Release.ID] = e
		}
	}
	for _, id := range want {
		e, ok := standalone[id]
		if !ok {
			t.Fatalf("legacy lockscreen missing: %s", id)
		}
		if e.Part != "" || len(e.Artwork()) == 0 {
			t.Fatalf("legacy lockscreen lacks a standalone listing or preview: %s", id)
		}
	}
}

func TestEverySubshellNamesItsLicenceAndWhereItCameFrom(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range Filter(entries, "subshells", "") {
		r := e.Release
		if r.License == "" || r.Origin != "ryoku-original" && r.Upstream == "" {
			t.Errorf("%s: licence %q, origin %q, upstream %q", r.ID, r.License, r.Origin, r.Upstream)
		}
		if want := "https://github.com/Ryoku-dev/ryostore-app/blob/main/content/subshells/" + r.ID + "/LICENSE"; e.LicenseURL() != want {
			t.Errorf("%s: licence at %q", r.ID, e.LicenseURL())
		}
	}
}

func TestLicenceOfAStoreCopy(t *testing.T) {
	e := Entry{Release: Release{ID: "x", Path: "subshells/x", StoreBase: "https://mirror.example/main"}}
	if got := e.LicenseURL(); got != "https://mirror.example/main/subshells/x/LICENSE" {
		t.Fatal(got)
	}
	e.Release.StoreBase = "file:///srv/store"
	if got := e.LicenseURL(); got != "" {
		t.Fatalf("a local store gave %q", got)
	}
}

func TestOnlyAWebAddressIsAnUpstream(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/snowarch/iNiR": "https://github.com/snowarch/iNiR",
		"http://example.org/x":             "",
		"file:///etc/passwd":               "",
		"https://":                         "",
		"--help":                           "",
	} {
		var r Release
		data, _ := json.Marshal(map[string]string{"upstream": raw})
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		if r.Upstream != want {
			t.Errorf("%q became %q", raw, r.Upstream)
		}
	}
}
