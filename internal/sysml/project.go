package sysml

import (
	"maps"
	"slices"
	"strings"
)

// ParseProject links declarations while keeping source spans, diagnostics and
// the active document's projection in their original files.
func ParseProject(file, source string, files map[string]string) *Model {
	ids := map[string]int{}
	documents := map[string]*parser{}
	keys := slices.Sorted(maps.Keys(files))
	if _, exists := files[file]; !exists {
		keys = append(keys, file)
		slices.Sort(keys)
	}
	for _, name := range keys {
		if !strings.HasSuffix(name, ".sysml") {
			continue
		}
		// Each file has its own lexical root, represented by the normal root ID.
		delete(ids, "root")
		content := files[name]
		if name == file {
			content = source
		}
		documents[name] = parseSyntax(content, ids)
	}
	active := documents[file]
	if active == nil {
		return Parse(source)
	}
	rootMembers := map[string][]*Element{}
	linkedElements := map[*Element]bool{}
	elements := map[string]*Element{}
	var external []*Element
	for _, name := range keys {
		if p := documents[name]; p != nil {
			for _, e := range p.model.Elements[1:] {
				e.File = name
				elements[e.ID] = e
				if e.ParentID == "root" {
					rootMembers[e.Name] = append(rootMembers[e.Name], e)
				}
				if name != file {
					external = append(external, e)
				}
			}
		}
	}
	// Share one declaration index. Swap only the synthetic root while running
	// each file's lexical passes.
	for _, p := range documents {
		p.model.ByID = elements
		p.rootMembers = rootMembers
		p.documents = documents
		p.linkedElements = linkedElements
	}
	active.model.siblingReferences = map[string][]string{}
	for _, name := range keys {
		if p := documents[name]; p != nil {
			elements["root"] = p.model.Elements[0]
			p.resolveTypes()
		}
	}
	for _, name := range keys {
		p := documents[name]
		if p == nil {
			continue
		}
		elements["root"] = p.model.Elements[0]
		p.semantic()
		if name != file {
			if len(p.model.Occurrences) > 0 {
				if active.model.Occurrences == nil {
					active.model.Occurrences = map[string]*Element{}
				}
				maps.Copy(active.model.Occurrences, p.model.Occurrences)
			}
			for _, ref := range p.model.References {
				for target := elements[ref.ElementID]; target != nil && target.File == file; target = elements[target.ParentID] {
					files := active.model.siblingReferences[target.ID]
					if len(files) == 0 || files[len(files)-1] != name {
						active.model.siblingReferences[target.ID] = append(files, name)
					}
				}
			}
		}
	}
	elements["root"] = active.model.Elements[0]
	active.model.External = external
	active.model.file = file
	active.model.files = files
	return active.model
}
