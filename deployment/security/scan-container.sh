#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 3 || $# -gt 4 || ( $1 != image && $1 != archive ) ||
      ( $# == 4 && $4 != --native-runtime ) ]]; then
  echo 'Usage: scan-container.sh image|archive TARGET ABSOLUTE_REPORT_PATH [--native-runtime]' >&2
  exit 2
fi

mode=$1
target=$2
report=$3
native_runtime=false
if [[ $# == 4 ]]; then native_runtime=true; fi
if [[ $report != /* || ( $mode == archive && $target != /* ) ]]; then
  echo 'Use absolute paths for the report and any image archive.' >&2
  exit 2
fi
mkdir -p "$(dirname "$report")"
policy="$(cd "$(dirname "$0")" && pwd)/container-report.jq"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
cd "$scratch"

archive=trivy_0.77.0_Linux-64bit.tar.gz
curl --silent --show-error --fail --location --retry 3 --proto '=https' --proto-redir '=https' \
  "https://github.com/aquasecurity/trivy/releases/download/v0.77.0/$archive" -o "$archive"
printf 'c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6  %s\n' "$archive" | sha256sum --check
tar -xzf "$archive" trivy

if [[ $mode == archive ]]; then
  source_args=(--input "$target")
else
  source_args=(--image-src docker,remote "$target")
fi
status=0
./trivy image --disable-telemetry --skip-version-check --scanners vuln --severity HIGH,CRITICAL \
  --ignorefile /dev/null --exit-code 1 --format json --output findings.json "${source_args[@]}" || status=$?
if [[ ! -s findings.json ]]; then
  echo 'Container vulnerability check did not produce a complete report.' >&2
  exit 1
fi
cp -- findings.json "$report"
if (( status != 0 )) || ! jq -e --argjson native_runtime "$native_runtime" -f "$policy" "$report" >/dev/null; then
  echo 'Container vulnerability check failed. Review the report privately.' >&2
  exit 1
fi
