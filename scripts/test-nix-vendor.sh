#!/usr/bin/env bash
# Detect stale buildGoModule dependencies before building the desktop package.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
go mod vendor -o "$work/vendor"
actual=$(nix --extra-experimental-features nix-command hash path "$work/vendor")
expected=$(sed -n 's/^ *vendorHash = "\([^"]*\)".*/\1/p' nix/package.nix)
if [[ "$expected" != "$actual" ]]; then
  printf 'nix/package.nix declares %s but the Go vendor tree hashes to %s\n' "$expected" "$actual" >&2
  exit 1
fi
