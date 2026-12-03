#!/usr/bin/env bash
set -euo pipefail

repo=${GITHUB_REPOSITORY:?Repository required}
version_tool=deployment/release/version.py

plan() {
  local revision beta target published
  if [[ "${BETA_PROMOTION_PAUSED:-}" == true ]]; then
    echo 'Beta promotion is paused.' >> "$GITHUB_STEP_SUMMARY"
    return
  fi
  revision=$(git rev-parse HEAD)
  beta=$(git show "$revision:.version")
  target=$(python3 "$version_tool" promotion-target -- "$beta")
  if [[ -z "$target" ]]; then
    echo 'Main has no numbered beta eligible for promotion.' >> "$GITHUB_STEP_SUMMARY"
    return
  fi
  published=$(gh api --paginate "repos/$repo/releases?per_page=100" --jq \
    ".[] | select(.tag_name == \"$beta\" and .prerelease and (.draft | not)) | .published_at // empty")
  if [[ -z "$published" ]]; then
    echo "$beta has not been published yet." >> "$GITHUB_STEP_SUMMARY"
    return
  fi
  target=$(python3 "$version_tool" beta-ready -- "$beta" "$published" "$BETA_WINDOW_HOURS" "$MAJOR_BETA_WINDOW_HOURS")
  if [[ -z "$target" ]]; then
    echo "$beta is still in its test window." >> "$GITHUB_STEP_SUMMARY"
    return
  fi
  git fetch --quiet --no-tags origin "refs/tags/$beta"
  git merge-base --is-ancestor 'FETCH_HEAD^{commit}' "$revision"
  printf 'beta=%s\ntarget=%s\nrevision=%s\n' "$beta" "$target" "$revision" >> "$GITHUB_OUTPUT"
}

apply() {
  local branch candidate pull number previous state
  [[ "$REVISION" =~ ^[0-9a-f]{40}$ && "$(git rev-parse HEAD)" == "$REVISION" ]]
  [[ "$(git show "$REVISION:.version")" == "$BETA" ]]
  [[ -n "$TARGET" && "$(python3 "$version_tool" promotion-target -- "$BETA")" == "$TARGET" ]]
  [[ "$(git ls-remote origin refs/heads/main | cut -f1)" == "$REVISION" ]] || {
    echo 'Main advanced. The next run will evaluate the new beta.'
    return
  }
  branch="release/promote/$TARGET"
  pull=$(gh api --method GET "repos/$repo/pulls" -f state=open -f base=main -f "head=${repo%%/*}:$branch" \
    --jq '.[0] // empty')
  if [[ -n "$pull" ]]; then
    jq -e --arg login "$APP_SLUG[bot]" --arg repo "$repo" --arg branch "$branch" \
      '.user.login == $login and .head.repo.full_name == $repo and .head.ref == $branch and (.draft | not)' \
      <<< "$pull" >/dev/null
    number=$(jq -er '.number' <<< "$pull")
    previous=$(jq -er '.head.sha' <<< "$pull")
  fi

  candidate=$(bash deployment/release/version-ref.sh promote "$REVISION" "promote/$TARGET")
  [[ "$candidate" =~ ^[0-9a-f]{40}$ ]]
  [[ "$(git rev-parse "$candidate^1")" == "$REVISION" ]]
  [[ "$(git diff --name-only "$REVISION" "$candidate")" == .version ]]
  [[ "$(git show "$candidate:.version")" == "$TARGET" ]]
  if [[ -z "$pull" ]]; then
    gh api --method POST "repos/$repo/pulls" -f base=main -f "head=$branch" \
      -f "title=chore(release): promote $TARGET" \
      -f "body=Promotes $BETA after its test window. This PR changes only the release version and goes through the required main checks." \
      --jq .html_url
    return
  fi
  if [[ "$candidate" != "$previous" ]]; then
    echo 'Updated the promotion PR for the current main. Waiting for fresh checks.'
    return
  fi
  state=$(gh pr view "$number" --repo "$repo" --json mergeStateStatus --jq .mergeStateStatus)
  if [[ "$state" != CLEAN ]]; then
    printf 'Promotion PR #%s is waiting for GitHub to allow merge (%s).\n' "$number" "$state"
    return
  fi
  [[ "$(git ls-remote origin refs/heads/main | cut -f1)" == "$REVISION" ]] || {
    echo 'Main advanced. The next run will reevaluate this promotion.'
    return
  }
  # GitHub enforces main's rules and only merges the exact checked head.
  gh api --method PUT "repos/$repo/pulls/$number/merge" -f merge_method=squash -f "sha=$candidate" |
    jq -e '.merged'
}

case "${1:-}" in
  plan) plan ;;
  apply) apply ;;
  *) echo 'Expected plan or apply' >&2; exit 1 ;;
esac
