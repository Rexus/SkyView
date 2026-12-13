package repository

import (
	"bytes"
	"encoding/xml"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestGenerateROSInterfaces(t *testing.T) {
	interfaces := []ROSInterface{
		{
			Kind:     "service",
			Name:     "QueryStatus",
			Request:  []ROSField{{Name: "request_id", ScalarType: "Integer"}},
			Response: []ROSField{{Name: "label", ScalarType: "String"}},
		},
		{
			Kind:     "action",
			Name:     "MoveJoint",
			Goal:     []ROSField{{Name: "target_mrad", ScalarType: "Integer"}},
			Result:   []ROSField{{Name: "completed", ScalarType: "Boolean"}},
			Feedback: []ROSField{{Name: "position_mrad", ScalarType: "Integer"}},
		},
		{
			Kind: "message",
			Name: "JointState",
			Message: []ROSField{
				{Name: "position_rad", ScalarType: "Real"},
				{Name: "moving", ScalarType: "Boolean"},
			},
		},
	}
	files, err := GenerateROSInterfaces("tabletop_arm_interfaces", interfaces)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"action/MoveJoint.action": "int64 target_mrad\n---\nbool completed\n---\nint64 position_mrad\n",
		"msg/JointState.msg":      "float64 position_rad\nbool moving\n",
		"srv/QueryStatus.srv":     "int64 request_id\n---\nstring label\n",
	} {
		if got := string(files[path]); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if len(files) != 5 {
		t.Fatalf("generated %d ROS package files, want five", len(files))
	}
	cmake := string(files["CMakeLists.txt"])
	for _, want := range []string{
		"project(tabletop_arm_interfaces)",
		"find_package(ament_cmake REQUIRED)",
		"find_package(rosidl_default_generators REQUIRED)",
		"find_package(action_msgs REQUIRED)",
		"find_package(service_msgs REQUIRED)",
		"  \"action/MoveJoint.action\"\n  \"msg/JointState.msg\"\n  \"srv/QueryStatus.srv\"\n",
		"DEPENDENCIES action_msgs service_msgs",
		"ament_export_dependencies(rosidl_default_runtime)\nament_package()",
	} {
		if !strings.Contains(cmake, want) {
			t.Errorf("CMakeLists.txt does not contain %q", want)
		}
	}

	var manifest struct {
		Name       string   `xml:"name"`
		Format     int      `xml:"format,attr"`
		License    string   `xml:"license"`
		BuildTools []string `xml:"buildtool_depend"`
		Exec       []string `xml:"exec_depend"`
		Depends    []string `xml:"depend"`
		Group      string   `xml:"member_of_group"`
		BuildType  string   `xml:"export>build_type"`
	}
	if err := xml.Unmarshal(files["package.xml"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "tabletop_arm_interfaces" || manifest.Format != 3 || manifest.License != "NOASSERTION" ||
		!slices.Equal(manifest.BuildTools, []string{"ament_cmake", "rosidl_default_generators"}) ||
		!slices.Equal(manifest.Exec, []string{"rosidl_default_runtime"}) ||
		!slices.Equal(manifest.Depends, []string{"action_msgs", "service_msgs"}) ||
		manifest.Group != "rosidl_interface_packages" || manifest.BuildType != "ament_cmake" {
		t.Fatalf("unexpected package.xml metadata: %+v", manifest)
	}

	slices.Reverse(interfaces)
	reversed, err := GenerateROSInterfaces("tabletop_arm_interfaces", interfaces)
	if err != nil || !maps.EqualFunc(files, reversed, bytes.Equal) {
		t.Fatalf("changing declaration order changed package output: %v", err)
	}
}

func TestGenerateROSInterfacesAddsOnlyNeededDependencies(t *testing.T) {
	for _, tc := range []struct {
		spec        ROSInterface
		path        string
		body        string
		actionMsgs  bool
		serviceMsgs bool
	}{
		{spec: ROSInterface{Kind: "message", Name: "Ping", Message: []ROSField{}},
			path: "msg/Ping.msg"},
		{spec: ROSInterface{Kind: "service", Name: "Ping", Request: []ROSField{}, Response: []ROSField{}},
			path: "srv/Ping.srv", body: "---\n", serviceMsgs: true},
		{spec: ROSInterface{Kind: "action", Name: "Ping", Goal: []ROSField{}, Result: []ROSField{}, Feedback: []ROSField{}},
			path: "action/Ping.action", body: "---\n---\n", actionMsgs: true, serviceMsgs: true},
	} {
		t.Run(tc.spec.Kind, func(t *testing.T) {
			files, err := GenerateROSInterfaces("test_interfaces", []ROSInterface{tc.spec})
			if err != nil {
				t.Fatal(err)
			}
			if body, ok := files[tc.path]; !ok || string(body) != tc.body {
				t.Fatalf("expected declared empty sections, got %q", body)
			}
			for dependency, want := range map[string]bool{"action_msgs": tc.actionMsgs, "service_msgs": tc.serviceMsgs} {
				inManifest := bytes.Contains(files["package.xml"], []byte("<depend>"+dependency+"</depend>"))
				inBuild := bytes.Contains(files["CMakeLists.txt"], []byte("find_package("+dependency+" REQUIRED)"))
				if inManifest != want || inBuild != want {
					t.Errorf("dependency %s in manifest %t and build %t, want %t", dependency, inManifest, inBuild, want)
				}
			}
		})
	}
}

func TestGenerateROSInterfacesRejectsUnsupportedDefinitions(t *testing.T) {
	message := func(name string, fields ...ROSField) ROSInterface {
		return ROSInterface{Kind: "message", Name: name, Message: append([]ROSField{}, fields...)}
	}
	for _, tc := range []struct {
		name    string
		pkg     string
		specs   []ROSInterface
		wantErr string
	}{
		{name: "unsafe package", pkg: "arm_interfaces)\nexecute_process(", wantErr: "invalid ROS package name"},
		{name: "dependency collision", pkg: "action_msgs", wantErr: "conflicts with a build dependency"},
		{name: "empty package", wantErr: "needs at least one interface"},
		{name: "invalid kind", specs: []ROSInterface{{Kind: "topic", Name: "JointState"}}, wantErr: "unsupported ROS interface kind"},
		{name: "unsafe type", specs: []ROSInterface{message("../Other")}, wantErr: "invalid ROS interface name"},
		{name: "portable path alias", specs: []ROSInterface{message("JointState"), message("Jointstate")}, wantErr: "duplicate ROS interface path"},
		{name: "undeclared response", specs: []ROSInterface{{Kind: "service", Name: "Status", Request: []ROSField{}}}, wantErr: "missing its response"},
		{name: "extra section", specs: []ROSInterface{{Kind: "message", Name: "JointState", Message: []ROSField{}, Response: []ROSField{}}}, wantErr: "accepts only a message section"},
		{name: "invalid field", specs: []ROSInterface{message("Reading", ROSField{Name: "bad__name", ScalarType: "Real"})}, wantErr: "invalid field name"},
		{name: "reserved field", specs: []ROSInterface{message("Reading", ROSField{Name: "class", ScalarType: "Real"})}, wantErr: "invalid field name"},
		{name: "duplicate field", specs: []ROSInterface{message("Reading", ROSField{Name: "value", ScalarType: "Real"}, ROSField{Name: "value", ScalarType: "Integer"})}, wantErr: "duplicate field"},
		{name: "unsupported scalar", specs: []ROSInterface{message("Reading", ROSField{Name: "values", ScalarType: "Integer[]"})}, wantErr: "unsupported scalar type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pkg := tc.pkg
			if pkg == "" {
				pkg = "test_interfaces"
			}
			if got, err := GenerateROSInterfaces(pkg, tc.specs); got != nil || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got %v, %v, want refusal containing %q", got, err, tc.wantErr)
			}
		})
	}
}
