# Unified Ryoku marketplace

## Product decision

Replace the separate RyoStore and Ryostore experiences on NixOS with one flagship storefront. Keep the working Nixstore Go/Gio software stack and replace the fragile desktop-content catalogue path. The application must browse, install, update, activate, repair and remove supported content without bouncing users between two storefronts.

Working name: Ryostore. Branding and the destination repository remain open.

## Source baseline

- Nixstore: aethctl/Nixstore at 588ca2c5a6d335fd3d65a109e181b1a8017e9b45. The original repository was renamed; Ryoku-dev/ryomarket is already a fork. Preserve the source history and existing independent app installation mechanisms.
- Style guidelines: docs/lithic, docs/material, docs/adwaita and docs/fluent in Ryoku-dev/ryoku. Use the shared Go library, not a visually approximate private copy; third_party/lithic/UPSTREAM names the copy in use.
- Previous first-launch setup and category work: Ryoku Hyperion local commit 4496d6e656640e8e7d14b8d22cf6cb9329627fa8 (NixOS PR 120). Port its intent and tested persistence, not its legacy store filtering assumptions.
- The two supplied visual references establish editorial composition, not a replacement for Lithic geometry, palette or typography.

The Nixstore baseline still contains cross-distribution providers. This product is NixOS-exclusive: remove irrelevant providers from its public navigation and transaction routes, retain only deliberate compatibility code until migration tests prove removal safe.

## Visual direction

A cinematic, editorial storefront with large real artwork rather than a grid of interchangeable settings cards. Keep a stable left navigation rail, a search field in the masthead, and a generous scrollable content stage. At desktop widths, a featured release has a large image and a compact adjoining detail pane with a real action, description and supplementary gallery. At narrower widths, stack the pane below the artwork without clipping or shrinking text.

Home is a curated discovery surface: featured releases, desktop collections, official applications, recent additions and a useful Learn section. Use genuine runtime previews, meaningful labels and restrained metadata. Collections may mix card sizes for editorial emphasis, but alignment, spacing and aspect ratio must remain consistent. The artwork provides the visual richness; don't invent glow-heavy chrome, pills, random gradients or fake popularity metrics.

In Lithic, use its 8 px resting chamfer and 1 px hairlines, with inset cuts following the parent contour. The other styles are described under Four styles. Use shared semantic roles, Geologica and Martian Mono through the Go kit. Honour desktop colour source, design variant, contrast, tint and reduced motion; do not hard-code the orange or violet tones of the references. Keep text readable in dark and light, and over photographic art. No rounded rectangles in Lithic.

The navigation tree should be clear rather than exhaustively decorative:

- Discover
- Customisation: Subshells, Bars, Colour themes, App launchers, Widgets, Docks, and additional supported component types as their handlers are validated
- Software: Ryoku apps, Nixpkgs, Flatpak
- Library: Installed, Updates, Activity
- Preferences and Learn

Global search spans enabled categories. Category pages have their own meaningful filters and content layouts. Full subshells and component collections must be distinguishable without hiding either. A bar or launcher has its own installable listing and identity, even when it belongs to a larger collection. Never imply an unsupported component can be installed.

## Lithic motion

Use docs/lithic/motion.md, working.md and library/go/anim, kit, design, tokens, palette, theme and fonts. The motion studies are references rather than proof of a shipped Gio implementation. Port the missing primitives into tested native Gio drawing, with stable hit targets.

- Standard press: cut deepens by 4 and content sinks by 1 px in 90 ms. Hover ink 160 ms in, 100 ms out. Chisel cubic-bezier(0.2,0,0,1) for routine feedback; OutCubic for frame motion.
- Sidebar: one liquid highlight stretches from selection to selection. Leading edge lands first, trailing edge catches up and settles. Retarget from the current painted contour. Navigation state changes immediately.
- Page: frame and navigation stay still. New content rises 14 px and fades; first five sections reveal once at 40 ms intervals. Refresh, scroll and search updates must not replay entrances.
- Anchored detail/confirmation: morph a single contour from the exact opener to the dialog. Reveal title, description and actions at full contrast inside the clip. Reverse the same timeline on dismissal, including interrupted input. Restore focus.
- Drawers and pickers: originate at their owning edge, with the moving edge bowing in the documented direction. Keep text and hit geometry stable. Choose above/below from available space.
- Install feedback: a waiting seal for unknown progress; cut blade for measurable progress. Never manufacture progress percentages. Stop when finished. Errors and real success are immediately visible.
- Animate at native frame cadence; the old hoverLift schedules 60 Hz and offsets content. Do not carry that pattern into the signature motion. Retarget without a queue, stop invalidating at rest, and snap under reduced motion. No ambient animation while unfocused.

## First launch

Bring back the previous choice between Ryoku customisations and downloading software. Both can be enabled. Let the user select Ryoku apps, Nixpkgs and Flatpak sources. On NixOS, Nix already exists; do not offer to bootstrap it. Explain the distinction between a managed user profile, declarative configuration and Flatpak in plain language. Flatpak setup is explicit if missing. Persist choices atomically, permit revisiting Preferences, and never auto-install packages or reset existing selections. Existing installations must remain discoverable/manageable even if browsing a source is disabled.

## Architecture and migration

One presentation-level catalogue, multiple typed install adapters. Do not make shell content pretend to be a Nixpkgs application. Keep identity scoped by source, product and component, with release identity and installed identity independent. A component-only collection is not a full desktop; represent its installable parts individually and group them under its parent. Include full desktops, bars, themes, launchers, docks, widgets, settings and notifications wherever the current runtime supports those parts. Additional categories such as lock skins require their own verified lifecycle, not an empty placeholder advertised as functional.

The new maintained source of desktop content should be independent of ryostore-revamped at cutover. Import the actual available payloads, licences, manifests and existing product identifiers from the old store into a new catalogue. Preserve immutable source revisions and per-file integrity hashes. Keep publication atomic: every listed release has a valid, resolvable manifest and payload, with an explicit availability reason when a release is intentionally gated. Missing previews, missing optional resource metadata or a failed provider cannot silently erase a listing. Use resource measurements as facts, not invented values or a hidden visibility switch. Existing downloadable flags and compatibility restrictions must be handled explicitly.

Read existing Ryoku receipts and active selections, and preserve all user edits. Migrate only with validation and an explicit action; no catalogue request may write to installed product trees. Reuse the runtime's component selection and lifecycle contracts rather than rewriting shell.json behind its back. Stage verified downloads, validate paths and archive limits, then atomically commit and roll back on failure. Support recovery when locally modified files block an upgrade. Keep the old source usable until verified migration and rollback exist; do not delete or archive the repository at this stage.

Software adapters use pinned Ryoku app flakes, Nixpkgs profile or declarative workflow, and Flatpak. Preserve existing ownership and transaction preview safeguards. No automatic privileged rebuild, no shell concatenation of untrusted input, no claiming a successful installation before the provider verifies it. Curated official app outputs must match current Hyperion, not the old flake pin. RyoStore itself is no longer an independently promoted app after cutover. No distro selector or DNF/Pacman/XBPS options on the flagship NixOS surface. AppImage and arbitrary upstream downloads are outside the initial requested scope.

Use cached last-known-good catalogues for immediate startup; refresh asynchronously by source, atomically replace snapshots and surface freshness/errors without replacing healthy sources with empty results. Prevent stale requests or artwork jobs from overwriting newer data. No installation from browsing. Include bounded network requests, cancellation and asset limits. Virtualise large Nixpkgs results, lazy-decode media, and avoid work for hidden sections.

## Media and first content migration

Arcane and Glasspane must receive correct, real, version-matched previews and component-specific galleries. Capture at least four distinct native screenshots per collection. For Arcane: desktop and tarot bar, Grimoire launcher, settings and instruments. For Glasspane: desktop and taskbar, Start menu, settings and widget suite; demonstrate alternate appearance as additional evidence. No mockups or screenshots belonging to another product. Verify hashes and artwork attribution, crop only authentic native captures, and expose the gallery from both the parent and appropriate component listing. Preserve previous licences.

## Delivery order

1. Baseline: build the pinned Nixstore checkout; audit working providers and state migration. Port shared Lithic theme/motion, navigation and the first-run setup.
2. Catalogue: import actual desktop releases, model component identities, and add cross-category browse/search and source status. Test offline/recovery and stable installed state before enabling writes.
3. Lifecycle: connect each supported component to a verified install/apply/update/remove adapter. Test clean and existing installs, partial component updates, local modifications, permission errors, failed downloads, activation and rollback.
4. Visual polish: editorial home, native image galleries, detail views, loading states and the signature Lithic interactions. Verify keyboard, light/dark, scaling, narrow windows, rapid input and reduced motion.
5. Integration: Nix build the application and real Hyperion bundle, exercise on a native Ryoku/NixOS session and a clean test environment. Confirm every imported release is listed, each category resolves a valid manifest, and test installation and removal through the UI. Only then switch the existing desktop launcher and retire the separate legacy store path.

## Acceptance

The application must not be called ready until all public content is represented, independently installable components have correct actions, and the old user's installed selections survive migration. Validate software providers and actual desktop content transactions, not just mocked UI. Check the full Hyperion bundle before changing its source pin. Verify no frame loop when idle and no hidden provider polling unrelated to active work. Preserve native focus, keyboard navigation and reduced motion.

## First implementation checkpoint

The isolated branch now builds with Gio 0.10.3 and the actual shared Lithic Go library pinned to Hyperion commit 880bd22e3cdd8f58641346d6ff98c9d9d77ef682. The vendored upstream library is unmodified; its licence and source revision are retained. Shared palette roles, fonts, cut shapes, native-frame page arrival and liquid rail selection are wired into the storefront. Older application controls and complete anchored dialog, drawer, picker and loader motion still need conversion. Native frame pacing and all theme variants remain unverified.

The initial catalogue is an embedded, offline-readable registry imported from ryostore-revamped revision `6be2663886c0e00977c8a0381dcd3069084ef589`. All 22 public release manifests were checked against the registry hashes, versions and part tables. The internal core part is not a listing. There are 1,019 non-desktop part listings in 18 categories plus 22 collection entries. The snapshot is not a live refresh system yet. Preview URLs temporarily point to the pinned historical source; its payloads and publication pipeline have not been migrated. Glasspane's incorrect preview is intentionally suppressed, not replaced with invented artwork.

The first-launch source choices persist atomically and are revisitable. NixOS-only browsing includes official Ryoku apps, Nixpkgs and Flatpak. Missing provider tools no longer remove their browsing sources. Existing receipt metadata is read without writing to shell trees, and source ownership, partial installations and legacy bar versions are preserved separately from catalogue versions. Installed components has its own read-only library page. This is metadata discovery, not a full integrity check of installed payloads.

Validation: full Go unit suite (headless tags), focused catalogue/receipt and rail retargeting tests, native Nix package build, and native window launch of the initial frontend. The newest motion and receipt code has unit and Nix-build coverage; native interaction recordings and install/apply lifecycle remain outstanding.

For an isolated visual test, run:
```sh
preview=$(mktemp -d)
RYOSTORE_APP_PREVIEW=1 XDG_STATE_HOME="$preview/state" XDG_CACHE_HOME="$preview/cache" nix run "path:$PWD#"
```

The preview flag blocks software transactions. Desktop component actions are intentionally read-only until their replacement lifecycle is implemented. The standalone software recipes still point to the baseline pinned flakes; update and validate them against current Hyperion before publishing. Search is scoped to the active desktop category or software browse page; cross-source search is not finished.

No remote fork, public release, repository retirement, production system activation or existing receipt migration has been performed. The next checkpoint is the independent catalogue and verified desktop install/activation pipeline, alongside authentic Arcane and Glasspane galleries.


## Editorial storefront and onboarding revision

The user has revised the original NixOS-only requirement: other Linux distributions may use software browsing and may opt in to installing Nix alongside their distribution. Onboarding is now sequential, asking separately about customisation and application downloads. NixOS enables software sources without an installer. On other Linux systems with Nix already present, it is reused; otherwise the optional Nix step supports declining to keep Flatpak only. Both browsing sections may be disabled. Existing installed items remain discoverable.

The optional installer runs the official multi-user installer with explicit consent, bounded runtime, a private log and post-install store verification. It currently requires systemd, non-enforcing SELinux and pre-authorised sudo. Interactive graphical authentication and an actual non-NixOS installation test are still outstanding. It is blocked in preview mode. Ryoku-specific flake app recipes remain NixOS-only pending portability validation.

Discover now uses a single full-width promotional carousel with Matugen-tinted image blending, crop-to-fill promotional artwork, and manual navigation. Desktop collections and component discovery precede third-party applications. First-party applications also appear as promotions. Each customisation category has its own icon and there are distinct Browse all destinations inside the two sections. The incorrect Glasspane artwork remains suppressed, not replaced with an invented screenshot. Matugen is the default independent of the desktop's signature colour mode. Explicit appearance overrides remain available.

The shared Lithic shape primitives and timing tokens drive the new button press/hover effects. The first-run interface, preferences grouping and theme preview tiles were revised. Full anchored dialog/drawer morphs and end-to-end desktop transactions remain outstanding.

Validation: headless Go suite, onboarding branch and source-visibility tests, palette fallback regression, banner bounds at multiple widths and category icon coverage. Native Nix package build passed. A preceding iteration was inspected in a real Niri window. No production activation or remote publication occurred.

## Media surface refinement

Onboarding artwork, Discover promotions and desktop cards now share a single clipped outer contour with the outline painted after content. Cached smoothstep opacity textures feather artwork into Matugen surfaces without a visible gradient endpoint. Full screenshot galleries retain their aspect ratio. Native onboarding and widget listing screenshots were checked; headless tests and the native Nix build passed.

## Tree navigation and presentation polish

The visible application is now branded Ryostore, with the existing executable, state paths and package identifiers preserved to avoid colliding with the legacy backend. Customisation, Software and Library are independently collapsible tree branches, with extra components nested under their own expandable folder. Settings and application method cards share the clipped, foreground-outline renderer and no longer layer redundant backgrounds over their borders. Discover uses a five-second promotional carousel with in-frame edge arrows, indicators and pause control. Manual selection resets the deadline; hovering controls pauses cycling, and reduced motion disables autoplay. Requested section labels are applied and development catalogue subheading removed. No production activation or publishing.

## Sidebar spacing refinement

Expanded the rail to 254 dp and category rows to 40 dp, with 48 dp group rows. Icons occupy fixed columns, and labels are measured and centred independently. Nixpkgs uses the original NixOS artwork snowflake tinted to the active semantic colour, with attribution retained. The native preview was visually checked.


## Self-contained content milestone

Card 03 now shares the onboarding feathered artwork composition, with a large high-resolution Nix snowflake and the themed official Flatpak mark beside the small Nix icon. All step-number labels are removed.

The complete published desktop catalogue at 6be2663886c0e00977c8a0381dcd3069084ef589 is now maintained in content/subshells. The imported payloads and original licences are checked in, not submodules or runtime URLs to ryostore-revamped. A separate Nix content output ships the catalogue locally; the UI and installer require the same registry bytes and every file is checked against its manifest hash. Preview files also resolve within the content root. Glasspane uses authentic dark and light widget fixtures and a cropped taskbar capture instead of its incorrect old preview.

The internal ryostore-content helper is a retained, tested transaction engine from Ryoku's ce6714b0b9 revision. Its entry point is restricted to the local content root, verification and receipt-compatible installation. No network fallback is used by this path. It refuses untracked or modified canonical installations and respects existing ownership, compatibility and pause gates. Existing active selections are not automatically changed. Independent component requests install their core dependencies, and full collection requests include all offered parts. The application reads updated receipts after a transaction completes. Preview mode blocks installs, including Nix setup and software transactions.

Validation: the full Go suite, all 22 collection installations, independent installations in all 18 component categories, and refusal to replace a modified installation. All 15,385 imported manifest file hashes were verified. Run python3 tools/test-content.py to reproduce the isolated install matrix. The current runtime's component-kind registry is required for real installation; the repository contains a pinned copy for tests. No system activation or live migration was performed.

Content is bundled rather than downloaded per item in this first self-contained delivery, which adds approximately 335 MiB of uncompressed repository payload. Nixpkgs, Flatpak and independent Ryoku application flakes still use their respective package providers and upstream source inputs; the desktop catalogue no longer depends on the retired store. Existing third-party/development-source receipts require explicit migration or removal. The application does not yet provide desktop component removal or activation actions in its own UI, or live catalogue updates independent of a Ryostore build. Cross-distribution installation and full live component activation remain to be tested before cutover.


## Independent Ryostore updates

Official packages embed the exact source revision. The main-branch CI workflow publishes a release named ryostore-<commit> only after the existing test and package gates pass and the native Linux archive has been built and verified. Pull request builds never publish updates. The updater checks at startup and every 30 minutes while the application is open, with a 30-minute successful-check cache. Preferences provides an automatic-download toggle, the current commit, status and a manual check.

The workflow also publishes `unstable-dev` as GitHub prereleases. A store follows the branch of the machine's Ryoku channel (`ryoku channel --json`): an unstable machine takes the newest prerelease and a stable one takes only stable releases. Without an answer it follows the branch it was built from. When `main` reaches a commit that `unstable-dev` already released, the workflow promotes that prerelease to Latest with the bundle it built for `main`.

The updater accepts only a newer tested descendant on its own branch. Native x86_64 Linux packages download the release asset and validate its size and SHA-256 against GitHub's release metadata before extracting a bounded regular-file archive. Nix packages build the corresponding pinned flake output with a user-owned GC root, preserving the Hyperion edition when applicable. The new executable validates its embedded revision and matching local catalogue/installer before activation. Neither path uses sudo or overwrites the package manager's files, the legacy Ryoku CLI, existing desktop installations, or application preferences.

The active-generation record is replaced atomically. Updates are used on the next launch through the original packaged executable. A missing or broken candidate, or a nonzero exit in the first ten seconds, falls back to that executable. System package upgrades supersede older user-local generations. Old generations are pruned after successful staging, retaining the previous and running versions and skipping any in-use generation. Set RYOSTORE_NO_UPDATE=1 when launching ryostore-app to bypass the overlay for troubleshooting; disabling automatic downloads in Preferences does not discard an already staged update.

The release channel trusts the official GitHub repository and its release asset digest over HTTPS; it is not a separately signed update framework. Native release builds target glibc-based x86_64 distributions with the existing Gio runtime libraries. Non-native architectures require the Nix package path. Development and preview builds do not self-update. The first delivery of this updater requires an ordinary Ryoku package update, with the package pinned to a commit that is on the channel's branch. Newer tested commits then arrive independently. No user-side source checkout is required.

Fastfetch styles are bundled under content/fastfetch, with their original manifests and licences. They install into the existing Ryoku Fastfetch style directory without changing the active terminal configuration. The catalogue includes only currently listed entries. Style activation remains a separate operation in Ryoku Settings.

Standalone lockscreens are imported from the original public Ryostore registry
at db2dc2446e131be337539a83ae1802d5b7b6cbfe. The 42 listed themes install into
the existing Qylock themes directory with receipt ownership and no active
selection change. Applying uses Ryoku Hub's existing lock settings backend,
including its greeter authorization. An active lockscreen cannot be removed
from the bundled installer. Original installation payload hashes and licences
are preserved. GIF previews use genuine static first-frame WebP captures,
because the Gio storefront displays still images.

Native archives compact identical local files into an alias index, without
changing the installed bytes or requiring a network fetch. Aliases resolve
within the content root only, without chains, and the installer still checks
each manifest hash. The archive builder enforces the 512 MiB download limit of
existing clients. Nix packages retain the ordinary uncompressed content tree.

The exhaustive installer matrix exercises every collection, individual part,
standalone Fastfetch style and lockscreen in isolated XDG roots. It checks
manifest payload hashes, receipts and the shell index, and additionally
reinstalls and removes each standalone lockscreen. Software sources such as
Flathub and Nixpkgs are externally maintained; passing bundled-content tests
does not imply every third-party application can be installed on every host.

## Desktop catalogue refresh

With Customisation enabled, Ryostore opens the bundled catalogue immediately
and checks [the official subshell registry](https://github.com/Ryoku-dev/ryostore/blob/main/subshells/registry.json)
in the background. New desktops and newer releases come from that registry.
A release and all its components use a single manifest. Equal or older
versions keep the packaged payload, and a published download pause still
applies. Failed refreshes leave the bundled catalogue available. Fastfetch
styles and standalone lockscreens remain bundled.

Rices come from the same repository's `rices/registry.json`. None are bundled, so
the page stays empty until that file has been read once.

The address follows Ryoku's channel. A stable machine reads the repository's `main`
branch and an unstable one reads `unstable-dev`, falling back to `main` for a file
it cannot get. When `ryoku channel --json` is missing or fails, the machine counts
as stable.

When `main` carries a `tracks.json` (schema 2), subshells and rices come from it
instead. Each item has a stable and an unstable release, each pinned to a commit,
and its files are read from `raw.githubusercontent.com/Ryoku-dev/ryostore/<commit>`.
An unstable machine takes the unstable release. A stable machine takes the stable
one, and an item only the unstable track has is shown with an Unstable badge and
installed only after a warning. Unknown fields in `tracks.json` are ignored. When
the file is missing, has another schema or has a bad row, the registries above are
read as before. `registry.json` keeps its strict schema for Store apps already
installed.

The existing `RYOSTORE_REVAMPED_BASE` or `$XDG_CONFIG_HOME/ryoku/ryostore-revamped-base`
can point at a desktop mirror or local checkout. A classic `RYOSTORE_BASE`
override stays separate. Both official store IDs refer to the same installation
root. Custom source receipts keep their existing namespace. Application
updates still come from the separate `Ryoku-dev/ryostore-app` repository.

## Four styles

Ryostore wears the style chosen in Ryoku Settings. Lithic keeps its own drawing: the cut buttons, rulers, folio and liquid rail marker. In Material, Adwaita and Fluent every button, field, chip, menu, switch and settings row is the shared library's own part, and cards, pictures and panels take their corner, colour and edge from the style. Those styles show no rulers, section numbers, kanji, corner marks or spaced capitals. `TestPagesLayOutInEveryStyle` lays out each page in all four at a normal and a narrow width and fails when two buttons overlap.

This supersedes the earlier notes on the pinned library revision and on application controls that still needed conversion. `internal/ui/assets/symbols` holds the rounded icons the library does not carry yet.
