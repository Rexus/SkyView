// SPDX-License-Identifier: MIT

package ArmVerification {
    requirement <'ARM-01'> typedExchange {
        subject bench : TabletopRobotArm::ArmExperiment;
        require constraint {
            doc /* In the virtual bench, the controller shall publish joint state, return
                status, and supply feedback and a final result for an allowed move goal. */
            bench.topicStateObserved and bench.statusResponseObserved and
                bench.moveFeedbackAndResultObserved
        }
    }
    requirement <'ARM-02'> rejectInvalidTarget {
        subject bench : TabletopRobotArm::ArmExperiment;
        require constraint {
            doc /* The controller shall refuse a target beyond the declared virtual-joint
                limit and leave the virtual joint position unchanged. */
            bench.invalidTargetRejected and bench.rejectedGoalRetainsPosition
        }
    }
    requirement <'ARM-03'> simulationBoundary {
        subject bench : TabletopRobotArm::ArmExperiment;
        require constraint {
            doc /* The default test deployment shall use a virtual joint in place of
                a hardware driver. */
            bench.virtualJointOnly
        }
    }

    verification observeSuccessfulMove {
        subject bench : TabletopRobotArm::ArmExperiment = TabletopRobotArm::experiment;
        doc /* Integration test. Start the virtual bench launch in an isolated ROS domain.
            Inspect the graph and interface types, query ready status with an input ID
            echoed in the response, then send a 200 mrad goal from an independent client.
            Observe feedback and a successful result at 200 mrad and read a stationary
            joint-state message at that position. */
        objective { verify typedExchange; }
    }
    verification rejectOutOfRangeMove {
        subject bench : TabletopRobotArm::ArmExperiment = TabletopRobotArm::experiment;
        doc /* Negative integration test. Measure the settled joint state, request a goal
            one milliradian above maximumTargetMagnitudeMrad and require explicit
            rejection with the pre-request position retained. */
        objective { verify rejectInvalidTarget; }
    }
    verification inspectVirtualDeployment {
        subject bench : TabletopRobotArm::ArmExperiment = TabletopRobotArm::experiment;
        doc /* Deployment inspection. Confirm the selected launch and package dependencies
            use the simulator and the running container exposes no joint hardware device. */
        objective { verify simulationBoundary; }
    }
}
