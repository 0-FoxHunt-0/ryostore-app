package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Subshells and rices come from the Store. Fastfetch and standalone
// lockscreens are installed exclusively from the version-matched local bundle.
func runStoreContent(ctx context.Context, out io.Writer, args []string) error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("store access disabled in preview")
	}
	if (args[0] == "store-registry" && len(args) != 1) || (args[0] == "install-store" && len(args) < 4) || (args[0] == "install-rice" && len(args) != 4) {
		return fmt.Errorf("expected store-registry, install-store <id> <version> <manifest hash> [part ...] or install-rice <id> <version> <manifest hash>")
	}
	cache := newCatalogCache()
	fallback := cache.fallback
	cache.fallback = ""
	// Listing and installing resolve the same pins; the version and manifest
	// hash the Store passes prove the files are the ones it showed.
	pins := useOfficialTracks(ctx, cache)
	entries, _, err := loadProductRegistry(ctx, cache, "subshells", true)
	if err != nil && fallback != "" {
		// Keep the registry, manifests and payloads on one source throughout
		// the request when a persistent override is no longer reachable.
		cache = newSourceCache(fallback, "", catalogCacheRoot())
		entries, _, err = loadProductRegistry(ctx, cache, "subshells", true)
	}
	if err != nil {
		return err
	}
	if args[0] == "install-store" {
		return countRequestedInstall(ctx, cache, "subshells", entries, args[1:], false)
	}
	rices, _, err := loadProductRegistry(ctx, cache, "rices", true)
	if err != nil && !productRegistryAbsent(err) {
		return err
	}
	if args[0] == "install-rice" {
		if err := keepOwnRice(args[1]); err != nil {
			return err
		}
		return countRequestedInstall(ctx, cache, "rices", rices, args[1:], false)
	}
	data, _, err := cache.Fetch(ctx, "subshells/registry.json", false)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		Base     string
		Registry json.RawMessage
		Rices    []ProductEntry
		Pins     map[string]storePin `json:",omitempty"`
	}{cache.base, data, rices, pins})
}
