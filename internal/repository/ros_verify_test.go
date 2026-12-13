package repository

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func TestVerifyROSContractsChecksPublishedStructure(t *testing.T) {
	const root = GeneratedDirectory + "/ros2/"
	const state = "test_interfaces/msg/JointState"
	const status = "test_interfaces/srv/QueryStatus"
	const move = "test_interfaces/action/MoveJoint"
	const matchingState = "# measured position and motion status\r\n\r\nint64\t position_mrad   # milliradians\r\n  bool   moving\r\n"
	const matchingStatus = "int64 request_id\n---\n# response\nint64 request_id\nbool ready\n"
	const matchingMove = "int64 target_mrad\n---\nbool completed\n---\nint64 position_mrad\n"

	for _, tt := range []struct {
		name        string
		id          string
		file        string
		data        string
		rule        string
		wantMessage string
	}{
		{name: "match with comments and different formatting"},
		{name: "wrong field type", id: state, file: state + ".msg", data: "float64 position_mrad\nbool moving\n",
			rule: "ros-interface-field", wantMessage: "message field 1 should be Integer"},
		{name: "wrong field name", id: state, file: state + ".msg", data: "int64 position\nbool moving\n",
			rule: "ros-interface-field", wantMessage: "found Integer \"position\""},
		{name: "reordered fields", id: state, file: state + ".msg", data: "bool moving\nint64 position_mrad\n",
			rule: "ros-interface-field", wantMessage: "message field 1"},
		{name: "additional field", id: state, file: state + ".msg", data: matchingState + "string label\n",
			rule: "ros-interface-field-count", wantMessage: "message section has 3 fields"},
		{name: "duplicate field", id: state, file: state + ".msg", data: matchingState + "bool moving\n",
			rule: "ros-interface-document", wantMessage: "duplicate ROS field"},
		{name: "unsupported array", id: state, file: state + ".msg", data: "int64[] position_mrad\nbool moving\n",
			rule: "ros-interface-document", wantMessage: "unsupported ROS field type"},
		{name: "unsupported field default", id: state, file: state + ".msg", data: "int64 position_mrad 5\nbool moving\n",
			rule: "ros-interface-document", wantMessage: "expected a scalar field declaration"},
		{name: "missing service section", id: status, file: status + ".srv", data: "int64 request_id\n",
			rule: "ros-interface-document", wantMessage: "expected 2 sections"},
		{name: "padded separator", id: status, file: status + ".srv", data: "int64 request_id\n --- \nint64 request_id\nbool ready\n",
			rule: "ros-interface-document", wantMessage: "line 2"},
		{name: "reordered action roles", id: move, file: move + ".action", data: "int64 target_mrad\n---\nint64 position_mrad\n---\nbool completed\n",
			rule: "ros-interface-field", wantMessage: "result field 1 should be Boolean"},
		{name: "additional action section", id: move, file: move + ".action", data: matchingMove + "---\n",
			rule: "ros-interface-document", wantMessage: "unexpected section separator"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			directory := projects.Directory{Path: t.TempDir()}
			documents := map[string]string{
				state + ".msg": matchingState, status + ".srv": matchingStatus, move + ".action": matchingMove,
			}
			if tt.file != "" {
				documents[tt.file] = tt.data
			}
			for file, data := range documents {
				if err := directory.CreateFile(root+file, []byte(data), 0o644, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			findings, err := VerifyROSContracts(directory, rosVerificationContract())
			if err != nil {
				t.Fatal(err)
			}
			if tt.rule == "" {
				if len(findings) != 0 {
					t.Fatalf("matching contracts reported drift: %+v", findings)
				}
				return
			}
			for _, finding := range findings {
				if finding.File == root+tt.file && finding.Interface == tt.id &&
					finding.Rule == tt.rule && strings.Contains(finding.Message, tt.wantMessage) {
					return
				}
			}
			t.Fatalf("expected %q for %s: %+v", tt.rule, tt.id, findings)
		})
	}
}

func TestVerifyROSContractsReportsMissingOrUnsafeFile(t *testing.T) {
	const id = "test_interfaces/msg/JointState"
	const name = GeneratedDirectory + "/ros2/" + id + ".msg"
	for _, symlink := range []bool{false, true} {
		test := "missing"
		if symlink {
			test = "symlink"
		}
		t.Run(test, func(t *testing.T) {
			directory := projects.Directory{Path: t.TempDir()}
			if symlink {
				other := filepath.Join(t.TempDir(), "JointState.msg")
				if err := os.WriteFile(other, []byte("int64 position_mrad\nbool moving\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				link := filepath.Join(directory.Path, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, link); err != nil {
					if runtime.GOOS == "windows" {
						t.Skipf("symlink creation unavailable: %v", err)
					}
					t.Fatal(err)
				}
			}
			findings, err := VerifyROSContracts(directory, rosVerificationContract())
			if err != nil {
				t.Fatal(err)
			}
			for _, finding := range findings {
				if finding.File == name && finding.Interface == id && finding.Rule == "ros-interface-file" {
					return
				}
			}
			t.Fatalf("%s interface did not produce a file finding: %+v", test, findings)
		})
	}
}

func rosVerificationContract() Contract {
	field := func(name, scalar string) standards.NativeRealizationField {
		return standards.NativeRealizationField{Name: name, Type: "ScalarValues::" + scalar, Required: true}
	}
	binding := func(port, protocol, file string, payload ...standards.NativeRealizationMember) Mapping {
		return Mapping{
			Kind: realizationFamily + "Core::InterfaceBinding",
			Subject: standards.NativeRealizationElement{
				Kind: "PortUsage", QualifiedName: "Arm::Controller::" + port, Payload: payload,
			},
			Properties: map[string]standards.RealizationValue{
				"protocol":     {Kind: "enumeration", Value: realizationFamily + "Core::InterfaceProtocol::" + protocol},
				"contractPath": {Kind: "string", Value: path.Join(GeneratedDirectory, "ros2/test_interfaces", file)},
			},
		}
	}
	return Contract{Mappings: []Mapping{
		binding("jointState", "ros2Topic", "msg/JointState.msg",
			standards.NativeRealizationMember{Name: "state", Direction: "out",
				Fields: []standards.NativeRealizationField{field("position_mrad", "Integer"), field("moving", "Boolean")}}),
		binding("status", "ros2Service", "srv/QueryStatus.srv",
			standards.NativeRealizationMember{Name: "request", Direction: "in",
				Fields: []standards.NativeRealizationField{field("request_id", "Integer")}},
			standards.NativeRealizationMember{Name: "response", Direction: "out",
				Fields: []standards.NativeRealizationField{field("request_id", "Integer"), field("ready", "Boolean")}}),
		binding("move", "ros2Action", "action/MoveJoint.action",
			standards.NativeRealizationMember{Name: "goal", Direction: "in",
				Fields: []standards.NativeRealizationField{field("target_mrad", "Integer")}},
			standards.NativeRealizationMember{Name: "feedback", Direction: "out",
				Fields: []standards.NativeRealizationField{field("position_mrad", "Integer")}},
			standards.NativeRealizationMember{Name: "result", Direction: "out",
				Fields: []standards.NativeRealizationField{field("completed", "Boolean")}}),
		{
			Kind:    realizationFamily + "ROS2::ActionRoles",
			Subject: standards.NativeRealizationElement{Kind: "PortUsage", QualifiedName: "Arm::Controller::move"},
			Properties: map[string]standards.RealizationValue{
				"goalMember":     {Kind: "string", Value: "goal"},
				"resultMember":   {Kind: "string", Value: "result"},
				"feedbackMember": {Kind: "string", Value: "feedback"},
			},
		},
	}}
}
