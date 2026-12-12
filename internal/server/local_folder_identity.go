package server

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

func localFolderID(directory string) string {
	if runtime.GOOS == "windows" {
		directory = strings.ToLower(directory)
	}
	digest := sha256.Sum256([]byte(directory))
	return fmt.Sprintf("local-folder-%x", digest[:12])
}

func openedFolderIdentity(folder projects.Directory) (os.FileInfo, error) {
	dir, err := folder.Open()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.Stat(".")
}

// Match the selected model directory rather than the Git common directory or
// branch. Distinct worktrees, clones and model roots stay distinct.
func (s *Server) existingLocalFolder(folder projects.Directory, identity os.FileInfo) (localProject, bool) {
	ids := slices.Sorted(maps.Keys(s.localProjects))
	for _, id := range ids {
		project := s.localProjects[id]
		if project.root == folder.Path {
			return project, true
		}
	}
	for _, id := range ids {
		project := s.localProjects[id]
		directory := projects.Directory{Path: project.root}
		if project.folder != nil {
			directory = *project.folder
		}
		if sameLocalFolder(directory, identity) {
			return project, true
		}
	}
	return localProject{}, false
}

func (s *Server) previousLocalFolder(folder projects.Directory, identity os.FileInfo) (string, localFolderRecord, projects.Directory) {
	id := localFolderID(folder.Path)
	if previous, exists := s.localRecords[id]; exists {
		return id, previous, folder
	}
	for _, previousID := range slices.Sorted(maps.Keys(s.localRecords)) {
		previous := s.localRecords[previousID]
		if !previous.Removed {
			continue
		}
		savedFolder, err := s.selectedFolder(previous.Root, previous.Path)
		if err == nil && localFolderID(savedFolder.Path) == previousID && sameLocalFolder(savedFolder, identity) {
			return previousID, previous, savedFolder
		}
	}
	return id, localFolderRecord{}, folder
}

func sameLocalFolder(folder projects.Directory, identity os.FileInfo) bool {
	current, err := openedFolderIdentity(folder)
	return err == nil && os.SameFile(identity, current)
}
