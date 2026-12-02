package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

type renamedViewFile struct {
	model, revision string
	content         []byte
}

// Saved view references follow the same authored elements when their qualified names change.
func (s *Server) prepareRenamedViews(files map[string]string, plan *sourceRename) error {
	for name, content := range plan.changed {
		path, err := s.viewsPath(name)
		if err != nil {
			return err
		}
		raw, err := s.readWorkspaceFile(path, maxLayoutSize)
		if errors.Is(err, os.ErrNotExist) {
			plan.views = append(plan.views, renamedViewFile{model: name})
			continue
		}
		if err != nil {
			return err
		}
		if len(raw) > maxLayoutSize {
			return fmt.Errorf("Saved views for %s exceed the size limit.", name)
		}
		config, err := views.Parse(raw)
		if err != nil {
			return fmt.Errorf("Saved views for %s cannot be read: %w", name, err)
		}
		before, after := sysml.Parse(files[name]), sysml.Parse(content)
		mapping := make(map[string]string)
		if len(before.Elements) != len(after.Elements) {
			return fmt.Errorf("Saved views for %s could not be matched to the renamed source.", name)
		}
		for i, old := range before.Elements {
			next := after.Elements[i]
			if old.Kind != next.Kind {
				return fmt.Errorf("Saved views for %s could not be matched to the renamed source.", name)
			}
			if old.QName != "" && old.QName != next.QName {
				mapping[old.QName] = next.QName
			}
			if old.ShortName != "" && old.ShortName != next.ShortName {
				mapping[old.ShortName] = next.ShortName
			}
		}
		changed := false
		adjust := func(key *string) {
			if replacement, ok := mapping[*key]; ok && replacement != "" {
				*key = replacement
				changed = true
			}
		}
		for i := range config.Views {
			view := &config.Views[i]
			wasValid := view.Validate(before) == nil
			adjust(&view.Subject)
			for j := range view.Nodes {
				adjust(&view.Nodes[j].Element)
				adjust(&view.Nodes[j].Parent)
			}
			for j := range view.Boundaries {
				adjust(&view.Boundaries[j].Parent)
			}
			for j := range view.Edges {
				adjust(&view.Edges[j].Element)
				adjust(&view.Edges[j].From)
				adjust(&view.Edges[j].To)
			}
			if err := view.Validate(after); wasValid && err != nil {
				return fmt.Errorf("Rename would break saved view %s: %w", view.Title, err)
			}
		}
		planned := renamedViewFile{model: name, revision: revisionOf(string(raw))}
		if changed {
			planned.content, err = json.MarshalIndent(config, "", "  ")
			if err != nil {
				return err
			}
			planned.content = append(planned.content, '\n')
		}
		plan.views = append(plan.views, planned)
	}
	return nil
}

// The caller holds the project write lock. Prepare every undo snapshot before replacing files.
func (s *Server) applySourceRename(files map[string]string, plan *sourceRename) error {
	type replacement struct {
		path          string
		before, after []byte
	}
	var writes []replacement
	for _, view := range plan.views {
		path, err := s.viewsPath(view.model)
		if err != nil {
			return err
		}
		revision, err := s.viewRevision(path)
		if err != nil || revision != view.revision {
			return fmt.Errorf("Saved views for %s changed. Preview the rename again.", view.model)
		}
		if view.content == nil {
			continue
		}
		draftPath, err := s.viewDraftPath(view.model)
		if err != nil {
			return err
		}
		draft, _, err := s.readViewDraft(draftPath, revision)
		if err != nil || draft != nil {
			return fmt.Errorf("Save or discard the layout draft for %s before renaming.", view.model)
		}
		raw, err := s.readWorkspaceFile(path, maxLayoutSize)
		if err != nil || revisionOf(string(raw)) != view.revision {
			return fmt.Errorf("Saved views for %s changed. Preview the rename again.", view.model)
		}
		writes = append(writes, replacement{path, raw, view.content})
	}
	names := make([]string, 0, len(plan.changed))
	for name := range plan.changed {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		path, err := s.filePath(name)
		if err != nil {
			return err
		}
		if err := s.snapshot(name, files[name]); err != nil {
			return err
		}
		writes = append(writes, replacement{path, []byte(files[name]), []byte(plan.changed[name])})
	}
	for i, change := range writes {
		if err := s.writeWorkspaceFile(change.path, change.after); err != nil {
			var rollback []error
			for _, saved := range slices.Backward(writes[:i]) {
				if failure := s.writeWorkspaceFile(saved.path, saved.before); failure != nil {
					rollback = append(rollback, failure)
				}
			}
			return joinRenameErrors("Could not save the project rename", err, rollback)
		}
	}
	return nil
}
