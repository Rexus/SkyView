package repository

import (
	"path"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func TestVerifyFunctionContractsChecksPublishedStructure(t *testing.T) {
	const matching = `{
		"module": "motion-limits",
		"version": 1,
		"protocol": "inProcess",
		"language": "c",
		"functions": [
			{"endpoint":"Ready", "symbol":"skyview_motionz0limits_ready", "responseType":"Boolean"},
			{"endpoint":"Read_Total", "symbol":"skyview_motionz0limits_read_total", "responseType":"Integer"}
		]
	}`
	for _, tt := range []struct {
		name        string
		before      string
		after       string
		rule        string
		endpoint    string
		wantSubject string
	}{
		{name: "structural match with independent order and layout"},
		{name: "wrong version", before: `"version": 1`, after: `"version": 2`,
			rule: "function-document", wantSubject: "Motion::Limits"},
		{name: "wrong protocol", before: `"inProcess"`, after: `"http"`,
			rule: "function-document", wantSubject: "Motion::Limits"},
		{name: "wrong module", before: `"motion-limits"`, after: `"motion_limits"`,
			rule: "function-document", wantSubject: "Motion::Limits"},
		{name: "wrong language", before: `"language": "c"`, after: `"language": "rust"`,
			rule: "function-document", wantSubject: "Motion::Limits"},
		{name: "endpoint case differs", before: `"Read_Total"`, after: `"read_total"`,
			rule: "function-endpoint-missing", endpoint: "Read_Total", wantSubject: "Motion::Limits::total"},
		{name: "additional endpoint", before: `"functions": [`,
			after: `"functions": [{"endpoint":"Stop", "symbol":"skyview_motionz0limits_stop", "responseType":"Boolean"},`,
			rule:  "function-endpoint-extra", endpoint: "Stop", wantSubject: "Motion::Limits"},
		{name: "case-insensitive alias", before: `"Read_Total"`, after: `"rEaDy"`,
			rule: "function-endpoint-duplicate", endpoint: "rEaDy", wantSubject: "Motion::Limits"},
		{name: "unsafe endpoint", before: `"Read_Total"`, after: `"../Read_Total"`,
			rule: "function-endpoint-invalid", endpoint: "../Read_Total", wantSubject: "Motion::Limits"},
		{name: "wrong scalar", before: `"Integer"`, after: `"Real"`,
			rule: "function-response-type", endpoint: "Read_Total", wantSubject: "Motion::Limits::total"},
		{name: "wrong symbol", before: `"skyview_motionz0limits_read_total"`, after: `"skyview_motion_limits_read_total"`,
			rule: "function-symbol", endpoint: "Read_Total", wantSubject: "Motion::Limits::total"},
		{name: "duplicate member", before: `"responseType":"Integer"`, after: `"responseType":"Real", "responseType":"Integer"`,
			rule: "function-entry", wantSubject: "Motion::Limits"},
		{name: "unexpected member", before: `"responseType":"Integer"`, after: `"responseType":"Integer", "inputs":[]`,
			rule: "function-entry", wantSubject: "Motion::Limits"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			directory := projects.Directory{Path: t.TempDir()}
			file := path.Join(GeneratedDirectory, "motion-limits", "functions.json")
			data := matching
			if tt.before != "" {
				data = strings.Replace(data, tt.before, tt.after, 1)
				if data == matching {
					t.Fatal("fixture did not change")
				}
			}
			if err := directory.CreateFile(file, []byte(data), 0o644, 0o755); err != nil {
				t.Fatal(err)
			}
			findings, err := VerifyFunctionContracts(directory, motionFunctionContract("Integer"))
			if err != nil {
				t.Fatal(err)
			}
			if tt.rule == "" {
				if len(findings) != 0 {
					t.Fatalf("matching contract reported drift: %+v", findings)
				}
				return
			}
			for _, finding := range findings {
				if finding.Rule == tt.rule && finding.Subject == tt.wantSubject &&
					finding.File == file && finding.Endpoint == tt.endpoint {
					return
				}
			}
			t.Fatalf("missing %s for %s: %+v", tt.rule, tt.wantSubject, findings)
		})
	}
}

func TestVerifyFunctionContractsReportsMissingDocument(t *testing.T) {
	findings, err := VerifyFunctionContracts(projects.Directory{Path: t.TempDir()}, motionFunctionContract("Integer"))
	if err != nil || len(findings) != 1 || findings[0].Rule != "function-file" {
		t.Fatalf("expected a missing-document finding, got %+v: %v", findings, err)
	}
}

func TestVerifyFunctionContractsRejectsUnsupportedNativeScalar(t *testing.T) {
	findings, err := VerifyFunctionContracts(projects.Directory{Path: t.TempDir()}, motionFunctionContract("Natural"))
	if err == nil || !strings.Contains(err.Error(), "unsupported scalar") {
		t.Fatalf("expected unsupported model scalar, got %+v: %v", findings, err)
	}
}

func motionFunctionContract(scalar string) Contract {
	component := standards.NativeRealizationElement{QualifiedName: "Motion::Limits", Kind: "PartDefinition"}
	contract := Contract{Mappings: []Mapping{
		{Kind: realizationFamily + "Core::Implementation", Subject: component, Properties: map[string]standards.RealizationValue{
			"module":   {Kind: "string", Value: "motion-limits"},
			"language": {Kind: "enumeration", Value: realizationFamily + "Core::ImplementationLanguage::c"},
		}},
	}}
	for _, port := range []struct{ name, endpoint, scalar string }{
		{"total", "Read_Total", scalar},
		{"available", "Ready", "Boolean"},
	} {
		subject := standards.NativeRealizationElement{
			QualifiedName: component.QualifiedName + "::" + port.name, Owner: component.QualifiedName, Kind: "PortUsage",
			Payload: []standards.NativeRealizationMember{{Direction: "out", Type: "ScalarValues::" + port.scalar}},
		}
		contract.Mappings = append(contract.Mappings, Mapping{
			Kind: realizationFamily + "Core::InterfaceBinding", Subject: subject, Properties: map[string]standards.RealizationValue{
				"protocol": {Kind: "enumeration", Value: realizationFamily + "Core::InterfaceProtocol::inProcess"},
				"endpoint": {Kind: "string", Value: port.endpoint},
			},
		})
	}
	return contract
}
