package projects

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const FolderApprovalLimit = 128
const folderApprovalDirectory = ".skyview/local-folder-approvals"
const maxFolderApprovalRecord = 8 << 10

type FolderApproval struct {
	Name      string `json:"name"`
	Directory string `json:"directory"`
}

// ExpandHomePath expands the current operating system user's home directory.
func ExpandHomePath(name string) (string, error) {
	if name != "~" && !strings.HasPrefix(name, "~/") && !strings.HasPrefix(name, `~\`) {
		return name, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || name == "~" {
		return home, err
	}
	return filepath.Join(home, filepath.FromSlash(name[2:])), nil
}

// AuthorizeLocalFolder is a local command operation. HTTP handlers only read
// these records. Each record is published once and cannot replace another grant.
func AuthorizeLocalFolder(workspace, name, directory string) (FolderApproval, error) {
	if !NativeFolderApprovals || !validFolderApprovalName(name) || workspace == "" || directory == "" {
		return FolderApproval{}, fmt.Errorf("local folder authorization requires a native build, an existing workspace, a lowercase ID and a directory")
	}
	directory, err := ExpandHomePath(directory)
	if err != nil {
		return FolderApproval{}, err
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return FolderApproval{}, err
	}
	approval := FolderApproval{Name: name, Directory: directory}
	folder, err := OpenApprovedLocalFolder(workspace, approval)
	if err != nil {
		return FolderApproval{}, err
	}
	approval.Directory = folder.Path
	folder.Root.Close()
	state, err := approvalWorkspace(workspace, true)
	if err != nil {
		return FolderApproval{}, err
	}
	defer state.Close()

	record := name + ".json"
	store := Directory{Path: state.Name(), Root: state, Child: "."}
	if data, err := store.ReadFile(record, maxFolderApprovalRecord); err == nil {
		var existing FolderApproval
		if json.Unmarshal(data, &existing) == nil && existing == approval {
			return approval, nil
		}
		return FolderApproval{}, fmt.Errorf("an approval with this name already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return FolderApproval{}, err
	}
	records, err := readFolderApprovals(state)
	if err != nil {
		return FolderApproval{}, err
	}
	if len(records) >= FolderApprovalLimit {
		return FolderApproval{}, fmt.Errorf("the local folder approval limit was reached")
	}
	data, err := json.Marshal(approval)
	if err != nil || len(data) > maxFolderApprovalRecord {
		return FolderApproval{}, fmt.Errorf("the local folder approval is too large")
	}
	// Write through the rooted file helper, then publish with an exclusive link
	// so concurrent commands cannot replace a different approval.
	temporary := ".approval-" + rand.Text()
	defer state.Remove(temporary)
	if err := store.WriteFile(temporary, data, 0o600, 0o700); err != nil {
		return FolderApproval{}, err
	}
	if err := state.Link(temporary, record); err != nil {
		return FolderApproval{}, fmt.Errorf("publish a new private folder approval: %w", err)
	}
	return approval, nil
}

func ReadLocalFolderApprovals(workspace string) ([]FolderApproval, error) {
	if !NativeFolderApprovals {
		return nil, fmt.Errorf("local folder authorization is disabled in this build")
	}
	state, err := approvalWorkspace(workspace, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer state.Close()
	return readFolderApprovals(state)
}

func readFolderApprovals(state *os.Root) ([]FolderApproval, error) {
	dir, err := state.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	const readLimit = FolderApprovalLimit + 32
	entries, err := dir.ReadDir(readLimit)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) == readLimit {
		return nil, fmt.Errorf("oversized local folder approval registry")
	}
	store := Directory{Path: state.Name(), Root: state, Child: "."}
	var approvals []FolderApproval
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		if !validFolderApprovalName(name) || len(approvals) == FolderApprovalLimit {
			return nil, fmt.Errorf("invalid or oversized local folder approval registry")
		}
		data, err := store.ReadFile(entry.Name(), maxFolderApprovalRecord)
		var approval FolderApproval
		if err != nil || json.Unmarshal(data, &approval) != nil || approval.Name != name {
			return nil, fmt.Errorf("invalid local folder approval %q", name)
		}
		approvals = append(approvals, approval)
	}
	return approvals, nil
}

func approvalWorkspace(workspace string, create bool) (*os.Root, error) {
	path, err := realFolderPath(workspace)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		if err := root.MkdirAll(folderApprovalDirectory, 0o700); err != nil {
			return nil, err
		}
	}
	state, err := (Directory{Path: path, Root: root, Child: folderApprovalDirectory}).Open()
	if err != nil {
		return nil, err
	}
	info, err := state.Stat(".")
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		state.Close()
		return nil, fmt.Errorf("local folder approvals require a private registry directory")
	}
	return state, nil
}

func validFolderApprovalName(name string) bool {
	return name == strings.ToLower(name) && ValidID(name) && Relative(name+".json")
}

// OpenApprovedLocalFolder rechecks the approved path before keeping a rooted
// handle. The workspace and its containing directories cannot be authorized.
func OpenApprovedLocalFolder(workspace string, approval FolderApproval) (Directory, error) {
	workspace, err := realFolderPath(workspace)
	if err != nil {
		return Directory{}, err
	}
	if !filepath.IsAbs(approval.Directory) {
		return Directory{}, fmt.Errorf("approved folders require an absolute path")
	}
	directory, err := realFolderPath(approval.Directory)
	if err != nil {
		return Directory{}, err
	}
	if withinFolder(workspace, directory) || withinFolder(directory, workspace) {
		return Directory{}, fmt.Errorf("the project folder must be separate from the SkyView workspace")
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return Directory{}, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return Directory{}, err
	}
	stat, err := root.Stat(".")
	_, current := realFolderPath(directory)
	if err != nil || current != nil || !info.IsDir() || !os.SameFile(info, stat) {
		root.Close()
		return Directory{}, fmt.Errorf("the approved folder changed while opening it")
	}
	return Directory{Path: directory, Root: root, Child: "."}, nil
}

func realFolderPath(directory string) (string, error) {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	current, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	same := current == absolute || runtime.GOOS == "windows" && strings.EqualFold(current, absolute)
	if !same {
		return "", fmt.Errorf("symbolic links are not supported in a local folder approval path")
	}
	return current, nil
}

func withinFolder(root, directory string) bool {
	relative, err := filepath.Rel(root, directory)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
