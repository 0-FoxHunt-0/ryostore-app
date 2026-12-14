package catalog

import (
	"fmt"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"runtime"
	"testing"
)

func TestHostBrowseCountsAndCategories(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	c.Merge([]model.Application{{ID: "native:fedora-only", Name: "Fedora only", Categories: []string{"FedoraOnly"}, Variants: map[model.Distro][]model.Variant{model.DistroFedora: {{Kind: model.ProviderDNF, Package: "fedora-only"}}}}})
	providers := []model.ProviderKind{model.ProviderNixProfile, model.ProviderFlatpak, model.ProviderAppImage}
	result := c.BrowseFor(model.DistroNixOS, "", "All", providers, false)
	total, counts := c.ProviderCountsFor(model.DistroNixOS, providers)
	if result.Count != total {
		t.Fatalf("browse=%d counts=%d", result.Count, total)
	}
	if counts[model.ProviderDNF] != 0 {
		t.Fatal("DNF counted on NixOS")
	}
	for _, app := range result.Apps {
		if !app.Supports(model.DistroNixOS) {
			t.Fatalf("foreign app %s", app.ID)
		}
	}
	for _, category := range result.Categories {
		if category == "FedoraOnly" {
			t.Fatal("foreign category leaked")
		}
	}
	if got := c.BrowseFor(model.DistroNixOS, "", "All", []model.ProviderKind{"unavailable"}, false); got.Count != 0 {
		t.Fatal("empty capabilities exposed the catalogue")
	}
}

func TestCuratedLandingKeepsFullSearch(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	before := c.BrowseFor(model.DistroNixOS, "", "All", nil, true).Count
	var apps []model.Application
	for i := 0; i < 3000; i++ {
		apps = append(apps, model.Application{ID: fmt.Sprintf("nixpkgs:example-%d", i), Name: fmt.Sprintf("Example %d", i), Variants: map[model.Distro][]model.Variant{model.DistroNixOS: {{Kind: model.ProviderNixProfile, Package: fmt.Sprintf("example-%d", i)}}}})
	}
	c.Merge(apps)
	if got := c.BrowseFor(model.DistroNixOS, "", "All", nil, true).Count; got != before {
		t.Fatalf("curation grew %d -> %d", before, got)
	}
	result := c.BrowseFor(model.DistroNixOS, "Example", "All", nil, false)
	if result.Count != 3000 || len(result.Apps) != searchResultLimit {
		t.Fatalf("search count=%d rendered=%d", result.Count, len(result.Apps))
	}
}

func TestOfficialEntriesUseHyperionWithoutPackagingEnvironment(t *testing.T) {
	t.Setenv("RYOSTORE_APP_EDITION", "default")
	t.Setenv("RYOSTORE_APP_APPS_FLAKE", "")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range RyokuApplications() {
		if app.Ecosystem == nil || app.Ecosystem.Reason == "" || app.Homepage == "" {
			t.Fatalf("incomplete metadata %s", app.ID)
		}
		if app.Ecosystem.Status == "Available" && len(app.Variants) != len(model.SupportedDistros()) {
			t.Fatalf("missing native host support: %s", app.ID)
		}
		if _, ok := c.App(app.ID); !ok {
			t.Fatalf("missing detail page %s", app.ID)
		}
	}
}

func BenchmarkHostBrowse(b *testing.B) {
	c, _ := Load()
	for i := 0; i < b.N; i++ {
		c.BrowseFor(model.DistroNixOS, "", "All", []model.ProviderKind{model.ProviderNixProfile}, true)
	}
}

func TestNameCollisionCannotEnableOfficialInstallation(t *testing.T) {
	setReleaseFile(t, "/nonexistent")
	t.Setenv("RYOSTORE_APP_EDITION", "default")
	t.Setenv("RYOSTORE_APP_APPS_FLAKE", "")
	c, _ := Load()
	c.Merge([]model.Application{{ID: "nixpkgs:untrusted-ryotunes", Name: "Ryotunes", Variants: map[model.Distro][]model.Variant{model.DistroNixOS: {{Kind: model.ProviderNixProfile, Package: "untrusted-ryotunes"}}}}})
	app, _ := c.App("ryoku:ryotunes")
	for _, variants := range app.Variants {
		for _, v := range variants {
			if v.FlakeRef != HyperionAppsFlake || v.Package != "ryotunes" {
				t.Fatal("name collision changed the official provider")
			}
		}
	}
}

// On a Ryoku desktop the music player comes from Ryoku's repository, not from a
// Nix install most machines lack.
func TestRyokuDesktopPrefersItsOwnRepository(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("packages are x86_64 Linux")
	}
	setReleaseFile(t, t.TempDir())
	want := map[model.Distro]model.ProviderKind{
		model.DistroArch: model.ProviderPacman, model.DistroCachyOS: model.ProviderPacman,
		model.DistroFedora: model.ProviderDNF, model.DistroVoid: model.ProviderXBPS,
		model.DistroNixOS: model.ProviderNixProfile,
	}
	for _, app := range RyokuApplications() {
		if app.ID != "ryoku:ryotunes" && app.ID != "ryoku:ryoport" {
			continue
		}
		if err := validateApp(app); err != nil {
			t.Fatal(err)
		}
		for distro, kind := range want {
			if got := app.Variants[distro][app.RecommendedVariant(distro)].Kind; got != kind {
				t.Errorf("%s on %s comes from %s, want %s", app.ID, distro, got, kind)
			}
		}
	}
}

func setReleaseFile(t *testing.T, path string) {
	old := releaseFile
	releaseFile = path
	t.Cleanup(func() { releaseFile = old })
}

func TestEveryEditionUsesOnlyHyperionPackages(t *testing.T) {
	setReleaseFile(t, "/nonexistent")
	for _, edition := range []string{"", "default", "hyperion"} {
		t.Run(edition, func(t *testing.T) {
			t.Setenv("RYOSTORE_APP_EDITION", edition)
			t.Setenv("RYOSTORE_APP_APPS_FLAKE", "github:example/legacy")
			expected := map[string]bool{
				"ryoku:ryotunes": true, "ryoku:ryomanager": true, "ryoku:ryoport": true,
				"ryoku:waifu2x-ncnn-vulkan": true, "ryoku:qmk-hid": true,
				"ryoku:ryostore": true, "ryoku:ryoku-settings": true, "ryoku:ryoku-hub": true,
			}
			items := RyokuApplications()
			if len(items) != len(expected) {
				t.Fatalf("unexpected count %d", len(items))
			}
			for _, item := range items {
				if err := validateApp(item); err != nil {
					t.Fatal(err)
				}
				if !expected[item.ID] {
					t.Fatalf("unexpected or retired app %s", item.ID)
				}
				delete(expected, item.ID)
				if item.Ecosystem.Status == "Installed" || item.Ecosystem.Status == "Bundled" {
					if len(item.Variants) != 0 {
						t.Fatal("bundled application offered redundant installation")
					}
					continue
				}
				if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
					if len(item.Variants) != 0 {
						t.Fatal("unsupported architecture offered an installation")
					}
					continue
				}
				for _, d := range model.SupportedDistros() {
					variants := item.Variants[d]
					if len(variants) != 1 || variants[0].Kind != model.ProviderNixProfile ||
						variants[0].FlakeRef != HyperionAppsFlake || variants[0].Channel != "hyperion" || !variants[0].Official {
						t.Fatalf("invalid Hyperion source on %s: %v", d, variants)
					}
				}
			}
		})
	}
}
