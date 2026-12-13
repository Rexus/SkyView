# Tabletop robot arm

This Architecture as Code reference models a two-node ROS 2 bench with one simulated joint.
Open [System overall](models/TabletopRobotArm.sysml) in SkyView to follow the Python operator
console, C++ controller and their shared runtime. The controller owns the in-memory joint. The
[interface model](models/ArmContracts.sysml) defines the typed state topic, status service and
move action. The console uses conjugated ports to express the corresponding subscriber and
client roles. [Verification](models/ArmVerification.sysml) defines checks for the selected
interfaces, the out-of-range goal and the simulation boundary.

## Validate and inspect

From the repository root, use a SkyView build with the installed formal 2026-04 standards bundle.

```sh
skyview repo validate -project-dir examples/architecture-robot-arm
skyview repo contract -project-dir examples/architecture-robot-arm
```

The project uses Unrestricted SysML. Its dependency record pins SkyViewAaC 1.0.0 separately from
the formal standards bundle. The [vendored library](models/libraries/SkyViewAaC.sysml) includes its
[license](models/libraries/LICENSE) and [notice](models/libraries/NOTICE). References to the
`v0.16.0` source identify the intended signed release. The exact local library bytes are pinned
for development before that release exists.

Review the ROS 2 interface generation plan, apply it in a working copy, then check the published
interfaces. These commands produce and verify the ROS package with the model's message, service
and action definitions.

```sh
skyview repo generate -project-dir examples/architecture-robot-arm -ros2-interfaces
skyview repo generate -project-dir examples/architecture-robot-arm -ros2-interfaces -apply
skyview repo verify -project-dir examples/architecture-robot-arm -ros2-interfaces
```

The hand-maintained [C++ controller](src/tabletop_arm_controller/) and
[Python console](src/tabletop_arm_console/) consume this package. The launch file starts the
virtual controller and a console that requests one fixture move. The default run is simulation-only.

Use `-ros2-simulation` in place of `-ros2-interfaces` to generate the interface package, C++ and
Python node skeletons, and the `tabletop_arm_simulation` launch package. The native Node and
Implementation annotations select each package, node name and executable. The two native
allocations select one local launch package. Review the plan before applying it. If the working
copy already has interface-only output, use `repo sync -ros2-simulation` and then
`repo sync -ros2-simulation -apply` to retain a backup of the published interfaces.

```sh
skyview repo generate -project-dir examples/architecture-robot-arm -ros2-simulation
skyview repo generate -project-dir examples/architecture-robot-arm -ros2-simulation -apply
skyview repo verify -project-dir examples/architecture-robot-arm -ros2-simulation
```

The generated skeletons exercise process startup and ROS discovery. Build them in a separate
colcon workspace because the developer implementations use the same modeled package names. The
authored virtual bench exercises topic, service and action contracts with the real console and
controller. `ros2-simulation.json` records the selected nodes and resolved allocation identities.

## Build and exercise the virtual bench

Use the official ROS 2 Jazzy Jalisco `jazzy-ros-base-noble` Linux image by verified
architecture-specific OCI manifest digest. Check the selected image for the ROS 2 underlay, C++
tools, Python and colcon before building. Review its dependency inventory and notices before
redistributing it.
The [source license](LICENSE) covers the original controller, console, model and tests.
[Jazzy platform support](https://github.com/ros2/ros2_documentation/blob/jazzy/source/Releases/Release-Jazzy-Jalisco.rst) ·
[Official image definition](https://github.com/docker-library/official-images/blob/master/library/ros) ·
[Custom interfaces](https://github.com/ros2/ros2_documentation/blob/jazzy/source/Tutorials/Beginner-Client-Libraries/Custom-ROS2-Interfaces.rst) ·
[Actions](https://github.com/ros2/ros2_documentation/blob/jazzy/source/Tutorials/Intermediate/Creating-an-Action.rst)

After generating and verifying the interfaces on the Linux development host, run the integration
check with the already acquired Linux amd64 image. Use a working copy on the Linux filesystem.
From the repository root:

```sh
ROS_IMAGE=docker.io/library/ros@sha256:313e3181d9a2c5251c0dc5fa1abef400c40fd61321302b1b3b649ef3e2f77dcb
reference="$(realpath examples/architecture-robot-arm)"
evidence="$(mktemp -d)"
podman run --rm --platform linux/amd64 --pull=never --network=none --userns=keep-id \
  --cpus=2 --memory=3g -e ROS_DOMAIN_ID=57 \
  -v "$reference:/reference:ro,Z" -v "$evidence:/evidence:Z" \
  "$ROS_IMAGE" bash /reference/tests/run-integration.sh /evidence/run
```

Run the generated-package smoke check in a separate local ROS domain after applying the
simulation plan. It builds only generated packages, observes both ROS nodes, then confirms
that they disappear after shutdown. [Jazzy direct discovery](https://github.com/ros2/ros2cli/blob/jazzy/ros2cli/ros2cli/node/direct.py)

```sh
podman run --rm --platform linux/amd64 --pull=never --network=none --userns=keep-id \
  --cpus=2 --memory=3g -e ROS_DOMAIN_ID=56 \
  -v "$reference:/reference:ro,Z" -v "$evidence:/evidence:Z" \
  "$ROS_IMAGE" bash /reference/tests/run-generated-simulation.sh /evidence/skeletons
```

The virtual-bench test uses the in-memory joint in a local ROS domain. It stages the build under the results
directory, starts the controller and observes the running graph with an independent Python
client. It checks topic samples, the status request and response, action feedback and completion,
and rejection of both signs of out-of-range goal with the settled position preserved. The
[verification cases](models/ArmVerification.sysml) define the acceptance conditions. The
results directory retains tool and package information, logs and observed payloads.

Exercise a modeled change in a disposable copy with `bash tests/check-regeneration.sh <new-results>`
from this example directory. The script adds a status-response field, verifies that the old
service schema is rejected, syncs the regenerated package and checks both the backup and
the developer source hashes. For the runtime drift control, change the status endpoint in a
disposable copy of the controller and require the same integration check to fail during discovery.
Keep the native snapshot, image digest and runtime observations with the results.
[ROS 2 integration testing](https://github.com/ros2/ros2_documentation/blob/jazzy/source/Tutorials/Intermediate/Testing/Integration.rst)

## Direct dependency licenses

The runtime test uses programs installed in the selected image. The test records the installed
package versions in `packages.tsv` for the image's transitive license review.

| Dependency | Upstream license |
| --- | --- |
| [rclcpp][rclcpp] and [rclcpp_action][rclcpp-action] | Apache-2.0 |
| [rclpy][rclpy], [action_msgs][action-msgs], [launch][launch] and [launch_ros][launch-ros] | Apache-2.0 |
| [ament_cmake][ament], [rosidl_defaults][rosidl] and [colcon][colcon] | Apache-2.0 |
| [Fast DDS][fast-dds] and [rmw_fastrtps][rmw] | Apache-2.0 |
| [setuptools][setuptools] | MIT |

[rclcpp]: https://github.com/ros2/rclcpp/blob/jazzy/rclcpp/package.xml
[rclcpp-action]: https://github.com/ros2/rclcpp/blob/jazzy/rclcpp_action/package.xml
[rclpy]: https://github.com/ros2/rclpy/blob/jazzy/rclpy/package.xml
[action-msgs]: https://github.com/ros2/rcl_interfaces/blob/jazzy/action_msgs/package.xml
[launch]: https://github.com/ros2/launch/blob/jazzy/launch/package.xml
[launch-ros]: https://github.com/ros2/launch_ros/blob/jazzy/launch_ros/package.xml
[ament]: https://github.com/ament/ament_cmake/blob/jazzy/LICENSE
[rosidl]: https://github.com/ros2/rosidl_defaults/blob/jazzy/rosidl_default_generators/package.xml
[colcon]: https://github.com/colcon/colcon-core/blob/master/LICENSE
[fast-dds]: https://github.com/eProsima/Fast-DDS/blob/master/LICENSE
[rmw]: https://github.com/ros2/rmw_fastrtps/blob/jazzy/rmw_fastrtps_cpp/package.xml
[setuptools]: https://github.com/pypa/setuptools/blob/main/LICENSE
