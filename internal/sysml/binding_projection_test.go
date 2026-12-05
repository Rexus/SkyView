package sysml

import (
	"reflect"
	"strings"
	"testing"
)

const bindingProbe = `package BindingProbe {
    part def ClusterConfiguration;
    part def PlatformConfiguration { part lab : ClusterConfiguration; }
    part def Service { ref part configuration : ClusterConfiguration; }
    part def ApplicationService;
    part def System {
        ref part configuration : PlatformConfiguration;
        part <'ROLE'> 'Lab Service' : Service;
        part Applications : ApplicationService;
        bind 'Lab Service'.configuration = configuration.lab;
        dependency <'RUNTIME'> 'Execution platform' from Applications to 'Lab Service';
    }
}`

func TestOuterBindingKeepsFeatureAndDependencyIdentity(t *testing.T) {
	const owner = "BindingProbe::System::"
	const anonymous = "bind 'Lab Service'.configuration = configuration.lab;"
	for _, test := range []struct {
		label, role, roleSource, declaration, name, shortName string
	}{
		{label: "quoted", role: "Lab Service", roleSource: "'Lab Service'", declaration: anonymous},
		{label: "unquoted", role: "LabService", roleSource: "LabService", declaration: "bind LabService.configuration = configuration.lab;"},
		{label: "named", role: "Lab Service", roleSource: "'Lab Service'", name: "Primary binding", shortName: "LINK",
			declaration: "binding <'LINK'> 'Primary binding' bind 'Lab Service'.configuration = configuration.lab;"},
	} {
		t.Run(test.label, func(t *testing.T) {
			source := strings.ReplaceAll(strings.Replace(bindingProbe, anonymous, test.declaration, 1),
				"'Lab Service'", test.roleSource)
			model := Parse(source)
			if len(model.Diagnostics) != 0 || len(model.Unsupported) != 0 || model.Content != source {
				t.Fatalf("unexpected projection outcome: diagnostics=%+v unsupported=%+v", model.Diagnostics, model.Unsupported)
			}
			roleID := owner + test.role
			role := model.Element(roleID)
			dependency := model.Element(owner + "Execution platform")
			if role == nil || role.Kind != "part" || role.ShortName != "ROLE" ||
				dependency == nil || dependency.SourceID != owner+"Applications" || dependency.TargetID != roleID {
				t.Fatalf("binding displaced the actual role or dependency: role=%+v dependency=%+v", role, dependency)
			}
			var binding *Element
			for _, element := range model.Children(strings.TrimSuffix(owner, "::")) {
				if element.ID != roleID && element.Name == test.role {
					t.Fatalf("fabricated a sibling declaration for the binding source: %+v", element)
				}
				if element.Kind == "binding" {
					binding = element
				}
			}
			if binding == nil {
				t.Fatal("binding relationship was not projected")
			}
			if binding.Name != test.name || binding.ShortName != test.shortName ||
				binding.Source != test.roleSource+".configuration" || binding.Target != "configuration.lab" ||
				binding.SourceID != "BindingProbe::Service::configuration" ||
				binding.TargetID != "BindingProbe::PlatformConfiguration::lab" ||
				binding.SourceNodeID != roleID || binding.TargetNodeID != owner+"configuration" {
				t.Fatalf("incorrect binding endpoints or identity: %+v", binding)
			}
			if test.name != "" && binding.ID != owner+test.name ||
				test.name == "" && !strings.HasPrefix(binding.ID, owner+"_binding_") {
				t.Fatalf("incorrect binding identity %q", binding.ID)
			}
			if got := source[binding.Spans.Decl.Start:binding.Spans.Decl.End]; got != test.declaration {
				t.Fatalf("declaration span got %q; want %q", got, test.declaration)
			}
			if got := source[binding.SourceSpan.Start:binding.SourceSpan.End]; got != test.roleSource+".configuration" {
				t.Fatalf("source path span got %q", got)
			}
			if got := source[binding.TargetSpan.Start:binding.TargetSpan.End]; got != "configuration.lab" {
				t.Fatalf("target path span got %q", got)
			}
			if span := binding.Spans.ShortName; test.shortName != "" && source[span.Start:span.End] != "'"+test.shortName+"'" {
				t.Fatalf("short name span does not select %q: %+v", test.shortName, span)
			}
			var references []string
			for _, ref := range model.References {
				if ref.Span.Start >= binding.SourceSpan.Start && ref.Span.End <= binding.TargetSpan.End {
					references = append(references, source[ref.Span.Start:ref.Span.End]+"="+ref.ElementID)
				}
			}
			want := []string{
				test.roleSource + "=" + roleID,
				"configuration=BindingProbe::Service::configuration",
				"configuration=" + owner + "configuration",
				"lab=BindingProbe::PlatformConfiguration::lab",
			}
			if !reflect.DeepEqual(references, want) {
				t.Fatalf("source references got %v; want %v", references, want)
			}
		})
	}
}

func TestAnonymousBindingViewIdentitySurvivesFormatting(t *testing.T) {
	const declaration = "bind 'Lab Service'.configuration = configuration.lab;"
	const reformatted = "bind 'Lab Service' . configuration = 'configuration' . 'lab';"
	source := strings.Replace(bindingProbe, declaration, declaration+"\n        "+declaration, 1)
	original, updated := Parse(source), Parse("\n"+strings.ReplaceAll(source, declaration, reformatted))
	if len(original.Diagnostics) != 0 || len(updated.Diagnostics) != 0 {
		t.Fatalf("unexpected binding diagnostics before or after formatting: %v, %v", original.Diagnostics, updated.Diagnostics)
	}
	keys := map[string]bool{}
	for _, before := range original.Elements {
		if before.Kind != "binding" {
			continue
		}
		key := before.ViewKey()
		if before.Name != "" || keys[key] {
			t.Fatalf("anonymous binding lost its distinct identity: %+v", before)
		}
		keys[key] = true
		after, err := updated.Select(key)
		if err != nil || after.ID != before.ID || after.SourceID != before.SourceID || after.TargetID != before.TargetID {
			t.Fatalf("saved binding identity %q changed after formatting: %+v, %v", key, after, err)
		}
		if after.Line != before.Line+1 || after.Source != "'Lab Service' . configuration" || after.Target != "'configuration' . 'lab'" {
			t.Fatalf("binding should retain the revised location and spelling: %+v", after)
		}
	}
	if len(keys) != 2 {
		t.Fatalf("expected two anonymous binding identities, got %v", keys)
	}
}

func TestOuterBindingDoesNotRelaxDependencyEndpointSyntax(t *testing.T) {
	source := strings.Replace(bindingProbe,
		"from Applications to 'Lab Service'", "from 'Lab Service'.configuration to Applications", 1)
	model := Parse(source)
	dependency := model.Element("BindingProbe::System::Execution platform")
	if dependency == nil || dependency.SourceID != "" || dependency.TargetID != "BindingProbe::System::Applications" {
		t.Fatalf("feature chain became a dependency endpoint: %+v", dependency)
	}
	if len(model.Diagnostics) != 1 || model.Diagnostics[0].ElementID != dependency.ID ||
		!strings.Contains(model.Diagnostics[0].Message, "dependency source") {
		t.Fatalf("expected a diagnostic at the invalid dependency endpoint: %+v", model.Diagnostics)
	}
}
