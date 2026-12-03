#!/usr/bin/env bash
set -euo pipefail

mode=${1:?Release operation required}
revision=${2:?Commit required}
intent=${3:?Release version or bump required}
fingerprint=${SKYVIEW_RELEASE_FINGERPRINT:?Release signing fingerprint required}
[[ "$revision" =~ ^[0-9a-f]{40}$ ]]

repository=$(git rev-parse --show-toplevel)
version_tool="$repository/deployment/release/version.py"
main_ref=refs/heads/main

signed_version_commit() (
  local base=$1 version=$2 message=$3 index_dir blob tree
  shift 3
  # Read the source as data without checking out or executing any PR content.
  index_dir=$(mktemp -d)
  trap 'rm -rf "$index_dir"' EXIT
  export GIT_INDEX_FILE="$index_dir/index"
  blob=$(printf '%s\n' "$version" | git hash-object -w --stdin)
  git read-tree "$base"
  git update-index --add --cacheinfo "100644,$blob,.version"
  tree=$(git write-tree)
  git -c gpg.format=openpgp commit-tree -S"$fingerprint" "$tree" -p "$base" "$@" -m "$message"
)

prepare_version() {
  local branch=${1:?Pull request branch required} branch_ref base expected current commit
  branch_ref="refs/heads/$branch"
  git check-ref-format "$branch_ref"
  [[ "$branch_ref" != "$main_ref" ]] || { echo 'Version commits must go to the PR branch' >&2; return 1; }

  git fetch --quiet --no-tags origin "$main_ref:refs/remotes/origin/main"
  git fetch --quiet --no-tags origin "$branch_ref"
  if [[ "$(git rev-parse FETCH_HEAD)" != "$revision" ]]; then
    echo 'The PR branch advanced. Its new check will calculate the version.'
    return 0
  fi
  base=$(git show refs/remotes/origin/main:.version)
  expected=$(python3 "$version_tool" next -- "$base" "$intent")
  current=$(git show "$revision:.version")
  if [[ "$current" == "$expected" ]]; then
    printf '%s already has %s\n' "$branch" "$expected"
    return 0
  fi

  commit=$(signed_version_commit "$revision" "$expected" "chore(release): prepare $expected")
  # The new commit is a direct child of the leased tip. Reject changes and deletion of that tip.
  git push --force-with-lease="$branch_ref:$revision" origin "$commit:$branch_ref"
}

prepare_promotion() {
  local branch_ref base expected previous remote_ref commit message
  local -a parents=()
  [[ "$intent" == promote/* ]]
  [[ "$(git ls-remote origin "$main_ref" | cut -f1)" == "$revision" ]] || {
    echo 'Main advanced before the beta promotion could be prepared.' >&2
    return 1
  }
  base=$(git show "$revision:.version")
  expected=$(python3 "$version_tool" next -- "$base" "$intent")
  branch_ref="refs/heads/release/$intent"
  git check-ref-format "$branch_ref"
  message="chore(release): promote $expected"
  remote_ref=$(git ls-remote --heads origin "$branch_ref")
  previous=$(cut -f1 <<< "$remote_ref")
  if [[ -n "$previous" ]]; then
    git fetch --quiet --no-tags origin "$branch_ref"
    [[ "$(git rev-parse FETCH_HEAD)" == "$previous" ]]
    git -c gpg.format=openpgp verify-commit "$previous" >&2
    [[ "$(git -c gpg.format=openpgp log -1 --format=%GP "$previous")" == "$fingerprint" ]]
    [[ "$(git log -1 --format=%s "$previous")" == "$message" ]]
    [[ "$(git show "$previous:.version")" == "$expected" ]]
    if [[ "$(git rev-parse "$previous^1")" == "$revision" ]]; then
      printf '%s\n' "$previous"
      return
    fi
    # Rebuild from current main and keep the previous promotion tip as a parent.
    parents=(-p "$previous")
  fi
  commit=$(signed_version_commit "$revision" "$expected" "$message" "${parents[@]}")
  git push --force-with-lease="$branch_ref:$previous" origin "$commit:$branch_ref" >&2
  printf '%s\n' "$commit"
}

tag_release() {
  local base tag expected refs tagged_commit
  git fetch --quiet --no-tags origin "$main_ref:refs/remotes/origin/main"
  git merge-base --is-ancestor "$revision" refs/remotes/origin/main || {
    echo 'The squash commit must be in main' >&2
    return 1
  }
  base=$(git show "$revision^1:.version")
  tag=$(git show "$revision:.version")
  expected=$(python3 "$version_tool" next -- "$base" "$intent")
  [[ "$tag" == "$expected" ]] || { printf 'Expected %s in the merged .version, found %s\n' "$expected" "$tag" >&2; return 1; }

  refs=$(git ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}")
  if [[ -n "$refs" ]]; then
    if grep -Fxq "$revision"$'\t'"refs/tags/$tag^{}" <<< "$refs"; then
      printf '%s already tags %s\n' "$tag" "$revision"
      return 0
    fi
    printf 'Existing tag %s points to a different object\n' "$tag" >&2
    return 1
  fi
  if git show-ref --verify --quiet "refs/tags/$tag"; then
    tagged_commit=$(git rev-parse "refs/tags/$tag^{commit}")
    [[ "$tagged_commit" == "$revision" ]]
    git verify-tag "$tag"
  else
    git -c gpg.format=openpgp tag -u "$fingerprint" -m "SkyView $tag" "$tag" "$revision"
  fi
  git push origin "refs/tags/$tag"
}

case "$mode" in
  prepare) prepare_version "${4:-}" ;;
  promote) prepare_promotion ;;
  tag) tag_release ;;
  *) echo 'Expected prepare, promote or tag' >&2; exit 1 ;;
esac
