package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/Rexus/SkyView/architecture"
)

var gitActionSlot = make(chan struct{}, 1)

type gitProjectState struct {
	Status         *localGitStatus `json:"status"`
	StatusScope    string          `json:"statusScope,omitempty"`
	Pending        bool            `json:"pending,omitempty"`
	Branches       []string        `json:"branches,omitempty"`
	RemoteBranches []string        `json:"remoteBranches,omitempty"`
	Source         string          `json:"currentSource"`
	Repository     string          `json:"repository,omitempty"`
	Location       string          `json:"location,omitempty"`
	ModelRoot      string          `json:"modelRoot,omitempty"`
	Writable       bool            `json:"writable"`
	WriteBlocked   string          `json:"writeBlocked,omitempty"`
	FetchAvailable bool            `json:"fetchAvailable"`
	CanPublish     bool            `json:"canPublish"`
}

type gitActionRequest struct {
	Action  string `json:"action"`
	Branch  string `json:"branch"`
	Message string `json:"message"`
}

func (s *Server) registerGitRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/projects/{project}/git-status", localOnly(http.HandlerFunc(s.handleLocalGitStatus)))
	mux.Handle("POST /api/projects/{project}/git/actions", localOnly(http.HandlerFunc(s.handleGitAction)))
	mux.Handle("POST /api/projects/git/clone", localOnly(http.HandlerFunc(s.handleGitClone)))
}

func (s *Server) selectedGitProject(w http.ResponseWriter, r *http.Request) (*Server, string, *gitCheckout, bool) {
	id := r.PathValue("project")
	project, info, err := s.project(id)
	if err != nil {
		writeError(w, 404, "Project not found", nil)
		return nil, "", nil, false
	}
	switch info.Origin.Kind {
	case gitCloneOrigin, "local", "local-folder":
	default:
		writeError(w, 404, "Git is available for local checkouts and managed clones", nil)
		return nil, "", nil, false
	}
	checkout, err := s.projectGitCheckout(project, id, info.Origin.Kind)
	if err != nil {
		project.gitStatus.invalidate()
		writeError(w, 409, err.Error(), nil)
		return nil, "", nil, false
	}
	return project, info.Origin.Kind, checkout, true
}

func (s *Server) projectGitCheckout(project *Server, id, source string) (*gitCheckout, error) {
	var managed string
	if source == gitCloneOrigin {
		managed = filepath.Join(s.projectRoot(), id, filepath.FromSlash(cloneCheckout))
	}
	return findGitCheckout(project.projectDirectory(), managed)
}

func (s *Server) handleLocalGitStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project, source, checkout, ok := s.selectedGitProject(w, r)
	if !ok {
		return
	}
	if checkout == nil {
		project.gitStatus.invalidate()
		writeJSON(w, 200, gitProjectState{Source: source, Location: project.workspace})
		return
	}
	target, err := identifyGitStatusTarget(checkout)
	if err != nil {
		project.gitStatus.invalidate()
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	id := r.PathValue("project")
	state, err := project.gitStatus.read(r.Context(), project.indexContext, target,
		r.URL.Query().Get("refresh") == "1", func(ctx context.Context) (gitProjectState, error) {
			_, state, _, err := prepareGitOperation(ctx, source, checkout, true)
			if err != nil {
				return gitProjectState{}, err
			}
			current, err := s.projectGitCheckout(project, id, source)
			if err != nil || current == nil {
				return gitProjectState{}, errGitStatusChanged
			}
			actual, err := identifyGitStatusTarget(current)
			if err != nil || !target.matches(actual) {
				return gitProjectState{}, errGitStatusChanged
			}
			state.Status.staged, state.Status.changed = nil, nil
			return state, nil
		})
	if r.Context().Err() != nil {
		return
	}
	switch {
	case errors.Is(err, errGitStatusPending):
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusAccepted, gitProjectState{
			Pending: true, Source: source, Location: checkout.tree.Path, ModelRoot: checkout.modelRoot,
		})
		return
	case errors.Is(err, errGitStatusBusy):
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, err.Error(), nil)
		return
	case errors.Is(err, errGitStatusChanged):
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "Git status timed out. Refresh it or run git status in the checkout terminal.", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	if s.selfModel && id == architecture.CheckoutProjectID {
		state.Writable, state.CanPublish = false, false
		state.WriteBlocked = "Use the signed Git workflow in the SkyView checkout terminal."
	}
	writeJSON(w, 200, state)
}

func prepareGitOperation(ctx context.Context, source string, checkout *gitCheckout, modelStatus bool) (gitCommand, gitProjectState, checkoutGitConfig, error) {
	runner := gitCommand{directory: checkout.tree.Path, checkout: checkout}
	state := gitProjectState{Source: source, Location: checkout.tree.Path, ModelRoot: checkout.modelRoot}
	if modelStatus && checkout.modelRoot != "." {
		state.StatusScope = "model"
	}
	git, err := findGitExecutable()
	if err != nil {
		return runner, state, checkoutGitConfig{}, fmt.Errorf("install Git on the SkyView server to use repository controls")
	}
	status, err := checkout.readStatus(ctx, git, modelStatus)
	if err != nil {
		return runner, state, checkoutGitConfig{}, err
	}
	settings, err := readCheckoutGitConfig(ctx, git, checkout)
	if err != nil {
		return runner, state, settings, err
	}
	runner.config = settings.hash
	state.Status, state.Branches, state.RemoteBranches = &status, status.branches, status.remotes
	if name, ok := settings.remoteFor(status.Branch); ok {
		remote := settings.remotes[name]
		state.Repository, state.FetchAvailable = remote.display, remote.url != ""
		state.CanPublish = state.FetchAvailable && status.Revision != "" && validGitBranch(status.Branch) &&
			settings.upstream[status.Branch] == "" && settings.target[status.Branch] == ""
	}
	if settings.blocked || !checkout.mutableMetadata() {
		state.WriteBlocked = "This checkout has unsupported Git settings, metadata or an unfinished Git operation. Use its terminal to complete the operation."
	} else if tree, err := checkout.tree.Open(); err == nil {
		state.Writable = !localFolderReadOnly(tree)
		tree.Close()
		if !state.Writable {
			state.WriteBlocked = "This checkout is on a read-only mount."
		}
	}
	if !state.Writable {
		state.CanPublish = false
	}
	return runner, state, settings, nil
}

func (settings checkoutGitConfig) remoteFor(branch string) (string, bool) {
	if name := settings.upstream[branch]; name != "" {
		_, ok := settings.remotes[name]
		return name, ok
	}
	if _, ok := settings.remotes["origin"]; ok {
		return "origin", true
	}
	if len(settings.remotes) == 1 {
		for name := range settings.remotes {
			return name, true
		}
	}
	return "", false
}

func (s *Server) handleGitAction(w http.ResponseWriter, r *http.Request) {
	var request gitActionRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	switch request.Action {
	case "stage-model", "commit", "switch", "fetch", "pull", "push", "publish":
	default:
		writeError(w, 400, "Choose a supported Git action", nil)
		return
	}
	project, source, checkout, ok := s.selectedGitProject(w, r)
	if !ok {
		return
	}
	if checkout == nil || s.selfModel && r.PathValue("project") == architecture.CheckoutProjectID {
		writeError(w, 409, "Open a writable Git checkout to perform Git actions", nil)
		return
	}
	select {
	case gitActionSlot <- struct{}{}:
		defer func() { <-gitActionSlot }()
	default:
		writeError(w, 429, "Another Git action is in progress. Try again shortly.", nil)
		return
	}
	project.mu.Lock()
	defer project.mu.Unlock()
	project.gitStatus.invalidate()
	defer project.gitStatus.invalidate()
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	// Action safety checks must account for changes anywhere in the checkout.
	runner, before, settings, err := prepareGitOperation(ctx, source, checkout, false)
	if err != nil {
		writeError(w, 503, err.Error(), nil)
		return
	}
	if !before.Writable {
		writeError(w, 409, before.WriteBlocked, nil)
		return
	}
	if err := runGitAction(ctx, runner, before, settings, request); err != nil {
		writeError(w, 409, err.Error(), nil)
		return
	}
	if request.Action == "pull" || request.Action == "switch" {
		project.invalidateSourceIndex()
		s.wakeSourceIndex()
	}
	// Report a completed operation separately from a subsequent stale read.
	_, after, _, err := prepareGitOperation(ctx, source, checkout, true)
	if err != nil {
		writeError(w, 503, "Git completed, but status could not refresh. Refresh Git status before retrying.", nil)
		return
	}
	writeJSON(w, 200, after)
}

func gitOperationError(ctx context.Context, stderr string, fallback string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("Git timed out. Check the checkout and remote connection before retrying.")
	}
	message := strings.ToLower(stderr)
	switch {
	case strings.Contains(message, "host key verification failed"):
		return errors.New("SSH host verification failed. Verify the host key and add it to the service account's known hosts.")
	case strings.Contains(message, "permission denied (publickey)"):
		return errors.New("SSH authentication failed. Load the repository key into the service account's SSH agent and retry.")
	case strings.Contains(message, "certificate"), strings.Contains(message, "ssl"):
		return errors.New("HTTPS certificate verification failed. Check the repository certificate and the service account's trusted CA.")
	case strings.Contains(message, "authentication failed"), strings.Contains(message, "could not read username"), strings.Contains(message, "credential"):
		return errors.New("HTTPS authentication failed. Configure a credential helper for the SkyView service account and retry.")
	case strings.Contains(message, "couldn't find remote ref"):
		return errors.New("The upstream branch is missing from the remote. Check the branch in the checkout terminal.")
	case strings.Contains(message, "non-fast-forward"), strings.Contains(message, "fetch first"), strings.Contains(message, "[rejected]"),
		strings.Contains(message, "failed to push some refs"):
		return errors.New("The remote rejected the push. Fetch to review branch status and resolve divergence in the checkout terminal.")
	case strings.Contains(message, "overwritten"), strings.Contains(message, "not possible to fast-forward"):
		return errors.New("Git stopped to preserve local changes or divergent history. Resolve the checkout in its terminal.")
	case strings.Contains(message, "unable to auto-detect email"), strings.Contains(message, "author identity unknown"), strings.Contains(message, "empty ident"):
		return errors.New("Configure the Git author name and email for this checkout or the SkyView service account, then retry.")
	case strings.Contains(message, "failed to sign"), strings.Contains(message, "gpg"), strings.Contains(message, "signingkey"):
		return errors.New("Git could not sign the commit. Make the configured signing key available to the service account or commit in the checkout terminal.")
	}
	return errors.New(fallback)
}
