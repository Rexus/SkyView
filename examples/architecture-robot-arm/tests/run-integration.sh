#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -eo pipefail

if [[ $# != 1 || -z "${ROS_DOMAIN_ID:-}" ]]; then
  printf '%s\n' 'Set ROS_DOMAIN_ID for this run and pass a new results directory.' >&2
  exit 2
fi

reference=$(cd "$(dirname "$0")/.." && pwd)
interfaces="$reference/generated/aac/ros2/tabletop_arm_interfaces"
if [[ ! -r "$interfaces/package.xml" || ! -r /opt/ros/jazzy/setup.bash ]]; then
  printf '%s\n' 'The test requires the generated interfaces and the ROS 2 Jazzy underlay.' >&2
  exit 2
fi

mkdir -- "$1"
results=$(cd "$1" && pwd)
launch_pid=
finish() {
  local status=$?
  if [[ -n "$launch_pid" ]]; then
    kill -TERM "$launch_pid" 2>/dev/null || true
    wait "$launch_pid" 2>/dev/null || true
  fi
  printf '%s\n' "$status" >"$results/status"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

mkdir -- "$results/source"
cp -R -- "$reference"/src/* "$interfaces" "$results/source/"
source /opt/ros/jazzy/setup.bash
export RMW_IMPLEMENTATION=rmw_fastrtps_cpp
export ROS_AUTOMATIC_DISCOVERY_RANGE=LOCALHOST
export ROS_LOG_DIR="$results/ros-log"
unset ROS_STATIC_PEERS
export MAKEFLAGS=-j2 CMAKE_BUILD_PARALLEL_LEVEL=2

{
  printf 'ROS_DISTRO=%s\nROS_DOMAIN_ID=%s\nRMW_IMPLEMENTATION=%s\n' \
    "$ROS_DISTRO" "$ROS_DOMAIN_ID" "$RMW_IMPLEMENTATION"
  cmake --version
  c++ --version
  python3 --version
} >"$results/tools.txt"
dpkg-query -W -f='${binary:Package}\t${Version}\n' | LC_ALL=C sort >"$results/packages.tsv"

colcon --log-base "$results/colcon-log" build \
  --base-paths "$results/source" --build-base "$results/build" \
  --install-base "$results/install" --executor sequential \
  --cmake-args -DCMAKE_BUILD_TYPE=Release >"$results/build.log" 2>&1
source "$results/install/local_setup.bash"

timeout --signal=INT --kill-after=8s 90s ros2 launch \
  tabletop_arm_console simulation.launch.py run_console:=false >"$results/launch.log" 2>&1 &
launch_pid=$!
timeout --signal=INT --kill-after=5s 50s ros2 run \
  tabletop_arm_console verify_virtual_bench >"$results/observations.json" 2>"$results/check.log"
