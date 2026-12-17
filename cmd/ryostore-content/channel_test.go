package main

import (
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// the machine running the tests may follow any channel
func init() { onUnstable = func() bool { return false } }

func TestUnstableMachinesReadTheUnstableStore(t *testing.T) {
	setTransactionXDG(t)
	t.Setenv("RYOSTORE_REVAMPED_BASE", "")
	onUnstable = func() bool { return true }
	defer func() { onUnstable = func() bool { return false } }()
	if store := newCatalogCache(); store.base != storeorigin.UnstableBase || store.fallback != defaultCatalogBase {
		t.Errorf("base %q, fallback %q", store.base, store.fallback)
	}
	if !storeorigin.IsOfficialURL(storeorigin.UnstableBase) {
		t.Error("the unstable branch is not official")
	}
}
