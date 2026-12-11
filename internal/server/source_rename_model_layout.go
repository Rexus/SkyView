package server

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

// Keep Model diagram settings in the same project transaction. Its stored keys
// are projection IDs, while saved views use portable declaration selectors.
func rebaseModelLayout(raw []byte, before, after *sysml.Model, translate func(*sysml.Element) *sysml.Element) ([]byte, error) {
	if raw == nil {
		return nil, nil
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil || body == nil {
		return nil, fmt.Errorf("saved layout is not a JSON object")
	}
	changed := false
	rebase := func(id string) (string, error) {
		old := before.Element(id)
		prefix := ""
		if old == nil {
			if child, hasPrefix := strings.CutPrefix(id, "contain-"); hasPrefix {
				old, prefix = before.Element(child), "contain-"
			}
		}
		if old == nil && (before.Occurrences[id] != nil || strings.HasPrefix(id, "occurrence:")) {
			next, err := sysml.RebaseViewIdentity(before, after, id, translate)
			if err != nil {
				return "", err
			}
			changed = changed || id != next
			return next, nil
		}
		if old == nil {
			// Old geometry can contain harmless unused keys. Do not silently
			// bind those keys to the declaration taking this name.
			if after.Element(strings.TrimPrefix(id, prefix)) != nil {
				return "", fmt.Errorf("stored layout identity %q would be rebound", id)
			}
			return id, nil
		}
		if old.Kind == "root" {
			return id, nil
		}
		if old.Implicit {
			parent := before.Element(old.ParentID)
			next := after.Element(old.ID)
			if next != nil && next.Implicit && next.Kind == old.Kind && parent != nil {
				if parent.Kind == "root" && next.ParentID == after.RootID {
					return id, nil
				}
				if owner := translate(parent); owner != nil && next.ParentID == owner.ID {
					return id, nil
				}
			}
			return "", fmt.Errorf("could not match implicit layout identity %q", id)
		}
		next := translate(old)
		if next == nil {
			return "", fmt.Errorf("could not match stored layout identity %q", id)
		}
		changed = changed || id != prefix+next.ID
		return prefix + next.ID, nil
	}
	for _, field := range []string{"arrangements", "scopes", "routes", "connectorLabels"} {
		if body[field] == nil {
			continue
		}
		result, err := rekeyRenameLayout(body[field], rebase, field != "arrangements")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		body[field] = result
	}
	if body["notes"] != nil {
		var notes map[string]map[string]json.RawMessage
		if err := json.Unmarshal(body["notes"], &notes); err != nil {
			return nil, err
		}
		for _, note := range notes {
			var id string
			if err := json.Unmarshal(note["targetId"], &id); err != nil {
				return nil, err
			}
			next, err := rebase(id)
			if err != nil {
				return nil, err
			}
			note["targetId"], _ = json.Marshal(next)
		}
		body["notes"], _ = json.Marshal(notes)
	}
	if !changed {
		return raw, nil
	}
	next, err := json.Marshal(body)
	if len(next) > maxLayoutSize {
		return nil, fmt.Errorf("the updated Model diagram layout exceeds the size limit")
	}
	return next, err
}

// The Model diagram draws direct children of its scope. Transfer settings
// owned by the old scope before rebasing identity keys throughout the layout.
func transferModelPlacement(raw []byte, sourceScope, destinationScope, partID string) ([]byte, error) {
	if raw == nil {
		return nil, nil
	}
	var layout map[string]json.RawMessage
	if err := json.Unmarshal(raw, &layout); err != nil || layout == nil {
		return nil, fmt.Errorf("saved layout is not a JSON object")
	}
	changed := false
	for _, field := range []string{"scopes", "routes", "connectorLabels"} {
		if layout[field] == nil {
			continue
		}
		var scopes map[string]map[string]map[string]json.RawMessage
		if err := json.Unmarshal(layout[field], &scopes); err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		source := scopes[sourceScope]
		fieldChanged := false
		for mode, rows := range source {
			key := partID
			if field != "scopes" {
				if mode != "containment" {
					continue
				}
				key = "contain-" + partID
			}
			value, found := rows[key]
			if !found {
				continue
			}
			destination := scopes[destinationScope]
			if destination == nil {
				destination = map[string]map[string]json.RawMessage{}
				scopes[destinationScope] = destination
			}
			if destination[mode] == nil {
				destination[mode] = map[string]json.RawMessage{}
			}
			if _, collision := destination[mode][key]; collision {
				return nil, fmt.Errorf("%s: conflicting stored %s settings for %q in %q", field, mode, key, destinationScope)
			}
			destination[mode][key] = value
			delete(rows, key)
			fieldChanged = true
		}
		if fieldChanged {
			var err error
			layout[field], err = json.Marshal(scopes)
			if err != nil {
				return nil, err
			}
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	return json.Marshal(layout)
}

func rekeyRenameLayout(raw json.RawMessage, rebase func(string) (string, error), perMode bool) ([]byte, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	result := make(map[string]json.RawMessage, len(object))
	for key, value := range object {
		next, err := rebase(key)
		if err != nil {
			return nil, err
		}
		if _, collision := result[next]; collision {
			return nil, fmt.Errorf("two stored layout settings would use the same identity %q", next)
		}
		if perMode {
			var modes map[string]json.RawMessage
			if err := json.Unmarshal(value, &modes); err != nil {
				return nil, err
			}
			for mode, entries := range modes {
				modes[mode], err = rekeyRenameLayout(entries, rebase, false)
				if err != nil {
					return nil, err
				}
			}
			value, _ = json.Marshal(modes)
		}
		result[next] = value
	}
	return json.Marshal(result)
}
