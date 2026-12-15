package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

// Drafts relink the project. Limit this separately from cached saved navigation.
var draftProjectionSlot = make(chan struct{}, 1)

func waitForDraftProjection(ctx context.Context) func() {
	select {
	case <-ctx.Done():
		return nil
	case draftProjectionSlot <- struct{}{}:
	}
	return func() { <-draftProjectionSlot }
}

func hasProjectionErrors(model *sysml.Model) bool {
	return slices.ContainsFunc(model.Diagnostics, func(diagnostic sysml.Diagnostic) bool {
		return diagnostic.Severity == sysml.SeverityError
	})
}

func readViewPreview(r *http.Request) ([]byte, *string, error) {
	if r.URL.Query().Get("draft") != "1" {
		layout, err := readLimited(r.Body, maxLayoutSize)
		return layout, nil, err
	}
	var request struct {
		Content *string         `json:"content"`
		Config  json.RawMessage `json:"config"`
	}
	body, err := readLimited(r.Body, maxFileSize+maxLayoutSize)
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, nil, err
	}
	if request.Content == nil || len(*request.Content) > maxFileSize || len(request.Config) == 0 || len(request.Config) > maxLayoutSize {
		return nil, nil, fmt.Errorf("invalid source or layout in draft preview")
	}
	return request.Config, request.Content, nil
}

// The base and draft resolve against one fresh, isolated set of sibling files.
// The caller holds the project read lock and has checked the required If-Match.
func (s *Server) draftProjectProjection(name, saved string) (func(string) *sysml.Model, int, error) {
	if !s.recursive {
		return sysml.Parse, http.StatusOK, nil
	}
	files, _, err := s.readProjectionSnapshot(s.indexGeneration.Load())
	if err != nil {
		return nil, http.StatusUnprocessableEntity, fmt.Errorf("could not read the project for the draft preview: %w", err)
	}
	if known, found := files[name]; !found || known != saved {
		return nil, http.StatusConflict, fmt.Errorf("model changed; reload before previewing")
	}
	return func(source string) *sysml.Model { return sysml.ParseProject(name, source, files) }, http.StatusOK, nil
}

func (s *Server) projectDraftView(ctx context.Context, name, saved, draft string, view views.View) (*sysml.Model, views.View, int, error) {
	parse, status, err := s.draftProjectProjection(name, saved)
	if err != nil {
		return nil, view, status, err
	}
	if err := ctx.Err(); err != nil {
		return nil, view, http.StatusRequestTimeout, err
	}
	model := parse(draft)
	if hasProjectionErrors(model) {
		return nil, view, http.StatusUnprocessableEntity, fmt.Errorf("correct the source draft before previewing the diagram")
	}
	if view.Projection == "" && view.Validate(model) != nil {
		if err := ctx.Err(); err != nil {
			return nil, view, http.StatusRequestTimeout, err
		}
		view = view.WithDraftSelections(parse(saved), model)
	}
	return model, view, http.StatusOK, nil
}
