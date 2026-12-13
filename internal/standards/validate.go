package standards

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Rexus/SkyView/internal/projects"
)

const MaxSourceBytes = 32 << 20
const MaxFiles = 1000

var ErrBusy = errors.New("native checker is busy; retry shortly")
var ErrEmptySnapshot = fmt.Errorf("project must contain 1–%d source files", MaxFiles)

type Diagnostic struct {
	File     string `json:"file"`
	Origin   string `json:"origin,omitempty"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Code     string `json:"code,omitempty"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Source   string `json:"source"`
	Range    *struct {
		Start int `json:"start"`
		End   int `json:"end"`
	} `json:"range,omitempty"`
}
type Result struct {
	Status             string       `json:"status"`
	Identity           Identity     `json:"identity"`
	Release            Release      `json:"release"`
	SourceSHA256       string       `json:"sourceSHA256"`
	FilesChecked       int          `json:"filesChecked"`
	Diagnostics        []Diagnostic `json:"diagnostics"`
	LibraryDiagnostics []Diagnostic `json:"libraryDiagnostics"`
	Error              string       `json:"error,omitempty"`
}
type Runner struct {
	Home, Java    string
	StrictLibrary bool
	Timeout       time.Duration
	active        chan struct{}
	schedule      *pilotSchedule
	release       Release
}

type pilotSchedule struct {
	mu               sync.Mutex
	interactiveUntil time.Time
	backgroundSince  time.Time
	lastBackground   time.Time
}

const (
	interactiveReservation = 2500 * time.Millisecond
	backgroundMaxWait      = 10 * time.Second
	backgroundRetryWindow  = 5 * time.Second
)

func NewRunner(home, java string) *Runner {
	if java == "" {
		java = "java"
		if javaHome := os.Getenv("JAVA_HOME"); javaHome != "" {
			name := "java"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			if executable, err := exec.LookPath(filepath.Join(javaHome, "bin", name)); err == nil {
				java = executable
			}
		}
	}
	return &Runner{Home: home, Java: java, Timeout: 120 * time.Second, active: make(chan struct{}, 1), schedule: &pilotSchedule{}, release: Pinned()}
}
func ValidateSnapshot(files map[string]string) error {
	if len(files) == 0 {
		return ErrEmptySnapshot
	}
	if len(files) > MaxFiles {
		return fmt.Errorf("project must contain 1–%d source files", MaxFiles)
	}
	total := 0
	for name, source := range files {
		if !filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, "\\") || strings.Contains(name, ":") || strings.HasPrefix(name, "/") || strings.Contains(name, "//") {
			return fmt.Errorf("invalid project-relative model path: %q", name)
		}
		for _, part := range strings.Split(name, "/") {
			if part == "." || part == ".." || part == "" {
				return fmt.Errorf("invalid project-relative model path: %q", name)
			}
		}
		if !strings.HasSuffix(name, ".sysml") && !strings.HasSuffix(name, ".kerml") {
			return fmt.Errorf("unsupported source extension: %s", name)
		}
		if !utf8.ValidString(source) {
			return fmt.Errorf("source is not UTF-8: %s", name)
		}
		total += len(source)
		if len(source) > 16<<20 || total > MaxSourceBytes {
			return fmt.Errorf("source snapshot exceeds size limit")
		}
	}
	return nil
}
func SnapshotHash(files map[string]string) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprint(h, n, "\x00", files[n], "\x00")
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func (r *Runner) Check(ctx context.Context, files map[string]string) (result Result, err error) {
	return r.check(ctx, files, "", nil, nil)
}

func (r *Runner) CheckSource(ctx context.Context, files map[string]string, name string) (Result, SourceIndex, error) {
	var index SourceIndex
	result, err := r.check(ctx, files, name, &index, nil)
	return result, index, err
}

func (r *Runner) check(ctx context.Context, files map[string]string, activeFile string, index *SourceIndex, realizations *RealizationSnapshot) (result Result, err error) {
	result = Result{Status: "unavailable", Identity: identity(r.release), Release: r.release, SourceSHA256: SnapshotHash(files), Diagnostics: []Diagnostic{}, LibraryDiagnostics: []Diagnostic{}}
	defer func() {
		if err != nil {
			result.Error = err.Error()
		}
	}()
	if err = ValidateSnapshot(files); err != nil {
		return
	}
	request := map[string]any{"files": files}
	if index != nil {
		request["sourceIndex"] = activeFile
		request["validate"] = true
	}
	if realizations != nil {
		request["realizations"] = true
	}
	response, err := r.runPilot(ctx, request)
	if err != nil {
		return
	}
	var checked struct {
		Diagnostics  []Diagnostic         `json:"diagnostics"`
		FilesChecked int                  `json:"filesChecked"`
		Index        *SourceIndex         `json:"index"`
		Realizations *RealizationSnapshot `json:"realizations"`
	}
	if e := json.Unmarshal(response, &checked); e != nil || checked.FilesChecked != len(files) || checked.Diagnostics == nil {
		err = fmt.Errorf("incomplete native checker response")
		return
	}
	if index != nil {
		if checked.Index == nil || checked.Index.Sites == nil || checked.Index.Symbols == nil {
			err = fmt.Errorf("incomplete native source index")
			return
		}
		*index = *checked.Index
	}
	result.Identity.State = "verified"
	result.FilesChecked = checked.FilesChecked
	result.Status = "passed"
	for _, d := range checked.Diagnostics {
		if _, ok := files[d.File]; !ok {
			err = fmt.Errorf("native checker returned an unknown source file")
		} else if d.Severity != "error" && d.Severity != "warning" && d.Severity != "info" {
			err = fmt.Errorf("native checker returned an unknown severity")
		} else if d.Range != nil && (d.Range.Start < 0 || d.Range.End < d.Range.Start || d.Range.End > len(files[d.File])) {
			err = fmt.Errorf("native checker returned an invalid source range")
		}
		if err != nil {
			result.Status = "unavailable"
			return
		}
		if d.Origin == "standard-library" {
			result.LibraryDiagnostics = append(result.LibraryDiagnostics, d)
			if r.StrictLibrary && d.Severity == "error" {
				result.Status = "failed"
			}
		} else {
			result.Diagnostics = append(result.Diagnostics, d)
			if d.Severity == "error" {
				result.Status = "failed"
			}
		}
	}
	if realizations != nil {
		if checked.Realizations == nil || checked.Realizations.Annotations == nil || checked.Realizations.Problems == nil ||
			checked.Realizations.Relationships == nil || checked.Realizations.RelationshipIssues == nil {
			err = fmt.Errorf("incomplete native realization response")
			result.Status = "unavailable"
			return
		}
		realizations.Problems = checked.Realizations.Problems
		if result.Status == "passed" {
			realizations.Annotations = checked.Realizations.Annotations
			realizations.Relationships = checked.Realizations.Relationships
			realizations.RelationshipIssues = checked.Realizations.RelationshipIssues
		}
	}
	return
}

func (r *Runner) runPilot(ctx context.Context, request map[string]any) ([]byte, error) {
	return r.runPilotWithPriority(ctx, request, false)
}

func (r *Runner) acquirePilot(background bool, now time.Time) bool {
	schedule := r.schedule
	schedule.mu.Lock()
	defer schedule.mu.Unlock()
	if now.Sub(schedule.lastBackground) > backgroundRetryWindow {
		schedule.backgroundSince = time.Time{}
	}
	if background {
		if schedule.backgroundSince.IsZero() {
			schedule.backgroundSince = now
		}
		schedule.lastBackground = now
	}
	backgroundDue := !schedule.backgroundSince.IsZero() && now.Sub(schedule.backgroundSince) >= backgroundMaxWait
	if (background && !backgroundDue && now.Before(schedule.interactiveUntil)) || (!background && backgroundDue) {
		return false
	}
	select {
	case r.active <- struct{}{}:
		if background {
			schedule.backgroundSince = time.Time{}
		}
		return true
	default:
		if !background {
			// A foreground caller receiving Retry-After needs a chance to take the
			// next slot after the running background batch finishes.
			schedule.interactiveUntil = now.Add(interactiveReservation)
		}
		return false
	}
}

func (r *Runner) runPilotWithPriority(ctx context.Context, request map[string]any, background bool) ([]byte, error) {
	ReportSourceIndexPhase(ctx, SourceIndexQueue, 0)
	if !r.acquirePilot(background, time.Now()) {
		return nil, ErrBusy
	}
	defer func() { <-r.active }()
	ReportSourceIndexPhase(ctx, SourceIndexNative, 0)
	if err := verifyRelease(r.Home, r.release); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	ReportSourceIndexPhase(ctx, SourceIndexNative, time.Until(deadline).Round(time.Millisecond))
	temp, e := os.MkdirTemp("", "skyview-sysml-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(temp)
	source := filepath.Join(temp, "SkyViewValidator.java")
	if err := os.WriteFile(source, bridge, 0600); err != nil {
		return nil, err
	}
	home, e := filepath.Abs(r.Home)
	if e != nil {
		return nil, e
	}
	input, e := json.Marshal(request)
	if e != nil {
		return nil, e
	}
	// The bridge accepts JSON and model text. The checker has no need to read Java object streams.
	cmd := exec.CommandContext(ctx, r.Java, "-Xmx1g", "-Dfile.encoding=UTF-8", "-Djdk.serialFilter=!*",
		"-cp", filepath.Join(home, "kernel.jar"), source, filepath.Join(home, "sysml.library"))
	cmd.Dir = temp
	cmd.Stdin = bytes.NewReader(input)
	stdout := &limitedBuffer{limit: 8 << 20}
	stderr := &limitedBuffer{limit: 32 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if e = cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("native validation cancelled or timed out: %w", ctx.Err())
		}
		return nil, fmt.Errorf("native checker failed (requires JDK 21+): %w: %s", e, stderr.String())
	}
	ReportSourceIndexPhase(ctx, SourceIndexProcessing, 0)
	return stdout.Bytes(), nil
}

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *limitedBuffer) Bytes() []byte  { return b.buffer.Bytes() }
func (b *limitedBuffer) String() string { return b.buffer.String() }
func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		b.buffer.Write(p)
	}
	return n, nil
}

// Collect reads one project only, rejecting source symlinks. No file is modified.
func Collect(root string) (map[string]string, error) {
	return CollectDirectory(projects.Directory{Path: root})
}

func CollectDirectory(directory projects.Directory) (map[string]string, error) {
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	directory.Root, directory.Child = root, "."
	files := map[string]string{}
	count := 0
	total := 0
	err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "bin") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is not a model input: %s", rel)
		}
		if !strings.HasSuffix(rel, ".sysml") && !strings.HasSuffix(rel, ".kerml") {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() > 16<<20 || total+int(info.Size()) > MaxSourceBytes || count >= MaxFiles {
			return fmt.Errorf("project source exceeds limits: %s", rel)
		}
		b, e := directory.ReadFile(rel, min(projects.MaxFile, int64(MaxSourceBytes-total)))
		if e != nil {
			return e
		}
		files[rel] = string(b)
		total += len(b)
		count++
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, ValidateSnapshot(files)
}
