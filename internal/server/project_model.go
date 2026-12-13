package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

const (
	maxSavedProjections      = 3
	maxProjectionWeight      = 24 << 20
	projectionRevisionHeader = "SkyView-Projection-Revision"
	sceneRevisionHeader      = "SkyView-Scene-Revision"
)

// Receipts are valid only for this server process and project. A restart
// could change the parser or renderer without changing any source bytes.
var navigationEpoch = rand.Text()

func (s *Server) navigationTag(name, revision, viewID string, layout []byte, palette *views.Palette) string {
	if revision == "" {
		return ""
	}
	hash := sha256.New()
	// All fields have unambiguous boundaries including the palette's map keys.
	if err := json.NewEncoder(hash).Encode([]any{navigationEpoch, s.workspace, s.exampleID, name, revision, viewID, palette}); err != nil {
		return ""
	}
	hash.Write(layout)
	return fmt.Sprintf(`"%x"`, hash.Sum(nil))
}

type projectProjection struct {
	name   string
	model  *sysml.Model
	weight int
}

type projectProjections struct {
	observation    projectionObservation
	linked         *sysml.LinkedProject
	entries        []projectProjection
	linkedWeight   int
	documentWeight int
}

// Source revisions prove bytes only within the observed project and time window.
type projectionObservation struct {
	revision     string
	observedAt   time.Time
	generation   uint64
	watchChanges uint64
	scope        projects.Directory
	rootInfo     fs.FileInfo
}

func (s *Server) projectionObservationCurrent(observation projectionObservation) bool {
	if observation.generation != s.indexGeneration.Load() {
		return false
	}
	if s.example != nil {
		return true
	}
	if observation.rootInfo == nil || time.Since(observation.observedAt) >= sourceInventoryMaxAge ||
		observation.watchChanges != s.indexModelChanges.Load() || observation.scope != s.projectDirectory() {
		return false
	}
	info, err := inventoryRootInfo(observation.scope)
	return err == nil && os.SameFile(observation.rootInfo, info) &&
		observation.watchChanges == s.indexModelChanges.Load()
}

// Both navigation and indexing collect the same inputs. Keep the root handle
// long enough to bind the result to the directory actually read.
func (s *Server) readProjectionSnapshot(generation uint64) (map[string]string, projectionObservation, error) {
	observation := projectionObservation{
		observedAt: time.Now(), generation: generation, watchChanges: s.indexModelChanges.Load(),
	}
	if s.example != nil || !s.recursive {
		files, err := s.nativeSnapshotLocked("", nil)
		return files, observation, err
	}
	observation.scope = s.projectDirectory()
	root, err := observation.scope.Open()
	if err != nil {
		return nil, observation, err
	}
	defer root.Close()
	observation.rootInfo, err = root.Stat(".")
	if err != nil {
		return nil, observation, err
	}
	files, err := standards.CollectDirectory(projects.Directory{Root: root, Child: "."})
	return files, observation, err
}

func (s *Server) projectModel(name, content string) *sysml.Model {
	model, _ := s.projectProjection(name, content)
	return model
}

// The caller holds the project lock. The exact source bytes establish the
// reusable projection. A draft can replace one file only in its own snapshot.
func (s *Server) projectProjection(name, content string) (*sysml.Model, string) {
	return s.projectProjectionAtRevision(name, content, "")
}

func (s *Server) projectModelAtRevision(name, content, revision string) *sysml.Model {
	model, _ := s.projectProjectionAtRevision(name, content, revision)
	return model
}

func (s *Server) projectProjectionAtRevision(name, content, revision string) (*sysml.Model, string) {
	if !s.recursive {
		return sysml.Parse(content), ""
	}
	// Readers can share the project lock with a directory scan. Serialize only
	// the linked snapshot and its document LRU, including the first link.
	s.projectionMu.Lock()
	defer s.projectionMu.Unlock()
	generation := s.indexGeneration.Load()
	cache := &s.projections
	observed := s.indexProjection.Load()
	observation := cache.observation
	if observed != nil && observed.observedAt.After(observation.observedAt) {
		observation = *observed
	}
	var files map[string]string
	if observation.revision != "" && (revision == "observed" || revision == observation.revision) &&
		s.projectionObservationCurrent(observation) {
		if observation.revision == cache.observation.revision {
			if saved, ok := cache.linked.Source(name); ok && saved == content {
				cache.observation = observation
				return cache.model(name), observation.revision
			}
		} else if cache.linked == nil && observed != nil {
			files = s.observedProjectionFiles(observation.revision)
		}
	}
	var err error
	if files == nil {
		files, observation, err = s.readProjectionSnapshot(generation)
	}
	if err != nil {
		s.projections = projectProjections{}
		model := sysml.Parse(content)
		model.Diagnostics = append(model.Diagnostics, sysml.Diagnostic{
			Severity: sysml.SeverityWarning, Line: 1, Column: 1,
			Message: "Could not load sibling project models: " + err.Error(),
		})
		return model, ""
	}
	saved, present := files[name]
	if !present || saved != content || !strings.HasSuffix(name, ".sysml") {
		return sysml.ParseProject(name, content, files), ""
	}
	sourceBytes := 0
	for _, source := range files {
		sourceBytes += len(source)
	}
	if sourceBytes > maxProjectionWeight {
		s.projections = projectProjections{}
		return sysml.ParseProject(name, content, files), ""
	}
	snapshot := sourceIndexSnapshot(files)
	observation.revision = hex.EncodeToString(snapshot[:])
	if cache.observation.revision != observation.revision {
		linked := sysml.LinkProject(files)
		weight := linked.EstimatedWeight()
		if weight > maxProjectionWeight {
			s.projections = projectProjections{}
			return linked.Model(name), ""
		}
		*cache = projectProjections{linked: linked, linkedWeight: weight}
	}
	cache.observation = observation
	if !s.projectionObservationCurrent(observation) {
		observation.revision = ""
	}
	return cache.model(name), observation.revision
}

// On first navigation the native worker may have observed the source before
// any document was linked. Read just the source paths, never trust metadata
// alone. A partial set or even a line-ending change requires fresh collection.
func (s *Server) observedProjectionFiles(revision string) map[string]string {
	inventory, status := s.observedInventory()
	if status != "ready" {
		return nil
	}
	files := make(map[string]string)
	remaining := int64(standards.MaxSourceBytes)
	for _, file := range inventory.Files {
		if file.Kind != "model" {
			continue
		}
		if len(files) >= standards.MaxFiles {
			return nil
		}
		data, err := s.readProjectFile(file.Name, min(maxFileSize, remaining))
		if err != nil {
			return nil
		}
		files[file.Name] = string(data)
		remaining -= int64(len(data))
	}
	if standards.ValidateSnapshot(files) != nil || !s.sourceInventoryIsCurrent(inventory) {
		return nil
	}
	exact := sourceIndexSnapshot(files)
	current := s.indexProjection.Load()
	if current == nil || current.revision != revision || hex.EncodeToString(exact[:]) != revision {
		return nil
	}
	return files
}

func (cache *projectProjections) model(name string) *sysml.Model {
	for i, entry := range cache.entries {
		if entry.name == name {
			// The first entry is the most recently used.
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.model
		}
	}
	model := cache.linked.Model(name)
	weight := model.EstimatedProjectionWeight()
	if cache.linkedWeight+weight > maxProjectionWeight {
		return model
	}
	for len(cache.entries) == maxSavedProjections || cache.linkedWeight+cache.documentWeight+weight > maxProjectionWeight {
		last := len(cache.entries) - 1
		cache.documentWeight -= cache.entries[last].weight
		cache.entries = slices.Delete(cache.entries, last, last+1)
	}
	cache.entries = slices.Insert(cache.entries, 0, projectProjection{name, model, weight})
	cache.documentWeight += weight
	return model
}
