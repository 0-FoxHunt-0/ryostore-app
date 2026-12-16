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

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// tracksFile is tracks.json on the catalogue's main branch. Unlike
// registry.json it may grow: unknown fields are ignored and only the schema
// decides whether this client can read it.
type tracksFile struct {
	Schema    int           `json:"schema"`
	Subshells []trackedItem `json:"subshells"`
	Rices     []trackedItem `json:"rices"`
}

type trackedItem struct {
	ID       string      `json:"id"`
	Stable   *trackedRow `json:"stable"`
	Unstable *trackedRow `json:"unstable"`
}

type trackedRow struct {
	Commit string     `json:"commit"`
	Row    looseEntry `json:"row"`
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

// selectTracks picks one release per item. An unstable machine takes the
// unstable release when there is one; a stable machine takes the stable one
// and is offered an unstable-only item flagged Unstable. Any bad row rejects
// the whole file, so the caller falls back to registry.json.
func selectTracks(items []trackedItem, category string, unstable bool) ([]trackedEntry, error) {
	selected := make([]trackedEntry, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		row, warn := item.Stable, false
		if row == nil || unstable && item.Unstable != nil {
			row, warn = item.Unstable, !unstable
		}
		if row == nil {
			continue
		}
		entry := row.Row.entry()
		base, ok := storeorigin.PinnedBase(row.Commit)
		if !ok || entry.ID != item.ID || seen[entry.ID] || entry.Path != path.Join(category, entry.ID) {
			return nil, fmt.Errorf("tracks.json: invalid %s/%s", category, item.ID)
		}
		if err := validateProductEntry(category, entry); err != nil {
			return nil, fmt.Errorf("tracks.json: %w", err)
		}
		seen[entry.ID] = true
		selected = append(selected, trackedEntry{Entry: entry, Base: base, Unstable: warn})
	}
	return selected, nil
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
func useOfficialTracks(ctx context.Context, cache *Cache) map[string]storePin {
	if catalogBaseOverride() != "" || configuredCatalogBase() != "" {
		return nil
	}
	var status *HTTPStatusError
	raw, err := getFromLimit(ctx, &http.Client{Timeout: cacheTimeout}, tracksBase, "tracks.json", tracksMaxBody)
	if errors.As(err, &status) && status.Status == http.StatusNotFound {
		return nil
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
	for category, items := range map[string][]trackedItem{"subshells": file.Subshells, "rices": file.Rices} {
		selected, err := selectTracks(items, category, onUnstable())
		if err != nil {
			return nil, err
		}
		tracked[category] = selected
	}
	return applyTracks(cache, tracked)
}
