package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// Standalone installs must verify existing files and never substitute an old
// catalogue snapshot for the release the reader selected.
var standaloneContent bool

func runBundledContent(args []string) error {
	if len(args) > 0 && args[0] == "telemetry" {
		return telemetry(args[1:])
	}
	if len(args) > 0 && args[0] == "record-install" {
		return recordInstallCount(args[1:])
	}
	previous := standaloneContent
	standaloneContent = true
	defer func() { standaloneContent = previous }()
	if len(args) > 0 && (args[0] == "store-registry" || args[0] == "install-store" || args[0] == "install-rice") {
		return runStoreContent(context.Background(), os.Stdout, args)
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: ryostore-content <verify|install|remove|install-fastfetch|remove-fastfetch|apply-fastfetch|install-lockscreen|remove-lockscreen|apply-part> <absolute content root> ...")
	}
	if !filepath.IsAbs(args[1]) || strings.Contains(args[1], "://") {
		return fmt.Errorf("content root must be a local absolute path")
	}
	root, err := filepath.EvalSymlinks(args[1])
	if err != nil {
		return err
	}
	cacheDir, err := os.MkdirTemp("", "ryostore-bundled-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cacheDir)
	cache := newSourceCache(root, "", cacheDir)
	ctx := context.Background()
	category := "subshells"
	if args[0] == "install-fastfetch" || args[0] == "remove-fastfetch" || args[0] == "apply-fastfetch" {
		category = "fastfetch"
	}
	if args[0] == "install-lockscreen" || args[0] == "remove-lockscreen" {
		category = "lockscreens"
	}
	entries, _, err := loadProductRegistry(ctx, cache, category, true)
	if err != nil {
		return err
	}
	if args[0] == "verify" {
		if len(args) != 2 {
			return fmt.Errorf("verify needs only content root")
		}
		files, parts := 0, 0
		for _, entry := range entries {
			m, err := loadProductManifest(ctx, cache, "subshells", entry)
			if err != nil {
				return err
			}
			for _, f := range m.Files {
				if _, err := fetchProductFile(ctx, cache, path.Join(entry.Path, f.Source), f.Size, f.SHA256); err != nil {
					return fmt.Errorf("%s: %w", entry.ID, err)
				}
				files++
			}
			parts += len(entry.Parts)
		}
		fmt.Printf("Verified %d releases, %d manifest files and %d listed parts\n", len(entries), files, parts)
		for _, category := range []string{"fastfetch", "lockscreens"} {
			if _, err := os.Stat(filepath.Join(root, category, "registry.json")); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return err
			}
			products, _, err := loadProductRegistry(ctx, cache, category, true)
			if err != nil {
				return err
			}
			for _, entry := range products {
				m, err := loadProductManifest(ctx, cache, category, entry)
				if err != nil {
					return err
				}
				for _, f := range m.Files {
					if _, err := fetchProductFile(ctx, cache, path.Join(entry.Path, f.Source), f.Size, f.SHA256); err != nil {
						return fmt.Errorf("%s/%s: %w", category, entry.ID, err)
					}
				}
			}
			fmt.Printf("Verified %d %s entries\n", len(products), category)
		}
		return nil
	}
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("installation disabled in preview")
	}
	switch args[0] {
	case "apply-fastfetch":
		if len(args) != 3 {
			return fmt.Errorf("apply-fastfetch needs <content root> <id>")
		}
		return applyFastfetchStyle(args[2])
	case "remove-lockscreen":
		if len(args) != 3 || !productIDPattern.MatchString(args[2]) {
			return fmt.Errorf("remove-lockscreen needs <content root> <id>")
		}
		active, err := os.ReadFile(filepath.Join(configHome(), "qylock", "theme"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if strings.TrimSpace(string(active)) == args[2] || strings.HasPrefix(strings.TrimSpace(string(active)), args[2]+"/") {
			return fmt.Errorf("Switch to another lockscreen in Ryoku Settings before removing this one")
		}
		return newLockProvider(cache).Remove(ctx, args[2])
	case "remove-fastfetch":
		if len(args) != 3 || !productIDPattern.MatchString(args[2]) {
			return fmt.Errorf("remove-fastfetch needs <content root> <id>")
		}
		return removeProduct(ctx, "fastfetch", args[2])
	case "remove":
		if len(args) < 3 || !productIDPattern.MatchString(args[2]) {
			return fmt.Errorf("remove needs <content root> <id> [part ...]")
		}
		for _, key := range args[3:] {
			if !validPartKeyShape(key) || key == partCore {
				return fmt.Errorf("unknown part %q", key)
			}
		}
		return newShellItemProvider("subshells", cache).RemoveParts(ctx, args[2], args[3:])
	case "apply-part":
		if len(args) != 4 {
			return fmt.Errorf("apply-part needs <content root> <kind> <id>")
		}
		return applyBundledPartSelection(args[2], args[3])
	}
	if (args[0] != "install" && args[0] != "install-fastfetch" && args[0] != "install-lockscreen") || len(args) < 5 {
		return fmt.Errorf("invalid installation request")
	}
	return countRequestedInstall(ctx, cache, category, entries, args[2:], true)
}

func installRequestedProduct(ctx context.Context, cache *Cache, category string, entries []ProductEntry, request []string) error {
	// the store can close or crash while this writes its progress to it
	signal.Ignore(syscall.SIGPIPE)
	ctx = withProgress(ctx, newProgressReporter(os.Stderr))
	id, version, hash := request[0], request[1], request[2]
	entry, err := findProductEntry(entries, id)
	if err != nil {
		return err
	}
	if entry.Version != version || entry.ManifestSHA256 != hash {
		return fmt.Errorf("the catalogue changed during installation. Refresh Ryostore and try again")
	}
	if category != "subshells" {
		if len(request) != 3 {
			return fmt.Errorf("%s entries have no parts", category)
		}
		if category == "lockscreens" && id == "clockwork-tape" {
			if err := adoptLegacyTape(); err != nil {
				return err
			}
		}
		return installProduct(ctx, cache, category, entry)
	}
	// A caller selects actual registry parts, never a path or a shell command.
	for _, key := range request[3:] {
		if _, ok := entry.Parts[key]; !ok || key == partCore {
			return fmt.Errorf("unknown part %q", key)
		}
	}
	if err := newShellItemProvider("subshells", cache).InstallParts(ctx, id, request[3:]); err != nil {
		return err
	}
	reportProgressNow(ctx, "apply", 1, 1)
	return nil
}

func applyBundledPartSelection(kindID, value string) error {
	if !productIDPattern.MatchString(value) {
		return fmt.Errorf("invalid component id %q", value)
	}
	kinds, err := loadComponentKinds()
	if err != nil {
		return err
	}
	kind, ok := componentKindsByID(kinds)[kindID]
	if !ok {
		return fmt.Errorf("unknown component kind %q", kindID)
	}
	setting, selectable := kind.selection()
	if !selectable {
		return fmt.Errorf("%s cannot be selected directly", kindID)
	}
	return mutateConfigState(setting.path(), func(state map[string]any) bool {
		if setting.object != "" {
			section, _ := state[setting.object].(map[string]any)
			if section == nil {
				section = map[string]any{}
				state[setting.object] = section
			}
			if section[setting.key] == value {
				return false
			}
			section[setting.key] = value
			return true
		}
		if state[setting.key] == value {
			return false
		}
		state[setting.key] = value
		return true
	})
}
