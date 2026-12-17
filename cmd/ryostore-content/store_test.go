package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOfficialStoreAndOverrides(t *testing.T) {
	setTransactionXDG(t)
	for _, key := range []string{"RYOSTORE_BASE", "RYOSTORE_REVAMPED_BASE", "RYOKU_EXTRAS_BASE"} {
		t.Setenv(key, "")
	}
	const base = "https://raw.githubusercontent.com/Ryoku-dev/ryostore/main"
	const former = "https://raw.githubusercontent.com/ryoku-dev/ryostore-revamped/main"
	const old = "https://raw.githubusercontent.com/Ryoku-dev/ryostore/old"
	if c := newCache(); c.base != old {
		t.Fatalf("legacy base = %s, want %s", c.base, old)
	}
	for _, alias := range []string{"", former + "/", strings.ToLower(base), strings.TrimSuffix(former, "/main") + "/refs/heads/main"} {
		t.Setenv("RYOSTORE_REVAMPED_BASE", alias)
		if c := newCatalogCache(); c.base != base || c.dir != filepath.Join(newCache().dir, "v2") || c.fallback != "" {
			t.Fatalf("alias %q selected %q in %q with fallback %q", alias, c.base, c.dir, c.fallback)
		}
	}
	for _, url := range []string{base, former + "/", old} {
		if _, err := addSource(context.Background(), url, "Duplicate", time.Now()); err == nil || !strings.Contains(err.Error(), "official") {
			t.Fatalf("official URL %s was not blocked before probing: %v", url, err)
		}
	}
	for _, id := range []string{"ryostore", "ryostore-revamped"} {
		if userSourceFlag(id) || validUserSourceID(id) {
			t.Fatalf("official id %s treated as user source", id)
		}
	}
	if id, _ := officialItemSource(Item{Category: "subshells", ID: "test"}); id != "ryostore" {
		t.Fatalf("official catalogue item carries %q", id)
	}
	t.Setenv("RYOSTORE_REVAMPED_BASE", "")
	t.Setenv("RYOSTORE_BASE", "file:///tmp/classic/")
	if c := newCatalogCache(); c.base != base || newCache().base != "file:///tmp/classic" {
		t.Fatalf("classic override affected catalog: %s, %s", c.base, newCache().base)
	}
	mirror := "https://mirror.example/ryostore/main"
	writeShellTestFile(t, filepath.Join(configHome(), "ryoku", "ryostore-revamped-base"), mirror+"/\n", 0600)
	if c := newCatalogCache(); c.base != mirror || c.fallback != base {
		t.Fatalf("legacy mirror selected %s and %s", c.base, c.fallback)
	}
	for _, path := range []string{former + "/pinned", strings.TrimSuffix(former, "main") + "MAIN", "file:///tmp/custom/"} {
		t.Setenv("RYOSTORE_REVAMPED_BASE", path)
		if c := newCatalogCache(); c.base != strings.TrimRight(path, "/") || c.fallback != "" {
			t.Fatalf("explicit override selected %s and %s", c.base, c.fallback)
		}
	}
}

func TestLiveStoreTransaction(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	handler := http.FileServer(http.Dir(f.catalogue))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/subshells/") && r.URL.Path != "/rices/registry.json" {
			t.Errorf("request to unpublished path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	t.Setenv("RYOSTORE_REVAMPED_BASE", server.URL)
	var out bytes.Buffer
	if err := runStoreContent(context.Background(), &out, []string{"store-registry"}); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Base     string
		Registry struct{ Subshells []ProductEntry }
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil || reply.Base != server.URL || len(reply.Registry.Subshells) != 1 {
		t.Fatalf("registry = %s, error %v", out.String(), err)
	}
	request := []string{"install-store", entry.ID, entry.Version, entry.ManifestSHA256}
	stale := append([]string(nil), request...)
	stale[3] = strings.Repeat("0", 64)
	if err := runBundledContent(stale); err == nil {
		t.Fatal("accepted stale catalogue hash")
	}
	if err := runBundledContent(request); err != nil {
		t.Fatal(err)
	}
	r, err := readReceipt("subshells", entry.ID)
	if err != nil || r.Source != "" || r.Version != entry.Version {
		t.Fatalf("installed receipt = %+v, %v", r, err)
	}
	// Both past labels on the canonical path retain ownership on upgrade.
	for _, source := range []string{"ryostore-revamped", "ryostore"} {
		r.Source = source
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		writeShellTestFile(t, receiptPath("subshells", entry.ID), string(data), 0600)
		if got, err := readReceipt("subshells", entry.ID); err != nil || got.Source != "" {
			t.Fatalf("%s receipt was orphaned: %v", source, err)
		}
	}
	dst, _, err := sourceProductDestination("", "subshells", entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dst, "manual.txt")
	writeShellTestFile(t, file, "user data", 0600)
	if err := runBundledContent(request); err == nil || !strings.Contains(err.Error(), "differs from its receipt") {
		t.Fatalf("modified destination was not protected: %v", err)
	}
	if content, err := os.ReadFile(file); err != nil || string(content) != "user data" {
		t.Fatalf("modified file lost: %v", err)
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "1")
	if err := runBundledContent(request); err == nil || !strings.Contains(err.Error(), "preview") {
		t.Fatalf("preview accepted installation: %v", err)
	}
}

func TestStoreServesRices(t *testing.T) {
	setTransactionXDG(t)
	root := riceStore(t)
	writeShellTestFile(t, filepath.Join(root, "subshells", "registry.json"), `{"schema":1,"subshells":[]}`, 0o644)
	t.Setenv("RYOSTORE_REVAMPED_BASE", root)
	var out bytes.Buffer
	if err := runStoreContent(context.Background(), &out, []string{"store-registry"}); err != nil {
		t.Fatal(err)
	}
	var listed struct{ Rices []ProductEntry }
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil || len(listed.Rices) != 1 {
		t.Fatalf("%v: %s", err, out.Bytes())
	}
	rice := listed.Rices[0]
	install := []string{"install-rice", rice.ID, rice.Version, rice.ManifestSHA256}
	if err := runStoreContent(context.Background(), &out, install); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(configHome(), "ryoku", "rices", rice.ID, "rice.json")
	writeShellTestFile(t, mine, "edited", 0o644)
	if err := runStoreContent(context.Background(), &out, install); err == nil || !strings.Contains(err.Error(), "you changed") {
		t.Fatalf("replaced the reader's edits: %v", err)
	}
}
