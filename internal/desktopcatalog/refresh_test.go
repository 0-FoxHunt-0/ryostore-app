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
