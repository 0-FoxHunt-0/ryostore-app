<div align="center">
<img src="assets/ryostore.svg" alt="Ryostore" width="112" />
<h1>Ryostore</h1>
<p><strong>Your desktop. Your software. Your way.</strong></p>
<p>The unified marketplace for the Ryoku ecosystem.</p>
<p>
<a href="https://github.com/Ryoku-dev/ryostore-app"><img src="https://img.shields.io/badge/Ryostore-V2-456459?style=flat-square&labelColor=26322e" alt="Ryostore V2" /></a>
<a href="https://github.com/Ryoku-dev/ryostore-app/blob/main/flake.nix"><img src="https://img.shields.io/badge/NixOS-7eb5d6?style=flat-square&logo=nixos&logoColor=white&labelColor=26322e" alt="Nix ready" /></a>
<a href="https://github.com/Ryoku-dev/ryostore-app/blob/main/go.mod"><img src="https://img.shields.io/badge/Built_with-Go-00ADD8?style=flat-square&logo=go&logoColor=white&labelColor=26322e" alt="Built with Go" /></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-c5b99d?style=flat-square&labelColor=26322e" alt="GPL-3.0" /></a>
</p>
<p>
<a href="#discover">Discover</a> · <a href="#installation">Installation</a> · <a href="#community">Community</a>
</p>
</div><a href="content/subshells/gokko"><img src="content/subshells/gokko/screenshots/subshell/desktop.webp" alt="MacShell desktop, featuring translucent widgets, a dock and a monochrome forest wallpaper" width="100%" /></a>

Ryostore V2 brings first-party Ryoku applications, community creations, desktop customisation, Nixpkgs and Flatpak together in one native marketplace. Built with Go, Gio and Lithic.
Installation
Launch with Nix and flakes enabled:
nix run github:Ryoku-dev/ryostore-app
Or install into your user profile:
nix profile install github:Ryoku-dev/ryostore-app
Already using Ryoku? Open the included Ryostore launcher where available. Desktop customisations require a compatible Ryoku runtime, while the software catalogue also works independently.
<details>
<summary><strong>Declarative NixOS installation</strong></summary>
Add the flake input:
inputs.ryostore-app.url = "github:Ryoku-dev/ryostore-app";
Include inputs.ryostore-app.nixosModules.default in your module list and enable:
programs.ryostore-app.enable = true;
Rebuild using your normal NixOS workflow. Available for x86_64-linux and aarch64-linux.
</details>Discover
<table>
  <tr>
<td width="50%" valign="top">
<a href="content/subshells/arcane"><img src="content/subshells/arcane/preview.webp" alt="Arcane desktop preview" width="100%" /></a>
<br /><strong>Arcane</strong>
</td>
<td width="50%" valign="top">
<a href="content/subshells/gokko"><img src="content/subshells/gokko/screenshots/subshell/launchpad.webp" alt="MacShell Launchpad preview" width="100%" /></a>
<br /><strong>MacShell</strong>
</td>
</tr>
  <tr>
<td width="50%" valign="top">
<a href="content/subshells/caelestia"><img src="content/subshells/caelestia/preview.webp" alt="Caelestia desktop preview" width="100%" /></a>
<br /><strong>Caelestia</strong>
</td>
<td width="50%" valign="top">
<a href="content/subshells/dynamic-island"><img src="content/subshells/dynamic-island/preview.webp" alt="Dynamic Island desktop preview" width="100%" /></a>
<br /><strong>Dynamic Island</strong>
</td>
</tr>
</table><p align="center"><a href="content/subshells"><strong>Explore the desktop collection →</strong></a></p>Desktop	Software
Complete subshells, bars and docks	RyoTunes, RyoManager and RyoPort
Lockscreens, widgets and launchers	Nixpkgs and Flatpak
Themes and Fastfetch configurations	Native and portable providers where supported


Search, install, customise and manage updates from one library, with installation providers suited to your system. Ryostore does not silently rewrite your NixOS flake.
<details>
<summary><strong>Development</strong></summary>git clone https://github.com/Ryoku-dev/ryostore-app.git
cd ryostore-app
nix develop
make build
./build/ryostore-app
nix develop -c go test ./...
nix develop -c go vet ./...
nix build .#checks.x86_64-linux.package-layout
See the [documentation](docs/) for architecture, packaging and catalogue submissions. Contributions must retain upstream licensing and attribution, with accurate metadata and real previews.
</details>Community
<p align="center">Built by the people who make Ryoku their own.</p><p align="center">
<a href="https://github.com/aethctl"><img src="internal/ui/assets/creators/aethctl.png" alt="aethctl" width="56" /></a>&nbsp; <a href="https://github.com/dodo986"><img src="internal/ui/assets/creators/dodo986.png" alt="dodo986" width="56" /></a>&nbsp; <a href="https://github.com/eduardoaugustolb"><img src="internal/ui/assets/creators/eduardoaugustolb.png" alt="eduardoaugustolb" width="56" /></a>&nbsp; <a href="https://github.com/feelyourwarmth"><img src="internal/ui/assets/creators/feelyourwarmth.png" alt="feelyourwarmth" width="56" /></a>&nbsp; <a href="https://github.com/lhenr1que"><img src="internal/ui/assets/creators/lhenr1que.png" alt="lhenr1que" width="56" /></a>&nbsp; <a href="https://github.com/neur0map"><img src="internal/ui/assets/creators/neur0map.png" alt="neur0map" width="56" /></a>
</p><p align="center"><sub>Featured catalogue creators. Original upstream attribution is preserved.</sub></p><p align="center">
<a href="https://github.com/Ryoku-dev/ryostore-app/issues"><strong>Report an issue</strong></a> · <a href="https://github.com/Ryoku-dev/ryostore-app/pulls"><strong>Contribute</strong></a> · <a href="https://github.com/Ryoku-dev"><strong>Explore Ryoku</strong></a>
</p><p align="center"><sub>Licensed under <a href="LICENSE">GPL-3.0</a>. Bundled content retains its respective licences.</sub></p>
