package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var (
	gitRemoteName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	gitRemoteHost = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)
	gitRemoteUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	gitRemotePath = regexp.MustCompile(`^[A-Za-z0-9_~./-]+$`)
	scpGitRemote  = regexp.MustCompile(`^(?:([A-Za-z0-9_][A-Za-z0-9_.-]{0,63})@)?([A-Za-z0-9][A-Za-z0-9.-]{0,252}):(/[A-Za-z0-9_~./-]+|[A-Za-z0-9_~.][A-Za-z0-9_~./-]*)$`)
)

type gitRemote struct {
	url     string
	display string
}

func parseGitRemote(raw string) (gitRemote, error) {
	invalid := fmt.Errorf("enter an HTTPS or SSH repository URL without embedded credentials")
	if raw == "" || len(raw) > 1024 || strings.ContainsAny(raw, "%\\ \t\r\n\x00") {
		return gitRemote{}, invalid
	}
	if !strings.Contains(raw, "://") {
		parts := scpGitRemote.FindStringSubmatch(raw)
		if parts == nil || !safeGitRemotePath(strings.TrimPrefix(parts[3], "/")) || !strings.Contains(parts[2], ".") && parts[1] == "" {
			return gitRemote{}, invalid
		}
		return gitRemote{raw, "ssh://" + parts[2] + "/" + strings.TrimPrefix(parts[3], "/")}, nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "ssh" || parsed.Host == "" ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Opaque != "" ||
		!safeGitRemotePath(strings.TrimPrefix(parsed.Path, "/")) ||
		(!gitRemoteHost.MatchString(parsed.Hostname()) && net.ParseIP(parsed.Hostname()) == nil) {
		return gitRemote{}, invalid
	}
	if parsed.User != nil {
		_, hasPassword := parsed.User.Password()
		if hasPassword || parsed.Scheme != "ssh" || !gitRemoteUser.MatchString(parsed.User.Username()) {
			return gitRemote{}, invalid
		}
	}
	parsed.User = nil
	return gitRemote{raw, parsed.String()}, nil
}

func safeGitRemotePath(name string) bool {
	if !gitRemotePath.MatchString(name) || strings.HasPrefix(name, "-") {
		return false
	}
	for segment := range strings.SplitSeq(name, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

type checkoutGitConfig struct {
	remotes  map[string]gitRemote
	upstream map[string]string
	target   map[string]string
	blocked  bool
	hash     [sha256.Size]byte
}

func namedGitSetting(key, section, field string) (string, bool) {
	middle, ok := strings.CutPrefix(key, section+".")
	if !ok {
		return "", false
	}
	name, ok := strings.CutSuffix(middle, "."+field)
	return name, ok && name != ""
}

func readCheckoutGitConfig(ctx context.Context, git string, checkout *gitCheckout) (checkoutGitConfig, error) {
	settings := checkoutGitConfig{remotes: map[string]gitRemote{}, upstream: map[string]string{}, target: map[string]string{}}
	raw, err := checkout.common.ReadFile("config", 128<<10)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, fmt.Errorf("Git configuration could not be opened safely")
	}
	settings.hash = sha256.Sum256(raw)
	// Read one bounded, private copy. Includes and other checkout settings
	// cannot execute or read paths as part of this probe.
	scratch, err := os.MkdirTemp("", "skyview-git-config-")
	if err != nil {
		return settings, err
	}
	defer os.RemoveAll(scratch)
	if err := os.WriteFile(scratch+string(os.PathSeparator)+"git-config", raw, 0o600); err != nil {
		return settings, err
	}
	cmd := exec.CommandContext(ctx, git, "config", "--no-includes", "--file", "git-config", "--null", "--list")
	data, err := boundedGitRead(cmd, scratch, nil)
	if err != nil {
		return settings, fmt.Errorf("Git could not read the checkout settings")
	}
	for row := range strings.SplitSeq(string(data), "\x00") {
		if row == "" {
			continue
		}
		key, value, _ := strings.Cut(row, "\n")
		switch {
		case isGitRemoteSetting(key, "url"):
			name, _ := namedGitSetting(key, "remote", "url")
			remote, _ := parseGitRemote(value)
			if _, duplicate := settings.remotes[name]; duplicate {
				settings.blocked = true
			}
			settings.remotes[name] = remote
		case isGitRemoteSetting(key, "fetch"):
			name, _ := namedGitSetting(key, "remote", "fetch")
			settings.blocked = settings.blocked || !safeGitFetchSpec(value, name)
		case isGitBranchSetting(key, "remote"):
			branch, _ := namedGitSetting(key, "branch", "remote")
			settings.upstream[branch] = value
		case isGitBranchSetting(key, "merge"):
			branch, _ := namedGitSetting(key, "branch", "merge")
			settings.target[branch] = value
		default:
			settings.blocked = settings.blocked || !inertGitSetting(key, value)
		}
	}
	return settings, nil
}

func isGitRemoteSetting(key, field string) bool {
	name, ok := namedGitSetting(key, "remote", field)
	return ok && gitRemoteName.MatchString(name)
}

func isGitBranchSetting(key, field string) bool {
	name, ok := namedGitSetting(key, "branch", field)
	return ok && validGitBranch(name)
}

func safeGitFetchSpec(value, remote string) bool {
	source, destination, ok := strings.Cut(strings.TrimPrefix(value, "+"), ":")
	branch, heads := strings.CutPrefix(source, "refs/heads/")
	return ok && heads && (branch == "*" || validGitBranch(branch)) && destination == "refs/remotes/"+remote+"/"+branch
}

func inertGitSetting(key, value string) bool {
	// Fail closed for filters, protocol/URL rewrites, includes, helpers and
	// anything that can authorize commands or non-rooted file access.
	switch key {
	case "core.bare":
		return value == "false"
	case "core.repositoryformatversion", "extensions.objectformat", "extensions.refstorage",
		"core.filemode", "core.ignorecase", "core.symlinks", "core.autocrlf", "core.eol",
		"core.checkstat", "core.trustctime", "core.precomposeunicode", "core.logallrefupdates",
		"core.hookspath", "core.fsmonitor", "core.protecthfs", "core.protectntfs",
		"user.name", "user.email", "user.signingkey", "user.useconfigonly",
		"commit.gpgsign", "gpg.format", "pull.ff", "pull.rebase", "push.default",
		"init.defaultbranch", "merge.conflictstyle", "fetch.prune", "gc.auto",
		"index.version", "index.threads":
		return true
	}
	return isGitBranchSetting(key, "vscode-merge-base") || isGitBranchSetting(key, "rebase") ||
		isGitBranchSetting(key, "description") || isGitRemoteSetting(key, "tagopt")
}

func (checkout *gitCheckout) mutableMetadata() bool {
	for _, directory := range []struct {
		common bool
		name   string
	}{{true, "objects/info"}, {true, "refs"}, {true, "logs"}, {true, "reftable"}, {false, "refs"}, {false, "logs"}} {
		metadata := checkout.metadata
		if directory.common {
			metadata = checkout.common
		}
		if !gitMetadataTreeSafe(metadata, directory.name) {
			return false
		}
	}
	for _, name := range []string{"config.worktree", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge", "sequencer", "BISECT_LOG"} {
		if _, err := checkout.metadata.Stat(name); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	for _, name := range []string{"alternates", "http-alternates"} {
		if _, err := checkout.common.Stat("objects/info/" + name); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	return true
}

func gitMetadataTreeSafe(metadata interface {
	OpenDirectory(string) (*os.Root, error)
}, name string) bool {
	root, err := metadata.OpenDirectory(name)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	defer root.Close()
	files := 0
	err = fs.WalkDir(root.FS(), ".", func(_ string, entry fs.DirEntry, err error) error {
		files++
		if err != nil || files > 16384 || !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported Git metadata")
		}
		return nil
	})
	return err == nil
}
