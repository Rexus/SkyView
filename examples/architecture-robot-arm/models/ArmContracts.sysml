// SPDX-License-Identifier: MIT

package ArmContracts {
    doc /* Shared data and controller-facing interface roles. The operator console uses the
        conjugated ports. Positions in this test fixture are signed integer milliradians. */
    private import ScalarValues::*;

    item def JointState {
        attribute position_mrad : Integer [1];
        attribute moving : Boolean [1];
    }
    item def StatusRequest {
        attribute request_id : Integer [1];
    }
    item def StatusResponse {
        attribute request_id : Integer [1];
        attribute ready : Boolean [1];
        attribute position_mrad : Integer [1];
    }
    item def MoveGoal {
        attribute target_mrad : Integer [1];
    }
    item def MoveFeedback {
        attribute position_mrad : Integer [1];
    }
    item def MoveResult {
        attribute completed : Boolean [1];
        attribute final_position_mrad : Integer [1];
    }

    port def StatePublisher {
        out item sample : JointState [1];
    }
    port def StatusServer {
        in item request : StatusRequest [1];
        out item response : StatusResponse [1];
    }
    port def MoveServer {
        in item goal : MoveGoal [1];
        out item feedback : MoveFeedback [1];
        out item result : MoveResult [1];
    }
}
