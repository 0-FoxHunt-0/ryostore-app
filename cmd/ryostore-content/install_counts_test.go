package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

func countedItems(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(installcounts.LogPath())
	if err != nil {
		t.Fatal(err)
	}
	var log []struct{ Report struct{ Item string } }
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	var items []string
	for _, e := range log {
		items = append(items, e.Report.Item)
	}
	return items
}

func TestCountedStoreOrigins(t *testing.T) {
	t.Setenv("RYOSTORE_REVAMPED_BASE", "https://example.org/store")
	if !officialCountSource(storeorigin.Base, false) || !officialCountSource(storeorigin.UnstableBase, false) {
		t.Fatal("official catalogue excluded")
	}
	if officialCountSource(catalogBase(), false) || officialCountSource(storeorigin.OldBase, false) {
		t.Fatal("custom or legacy catalogue was counted")
	}
}

func TestBundledInstallCounts(t *testing.T) {
	root, err := filepath.Abs("../../content")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	var shell desktopcatalog.Release
	for _, e := range entries {
		if e.Release.ID == "orbit" && e.Part == "" {
			shell = e.Release
			break
		}
	}
	for _, tc := range []struct {
		name string
		part string
		want int
	}{
		{"whole", "", 1}, {"desktop", "desktop", 1}, {"component", "bar", 0},
		{"adopt", "", 0}, {"local-mirror", "", 0}, {"migration", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newShellFixture(t)
			t.Setenv("RYOSTORE_CONTENT_ROOT", root)
			t.Setenv("RYOSTORE_APP_PREVIEW", "")
			if err := installcounts.SetEnabled(true); err != nil {
				t.Fatal(err)
			}
			args := []string{"install", root, shell.ID, shell.Version, shell.ManifestSHA}
			if tc.part != "" {
				args = append(args, tc.part)
			}
			if tc.name == "adopt" {
				dest, _, err := productDestination("subshells", shell.ID)
				if err != nil {
					t.Fatal(err)
				}
				writeShellTestFile(t, filepath.Join(dest, "manifest.json"), "{}", 0600)
			}
			if tc.name == "migration" {
				writeLegacyInstall(t, shell.ID)
			}
			if tc.name == "local-mirror" {
				t.Setenv("RYOSTORE_REVAMPED_BASE", root)
				args = append([]string{"install-store"}, args[2:]...)
			}
			for range 2 {
				if err := runBundledContent(args); (err != nil) != (tc.name == "adopt") {
					t.Fatalf("install result %v", err)
				}
			}
			if got := countedItems(t); len(got) != tc.want || len(got) == 1 && got[0] != "subshells/orbit" {
				t.Fatalf("unexpected install counts: %v", got)
			}
		})
	}
}

func TestRecordInstallIsLocalAndOptIn(t *testing.T) {
	f := newShellFixture(t)
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	args := []string{"record-install", "subshells", "split"}
	if err := runBundledContent(args); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(installcounts.LogPath()); !os.IsNotExist(err) {
		t.Fatal("opted out but created a log")
	}
	if err := installcounts.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{args[:2], {"record-install", "plugins", "custom"}, {"record-install", "subshells", "../test"}, args} {
		if err := runBundledContent(bad); err == nil {
			t.Fatalf("accepted %v with no matching receipt", bad)
		}
	}
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	provider := newShellItemProvider("subshells", f.cache())
	if err := provider.InstallParts(t.Context(), "split", []string{partDesktop}); err != nil {
		t.Fatal(err)
	}
	if err := runBundledContent(args); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "1")
	if err := runBundledContent(args); err == nil {
		t.Fatal("preview allowed recording")
	}
	if got := countedItems(t); len(got) != 1 || got[0] != "subshells/split" {
		t.Fatalf("unexpected CLI bridge records: %v", got)
	}
}

func TestRecordInstallRequiresMatchingWholeInstall(t *testing.T) {
	for _, name := range []string{"component", "update", "removed", "modified", "wrong-source", "invalid"} {
		t.Run(name, func(t *testing.T) {
			f := newShellFixture(t)
			t.Setenv("RYOSTORE_APP_PREVIEW", "")
			if err := installcounts.SetEnabled(true); err != nil {
				t.Fatal(err)
			}
			f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
			provider := newShellItemProvider("subshells", f.cache())
			part := partDesktop
			if name == "component" {
				part = partBar
			}
			if err := provider.InstallParts(t.Context(), "split", []string{part}); err != nil {
				t.Fatal(err)
			}
			dest, _, err := productDestination("subshells", "split")
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "update":
				if err := provider.Install(t.Context(), "split"); err != nil {
					t.Fatal(err)
				}
			case "removed":
				if err := os.RemoveAll(dest); err != nil {
					t.Fatal(err)
				}
			case "modified":
				writeShellTestFile(t, filepath.Join(dest, shellBundleName), "broken", 0600)
			case "wrong-source":
				r, err := readReceipt("subshells", "split")
				if err != nil {
					t.Fatal(err)
				}
				r.Source = "another-store"
				raw, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				writeShellTestFile(t, receiptPath("subshells", "split"), string(raw), 0600)
			case "invalid":
				writeShellTestFile(t, receiptPath("subshells", "split"), "{}", 0600)
			}
			if err := runBundledContent([]string{"record-install", "subshells", "split"}); err == nil || len(countedItems(t)) != 0 {
				t.Fatal("recorded an ineligible receipt")
			}
		})
	}
}
