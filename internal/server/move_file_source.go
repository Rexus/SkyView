package server

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
)

type moveFileDestination struct {
	File    string `json:"file"`
	OwnerID string `json:"ownerId,omitempty"`
	NewFile bool   `json:"newFile,omitempty"`
	Package string `json:"package,omitempty"`
}

type moveFileSourcePlan struct {
	candidate                          map[string]string
	destination                        string
	oldElementID, newElementID         string
	oldQualifiedName, newQualifiedName string
	referenceCount                     int
	positions                          moveFilePositions
}

func refuseFileMove(err error) error { return &moveFileRefusal{message: err.Error()} }

func (s *Server) planMovedFileSource(ctx context.Context, runner *standards.Runner, files map[string]string,
	fromFile, elementID string, destination moveFileDestination) (*moveFileSourcePlan, error) {
	if err := validateMoveFilePath(files, fromFile, destination); err != nil {
		return nil, refuseFileMove(err)
	}
	destination.Package = strings.TrimSpace(destination.Package)
	from := sysml.ParseProject(fromFile, files[fromFile], files)
	var to *sysml.Model
	if !destination.NewFile {
		to = sysml.ParseProject(destination.File, files[destination.File], files)
		if destination.OwnerID == "" {
			destination.OwnerID = to.RootID
		}
	}
	move, err := sysml.PlanFileMove(fromFile, destination.File, from, to, elementID, destination.OwnerID, destination.Package)
	if err != nil {
		return nil, refuseFileMove(err)
	}
	baseline, err := s.checkNativeEditSource(ctx, runner, files, fromFile)
	if err != nil {
		return nil, err
	}
	if baseline.Status != "passed" {
		return nil, &moveFileRefusal{message: "Resolve existing native model errors before moving a declaration.", diagnostics: baseline.Diagnostics}
	}
	before, err := indexPartMove(files, baseline.Index)
	if err != nil {
		return nil, refuseFileMove(err)
	}
	part := from.Element(elementID)
	originalID := before.sites[partMoveAnchor{fromFile, part.Spans.Name, true}]
	original := before.symbols[originalID]
	if originalID == 0 || !isNativeMoveFilePart(part, original) {
		return nil, &moveFileRefusal{message: "The native checker could not identify this authored part."}
	}
	oldOwnerID, ownerOK := before.owner(fromFile, from.Element(part.ParentID))
	if !ownerOK || !before.partBelongsTo(originalID, oldOwnerID) {
		return nil, &moveFileRefusal{message: "The native checker could not confirm the original part owner."}
	}
	ownerID, ownerName, err := nativeMoveFileOwner(before, to, destination)
	if err != nil {
		return nil, refuseFileMove(err)
	}
	leaf, ok := partMoveQualifiedName(original.QualifiedName)
	if !ok {
		return nil, &moveFileRefusal{message: "The original declaration has no unambiguous qualified name."}
	}
	newName := original.QualifiedName[leaf:]
	if ownerName != "" {
		newName = ownerName + "::" + newName
	}
	for otherID := range before.declarations {
		name := before.symbols[otherID].QualifiedName
		if (otherID != originalID && name == newName) || (destination.NewFile && ownerName != "" && name == ownerName) {
			return nil, &moveFileRefusal{message: "The destination declaration or new package name is already in use."}
		}
	}
	candidate := maps.Clone(files)
	candidate[fromFile], candidate[destination.File] = move.Source, move.Destination
	positions := moveFilePositions{move: move}
	checked, after, err := s.indexMoveFileCandidate(ctx, runner, candidate, fromFile)
	if err != nil {
		return nil, err
	}
	positions.rewrites = planMoveReferenceRewrites(files, before, after, positions.declarationMap(before, after), positions.anchor)
	if len(positions.rewrites) != 0 {
		if err := positions.rewrite(candidate); err != nil {
			return nil, refuseFileMove(err)
		}
		checked, after, err = s.indexMoveFileCandidate(ctx, runner, candidate, fromFile)
		if err != nil {
			return nil, err
		}
	}
	if checked.Status != "passed" {
		return nil, &moveFileRefusal{message: "The destination or updated references would introduce native model errors.", diagnostics: checked.Diagnostics}
	}
	if err := positions.verify(before, after, originalID, ownerID, ownerName, newName, destination.NewFile && ownerName != ""); err != nil {
		return nil, refuseFileMove(err)
	}
	result := &moveFileSourcePlan{
		candidate: candidate, destination: destination.File, oldElementID: elementID,
		oldQualifiedName: original.QualifiedName, newQualifiedName: newName, positions: positions,
	}
	for _, edits := range positions.rewrites {
		result.referenceCount += len(edits)
	}
	if err := result.projectMovedDeclarations(from, part); err != nil {
		return nil, refuseFileMove(err)
	}
	return result, nil
}

func validateMoveFilePath(files map[string]string, fromFile string, destination moveFileDestination) error {
	if !projects.ModelPath(fromFile) || !projects.ModelPath(destination.File) || strings.EqualFold(fromFile, destination.File) {
		return fmt.Errorf("choose a different, visible project-relative .sysml file")
	}
	if _, exists := files[fromFile]; !exists {
		return fmt.Errorf("the source file is no longer present in the project")
	}
	if _, exists := files[destination.File]; exists == destination.NewFile {
		return fmt.Errorf("the destination no longer matches the selected existing or new file")
	}
	if destination.NewFile {
		pathParts := strings.Split(destination.File, "/")
		for file := range files {
			parts := strings.Split(file, "/")
			for index, part := range parts {
				if index == len(pathParts) || !strings.EqualFold(part, pathParts[index]) {
					break
				}
				if part != pathParts[index] || index == len(pathParts)-1 || index == len(parts)-1 {
					return fmt.Errorf("the new file or folder collides with an existing project path")
				}
			}
		}
	}
	return nil
}

func (s *Server) indexMoveFileCandidate(ctx context.Context, runner *standards.Runner, files map[string]string,
	active string) (nativeEditValidation, partMoveIndex, error) {
	checked, err := s.checkNativeEditSource(ctx, runner, files, active)
	if err != nil {
		return nativeEditValidation{}, partMoveIndex{}, err
	}
	indexed, err := indexPartMove(files, checked.Index)
	if err != nil {
		return checked, indexed, refuseFileMove(err)
	}
	return checked, indexed, nil
}

func isNativeMoveFilePart(part *sysml.Element, symbol standards.SourceSymbol) bool {
	return symbol.Kind == "PartDefinition" && part.IsDef || symbol.Kind == "PartUsage" && !part.IsDef
}

func nativeMoveFileOwner(index partMoveIndex, to *sysml.Model, destination moveFileDestination) (int, string, error) {
	if destination.NewFile {
		return 0, destination.Package, nil
	}
	owner := to.Element(destination.OwnerID)
	id, ok := index.owner(destination.File, owner)
	if !ok || id != 0 && index.symbols[id].Kind != "Package" {
		return 0, "", fmt.Errorf("the native checker could not identify the destination package")
	}
	return id, index.symbols[id].QualifiedName, nil
}
