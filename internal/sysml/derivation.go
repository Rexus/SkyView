package sysml

import (
	"fmt"
	"slices"
)

const (
	derivationNamespace = "RequirementDerivation"
	derivationType      = "DerivationConnections::Derivation"
	derivationMetadata  = "DerivationMetadata"
	originalMetadata    = "OriginalRequirementMetadata"
	derivedMetadata     = "DerivedRequirementMetadata"
)

// These standard library annotations specialize the native connection and
// give its two reference subsettings their requirement roles (SysML 2.0 §9.6).
func (p *parser) derivationAnnotation(metadata string) bool {
	if p.cur().Text != "#" || p.cur().Quoted ||
		p.peek(1).Text != derivationNamespace || p.peek(1).Quoted ||
		p.peek(2).Text != "::" || p.peek(2).Quoted ||
		p.peek(3).Text != metadata || p.peek(3).Quoted {
		return false
	}
	p.pos += 4
	return true
}

func (p *parser) parseDerivation(parent string, start Token) {
	connection := p.pos
	unsupported := func() {
		p.pos = connection
		p.unsupported(start, "only named requirement derivations with one explicit original end and one explicit derived end are projected")
		p.skipDeclaration()
	}
	if !p.accept("connection") {
		unsupported()
		return
	}
	name := p.cur()
	if name.Kind != TokIdent || name.Text == "" || !name.Quoted && !validSimpleName(name.Text) {
		unsupported()
		return
	}
	p.next()
	open := p.cur()
	if !p.accept("{") {
		unsupported()
		return
	}
	var original, derived endpoint
	for range 2 {
		for p.cur().Kind == TokComment {
			p.next()
		}
		if !p.accept("end") {
			unsupported()
			return
		}
		var role *endpoint
		switch {
		case p.derivationAnnotation(originalMetadata):
			role = &original
		case p.derivationAnnotation(derivedMetadata):
			role = &derived
		}
		if role == nil || role.path != "" || !p.accept("::>") && !p.accept("references") {
			unsupported()
			return
		}
		// The supported form binds direct requirements of the owning package.
		reference := p.cur()
		if reference.Kind != TokIdent || reference.Text == "" {
			unsupported()
			return
		}
		p.next()
		*role = endpoint{reference.Text, Span{reference.Start, reference.End}}
		if !p.accept(";") {
			unsupported()
			return
		}
	}
	for p.cur().Kind == TokComment {
		p.next()
	}
	close := p.cur()
	if !p.accept("}") {
		unsupported()
		return
	}
	relation := p.behaviorElement(parent, start, "derivation", name.Text, Span{name.Start, name.End})
	relation.Spans.Decl.End = close.End
	relation.Spans.BodyOpen, relation.Spans.BodyClose = open.Start, close.Start
	relation.Source, relation.SourceSpan = original.path, original.span
	relation.Target, relation.TargetSpan = derived.path, derived.span
}

func derivationNamespaceShadowed(model *Model, owner *Element) bool {
	for scope := owner; scope != nil; scope = model.Element(scope.ParentID) {
		if ownerNames(model, scope)[derivationNamespace] {
			return true
		}
	}
	return false
}

func directDerivationRequirement(owner, element *Element) bool {
	return relationshipEndpoint(element, owner) && element.Kind == "requirement" && !element.IsDef &&
		element.ParentID == owner.ID && element.File == owner.File
}

func (p *parser) resolveDerivation(relation *Element) {
	owner := p.model.Element(relation.ParentID)
	shadowed := derivationNamespaceShadowed(p.model, owner) || p.lexicalMember(owner, derivationNamespace, nil, true).found()
	for _, document := range p.documents {
		shadowed = shadowed || slices.Contains(document.model.unprojectedNames["root"], derivationNamespace)
	}
	if owner == nil || owner.Kind != "package" || shadowed {
		p.diagRange(SeverityWarning, "Requirement derivation needs a package and an unambiguous standard RequirementDerivation namespace", relation.Spans.Decl, relation.ID)
		return
	}
	original, _ := p.resolveFeature(owner, relation.Source, relation.SourceSpan)
	derived, _ := p.resolveFeature(owner, relation.Target, relation.TargetSpan)
	unprojected := p.model.unprojectedNames[owner.ID]
	if !directDerivationRequirement(owner, original) || !directDerivationRequirement(owner, derived) || original == derived ||
		slices.Contains(unprojected, relation.Source) || slices.Contains(unprojected, relation.Target) {
		p.diagRange(SeverityWarning, "The original and derived ends must reference two different requirement usages in this package", relation.Spans.Decl, relation.ID)
		return
	}
	relation.Type, relation.TypeID = derivationType, "builtin:"+derivationType
	relation.SourceID, relation.SourceNodeID = original.ID, original.ID
	relation.TargetID, relation.TargetNodeID = derived.ID, derived.ID
}

func derivationReferences(src string, model *Model, owner *Element, sourceID, targetID, editing string) (string, string, error) {
	if owner == nil || owner.Kind != "package" || owner.Implicit || !model.Owns(owner.ID) || derivationNamespaceShadowed(model, owner) {
		return "", "", fmt.Errorf("select a writable package with an unambiguous standard RequirementDerivation namespace")
	}
	original, derived := model.Element(sourceID), model.Element(targetID)
	if !directDerivationRequirement(owner, original) || !directDerivationRequirement(owner, derived) || original == derived ||
		slices.Contains(model.unprojectedNames[owner.ID], original.Name) || slices.Contains(model.unprojectedNames[owner.ID], derived.Name) {
		return "", "", fmt.Errorf("select two different named requirement usages in the same package")
	}
	for _, relation := range model.Children(owner.ID) {
		if relation.ID != editing && relation.Kind == "derivation" && relation.SourceID == sourceID && relation.TargetID == targetID {
			return "", "", fmt.Errorf("this derivation already exists between the selected requirements")
		}
	}
	return connectionName(src, original), connectionName(src, derived), nil
}

func addNativeDerivation(src string, before *Model, request RelationshipDeclaration) (string, *Model, string, error) {
	owner := before.Element(request.Parent)
	sourceRef, targetRef, err := derivationReferences(src, before, owner, request.SourceID, request.TargetID, "")
	if err != nil {
		return "", before, "", err
	}
	name := nextRelationshipName(before, owner, "derivation")
	indent := lineIndentAt(src, owner.Spans.Decl.Start) + "    "
	declaration := "#" + derivationNamespace + "::" + derivationMetadata + " connection " + name + " {\n" +
		indent + "    end #" + derivationNamespace + "::" + originalMetadata + " ::> " + sourceRef + ";\n" +
		indent + "    end #" + derivationNamespace + "::" + derivedMetadata + " ::> " + targetRef + ";\n" + indent + "}"
	return appendCoreRelationship(src, before, owner, name, "derivation",
		PortEndpoint{request.SourceID, request.SourceID}, PortEndpoint{request.TargetID, request.TargetID}, declaration)
}

func retargetNativeDerivation(src string, before *Model, relation, owner *Element, sourceID, targetID string) (string, *Model, error) {
	sourceRef, targetRef, err := derivationReferences(src, before, owner, sourceID, targetID, relation.ID)
	if err != nil {
		return "", before, err
	}
	return retargetReferences(src, before, relation, PortEndpoint{sourceID, sourceID}, PortEndpoint{targetID, targetID}, sourceRef, targetRef)
}
