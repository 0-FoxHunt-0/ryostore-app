#!/usr/bin/env bash
# Publish a tested update bundle as the release ryostore-<sha>: Latest for main,
# a prerelease for unstable-dev. When main reaches a commit unstable-dev already
# released, its prerelease is promoted with this run's bundle, built for main.
set -euo pipefail
archive=$1
: "${GITHUB_SHA:?}" "${GITHUB_REF_NAME:?}" "${GITHUB_REPOSITORY:?}"
tag="ryostore-$GITHUB_SHA"
still_head() {
  [[ $(gh api "repos/$GITHUB_REPOSITORY/branches/$GITHUB_REF_NAME" --jq .commit.sha) == "$GITHUB_SHA" ]]
}
still_head || exit 0
if state=$(gh release view "$tag" --json isDraft,isPrerelease --jq '"\(.isDraft) \(.isPrerelease)"' 2>/dev/null); then
  case "$GITHUB_REF_NAME $state" in
    "main false true")
      gh release upload "$tag" "$archive" --clobber
      still_head || exit 0
      gh release edit "$tag" --prerelease=false --latest
      exit 0
      ;;
    *" true "*) gh release upload "$tag" "$archive" --clobber ;;
    *) exit 0 ;;
  esac
else
  gh release create "$tag" "$archive" --draft --target "$GITHUB_SHA" --title "Ryostore ${GITHUB_SHA:0:8}" --notes "Tested automatic update from $GITHUB_REF_NAME."
fi
still_head || exit 0
flags=(--latest)
[[ $GITHUB_REF_NAME == main ]] || flags=(--prerelease --latest=false)
gh release edit "$tag" --draft=false "${flags[@]}"
