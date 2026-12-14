package catalog

import (
	"os"
	"runtime"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// releaseFile is written by the Ryoku desktop package, so a machine that has it
// also has Ryoku's signed package repository.
var releaseFile = "/etc/ryoku-release"

// ryokuRepoVariant is the app's own package from Ryoku's repository. It updates
// with the desktop and needs no Nix.
func ryokuRepoVariant(id string, distro model.Distro) (model.Variant, bool) {
	if id != "ryotunes" && id != "ryoport" {
		return model.Variant{}, false
	}
	v := model.Variant{Package: id, Label: "Ryoku repository", Channel: "ryoku", Official: true, Recommended: true}
	switch distro {
	case model.DistroArch, model.DistroCachyOS:
		v.Kind = model.ProviderPacman
	case model.DistroFedora:
		v.Kind = model.ProviderDNF
	case model.DistroVoid:
		v.Kind = model.ProviderXBPS
	default:
		return model.Variant{}, false
	}
	return v, true
}

const HyperionAppsFlake = "github:Ryoku-dev/Ryoku-on-NixOS/feature/hyperion-v2-nixos"

func RyokuApplications() []model.Application {
	ref := HyperionAppsFlake
	_, err := os.Stat(releaseFile)
	onRyoku := err == nil
	entries := []struct{ id, name, summary, description string }{
		{"ryotunes", "Ryotunes", "Your music, at home in Ryoku.", "Ryotunes 2.0 is Hyperion's native Go and Gio music player, with local and streaming libraries and the Lithic interface."},
		{"ryomanager", "RyoManager", "See what your system is doing.", "Monitor processes and system resources."},
		{"ryoport", "Ryoport", "Your virtual machines and remote hosts, together.", "Hyperion Ryoport manages VMs and remote SSH connections. Local virtual machines require KVM access."},
		{"waifu2x-ncnn-vulkan", "waifu2x", "Sharper screenshots and wallpapers.", "GPU image upscaling for Ryoshot and Ryowalls."},
		{"qmk-hid", "QMK HID", "Talk to your QMK keyboard.", "Manage supported keyboard lighting and layers."},
	}
	apps := make([]model.Application, 0, len(entries))
	for _, e := range entries {
		item := model.Application{ID: "ryoku:" + e.id, Name: e.name, Summary: e.summary, Description: e.description, Developer: "Ryoku", Homepage: "https://github.com/Ryoku-dev/Ryoku-on-NixOS/tree/feature/hyperion-v2-nixos", Categories: []string{"Ryoku"}, Ecosystem: &model.EcosystemInfo{Status: "Upcoming", Reason: "Hyperion application packages currently support x86_64 Linux.", PackageOutput: "packages.x86_64-linux." + e.id}}
		if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
			item.Ecosystem.Status = "Available"
			item.Ecosystem.Reason = "Install the official Hyperion package independently using Nix."
			item.Variants = make(map[model.Distro][]model.Variant)
			for _, distro := range model.SupportedDistros() {
				if repo, ok := ryokuRepoVariant(e.id, distro); ok && onRyoku {
					item.Variants[distro] = append(item.Variants[distro], repo)
					item.Ecosystem.Reason = "Install it from Ryoku's repository, and it updates with your desktop. On NixOS it comes from the official flake."
				}
				item.Variants[distro] = append(item.Variants[distro], model.Variant{Kind: model.ProviderNixProfile, Package: e.id, FlakeRef: ref, ProfileName: e.id, Label: "Hyperion v2", Channel: "hyperion", Official: true, Recommended: len(item.Variants[distro]) == 0})
			}
		}
		switch e.id {
		case "ryotunes":
			item.Homepage = "https://github.com/Ryoku-dev/ryotunes"
		case "ryoport":
			item.Homepage = "https://github.com/Ryoku-dev/ryoport"
		case "ryomanager":
			item.Homepage = "https://github.com/Ryoku-dev/ryomanager"
		}
		apps = append(apps, item)
	}
	for _, e := range []struct{ id, name, summary, description, status, reason, homepage string }{
		{"ryostore", "Ryostore", "The marketplace for Ryoku.", "Discover, install and manage Ryoku applications and desktop customisations in one Lithic storefront.", "Installed", "You are already running Ryostore. Manage its updates in Settings.", "https://github.com/Ryoku-dev/ryostore-app"},
		{"ryoku-settings", "Ryoku Settings", "Make Ryoku your own.", "Configure desktop appearance, devices, shortcuts and shell behaviour from the Ryoku Hub.", "Bundled", "Part of the Ryoku desktop. Open Ryoku Settings from your application launcher.", "https://github.com/Ryoku-dev/ryoku"},
		{"ryoku-hub", "Ryoku Hub", "The centre of the Ryoku desktop.", "The integrated hub for desktop configuration and Ryoku's shell features.", "Bundled", "Part of the Ryoku desktop, not a separate downloadable application.", "https://github.com/Ryoku-dev/ryoku"},
	} {
		apps = append(apps, model.Application{ID: "ryoku:" + e.id, Name: e.name, Summary: e.summary, Description: e.description, Developer: "Ryoku", Homepage: e.homepage, Categories: []string{"Ryoku"}, Ecosystem: &model.EcosystemInfo{Status: e.status, Reason: e.reason}})
	}
	return apps
}
