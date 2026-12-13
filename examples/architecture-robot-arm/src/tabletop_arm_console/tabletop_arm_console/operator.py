# SPDX-License-Identifier: MIT

from collections import deque
from time import monotonic

from action_msgs.msg import GoalStatus
import rclpy
from rclpy.action import ActionClient
from rclpy.node import Node
from tabletop_arm_interfaces.action import MoveJoint
from tabletop_arm_interfaces.msg import JointState
from tabletop_arm_interfaces.srv import QueryStatus


class OperatorConsole(Node):
    def __init__(self, name="operator_console"):
        super().__init__(name)
        self.state_sequence = 0
        self._states = deque(maxlen=128)
        self.create_subscription(JointState, "/tabletop_arm/joint_state", self._record_state, 10)
        self._status = self.create_client(QueryStatus, "/tabletop_arm/status")
        self._move = ActionClient(self, MoveJoint, "/tabletop_arm/move")

    def _record_state(self, sample):
        self.state_sequence += 1
        self._states.append((self.state_sequence, sample))

    def wait_for_controller(self):
        if not self._status.wait_for_service(timeout_sec=10.0):
            raise RuntimeError("The controller status service did not appear.")
        if not self._move.wait_for_server(timeout_sec=10.0):
            raise RuntimeError("The controller move action did not appear.")

    def query_status(self, request_id):
        request = QueryStatus.Request()
        request.request_id = request_id
        return self._response(self._status.call_async(request), "status response")

    def submit_goal(self, target_mrad, feedback=None):
        goal = MoveJoint.Goal()
        goal.target_mrad = target_mrad
        return self._response(
            self._move.send_goal_async(goal, feedback_callback=feedback), "goal response"
        )

    def move_result(self, handle):
        return self._response(handle.get_result_async(), "move result")

    def _response(self, future, description):
        rclpy.spin_until_future_complete(self, future, timeout_sec=5.0)
        if not future.done() or future.cancelled():
            raise RuntimeError(f"Timed out waiting for {description}.")
        return future.result()

    def wait_until(self, predicate, description):
        deadline = monotonic() + 5.0
        while rclpy.ok(context=self.context):
            value = predicate()
            if value:
                return value
            remaining = deadline - monotonic()
            if remaining <= 0:
                break
            rclpy.spin_once(self, timeout_sec=min(remaining, 0.1))
        raise RuntimeError(f"Timed out waiting for {description}.")

    def states_after(self, sequence):
        if self._states and self._states[0][0] > sequence + 1:
            raise RuntimeError("The requested observation window exceeded the state history.")
        return [sample for index, sample in self._states if index > sequence]

    def wait_for_settled_state(self, sequence, position_mrad):
        def find_sample():
            return next((
                sample for sample in self.states_after(sequence)
                if sample.position_mrad == position_mrad and not sample.moving
            ), None)

        return self.wait_until(find_sample, f"stationary joint state at {position_mrad} mrad")


def main(args=None):
    rclpy.init(args=args)
    console = OperatorConsole()
    try:
        console.wait_for_controller()
        if not console.query_status(1).ready:
            raise RuntimeError("The virtual controller is busy.")
        sequence = console.state_sequence
        target_mrad = 200
        goal = console.submit_goal(target_mrad)
        if not goal.accepted:
            raise RuntimeError("The virtual controller declined the 200 mrad fixture goal.")
        outcome = console.move_result(goal)
        if (outcome.status != GoalStatus.STATUS_SUCCEEDED or not outcome.result.completed
                or outcome.result.final_position_mrad != target_mrad):
            raise RuntimeError("The virtual fixture move did not reach its target.")
        sample = console.wait_for_settled_state(sequence, target_mrad)
        print(f"Virtual fixture settled at {sample.position_mrad} mrad.")
    finally:
        console.destroy_node()
        rclpy.try_shutdown()
