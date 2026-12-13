package server

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"

	"github.com/Rexus/SkyView/internal/projects"
)

const (
	assistancePreferencePath  = ".skyview/assistance.json"
	assistancePreferenceSize  = 4096
	assistanceDefaultRevision = "default"
)

type assistanceSettings struct {
	Mode        string            `json:"mode"`
	Disciplines map[string]string `json:"disciplines,omitempty"`
}

type assistancePreference struct {
	Settings assistanceSettings `json:"settings"`
	Revision string             `json:"revision"`
}

func (s *Server) handleAssistancePreference(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var settings assistanceSettings
	if r.Method == http.MethodPut {
		body := http.MaxBytesReader(w, r.Body, assistancePreferenceSize)
		if !decodeAssistancePreference(body, &settings) || !settings.valid() {
			writeError(w, http.StatusBadRequest, "Send a supported assistance mode and discipline settings.", nil)
			return
		}
	}

	s.assistanceMu.Lock()
	defer s.assistanceMu.Unlock()
	current, err := s.readAssistancePreference()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not read your assistance settings.", nil)
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, current)
		return
	}
	revisions := r.Header.Values("If-Match")
	if len(revisions) != 1 || revisions[0] != current.Revision {
		writeError(w, http.StatusConflict, "Assistance settings changed. Reload them before saving.", nil)
		return
	}

	updated := assistancePreference{Settings: settings, Revision: rand.Text()}
	data, err := json.Marshal(updated)
	if err == nil {
		err = projects.WriteFile(s.workspace, assistancePreferencePath, data, 0o600, 0o700)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not save your assistance settings.", nil)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) readAssistancePreference() (assistancePreference, error) {
	data, err := projects.ReadFile(s.workspace, assistancePreferencePath, assistancePreferenceSize)
	if errors.Is(err, os.ErrNotExist) {
		return assistancePreference{Settings: assistanceSettings{Mode: "tips"}, Revision: assistanceDefaultRevision}, nil
	}
	if err != nil {
		return assistancePreference{}, err
	}
	var current assistancePreference
	if !decodeAssistancePreference(bytes.NewReader(data), &current) || !current.Settings.valid() ||
		current.Revision == "" || current.Revision == assistanceDefaultRevision {
		return assistancePreference{}, errors.New("invalid saved assistance settings")
	}
	return current, nil
}

func decodeAssistancePreference(body io.Reader, target any) bool {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return false
	}
	_, err := decoder.Token()
	return err == io.EOF
}

func (settings assistanceSettings) valid() bool {
	switch settings.Mode {
	case "guided", "tips", "professional", "custom":
	default:
		return false
	}
	for discipline, level := range settings.Disciplines {
		switch discipline {
		case "methodology", "requirements", "architecture", "syntax", "diagramming",
			"traceability", "verification", "architecture-as-code", "git":
		default:
			return false
		}
		switch level {
		case "guided", "tips", "off":
		default:
			return false
		}
	}
	return true
}
