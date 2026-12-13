# MacShell listing screenshots

The five current listing images were supplied by aethctl on 2026-12-13 from the live MacShell 0.6.2 development setup with Enhanced Customization enabled. Original PNG captures are included without retouching. The listing thumbnail is a lossless WebP encoding of the desktop capture.

- [desktop](subshell/desktop.png)
- [launchpad](subshell/launchpad.png)
- [settings](subshell/settings.png)
- [dock-presets](subshell/dock-presets.png)
- [control-center](subshell/control-center.png)

The other component images and capture.json are historical 0.4.1 validation evidence. The historical desktop and Control Center hashes no longer describe the replaced listing images.

# Gokko 0.4.1 native images

These images were captured from Gokko 0.4.1, before 0.5.0 re-adopted MacShell's
own files; they are historical until 0.5.0 is captured. All 12 showed the native
UI of that release with Lithic, Ryoku colours, standard contrast, tint off and
dark mode. Other appearances were verified by the live
96-state matrix. Captures use actual output/direct grim regions; there is no
compositing or retouching. Imi's WebP files and each preview.webp are lossless
format encodings of the native PNG output.

Gokko retains its original neutral SVG background. Launcher capture waits for real icon resolution and switches panels without a hide/reopen race.

[capture.json](capture.json) records every final image path, original capture time,
native scene/output hashes, QML/JS source identity and the five shared platform
source hashes. Papirus-Dark supplies installed application icons. Private
hardware/system buses and audio are disconnected; off/unknown readings are
actual fixture states. These are rendering evidence, not resource measurements
or owner acceptance.

## Subshell

- [desktop](subshell/desktop.png)
- [control center](subshell/control-center.png)
- [widgets](subshell/widgets.png)

## Bar

- [desktop](bar/desktop.png)
- [control center](bar/control-center.png)
- [calendar](bar/calendar.png)

## Dock

- [desktop](dock/desktop.png)
- [hover](dock/hover.png)
- [compact](dock/compact.png)

## Launcher

- [home](launcher/home.png)
- [apps](launcher/apps.png)
- [emoji](launcher/emoji.png)

The neutral backdrop is original artwork at
[capture-wallpaper.svg](../tests/capture-wallpaper.svg).
