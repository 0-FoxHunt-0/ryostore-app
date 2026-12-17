<div align="center">

<img src="assets/ryostore.svg" width="76" alt="Ryostore" />

<h1>Ryostore</h1>

<p><strong>Make Ryoku yours.</strong></p>

<p>A curated marketplace for software, desktop experiences<br>and everything in between.</p>

<img src="https://img.shields.io/badge/RYOSTORE-02-526b60?style=flat-square&labelColor=242d29" />
<img src="https://img.shields.io/badge/PLATFORM-LINUX-526b60?style=flat-square&labelColor=242d29" />
<img src="https://img.shields.io/badge/LICENSE-GPL--3.0-526b60?style=flat-square&labelColor=242d29" />

<br><br>

<a href="#discover">Discover</a> &nbsp;·&nbsp;
<a href="#installation">Installation</a> &nbsp;·&nbsp;
<a href="#community">Community</a>

<br><br>

<img src="content/subshells/gokko/screenshots/subshell/desktop.webp" width="100%" alt="MacShell desktop" />

<br>

<sub>ONE MARKETPLACE. ENDLESS POSSIBILITIES.</sub>

</div>

## Discover

Ryostore brings applications, community creations and desktop customisation together in a single native experience.

Built with **Go**, **Gio** and **Lithic**, designed for the Ryoku ecosystem.

<div align="center">

<a href="content/subshells/arcane"><img src="content/subshells/arcane/preview.webp" width="49%" alt="Arcane" /></a>
<a href="content/subshells/gokko"><img src="content/subshells/gokko/screenshots/subshell/launchpad.webp" width="49%" alt="MacShell" /></a>

<sub>ARCANE &nbsp;·&nbsp; MACSHELL</sub>

</div>

<br>

| Desktop | Software |
| :--- | :--- |
| Subshells, bars and docks | First-party Ryoku applications |
| Lockscreens and launchers | Nixpkgs and Flatpak |
| Widgets and themes | Native and portable packages |
| Fastfetch configurations | Unified software management |

<div align="center">

<a href="content/"><strong>Explore the collection →</strong></a>

</div>

## Installation

Launch Ryostore directly with Nix:

```bash
nix run github:Ryoku-dev/ryostore-app
```

Or install it permanently:

```bash
nix profile install github:Ryoku-dev/ryostore-app
```

<details>
<summary><strong>Declarative NixOS installation</strong></summary>

<br>

Add Ryostore to your flake inputs:

```nix
inputs.ryostore-app.url = "github:Ryoku-dev/ryostore-app";
```

Include `inputs.ryostore-app.nixosModules.default` in your module list and enable:

```nix
programs.ryostore-app.enable = true;
```

Rebuild using your normal NixOS workflow.

Available for `x86_64-linux` and `aarch64-linux`.

</details>

<details>
<summary><strong>Development</strong></summary>

<br>

```bash
git clone https://github.com/Ryoku-dev/ryostore-app.git
cd ryostore-app
nix develop
make build
./build/ryostore-app
```

See the [documentation](docs/) for architecture, packaging and catalogue submissions.

</details>

## Optional install counts

Sharing is off by default. Open **Settings → Privacy** to opt in, inspect
your local report log or turn sharing off. The [collector guide](https://github.com/Ryoku-dev/ryoku-telemetry)
explains exactly what is sent, how to read the public totals and where to
audit the client and collector. Ryoku Settings uses the same switch.

Crash summaries require a separate decision each time. Review the exact
category and one-use code before sharing. Opening a public GitHub issue
sends no summary and attaches no logs.

## Community

<div align="center">

<p>Built by the people who make Ryoku their own.</p>

<a href="https://github.com/aethctl"><img src="internal/ui/assets/creators/aethctl.png" width="48" /></a>
<a href="https://github.com/dodo986"><img src="internal/ui/assets/creators/dodo986.png" width="48" /></a>
<a href="https://github.com/eduardoaugustolb"><img src="internal/ui/assets/creators/eduardoaugustolb.png" width="48" /></a>
<a href="https://github.com/feelyourwarmth"><img src="internal/ui/assets/creators/feelyourwarmth.png" width="48" /></a>
<a href="https://github.com/lhenr1que"><img src="internal/ui/assets/creators/lhenr1que.png" width="48" /></a>
<a href="https://github.com/neur0map"><img src="internal/ui/assets/creators/neur0map.png" width="48" /></a>

<sub>Featured catalogue creators. Original upstream attribution is preserved.</sub>

<br><br>

<a href="https://github.com/Ryoku-dev/ryostore-app/issues">Report an issue</a>
&nbsp;·&nbsp;
<a href="https://github.com/Ryoku-dev/ryostore-app/pulls">Contribute</a>
&nbsp;·&nbsp;
<a href="https://github.com/Ryoku-dev">Ryoku</a>

</div>

---

<div align="center">

<img src="assets/ryostore.svg" width="32" />

<p><strong>Designed for individuality.</strong><br>
<sub>Part of the Ryoku ecosystem.</sub></p>

<sub>Licensed under <a href="LICENSE">GPL-3.0</a>. Bundled content retains its respective licences.</sub>

</div>
