package repository

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

// ROSField is one required, scalar member of a ROS message section.
type ROSField struct {
	Name       string
	ScalarType string
}

// ROSInterface describes a message, service, or action. A non-nil empty slice
// declares an empty section. A nil slice indicates an undeclared section.
type ROSInterface struct {
	Kind     string
	Name     string
	Message  []ROSField
	Request  []ROSField
	Response []ROSField
	Goal     []ROSField
	Result   []ROSField
	Feedback []ROSField
}

var (
	rosIdentifier    = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`)
	rosInterfaceName = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	rosScalarTypes   = map[string]string{
		"Boolean": "bool", "Integer": "int64", "Real": "float64", "String": "string",
	}
)

// Jazzy's C++ and Python generators use member names directly. The Python
// generator also owns the check_fields slot and get_fields_and_field_types API.
var rosReservedIdentifiers = strings.Fields(`
	alignas alignof and and_eq as asm assert async auto await bitand bitor bool break
	case catch char char8_t char16_t char32_t check_fields class co_await co_return
	co_yield compl concept const const_cast consteval constexpr constinit continue
	decltype def del delete do double dynamic_cast elif else enum except explicit
	export extern false finally float for friend from get_fields_and_field_types
	global goto if import in inline int is lambda long mutable namespace new
	noexcept nonlocal not not_eq nullptr operator or or_eq pass private protected
	public raise register reinterpret_cast requires return short signed sizeof
	static static_assert static_cast struct structure_needs_at_least_one_member
	switch template this thread_local throw try typedef typeid typename union
	unsigned using virtual void volatile wchar_t while with xor xor_eq yield
`)

// GenerateROSInterfaces renders a standalone ament_cmake interface package.
// The return paths are relative to the package root. The caller owns publication.
func GenerateROSInterfaces(pkg string, interfaces []ROSInterface) (map[string][]byte, error) {
	if !rosIdentifier.MatchString(pkg) || !projects.Relative(pkg) ||
		slices.Contains(rosReservedIdentifiers, pkg) {
		return nil, fmt.Errorf("invalid ROS package name %q", pkg)
	}
	switch pkg {
	case "ament_cmake", "rosidl_default_generators", "rosidl_default_runtime", "action_msgs", "service_msgs":
		return nil, fmt.Errorf("ROS package name %q conflicts with a build dependency", pkg)
	case "all", "clean", "edit_cache", "help", "install", "package", "package_source", "rebuild_cache", "test":
		return nil, fmt.Errorf("ROS package name %q conflicts with a CMake target", pkg)
	}
	if len(interfaces) == 0 {
		return nil, fmt.Errorf("ROS package %q needs at least one interface", pkg)
	}

	files := make(map[string][]byte, len(interfaces)+2)
	paths := make([]string, 0, len(interfaces))
	seen := make(map[string]bool, len(interfaces))
	hasService, hasAction := false, false
	for _, spec := range interfaces {
		name, data, err := renderROSInterface(spec)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, fmt.Errorf("duplicate ROS interface path %q", name)
		}
		seen[key] = true
		files[name] = data
		paths = append(paths, name)
		hasService = hasService || spec.Kind == "service"
		hasAction = hasAction || spec.Kind == "action"
	}
	slices.Sort(paths)

	dependencies := make([]string, 0, 2)
	if hasAction {
		dependencies = append(dependencies, "action_msgs")
	}
	if hasService || hasAction {
		dependencies = append(dependencies, "service_msgs")
	}
	files["CMakeLists.txt"] = renderROSCMake(pkg, paths, dependencies)
	files["package.xml"] = renderROSPackage(pkg, dependencies)
	return files, nil
}

type rosSection struct {
	role   string
	fields []ROSField
}

func renderROSInterface(spec ROSInterface) (string, []byte, error) {
	if !rosInterfaceName.MatchString(spec.Name) || !projects.Relative(spec.Name) {
		return "", nil, fmt.Errorf("invalid ROS interface name %q", spec.Name)
	}
	var ext string
	var sections []rosSection
	switch spec.Kind {
	case "message":
		if spec.Request != nil || spec.Response != nil ||
			spec.Goal != nil || spec.Result != nil || spec.Feedback != nil {
			return "", nil, fmt.Errorf("ROS message %q accepts only a message section", spec.Name)
		}
		ext = "msg"
		sections = []rosSection{{"message", spec.Message}}
	case "service":
		if spec.Message != nil || spec.Goal != nil || spec.Result != nil || spec.Feedback != nil {
			return "", nil, fmt.Errorf("ROS service %q accepts only request and response sections", spec.Name)
		}
		ext = "srv"
		sections = []rosSection{{"request", spec.Request}, {"response", spec.Response}}
	case "action":
		if spec.Message != nil || spec.Request != nil || spec.Response != nil {
			return "", nil, fmt.Errorf("ROS action %q accepts only goal, result and feedback sections", spec.Name)
		}
		ext = "action"
		sections = []rosSection{{"goal", spec.Goal}, {"result", spec.Result}, {"feedback", spec.Feedback}}
	default:
		return "", nil, fmt.Errorf("unsupported ROS interface kind %q for %q", spec.Kind, spec.Name)
	}

	var data strings.Builder
	for i, section := range sections {
		if section.fields == nil {
			return "", nil, fmt.Errorf("ROS interface %q is missing its %s section", spec.Name, section.role)
		}
		if i != 0 {
			data.WriteString("---\n")
		}
		seen := make(map[string]bool, len(section.fields))
		for _, field := range section.fields {
			if !rosIdentifier.MatchString(field.Name) || slices.Contains(rosReservedIdentifiers, field.Name) {
				return "", nil, fmt.Errorf("ROS interface %q %s has invalid field name %q", spec.Name, section.role, field.Name)
			}
			if seen[field.Name] {
				return "", nil, fmt.Errorf("ROS interface %q %s has duplicate field %q", spec.Name, section.role, field.Name)
			}
			seen[field.Name] = true
			fieldType, ok := rosScalarTypes[field.ScalarType]
			if !ok {
				return "", nil, fmt.Errorf("ROS interface %q %s field %q has unsupported scalar type %q",
					spec.Name, section.role, field.Name, field.ScalarType)
			}
			fmt.Fprintf(&data, "%s %s\n", fieldType, field.Name)
		}
	}
	return ext + "/" + spec.Name + "." + ext, []byte(data.String()), nil
}

func renderROSCMake(pkg string, paths, dependencies []string) []byte {
	var data strings.Builder
	fmt.Fprintf(&data, "cmake_minimum_required(VERSION 3.8)\nproject(%s)\n\n", pkg)
	data.WriteString("find_package(ament_cmake REQUIRED)\nfind_package(rosidl_default_generators REQUIRED)\n")
	for _, dependency := range dependencies {
		fmt.Fprintf(&data, "find_package(%s REQUIRED)\n", dependency)
	}
	data.WriteString("\nrosidl_generate_interfaces(${PROJECT_NAME}\n")
	for _, path := range paths {
		fmt.Fprintf(&data, "  %q\n", path)
	}
	if len(dependencies) > 0 {
		fmt.Fprintf(&data, "  DEPENDENCIES %s\n", strings.Join(dependencies, " "))
	}
	data.WriteString(")\n\nament_export_dependencies(rosidl_default_runtime)\nament_package()\n")
	return []byte(data.String())
}

func renderROSPackage(pkg string, dependencies []string) []byte {
	var data strings.Builder
	data.WriteString("<?xml version=\"1.0\"?>\n<package format=\"3\">\n")
	fmt.Fprintf(&data, "  <name>%s</name>\n", pkg)
	data.WriteString(`  <version>0.0.0</version>
  <description>ROS 2 interfaces generated from a SkyView project.</description>
  <!-- Supply the owning project's package metadata for distribution. -->
  <maintainer email="maintainer@example.invalid">Package maintainer</maintainer>
  <license>NOASSERTION</license>
  <buildtool_depend>ament_cmake</buildtool_depend>
  <buildtool_depend>rosidl_default_generators</buildtool_depend>
  <exec_depend>rosidl_default_runtime</exec_depend>
`)
	for _, dependency := range dependencies {
		fmt.Fprintf(&data, "  <depend>%s</depend>\n", dependency)
	}
	data.WriteString(`  <member_of_group>rosidl_interface_packages</member_of_group>
  <export>
    <build_type>ament_cmake</build_type>
  </export>
</package>
`)
	return []byte(data.String())
}
