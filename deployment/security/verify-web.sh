#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 2 || ! -x $1 || $2 != /* ]]; then
  echo 'Usage: verify-web.sh SKYVIEW_BINARY ABSOLUTE_REPORT_DIRECTORY' >&2
  exit 2
fi

binary=$(realpath "$1")
reports=$2
engine=${CONTAINER_ENGINE:-podman}
image=ghcr.io/zaproxy/zaproxy@sha256:5ca82326d46caeb263d64ace43af453219ba1c86375017d079b315680e24e2d7
scratch=$(mktemp -d)
pid=
cleanup() {
  if [[ -n $pid ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT

mkdir -p "$reports" "$scratch/workspace"
password=$(openssl rand -hex 24)
umask 077
printf '[{"name":"root","password":"%s"}]\n' "$password" >"$scratch/accounts.json"
auth=$(printf 'root:%s' "$password" | base64 --wrap=0)
SKYVIEW_ACCOUNTS_FILE="$scratch/accounts.json" SKYVIEW_PUBLIC_URL=https://127.0.0.1 \
  SKYVIEW_SYSML_HOME="$scratch/uninstalled-standards" \
  "$binary" -mode multi-user -addr 127.0.0.1:0 -workspace "$scratch/workspace" >"$scratch/app.log" 2>&1 &
pid=$!
base=
for _ in {1..30}; do
  base=$(sed -n 's/^  listening on //p' "$scratch/app.log")
  if [[ $base =~ ^http://127\.0\.0\.1:[0-9]+$ ]] && curl --silent --fail "$base/api/health" >/dev/null; then
    break
  fi
  sleep 1
done
[[ $base =~ ^http://127\.0\.0\.1:[0-9]+$ ]]
[[ $(curl --silent --output /dev/null --write-out '%{http_code}' "$base/") == 401 ]]
curl --silent --fail --header "Authorization: Basic $auth" "$base/" >/dev/null

"$engine" pull "$image" >/dev/null
options=(run --rm --network host --user "$(id -u):$(id -g)" -v "$reports:/zap/wrk:Z" -e HOME=/tmp)
if [[ $engine == podman ]]; then
  options+=(--userns=keep-id)
fi
"$engine" "${options[@]}" "$image" zap-baseline.py -t "$base" -P 18101 -m 1 -I -J anonymous.json
"$engine" "${options[@]}" -e ZAP_AUTH_HEADER_SITE=127.0.0.1 -e "ZAP_AUTH_HEADER_VALUE=Basic $auth" \
  "$image" zap-baseline.py -t "$base" -P 18101 -m 1 -I -J authenticated.json
