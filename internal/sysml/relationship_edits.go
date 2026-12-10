package sysml

import (
	"fmt"
	"slices"
	"strings"
)

// RelationshipDeclaration identifies the native owner and the two selected
// declarations. The server derives the textual references from those IDs.
type RelationshipDeclaration struct {
	Kind      string        `json:"kind"`
	Parent    string        `json:"parent"`
	SourceID  string        `json:"sourceId"`
	TargetID  string        `json:"targetId"`
	PayloadID string        `json:"payloadId,omitempty"`
	From      *PortEndpoint `json:"from,omitempty"`
	To        *PortEndpoint `json:"to,omitempty"`
}

// AddRelationship authors one supported binary usage and checks its projected
// kind, scope and endpoints before the caller writes the source.
func AddRelationship(src string, before *Model, request RelationshipDeclaration) (string, *Model, string, error) {
	if request.Kind == "interface" {
		return addPortInterface(src, before, request)
	}
	if request.From != nil || request.To != nil {
		return "", before, "", fmt.Errorf("port occurrence endpoints are only accepted for interfaces here")
	}
	if request.Kind == "flow" {
		return addTypedFlow(src, before, request)
	}
	if request.Kind == "message" {
		return addNativeMessage(src, before, request)
	}
	if request.Kind == "derivation" {
		return addNativeDerivation(src, before, request)
	}
	if request.Kind == "succession" {
		return addLinearSuccession(src, before, request)
	}
	kind := request.Kind
	owner := before.Element(request.Parent)
	from, to := before.Element(request.SourceID), before.Element(request.TargetID)
	if owner == nil || !before.Owns(owner.ID) || owner.Implicit ||
		!slices.Contains([]string{"root", "package", "part"}, owner.Kind) {
		return "", before, "", fmt.Errorf("select a writable package or part as the relationship owner")
	}
	if !relationshipEndpoint(from, owner) || !relationshipEndpoint(to, owner) || from.ID == to.ID {
		return "", before, "", fmt.Errorf("select two different named endpoint declarations")
	}
	if kind == "verify" {
		return addVerificationRelationship(src, before, from, to)
	}
	if !relationshipVisibleFrom(src, before, owner, from) || !relationshipVisibleFrom(src, before, owner, to) {
		return "", before, "", fmt.Errorf("a selected endpoint is private or protected outside this scope")
	}
	if err := relationshipRoles(kind, owner, from, to); err != nil {
		return "", before, "", err
	}
	if (kind == "binding" || kind == "connection") && (!before.Owns(from.ID) || !before.Owns(to.ID)) {
		return "", before, "", fmt.Errorf("select endpoints in the same model file as this %s", kind)
	}
	for _, e := range before.Children(owner.ID) {
		if e.Kind != kind || e.IsDef || e.Negated {
			continue
		}
		if e.SourceID == from.ID && e.TargetID == to.ID ||
			(kind == "binding" || kind == "connection") && e.SourceID == to.ID && e.TargetID == from.ID {
			return "", before, "", fmt.Errorf("this %s already exists between the selected endpoints", kind)
		}
	}

	source := relationshipReference(src, before, owner, from, kind == "dependency")
	target := relationshipReference(src, before, owner, to, kind == "dependency")
	if source == "" || target == "" {
		return "", before, "", fmt.Errorf("the endpoints cannot be referenced from the selected owner")
	}
	var text string
	if kind == "satisfy" {
		text = "satisfy " + target + " by " + source + ";"
	} else {
		name := nextRelationshipName(before, owner, kind)
		switch kind {
		case "dependency":
			text = "dependency " + name + " from " + source + " to " + target + ";"
		case "allocation":
			text = "allocation " + name + " allocate " + source + " to " + target + ";"
		case "binding":
			text = "binding " + name + " bind " + source + " = " + target + ";"
		case "connection":
			text = "connection " + name + " connect " + source + " to " + target + ";"
		}
	}
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	childIndent := indent + "    "
	if owner.Kind == "root" {
		childIndent = ""
	}
	edited, err := insertChild(src, owner, text, indent, childIndent)
	if err != nil {
		return "", before, "", err
	}
	after, err := ValidateEdit(before, edited)
	if err != nil {
		return "", after, "", err
	}
	for _, e := range after.Children(owner.ID) {
		if before.Element(e.ID) == nil && e.Kind == kind && !e.IsDef && !e.Negated &&
			e.SourceID == from.ID && e.TargetID == to.ID {
			return edited, after, e.ID, nil
		}
	}
	return "", after, "", fmt.Errorf("the selected %s endpoints do not resolve from this owner", kind)
}

func nextRelationshipName(model *Model, owner *Element, kind string) string {
	names := ownerNames(model, owner)
	prefix := "my" + strings.ToUpper(kind[:1]) + kind[1:]
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s%d", prefix, i)
		if !names[candidate] {
			return candidate
		}
	}
}

func addVerificationRelationship(src string, before *Model, from, to *Element) (string, *Model, string, error) {
	if from.IsDef || from.Kind != "verification" && from.Kind != "verification case" || !before.Owns(from.ID) ||
		to.IsDef || to.Kind != "requirement" {
		return "", before, "", fmt.Errorf("select a writable verification case usage and a requirement usage")
	}
	var objective *Element
	for _, e := range before.Children(from.ID) {
		if e.Kind == "objective" && !e.IsDef && !e.Implicit {
			if objective != nil {
				return "", before, "", fmt.Errorf("the case must own one unambiguous objective")
			}
			objective = e
		}
	}
	if objective == nil || !relationshipVisibleFrom(src, before, objective, to) {
		return "", before, "", fmt.Errorf("the case needs an explicit objective that can reference the requirement")
	}
	for _, e := range before.Children(objective.ID) {
		if e.Kind == "verify" && e.RequirementID == to.ID {
			return "", before, "", fmt.Errorf("the case already verifies this requirement")
		}
	}
	target := relationshipReference(src, before, objective, to, false)
	if target == "" {
		return "", before, "", fmt.Errorf("the requirement cannot be referenced from the objective")
	}
	indent := lineIndentAt(src, objective.Spans.Decl.Start)
	edited, err := insertChild(src, objective, "verify "+target+";", indent, indent+"    ")
	if err != nil {
		return "", before, "", err
	}
	after, err := ValidateEdit(before, edited)
	if err != nil {
		return "", after, "", err
	}
	for _, e := range after.Children(objective.ID) {
		if before.Element(e.ID) == nil && e.Kind == "verify" && e.SourceID == from.ID && e.TargetID == to.ID {
			return edited, after, e.ID, nil
		}
	}
	return "", after, "", fmt.Errorf("the requirement did not resolve from the selected verification objective")
}

func relationshipEndpoint(e, owner *Element) bool {
	return e != nil && e.ID != owner.ID && e.Kind != "root" && !e.Implicit && e.Name != "" &&
		e.Spans.Name.End > e.Spans.Name.Start && (!isRelationship(e) || e.IsDef)
}

func relationshipSource(src string, model *Model, element *Element) string {
	if !model.Owns(element.ID) {
		return model.files[element.File]
	}
	return src
}

func relationshipVisibleFrom(src string, model *Model, owner, endpoint *Element) bool {
	inside := map[string]bool{}
	for e := owner; e != nil; e = model.Element(e.ParentID) {
		inside[e.ID] = true
	}
	for e := endpoint; e != nil && e.Kind != "root"; e = model.Element(e.ParentID) {
		text := relationshipSource(src, model, e)
		start, end := e.Spans.Decl.Start, e.Spans.Name.Start
		if inside[e.ParentID] || start < 0 || end <= start || end > len(text) {
			continue
		}
		for _, token := range Lex(text[start:end]) {
			if token.Kind == TokIdent && !token.Quoted && (token.Text == "private" || token.Text == "protected") {
				return false
			}
		}
	}
	return true
}

func relationshipRoles(kind string, owner, from, to *Element) error {
	switch kind {
	case "dependency":
		return nil
	case "allocation":
		eligible := []string{"part", "item", "action", "state", "occurrence"}
		if !from.IsDef && !to.IsDef && slices.Contains(eligible, from.Kind) && slices.Contains(eligible, to.Kind) {
			return nil
		}
	case "binding":
		if !from.IsDef && !to.IsDef && from.Kind == "attribute" && to.Kind == "attribute" &&
			from.ParentID == owner.ID && to.ParentID == owner.ID && from.TypeID != "" && from.TypeID == to.TypeID {
			return nil
		}
	case "connection":
		if !from.IsDef && !to.IsDef && from.Kind == "part" && to.Kind == "part" &&
			from.ParentID == owner.ID && to.ParentID == owner.ID {
			return nil
		}
	case "satisfy":
		if !from.IsDef && !to.IsDef && from.Kind == "part" && to.Kind == "requirement" {
			return nil
		}
	default:
		return fmt.Errorf("unsupported graphical relationship %q", kind)
	}
	return fmt.Errorf("the selected endpoint roles are incompatible with %s", kind)
}

func relationshipReference(src string, model *Model, owner, endpoint *Element, qualifiedOnly bool) string {
	var path []*Element
	for current := endpoint; current != nil && current.Kind != "root"; current = model.Element(current.ParentID) {
		if current.Name == "" || current.Implicit {
			return ""
		}
		path = append(path, current)
		if current.ParentID == owner.ID {
			break
		}
	}
	slices.Reverse(path)
	var ref strings.Builder
	for i, el := range path {
		if i > 0 {
			parent := path[i-1]
			if qualifiedOnly || parent.Kind == "package" || parent.IsDef {
				ref.WriteString("::")
			} else {
				ref.WriteByte('.')
			}
		}
		ref.WriteString(connectionName(relationshipSource(src, model, el), el))
	}
	return ref.String()
}
