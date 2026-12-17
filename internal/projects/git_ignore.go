package projects

import (
	"archive/zip"
	"context"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Rexus/SkyView/internal/views"
)

const (
	maxGitIgnoreBytes       = 128 << 10
	maxGitIgnoreRules       = 512
	maxGitIgnoreTests       = 1 << 19
	maxGitIgnoreDirectories = 4 * MaxEntries
)

type gitIgnoreRule struct {
	pattern       *regexp.Regexp
	anchored      bool
	directoryOnly bool
	negated       bool
}

type gitIgnoreScope struct {
	name    string
	parent  *gitIgnoreScope
	rules   []gitIgnoreRule
	unknown bool
}

type gitIgnoreMatch struct {
	file    string
	unknown bool
}

type snapshotIgnoreScan struct {
	entries     map[string]*zip.File
	scopes      map[string]*gitIgnoreScope
	dirs        map[string]gitIgnoreMatch
	bytes       int
	rules       int
	tests       int
	directories int
	limited     bool
}

func snapshotGitIgnoreWarnings(ctx context.Context, entries []*zip.File, wrapper, selected string, files map[string][]byte) []GitIgnoreWarning {
	scan := snapshotIgnoreScan{
		entries: map[string]*zip.File{},
		scopes:  map[string]*gitIgnoreScope{},
		dirs:    map[string]gitIgnoreMatch{},
	}
	for _, entry := range entries {
		name := strings.TrimPrefix(entry.Name, wrapper)
		if !entry.FileInfo().IsDir() && path.Base(name) == ".gitignore" {
			scan.entries[path.Dir(name)] = entry
		}
	}
	if len(scan.entries) == 0 {
		return nil
	}
	models := make([]string, 0, len(files))
	for name := range files {
		if ModelPath(name) {
			models = append(models, name)
		}
	}
	sort.Strings(models)
	savedViews := GitIgnoreWarning{Kind: "saved-views"}
	layouts := GitIgnoreWarning{Kind: "layouts"}
	for _, name := range models {
		if scan.limited || ctx.Err() != nil {
			return nil
		}
		preferred, legacy := views.SidecarNames(name)
		if _, present := files[preferred]; !present {
			if _, present := files[legacy]; !present {
				if !scan.record(&savedViews, path.Join(selected, preferred)) {
					scan.record(&savedViews, path.Join(selected, legacy))
				}
			}
		}
		layout := path.Join(".skyview/layouts", strings.TrimSuffix(name, ".sysml")+".layout.json")
		if _, present := files[layout]; !present {
			scan.record(&layouts, path.Join(selected, layout))
		}
	}
	if scan.limited || ctx.Err() != nil {
		return nil
	}
	var warnings []GitIgnoreWarning
	for _, warning := range []GitIgnoreWarning{savedViews, layouts} {
		if warning.Count > 0 {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

func (s *snapshotIgnoreScan) record(warning *GitIgnoreWarning, name string) bool {
	if !Relative(name) {
		return false
	}
	match := s.ignored(name, false)
	if match.file == "" {
		return false
	}
	if warning.Count == 0 {
		warning.Path = name
		warning.RuleFile = match.file
	}
	warning.Count++
	return true
}

func (s *snapshotIgnoreScan) ignored(name string, isDir bool) gitIgnoreMatch {
	dir := path.Dir(name)
	if dir != "." {
		parent, checked := s.dirs[dir]
		if !checked {
			if s.directories >= maxGitIgnoreDirectories {
				s.limited = true
				return gitIgnoreMatch{unknown: true}
			}
			s.directories++
			parent = s.ignored(dir, true)
			s.dirs[dir] = parent
		}
		// A later exception cannot include a file under a still-excluded directory.
		if parent.file != "" || parent.unknown {
			return parent
		}
	}
	basename := gitIgnoreByteString(path.Base(name))
	for scope := s.scope(dir); scope != nil; scope = scope.parent {
		if scope.unknown || s.limited {
			return gitIgnoreMatch{unknown: true}
		}
		relative := gitIgnoreByteString(strings.TrimPrefix(name, strings.TrimSuffix(scope.name, ".gitignore")))
		for i := len(scope.rules) - 1; i >= 0; i-- {
			rule := scope.rules[i]
			if rule.directoryOnly && !isDir {
				continue
			}
			s.tests += 1 + len(rule.pattern.String())/32
			if s.tests > maxGitIgnoreTests {
				s.limited = true
				return gitIgnoreMatch{unknown: true}
			}
			candidate := basename
			if rule.anchored {
				candidate = relative
			}
			if rule.pattern.MatchString(candidate) {
				if rule.negated {
					return gitIgnoreMatch{}
				}
				return gitIgnoreMatch{file: scope.name}
			}
		}
	}
	return gitIgnoreMatch{}
}

func (s *snapshotIgnoreScan) scope(dir string) *gitIgnoreScope {
	if existing, checked := s.scopes[dir]; checked {
		return existing
	}
	var result *gitIgnoreScope
	if dir != "." {
		result = s.scope(path.Dir(dir))
	}
	if entry := s.entries[dir]; entry != nil {
		rules, known := s.readRules(entry)
		result = &gitIgnoreScope{name: path.Join(dir, ".gitignore"), parent: result, rules: rules, unknown: !known}
	}
	s.scopes[dir] = result
	return result
}

func (s *snapshotIgnoreScan) readRules(entry *zip.File) ([]gitIgnoreRule, bool) {
	remaining := maxGitIgnoreBytes - s.bytes
	if remaining < 0 || entry.UncompressedSize64 > uint64(remaining) {
		s.limited = true
		return nil, false
	}
	stream, err := entry.Open()
	if err != nil {
		return nil, false
	}
	data, readErr := io.ReadAll(io.LimitReader(stream, int64(remaining)+1))
	closeErr := stream.Close()
	if len(data) > remaining {
		s.limited = true
		return nil, false
	}
	s.bytes += len(data)
	if readErr != nil || closeErr != nil {
		return nil, false
	}
	var rules []gitIgnoreRule
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line = trimGitIgnoreLine(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		s.rules++
		if s.rules > maxGitIgnoreRules {
			s.limited = true
			return nil, false
		}
		rule, known := parseGitIgnoreRule(line)
		if !known {
			return nil, false
		}
		rules = append(rules, rule)
	}
	return rules, true
}
