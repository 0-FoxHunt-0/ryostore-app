package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Only the subshell registry is published on main. Fastfetch and standalone
// lockscreens are installed exclusively from the version-matched local bundle.
func runStoreContent(ctx context.Context, out io.Writer, args []string) error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("store access disabled in preview")
	}
	if (args[0] == "store-registry" && len(args) != 1) || (args[0] == "install-store" && len(args) < 4) {
		return fmt.Errorf("expected store-registry or install-store <id> <version> <manifest hash> [part ...]")
	}
	cache := newCatalogCache()
	fallback := cache.fallback
	cache.fallback = ""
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
		return installRequestedProduct(ctx, cache, "subshells", entries, args[1:])
	}
	data, _, err := cache.Fetch(ctx, "subshells/registry.json", false)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		Base     string
		Registry json.RawMessage
	}{cache.base, data})
}
