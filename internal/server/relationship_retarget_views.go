package server

import (
	"errors"
	"fmt"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func (s *Server) relationshipRetargetViewBlocker(name string, before, after *sysml.Model, id string) error {
	relation := before.Element(id)
	if relation == nil || after.Element(id) == nil {
		return errors.New("the edited relationship could not be matched to the saved model")
	}
	var blocked error
	unreadable := s.visitStoredProjectViews(name, func(file, label string, view views.View) {
		if blocked != nil {
			return
		}
		for _, edge := range view.Edges {
			existing, err := before.Select(edge.Element)
			if err != nil || existing.ID != id {
				continue
			}
			if err := view.Validate(after); err != nil {
				blocked = fmt.Errorf("Omit the connector from %s %q in %s and save the view before changing its endpoints.", label, view.Title, file)
			}
			return
		}
	})
	if blocked != nil {
		return blocked
	}
	if len(unreadable) > 0 {
		return errors.New(unreadable[0])
	}
	return nil
}
