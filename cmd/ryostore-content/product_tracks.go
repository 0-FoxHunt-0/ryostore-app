package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// tracksFile is tracks.json on the catalogue's main branch. Unlike
// registry.json it may grow: unknown fields are ignored and only the schema
// decides whether this client can read it.
// Items and rows stay raw until picked, so one bad item, or a bad row this
// machine does not install, cannot reject the rest of the file.
type tracksFile struct {
	Schema    int               `json:"schema"`
	Subshells []json.RawMessage `json:"subshells"`
	Rices     []json.RawMessage `json:"rices"`
}

type trackedItem struct {
	ID       string      `json:"id"`
	Stable   *trackedRow `json:"stable"`
	Unstable *trackedRow `json:"unstable"`
}

type trackedRow struct {
	Commit string          `json:"commit"`
	Row    json.RawMessage `json:"row"`
}

// looseEntry decodes a registry row without the strict field checks, which
// stay on registry.json for the Store apps already installed.
type (
	plainEntry    ProductEntry
	plainMetadata ProductMetadata
	plainDelta    ResourceDelta
	looseEntry    struct {
		plainEntry
		Metadata *looseMetadata `json:"metadata,omitempty"`
	}
	looseMetadata struct {
		plainMetadata
		ResourceDelta *plainDelta `json:"resourceDelta,omitempty"`
	}
)

func (l looseEntry) entry() ProductEntry {
	entry := ProductEntry(l.plainEntry)
	entry.Metadata = nil
	if l.Metadata != nil {
		metadata := ProductMetadata(l.Metadata.plainMetadata)
		metadata.ResourceDelta = nil
		if l.Metadata.ResourceDelta != nil {
			delta := ResourceDelta(*l.Metadata.ResourceDelta)
			metadata.ResourceDelta = &delta
		}
		entry.Metadata = &metadata
	}
	return entry
}

// trackedEntry is the release this machine is offered and the commit its
// files come from. Unstable marks a release only the unstable track has,
// offered to a stable machine: the Store asks before installing it.
type trackedEntry struct {
	Entry    ProductEntry
	Base     string
	Unstable bool
}

// storePin tells the Store app where an item's files and artwork live.
type storePin struct {
	Base     string
	Unstable bool `json:",omitempty"`
}

func decodeTracks(raw []byte) (tracksFile, error) {
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(raw, &head); err != nil || head.Schema != 2 {
		return tracksFile{}, fmt.Errorf("tracks.json: unsupported schema")
	}
	var file tracksFile
	if err := decodeOneJSON(raw, &file); err != nil {
		return tracksFile{}, fmt.Errorf("tracks.json: %w", err)
	}
	return file, nil
}

// selectTracks picks one release per item, by the rules the desktop's Store
// engine shares (testdata/tracks/expect.json). A bad item is dropped on its
// own, and the first valid item with an id wins over later duplicates.
func selectTracks(items []json.RawMessage, category string, unstable bool) []trackedEntry {
	selected := make([]trackedEntry, 0, len(items))
	seen := map[string]bool{}
	for _, raw := range items {
		t, err := selectTrack(raw, category, unstable)
		if err != nil || seen[t.Entry.ID] {
			continue
		}
		seen[t.Entry.ID] = true
		selected = append(selected, t)
	}
	return selected
}

// selectTrack picks the release this machine installs. An unstable machine
// takes the unstable release when there is one; a stable machine takes the
// stable one and is offered an unstable-only item flagged Unstable. Only that
// row is checked, so a broken stable row never offers the unstable one.
func selectTrack(raw json.RawMessage, category string, unstable bool) (trackedEntry, error) {
	var item trackedItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return trackedEntry{}, err
	}
	row, warn := item.Stable, false
	if row == nil || unstable && item.Unstable != nil {
		row, warn = item.Unstable, !unstable
	}
	invalid := fmt.Errorf("tracks.json: invalid %s/%s", category, item.ID)
	if row == nil {
		return trackedEntry{}, invalid
	}
	var loose looseEntry
	if err := json.Unmarshal(row.Row, &loose); err != nil {
		return trackedEntry{}, invalid
	}
	entry := loose.entry()
	base, ok := storeorigin.PinnedBase(row.Commit)
	if !ok || entry.ID != item.ID || entry.Path != path.Join(category, entry.ID) {
		return trackedEntry{}, invalid
	}
	if err := validateProductEntry(category, entry); err != nil {
		return trackedEntry{}, err
	}
	return trackedEntry{Entry: entry, Base: base, Unstable: warn}, nil
}

// applyTracks rebuilds each category's registry.json from the selected rows
// and pins every item's files to its commit, so listing and installing read
// one view through the same cache.
func applyTracks(cache *Cache, tracked map[string][]trackedEntry) (map[string]storePin, error) {
	registries := map[string][]byte{}
	pins := map[string]string{}
	shown := map[string]storePin{}
	for category, selected := range tracked {
		entries := make([]ProductEntry, 0, len(selected))
		for _, t := range selected {
			entries = append(entries, t.Entry)
			pins[t.Entry.Path] = t.Base
			shown[t.Entry.Path] = storePin{Base: t.Base, Unstable: t.Unstable}
		}
		raw, err := json.Marshal(map[string]any{"schema": 1, category: entries})
		if err != nil {
			return nil, err
		}
		registries[category+"/registry.json"] = raw
	}
	cache.registries, cache.pins = registries, pins
	return shown, nil
}

// tracksBase is where tracks.json lives; a variable so tests serve it.
var tracksBase = storeorigin.Base

// tracksMaxBody is larger than maxBody because tracks.json carries two full
// rows per item. tracksLog is where an ignored tracks.json is reported, so a
// fallback to registry.json is never silent.
const tracksMaxBody = 32 << 20

var tracksLog io.Writer = os.Stderr

// useOfficialTracks switches the cache to main's tracks.json. It changes
// nothing, and returns nil, when a custom catalogue is chosen or tracks.json
// is missing or unreadable: the registries are then read exactly as before.
// Like the desktop's Store, a network failure reuses the last copy main
// served, so a listing and the install after it pin the same release, and a
// 404 forgets that copy because taking the file off main is a rollback.
func useOfficialTracks(ctx context.Context, cache *Cache) map[string]storePin {
	if catalogBaseOverride() != "" || configuredCatalogBase() != "" {
		return nil
	}
	var status *HTTPStatusError
	last := filepath.Join(cache.dir, "tracks.json")
	raw, err := getFromLimit(ctx, &http.Client{Timeout: cacheTimeout}, tracksBase, "tracks.json", tracksMaxBody)
	switch {
	case err == nil:
		cache.writeDisk("tracks.json", raw)
	case errors.As(err, &status) && status.Status == http.StatusNotFound:
		_ = os.Remove(last)
		return nil
	default:
		if kept, kerr := os.ReadFile(last); kerr == nil {
			raw, err = kept, nil
		}
	}
	shown, err := readTracks(cache, raw, err)
	if err != nil {
		fmt.Fprintln(tracksLog, "ryostore: catalogue tracks.json ignored:", err)
		return nil
	}
	return shown
}

func readTracks(cache *Cache, raw []byte, err error) (map[string]storePin, error) {
	if err != nil {
		return nil, err
	}
	file, err := decodeTracks(raw)
	if err != nil {
		return nil, err
	}
	tracked := map[string][]trackedEntry{}
	for category, items := range map[string][]json.RawMessage{"subshells": file.Subshells, "rices": file.Rices} {
		tracked[category] = selectTracks(items, category, onUnstable())
	}
	return applyTracks(cache, tracked)
}
