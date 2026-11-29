package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

// This small project file follows ZIP and Git snapshot exports. The server's
// independently provisioned locks remain the only authority for executable tools.
const standardsFile = "skyview.standards.json"

type standardsPin struct {
	Release string `json:"release"`
	Lock    string `json:"lockSHA256"`
}

type projectStandards struct {
	standards.Identity
	Pin       standardsPin       `json:"pin"`
	Default   string             `json:"defaultRelease"`
	Available []standards.Bundle `json:"available"`
}

func (s *Server) readStandardsPin() (standardsPin, error) {
	path, err := projects.Resolve(s.workspace, standardsFile)
	if err != nil {
		return standardsPin{}, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return standardsPin{}, nil
	}
	if err != nil {
		return standardsPin{}, err
	}
	var pin standardsPin
	if len(data) > 4096 || json.Unmarshal(data, &pin) != nil ||
		(pin.Release == "") != (pin.Lock == "") || len(pin.Release) > 32 ||
		(pin.Lock != "" && (len(pin.Lock) != 64 || strings.Trim(pin.Lock, "0123456789abcdef") != "")) {
		return standardsPin{}, fmt.Errorf("Invalid project standards pin")
	}
	return pin, nil
}

func (s *Server) runnerFor(release string) *standards.Runner {
	if s.native != nil && (release == "" || release == s.native.Release().Version) {
		return s.native
	}
	return s.standardProfiles[release]
}

func (s *Server) pinnedRunner(pin standardsPin) (*standards.Runner, error) {
	runner := s.runnerFor(pin.Release)
	if pin.Release != "" && (runner == nil || runner.LockSHA256() != pin.Lock) {
		return nil, fmt.Errorf("Project requires standards bundle %s with the recorded lock. Choose a configured bundle or restore the matching installation.", pin.Release)
	}
	if runner == nil {
		return nil, fmt.Errorf("Native checker is not configured")
	}
	return runner, nil
}

func (s *Server) projectRunner() (*standards.Runner, error) {
	pin, err := s.readStandardsPin()
	if err != nil {
		return nil, err
	}
	return s.pinnedRunner(pin)
}

func (s *Server) handleStandardsIdentity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	info := projectStandards{Identity: standards.BuildIdentity(), Available: []standards.Bundle{}}
	if s.native != nil {
		info.Default = s.native.Release().Version
		info.Available = append(info.Available, s.native.Release().Bundle())
	}
	for _, profile := range s.standardProfiles {
		info.Available = append(info.Available, profile.Release().Bundle())
	}
	slices.SortFunc(info.Available, func(a, b standards.Bundle) int { return strings.Compare(b.PublishedAt, a.PublishedAt) })
	pin, err := s.readStandardsPin()
	info.Pin = pin
	if err == nil {
		var runner *standards.Runner
		runner, err = s.pinnedRunner(pin)
		if err == nil {
			info.Identity = runner.Identity()
		}
	}
	if err != nil {
		info.State, info.Error = "unavailable", err.Error()
		if pin.Release != "" {
			info.Release = standards.Release{Version: pin.Release}
			info.Bundle = standards.Bundle{Release: pin.Release}
			info.LockSHA256 = pin.Lock
		}
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleSelectStandards(w http.ResponseWriter, r *http.Request) {
	var request struct{ Release *string }
	if err := decodeJSON(r, &request); err != nil || request.Release == nil {
		writeError(w, http.StatusBadRequest, "Choose a configured standards bundle or the build default.", nil)
		return
	}
	pin, err := s.readStandardsPin()
	if err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	runner := s.runnerFor(*request.Release)
	if runner == nil {
		writeError(w, http.StatusUnprocessableEntity, "That standards bundle is not configured on this server.", nil)
		return
	}
	next := standardsPin{}
	if *request.Release != "" {
		next = standardsPin{runner.Release().Version, runner.LockSHA256()}
	}
	if pin == next {
		s.handleStandardsIdentity(w, r)
		return
	}
	files, err := s.nativeSnapshot("", nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	result, err := runner.Check(r.Context(), files)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	if result.Status != "passed" {
		writeError(w, http.StatusUnprocessableEntity, "The project has errors with the selected bundle. Its standards pin is unchanged.", result.Diagnostics)
		return
	}
	s.mu.Lock()
	current, err := s.nativeSnapshotLocked("", nil)
	currentPin, pinErr := s.readStandardsPin()
	if err != nil || pinErr != nil || currentPin != pin || standards.SnapshotHash(current) != result.SourceSHA256 {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "The project changed during validation. Try switching again.", nil)
		return
	}
	path, err := projects.Resolve(s.workspace, standardsFile)
	if err == nil {
		var data []byte
		data, err = json.MarshalIndent(next, "", "  ")
		if err == nil {
			err = atomicWrite(path, append(data, '\n'))
		}
	}
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	s.handleStandardsIdentity(w, r)
}
