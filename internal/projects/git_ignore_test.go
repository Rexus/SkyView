package projects

import (
	"archive/zip"
	"context"
	"slices"
	"strings"
	"testing"
)

func TestSnapshotGitIgnoreWarnings(t *testing.T) {
	const rootRule = "repo-sha/.gitignore"
	const model = "repo-sha/architecture/model/"
	for _, test := range []struct {
		name    string
		archive map[string]string
		want    []GitIgnoreWarning
	}{
		{
			name: "ancestor rules apply at zero and multiple nested levels",
			archive: map[string]string{
				rootRule:                                "/architecture/model/**/.*.views.json\n/architecture/model/.skyview/layouts/\n*.py[cod]\n",
				model + "Root.sysml":                    "package Root;",
				model + "models/sub/Sys.sysml":          "package Sys;",
				model + "Other.txt":                     "",
				model + ".skyview/history/Hidden.sysml": "package Hidden;",
				"repo-sha/architecture/outside.sysml":   "package Outside;",
			},
			want: []GitIgnoreWarning{
				{Kind: "saved-views", Path: "architecture/model/.Root.views.json", RuleFile: ".gitignore", Count: 2},
				{Kind: "layouts", Path: "architecture/model/.skyview/layouts/Root.layout.json", RuleFile: ".gitignore", Count: 2},
			},
		},
		{
			name: "nested exceptions and ordered rules use their committed directory",
			archive: map[string]string{
				rootRule:                           "/architecture/model/**/.*.views.json\n",
				"repo-sha/architecture/.gitignore": "!model/.Root.views.json\n",
				model + "Root.sysml":               "package Root;",
				model + "system/.gitignore":        "!.*.views.json\n/.B.views.json\n",
				model + "system/A.sysml":           "package A;",
				model + "system/B.sysml":           "package B;",
				model + "system/child/B.sysml":     "package Child;",
			},
			want: []GitIgnoreWarning{
				{Kind: "saved-views", Path: "architecture/model/system/.B.views.json", RuleFile: "architecture/model/system/.gitignore", Count: 1},
			},
		},
		{
			name: "both included sidecar forms and included layouts suppress warnings",
			archive: map[string]string{
				rootRule:                                 "*.views.json\n/architecture/model/.skyview/layouts/\n",
				model + "A.sysml":                        "package A;",
				model + "B.sysml":                        "package B;",
				model + "C.sysml":                        "package C;",
				model + ".A.views.json":                  "{}",
				model + "B.views.json":                   "{}",
				model + ".skyview/layouts/A.layout.json": "{}",
				model + ".skyview/layouts/B.layout.json": "{}",
			},
			want: []GitIgnoreWarning{
				{Kind: "saved-views", Path: "architecture/model/.C.views.json", RuleFile: ".gitignore", Count: 1},
				{Kind: "layouts", Path: "architecture/model/.skyview/layouts/C.layout.json", RuleFile: ".gitignore", Count: 1},
			},
		},
		{
			name: "negation cannot reopen a child inside an excluded parent",
			archive: map[string]string{
				rootRule:          "/architecture/model/.skyview/layouts/\n!/architecture/model/.skyview/layouts/A.layout.json\n",
				model + "A.sysml": "package A;",
			},
			want: []GitIgnoreWarning{
				{Kind: "layouts", Path: "architecture/model/.skyview/layouts/A.layout.json", RuleFile: ".gitignore", Count: 1},
			},
		},
		{
			name: "an exception can reopen the directory itself",
			archive: map[string]string{
				rootRule:          "/architecture/model/.skyview/layouts/\n!/architecture/model/.skyview/layouts/\n",
				model + "A.sysml": "package A;",
			},
		},
		{
			name: "unsupported syntax cannot hide a possible exception",
			archive: map[string]string{
				rootRule:          "*.views.json\n!**/[bad\n",
				model + "A.sysml": "package A;",
			},
		},
		{
			name: "unrelated ignore rules do not warn",
			archive: map[string]string{
				rootRule:                   "*.log\n.skyview/history/\n/generated/*.views.json\n",
				model + "A.sysml":          "package A;",
				model + "other/.gitignore": "*.views.json\n",
			},
		},
		{
			name: "oversize ancestor rules leave the archive usable",
			archive: map[string]string{
				rootRule:          "*.views.json\n#" + strings.Repeat("a", maxGitIgnoreBytes),
				model + "A.sysml": "package A;",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			contents := map[string][]byte{}
			for name, data := range test.archive {
				contents[name] = []byte(data)
			}
			archive, err := Pack(contents)
			if err != nil {
				t.Fatal(err)
			}
			var warnings []GitIgnoreWarning
			_, err = unpack(archive, "architecture/model", func(entries []*zip.File, wrapper, selected string, files map[string][]byte) {
				warnings = snapshotGitIgnoreWarnings(context.Background(), entries, wrapper, selected, files)
			})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(warnings, test.want) {
				t.Errorf("warnings = %+v, want %+v", warnings, test.want)
			}
		})
	}
}

func TestGitIgnorePatterns(t *testing.T) {
	for _, test := range []struct {
		rule    string
		matches []string
		misses  []string
	}{
		{rule: `*.py[cod]`, matches: []string{"test.pyc", "test.pyo"}, misses: []string{"test.pyv", "test.py/"}},
		{rule: `**/.[![:digit:]]*.views.json`, matches: []string{".Other.views.json", "deep/sub/.Other.views.json"}, misses: []string{".0.views.json", "./tail.views.json"}},
		{rule: `**/.?*.views.json`, matches: []string{"nested/.Å.views.json"}, misses: []string{"nested/..views.json"}},
		{rule: `**/.?.views.json`, matches: []string{"nested/.A.views.json"}, misses: []string{"nested/.Å.views.json"}},
		{rule: `\#hash\ space   `, matches: []string{"#hash space"}, misses: []string{"#hash space "}},
		{rule: `absolute/**`, matches: []string{"absolute/file", "absolute/deep/file"}, misses: []string{"absolute", "nested/absolute/file"}},
	} {
		t.Run(test.rule, func(t *testing.T) {
			rule, known := parseGitIgnoreRule(trimGitIgnoreLine(test.rule))
			if !known {
				t.Fatal("rule was not recognized")
			}
			for _, name := range test.matches {
				if !rule.pattern.MatchString(gitIgnoreByteString(name)) {
					t.Errorf("%q did not match", name)
				}
			}
			for _, name := range test.misses {
				if rule.pattern.MatchString(gitIgnoreByteString(name)) {
					t.Errorf("%q unexpectedly matched", name)
				}
			}
		})
	}
}
