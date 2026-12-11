package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

// Match declarations using the verified source changes, then prepare the
// portable and private presentation files in the same guarded transaction.
func (s *Server) prepareMovedPartLayouts(plan *projectEdit, candidate map[string]string, mapOffsets func(string, int) (int, bool)) error {
	active := plan.file
	before := sysml.ParseProject(active, plan.source[active], plan.source)
	after := sysml.ParseProject(active, candidate[active], candidate)
	translate := declarationsByOffset(before, after, mapOffsets)
	old := before.Element(plan.changes.oldElementID)
	next := translate(old)
	if old == nil || next == nil || next.ID != plan.changes.newElementID {
		return fmt.Errorf("could not match the moved part to its original declaration")
	}
	sourceScope, destinationScope := old.ParentID, ""
	if next.ParentID == after.RootID {
		destinationScope = before.RootID
	} else {
		for _, owner := range before.Elements {
			if migrated := translate(owner); migrated != nil && migrated.ID == next.ParentID {
				destinationScope = owner.ID
				break
			}
		}
	}
	if sourceScope == "" || destinationScope == "" || sourceScope == destinationScope {
		return fmt.Errorf("could not match the original owners for the moved part's layouts")
	}
	rebase := func(key string) (string, error) {
		if _, err := before.Select(key); err != nil {
			if _, err := after.Select(key); err == nil {
				return "", fmt.Errorf("stored selection %q would bind to a different declaration", key)
			}
			// An older view can retain an unresolved selection or omission.
			// Leave it in place when it still has no binding.
			return key, nil
		}
		return sysml.RebaseViewIdentity(before, after, key, translate)
	}
	for _, name := range slices.Sorted(maps.Keys(plan.source)) {
		if !strings.HasSuffix(name, ".sysml") {
			continue
		}
		var scopedBefore, scopedAfter *sysml.Model
		models := func(view views.View) (*sysml.Model, *sysml.Model) {
			if view.Projection != views.ActionFlowProjection || name == active {
				return before, after
			}
			if scopedBefore == nil {
				scopedBefore = sysml.ParseProject(name, plan.source[name], plan.source)
				scopedAfter = sysml.ParseProject(name, candidate[name], candidate)
			}
			return scopedBefore, scopedAfter
		}
		changed, err := s.prepareRebasedLayouts(name, &plan.changes, presentationRebase{
			action: "moving this part", guardNextBase: true,
			views: func(raw []byte) ([]byte, error) { return rebaseMovedViewConfig(raw, models, rebase) },
			model: func(raw []byte) ([]byte, error) {
				if name == active {
					migrated, err := transferModelPlacement(raw, sourceScope, destinationScope, old.ID)
					if err != nil {
						return nil, err
					}
					raw = migrated
				}
				return rebaseModelLayout(raw, before, after, translate)
			},
		})
		if err != nil {
			return err
		}
		if changed {
			plan.viewFiles = append(plan.viewFiles, name)
		}
	}
	return nil
}

// Rewrite only stored selector fields. Other view data keeps its raw values,
// including explicit false/zero settings, and existing field spelling.
func rebaseMovedViewConfig(raw []byte, models func(views.View) (*sysml.Model, *sysml.Model), rebase func(string) (string, error)) ([]byte, error) {
	config, err := rebaseViewSelections(raw, models, rebase)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return raw, nil
	}
	next, err := patchStoredViewRows(raw, "views", config.Views, func(fields storedViewObject, view views.View) error {
		if err := fields.selector("subject", view.Subject); err != nil {
			return err
		}
		if err := patchStoredViewArray(fields, "nodes", view.Nodes, func(fields storedViewObject, node views.Node) error {
			if err := fields.selector("element", node.Element); err != nil {
				return err
			}
			return fields.selector("parent", node.Parent)
		}); err != nil {
			return err
		}
		if err := patchStoredViewArray(fields, "boundaries", view.Boundaries, func(fields storedViewObject, boundary views.Boundary) error {
			return fields.selector("parent", boundary.Parent)
		}); err != nil {
			return err
		}
		patchEdge := func(fields storedViewObject, edge views.Edge) error {
			if err := fields.selector("element", edge.Element); err != nil {
				return err
			}
			if err := fields.selector("from", edge.From); err != nil {
				return err
			}
			return fields.selector("to", edge.To)
		}
		if err := patchStoredViewArray(fields, "edges", view.Edges, patchEdge); err != nil {
			return err
		}
		return patchStoredViewArray(fields, "omittedEdges", view.OmittedEdges, patchEdge)
	})
	if err != nil {
		return nil, err
	}
	if len(next)+1 > maxLayoutSize {
		return nil, fmt.Errorf("the updated saved views exceed the size limit")
	}
	return append(next, '\n'), nil
}

type storedViewObject map[string]json.RawMessage

func (fields storedViewObject) field(name string) (string, error) {
	found := ""
	for key := range fields {
		if strings.EqualFold(key, name) {
			if found != "" {
				return "", fmt.Errorf("ambiguous saved view field %q", name)
			}
			found = key
		}
	}
	return found, nil
}

func (fields storedViewObject) selector(name, value string) error {
	key, err := fields.field(name)
	if err != nil {
		return err
	}
	if key == "" {
		if value == "" {
			return nil
		}
		return fmt.Errorf("saved view selector field %q is missing", name)
	}
	var current string
	if err := json.Unmarshal(fields[key], &current); err != nil {
		return err
	}
	if current != value {
		fields[key], err = json.Marshal(value)
	}
	return err
}

func patchStoredViewRows[T any](raw []byte, field string, rows []T, patch func(storedViewObject, T) error) ([]byte, error) {
	var object storedViewObject
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	if err := patchStoredViewArray(object, field, rows, patch); err != nil {
		return nil, err
	}
	return json.MarshalIndent(object, "", "  ")
}

func patchStoredViewArray[T any](fields storedViewObject, field string, rows []T, patch func(storedViewObject, T) error) error {
	if len(rows) == 0 {
		return nil
	}
	key, err := fields.field(field)
	if err != nil {
		return err
	}
	var stored []json.RawMessage
	if err := json.Unmarshal(fields[key], &stored); err != nil || len(stored) != len(rows) {
		return fmt.Errorf("could not match the saved %s rows", field)
	}
	for i, row := range rows {
		var object storedViewObject
		if err := json.Unmarshal(stored[i], &object); err != nil {
			return err
		}
		if err := patch(object, row); err != nil {
			return err
		}
		stored[i], err = json.Marshal(object)
		if err != nil {
			return err
		}
	}
	fields[key], err = json.Marshal(stored)
	return err
}
