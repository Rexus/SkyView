package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"github.com/Rexus/SkyView/internal/projects"
)

const tourPreferencePath = ".skyview/tour.json"

type tourPreference struct {
	Enabled  bool   `json:"enabled"`
	Revision string `json:"revision"`
}

func (s *Server) handleTourPreference(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// Hosted access already selects the authenticated account's workspace.
	if r.Method == http.MethodPut {
		var request struct {
			Enabled *bool `json:"enabled"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if err := decodeJSON(r, &request); err != nil || request.Enabled == nil {
			writeError(w, http.StatusBadRequest, "Send an enabled boolean.", nil)
			return
		}
		preference := tourPreference{Enabled: *request.Enabled, Revision: rand.Text()}
		data, err := json.Marshal(preference)
		if err == nil {
			err = projects.WriteFile(s.workspace, tourPreferencePath, data, 0o600, 0o700)
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Could not save your guided tour preference.", nil)
			return
		}
		writeJSON(w, http.StatusOK, preference)
		return
	}

	preference := tourPreference{Enabled: true}
	data, err := projects.ReadFile(s.workspace, tourPreferencePath, 1024)
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusOK, preference)
		return
	}
	if err != nil || json.Unmarshal(data, &preference) != nil || preference.Revision == "" {
		writeError(w, http.StatusInternalServerError, "Could not read your guided tour preference.", nil)
		return
	}
	writeJSON(w, http.StatusOK, preference)
}
