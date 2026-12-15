#!/usr/bin/env bash
set -euo pipefail

repo=${GH_REPO:?Set GH_REPO to the owning repository}
[[ "$repo" == Rexus/SkyView ]]
release_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT

stable_tag() {
  gh api "repos/$repo/releases/latest" --jq \
    'select(.draft == false and .prerelease == false and .published_at != null) | .tag_name'
}

tag=$(stable_tag)
if [[ ! "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo 'Could not identify the published stable SkyView release.' >&2
  exit 1
fi

tag_object=$(gh api "repos/$repo/git/ref/tags/$tag" |
  jq -er --arg ref "refs/tags/$tag" 'select(.ref == $ref and .object.type == "tag") |
    .object.sha | select(test("^[0-9a-f]{40}$"))')
revision=$(gh api "repos/$repo/git/tags/$tag_object" |
  jq -er --arg tag "$tag" 'select(.tag == $tag and .object.type == "commit" and
    .verification.verified == true and .verification.reason == "valid") |
    .object.sha | select(test("^[0-9a-f]{40}$"))')
report=sysml-validation.json
report_digest=$(gh api "repos/$repo/releases/tags/$tag" |
  jq -er --arg tag "$tag" --arg name "$report" '
    select(.tag_name == $tag and .draft == false and .prerelease == false and .published_at != null) |
    [.assets[] | select(.name == $name and .state == "uploaded")] |
    select(length == 1) | .[0].digest | select(test("^sha256:[0-9a-f]{64}$"))')

gh release download "$tag" --repo "$repo" --pattern "$report" --dir "$scratch"
printf '%s  %s\n' "${report_digest#sha256:}" "$scratch/$report" | sha256sum --check
gh attestation verify "$scratch/$report" --repo "$repo" \
  --signer-workflow "$repo/.github/workflows/release.yml" \
  --source-ref "refs/tags/$tag" --source-digest "$revision" \
  --predicate-type https://slsa.dev/provenance/v1

image="$scratch/standards-badge.svg"
provenance="$scratch/standards-badge-provenance.json"
python3 -B "$release_dir/evidence.py" stable-badge "$scratch/$report" "$revision" "$tag" "$image"
image_digest=$(sha256sum "$image" | cut -d ' ' -f1)
jq -n --arg tag "$tag" --arg revision "$revision" \
  --arg report "https://github.com/$repo/releases/download/$tag/$report" \
  --arg reportDigest "$report_digest" --arg imageDigest "sha256:$image_digest" \
  '{schemaVersion: 1, tag: $tag, revision: $revision, report: $report,
    reportDigest: $reportDigest, imageDigest: $imageDigest}' >"$provenance"

same_published_file() {
  local name=$1 ref=$2 local_file=$3
  local published
  published=$(gh api "repos/$repo/contents/$name?ref=$ref" --jq .content 2>/dev/null) || return 1
  cmp -s "$local_file" <(printf '%s' "$published" | base64 -d)
}

for attempt in 1 2 3; do
  head=$(gh api "repos/$repo/git/ref/heads/screenshots" --jq .object.sha)
  [[ "$head" =~ ^[0-9a-f]{40}$ ]]
  current=$(stable_tag)
  if [[ "$current" != "$tag" ]]; then
    echo 'A newer stable release superseded this badge.'
    exit 0
  fi
  if same_published_file standards-badge-provenance.json "$head" "$provenance" &&
    same_published_file standards-badge.svg "$head" "$image"; then
    echo "The standards badge for $tag is already published."
    exit 0
  fi

  current=$(stable_tag)
  if [[ "$current" != "$tag" ]]; then
    echo 'A newer stable release superseded this badge.'
    exit 0
  fi
  # Compare and swap so the screenshot publisher cannot lose its updates.
  if jq -n --arg repo "$repo" --arg head "$head" --arg tag "$tag" \
    --rawfile image <(base64 -w0 "$image") --rawfile provenance <(base64 -w0 "$provenance") \
    '{
      query: "mutation($input: CreateCommitOnBranchInput!) { createCommitOnBranch(input: $input) { commit { url } } }",
      variables: {input: {
        branch: {repositoryNameWithOwner: $repo, branchName: "screenshots"},
        expectedHeadOid: $head,
        message: {headline: ("docs: publish stable standards badge for " + $tag)},
        fileChanges: {additions: [
          {path: "standards-badge.svg", contents: $image},
          {path: "standards-badge-provenance.json", contents: $provenance}
        ]}
      }}
    }' | gh api graphql --input - --jq .data.createCommitOnBranch.commit.url; then
    exit 0
  fi
done
exit 1
