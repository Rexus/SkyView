package server

import (
	"net/http"

	"github.com/Rexus/SkyView/internal/standards"
)

func (s *Server) handleEvaluateCalculation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		standards.CalculationRequest
		Content *string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if _, err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	name := r.PathValue("name")
	files, err := s.nativeSnapshot(name, req.Content)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	result, err := runner.Evaluate(r.Context(), files, name, req.CalculationRequest)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
