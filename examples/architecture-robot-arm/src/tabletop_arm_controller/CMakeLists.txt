cmake_minimum_required(VERSION 3.16)
project(tabletop_arm_controller VERSION 0.1.0 LANGUAGES CXX)

find_package(ament_cmake REQUIRED)
find_package(rclcpp REQUIRED)
find_package(rclcpp_action REQUIRED)
find_package(tabletop_arm_interfaces REQUIRED)

add_executable(arm_controller src/arm_controller.cpp)
target_compile_features(arm_controller PRIVATE cxx_std_17)
ament_target_dependencies(arm_controller rclcpp rclcpp_action tabletop_arm_interfaces)
install(TARGETS arm_controller DESTINATION lib/${PROJECT_NAME})

ament_package()
