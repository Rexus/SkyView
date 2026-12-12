package server

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/Rexus/SkyView/internal/sysml"
)

func (s *Server) prepareCrossFilePlacement(origin, destination string, files map[string]string, source *moveFileSourcePlan) (map[string]moveFileLayout, error) {
	candidate := source.candidate
	before := sysml.ParseProject(origin, files[origin], files)
	after := sysml.ParseProject(origin, candidate[origin], candidate)
	translate := declarationsBySourceAnchor(before, after, source.offset)
	old := before.Element(source.oldElementID)
	next := translate(old)
	if old == nil || next == nil || next.ID != source.newElementID || next.File != destination {
		return nil, fmt.Errorf("could not match the moved declaration across its model files")
	}
	sourceScope := old.ParentID
	if owner := translate(before.Element(old.ParentID)); owner != nil {
		sourceScope = owner.ID
	}
	moved := map[string]bool{}
	for _, element := range before.Elements {
		if rebased := translate(element); rebased != nil && rebased.File == destination {
			moved[rebased.ID] = true
		}
	}

	layouts := make(map[string]moveFileLayout, 2)
	for _, anchor := range []string{origin, destination} {
		file, err := s.statePath(s.layoutPath(anchor))
		if err != nil {
			return nil, err
		}
		raw, err := s.renameFileBytes(file, maxLayoutSize)
		if err != nil {
			return nil, fmt.Errorf("could not read the Model diagram layout for %s: %w", anchor, err)
		}
		anchorBefore, anchorAfter := before, after
		if anchor == destination && raw != nil {
			anchorBefore = sysml.ParseProject(anchor, files[anchor], files)
			anchorAfter = sysml.ParseProject(anchor, candidate[anchor], candidate)
		}
		mapped, err := rebaseModelLayout(raw, anchorBefore, anchorAfter, declarationsBySourceAnchor(anchorBefore, anchorAfter, source.offset))
		if err != nil {
			return nil, fmt.Errorf("could not preserve the Model diagram layout for %s: %w", anchor, err)
		}
		layouts[anchor] = moveFileLayout{raw, mapped}
	}
	oldLayout, newLayout := layouts[origin], layouts[destination]
	newModel := sysml.ParseProject(destination, candidate[destination], candidate)
	newPart := newModel.Element(next.ID)
	if newPart == nil || newPart.ParentID == "" {
		return nil, fmt.Errorf("could not locate the destination Model diagram scope")
	}
	var err error
	oldLayout.after, newLayout.after, err = moveCrossFilePlacement(oldLayout.after, newLayout.after, sourceScope, newPart.ParentID, next.ID, moved)
	if err != nil {
		return nil, err
	}
	layouts[origin], layouts[destination] = oldLayout, newLayout
	return layouts, nil
}

func moveCrossFilePlacement(original, target []byte, oldScope, newScope, partID string, moved map[string]bool) ([]byte, []byte, error) {
	if original == nil {
		return original, target, nil
	}
	source, err := moveFileLayoutObject(original)
	if err != nil {
		return nil, nil, err
	}
	destination, err := moveFileLayoutObject(target)
	if err != nil {
		return nil, nil, err
	}
	changed := false
	for _, field := range []string{"arrangements", "scopes", "routes", "connectorLabels", "notes"} {
		if source[field] == nil {
			continue
		}
		departing, err := moveFileLayoutObject(source[field])
		if err != nil {
			return nil, nil, fmt.Errorf("could not read Model layout %s: %w", field, err)
		}
		arriving, err := moveFileLayoutObject(destination[field])
		if err != nil {
			return nil, nil, fmt.Errorf("could not read destination Model layout %s: %w", field, err)
		}
		fieldChanged := false
		for key, value := range departing {
			belongs := moved[key]
			if field == "notes" {
				var note struct{ TargetID string }
				if err := json.Unmarshal(value, &note); err != nil {
					return nil, nil, err
				}
				belongs = moved[note.TargetID]
			}
			if !belongs {
				continue
			}
			if _, collision := arriving[key]; collision {
				return nil, nil, fmt.Errorf("Model layout %s already has settings for %q in the destination", field, key)
			}
			arriving[key] = value
			delete(departing, key)
			fieldChanged = true
		}
		if field == "scopes" || field == "routes" || field == "connectorLabels" {
			updated, err := moveCrossFileScopeEntry(departing, arriving, oldScope, newScope, partID, field != "scopes")
			if err != nil {
				return nil, nil, fmt.Errorf("Model layout %s: %w", field, err)
			}
			fieldChanged = fieldChanged || updated
		}
		if fieldChanged {
			source[field], _ = json.Marshal(departing)
			destination[field], _ = json.Marshal(arriving)
			changed = true
		}
	}
	if !changed {
		return original, target, nil
	}
	if version := source["version"]; version != nil {
		if saved := destination["version"]; saved != nil && !bytes.Equal(bytes.TrimSpace(saved), bytes.TrimSpace(version)) {
			return nil, nil, fmt.Errorf("the Model diagrams have incompatible saved layout versions")
		}
		destination["version"] = version
	}
	oldJSON, err := json.Marshal(source)
	if err != nil {
		return nil, nil, err
	}
	newJSON, err := json.Marshal(destination)
	if err != nil {
		return nil, nil, err
	}
	if len(oldJSON) > maxLayoutSize || len(newJSON) > maxLayoutSize {
		return nil, nil, fmt.Errorf("the relocated Model diagram layout exceeds its size limit")
	}
	return oldJSON, newJSON, nil
}

func moveFileLayoutObject(raw []byte) (map[string]json.RawMessage, error) {
	result := map[string]json.RawMessage{}
	if raw != nil {
		if err := json.Unmarshal(raw, &result); err != nil || result == nil {
			return nil, fmt.Errorf("saved layout is not a JSON object")
		}
	}
	return result, nil
}

func moveCrossFileScopeEntry(source, destination map[string]json.RawMessage, oldScope, newScope, key string, containment bool) (bool, error) {
	if source[oldScope] == nil {
		return false, nil
	}
	oldModes, err := moveFileLayoutObject(source[oldScope])
	if err != nil {
		return false, err
	}
	newModes, err := moveFileLayoutObject(destination[newScope])
	if err != nil {
		return false, err
	}
	if containment {
		key = "contain-" + key
	}
	changed := false
	for mode, raw := range oldModes {
		if containment && mode != "containment" {
			continue
		}
		rows, err := moveFileLayoutObject(raw)
		if err != nil {
			return false, err
		}
		value, present := rows[key]
		if !present {
			continue
		}
		newRows, err := moveFileLayoutObject(newModes[mode])
		if err != nil {
			return false, err
		}
		if _, collision := newRows[key]; collision {
			return false, fmt.Errorf("destination scope %q already has settings for %q", newScope, key)
		}
		newRows[key] = value
		delete(rows, key)
		oldModes[mode], _ = json.Marshal(rows)
		newModes[mode], _ = json.Marshal(newRows)
		changed = true
	}
	if changed {
		source[oldScope], _ = json.Marshal(oldModes)
		destination[newScope], _ = json.Marshal(newModes)
	}
	return changed, nil
}
