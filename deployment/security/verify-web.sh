#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 2 || ! -x $1 || $2 != /* ]]; then
  echo 'Usage: verify-web.sh SKYVIEW_BINARY ABSOLUTE_REPORT_DIRECTORY' >&2
  exit 2
fi

binary=$(realpath "$1")
reports=$2
engine=${CONTAINER_ENGINE:-podman}
script_dir=$(dirname "$(realpath "$0")")
image=ghcr.io/zaproxy/zaproxy@sha256:5ca82326d46caeb263d64ace43af453219ba1c86375017d079b315680e24e2d7
scratch=$(mktemp -d)
app_pid=
ingress_pid=
phase='preparing the temporary workspace'
cleanup() {
  local status=$? pid
  for pid in "$ingress_pid" "$app_pid"; do
    [[ -n $pid ]] || continue
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
  rm -rf -- "$scratch"
  if (( status != 0 )); then
    printf 'SkyView HTTPS check stopped during %s.\n' "$phase" >&2
  fi
  exit "$status"
}
trap cleanup EXIT

umask 077
mkdir -p "$reports" "$scratch/workspace"
rm -f -- "$reports/anonymous.json" "$reports/authenticated.json"
password=$(openssl rand -hex 24)
printf '[{"name":"root","password":"%s"}]\n' "$password" >"$scratch/accounts.json"
auth=$(printf 'root:%s' "$password" | base64 --wrap=0)
base=https://127.0.0.1:18100
phase='starting the test server'
loopback=(curl --disable --silent --show-error --noproxy '*')
: >"$scratch/app.log"
SKYVIEW_TRANSPORT=proxy SKYVIEW_ACCOUNTS_FILE="$scratch/accounts.json" SKYVIEW_PUBLIC_URL="$base" SKYVIEW_SYSML_PROFILES= \
  SKYVIEW_SYSML_HOME="$scratch/uninstalled-standards" \
  "$binary" -mode multi-user -addr 127.0.0.1:0 -base-path / -workspace "$scratch/workspace" >"$scratch/app.log" 2>&1 &
app_pid=$!
ready=false
for _ in {1..30}; do
  kill -0 "$app_pid"
  backend=$(sed -n 's/^  listening on //p' "$scratch/app.log")
  if [[ $backend =~ ^http://127\.0\.0\.1:[0-9]+$ ]] &&
    "${loopback[@]}" --max-time 2 --fail "$backend/api/health" >/dev/null 2>&1; then
    ready=true
    break
  fi
  sleep 1
done
[[ $ready == true ]]
phase='validating the temporary HTTPS ingress'
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=SkyView loopback QA' \
  -addext 'subjectAltName=IP:127.0.0.1' -keyout "$scratch/key.pem" -out "$scratch/cert.pem" >"$scratch/cert.log" 2>&1
node "$script_dir/loopback-ingress.mjs" "$backend" "$scratch/cert.pem" "$scratch/key.pem" >"$scratch/ingress.log" 2>&1 &
ingress_pid=$!
https=("${loopback[@]}" --cacert "$scratch/cert.pem")
"${https[@]}" --retry 5 --retry-connrefused --fail "$base/api/health" >/dev/null
kill -0 "$ingress_pid"
[[ $("${https[@]}" --output /dev/null --write-out '%{http_code}' "$base/") == 401 ]]
"${https[@]}" --fail --header "Authorization: Basic $auth" "$base/api/projects" >/dev/null

phase='pulling the pinned scanner image'
"$engine" pull "$image" >/dev/null
# A host UID with no account in the image can leave Java with an unwritable
# home directory even when HOME is set for the shell.
options=(run --rm --network host --user "$(id -u):$(id -g)" -v "$reports:/zap/wrk:Z"
  -e HOME=/tmp -e JAVA_TOOL_OPTIONS=-Duser.home=/tmp)
if [[ $engine == podman ]]; then
  options+=(--userns=keep-id)
fi
phase='running the anonymous scan'
"$engine" "${options[@]}" "$image" zap-baseline.py -t "$base" -P 18101 -m 1 -I -J anonymous.json
phase='running the authenticated scan'
"$engine" "${options[@]}" -e ZAP_AUTH_HEADER_SITE=127.0.0.1 -e "ZAP_AUTH_HEADER_VALUE=Basic $auth" \
  "$image" zap-baseline.py -t "$base" -P 18101 -m 1 -I -J authenticated.json

phase='checking the scan reports'
for kind in anonymous authenticated; do
  expected_status=insight.code.4xx
  if [[ $kind == authenticated ]]; then
    expected_status=insight.code.2xx
  fi
  if ! jq -e --arg base "$base" --arg status "$expected_status" '
      any(.site[]?; .["@name"] == $base) and
      any(.insights[]?; .site == $base and .key == $status and (.statistic | tonumber) > 0) and
      ([.site[].alerts[]? | select((.riskcode | tonumber) >= 3)] | length == 0)
    ' "$reports/$kind.json" >/dev/null; then
    echo 'The passive web scan did not pass. Review the report privately.' >&2
    exit 1
  fi
done
