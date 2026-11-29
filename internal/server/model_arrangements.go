package server

import (
	"encoding/json"
	"net/http"
	"strings"
)

type modelArrangement struct {
	Pattern   string `json:"pattern"`
	Direction string `json:"direction,omitempty"`
}

func (a modelArrangement) valid() bool {
	switch a.Pattern {
	case "flow":
		switch a.Direction {
		case "", "TB", "BT", "LR", "RL":
			return true
		}
	case "horizontal", "vertical", "grid":
		return a.Direction == ""
	}
	return false
}

func (s *Server) handlePatchLayoutArrangement(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := s.filePath(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	var req struct {
		Scope       string           `json:"scope"`
		Arrangement modelArrangement `json:"arrangement"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if strings.TrimSpace(req.Scope) == "" || len(req.Scope) > 8192 || !req.Arrangement.valid() {
		writeError(w, http.StatusBadRequest, "invalid model scope or arrangement", nil)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.readFile(name); err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	current, err := s.readLayout(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	var layout map[string]json.RawMessage
	if err := json.Unmarshal(current, &layout); err != nil || layout == nil {
		writeError(w, http.StatusConflict, "could not read the saved model layout", nil)
		return
	}
	choices := map[string]json.RawMessage{}
	if saved := layout["arrangements"]; saved != nil {
		if err := json.Unmarshal(saved, &choices); err != nil {
			writeError(w, http.StatusConflict, "could not read the saved model arrangements", nil)
			return
		}
	}
	if choices == nil {
		choices = map[string]json.RawMessage{}
	}
	value, err := json.Marshal(req.Arrangement)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	choices[req.Scope] = value
	layout["arrangements"], err = json.Marshal(choices)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	body, err := json.Marshal(layout)
	if err == nil {
		err = s.writeLayout(name, body)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
