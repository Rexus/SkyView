#!/usr/bin/env bash
set -euo pipefail

previous=${1:-ghcr.io/rexus/skyview:v0.4.0}
updated=${2:-ghcr.io/rexus/skyview:v0.5.0}
[[ $(podman info --format '{{.Host.Security.Rootless}}') == true ]] || {
  echo 'Run this test as a rootless Podman user.' >&2
  exit 1
}
command -v jq >/dev/null
scratch=$(mktemp -d /tmp/skyview-rootless.XXXXXXXX)
name=skyview-rootless-${scratch##*.}
volume=$name
cleanup() {
  podman rm -f "$name" >/dev/null 2>&1 || true
  podman volume rm "$volume" "$volume-restored" >/dev/null 2>&1 || true
  rm -rf -- "$scratch"
}
trap cleanup EXIT

wait_ready() {
  local host
  host=$(podman port "$name" 8080/tcp)
  [[ $host == 127.0.0.1:* ]]
  base="http://$host"
  for _ in {1..30}; do
    if curl -fsS --max-time 2 "$base/api/health" 2>/dev/null | jq -e '.status == "ok"' >/dev/null; then
      return
    fi
    sleep 1
  done
  podman logs "$name" >&2
  return 1
}

run() {
  local storage=$1
  shift
  podman run -d --name "$name" --userns=keep-id:uid=65532,gid=65532 --user 65532:65532 \
    -p 127.0.0.1::8080 -v "$storage:/data:U" "$@" >/dev/null
  wait_ready
}

check_mode() {
  [[ $(podman exec "$name" id -u) == 65532 ]]
  curl -fsS "$base/api/about" | jq -e '.mode == "single-user"' >/dev/null
}

state='package Persisted;'
check_state() {
  curl -fsS "$base/api/files/Persisted.sysml" | jq -e --arg c "$state" '.content == $c' >/dev/null
}

podman volume create "$volume" >/dev/null
run "$volume" "$previous"
check_mode
curl -fsS "$base/api/files" --json '{"name":"Persisted.sysml","content":"package Persisted;"}' >/dev/null
podman stop "$name" >/dev/null
podman start "$name" >/dev/null
wait_ready
check_state

podman stop "$name" >/dev/null
podman volume export --output "$scratch/workspace.tar" "$volume"
podman rm "$name" >/dev/null
mkdir "$scratch/project"
printf 'package Mounted;' > "$scratch/project/Mounted.sysml"
run "$volume" -v "$scratch/project:/projects/mounted:Z" "$updated" -project mounted=/projects/mounted
check_mode
check_state

mounted="$base/api/projects/local-mounted/files/Mounted.sysml"
revision=$(curl -fsS "$mounted" | jq -er '.revision')
edited='package Mounted { part edited; }'
curl -fsS -X PUT -H "If-Match: $revision" --json '{"content":"package Mounted { part edited; }"}' "$mounted" >/dev/null
[[ $(cat "$scratch/project/Mounted.sysml") == "$edited" ]]
[[ $(stat -c '%u' "$scratch/project/Mounted.sysml") == "$(id -u)" ]]

podman stop "$name" >/dev/null
podman start "$name" >/dev/null
wait_ready
check_state
curl -fsS "$base/api/projects/local-mounted/files/Mounted.sysml" | jq -e --arg c "$edited" '.content == $c' >/dev/null
podman stop "$name" >/dev/null
podman rm "$name" >/dev/null
podman volume create "$volume-restored" >/dev/null
podman volume import "$volume-restored" "$scratch/workspace.tar"
run "$volume-restored" "$updated"
check_state
printf 'Passed rootless startup, restart, image upgrade, host project editing and volume recovery.\n'
