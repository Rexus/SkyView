package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Rexus/SkyView/architecture"
	"github.com/Rexus/SkyView/examples"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/views"
)

//go:embed dist
var distFS embed.FS

// The legacy workspace seed uses the same authoritative starter as the picker.
var sampleModel = examples.Starter()

// Server is the SkyView HTTP application.
type Server struct {
	workspace             string
	mu                    sync.RWMutex
	assistanceMu          sync.Mutex
	catalogMu             sync.Mutex
	projectServers        map[string]*Server
	gitStatus             gitStatusReader
	localProjects         map[string]localProject
	localRoots            map[string]projects.Directory
	localApprovals        bool
	localFolder           *projects.Directory
	localStateRoot        *os.Root
	localState            *projects.Directory
	localRecords          map[string]localFolderRecord
	selfModel             bool
	recursive             bool
	example               fs.FS
	exampleOwner          *Server
	exampleID             string
	defaultView           *projects.DefaultView
	projectionMu          sync.Mutex
	projections           projectProjections
	native                *standards.Runner
	standardProfiles      map[string]*standards.Runner
	sourceIndexMu         sync.Mutex
	indexObservationMu    sync.Mutex
	indexContext          context.Context
	indexWatcher          sourceIndexWatcher
	indexWake             chan struct{}
	indexPriority         *sourceIndexPriority
	indexOpened           atomic.Bool
	indexSource           atomic.Pointer[string]
	indexProjection       atomic.Pointer[projectionObservation]
	indexSourceEvents     atomic.Uint64
	indexProgress         atomic.Pointer[projectIndexProgress]
	indexGeneration       atomic.Uint64
	indexRuns             atomic.Uint64
	indexFiles            atomic.Uint64
	indexWatchEvents      atomic.Uint64
	indexWatchChanges     atomic.Uint64
	indexModelChanges     atomic.Uint64
	indexWatchActive      atomic.Bool
	indexWatchCoverage    atomic.Uint64
	savedViewChanges      atomic.Uint64
	indexInventoryDirty   atomic.Bool
	indexInventoryBusy    atomic.Bool
	indexInventoryQueued  atomic.Bool
	indexInventoryRetired atomic.Bool
	indexInventory        atomic.Pointer[sourceIndexInventory]
	indexInventoryWatch   *sourceInventoryWatch
	indexJobsMu           sync.Mutex
	indexJobs             map[sourceIndexKey]*projectSourceIndexJob
	renamePreview         *sourceRename
	moveFilePreview       *moveFilePreview
	renameReceipts        []renameReceipt
}

// New creates a server rooted at the given workspace directory. If the
// workspace has no SysML files, the bundled example sample is seeded.
func New(workspace string) *Server {
	s := newServer(workspace, standards.NewRunner(standards.DefaultHome(), os.Getenv("SKYVIEW_SYSML_JAVA")))
	var err error
	if s.standardProfiles, err = s.native.LoadProfiles(os.Getenv("SKYVIEW_SYSML_PROFILES")); err != nil {
		log.Printf("standards bundles: %v", err)
	}
	if err := s.ensureWorkspace(); err != nil {
		log.Printf("workspace: %v", err)
	}
	return s
}

func newServer(workspace string, native *standards.Runner) *Server {
	return &Server{workspace: workspace, native: native, projectServers: map[string]*Server{}, localProjects: map[string]localProject{}}
}

// Handler returns the application's HTTP handler.
func (s *Server) Handler() http.Handler {
	app := s.handler("single-user", "local")
	if s.localApprovals || len(s.localRoots) != 0 || s.selfModel {
		return localOnly(app)
	}
	return protectStandaloneBrowser(app)
}

func (s *Server) handler(mode, account string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/about", aboutHandler(mode, account))
	mux.HandleFunc("GET /LICENSE", legalNoticeHandler("LICENSE"))
	mux.HandleFunc("GET /CREDITS.md", legalNoticeHandler("CREDITS.md"))
	mux.HandleFunc("GET /api/help", helpHandler(mode == "multi-user"))
	mux.HandleFunc("GET /api/help/tour", s.handleTourPreference)
	mux.HandleFunc("PUT /api/help/tour", s.handleTourPreference)
	mux.HandleFunc("GET /api/help/assistance", s.handleAssistancePreference)
	mux.HandleFunc("PUT /api/help/assistance", s.handleAssistancePreference)
	mux.HandleFunc("GET /api/standards/updates", handleReleaseUpdates)
	mux.HandleFunc("GET /api/diagram/relationship.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write([]byte(views.RelationshipCSS()))
	})
	s.registerFileRoutes(mux)
	s.registerProjectRoutes(mux, mode == "single-user")

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "unknown API endpoint", nil)
	})

	// Static single-page application.
	static, _ := fs.Sub(distFS, "dist")
	index, _ := fs.ReadFile(static, "index.html")
	fileServer := http.FileServer(http.FS(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", nil)
			return
		}
		if s.selfModel && r.URL.Path == "/" {
			query := r.URL.Query()
			if !query.Has("project") && !query.Has("workspace") {
				query.Set("project", architecture.CheckoutProjectID)
				w.Header().Set("Location", "?"+query.Encode())
				w.WriteHeader(http.StatusTemporaryRedirect)
				return
			}
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if info, err := fs.Stat(static, p); err == nil && p != "index.html" && p != "." {
			if mode == "single-user" && info.Mode().IsRegular() && immutableWorkbenchAsset.MatchString(p) {
				w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		base, _ := r.Context().Value(basePathKey{}).(string)
		html := bytes.Replace(index, []byte("<head>"), []byte(`<head><base href="`+base+`/">`), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(html))
	})

	return s.withMiddleware(mux)
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		setBrowserSecurityHeaders(w.Header())
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeError(w, http.StatusInternalServerError, "internal server error", nil)
			}
			if !strings.HasPrefix(r.URL.Path, "/api/health") {
				log.Printf("%s %q (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func setBrowserSecurityHeaders(header http.Header) {
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Content-Security-Policy", "default-src 'self'; base-uri 'self'; form-action 'self'; "+
		"frame-ancestors 'none'; object-src 'none'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'")
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   "skyview",
		"workspace": s.workspace,
		"time":      time.Now().UTC().Format(time.RFC3339),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string, diags any) {
	body := map[string]any{"error": msg}
	if diags != nil {
		body["diagnostics"] = diags
	}
	writeJSON(w, status, body)
}

func revisionOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:8])
}
