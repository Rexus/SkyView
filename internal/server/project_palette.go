package server

import (
	"encoding/json"
	"net/http"

	"github.com/Rexus/SkyView/internal/views"
)

const previewPaletteHeader = "SkyView-Preview-Palette"

// A colour draft uses the same palette format and validation as publication.
func (s *Server) diagramPreviewPalette(r *http.Request) (views.Palette, error) {
	if draft := r.Header.Get(previewPaletteHeader); draft != "" {
		return views.ParsePalette([]byte(draft))
	}
	palette, _, err := s.readPalette()
	return palette, err
}

// The caller holds the project write lock so palette reads match a whole saved version.
func (s *Server) readPalette() (views.Palette, string, error) {
	palette, data, err := views.ReadProjectPalette(s.readProjectFile)
	if err != nil {
		return views.Palette{}, "", err
	}
	if data == nil {
		return palette, "default", nil
	}
	return palette, revisionOf(string(data)), nil
}

func writePalette(w http.ResponseWriter, palette views.Palette, revision string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"revision": revision, "colours": palette.Colours, "keywords": palette.Keywords()})
}

func (s *Server) handlePalette(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.mu.Lock()
		palette, revision, err := s.readPalette()
		s.mu.Unlock()
		if err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
		writePalette(w, palette, revision)
		return
	}
	body, err := readLimited(r.Body, views.PaletteSize)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	palette, err := views.ParsePalette(body)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, revision, err := s.readPalette()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if revision != r.Header.Get("If-Match") {
		writeError(w, 409, "project colours changed; reload before saving", nil)
		return
	}
	name, err := s.projectDirectory().MetadataPath(views.PaletteName, views.LegacyPaletteName)
	if err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	data, err := json.MarshalIndent(palette, "", "  ")
	if err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	data = append(data, '\n')
	if err = s.projectDirectory().WriteFile(name, data, 0o644, 0o755); err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	writePalette(w, palette, revisionOf(string(data)))
}
