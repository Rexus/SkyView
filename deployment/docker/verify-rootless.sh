#!/usr/bin/env bash
set -euo pipefail

previous=${1:-ghcr.io/rexus/skyview:v0.5.0}
updated=${2:-ghcr.io/rexus/skyview:v0.8.0}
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

tls_options=()
request() {
  curl --noproxy '*' "${tls_options[@]}" "$@"
}

wait_ready() {
  local network=${1:-published} inside host scheme
  for _ in {1..30}; do
    inside=$(podman logs "$name" 2>/dev/null | sed -n 's/^  listening on //p' | tail -n 1)
    scheme=${inside%%://*}
    if [[ $network == host ]]; then
      host=${inside#*://}
    else
      host=$(podman port "$name" 8080/tcp)
    fi
    case "$scheme" in
      https)
        if ! podman cp "$name:/data/.skyview/tls/certificate.pem" "$scratch/server-certificate.pem"; then
          sleep 1
          continue
        fi
        tls_options=(--cacert "$scratch/server-certificate.pem")
        ;;
      http) tls_options=() ;;
      *) sleep 1; continue ;;
    esac
    if [[ $host =~ ^127\.0\.0\.1:[0-9]+$ ]] &&
      request -fsS --max-time 2 "$scheme://$host/api/health" 2>/dev/null | jq -e '.status == "ok"' >/dev/null; then
      base="$scheme://$host"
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
  request -fsS "$base/api/about" | jq -e '.mode == "single-user"' >/dev/null
}

state='package Persisted;'
check_state() {
  request -fsS "$base/api/files/Persisted.sysml" | jq -e --arg c "$state" '.content == $c' >/dev/null
}

podman volume create "$volume" >/dev/null
run "$volume" "$previous"
check_mode
request -fsS "$base/api/files" --json '{"name":"Persisted.sysml","content":"package Persisted;"}' >/dev/null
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
revision=$(request -fsS "$mounted" | jq -er '.revision')
edited='package Mounted { part edited; }'
request -fsS -X PUT -H "If-Match: $revision" --json '{"content":"package Mounted { part edited; }"}' "$mounted" >/dev/null
[[ $(cat "$scratch/project/Mounted.sysml") == "$edited" ]]
[[ $(stat -c '%u' "$scratch/project/Mounted.sysml") == "$(id -u)" ]]

podman stop "$name" >/dev/null
podman start "$name" >/dev/null
wait_ready
check_state
request -fsS "$base/api/projects/local-mounted/files/Mounted.sysml" | jq -e --arg c "$edited" '.content == $c' >/dev/null
podman stop "$name" >/dev/null
podman rm "$name" >/dev/null
podman volume create "$volume-restored" >/dev/null
podman volume import "$volume-restored" "$scratch/workspace.tar"
run "$volume-restored" "$updated"
check_state
podman rm -f "$name" >/dev/null

mkdir -p "$scratch/approved/Cart" "$scratch/read-only/Frozen"
printf 'package Picker;' > "$scratch/approved/Cart/Picker.sysml"
printf 'package Frozen;' > "$scratch/read-only/Frozen/Frozen.sysml"
ln -s /data "$scratch/approved/outside"

if timeout 10s podman run --rm "$updated" -addr 127.0.0.1:0 -local-folder-approvals >"$scratch/approval-flag.log" 2>&1; then
  echo 'The container accepted native local folder approvals.' >&2
  exit 1
fi
grep -q 'requires a native single-user build' "$scratch/approval-flag.log"
if podman run --rm "$updated" local-folder authorize -workspace /data -name unsafe -directory /app >"$scratch/approval-cli.log" 2>&1; then
  echo 'The container published a native local folder approval.' >&2
  exit 1
fi
grep -q 'disabled in this container build' "$scratch/approval-cli.log"

run_picker() {
  podman run -d --name "$name" --network host --userns=keep-id:uid=65532,gid=65532 --user 65532:65532 \
    -v "$volume-restored:/data:U" -v "$scratch/approved:/projects:Z" \
    -v "$scratch/read-only:/reference:Z,ro" "$updated" \
    -addr 127.0.0.1:0 -project-root models=/projects -project-root reference=/reference >/dev/null
  wait_ready host
  check_mode
}

run_picker
request -fsS "$base/api/local-folders" | jq -e '.roots == ["models", "reference"] and .localApprovals == false' >/dev/null
request -fsS "$base/api/local-folders?root=models" | jq -e '.folders == ["Cart"]' >/dev/null
request -fsS "$base/api/local-folders?root=reference" | jq -e '.folders == ["Frozen"] and .readOnly == true' >/dev/null
[[ $(request -sS -o /dev/null -w '%{http_code}' "$base/api/local-folders?root=models&path=/data") == 400 ]]
[[ $(request -sS -o /dev/null -w '%{http_code}' "$base/api/local-folders?root=models&path=outside") == 404 ]]
id=$(request -fsS "$base/api/projects/local" --json '{"root":"models","path":"/projects/Cart"}' | jq -er '.id')
frozen=$(request -fsS "$base/api/projects/local" --json '{"root":"reference","path":"Frozen"}' | jq -er '.id')
request -fsS -X PUT --json '{"content":"package Picker { part saved; }"}' \
  "$base/api/projects/$id/files/Picker.sysml" >/dev/null
[[ $(cat "$scratch/approved/Cart/Picker.sysml") == 'package Picker { part saved; }' ]]
[[ $(stat -c '%u' "$scratch/approved/Cart/Picker.sysml") == "$(id -u)" ]]
request -fsS "$base/api/projects/$frozen/files/Frozen.sysml" | jq -e '.content == "package Frozen;"' >/dev/null
if request -fsS -X PUT --json '{"content":"package Updated;"}' \
  "$base/api/projects/$frozen/files/Frozen.sysml" >/dev/null 2>&1; then
  echo 'The read-only mount accepted an edit.' >&2
  exit 1
fi
[[ $(cat "$scratch/read-only/Frozen/Frozen.sysml") == 'package Frozen;' ]]

podman rm -f "$name" >/dev/null
run_picker
check_state
request -fsS "$base/api/projects/$id/files/Picker.sysml" | jq -e '.content == "package Picker { part saved; }"' >/dev/null
request -fsS "$base/api/projects/$id/files/Picker.sysml/history" | jq -e '.revisions | length > 0' >/dev/null
[[ ! -e "$scratch/approved/Cart/.skyview/history" ]]
printf 'Passed rootless upgrade, volume recovery, approved folder access, in-place editing and catalog persistence.\n'
