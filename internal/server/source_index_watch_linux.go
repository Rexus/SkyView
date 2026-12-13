package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const sourceWatchMask = syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE | syscall.IN_CREATE | syscall.IN_DELETE |
	syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF

const (
	sourceWatchProjectLimit = 1024
	sourceWatchBufferSize   = 32 << 10
)

type sourceWatch struct {
	ctx      context.Context
	fd       int
	file     *os.File
	mu       sync.Mutex
	projects map[*Server]map[uint32]bool
	timers   map[*Server]*time.Timer
	semantic map[*Server]bool
	coverage uint64
}

func newSourceIndexWatcher(ctx context.Context) sourceIndexWatcher {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil
	}
	w := &sourceWatch{ctx: ctx, fd: fd, file: os.NewFile(uintptr(fd), "skyview-project-notifications"),
		projects: make(map[*Server]map[uint32]bool), timers: make(map[*Server]*time.Timer), semantic: make(map[*Server]bool)}
	go w.readEvents()
	context.AfterFunc(ctx, w.close)
	return w
}

func (w *sourceWatch) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fd < 0 {
		return
	}
	w.fd = -1
	for project, timer := range w.timers {
		timer.Stop()
		delete(w.timers, project)
		delete(w.semantic, project)
	}
	for project := range w.projects {
		project.indexWatchActive.Store(false)
		project.indexWatchCoverage.Store(0)
	}
	_ = w.file.Close()
}

func (w *sourceWatch) sync(project *Server, directories []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fd < 0 || len(directories) > 0 && project.indexInventoryRetired.Load() {
		return
	}
	coverage := project.indexWatchCoverage.Swap(0)
	previous := w.projects[project]
	requested := len(directories)
	directories = directories[:min(len(directories), sourceWatchProjectLimit)]
	next := make(map[uint32]bool, len(directories))
	for _, name := range directories {
		root, err := project.projectDirectory().OpenDirectory(name)
		if err != nil {
			continue
		}
		file, err := root.Open(".")
		root.Close()
		if err != nil {
			continue
		}
		// Attach to the confined directory handle even if its path is replaced.
		watch, err := syscall.InotifyAddWatch(w.fd, "/proc/self/fd/"+strconv.FormatUint(uint64(file.Fd()), 10), sourceWatchMask|syscall.IN_ONLYDIR)
		file.Close()
		if err == nil && watch >= 0 && watch <= math.MaxInt32 {
			next[uint32(watch)] = true
		}
	}
	if len(next) == 0 {
		delete(w.projects, project)
		if timer := w.timers[project]; timer != nil {
			timer.Stop()
			delete(w.timers, project)
			delete(w.semantic, project)
		}
	} else {
		w.projects[project] = next
	}
	project.indexWatchActive.Store(len(next) > 0)
	if requested > 0 && len(next) == requested {
		if coverage == 0 || !maps.Equal(previous, next) {
			w.coverage++
			coverage = w.coverage
		}
		project.indexWatchCoverage.Store(coverage)
	}
	for watch := range previous {
		if !next[watch] && !w.watched(watch) {
			_, _ = syscall.InotifyRmWatch(w.fd, watch)
		}
	}
}

func (w *sourceWatch) watched(watch uint32) bool {
	for _, watches := range w.projects {
		if watches[watch] {
			return true
		}
	}
	return false
}

func (w *sourceWatch) readEvents() {
	defer w.close()
	buffer := make([]byte, sourceWatchBufferSize)
	for w.ctx.Err() == nil {
		n, err := w.file.Read(buffer)
		if err != nil {
			return // Periodic reconciliation continues if notifications stop.
		}
		for data := buffer[:n]; len(data) >= syscall.SizeofInotifyEvent; {
			watch := binary.NativeEndian.Uint32(data[0:4])
			mask := binary.NativeEndian.Uint32(data[4:8])
			length := binary.NativeEndian.Uint32(data[12:16])
			if length > sourceWatchBufferSize-syscall.SizeofInotifyEvent ||
				int(length) > len(data)-syscall.SizeofInotifyEvent {
				break
			}
			end := syscall.SizeofInotifyEvent + int(length)
			name := string(bytes.TrimRight(data[syscall.SizeofInotifyEvent:end], "\x00"))
			w.notify(watch, mask, name)
			data = data[end:]
		}
	}
}

func (w *sourceWatch) notify(watch uint32, mask uint32, name string) {
	overflow := mask&syscall.IN_Q_OVERFLOW != 0
	lost := mask&(syscall.IN_IGNORED|syscall.IN_UNMOUNT|syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF) != 0
	directory := mask&syscall.IN_ISDIR != 0 || name == ""
	topology := directory && mask&(syscall.IN_CREATE|syscall.IN_DELETE|syscall.IN_MOVED_FROM|syscall.IN_MOVED_TO) != 0
	ext := filepath.Ext(name)
	if !overflow && !lost && !directory && mask&sourceWatchMask != 0 && strings.HasSuffix(name, ".views.json") {
		w.mu.Lock()
		defer w.mu.Unlock()
		for project, watches := range w.projects {
			if watches[watch] {
				project.savedViewChanges.Add(1)
			}
		}
		return // Saved layout changes do not invalidate native source indexing.
	}
	if !overflow && !lost && (mask&sourceWatchMask == 0 ||
		strings.HasPrefix(name, ".") || name == "node_modules") {
		return
	}
	semantic := overflow || lost || directory || ext == ".sysml" || ext == ".kerml" || name == standardsFile
	w.mu.Lock()
	defer w.mu.Unlock()
	for project, watches := range w.projects {
		if !overflow && !watches[watch] {
			continue
		}
		project.indexWatchChanges.Add(1)
		project.indexInventoryDirty.Store(true)
		if semantic {
			// Conditional navigation must see the event before native work is queued.
			project.indexModelChanges.Add(1)
		}
		if overflow || lost || topology {
			project.indexWatchCoverage.Store(0)
		}
		w.semantic[project] = w.semantic[project] || semantic
		if timer := w.timers[project]; timer != nil {
			continue // Coalesce bursts while bounding the time to the next pass.
		}
		w.timers[project] = time.AfterFunc(180*time.Millisecond, func() {
			w.mu.Lock()
			_, pending := w.timers[project]
			semantic := w.semantic[project]
			delete(w.timers, project)
			delete(w.semantic, project)
			w.mu.Unlock()
			if pending && w.ctx.Err() == nil {
				project.noticeWatchedSourceChange(semantic)
			}
		})
	}
}
