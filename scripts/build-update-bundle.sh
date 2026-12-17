#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
revision=${1:?source revision}
output=$(realpath -m "${2:?output archive}")
[[ $revision =~ ^[0-9a-f]{40}$ ]]
# the branch the built store follows for its own updates
branch=${RYOSTORE_UPDATE_BRANCH:-main}
[[ $branch == main || $branch == unstable-dev ]]
[[ $(git -C "$root" rev-parse HEAD) == "$revision" ]]
[[ -z $(git -C "$root" status --porcelain --untracked-files=normal) ]]
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/bin" "$stage/share/ryostore"
cd "$root"
version=$(<VERSION)
for program in ryostore-app ryostore-portable ryostore-nix ryostore-content; do
  go build -trimpath -ldflags "-s -w -X main.version=$version -X main.revision=$revision -X main.updateMode=native -X main.updateBranch=$branch" -o "$stage/bin/$program" "./cmd/$program"
done
printf '%s\n' '#!/bin/sh' 'exec "$(dirname "$0")/ryostore-app" "$@"' > "$stage/bin/ryomarket"
chmod 755 "$stage/bin/ryomarket"
cp -a content/. "$stage/share/ryostore/"
python3 tools/pack-native-content.py "$stage/share/ryostore"
cmp internal/desktopcatalog/registry.json "$stage/share/ryostore/subshells/registry.json"
cmp internal/desktopcatalog/fastfetch.json "$stage/share/ryostore/fastfetch/registry.json"
cmp internal/desktopcatalog/lockscreens.json "$stage/share/ryostore/lockscreens/registry.json"
python3 tools/test-content.py "$stage/bin/ryostore-content" "$stage/share/ryostore"
install -Dm644 assets/ryostore.svg "$stage/share/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg"
install -Dm644 LICENSE "$stage/share/licenses/ryostore-app/LICENSE"
install -Dm644 cmd/ryostore-content/LICENSE "$stage/share/licenses/ryostore-app/Content-engine-LICENSE"
install -Dm644 third_party/lithic/LICENSE "$stage/share/licenses/ryostore-app/Lithic-LICENSE"
for license in internal/ui/assets/*-ATTRIBUTION.txt internal/ui/assets/*-OFL.txt third_party/lithic/fonts/*-OFL.txt; do
  install -Dm644 "$license" "$stage/share/licenses/ryostore-app/$(basename "$license")"
done
(
  cd /
  [[ $(env -u RYOSTORE_CONTENT_ROOT -u RYOSTORE_CONTENT_HELPER "$stage/bin/ryostore-app" --verify-update) == "$revision" ]]
  [[ $(env -u RYOSTORE_CONTENT_ROOT -u RYOSTORE_CONTENT_HELPER "$stage/bin/ryomarket" --verify-update) == "$revision" ]]
)
mkdir -p "$(dirname "$output")"
tar --hard-dereference -C "$stage" -cf - bin share | gzip -9 > "$output"
if (( $(stat -c %s "$output") > 512 * 1024 * 1024 )); then
  printf "Update archive exceeds the installed updater limit of 512 MiB\n" >&2
  rm -f "$output"
  exit 1
fi
sha256sum "$output"
