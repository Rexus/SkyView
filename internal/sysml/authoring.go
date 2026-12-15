package sysml

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Simple names must avoid the reserved words in the SysML v2 textual notation.
var reservedNames = strings.Fields(`
	about abstract accept action actor after alias all allocate allocation analysis and as assert assign assume at attribute
	bind binding by calc case comment concern connect connection constant constraint crosses decide def default defined dependency
	derived do doc else end entry enum event exhibit exit expose false filter first flow for fork frame from hastype if implies
	import in include individual inout interface istype item join language library locale loop merge message meta metadata
	nonunique not null objective occurrence of or ordered out package parallel part perform port private protected public
	redefines ref references render rendering rep require requirement return satisfy send snapshot specializes stakeholder
	standard state subject subsets succession terminate then timeslice to transition true until use variant variation verification
	verify via view viewpoint when while xor
`)

func validSimpleName(name string) bool {
	return identRe.MatchString(name) && !slices.Contains(reservedNames, name)
}

// ValidBasicName reports whether graphical authoring can use this name unquoted.
func ValidBasicName(name string) bool { return validSimpleName(name) }

// ElementDeclaration describes one graphical edit. A blank name requests a
// name in the native owner, including elements that the diagram hides.
type ElementDeclaration struct {
	Kind, Name, Type, Doc, Value string
	IsDef, WithDefinition        bool
	About                        string
	CommentText                  string
	TargetID                     string `json:"targetId,omitempty"`
}

// AddCreatedSatisfaction requires two native usages owned by the selected
// container. Its caller writes the new element and the relation together.
func AddCreatedSatisfaction(src string, model *Model, parent, createdID, existingID string) (string, *Model, string, error) {
	return AddCreatedRelationship(src, model, parent, createdID, existingID, "satisfy")
}

// AddCreatedRelationship completes the supported create-and-link operations in
// memory so the caller can persist the new usage and its native relationship together.
func AddCreatedRelationship(src string, model *Model, parent, createdID, existingID, kind string) (string, *Model, string, error) {
	created, existing := model.Element(createdID), model.Element(existingID)
	if created == nil || existing == nil || created == existing || !model.Owns(createdID) || !model.Owns(existingID) ||
		created.IsDef || existing.IsDef || created.Implicit || existing.Implicit ||
		created.ParentID != parent || existing.ParentID != parent {
		return "", model, "", fmt.Errorf("select an authored sibling in the same model container")
	}
	source, target := existing, created
	switch kind {
	case "", "satisfy":
		kind = "satisfy"
		if created.Kind != "requirement" {
			source, target = created, existing
		}
	case "allocation":
		if existing.Kind != "action" || created.Kind != "part" {
			return "", model, "", fmt.Errorf("select an action usage to allocate to a new part")
		}
	case "derivation", "verify":
		// The native relationship editors check the original requirement or
		// verification objective and the new requirement in their own scopes.
	default:
		return "", model, "", fmt.Errorf("unsupported create-and-link relationship %q", kind)
	}
	return AddRelationship(src, model, RelationshipDeclaration{
		Kind: kind, Parent: parent, SourceID: source.ID, TargetID: target.ID,
	})
}

var authoredKinds = map[string]string{
	"package": "Package", "part": "Part", "port": "Port", "attribute": "Attribute",
	"requirement": "Requirement", "action": "Action", "state": "State", "item": "Item",
	"enum": "Enum", "interface": "Interface", "concern": "Concern",
	"view": "View", "viewpoint": "Viewpoint", "comment": "Comment", "metadata": "Metadata",
	"constraint": "Constraint", "calc": "Calc", "use case": "UseCase",
	"analysis": "Analysis", "verification": "Verification",
	"occurrence": "Occurrence", "event occurrence": "Event", "connection": "Connection",
}

func structuralKind(kind string) bool {
	switch kind {
	case "part", "item", "attribute", "port":
		return true
	default:
		return false
	}
}

func canCreateDeclaration(owner *Element, kind string, definition bool) bool {
	if owner.Implicit || isRelationship(owner) || owner.Kind == "constraint" || owner.Kind == "entry" {
		return false
	}
	if kind == "event occurrence" {
		return !definition && owner.Kind == "part" && !owner.IsDef
	}
	if owner.Kind == "root" || owner.Kind == "package" {
		return true
	}
	if structuralKind(kind) {
		switch owner.Kind {
		case "part", "item":
			return true
		case "port":
			return definition || kind == "attribute" || kind == "port"
		}
	}
	if kind == "attribute" {
		switch authoredKind(owner.Kind) {
		case "action", "state", "requirement", "use case", "analysis", "verification", "calc":
			return true
		}
	}
	if !definition && (kind == "comment" || kind == "metadata") {
		return owner.Kind == "part" || owner.Kind == "item"
	}
	if definition {
		return false
	}
	switch kind {
	case "action":
		return owner.Kind == "part" || owner.Kind == "action"
	case "state":
		return owner.Kind == "part" || owner.Kind == "state"
	case "requirement":
		return owner.Kind == "part" || owner.Kind == "requirement"
	}
	return false
}

// CheckAuthoringType rejects known incompatible types. The lightweight model
// cannot determine conformance for every library reference.
func CheckAuthoringType(m *Model, id string) error {
	element := m.Element(id)
	if element == nil {
		return nil
	}
	if element.Kind == "metadata" && !element.IsDef {
		return checkMetadataMarker(m, element)
	}
	if element.Type == "" {
		return nil
	}
	kind := authoredKind(element.Kind)
	if _, supported := authoredKinds[kind]; !supported || kind == "connection" || kind == "package" {
		return nil
	}
	if element.IsDef {
		return fmt.Errorf("type applies to usages. Edit definition specialization in Code")
	}
	if strings.HasPrefix(element.TypeID, "builtin:") {
		if element.Kind == "attribute" {
			return nil
		}
		return fmt.Errorf("type %q is a datatype. Choose a %s definition", element.Type, element.Kind)
	}
	typ := m.Element(element.TypeID)
	if typ == nil {
		return nil
	}
	typeKind := authoredKind(typ.Kind)
	compatibleDefinition := typeKind == kind ||
		kind == "item" && typeKind == "part" ||
		kind == "attribute" && typeKind == "enum" ||
		kind == "requirement" && (typeKind == "concern" || typeKind == "viewpoint") ||
		kind == "constraint" && (typeKind == "requirement" || typeKind == "concern" || typeKind == "viewpoint") ||
		kind == "occurrence" && (typeKind == "part" || typeKind == "item" || typeKind == "action" ||
			typeKind == "state" || typeKind == "use case" || typeKind == "analysis" || typeKind == "verification")
	if typ.IsDef && compatibleDefinition || kind == "attribute" && typeKind == "datatype" {
		return nil
	}
	if _, known := authoredKinds[typeKind]; !known && typeKind != "datatype" {
		// KerML classifiers need native conformance, even if a name resolves.
		return nil
	}
	return fmt.Errorf("type %q is incompatible with a %s usage. Choose a compatible definition", element.Type, element.Kind)
}

func authoredKind(kind string) string {
	kind = strings.TrimSpace(kind)
	switch kind {
	case "use":
		return "use case"
	case "analysis case":
		return "analysis"
	case "verification case":
		return "verification"
	default:
		return kind
	}
}

// NextElementName is shared by graphical creation and Code snippets.
func NextElementName(m *Model, owner *Element, kind string, isDef bool) (string, error) {
	return nextElementName(m, owner, kind, isDef, "", nil)
}

// StyledElementName applies an optional naming convention before checking the native owner for conflicts.
func StyledElementName(m *Model, owner *Element, kind string, isDef bool, style func(string, bool, string) string) (string, error) {
	return nextElementName(m, owner, kind, isDef, "", style)
}

func nextElementName(m *Model, owner *Element, kind string, isDef bool, reserved string, style func(string, bool, string) string) (string, error) {
	prefix, supported := authoredKinds[authoredKind(kind)]
	if !supported {
		return "", fmt.Errorf("unsupported declaration kind %q", kind)
	}
	if owner == nil {
		return "", fmt.Errorf("parent container not found")
	}
	if isDef && kind != "package" {
		prefix += "Def"
	}
	names := ownerNames(m, owner)
	for n := 1; ; n++ {
		name := "my" + prefix + strconv.Itoa(n)
		if style != nil {
			name = style(kind, isDef, name)
		}
		if !names[name] && name != reserved {
			return name, nil
		}
	}
}

func ownerNames(m *Model, owner *Element) map[string]bool {
	names := make(map[string]bool)
	visited := make(map[string]bool)
	pending := []*Element{owner}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if current == nil || visited[current.ID] {
			continue
		}
		visited[current.ID] = true
		for _, child := range m.Children(current.ID) {
			names[child.Name] = true
			names[child.ShortName] = true
		}
		for _, annotation := range current.Documentation {
			names[annotation.Name] = true
			names[annotation.ShortName] = true
		}
		for _, name := range m.unprojectedNames[current.ID] {
			names[name] = true
		}
		for base := range current.inheritedIDs() {
			pending = append(pending, m.Element(base))
		}
	}
	if owner.ID == m.RootID {
		for _, child := range m.External {
			if child.ParentID == m.RootID {
				names[child.Name] = true
				names[child.ShortName] = true
			}
		}
	}
	return names
}

// DeclarationOwner returns the innermost source body enclosing the edit.
func DeclarationOwner(m *Model, offset int) *Element {
	owner := m.Element(m.RootID)
	for _, e := range m.Elements {
		close := e.Spans.BodyClose
		if close < 0 {
			close = len(m.Content)
		}
		if e.Spans.BodyOpen >= 0 && e.Spans.BodyOpen < offset && offset <= close &&
			(owner.ID == m.RootID || owner.Spans.BodyOpen < e.Spans.BodyOpen) {
			owner = e
		}
	}
	return owner
}

func DeclaredChild(m *Model, parentID, name string) *Element {
	for _, child := range m.Children(parentID) {
		if child.Name == name {
			return child
		}
	}
	return nil
}

// CreateElement authors and checks one declaration or an explicit part pair
// in memory. The caller publishes the returned source in a single write.
func CreateElement(src string, before *Model, parentID string, req ElementDeclaration) (string, *Model, string, error) {
	return CreateElementWithNaming(src, before, parentID, req, nil)
}

// CreateElementWithNaming uses the project convention for generated names within a native owner.
func CreateElementWithNaming(src string, before *Model, parentID string, req ElementDeclaration, style func(string, bool, string) string) (string, *Model, string, error) {
	owner := before.Element(parentID)
	kind := authoredKind(req.Kind)
	req.Name = strings.TrimSpace(req.Name)
	if owner == nil {
		return "", before, "", fmt.Errorf("parent container not found")
	}
	if IsCaseMemberKind(kind) {
		req.Kind = kind
		return authorCaseMember(src, before, owner, req)
	}
	if req.TargetID != "" {
		return "", before, "", fmt.Errorf("selected declaration targets apply to case members")
	}
	if _, ok := authoredKinds[kind]; !ok || kind == "connection" {
		return "", before, "", fmt.Errorf("unsupported graphical declaration %q", req.Kind)
	}
	if kind == "enum" && !req.IsDef {
		return "", before, "", fmt.Errorf("create an enumeration definition, then use it as an attribute type")
	}
	if kind == "interface" && !req.IsDef {
		return "", before, "", fmt.Errorf("create a concrete interface by selecting its port endpoints")
	}
	if kind == "package" && owner.Kind != "package" && owner.Kind != "root" {
		return "", before, "", fmt.Errorf("choose a package or the model root as the owner of the new package")
	}
	nativeAnnotation := kind == "comment" || kind == "metadata" && !req.IsDef
	if !nativeAnnotation && req.About != "" || kind != "comment" && req.CommentText != "" {
		return "", before, "", fmt.Errorf("annotation targets and comment bodies apply to native annotations")
	}
	req.IsDef = req.IsDef || kind == "package"
	if owner.Kind == "port" && !req.IsDef && (kind == "part" || kind == "item") {
		return "", before, "", fmt.Errorf("choose another owner for a %s usage. A port can only own referential %s usages, which can be authored in Code", kind, kind)
	}
	if !canCreateDeclaration(owner, kind, req.IsDef) {
		return "", before, "", fmt.Errorf("choose a supported native container for the new %s", kind)
	}
	if req.WithDefinition && (kind != "part" || req.IsDef || strings.TrimSpace(req.Type) != "") {
		return "", before, "", fmt.Errorf("a part pair supplies its own type")
	}
	if req.IsDef && (strings.TrimSpace(req.Type) != "" || strings.TrimSpace(req.Value) != "") {
		return "", before, "", fmt.Errorf("type and value apply to usages")
	}
	if req.Name == "" {
		req.Name, _ = StyledElementName(before, owner, kind, req.IsDef, style)
	}

	working := before
	if req.WithDefinition {
		def, _ := nextElementName(before, owner, "part", true, req.Name, style)
		var err error
		src, err = AddElement(src, before, parentID, "part", true, def, "", "", "")
		if err != nil {
			return "", before, "", err
		}
		working, err = ValidateEdit(before, src)
		if err != nil {
			return "", working, "", err
		}
		req.Type = def
	}
	var out string
	var err error
	if nativeAnnotation {
		out, err = insertSourceAnnotation(src, working, owner, req)
	} else {
		out, err = AddElement(src, working, parentID, kind, req.IsDef, req.Name, req.Type, req.Doc, req.Value)
	}
	if err != nil {
		return "", working, "", err
	}
	after, err := ValidateEdit(before, out)
	if err != nil {
		return "", after, "", err
	}
	added := DeclaredChild(after, parentID, req.Name)
	if added == nil || added.Kind != kind || added.IsDef != req.IsDef || req.WithDefinition && added.TypeID == "" {
		return "", after, "", fmt.Errorf("the declaration could not be resolved in the selected owner")
	}
	if req.About != "" && (added.Annotation == nil || len(added.Annotation.Targets) != 1 || added.Annotation.Targets[0].ID != req.About) {
		return "", after, "", fmt.Errorf("the selected annotation target does not resolve from this owner")
	}
	if err := CheckAuthoringType(after, added.ID); err != nil {
		return "", after, "", err
	}
	return out, after, added.ID, nil
}
