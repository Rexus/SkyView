package standards

import (
	"context"
	"strings"

	skyviewaac "github.com/Rexus/SkyView/libraries/skyview-aac"
)

// RealizationSnapshot records annotations extracted by the same pinned Pilot
// process that validated the submitted source snapshot. Policy and code
// generation are separate consumers of these native facts.
type RealizationSnapshot struct {
	Validation         Result                          `json:"validation"`
	Annotations        []RealizationAnnotation         `json:"annotations"`
	Problems           []Diagnostic                    `json:"problems"`
	Relationships      []NativeRealizationRelationship `json:"relationships"`
	RelationshipIssues []Diagnostic                    `json:"relationshipIssues"`
}

type RealizationAnnotation struct {
	Type       string                      `json:"type"`
	Metadata   RealizationLocation         `json:"metadata"`
	Definition RealizationLocation         `json:"definition"`
	Element    NativeRealizationElement    `json:"element"`
	Properties map[string]RealizationValue `json:"properties"`
}

type RealizationLocation struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type NativeRealizationElement struct {
	RealizationLocation
	Name          string                      `json:"name"`
	QualifiedName string                      `json:"qualifiedName"`
	Kind          string                      `json:"kind"`
	Owner         string                      `json:"owner,omitempty"`
	Types         []string                    `json:"types"`
	Direction     string                      `json:"direction,omitempty"`
	Endpoints     []NativeRealizationEndpoint `json:"endpoints,omitempty"`
	Payload       []NativeRealizationMember   `json:"payload,omitempty"`
	PayloadIssues []string                    `json:"payloadIssues,omitempty"`
}

type NativeRealizationEndpoint struct {
	Role          string   `json:"role"`
	QualifiedName string   `json:"qualifiedName"`
	Chain         []string `json:"chain"`
	File          string   `json:"file,omitempty"`
	Kind          string   `json:"kind"`
	Owner         string   `json:"owner,omitempty"`
	Types         []string `json:"types,omitempty"`
}

type NativeRealizationMember struct {
	RealizationLocation
	Name          string                   `json:"name"`
	QualifiedName string                   `json:"qualifiedName"`
	Kind          string                   `json:"kind"`
	Direction     string                   `json:"direction"`
	Type          string                   `json:"type"`
	TypeKind      string                   `json:"typeKind"`
	Fields        []NativeRealizationField `json:"fields"`
	FieldIssues   []string                 `json:"fieldIssues,omitempty"`
}

type NativeRealizationField struct {
	RealizationLocation
	Name          string `json:"name"`
	QualifiedName string `json:"qualifiedName"`
	Kind          string `json:"kind"`
	Type          string `json:"type"`
	Required      bool   `json:"required"`
}

type NativeRealizationRelationship struct {
	RealizationLocation
	Kind          string                      `json:"kind"`
	QualifiedName string                      `json:"qualifiedName,omitempty"`
	Owner         string                      `json:"owner,omitempty"`
	Negated       bool                        `json:"negated,omitempty"`
	Endpoints     []NativeRealizationEndpoint `json:"endpoints"`
}

type RealizationValue struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func (r *Runner) Realizations(ctx context.Context, files map[string]string) (RealizationSnapshot, error) {
	snapshot := RealizationSnapshot{
		Annotations: []RealizationAnnotation{}, Problems: []Diagnostic{},
		Relationships: []NativeRealizationRelationship{}, RelationshipIssues: []Diagnostic{},
	}
	result, err := r.check(ctx, files, "", nil, &snapshot)
	snapshot.Validation = result
	if err == nil && result.Status == "passed" {
		snapshot.verifyDefinitions(files)
	}
	return snapshot, err
}

func (snapshot *RealizationSnapshot) verifyDefinitions(files map[string]string) {
	// Copying the library between checkouts can change CRLF only. The native
	// validation hash still identifies the original submitted source bytes.
	canonical := strings.ReplaceAll(string(skyviewaac.Source()), "\r\n", "\n")
	verified := make(map[string]bool)
	accepted := snapshot.Annotations[:0]
	for _, entry := range snapshot.Annotations {
		trusted, checked := verified[entry.Definition.File]
		if !checked {
			trusted = strings.ReplaceAll(files[entry.Definition.File], "\r\n", "\n") == canonical
			verified[entry.Definition.File] = trusted
		}
		if trusted {
			accepted = append(accepted, entry)
			continue
		}
		snapshot.Problems = append(snapshot.Problems, Diagnostic{
			File: entry.Metadata.File, Line: entry.Metadata.Line, Column: entry.Metadata.Column,
			Severity: "error", Source: "SkyView realization metadata", Code: "untrustedRealizationDefinition",
			Message: "Realization metadata must resolve to the unmodified SkyViewAaC library source.",
		})
	}
	snapshot.Annotations = accepted
	if len(snapshot.Problems) != 0 {
		// Relationship facts are selected by realization markers. An invalid or
		// untrusted marker cannot expand what the contract consumer sees.
		snapshot.Relationships = snapshot.Relationships[:0]
		snapshot.RelationshipIssues = snapshot.RelationshipIssues[:0]
	}
}
