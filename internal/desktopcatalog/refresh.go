package desktopcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/contentfs"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// Refresh leaves the packaged snapshot ready for offline browsing if the
// helper cannot fetch and validate the official registries.
func Refresh(ctx context.Context) ([]Entry, error) {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return nil, fmt.Errorf("store access disabled in preview")
	}
	helper, err := contentHelperPath()
	if err != nil {
		return nil, err
	}
	raw, err := exec.CommandContext(ctx, helper, "store-registry").Output()
	if err != nil {
		return nil, err
	}
	var result struct {
		Base     string
		Registry json.RawMessage
		Rices    []Release
		Pins     map[string]Pin
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result.Base == "" {
		return nil, fmt.Errorf("missing catalogue source")
	}
	entries, err := mergeRegistry(result.Registry, result.Base)
	if err != nil {
		return nil, err
	}
	rices, err := ParseRices(result.Rices)
	if err != nil {
		return nil, err
	}
	for _, e := range rices {
		e.Release.StoreBase = result.Base
		entries = append(entries, e)
	}
	return applyPins(entries, result.Base, result.Pins), nil
}

// Pin is where tracks.json put one item: the commit its files and artwork
// come from, and whether only the unstable track has it.
type Pin struct {
	Base     string
	Unstable bool
}

// applyPins points each release taken from the catalogue at its pinned
// commit. Releases kept from the packaged snapshot stay as they are.
func applyPins(entries []Entry, base string, pins map[string]Pin) []Entry {
	for i := range entries {
		r := &entries[i].Release
		pin, ok := pins[entries[i].ProductCategory()+"/"+r.ID]
		if ok && r.StoreBase == base && storeorigin.IsPinnedURL(pin.Base) {
			r.StoreBase, r.Unstable = pin.Base, pin.Unstable
		}
	}
	return entries
}

func mergeRegistry(raw []byte, base string) ([]Entry, error) {
	remote, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	bundled, err := Load()
	if err != nil {
		return nil, err
	}
	// Replace whole releases as a unit. Mixing parts from different
	// manifests can leave an un-installable component in the picker.
	local := make(map[string]Release)
	for _, e := range bundled {
		if e.Category == "subshells" && e.Part == "" {
			local[e.Release.ID] = e.Release
		}
	}
	selected := make(map[string]bool)
	latest := make(map[string]Release)
	for _, e := range remote {
		if e.Part != "" {
			continue
		}
		r := e.Release
		old, exists := local[r.ID]
		latest[r.ID] = r
		// The app can ship a newer revision or curated fixes to the same
		// version. Keep those local payloads unless a mirror was selected.
		selected[r.ID] = !exists || (old.ManifestSHA != r.ManifestSHA &&
			(!storeorigin.IsOfficialURL(base) || storeorigin.Newer(r.Version, old.Version)))
	}
	entries := make([]Entry, 0, len(bundled)+len(remote))
	for _, e := range remote {
		if !selected[e.Release.ID] {
			continue
		}
		e.Release.StoreBase = base
		e.Release.ArtworkByPart = local[e.Release.ID].ArtworkByPart
		if e.Release.License == "" {
			e.Release.License = local[e.Release.ID].License
		}
		entries = append(entries, e)
	}
	for _, e := range bundled {
		if e.ProductCategory() == "subshells" {
			if selected[e.Release.ID] {
				continue
			}
			r := &e.Release
			if update, ok := latest[r.ID]; ok {
				if update.DownloadPaused {
					r.DownloadPaused = true
					r.DownloadPauseReason = update.DownloadPauseReason
				}
				// Credits can change without a payload update. Keep the local install and artwork.
				if storeorigin.IsOfficialURL(base) && update.Version == r.Version {
					r.Author, r.Origin, r.Upstream = update.Author, update.Origin, update.Upstream
					r.Description, r.Official = update.Description, update.Official
				}
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// ArtworkURL returns an external preview only for store-backed entries
// without a local curated gallery. A registry never supplies its own host.
func (e Entry) ArtworkURL(rel string) string {
	base := e.Release.StoreBase
	if e.Release.ArtworkByPart != nil || !validPath(rel) ||
		!strings.HasPrefix(rel, e.Release.Path+"/") ||
		(!strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://")) {
		return ""
	}
	return base + "/" + rel
}

// ArtworkPath keeps gallery assets in the package and resolves local mirror
// previews inside the selected catalogue's root.
func (e Entry) ArtworkPath(rel string) (string, error) {
	base := e.Release.StoreBase
	if base == "" || e.Release.ArtworkByPart != nil {
		return ArtworkPath(rel)
	}
	root := strings.TrimPrefix(base, "file://")
	if strings.Contains(root, "://") || !validPath(rel) || !strings.HasPrefix(rel, e.Release.Path+"/") {
		return "", fmt.Errorf("invalid store preview path")
	}
	return contentfs.Resolve(root, rel)
}
