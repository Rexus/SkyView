#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
umask 077

if [[ $# != 1 ]]; then
  printf '%s\n' 'Pass a new results directory and set SKYVIEW_BIN if SkyView is outside PATH.' >&2
  exit 2
fi
skyview=${SKYVIEW_BIN:-skyview}
reference=$(cd "$(dirname "$0")/.." && pwd)
mkdir -- "$1"
results=$(cd "$1" && pwd)
project="$results/project"
mkdir -- "$project"
cp -R -- "$reference/models" "$reference/src" "$reference/.skyview.methodology.json" \
  "$reference/.skyview.project.json" "$reference/skyview.standards.json" "$project/"

repo() { local command=$1; shift; "$skyview" repo "$command" -project-dir "$project" -ros2-simulation "$@"; }
hash_developer() { (cd "$project" && find src -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum); }
hash_developer >"$results/developer-before.sha256"
repo generate -apply >"$results/initial-generation.json"
repo verify >"$results/initial-verification.json"
test "$(jq -r '.passed' "$results/initial-verification.json")" = true
service=ros2/tabletop_arm_interfaces/srv/QueryStatus.srv
cp -- "$project/generated/aac/$service" "$results/QueryStatus-original.srv"
test "$(grep -c '^int64 sample_counter$' "$results/QueryStatus-original.srv" || true)" = 0

python3 -B - "$project/models/ArmContracts.sysml" <<'PY'
from pathlib import Path
import sys

source = Path(sys.argv[1])
before = source.read_bytes()
newline = b"\r\n" if b"\r\n" in before else b"\n"
needle = b"        attribute ready : Boolean [1];" + newline
assert before.count(needle) == 1, "Expected one status-response field site"
source.write_bytes(before.replace(needle, needle + b"        attribute sample_counter : Integer [1];" + newline))
PY
if repo verify >"$results/stale-verification.json" 2>"$results/stale-verification.stderr"; then
  printf '%s\n' 'Verification unexpectedly accepted the old status-service schema.' >&2
  exit 1
fi
jq -e '.passed == false and .nativeValidation == "passed" and .artifactState.state == "drift" and
  any(.rosFindings[]; .rule == "ros-interface-field-count" and
    .interface == "tabletop_arm_interfaces/srv/QueryStatus")' "$results/stale-verification.json"
repo sync >"$results/sync-preview.json"
jq -e '.canSync == true and .applied == false' "$results/sync-preview.json"
cmp -- "$project/generated/aac/$service" "$results/QueryStatus-original.srv"
repo sync -apply >"$results/sync-applied.json"
jq -e '.applied == true and .state == "current"' "$results/sync-applied.json"
backup=$(jq -er '.backupPath | select(test("^generated/[.]skyview-aac-[a-z0-9]+/previous$"))' "$results/sync-applied.json")
cmp -- "$project/$backup/$service" "$results/QueryStatus-original.srv"
grep -Fx -- 'int64 sample_counter' "$project/generated/aac/$service"
repo verify >"$results/regenerated-verification.json"
jq -e '.passed == true and .architectureConformance == "passed"' "$results/regenerated-verification.json"
repo sync -apply >"$results/repeat-sync.json"
jq -e '.state == "current" and .applied == false' "$results/repeat-sync.json"
hash_developer >"$results/developer-after.sha256"
cmp -- "$results/developer-before.sha256" "$results/developer-after.sha256"
