package sysml

import "iter"

// Severity levels for model diagnostics.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
	SeverityInfo    = "info"
)

// Diagnostic is a parse or semantic message tied to a source location.
type Diagnostic struct {
	Range     *Span  `json:"range,omitempty"`
	Hint      string `json:"hint,omitempty"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	ElementID string `json:"elementId,omitempty"`
}

// Span is a half-open byte range in the source file.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Spans records the source ranges needed for structured editing.
type Spans struct {
	Decl         Span `json:"decl"`
	Name         Span `json:"name"`
	ShortName    Span `json:"shortName"`
	Type         Span `json:"type"`
	Specializes  Span `json:"specializes"`
	Multiplicity Span `json:"multiplicity"`
	Ordered      Span `json:"ordered"`
	Nonunique    Span `json:"nonunique"`
	Expression   Span `json:"expression"`
	Value        Span `json:"value"`
	Doc          Span `json:"doc"`
	DocDecl      Span `json:"docDecl"`
	BodyOpen     int  `json:"bodyOpen"`
	BodyClose    int  `json:"bodyClose"`
}

// DocumentationAnnotation is an owned native doc annotation in source order.
type DocumentationAnnotation struct {
	Name        string `json:"name,omitempty"`
	ShortName   string `json:"shortName,omitempty"`
	Locale      string `json:"locale,omitempty"`
	Text        string `json:"text"`
	Comment     Span   `json:"comment"`
	Declaration Span   `json:"declaration"`
}

// TextualRepresentation is an owned language-tagged annotation. Source and
// Declaration retain the native spelling independently of the display body.
type TextualRepresentation struct {
	Language    string `json:"language"`
	Text        string `json:"text"`
	Source      string `json:"source"`
	Declaration Span   `json:"declaration"`
}

// Element is one SysML element (package, definition, usage, connection, ...).
type Element struct {
	File string `json:"file,omitempty"`
	// DeclarationID is set only on a view-local reference to an inherited occurrence.
	DeclarationID    string `json:"declarationId,omitempty"`
	viewAncestors    []string
	specializations  []specialization
	sourceContext    []contextMember
	targetContext    []contextMember
	multiplicityDecl Span
	Redefines        string `json:"redefines,omitempty"`
	RedefinitionSpan Span   `json:"-"`
	RedefinedID      string `json:"redefinedId,omitempty"`
	// Expressions remain native source; references are resolved without evaluating them.
	Expression             string                  `json:"expression,omitempty"`
	TextualRepresentations []TextualRepresentation `json:"textualRepresentations,omitempty"`
	ConstraintRole         string                  `json:"constraintRole,omitempty"`
	ValueID                string                  `json:"valueId,omitempty"`
	Implicit               bool                    `json:"implicit,omitempty"`
	Negated                bool                    `json:"negated,omitempty"`
	ShortName              string                  `json:"shortName,omitempty"`
	ID                     string                  `json:"id"`
	Name                   string                  `json:"name"`
	Kind                   string                  `json:"kind"`
	IsDef                  bool                    `json:"isDef"`
	Type                   string                  `json:"type,omitempty"`
	Specializes            string                  `json:"specializes,omitempty"`
	Doc                    string                  `json:"doc,omitempty"`
	DocResolved            string                  `json:"docResolved,omitempty"`
	ParentID               string                  `json:"parentId"`
	QName                  string                  `json:"qname"`
	Line                   int                     `json:"line"`
	Col                    int                     `json:"col"`
	Value                  string                  `json:"value,omitempty"`
	Multiplicity           string                  `json:"multiplicity,omitempty"`
	Ordered                bool                    `json:"ordered,omitempty"`
	Nonunique              bool                    `json:"nonunique,omitempty"`
	Direction              string                  `json:"direction,omitempty"`
	Source                 string                  `json:"source,omitempty"`
	Target                 string                  `json:"target,omitempty"`
	Requirement            string                  `json:"requirement,omitempty"`
	Satisfier              string                  `json:"satisfier,omitempty"`
	SourceSpan             Span                    `json:"-"`
	TargetSpan             Span                    `json:"-"`
	RequirementSpan        Span                    `json:"-"`
	SatisfierSpan          Span                    `json:"-"`
	TypeID                 string                  `json:"typeId,omitempty"`
	SpecializesID          string                  `json:"specializesId,omitempty"`
	SpecializesIDs         []string                `json:"specializesIds,omitempty"`
	SourceID               string                  `json:"sourceId,omitempty"`
	TargetID               string                  `json:"targetId,omitempty"`
	SourceNodeID           string                  `json:"sourceNodeId,omitempty"`
	TargetNodeID           string                  `json:"targetNodeId,omitempty"`
	SourcePortID           string                  `json:"sourcePortId,omitempty"`
	TargetPortID           string                  `json:"targetPortId,omitempty"`
	SourceOccurrenceID     string                  `json:"sourceOccurrenceId,omitempty"`
	TargetOccurrenceID     string                  `json:"targetOccurrenceId,omitempty"`
	SourceDiagramIDs       []string                `json:"sourceDiagramIds,omitempty"`
	TargetDiagramIDs       []string                `json:"targetDiagramIds,omitempty"`
	SourceDiagramPortAlias string                  `json:"sourceDiagramPortAlias,omitempty"`
	TargetDiagramPortAlias string                  `json:"targetDiagramPortAlias,omitempty"`
	RequirementID          string                  `json:"requirementId,omitempty"`
	SatisfierID            string                  `json:"satisfierId,omitempty"`
	Children               []string                `json:"children,omitempty"`
	Spans                  Spans                   `json:"spans"`

	Documentation []DocumentationAnnotation `json:"documentation,omitempty"`
	Annotation    *SourceAnnotation         `json:"annotation,omitempty"`
}

type specialization struct {
	name string
	span Span
}

func (e *Element) inheritedIDs() iter.Seq[string] {
	return func(yield func(string) bool) {
		if e.TypeID != "" && !yield(e.TypeID) {
			return
		}
		if len(e.SpecializesIDs) == 0 {
			if e.SpecializesID != "" && !yield(e.SpecializesID) {
				return
			}
		} else {
			for _, id := range e.SpecializesIDs {
				if id != "" && !yield(id) {
					return
				}
			}
		}
		if e.RedefinedID != "" {
			yield(e.RedefinedID)
		}
	}
}

// Model is a parsed SysML v2 file plus semantic annotations.
type Model struct {
	External          []*Element          `json:"external,omitempty"`
	Occurrences       map[string]*Element `json:"occurrences,omitempty"`
	file              string
	files             map[string]string
	siblingReferences map[string][]string
	unprojectedNames  map[string][]string
	// Reference spans support identity-aware edits without rewriting unrelated names.
	References  []Reference         `json:"-"`
	Unsupported []Unsupported       `json:"unsupported,omitempty"`
	RootID      string              `json:"rootId"`
	RootName    string              `json:"rootName"`
	Elements    []*Element          `json:"elements"`
	ByID        map[string]*Element `json:"-"`
	Imports     []string            `json:"imports,omitempty"`
	Diagnostics []Diagnostic        `json:"diagnostics"`
	Content     string              `json:"-"`
}

type Reference struct {
	Span      Span
	ElementID string
}

// Element returns the element with the given id, or nil.
func (m *Model) Element(id string) *Element {
	if m == nil || m.ByID == nil {
		return nil
	}
	return m.ByID[id]
}

// Children returns direct child elements in source order.
func (m *Model) Children(id string) []*Element {
	var out []*Element
	if parent := m.Element(id); parent != nil {
		for _, child := range parent.Children {
			if e := m.Element(child); e != nil {
				out = append(out, e)
			}
		}
	}
	return out
}

func (m *Model) Owns(id string) bool {
	e := m.Element(id)
	return e != nil && (e.File == "" || e.File == m.file)
}

// SiblingUses also covers edits to an owner of a referenced declaration.
func (m *Model) SiblingUses(id string) bool {
	return len(m.siblingReferences[id]) > 0
}

// SiblingReferenceFiles lists the other source files that reference this declaration or its children.
func (m *Model) SiblingReferenceFiles(id string) []string {
	return m.siblingReferences[id]
}

// Depth returns the nesting depth of an element (root = 0).
func (m *Model) Depth(id string) int {
	d := 0
	for e := m.Element(id); e != nil && e.ParentID != ""; e = m.Element(e.ParentID) {
		d++
	}
	return d
}
