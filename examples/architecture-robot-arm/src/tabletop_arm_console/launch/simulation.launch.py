# SPDX-License-Identifier: MIT

from launch import LaunchDescription
from launch.actions import DeclareLaunchArgument
from launch.conditions import IfCondition
from launch.substitutions import LaunchConfiguration
from launch_ros.actions import Node


def generate_launch_description():
    return LaunchDescription([
        DeclareLaunchArgument("run_console", default_value="true"),
        Node(
            package="tabletop_arm_controller",
            executable="arm_controller",
            output="screen",
        ),
        Node(
            package="tabletop_arm_console",
            executable="operator_console",
            condition=IfCondition(LaunchConfiguration("run_console")),
            output="screen",
        ),
    ])
