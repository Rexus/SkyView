package server

import (
	"fmt"
	"os"

	"github.com/Rexus/SkyView/internal/projects"
)

// EnableLocalFolderApprovals runs before serving a native standalone listener.
func (s *Server) EnableLocalFolderApprovals() error {
	if !projects.NativeFolderApprovals {
		return fmt.Errorf("local folder approvals are disabled in this container build")
	}
	if s.localStateRoot == nil {
		root, err := os.OpenRoot(s.workspace)
		if err != nil {
			return err
		}
		s.localStateRoot = root
	}
	s.localApprovals = true
	_, err := s.refreshLocalFolderApprovals()
	return err
}

// Only the approved root listing refreshes grants after startup. HTTP requests
// cannot create or change an approval. The caller holds catalogMu once serving.
func (s *Server) refreshLocalFolderApprovals() ([]string, error) {
	var warnings []string
	if !s.localApprovals {
		return warnings, nil
	}
	approvals, err := projects.ReadLocalFolderApprovals(s.workspace)
	if err != nil {
		return nil, err
	}
	if s.localRoots == nil {
		s.localRoots = make(map[string]projects.Directory)
	}
	added := false
	for _, approval := range approvals {
		if existing, exists := s.localRoots[approval.Name]; exists {
			if localFolderID(existing.Path) != localFolderID(approval.Directory) {
				warnings = append(warnings, fmt.Sprintf("Approval %q conflicts with an existing location. Use a different approval name.", approval.Name))
			}
			continue
		}
		if len(s.localRoots) == maxLocalFolders {
			warnings = append(warnings, "The local folder location limit was reached.")
			break
		}
		folder, err := projects.OpenApprovedLocalFolder(s.workspace, approval)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Approved location %q is unavailable or cannot be opened.", approval.Name))
			continue
		}
		s.localRoots[approval.Name] = folder
		added = true
	}
	if added {
		s.restoreLocalFolderRegistrations()
		s.wakeSourceIndex()
	}
	return warnings, nil
}
