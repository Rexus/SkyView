package server

import (
	"errors"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

type gitOperationKind uint8

const (
	gitReadGlobalConfig gitOperationKind = iota + 1
	gitReadConfigInput
	gitCommit
	gitStageModels
	gitMerge
	gitCheckoutLocal
	gitCheckoutRemote
	gitInspectTree
	gitFetch
	gitPush
	gitClone
)

type gitOperation struct {
	kind       gitOperationKind
	branch     string
	ref        string
	remote     string
	repository string
	modelRoot  string
	publish    bool
}

func (operation gitOperation) usesNetwork() bool {
	return operation.kind == gitFetch || operation.kind == gitPush || operation.kind == gitClone
}

// Request and repository data can fill only the validated operand positions of these operations.
func (operation gitOperation) arguments() ([]string, error) {
	invalid := errors.New("invalid Git operation or operand")
	switch operation.kind {
	case gitReadGlobalConfig:
		return []string{"config", "--global", "--includes", "--null", "--list"}, nil
	case gitReadConfigInput:
		return []string{"config", "--no-includes", "--file", "-", "--null", "--list"}, nil
	case gitCommit:
		return []string{"commit", "--file=-"}, nil
	case gitStageModels:
		return []string{"--literal-pathspecs", "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"}, nil
	case gitMerge:
		if !validGitRemoteRef(operation.ref) {
			return nil, invalid
		}
		return []string{"merge", "--ff-only", "--no-edit", "--no-overwrite-ignore", "--no-rerere-autoupdate", operation.ref}, nil
	case gitCheckoutLocal:
		if !validGitBranch(operation.branch) {
			return nil, invalid
		}
		return []string{"checkout", "--no-overwrite-ignore", "--no-guess", operation.branch, "--"}, nil
	case gitCheckoutRemote:
		if !validGitBranch(operation.branch) || !validGitRemoteRef(operation.ref) {
			return nil, invalid
		}
		return []string{"checkout", "--no-overwrite-ignore", "--track", "-b", operation.branch, operation.ref}, nil
	case gitInspectTree:
		branch, head := strings.CutPrefix(operation.ref, "refs/heads/")
		validRef := head && validGitBranch(branch) || validGitRemoteRef(operation.ref)
		if !validRef || !projects.Relative(operation.modelRoot) {
			return nil, invalid
		}
		return []string{"cat-file", "-t", operation.ref + ":" + operation.modelRoot}, nil
	case gitFetch:
		if !gitRemoteName.MatchString(operation.remote) || operation.branch != "*" && !validGitBranch(operation.branch) {
			return nil, invalid
		}
		refspec := "+refs/heads/" + operation.branch + ":refs/remotes/" + operation.remote + "/" + operation.branch
		return []string{"fetch", "--no-recurse-submodules", "--no-tags", "--no-write-fetch-head", "--refmap=", "--", operation.remote, refspec}, nil
	case gitPush:
		target, ok := strings.CutPrefix(operation.ref, "refs/heads/")
		if !gitRemoteName.MatchString(operation.remote) || !validGitBranch(operation.branch) || !ok || !validGitBranch(target) {
			return nil, invalid
		}
		args := []string{"push", "--no-verify", "--no-follow-tags", "--recurse-submodules=no"}
		if operation.publish {
			args = append(args, "--set-upstream")
		}
		return append(args, "--", operation.remote, "refs/heads/"+operation.branch+":"+operation.ref), nil
	case gitClone:
		remote, err := parseGitRemote(operation.repository)
		if err != nil {
			return nil, err
		}
		args := []string{"clone", "--no-recurse-submodules", "--no-tags", "--no-local", "--template=", "--origin=origin"}
		if operation.branch != "" {
			if !validGitBranch(operation.branch) {
				return nil, invalid
			}
			args = append(args, "--branch", operation.branch)
		}
		return append(args, "--", remote.url, cloneCheckout), nil
	default:
		return nil, invalid
	}
}

func validGitRemoteRef(ref string) bool {
	name, ok := strings.CutPrefix(ref, "refs/remotes/")
	remote, branch, separator := strings.Cut(name, "/")
	return ok && separator && gitRemoteName.MatchString(remote) && validGitBranch(branch)
}
