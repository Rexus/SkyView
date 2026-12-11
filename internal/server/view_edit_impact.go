package server

import (
	"fmt"
	"os"

	"github.com/Rexus/SkyView/internal/views"
)

// visitStoredProjectViews examines saved selections and their current autosaves.
// The caller holds the project lock. Any unreadable sidecar is reported so a
// structured edit can fail before risking a dangling selection.
func (s *Server) visitStoredProjectViews(activeFile string, visit func(string, string, views.View)) []string {
	files := []FileInfo{{Name: activeFile}}
	if s.recursive {
		var err error
		files, err = s.listFiles()
		if err != nil {
			return []string{"Could not check which project files have saved views."}
		}
	}
	var problems []string
	for _, file := range files {
		name := file.Name
		saved, err := s.readViews(name)
		if err != nil && !os.IsNotExist(err) {
			problems = append(problems, fmt.Sprintf("Could not check the saved views in %s.", name))
			continue
		}
		check := func(content []byte, label string) {
			config, err := views.Parse(content)
			if err != nil {
				problems = append(problems, fmt.Sprintf("Resolve the unreadable %s for %s first.", label, name))
				return
			}
			for _, view := range config.Views {
				visit(name, label, view)
			}
		}
		base := ""
		if saved != nil {
			check(saved, "saved view")
			base = revisionOf(string(saved))
		}
		path, err := s.viewDraftPath(name)
		if err != nil {
			problems = append(problems, fmt.Sprintf("Could not check the layout draft for %s.", name))
			continue
		}
		draft, _, err := s.readViewDraft(path, base)
		if err != nil {
			problems = append(problems, fmt.Sprintf("Could not check the layout draft for %s.", name))
			continue
		}
		if draft != nil {
			check(draft.Config, "layout draft")
		}
	}
	return problems
}
