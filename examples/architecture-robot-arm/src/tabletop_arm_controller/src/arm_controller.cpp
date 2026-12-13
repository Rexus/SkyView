// SPDX-License-Identifier: MIT

#include <algorithm>
#include <chrono>
#include <cstdint>
#include <memory>

#include "rclcpp/rclcpp.hpp"
#include "rclcpp_action/rclcpp_action.hpp"
#include "tabletop_arm_interfaces/action/move_joint.hpp"
#include "tabletop_arm_interfaces/msg/joint_state.hpp"
#include "tabletop_arm_interfaces/srv/query_status.hpp"

namespace {

using tabletop_arm_interfaces::action::MoveJoint;
using tabletop_arm_interfaces::msg::JointState;
using tabletop_arm_interfaces::srv::QueryStatus;
using GoalHandle = rclcpp_action::ServerGoalHandle<MoveJoint>;
using namespace std::chrono_literals;

class ArmController final : public rclcpp::Node {
 public:
  ArmController() : Node("arm_controller") {
    telemetry_ = create_publisher<JointState>("/tabletop_arm/joint_state", 10);
    status_ = create_service<QueryStatus>(
        "/tabletop_arm/status",
        [this](const std::shared_ptr<QueryStatus::Request> request,
               std::shared_ptr<QueryStatus::Response> response) {
          response->request_id = request->request_id;
          response->position_mrad = position_mrad_;
          response->ready = !active_goal_;
        });
    moves_ = rclcpp_action::create_server<MoveJoint>(
        this, "/tabletop_arm/move",
        [this](const rclcpp_action::GoalUUID&, std::shared_ptr<const MoveJoint::Goal> goal) {
          if (active_goal_ || goal->target_mrad < -kTargetLimitMrad ||
              goal->target_mrad > kTargetLimitMrad) {
            return rclcpp_action::GoalResponse::REJECT;
          }
          return rclcpp_action::GoalResponse::ACCEPT_AND_EXECUTE;
        },
        [](const std::shared_ptr<GoalHandle>&) { return rclcpp_action::CancelResponse::ACCEPT; },
        [this](const std::shared_ptr<GoalHandle>& handle) { active_goal_ = handle; });
    timer_ = create_wall_timer(50ms, [this] { tick(); });
  }

 private:
  // All callbacks run on one executor. The fixture advances only on timer ticks.
  void tick() {
    if (active_goal_) {
      if (active_goal_->is_canceling()) {
        finish(false);
      } else {
        const auto target = active_goal_->get_goal()->target_mrad;
        position_mrad_ += std::clamp(target - position_mrad_, -kStepMrad, kStepMrad);
        auto feedback = std::make_shared<MoveJoint::Feedback>();
        feedback->position_mrad = position_mrad_;
        active_goal_->publish_feedback(feedback);
        if (position_mrad_ == target) {
          finish(true);
        }
      }
    }

    JointState sample;
    sample.position_mrad = position_mrad_;
    sample.moving = static_cast<bool>(active_goal_);
    telemetry_->publish(sample);
  }

  void finish(bool completed) {
    auto answer = std::make_shared<MoveJoint::Result>();
    answer->completed = completed;
    answer->final_position_mrad = position_mrad_;
    if (completed) {
      active_goal_->succeed(answer);
    } else {
      active_goal_->canceled(answer);
    }
    active_goal_.reset();
  }

  static constexpr std::int64_t kTargetLimitMrad = 1000;
  static constexpr std::int64_t kStepMrad = 100;
  std::int64_t position_mrad_ = 0;
  std::shared_ptr<GoalHandle> active_goal_;
  rclcpp::Publisher<JointState>::SharedPtr telemetry_;
  rclcpp::Service<QueryStatus>::SharedPtr status_;
  rclcpp_action::Server<MoveJoint>::SharedPtr moves_;
  rclcpp::TimerBase::SharedPtr timer_;
};

}  // namespace

int main(int argc, char** argv) {
  rclcpp::init(argc, argv);
  rclcpp::spin(std::make_shared<ArmController>());
  rclcpp::shutdown();
  return 0;
}
