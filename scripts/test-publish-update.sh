#!/usr/bin/env bash
# Check what publish-update.sh asks GitHub to do, with a stand-in gh.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cat > "$work/gh" <<'GH'
#!/usr/bin/env bash
echo "$*" >> "$GH_LOG"
case "$1 $2" in
  "api "*) echo "$STUB_HEAD" ;;
  "release view") [[ -n $STUB_STATE ]] || exit 1; echo "$STUB_STATE" ;;
esac
GH
chmod +x "$work/gh"
sha=0123456789abcdef0123456789abcdef01234567
failed=0
# check <case> <ref> <branch head> <release state or ""> <expected gh calls, one per line>
check() {
  local name=$1 ref=$2 head=$3 state=$4 want=$5
  : > "$work/log"
  PATH="$work:$PATH" GH_LOG="$work/log" STUB_HEAD=$head STUB_STATE=$state \
    GITHUB_SHA=$sha GITHUB_REF_NAME=$ref GITHUB_REPOSITORY=Ryoku-dev/ryostore-app \
    bash scripts/publish-update.sh bundle.tar.gz
  local got
  got=$(grep -v '^api ' "$work/log" | sed 's/ --json.*//' || true)
  if [[ $got != "$want" ]]; then
    printf '%s\nwant:\n%s\ngot:\n%s\n\n' "$name" "$want" "$got" >&2
    failed=1
  fi
}
tag=ryostore-$sha
check "main promotes the unstable prerelease" main $sha "false true" "release view $tag
release upload $tag bundle.tar.gz --clobber
release edit $tag --prerelease=false --latest"
check "main leaves a published stable release" main $sha "false false" "release view $tag"
check "unstable-dev leaves its published prerelease" unstable-dev $sha "false true" "release view $tag"
check "unstable-dev publishes a prerelease" unstable-dev $sha "" "release view $tag
release create $tag bundle.tar.gz --draft --target $sha --title Ryostore ${sha:0:8} --notes Tested automatic update from unstable-dev.
release edit $tag --draft=false --prerelease --latest=false"
check "main publishes Latest" main $sha "" "release view $tag
release create $tag bundle.tar.gz --draft --target $sha --title Ryostore ${sha:0:8} --notes Tested automatic update from main.
release edit $tag --draft=false --latest"
check "main finishes its draft" main $sha "true false" "release view $tag
release upload $tag bundle.tar.gz --clobber
release edit $tag --draft=false --latest"
check "a moved branch publishes nothing" main ffffffffffffffffffffffffffffffffffffffff "false true" ""
exit $failed
