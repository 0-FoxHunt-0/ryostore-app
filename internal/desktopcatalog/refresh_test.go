package desktopcatalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

func TestStoreRefreshReplacesCompleteReleases(t *testing.T) {
	original, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var current Release
	for _, entry := range original {
		if entry.ID() == "sukunabikona:" {
			current = entry.Release
			break
		}
	}
	if current.ID == "" {
		t.Fatal("missing bundled release")
	}
	makeRegistry := func(version string) []byte {
		t.Helper()
		next := current
		next.Version = version
		next.Parts = map[string]Part{"desktop": {}, "dock/test": {Name: "Test dock"}}
		next.ManifestSHA = strings.Repeat("a", 64)
		extra := Release{ID: "example", Name: "New", Version: "1.0.0", Path: "subshells/example", Manifest: "manifest.json", ManifestSHA: strings.Repeat("b", 64), Preview: "preview.webp"}
		data, err := json.Marshal(map[string]any{"schema": 1, "subshells": []Release{next, extra}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, tc := range []struct {
		base, version string
		replace       bool
	}{
		{storeorigin.Base, "1.2.0", false},
		{storeorigin.Base, current.Version, false},
		{storeorigin.Base, "12.0.0", true},
		{storeorigin.UnstableBase, current.Version, false},
		{storeorigin.UnstableBase, "12.0.0", true},
		{"https://mirror.example", current.Version, true},
	} {
		entries, err := mergeRegistry(makeRegistry(tc.version), tc.base)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		var release Release
		for _, e := range entries {
			if seen[e.ID()] {
				t.Fatalf("duplicate %q", e.ID())
			}
			seen[e.ID()] = true
			if e.ProductCategory() != "subshells" && e.Release.StoreBase != "" {
				t.Fatalf("unpublished category became remote: %s", e.ID())
			}
			if e.ID() == "example:" && e.ArtworkURL(e.Artwork()[0]) != tc.base+"/subshells/example/preview.webp" {
				t.Fatalf("wrong artwork origin for %s", e.ID())
			}
			if e.ID() == current.ID+":" {
				release = e.Release
			}
		}
		if !seen["example:"] || seen[current.ID+":dock/test"] != tc.replace || (release.StoreBase != "") != tc.replace {
			t.Fatalf("%s version %s replacement incorrect", tc.base, tc.version)
		}
		if tc.replace && len(release.Parts) != 2 {
			t.Fatal("old parts mixed into new release")
		}
		if !tc.replace && release.ManifestSHA != current.ManifestSHA {
			t.Fatal("bundled release lost")
		}
		if len(Filter(entries, "fastfetch", "")) != len(Filter(original, "fastfetch", "")) || len(Filter(entries, "lockscreen", "")) != len(Filter(original, "lockscreen", "")) {
			t.Fatal("local-only categories lost")
		}
	}
}

func TestOfficialReceiptAliases(t *testing.T) {
	for _, id := range []string{storeorigin.ID, storeorigin.LegacyID} {
		root := t.TempDir()
		path := filepath.Join(root, "subshells", "example.json")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		body := `{"source":"` + id + `","id":"example","version":"1.0.0","category":"subshells"}`
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		receipts, problems := ReadReceipts(root)
		if len(problems) != 0 || len(receipts) != 1 || receipts[0].Source != "" {
			t.Fatalf("%s: %v %v", id, receipts, problems)
		}
	}
}

func TestLocalStoreArtwork(t *testing.T) {
	root := t.TempDir()
	e := Entry{Release: Release{Path: "subshells/example", StoreBase: "file://" + root}}
	rel := e.Release.Path + "/preview.webp"
	file := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("preview"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := e.ArtworkPath(rel); err != nil || got != file || e.ArtworkURL(rel) != "" {
		t.Fatalf("local preview = %q, %v", got, err)
	}
	if _, err := e.ArtworkPath("subshells/example/../../secret"); err == nil {
		t.Fatal("accepted preview outside the selected release")
	}
}

func TestRicesFromTheStore(t *testing.T) {
	registry, err := os.ReadFile("registry.json")
	if err != nil {
		t.Fatal(err)
	}
	rice := Release{ID: "moe", Name: "Moe", Version: "1.0.0", Path: "rices/moe", Manifest: "manifest.json", ManifestSHA: strings.Repeat("a", 64), Preview: "preview.webp"}
	answer, err := json.Marshal(map[string]any{"Base": storeorigin.Base, "Registry": json.RawMessage(registry), "Rices": []Release{rice}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "answer.json"), answer, 0600); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, "helper")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\ncat "+filepath.Join(dir, "answer.json")+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	t.Setenv("RYOSTORE_CONTENT_HELPER", helper)
	entries, err := Refresh(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rices := Filter(entries, "rice", "")
	if len(rices) != 1 || rices[0].ID() != "rices:moe" || rices[0].ProductCategory() != "rices" || !CanApply(rices[0]) ||
		rices[0].ArtworkURL(rices[0].Artwork()[0]) != storeorigin.Base+"/rices/moe/preview.webp" {
		t.Fatalf("%+v", rices)
	}
	if !(Receipt{Category: "rices", ID: "moe", Version: "1.0.0"}).Holds(rices[0]) {
		t.Fatal("its receipt is not recognised")
	}
}

func TestAnOlderStoreKeepsTheKnownLicence(t *testing.T) {
	raw := []byte(`{"subshells":[{"id":"iris","name":"Shima","version":"99.0.0","path":"subshells/iris","manifest":"manifest.json","manifestSha256":"` + strings.Repeat("a", 64) + `"}]}`)
	entries, err := mergeRegistry(raw, storeorigin.Base)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.ID() == "iris:" && (e.Release.Version != "99.0.0" || e.Release.License != "GPL-3.0-only") {
			t.Fatalf("version %q, licence %q", e.Release.Version, e.Release.License)
		}
	}
}

func TestOfficialCreditsRefreshWithoutReplacingThePayload(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	r := entries[0].Release
	oldSHA := r.ManifestSHA
	r.Author = "Updated author"
	r.Origin = "upstream"
	r.Upstream = "https://example.org/project"
	r.Description = "A port."
	r.ManifestSHA = strings.Repeat("a", 64)
	data, _ := json.Marshal(map[string]any{"subshells": []Release{r}})
	got, err := mergeRegistry(data, storeorigin.UnstableBase)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, e := range got {
		if e.Release.ID != r.ID {
			continue
		}
		seen++
		if e.Release.Author != r.Author || e.Release.Origin != r.Origin || e.Release.Upstream != r.Upstream || e.Release.Description != r.Description {
			t.Fatalf("stale credits for %s", e.ID())
		}
		if e.Release.StoreBase != "" || e.Release.ManifestSHA != oldSHA {
			t.Fatalf("replaced payload for %s", e.ID())
		}
	}
	if seen < 2 {
		t.Error("expected the release and its parts")
	}
}

// tracks.json pins a release to one commit. Its artwork, licence and install
// come from there, and an unstable-only release is marked for the warning.
// Releases kept from the packaged snapshot are never repointed.
func TestPinnedReleasesUseTheirCommit(t *testing.T) {
	extra := Release{ID: "example", Name: "New", Version: "1.0.0", Path: "subshells/example", Manifest: "manifest.json", ManifestSHA: strings.Repeat("b", 64), Preview: "preview.webp", Parts: map[string]Part{"dock/test": {Name: "Test dock"}}}
	rice := Release{ID: "look", Name: "Look", Version: "1.0.0", Path: "rices/look", Manifest: "manifest.json", ManifestSHA: strings.Repeat("c", 64)}
	data, err := json.Marshal(map[string]any{"schema": 1, "subshells": []Release{extra}})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := mergeRegistry(data, storeorigin.Base)
	if err != nil {
		t.Fatal(err)
	}
	rices, err := ParseRices([]Release{rice})
	if err != nil {
		t.Fatal(err)
	}
	rices[0].Release.StoreBase = storeorigin.Base
	entries = append(entries, rices...)
	pinned, _ := storeorigin.PinnedBase(strings.Repeat("2", 40))
	bundledID := ""
	for _, e := range entries {
		if e.Release.StoreBase == "" && e.ProductCategory() == "subshells" {
			bundledID = e.Release.ID
			break
		}
	}
	entries = applyPins(entries, storeorigin.Base, map[string]Pin{
		"subshells/example":      {Base: pinned, Unstable: true},
		"rices/look":             {Base: pinned},
		"subshells/" + bundledID: {Base: pinned, Unstable: true},
	})
	seen := 0
	for _, e := range entries {
		switch {
		case e.Release.ID == "example":
			seen++
			if e.Release.StoreBase != pinned || !e.Release.Unstable {
				t.Errorf("%s: base %q, unstable %v", e.ID(), e.Release.StoreBase, e.Release.Unstable)
			}
			if e.Part == "" && e.ArtworkURL(e.Artwork()[0]) != pinned+"/subshells/example/preview.webp" {
				t.Errorf("artwork from %s", e.ArtworkURL(e.Artwork()[0]))
			}
		case e.Category == "rice":
			seen++
			if e.Release.StoreBase != pinned || e.Release.Unstable {
				t.Errorf("rice: base %q, unstable %v", e.Release.StoreBase, e.Release.Unstable)
			}
		case e.Release.ID == bundledID && (e.Release.StoreBase != "" || e.Release.Unstable):
			t.Errorf("the packaged %s was repointed", bundledID)
		}
	}
	if seen != 3 {
		t.Fatalf("%d pinned entries", seen)
	}
	// a pin that is not an official commit is ignored
	fresh, _ := ParseRices([]Release{rice})
	fresh[0].Release.StoreBase = storeorigin.Base
	if got := applyPins(fresh, storeorigin.Base, map[string]Pin{"rices/look": {Base: "https://mirror.example/x", Unstable: true}}); got[0].Release.StoreBase != storeorigin.Base || got[0].Release.Unstable {
		t.Errorf("a mirror pin was taken: %+v", got[0].Release)
	}
}
