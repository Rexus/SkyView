// SPDX-License-Identifier: MIT

package TabletopRobotArm {
    doc /* A simulated tabletop joint lets an operator exercise a joint-state topic, a status
        service and a motion action in an isolated ROS 2 process network. The virtual joint
        is an in-process fixture at the controller boundary. */
    private import ScalarValues::*;
    private import ArmContracts::*;
    private import SkyViewAaC::Core::*;

    part def Operator {
        doc /* Select a fixture move, check readiness and observe virtual joint state. */
    }
    part def OperatorConsole {
        doc /* Python client for the selected bench interfaces. */
        @Implementation {
            'language' = ImplementationLanguage::python;
            module = "tabletop_arm_console";
            sourcePath = "src/tabletop_arm_console";
            buildTarget = "operator_console";
        }
        @SkyViewAaC::ROS2::Node {
            packageName = "tabletop_arm_console";
            nodeName = "operator_console";
        }
        port jointState : ~StatePublisher;
        port status : ~StatusServer;
        port move : ~MoveServer;
    }
    part def VirtualJoint {
        doc /* In-memory position of one simulated joint. A fixture step updates the numeric
            state and supplies feedback to the controller. No device interface exists in this model. */
        attribute positionMrad : Integer;
    }
    part def Controller {
        doc /* C++ node owns the virtual joint and accepts goals only within the modelled range. */
        @Implementation {
            'language' = ImplementationLanguage::cpp;
            module = "tabletop_arm_controller";
            sourcePath = "src/tabletop_arm_controller";
            buildTarget = "arm_controller";
        }
        @SkyViewAaC::ROS2::Node {
            packageName = "tabletop_arm_controller";
            nodeName = "arm_controller";
        }
        attribute maximumTargetMagnitudeMrad : Integer = 1000;
        part simulator : VirtualJoint;

        port jointState : StatePublisher {
            @InterfaceBinding {
                protocol = InterfaceProtocol::ros2Topic;
                endpoint = "/tabletop_arm/joint_state";
                contractPath = "generated/aac/ros2/tabletop_arm_interfaces/msg/JointState.msg";
            }
        }
        port status : StatusServer {
            @InterfaceBinding {
                protocol = InterfaceProtocol::ros2Service;
                endpoint = "/tabletop_arm/status";
                contractPath = "generated/aac/ros2/tabletop_arm_interfaces/srv/QueryStatus.srv";
            }
        }
        port move : MoveServer {
            @InterfaceBinding {
                protocol = InterfaceProtocol::ros2Action;
                endpoint = "/tabletop_arm/move";
                contractPath = "generated/aac/ros2/tabletop_arm_interfaces/action/MoveJoint.action";
            }
            @SkyViewAaC::ROS2::ActionRoles {
                goalMember = "goal";
                resultMember = "result";
                feedbackMember = "feedback";
            }
        }
    }
    part def IsolatedRuntime {
        doc /* One local container hosts both nodes in one ROS domain. Launch the virtual
            fixture without device mounts or a hardware driver. */
    }
    part def ArmExperiment {
        part console : OperatorConsole;
        part controller : Controller;
        part runtime : IsolatedRuntime;

        interface jointStateTopic connect controller.jointState to console.jointState;
        interface statusService connect console.status to controller.status;
        interface moveAction connect console.move to controller.move;
        allocation consoleDeployment allocate console to runtime {
            @Deployment {
                runtime = DeploymentRuntime::ros2;
                target = "tabletop_arm_simulation";
            }
        }
        allocation controllerDeployment allocate controller to runtime {
            @Deployment {
                runtime = DeploymentRuntime::ros2;
                target = "tabletop_arm_simulation";
            }
        }

        doc /* These observations are supplied by independent tests of the selected runtime. */
        attribute topicStateObserved : Boolean;
        attribute statusResponseObserved : Boolean;
        attribute moveFeedbackAndResultObserved : Boolean;
        attribute invalidTargetRejected : Boolean;
        attribute rejectedGoalRetainsPosition : Boolean;
        attribute virtualJointOnly : Boolean;
    }

    part operator : Operator;
    part experiment : ArmExperiment;

    use case exerciseVirtualJoint {
        subject bench : ArmExperiment = experiment;
        actor operator : Operator = TabletopRobotArm::operator;
        objective {
            doc /* Request readiness, start an allowed fixture move and inspect the resulting
                position from the action result and published joint state. */
        }
    }
    action nominalMove {
        first start;
        then action queryReady;
        then action submitGoal;
        then action observeFeedback;
        then action confirmCompletion;
        then action readJointState;
        then done;
    }

    satisfy ArmVerification::typedExchange by experiment;
    satisfy ArmVerification::rejectInvalidTarget by experiment;
    satisfy ArmVerification::simulationBoundary by experiment;
}
