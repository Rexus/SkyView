#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -eo pipefail

if [[ $# != 1 || -z "${ROS_DOMAIN_ID:-}" ]]; then
  printf '%s\n' 'Set ROS_DOMAIN_ID and pass a new results directory.' >&2
  exit 2
fi

reference=$(cd "$(dirname "$0")/.." && pwd)
packages="$reference/generated/aac/ros2"
launch_package=tabletop_arm_simulation
if [[ ! -r "$packages/$launch_package/package.xml" || ! -r /opt/ros/jazzy/setup.bash ]]; then
  printf '%s\n' 'Generate the simulation packages and use the ROS 2 Jazzy underlay.' >&2
  exit 2
fi

mkdir -- "$1"
results=$(cd "$1" && pwd)
launch_pid=
stop_launch() {
  if [[ -n "$launch_pid" ]]; then
    local code=0
    kill -INT "$launch_pid" 2>/dev/null || true
    wait "$launch_pid" || code=$?
    printf '%s\n' "$code" >"$results/launch-exit"
    launch_pid=
  fi
}
finish() {
  local status=$?
  stop_launch
  printf '%s\n' "$status" >"$results/status"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

mkdir -- "$results/source"
cp -R -- "$packages"/* "$results/source/"
source /opt/ros/jazzy/setup.bash
export ROS_AUTOMATIC_DISCOVERY_RANGE=LOCALHOST RMW_IMPLEMENTATION=rmw_fastrtps_cpp
export ROS_LOG_DIR="$results/ros-log"
unset ROS_STATIC_PEERS
export MAKEFLAGS=-j2 CMAKE_BUILD_PARALLEL_LEVEL=2

colcon --log-base "$results/colcon-log" build \
  --base-paths "$results/source" --build-base "$results/build" \
  --install-base "$results/install" --executor sequential \
  --cmake-args -DCMAKE_BUILD_TYPE=Release >"$results/build.log" 2>&1
source "$results/install/local_setup.bash"

timeout --signal=INT --kill-after=8s 75s ros2 launch "$launch_package" "$launch_package.launch.py" \
  >"$results/launch.log" 2>&1 &
launch_pid=$!
printf '%s\n' /arm_controller /operator_console >"$results/expected-nodes.txt"
deadline=$((SECONDS + 30))
until [[ -f "$results/nodes.txt" ]] && cmp -s "$results/expected-nodes.txt" "$results/nodes.txt"; do
  if (( SECONDS >= deadline )) || ! kill -0 "$launch_pid" 2>/dev/null; then
    printf '%s\n' 'Both generated simulation nodes did not become visible.' >&2
    exit 1
  fi
  timeout -k 2s 5s ros2 node list --no-daemon --spin-time 1 >"$results/nodes.txt" 2>"$results/discovery.log"
done

stop_launch
if [[ $(grep -c 'Generated simulation skeleton ready' "$results/launch.log") != 2 ]]; then
  printf '%s\n' 'The generated executables did not both report readiness.' >&2
  exit 1
fi
timeout -k 2s 5s ros2 node list --no-daemon --spin-time 1 >"$results/nodes-after-shutdown.txt" 2>"$results/shutdown.log"
test ! -s "$results/nodes-after-shutdown.txt"
