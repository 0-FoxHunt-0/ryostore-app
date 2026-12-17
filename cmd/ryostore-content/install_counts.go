package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

type installCountKey struct{ category, id string }

// The desktop CLI uses the same local log and consent check as the app.
func recordInstallCount(args []string) error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("recording disabled in preview")
	}
	if len(args) != 2 || !productIDPattern.MatchString(args[1]) {
		return fmt.Errorf("expected record-install <category> <id>")
	}
	category, id := args[0], args[1]
	switch category {
	case "subshells", "rices", "fastfetch", "lockscreens":
	default:
		return fmt.Errorf("unsupported install category")
	}
	if !installcounts.Enabled() {
		return nil
	}

	// Treat the CLI arguments as hints. The last committed operation, its
	// official receipt and the payload on disk must all describe this install.
	receipt, err := readReceipt(category, id)
	if err != nil || receipt.Parts != nil || len(receipt.Files) == 0 {
		return fmt.Errorf("no matching whole-item receipt")
	}
	current, err := readStoreRevision()
	if err != nil || !storeRevisionChangeMatches(current, StoreRevision{Category: category, ID: id, Version: receipt.Version, Operation: "install"}) {
		return fmt.Errorf("no matching new installation")
	}
	dst, relative, err := productDestination(category, id)
	if err != nil {
		return err
	}
	if err := rejectSymlinkPath(productDestinationRoot(category), relative); err != nil {
		return err
	}
	if category == "subshells" {
		// The transaction already verified the archive's members. Checking
		// its digest avoids unpacking a large shell again in the CLI.
		file, ok := shellBundleReceiptFile(receipt)
		if !ok {
			return fmt.Errorf("missing shell bundle")
		}
		if err := verifyReceiptFile(filepath.Join(dst, shellBundleName), file); err != nil {
			return err
		}
	} else if err := verifyInstalledReceipt(dst, receipt); err != nil {
		return err
	}
	installcounts.Record(category, id)
	return nil
}

// A local mirror can look just like a bundle. Only the install command
// using the app's version-matched content root is a bundled request.
func officialCountSource(base string, bundled bool) bool {
	if !bundled {
		return base == storeorigin.Base || base == storeorigin.UnstableBase
	}
	root, err := desktopcatalog.ContentRoot()
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(root)
	return err == nil && resolved == base
}

func countRequestedInstall(ctx context.Context, cache *Cache, category string, entries []ProductEntry, request []string, bundled bool) error {
	var fresh bool
	if installcounts.Enabled() && cache.source == "" && officialCountSource(cache.base, bundled) {
		ctx = context.WithValue(ctx, installCountKey{category, request[0]}, &fresh)
	}
	err := installRequestedProduct(ctx, cache, category, entries, request)
	if err == nil && fresh {
		installcounts.Record(category, request[0])
	}
	return err
}
