{
  lib,
  appsFlakeRef ? "",
  hyperionEdition ? false,
  sourceRevision ? "development",
  buildGoModule,
  makeWrapper,
  pkg-config,
  jq,
  bash,
  wayland,
  libxkbcommon,
  libx11,
  libxcb,
  libxcursor,
  libxfixes,
  libglvnd,
  libffi,
  vulkan-headers,
  vulkan-loader,
}:

buildGoModule rec {
  pname = "ryostore-app";
  version = lib.removeSuffix "\n" (builtins.readFile ../VERSION);
  src = lib.cleanSource ../.;

  vendorHash = "sha256-tFddwfrMoyokmGd61b/9BFOejSDPfvD3X5RBwGG0/cc=";

  ldflags = [ "-s" "-w" "-X main.version=${version}" "-X main.revision=${sourceRevision}" "-X main.updateMode=nix" ];

  outputs = [ "out" "nixHelper" "content" ];
  subPackages = [
    "cmd/ryostore-app"
    "cmd/ryostore-portable"
    "cmd/ryostore-nix"
    "cmd/ryostore-content"
  ];

  nativeBuildInputs = [
    pkg-config
    makeWrapper
  ];

  nativeCheckInputs = [ jq bash ];

  buildInputs = [
    wayland
    libxkbcommon
    libx11
    libxcb
    libxcursor
    libxfixes
    libglvnd
    libffi
    vulkan-headers
    vulkan-loader
  ];

  postInstall = ''
    mkdir -p "$content/share/ryostore"
    cp -r content/. "$content/share/ryostore/"
    cmp internal/desktopcatalog/registry.json "$content/share/ryostore/subshells/registry.json"
    cmp internal/desktopcatalog/fastfetch.json "$content/share/ryostore/fastfetch/registry.json"
    cmp internal/desktopcatalog/lockscreens.json "$content/share/ryostore/lockscreens/registry.json"
    RYOSTORE_SHIPPED_ROOT="$PWD/cmd/ryostore-content/testdata" "$out/bin/ryostore-content" verify "$content/share/ryostore"
    install -Dm644 internal/ui/assets/FLATPAK-ATTRIBUTION.txt "$out/share/licenses/ryostore-app/FLATPAK-ATTRIBUTION.txt"
    install -Dm644 cmd/ryostore-content/LICENSE "$out/share/licenses/ryostore-app/Content-engine-LICENSE"
    install -Dm644 internal/ui/assets/NIX-SNOWFLAKE-ATTRIBUTION.txt "$out/share/licenses/ryostore-app/NIX-SNOWFLAKE-ATTRIBUTION.txt"
    install -Dm644 third_party/lithic/fonts/Geologica-OFL.txt "$out/share/licenses/ryostore-app/Geologica-OFL.txt"
    install -Dm644 third_party/lithic/fonts/MartianMono-OFL.txt "$out/share/licenses/ryostore-app/MartianMono-OFL.txt"
    install -Dm644 third_party/lithic/LICENSE "$out/share/licenses/ryostore-app/Lithic-LICENSE"
    install -Dm644 internal/ui/assets/FRAUNCES-OFL.txt "$out/share/licenses/ryostore-app/FRAUNCES-OFL.txt"
    install -Dm644 internal/ui/assets/SPACE-GROTESK-OFL.txt \
      "$out/share/licenses/ryostore-app/SPACE-GROTESK-OFL.txt"
    install -Dm644 packaging/dev.ryoku.Ryostore.desktop \
      "$out/share/applications/dev.ryoku.Ryostore.desktop"
    install -Dm644 packaging/dev.ryoku.Ryostore.metainfo.xml \
      "$out/share/metainfo/dev.ryoku.Ryostore.metainfo.xml"
    install -Dm644 assets/ryostore.svg \
      "$out/share/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg"

    install -Dm755 "$out/bin/ryostore-nix" \
      "$nixHelper/bin/ryostore-nix"
    rm "$out/bin/ryostore-nix"
  '';

  postFixup = ''
    wrapProgram "$out/bin/ryostore-app" \
      --set RYOSTORE_APP_APPS_FLAKE "${appsFlakeRef}" \
      --set RYOSTORE_APP_EDITION "${if hyperionEdition then "hyperion" else "default"}" \
      --set RYOSTORE_CONTENT_ROOT "$content/share/ryostore" \
      --set RYOSTORE_CONTENT_HELPER "$out/bin/ryostore-content" \
      --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath [
        wayland
        libxkbcommon
        libx11
        libxcb
        libxcursor
        libxfixes
        libglvnd
        vulkan-loader
      ]}"
    ln -s ryostore-app "$out/bin/ryomarket"
  '';

  meta = {
    description = "Ryoku-native application marketplace";
    homepage = "https://github.com/Ryoku-dev/ryostore-app";
    license = lib.licenses.gpl3Only;
    platforms = lib.platforms.linux;
    mainProgram = "ryostore-app";
  };
}
