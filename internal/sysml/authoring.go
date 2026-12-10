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

// ElementDeclaration describes one graphical edit. A blank name requests a
// name in the native owner, including elements that the diagram hides.
type ElementDeclaration struct {
	Kind, Name, Type, Doc, Value string
	IsDef, WithDefinition        bool
}

var authoredKinds = map[string]string{
	"package": "Package", "part": "Part", "port": "Port", "attribute": "Attribute",
	"requirement": "Requirement", "action": "Action", "state": "State", "item": "Item",
	"enum":       "Enum",
	"constraint": "Constraint", "calc": "Calc", "use case": "UseCase",
	"analysis": "Analysis", "verification": "Verification",
	"occurrence": "Occurrence", "connection": "Connection",
}

func structuralKind(kind string) bool {
	switch kind {
	case "part", "item", "attribute", "port":
		return true
	default:
		return false
	}
}

// CheckStructuralType rejects known incompatible types. The lightweight model
// cannot determine conformance for every library reference.
func CheckStructuralType(m *Model, id string) error {
	element := m.Element(id)
	if element == nil || !structuralKind(element.Kind) || element.Type == "" {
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
	compatibleDefinition := typ.Kind == element.Kind ||
		element.Kind == "item" && typ.Kind == "part" ||
		element.Kind == "attribute" && typ.Kind == "enum"
	if typ.IsDef && compatibleDefinition || element.Kind == "attribute" && typ.Kind == "datatype" {
		return nil
	}
	if _, known := authoredKinds[typ.Kind]; !known && typ.Kind != "datatype" {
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
	return nextElementName(m, owner, kind, isDef, "")
}

func nextElementName(m *Model, owner *Element, kind string, isDef bool, reserved string) (string, error) {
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
		for _, name := range m.unprojectedNames[current.ID] {
			names[name] = true
		}
		pending = append(pending, m.Element(current.TypeID), m.Element(current.SpecializesID))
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
	owner := before.Element(parentID)
	kind := authoredKind(req.Kind)
	req.Name = strings.TrimSpace(req.Name)
	if owner == nil {
		return "", before, "", fmt.Errorf("parent container not found")
	}
	if _, ok := authoredKinds[kind]; !ok || kind == "connection" {
		return "", before, "", fmt.Errorf("unsupported graphical declaration %q", req.Kind)
	}
	if kind == "enum" && !req.IsDef {
		return "", before, "", fmt.Errorf("create an enumeration definition, then use it as an attribute type")
	}
	if kind == "package" && owner.Kind != "package" && owner.Kind != "root" {
		return "", before, "", fmt.Errorf("choose a package or the model root as the owner of the new package")
	}
	req.IsDef = req.IsDef || kind == "package"
	if structuralKind(kind) {
		if owner.Implicit || isRelationship(owner) || owner.Kind == "constraint" || owner.Kind == "entry" {
			return "", before, "", fmt.Errorf("choose a native container for the new %s", kind)
		}
		if owner.Kind == "port" && !req.IsDef && (kind == "part" || kind == "item") {
			return "", before, "", fmt.Errorf("choose another owner for a %s usage. A port can only own referential %s usages, which can be authored in Code", kind, kind)
		}
	}
	if req.WithDefinition && (kind != "part" || req.IsDef || strings.TrimSpace(req.Type) != "") {
		return "", before, "", fmt.Errorf("a part pair supplies its own type")
	}
	if req.IsDef && (strings.TrimSpace(req.Type) != "" || strings.TrimSpace(req.Value) != "") {
		return "", before, "", fmt.Errorf("type and value apply to usages")
	}
	if req.Name == "" {
		req.Name, _ = NextElementName(before, owner, kind, req.IsDef)
	}

	working := before
	if req.WithDefinition {
		def, _ := nextElementName(before, owner, "part", true, req.Name)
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
	out, err := AddElement(src, working, parentID, kind, req.IsDef, req.Name, req.Type, req.Doc, req.Value)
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
	if err := CheckStructuralType(after, added.ID); err != nil {
		return "", after, "", err
	}
	return out, after, added.ID, nil
}
