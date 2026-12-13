# SPDX-License-Identifier: MIT

import json

from action_msgs.msg import GoalStatus
import rclpy
from rclpy.action.graph import get_action_names_and_types

from .operator import OperatorConsole


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def inspect_graph(console):
    for kind, read, name, model_type in (
        ("topic", console.get_topic_names_and_types, "/tabletop_arm/joint_state",
         "tabletop_arm_interfaces/msg/JointState"),
        ("service", console.get_service_names_and_types, "/tabletop_arm/status",
         "tabletop_arm_interfaces/srv/QueryStatus"),
        ("action", lambda: get_action_names_and_types(console), "/tabletop_arm/move",
         "tabletop_arm_interfaces/action/MoveJoint"),
    ):
        live_type = console.wait_until(lambda: dict(read()).get(name), f"{kind} {name}")
        require(live_type == [model_type], f"{kind} {name} has unexpected types {live_type}.")


def observe_accepted_move(console, initial_position, target):
    before_goal = console.state_sequence
    feedback = []
    goal = console.submit_goal(target, lambda event: feedback.append(event.feedback.position_mrad))
    require(goal.accepted, f"The controller declined valid target {target} mrad.")
    result = console.move_result(goal)
    require(
        result.status == GoalStatus.STATUS_SUCCEEDED and result.result.completed
        and result.result.final_position_mrad == target,
        "The action result disagrees with the accepted target.",
    )
    observations = console.wait_until(lambda: feedback, "move action feedback")
    require(
        all(initial_position < position <= target for position in observations),
        "The observed action feedback falls outside the expected trajectory.",
    )
    console.wait_for_settled_state(before_goal, target)
    return list(observations)


def observe_rejected_move(console, target, settled_position):
    before_goal = console.state_sequence
    require(not console.submit_goal(target).accepted, f"Out-of-range target {target} was accepted.")
    after_rejection = console.state_sequence
    console.wait_until(
        lambda: len(console.states_after(after_rejection)) >= 3, "three post-rejection state samples"
    )
    samples = console.states_after(before_goal)
    require(
        all(sample.position_mrad == settled_position and not sample.moving for sample in samples),
        "The virtual joint state changed during the rejected goal.",
    )
    status = console.query_status(83)
    require(
        status.ready and status.request_id == 83 and status.position_mrad == settled_position,
        "The status response disagrees with the observed post-rejection position.",
    )
    return {"targetMrad": target, "retainedPositionMrad": settled_position, "samples": len(samples)}


def main(args=None):
    rclpy.init(args=args)
    console = OperatorConsole(name="virtual_bench_check")
    try:
        console.wait_for_controller()
        inspect_graph(console)
        status = console.query_status(42)
        require(
            status.ready and status.request_id == 42 and status.position_mrad == 0,
            "The status service did not report a ready bench at its initial position.",
        )
        console.wait_for_settled_state(console.state_sequence, 0)
        feedback = observe_accepted_move(console, initial_position=0, target=200)
        rejected = [observe_rejected_move(console, target, 200) for target in (1001, -1001)]
        print(json.dumps({
            "acceptedTargetMrad": 200,
            "settledPositionMrad": 200,
            "feedbackMrad": feedback,
            "rejectedTargets": rejected,
        }, indent=2))
    finally:
        console.destroy_node()
        rclpy.try_shutdown()
