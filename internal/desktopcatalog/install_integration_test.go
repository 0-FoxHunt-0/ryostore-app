package desktopcatalog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBundledInstallIntegration(t *testing.T) {
	helper := os.Getenv("RYOSTORE_TEST_HELPER")
	if helper == "" {
		t.Skip("set RYOSTORE_TEST_HELPER to the built content installer")
	}
	helper, err := filepath.Abs(helper)
	if err != nil {
		t.Fatal(err)
	}
	contentRoot := os.Getenv("RYOSTORE_TEST_CONTENT_ROOT")
	if contentRoot == "" {
		contentRoot = "../../content"
	}
	content, err := filepath.Abs(contentRoot)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := filepath.Abs("../../cmd/ryostore-content/testdata")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if strings.HasPrefix(key, "RYOKU_") || strings.HasPrefix(key, "RYOSTORE_") ||
			strings.HasPrefix(key, "RYOSTORE_APP_") || strings.HasPrefix(key, "DBUS_") ||
			strings.HasPrefix(key, "WAYLAND_") || key == "DISPLAY" ||
			key == "XDG_CURRENT_DESKTOP" || key == "XDG_SESSION_DESKTOP" {
			t.Setenv(key, "")
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", filepath.Join(home, "bin"))
	for _, kind := range []string{"DATA", "STATE", "CONFIG", "CACHE"} {
		t.Setenv("XDG_"+kind+"_HOME", filepath.Join(home, strings.ToLower(kind)))
	}
	runtime := filepath.Join(home, "runtime")
	if err := os.Mkdir(runtime, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("RYOSTORE_CONTENT_ROOT", content)
	t.Setenv("RYOSTORE_CONTENT_HELPER", helper)
	t.Setenv("RYOSTORE_SHIPPED_ROOT", fixture)
	config := filepath.Join(home, "config", "quickshell", "shell", "components.json")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(fixture, "components.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, data, 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	find := func(id, part string) Entry {
		t.Helper()
		for _, e := range entries {
			if e.Release.ID == id && e.Part == part {
				return e
			}
		}
		t.Fatalf("missing catalogue entry %s:%s", id, part)
		return Entry{}
	}
	install := func(e Entry) Receipt {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := Install(ctx, e); err != nil {
			t.Fatalf("install %s: %v", e.ID(), err)
		}
		receipts, problems := ReadReceipts(StoreStateRoot())
		if len(problems) != 0 {
			t.Fatal(problems)
		}
		for _, r := range receipts {
			if r.Source == "" && r.ID == e.Release.ID && r.Holds(e) && r.Version == e.Release.Version {
				return r
			}
		}
		t.Fatalf("no matching receipt for %s", e.ID())
		return Receipt{}
	}
	t.Setenv("RYOSTORE_REVAMPED_BASE", content)
	refreshed, err := Refresh(context.Background())
	if err != nil || len(refreshed) != len(entries) {
		t.Fatalf("matching store snapshot: %d entries, %v", len(refreshed), err)
	}
	bar := find("glasspane", "bar")
	launcher := find("glasspane", "launcher/glasspane-start")
	if r := install(bar); r.Holds(launcher) {
		t.Fatal("bar install claimed uninstalled launcher")
	}
	// Exercise the separate store installer with a matching mirror release.
	launcher.Release.StoreBase = content
	if r := install(launcher); !r.Holds(bar) {
		t.Fatal("adding launcher lost installed bar")
	}
	whole := find("orbit", "")
	if r := install(whole); r.Parts != nil || !r.Holds(find("orbit", "bar")) {
		t.Fatal("whole desktop install did not retain all parts")
	}
	lock := find("clockwork-tape", "")
	if lock.ProductCategory() != "lockscreens" {
		t.Fatal("standalone lockscreen has incorrect category")
	}
	receipt := install(lock)
	active := filepath.Join(home, "config", "qylock", "theme")
	if err := os.MkdirAll(filepath.Dir(active), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, []byte(lock.Release.ID+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Remove(context.Background(), lock, []Receipt{receipt}); err == nil {
		t.Fatal("removed active lockscreen")
	}
	if err := os.WriteFile(active, []byte("clockwork/orbital\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Remove(context.Background(), lock, []Receipt{receipt}); err != nil {
		t.Fatal(err)
	}
	receipts, problems := ReadReceipts(StoreStateRoot())
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	for _, r := range receipts {
		if r.Holds(lock) {
			t.Fatal("removed lockscreen still has receipt")
		}
	}

}
