#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 || $1 != /* ]]; then
  echo 'Usage: rescan-stable-image.sh ABSOLUTE_REPORT_PATH' >&2
  exit 2
fi

repository=Rexus/SkyView
image=ghcr.io/rexus/skyview
tag=$(gh release view --repo "$repository" --json tagName --jq .tagName)
if [[ ! "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo 'Could not identify the latest stable SkyView release.' >&2
  exit 1
fi

digest=$(docker buildx imagetools inspect "$image:$tag" --format '{{json .Manifest}}' | jq -er .digest)
if [[ ! "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo 'Could not resolve the stable image to a registry digest.' >&2
  exit 1
fi
reference="$image@$digest"
printf 'Rechecking %s at %s\n' "$tag" "$reference"
gh attestation verify "oci://$reference" --repo "$repository" \
  --signer-workflow "$repository/.github/workflows/release.yml" --source-ref "refs/tags/$tag"

unset GH_TOKEN GITHUB_TOKEN
scan_status=0
bash "$(dirname "$0")/scan-container.sh" image "$reference" "$1" --native-runtime || scan_status=$?
if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  result=passed
  if (( scan_status != 0 )); then result=failed; fi
  printf 'Stable image %s (%s) — high/critical vulnerability check %s.\n' "$tag" "$digest" "$result" \
    >> "$GITHUB_STEP_SUMMARY"
fi
exit "$scan_status"
