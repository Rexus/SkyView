package server

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
)

// The projection does not bind every textual expression. A surviving use of a
// deleted name must be disambiguated by the native checker before saving.
func needsNativeDeletionCheck(file string, files map[string]string, model *sysml.Model, target *sysml.Element, edit sysml.Edit) bool {
	names := make(map[string]bool)
	for _, element := range model.Elements {
		if element.Implicit || element != target && !model.ContainsSelection(target, element) {
			continue
		}
		names[element.Name] = true
		names[element.ShortName] = true
		for _, doc := range element.Documentation {
			names[doc.Name] = true
			names[doc.ShortName] = true
		}
	}
	delete(names, "")
	source := files[file]
	startLine := strings.Count(source[:edit.Start], "\n") + 1
	endLine := startLine + strings.Count(source[edit.Start:edit.End], "\n")
	for _, unsupported := range model.Unsupported {
		if unsupported.Line >= startLine && unsupported.Line <= endLine {
			return true
		}
	}
	if len(names) == 0 {
		return false
	}
	for path, text := range files {
		var projected map[sysml.Span]bool
		for _, token := range sysml.Lex(text) {
			if token.Kind != sysml.TokIdent || !names[token.Text] ||
				path == file && token.Start >= edit.Start && token.End <= edit.End {
				continue
			}
			if !target.IsRelationship() || !strings.HasSuffix(path, ".sysml") {
				return true
			}
			if projected == nil {
				projection := model
				if path != file {
					projection = sysml.ParseProject(path, text, files)
				}
				projected = projectedRelationshipDeletionTokens(projection)
			}
			if !projected[sysml.Span{Start: token.Start, End: token.End}] {
				return true
			}
		}
	}
	return false
}

// The impact preview already checks projected references across the project.
// Known namesakes should not add a native dependency to relationship deletion.
func projectedRelationshipDeletionTokens(model *sysml.Model) map[sysml.Span]bool {
	spans := make(map[sysml.Span]bool, len(model.Elements)+len(model.References))
	for _, element := range model.Elements {
		if !element.Implicit {
			spans[element.Spans.Name] = true
			spans[element.Spans.ShortName] = true
		}
	}
	for _, ref := range model.References {
		spans[ref.Span] = true
	}
	return spans
}

func (s *Server) checkNativeDeletion(ctx context.Context, runner *standards.Runner, file string, files map[string]string, candidate string, edit sysml.Edit) (string, error) {
	before, err := s.checkNativeEditSource(ctx, runner, files, file)
	if err != nil {
		return "", fmt.Errorf("Could not check the declaration's native references: %w", err)
	}
	oldIndex, err := indexPartMove(files, before.Index)
	if err != nil || before.Index.Truncated {
		return "The native checker could not verify all project references. Reduce the project scope before deleting.", nil
	}
	removed := make(map[int]bool)
	inside := func(anchor partMoveAnchor) bool {
		return anchor.file == file && anchor.span.Start >= edit.Start && anchor.span.End <= edit.End
	}
	for id, declaration := range oldIndex.declarations {
		removed[id] = inside(declaration)
	}
	for _, reference := range oldIndex.references {
		if !inside(reference.anchor) && removed[reference.native.Symbol] {
			return fmt.Sprintf("Update the native reference at %s:%d:%d before deleting this declaration.",
				reference.anchor.file, reference.native.Line, reference.native.Column), nil
		}
	}
	nextFiles := maps.Clone(files)
	nextFiles[file] = candidate
	after, err := s.checkNativeEditSource(ctx, runner, nextFiles, file)
	if err != nil {
		return "", fmt.Errorf("Could not verify the native result of this deletion: %w", err)
	}
	if after.Status != "passed" {
		for _, diagnostic := range after.Diagnostics {
			if diagnostic.Severity == "error" {
				return fmt.Sprintf("Resolve the native error at %s:%d:%d before deleting this declaration: %s",
					diagnostic.File, diagnostic.Line, diagnostic.Column, diagnostic.Message), nil
			}
		}
		return "The native checker could not validate the proposed deletion.", nil
	}
	newIndex, err := indexPartMove(nextFiles, after.Index)
	if err != nil || after.Index.Truncated {
		return "The native checker could not verify references after this deletion.", nil
	}
	return deletionReferenceChange(file, edit, oldIndex, newIndex, inside), nil
}

func deletionReferenceChange(file string, edit sysml.Edit, before, after partMoveIndex, inside func(partMoveAnchor) bool) string {
	// Unchanged tokens following the deletion retain their identity at their
	// original byte position minus the exact number of removed bytes.
	translate := func(anchor partMoveAnchor) partMoveAnchor {
		if anchor.file == file && anchor.span.Start >= edit.End {
			anchor.span.Start -= edit.End - edit.Start
			anchor.span.End -= edit.End - edit.Start
		}
		return anchor
	}
	mapped := make(map[int]int, len(before.declarations))
	for id, declaration := range before.declarations {
		if inside(declaration) {
			continue
		}
		newID := after.sites[translate(declaration)]
		if newID == 0 || before.symbols[id].Kind != after.symbols[newID].Kind {
			return fmt.Sprintf("The deletion would change another declaration in %s.", declaration.file)
		}
		mapped[id] = newID
	}
	for _, reference := range before.references {
		if !inside(reference.anchor) && !samePartMoveBinding(reference.native.Symbol, after.sites[translate(reference.anchor)], before, after, mapped) {
			return fmt.Sprintf("The deletion would change the reference at %s:%d:%d. Update it before deleting this declaration.",
				reference.anchor.file, reference.native.Line, reference.native.Column)
		}
	}
	return ""
}
