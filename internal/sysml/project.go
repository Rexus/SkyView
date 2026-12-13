package sysml

import (
	"maps"
	"slices"
	"strings"
)

// LinkedProject owns a snapshot of the saved source and its linked declarations.
// The declarations are read-only and can be shared by multiple document projections.
type LinkedProject struct {
	files             map[string]string
	names             []string
	documents         map[string]*Model
	elements          map[string]*Element
	occurrences       map[string]*Element
	siblingReferences map[string][]string
}

// LinkProject links all saved SysML documents once, keeping the original source bytes.
func LinkProject(files map[string]string) *LinkedProject {
	return linkProject(maps.Clone(files), "", "")
}

// Source returns an original saved source held by this snapshot.
func (project *LinkedProject) Source(file string) (string, bool) {
	source, ok := project.files[file]
	return source, ok
}

// ParseProject links declarations while keeping source spans, diagnostics and
// the active document's projection in their original files.
func ParseProject(file, source string, files map[string]string) *Model {
	if !strings.HasSuffix(file, ".sysml") {
		return Parse(source)
	}
	return linkProject(files, file, source).Model(file)
}

func linkProject(files map[string]string, draftFile, draft string) *LinkedProject {
	project := &LinkedProject{files: files, documents: make(map[string]*Model),
		elements: make(map[string]*Element), siblingReferences: make(map[string][]string)}
	ids := map[string]int{}
	documents := map[string]*parser{}
	keys := slices.Sorted(maps.Keys(files))
	if _, exists := files[draftFile]; draftFile != "" && !exists {
		keys = append(keys, draftFile)
		slices.Sort(keys)
	}
	rootMembers := map[string][]*Element{}
	for _, name := range keys {
		if !strings.HasSuffix(name, ".sysml") {
			continue
		}
		// Each file has its own lexical root, represented by the normal root ID.
		delete(ids, "root")
		content := files[name]
		if name == draftFile {
			content = draft
		}
		p := parseSyntax(content, ids)
		documents[name] = p
		project.names = append(project.names, name)
		project.documents[name] = p.model
		for _, e := range p.model.Elements[1:] {
			e.File = name
			project.elements[e.ID] = e
			if e.ParentID == "root" {
				rootMembers[e.Name] = append(rootMembers[e.Name], e)
			}
		}
	}
	// Share one declaration index. Swap only the synthetic root while running
	// each file's lexical passes.
	linkedElements := map[*Element]bool{}
	elements := project.elements
	for _, p := range documents {
		p.model.ByID = elements
		p.rootMembers = rootMembers
		p.documents = documents
		p.linkedElements = linkedElements
	}
	for _, name := range project.names {
		p := documents[name]
		elements["root"] = p.model.Elements[0]
		p.resolveTypes()
	}
	for _, name := range project.names {
		p := documents[name]
		elements["root"] = p.model.Elements[0]
		p.semantic()
		if len(p.model.Occurrences) > 0 {
			if project.occurrences == nil {
				project.occurrences = make(map[string]*Element)
			}
			maps.Copy(project.occurrences, p.model.Occurrences)
			p.model.Occurrences = nil
		}
		project.recordSiblingReferences(name, p.model.References)
	}
	delete(elements, "root")
	return project
}

func (project *LinkedProject) recordSiblingReferences(file string, references []Reference) {
	for _, ref := range references {
		target := project.elements[ref.ElementID]
		if target == nil || target.File == "" || target.File == file {
			continue
		}
		owner := target.File
		for ; target != nil && target.File == owner; target = project.elements[target.ParentID] {
			files := project.siblingReferences[target.ID]
			if len(files) == 0 || files[len(files)-1] != file {
				project.siblingReferences[target.ID] = append(files, file)
			}
		}
	}
}

// Model materializes a document without retaining it in the linked project.
// The model owns its maps and slices, and shares read-only roots and declarations.
func (project *LinkedProject) Model(file string) *Model {
	document := project.documents[file]
	if document == nil {
		return nil
	}
	model := *document
	model.Elements = slices.Clone(document.Elements)
	model.Imports = slices.Clone(document.Imports)
	model.Diagnostics = slices.Clone(document.Diagnostics)
	for i := range model.Diagnostics {
		if original := model.Diagnostics[i].Range; original != nil {
			span := *original
			model.Diagnostics[i].Range = &span
		}
	}
	model.Unsupported = slices.Clone(document.Unsupported)
	model.References = slices.Clone(document.References)
	model.ByID = maps.Clone(project.elements)
	model.ByID[model.RootID] = model.Elements[0]
	model.Occurrences = maps.Clone(project.occurrences)
	model.unprojectedNames = maps.Clone(document.unprojectedNames)
	for owner, names := range model.unprojectedNames {
		model.unprojectedNames[owner] = slices.Clone(names)
	}
	model.siblingReferences = make(map[string][]string)
	for _, element := range document.Elements {
		if files := project.siblingReferences[element.ID]; len(files) > 0 {
			model.siblingReferences[element.ID] = slices.Clone(files)
		}
	}
	for _, name := range project.names {
		if name != file {
			model.External = append(model.External, project.documents[name].Elements[1:]...)
		}
	}
	model.file = file
	model.files = project.files
	return &model
}

// EstimatedWeight approximates the retained source and semantic data for cache admission.
func (project *LinkedProject) EstimatedWeight() int {
	weight := 2048 * (len(project.documents) + len(project.elements) + len(project.occurrences))
	for file, source := range project.files {
		weight += 128 + len(file) + len(source)
	}
	for _, document := range project.documents {
		weight += document.estimatedDocumentWeight()
	}
	for _, files := range project.siblingReferences {
		weight += 64 + 32*cap(files)
	}
	return weight
}

// EstimatedProjectionWeight approximates the model wrapper's own allocations.
// A linked project already accounts for the shared source and declarations.
func (model *Model) EstimatedProjectionWeight() int {
	weight := 256 + model.estimatedDocumentWeight()
	weight += 8*cap(model.External) + 64*(len(model.ByID)+len(model.Occurrences))
	for _, files := range model.siblingReferences {
		weight += 64 + 32*cap(files)
	}
	return weight
}

func (model *Model) estimatedDocumentWeight() int {
	weight := 8*cap(model.Elements) + 32*cap(model.Imports) + 64*cap(model.References)
	// The diagnostic estimate includes room for each independently cloned range.
	weight += 256 * (cap(model.Diagnostics) + cap(model.Unsupported))
	for _, names := range model.unprojectedNames {
		weight += 64 + 32*cap(names)
	}
	return weight
}
