package projects_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestEngineeringTemplateCatalog(t *testing.T) {
	want := []string{"guided-mbse", "professional-mbse", "software-architecture", "cyber-physical"}
	got := projects.EngineeringTemplates()
	if len(got) != len(want) {
		t.Fatalf("got %d listed engineering templates, want %d", len(got), len(want))
	}
	for i, template := range got {
		if template.ID != want[i] || template.Name == "" || template.Description == "" {
			t.Errorf("template %d: %+v", i, template)
		}
	}
	got[0].ID = "changed"
	if got := projects.EngineeringTemplates()[0].ID; got != want[0] {
		t.Fatalf("mutating a catalogue response changed its first template to %q", got)
	}
}

func TestEngineeringTemplateFilesAndViews(t *testing.T) {
	for _, tt := range []struct {
		id          string
		packages    []string
		parts       []string
		sourceGuide bool
	}{
		{id: "blank"},
		{id: "guided-mbse", packages: []string{"Operational", "Requirements", "Logical"}, parts: []string{"coreCapability", "boundaryAdapter"}},
		{id: "professional-mbse", packages: []string{"Operational", "Requirements", "Functional", "Logical", "Physical", "Verification", "Analysis", "Libraries", "Views"}, parts: []string{"coreCapability", "integration"}},
		{id: "software-architecture", packages: []string{"Operational", "Requirements", "Functional", "Logical", "Solution", "Verification", "Libraries", "Views"}, parts: []string{"application", "integration"}, sourceGuide: true},
		{id: "cyber-physical", packages: []string{"Operational", "Requirements", "Functional", "Logical", "Physical", "Verification", "Analysis", "Libraries", "Views"}, parts: []string{"sensing", "control", "actuation"}, sourceGuide: true},
	} {
		t.Run(tt.id, func(t *testing.T) {
			const name = "MotionController"
			const modelPath = "models/" + name + ".sysml"
			const viewPath = "models/." + name + ".views.json"
			first, defaultView, err := projects.EngineeringTemplateFiles(tt.id, name)
			if err != nil {
				t.Fatal(err)
			}
			second, _, err := projects.EngineeringTemplateFiles(tt.id, name)
			if err != nil || len(first) != len(second) {
				t.Fatalf("repeat template generation: %v", err)
			}
			for path, content := range first {
				if len(content) == 0 || !projects.Relative(path) || !bytes.Equal(content, second[path]) {
					t.Errorf("invalid or nondeterministic generated file %q", path)
				}
			}
			modelSource := string(first[modelPath])
			model := sysml.ParseProject(modelPath, modelSource, map[string]string{modelPath: modelSource})
			if len(model.Diagnostics) > 0 {
				t.Fatalf("projecting generated model produced diagnostics: %+v", model.Diagnostics)
			}
			var packages []string
			for _, element := range model.Elements {
				if element.Kind == "package" && strings.HasPrefix(element.QName, name+"::") {
					packages = append(packages, strings.TrimPrefix(element.QName, name+"::"))
				}
			}
			if !slices.Equal(packages, tt.packages) {
				t.Fatalf("internal packages = %v, want %v", packages, tt.packages)
			}
			if tt.id == "blank" {
				if len(first) != 1 || defaultView != nil || modelSource != "package MotionController;\n" {
					t.Fatalf("blank template has starting content or a view: %v, %v", first, defaultView)
				}
			} else {
				wantFiles := 3
				if tt.sourceGuide {
					wantFiles++
				}
				if len(first) != wantFiles || (len(first["src/README.md"]) > 0) != tt.sourceGuide ||
					!bytes.Contains(first["README.md"], []byte("the engineering model")) {
					t.Fatalf("unexpected generated paths or ownership guidance in %q", tt.id)
				}
				if defaultView == nil || defaultView.File != modelPath || defaultView.ID != "system-overall" {
					t.Fatalf("wrong first view: %+v", defaultView)
				}
				config, err := views.Parse(first[viewPath])
				if err != nil {
					t.Fatal(err)
				}
				view, err := config.Find(defaultView.ID)
				if err != nil {
					t.Fatal(err)
				}
				scene, err := views.BuildModelScene(modelSource, view, model)
				if err != nil {
					t.Fatal(err)
				}
				var labels []string
				for _, node := range scene.Nodes {
					labels = append(labels, node.Label)
				}
				if want := append([]string{"system"}, tt.parts...); !slices.Equal(labels, want) ||
					len(scene.Edges) != 0 || !strings.Contains(scene.SVG, "<svg") {
					t.Fatalf("generated view rendered %v, want %v, with no claimed connections", labels, want)
				}
			}

			home := t.TempDir()
			info, err := projects.Create(home, projects.Manifest{Name: name, DefaultView: defaultView}, first)
			if err != nil {
				t.Fatal(err)
			}
			archive, err := projects.Export(filepath.Join(home, info.ID), info, true)
			if err != nil {
				t.Fatal(err)
			}
			reopened, err := projects.Unpack(archive, "")
			if err != nil || len(reopened) != len(first)+1 {
				t.Fatalf("opening generated project ZIP: %v", err)
			}
			for path, content := range first {
				if !bytes.Equal(content, reopened[path]) {
					t.Errorf("project ZIP changed generated %q", path)
				}
			}
		})
	}
}

func TestEngineeringTemplateRejectsUnknownRecipeAndNonportableName(t *testing.T) {
	for _, tt := range []struct{ id, name string }{
		{"", "System"}, {"third-party", "System"},
		{"blank", "CON"}, {"blank", "control"}, {"guided-mbse", "A/Outside"},
		{"cyber-physical", "A'B"}, {"software-architecture", "A\nmodel"},
	} {
		files, view, err := projects.EngineeringTemplateFiles(tt.id, tt.name)
		if err == nil || files != nil || view != nil {
			t.Errorf("unsafe or unsupported template input accepted: %q, %q", tt.id, tt.name)
		}
	}
	files, _, err := projects.EngineeringTemplateFiles("blank", "")
	if err != nil || string(files["models/System.sysml"]) != "package System;\n" {
		t.Fatalf("default model name: %v", err)
	}
}

func TestNativeEngineeringTemplateSources(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires the installed pinned native checker")
	}
	files := map[string]string{}
	for _, tt := range []struct{ id, name string }{
		{"blank", "BlankProject"}, {"guided-mbse", "GuidedProject"}, {"professional-mbse", "ProfessionalProject"},
		{"software-architecture", "SoftwareProject"}, {"cyber-physical", "CyberPhysicalProject"},
	} {
		output, _, err := projects.EngineeringTemplateFiles(tt.id, tt.name)
		if err != nil {
			t.Fatal(err)
		}
		path := "models/" + tt.name + ".sysml"
		files[path] = string(output[path])
	}
	runner := standards.NewRunner(standards.DefaultHome(), os.Getenv("SKYVIEW_SYSML_JAVA"))
	runner.StrictLibrary = true
	result, err := runner.Check(t.Context(), files)
	if err != nil || result.Status != "passed" || result.FilesChecked != len(files) || len(result.Diagnostics) > 0 {
		t.Fatalf("validate five independent template sources: status %s after checking %d, diagnostics %+v, %v", result.Status, result.FilesChecked, result.Diagnostics, err)
	}
	diagnostics, err := runner.Check(t.Context(), map[string]string{"Broken.sysml": "package Broken {"})
	if err != nil || diagnostics.Status != "failed" || !slices.ContainsFunc(diagnostics.Diagnostics, func(d standards.Diagnostic) bool {
		return d.File == "Broken.sysml" && d.Severity == "error"
	}) {
		t.Fatalf("checker did not reject malformed model: %+v, %v", diagnostics, err)
	}
}
