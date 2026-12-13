// SPDX-License-Identifier: MIT

package RobotArmRealization {
    private import SkyViewAaC::Core::*;

    item def JointCommand;
    item def JointState;

    port def ArmCommand {
        in item command : JointCommand;
        out item armState : JointState;
    }

    part controller {
        @Implementation {
            'language' = ImplementationLanguage::cpp;
            module = "arm_controller";
            sourcePath = "src/arm_controller";
            buildTarget = "arm_controller_node";
        }
        @SkyViewAaC::Cpp::Target {
            publicHeader = "src/arm_controller/include/arm/controller.hpp";
            buildFile = "src/arm_controller/CMakeLists.txt";
        }
        @SkyViewAaC::ROS2::Node {
            packageName = "arm_controller";
            nodeName = "arm_controller_node";
            callbackGroup = "motion_control";
        }

        port command : ArmCommand {
            @InterfaceBinding {
                protocol = InterfaceProtocol::ros2Action;
                endpoint = "/arm/move";
                contractPath = "contracts/MoveArm.action";
            }
        }
    }

    part controlComputer;
    allocation controlDeployment allocate controller to controlComputer {
        @Deployment {
            runtime = DeploymentRuntime::ros2;
            target = "arm-cell";
        }
    }
}
