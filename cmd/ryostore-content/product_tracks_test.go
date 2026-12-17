package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

const (
	stableCommit   = "1111111111111111111111111111111111111111"
	unstableCommit = "2222222222222222222222222222222222222222"
)

// trackRow is a tracks.json row: the registry entry plus fields this client
// does not know, at the top and inside metadata.
func trackRow(t *testing.T, commit string, entry ProductEntry) map[string]any {
	t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		t.Fatal(err)
	}
	row["track"] = "future field"
	row["metadata"] = map[string]any{"resourceTier": tierStandard, "futureKey": true,
		"resourceDelta": map[string]any{"pssMB": 1, "futureMB": 2}}
	return map[string]any{"commit": commit, "row": row, "reviewedBy": "someone"}
}

func tracksJSON(t *testing.T, schema int, subshells ...map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"schema": schema, "from": unstableCommit, "subshells": subshells, "rices": []any{}, "lockscreens": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Store apps already installed read registry.json with the strict loader. One
// unknown field must still reject the category there, which is why track data
// lives in tracks.json and the strict loader stays as it was.
func TestStrictRegistryStillRejectsUnknownFields(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		t.Fatal(err)
	}
	registry := func(body map[string]any) error {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		writeShellTestFile(t, filepath.Join(f.catalogue, "subshells", "registry.json"), string(raw), 0o644)
		_, _, err = loadProductRegistry(context.Background(), newSourceCache(f.catalogue, "", t.TempDir()), "subshells", true)
		return err
	}
	if err := registry(map[string]any{"schema": 1, "subshells": []any{row}}); err != nil {
		t.Fatalf("the plain registry: %v", err)
	}
	row["track"] = "unstable"
	if err := registry(map[string]any{"schema": 1, "subshells": []any{row}}); err == nil || !strings.Contains(err.Error(), "invalid subshells collection") {
		t.Fatalf("an unknown entry field: %v", err)
	}
	delete(row, "track")
	row["metadata"] = map[string]any{"resourceTier": tierStandard, "track": "unstable"}
	if err := registry(map[string]any{"schema": 1, "subshells": []any{row}}); err == nil || !strings.Contains(err.Error(), "invalid subshells collection") {
		t.Fatalf("an unknown metadata field: %v", err)
	}
	delete(row, "metadata")
	if err := registry(map[string]any{"schema": 1, "subshells": []any{row}, "tracks": []any{}}); err == nil || !strings.Contains(err.Error(), "invalid registry envelope") {
		t.Fatalf("an unknown top-level key: %v", err)
	}
	if err := registry(map[string]any{"schema": 2, "subshells": []any{row}}); err == nil || !strings.Contains(err.Error(), "unsupported schema") {
		t.Fatalf("schema 2 in registry.json: %v", err)
	}
}

func TestTracksIgnoreUnknownFieldsAndGateOnSchema(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	item := map[string]any{"id": "example", "stable": trackRow(t, stableCommit, entry), "unstable": nil, "since": "later"}
	if _, err := decodeTracks(tracksJSON(t, 3, item)); err == nil {
		t.Fatal("schema 3 accepted")
	}
	if _, err := decodeTracks([]byte(`{"subshells":[]}`)); err == nil {
		t.Fatal("a file without a schema accepted")
	}
	file, err := decodeTracks(tracksJSON(t, 2, item))
	if err != nil {
		t.Fatal(err)
	}
	selected := selectTracks(file.Subshells, "subshells", false)
	if len(selected) != 1 {
		t.Fatalf("selected %+v", selected)
	}
	got := selected[0].Entry
	if got.ID != entry.ID || got.ManifestSHA256 != entry.ManifestSHA256 || got.Metadata == nil ||
		got.Metadata.ResourceTier != tierStandard || got.Metadata.ResourceDelta == nil || got.Metadata.ResourceDelta.PSSMB != 1 {
		t.Fatalf("decoded %+v", got)
	}
	// the rebuilt registry is plain enough for the strict loader
	cache := newSourceCache(f.catalogue, "", t.TempDir())
	if _, err := applyTracks(cache, map[string][]trackedEntry{"subshells": selected}); err != nil {
		t.Fatal(err)
	}
	if entries, _, err := loadProductRegistry(context.Background(), cache, "subshells", true); err != nil || len(entries) != 1 {
		t.Fatalf("rebuilt registry: %v", err)
	}
}

// A stable machine installs the stable release and is offered an
// unstable-only item with a warning; an unstable machine installs the
// unstable release.
func TestTracksChooseTheReleaseForTheMachine(t *testing.T) {
	f := newShellFixture(t)
	both := f.addCatalogueItem("subshells", "both", testShellManifest(), defaultShellFiles(), nil)
	newer := both
	newer.Version, newer.ManifestSHA256 = "2.0.0", strings.Repeat("e", 64)
	fresh := f.addCatalogueItem("subshells", "fresh", testShellManifest(), defaultShellFiles(), nil)
	kept := f.addCatalogueItem("subshells", "kept", testShellManifest(), defaultShellFiles(), nil)
	file, err := decodeTracks(tracksJSON(t, 2,
		map[string]any{"id": "both", "stable": trackRow(t, stableCommit, both), "unstable": trackRow(t, unstableCommit, newer)},
		map[string]any{"id": "fresh", "stable": nil, "unstable": trackRow(t, unstableCommit, fresh)},
		map[string]any{"id": "kept", "stable": trackRow(t, stableCommit, kept), "unstable": nil},
		map[string]any{"id": "gone", "stable": nil, "unstable": nil},
	))
	if err != nil {
		t.Fatal(err)
	}
	stableBase, _ := storeorigin.PinnedBase(stableCommit)
	unstableBase, _ := storeorigin.PinnedBase(unstableCommit)
	type want struct {
		version, base string
		warn          bool
	}
	for _, tc := range []struct {
		unstable bool
		want     map[string]want
	}{
		{false, map[string]want{"both": {"1.0.0", stableBase, false}, "fresh": {"1.0.0", unstableBase, true}, "kept": {"1.0.0", stableBase, false}}},
		{true, map[string]want{"both": {"2.0.0", unstableBase, false}, "fresh": {"1.0.0", unstableBase, false}, "kept": {"1.0.0", stableBase, false}}},
	} {
		selected := selectTracks(file.Subshells, "subshells", tc.unstable)
		if len(selected) != len(tc.want) {
			t.Fatalf("unstable %v: %d selected", tc.unstable, len(selected))
		}
		for _, s := range selected {
			if w := tc.want[s.Entry.ID]; s.Entry.Version != w.version || s.Base != w.base || s.Unstable != w.warn {
				t.Errorf("unstable %v: %s is %s from %s, warn %v", tc.unstable, s.Entry.ID, s.Entry.Version, s.Base, s.Unstable)
			}
		}
	}
	// a bad item is dropped on its own and the good one beside it still counts
	for name, item := range map[string]any{
		"short commit": map[string]any{"id": "both", "stable": trackRow(t, stableCommit[:12], both)},
		"other id":     map[string]any{"id": "other", "stable": trackRow(t, stableCommit, both)},
		"not an item":  []any{"both"},
		"bad row":      map[string]any{"id": "both", "stable": map[string]any{"commit": stableCommit, "row": map[string]any{"id": 7}}},
	} {
		raw, err := json.Marshal(map[string]any{"schema": 2, "subshells": []any{item, map[string]any{"id": "kept", "stable": trackRow(t, stableCommit, kept)}}})
		if err != nil {
			t.Fatal(err)
		}
		file, err := decodeTracks(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if selected := selectTracks(file.Subshells, "subshells", false); len(selected) != 1 || selected[0].Entry.ID != "kept" {
			t.Errorf("%s: selected %+v", name, selected)
		}
	}
}

// rawGitHub answers raw.githubusercontent.com from a test server and keeps
// every URL asked for.
type rawGitHub struct {
	next   http.RoundTripper
	server *url.URL
	mu     sync.Mutex
	asked  []string
}

func (r *rawGitHub) RoundTrip(request *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.asked = append(r.asked, request.URL.String())
	r.mu.Unlock()
	if request.URL.Host != "raw.githubusercontent.com" {
		return r.next.RoundTrip(request)
	}
	moved := request.Clone(request.Context())
	moved.URL.Scheme, moved.URL.Host, moved.Host = r.server.Scheme, r.server.Host, ""
	return r.next.RoundTrip(moved)
}

// serveCatalogue serves the fixture catalogue at main and at the two pinned
// commits, and tracks (nil for none) as main's tracks.json.
func serveCatalogue(t *testing.T, f *shellFixture, tracks []byte) *rawGitHub {
	t.Helper()
	return serveCatalogueWith(t, f, func(w http.ResponseWriter, r *http.Request) {
		if tracks == nil {
			http.NotFound(w, r)
			return
		}
		w.Write(tracks)
	})
}

// serveCatalogueWith is serveCatalogue with main's tracks.json answered by
// tracks.
func serveCatalogueWith(t *testing.T, f *shellFixture, tracks http.HandlerFunc) *rawGitHub {
	t.Helper()
	files := http.FileServer(http.Dir(f.catalogue))
	return serveRawGitHub(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/Ryoku-dev/ryostore/")
		ref, rel, _ := strings.Cut(rest, "/")
		switch {
		case !ok:
			http.NotFound(w, r)
		case ref == "main" && rel == "tracks.json":
			tracks(w, r)
		case ref == "main" || ref == stableCommit || ref == unstableCommit:
			r.URL.Path = "/" + rel
			files.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
}

// serveRawGitHub sends raw.githubusercontent.com to handler and the official
// catalogue to the Store.
func serveRawGitHub(t *testing.T, handler http.Handler) *rawGitHub {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	raw := &rawGitHub{next: http.DefaultTransport, server: target}
	http.DefaultTransport = raw
	t.Cleanup(func() { http.DefaultTransport = raw.next })
	t.Setenv("RYOSTORE_REVAMPED_BASE", "")
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	return raw
}

type storeReply struct {
	Base     string
	Registry struct{ Subshells []ProductEntry }
	Rices    []ProductEntry
	Pins     map[string]storePin
}

func storeRegistry(t *testing.T) (storeReply, []byte) {
	t.Helper()
	var out bytes.Buffer
	if err := runStoreContent(context.Background(), &out, []string{"store-registry"}); err != nil {
		t.Fatal(err)
	}
	var reply storeReply
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("%v: %s", err, out.Bytes())
	}
	return reply, out.Bytes()
}

// The Store lists and installs an item from the commit tracks.json pins it to.
// Pinned files are fetched without cache busting, and registry.json is not read.
func TestStoreInstallsFromThePinnedCommit(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	raw := serveCatalogue(t, f, tracksJSON(t, 2, map[string]any{"id": "example", "stable": nil, "unstable": trackRow(t, unstableCommit, entry)}))
	reply, _ := storeRegistry(t)
	pinned, _ := storeorigin.PinnedBase(unstableCommit)
	if reply.Base != storeorigin.Base || len(reply.Registry.Subshells) != 1 || reply.Registry.Subshells[0].ID != entry.ID {
		t.Fatalf("listed %+v", reply)
	}
	if pin := reply.Pins["subshells/example"]; pin.Base != pinned || !pin.Unstable {
		t.Fatalf("pin %+v", pin)
	}
	request := []string{"install-store", entry.ID, entry.Version, entry.ManifestSHA256}
	if err := runBundledContent(request); err != nil {
		t.Fatal(err)
	}
	if r, err := readReceipt("subshells", entry.ID); err != nil || r.Version != entry.Version || r.Source != "" {
		t.Fatalf("receipt %+v, %v", r, err)
	}
	fromCommit := 0
	for _, asked := range raw.asked {
		switch {
		case strings.Contains(asked, "/"+unstableCommit+"/"):
			fromCommit++
			if strings.Contains(asked, "?") {
				t.Errorf("a pinned file was cache busted: %s", asked)
			}
		case strings.Contains(asked, "/main/tracks.json"):
			if !strings.Contains(asked, "?_=") {
				t.Errorf("tracks.json was not cache busted: %s", asked)
			}
		case strings.Contains(asked, "registry.json"):
			t.Errorf("read a branch registry: %s", asked)
		}
	}
	if fromCommit < 3 {
		t.Fatalf("%d requests went to the pinned commit: %v", fromCommit, raw.asked)
	}
}

// A network failure on tracks.json reuses the last copy main served, so the
// listing and the install after it still pin the same release. A 404 is a
// rollback: the copy is forgotten and a later failure reads registry.json.
func TestTracksSurviveANetworkFailureUntilA404(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	tracks := tracksJSON(t, 2, map[string]any{"id": "example", "stable": nil, "unstable": trackRow(t, unstableCommit, entry)})
	var mu sync.Mutex
	status := http.StatusOK
	answer := func(code int) {
		mu.Lock()
		status = code
		mu.Unlock()
	}
	serveCatalogueWith(t, f, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		code := status
		mu.Unlock()
		if code != http.StatusOK {
			http.Error(w, "no", code)
			return
		}
		w.Write(tracks)
	})
	var said bytes.Buffer
	tracksLog = &said
	t.Cleanup(func() { tracksLog = os.Stderr })
	pinned, _ := storeorigin.PinnedBase(unstableCommit)
	online, _ := storeRegistry(t)
	if online.Pins["subshells/example"].Base != pinned {
		t.Fatalf("online pins %+v", online.Pins)
	}
	answer(http.StatusServiceUnavailable)
	offline, out := storeRegistry(t)
	if offline.Pins["subshells/example"] != online.Pins["subshells/example"] || len(offline.Registry.Subshells) != 1 {
		t.Fatalf("offline listed %s", out)
	}
	if err := runBundledContent([]string{"install-store", entry.ID, entry.Version, entry.ManifestSHA256}); err != nil {
		t.Fatalf("offline install: %v", err)
	}
	if r, err := readReceipt("subshells", entry.ID); err != nil || r.Version != entry.Version {
		t.Fatalf("receipt %+v, %v", r, err)
	}
	answer(http.StatusNotFound)
	if reply, out := storeRegistry(t); bytes.Contains(out, []byte("Pins")) || len(reply.Registry.Subshells) != 1 {
		t.Fatalf("after a 404 listed %s", out)
	}
	if _, err := os.Stat(filepath.Join(catalogCacheDir(), "tracks.json")); !os.IsNotExist(err) {
		t.Fatalf("the copy outlived a 404: %v", err)
	}
	answer(http.StatusServiceUnavailable)
	if _, out := storeRegistry(t); bytes.Contains(out, []byte("Pins")) {
		t.Fatalf("a forgotten copy came back: %s", out)
	}
	if said.Len() == 0 {
		t.Error("the failure with no copy left was not reported")
	}
}

// Without a readable tracks.json, which is the case today, the Store reads
// registry.json from the branch exactly as before and reports no pins.
func TestStoreWithoutTracksReadsTheRegistry(t *testing.T) {
	for name, tracks := range map[string][]byte{"missing": nil, "newer schema": []byte(`{"schema":3,"subshells":[]}`), "broken": []byte(`{"schema":2,`)} {
		t.Run(name, func(t *testing.T) {
			f := newShellFixture(t)
			entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
			raw := serveCatalogue(t, f, tracks)
			var said bytes.Buffer
			tracksLog = &said
			t.Cleanup(func() { tracksLog = os.Stderr })
			reply, out := storeRegistry(t)
			if reply.Base != storeorigin.Base || len(reply.Registry.Subshells) != 1 || bytes.Contains(out, []byte("Pins")) {
				t.Fatalf("listed %s", out)
			}
			if (tracks == nil) != (said.Len() == 0) {
				t.Errorf("reported %q", said.String())
			}
			if err := runBundledContent([]string{"install-store", entry.ID, entry.Version, entry.ManifestSHA256}); err != nil {
				t.Fatal(err)
			}
			for _, asked := range raw.asked {
				if strings.Contains(asked, "/"+unstableCommit+"/") || strings.Contains(asked, "/"+stableCommit+"/") {
					t.Errorf("asked a commit without tracks.json: %s", asked)
				}
			}
		})
	}
}

// A custom catalogue, chosen by env or by the config file, never reads the
// official tracks.json.
func TestCustomCatalogueIgnoresTracks(t *testing.T) {
	for _, how := range []string{"env", "config file"} {
		t.Run(how, func(t *testing.T) {
			f := newShellFixture(t)
			entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
			raw := serveCatalogue(t, f, tracksJSON(t, 2, map[string]any{"id": "example", "stable": trackRow(t, stableCommit, entry)}))
			if how == "env" {
				t.Setenv("RYOSTORE_REVAMPED_BASE", f.catalogue)
			} else {
				writeShellTestFile(t, filepath.Join(configHome(), "ryoku", "ryostore-revamped-base"), f.catalogue+"\n", 0o644)
			}
			if reply, out := storeRegistry(t); reply.Base != f.catalogue || bytes.Contains(out, []byte("Pins")) {
				t.Fatalf("listed %s", out)
			}
			if len(raw.asked) != 0 {
				t.Fatalf("asked %v", raw.asked)
			}
		})
	}
}

// testdata/tracks is copied from the desktop's Store engine, with the
// expect.json both engines are held to: per machine track, each listed
// item's version, the commit it installs from, and whether it is flagged.
func TestTracksParityFixture(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("testdata", "tracks"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "expect.json"))
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		Version  string `json:"version"`
		Commit   string `json:"commit"`
		Unstable bool   `json:"unstable"`
	}
	var expect struct{ Stable, Unstable map[string]result }
	if err := json.Unmarshal(raw, &expect); err != nil {
		t.Fatal(err)
	}
	for track, want := range map[string]map[string]result{"stable": expect.Stable, "unstable": expect.Unstable} {
		t.Run(track, func(t *testing.T) {
			newShellFixture(t)
			serveRawGitHub(t, http.StripPrefix("/Ryoku-dev/ryostore", http.FileServer(http.Dir(root))))
			t.Setenv("RYOSTORE_REVAMPED_BASE", "")
			previous := onUnstable
			onUnstable = func() bool { return track == "unstable" }
			t.Cleanup(func() { onUnstable = previous })
			reply, out := storeRegistry(t)
			got := map[string]result{}
			for _, entry := range append(reply.Registry.Subshells, reply.Rices...) {
				pin, ok := reply.Pins[entry.Path]
				commit := path.Base(pin.Base)
				if base, _ := storeorigin.PinnedBase(commit); !ok || base != pin.Base {
					t.Fatalf("%s is not pinned: %s", entry.Path, out)
				}
				got[entry.Path] = result{Version: entry.Version, Commit: commit, Unstable: pin.Unstable}
			}
			if len(got) != len(want) {
				t.Fatalf("listed %v, want %v", got, want)
			}
			for key, w := range want {
				if got[key] != w {
					t.Errorf("%s: got %+v, want %+v", key, got[key], w)
				}
			}
		})
	}
}

// tracks.json holds two full rows per item, so it outgrows registry.json's
// 4 MiB cap long before the catalogue does. A bigger file must still pin.
func TestLargeTracksStillPin(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	var file map[string]any
	if err := json.Unmarshal(tracksJSON(t, 2, map[string]any{"id": "example", "stable": trackRow(t, stableCommit, entry)}), &file); err != nil {
		t.Fatal(err)
	}
	file["padding"] = strings.Repeat("x", maxBody+1)
	tracks, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	serveCatalogue(t, f, tracks)
	reply, _ := storeRegistry(t)
	if pinned, _ := storeorigin.PinnedBase(stableCommit); reply.Pins["subshells/example"].Base != pinned {
		t.Fatalf("pins %+v", reply.Pins)
	}
}
