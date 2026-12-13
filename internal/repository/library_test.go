package repository

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/libraries/skyview-aac"
)

func TestInspectRealizationLibrary(t *testing.T) {
	settings := projects.DefaultMethodology()
	readUnexpected := func(string, int64) ([]byte, error) {
		t.Fatal("unconfigured library triggered a project read")
		return nil, nil
	}
	if got := InspectRealizationLibrary(settings, readUnexpected); got != nil {
		t.Fatalf("unconfigured library returned %+v", got)
	}
	settings.Dependencies = []projects.MethodologyDependency{{
		ID: skyviewaac.ID, Version: skyviewaac.Version, SHA256: skyviewaac.SHA256,
	}}
	source := skyviewaac.Source()
	for _, tt := range []struct {
		name   string
		source []byte
		err    error
		status string
	}{
		{name: "pinned source", source: source, status: "available"},
		{name: "same source with CRLF", source: bytes.ReplaceAll(source, []byte("\n"), []byte("\r\n")), status: "available"},
		{name: "different source", source: []byte("package SkyViewAaC {}"), status: "source-mismatch"},
		{name: "missing", err: os.ErrNotExist, status: "missing"},
		{name: "unsafe or unreadable", err: errors.New("unavailable"), status: "unreadable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := InspectRealizationLibrary(settings, func(name string, limit int64) ([]byte, error) {
				if name != "models/libraries/"+skyviewaac.Filename || limit < int64(len(tt.source)) {
					t.Fatalf("unexpected bounded read for %q with limit %d", name, limit)
				}
				return tt.source, tt.err
			})
			if got == nil || got.Status != tt.status {
				t.Fatalf("library status = %+v, want %q", got, tt.status)
			}
			if (len(got.Definitions) > 0) != (tt.status == "available") {
				t.Fatalf("catalogue did not follow library status %q", tt.status)
			}
			if tt.status == "available" {
				if !reflect.DeepEqual(got.Definitions, realizationDefinitions) {
					t.Fatal("library did not return all pinned definitions")
				}
				got.Definitions[0].AppliesTo[0] = "mutated"
				if realizationDefinitions[0].AppliesTo[0] == "mutated" {
					t.Fatal("a result shared mutable target kinds with the catalogue")
				}
			}
		})
	}
	settings.Dependencies[0].SHA256 = "wrong"
	if got := InspectRealizationLibrary(settings, readUnexpected); got == nil || got.Status != "unsupported-pin" || len(got.Definitions) != 0 {
		t.Fatalf("wrong pin reported %+v", got)
	}
}

func TestRealizationCatalogueMatchesPinnedSource(t *testing.T) {
	module := ""
	next := 0
	for i, line := range strings.Split(string(skyviewaac.Source()), "\n") {
		fields := strings.Fields(line)
		if strings.HasPrefix(line, "    package ") && len(fields) >= 2 {
			module = fields[1]
		}
		if len(fields) < 3 || fields[1] != "def" || (fields[0] != "metadata" && fields[0] != "enum") {
			continue
		}
		if next >= len(realizationDefinitions) {
			t.Fatalf("source definition %s::%s is missing from the catalogue", module, fields[2])
		}
		kind := fields[0]
		if kind == "enum" {
			kind = "enumeration"
		}
		definition := realizationDefinitions[next]
		if definition.QualifiedName != "SkyViewAaC::"+module+"::"+fields[2] || definition.Name != fields[2] ||
			definition.Kind != kind || definition.Line != i+1 || definition.Column != strings.Index(line, fields[0])+1 ||
			definition.Support == "" || len(definition.AppliesTo) == 0 {
			t.Errorf("catalogue entry %+v does not describe %s::%s on line %d", definition, module, fields[2], i+1)
		}
		next++
	}
	if next != len(realizationDefinitions) {
		t.Fatalf("source has %d definitions, catalogue has %d", next, len(realizationDefinitions))
	}
}
