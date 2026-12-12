package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func gitAvailable() bool {
	_, err := findGitExecutable()
	return err == nil
}

func findGitExecutable() (string, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	return git, checkGitExecutable(git)
}

func checkGitExecutable(git string) error {
	if !filepath.IsAbs(git) {
		return fmt.Errorf("Git must be installed in an absolute directory on the server PATH")
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(git), ".exe") {
		return fmt.Errorf("Git must be a native executable on the server PATH")
	}
	return nil
}

func validGitBranch(branch string) bool {
	if branch == "" || len(branch) > 250 || strings.HasPrefix(branch, "-") || branch == "HEAD" || branch == "@" || branch == "(detached)" ||
		strings.ContainsAny(branch, "~^:?*[\\") || strings.Contains(branch, "..") || strings.Contains(branch, "@{") ||
		strings.HasSuffix(branch, ".") || strings.ContainsFunc(branch, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	for segment := range strings.SplitSeq(branch, "/") {
		if segment == "" || strings.HasPrefix(segment, ".") || strings.HasSuffix(segment, ".lock") {
			return false
		}
	}
	return true
}

type gitCommand struct {
	directory string
	checkout  *gitCheckout
	stdin     string
	config    [sha256.Size]byte
}

func gitOperatorEnv() []string {
	env := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		switch {
		case strings.HasPrefix(key, "GIT_"), strings.HasPrefix(key, "SSH_ASKPASS"),
			strings.HasPrefix(key, "GCM_TRACE"), key == "GCM_INTERACTIVE", key == "LC_ALL":
		default:
			env = append(env, entry)
		}
	}
	return append(env, "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_MERGE_AUTOEDIT=no",
		"GCM_INTERACTIVE=Never", "SSH_ASKPASS_REQUIRE=never")
}

func (runner gitCommand) run(ctx context.Context, operation gitOperation) ([]byte, string, error) {
	settings := []string{
		"core.hooksPath=" + os.DevNull, "core.fsmonitor=false", "core.attributesFile=" + os.DevNull,
		"core.excludesFile=" + os.DevNull, "core.protectHFS=true", "core.protectNTFS=true",
		"core.sshCommand=", "submodule.recurse=false", "fetch.recurseSubmodules=false",
		"fetch.writeCommitGraph=false", "fetch.prune=false", "gc.auto=0",
		"maintenance.auto=false", "merge.autostash=false", "user.useConfigOnly=true",
		"credential.helper=", "credential.useHttpPath=true", "http.sslVerify=true", "http.followRedirects=false",
		"http.lowSpeedLimit=1", "http.lowSpeedTime=30",
	}
	if operation.kind == gitCommit && runner.checkout != nil {
		raw, err := runner.checkout.common.ReadFile("config", 128<<10)
		if err != nil || sha256.Sum256(raw) != runner.config {
			return nil, "", fmt.Errorf("Git configuration changed. Refresh Git status before retrying.")
		}
		personal, err := runner.personalConfig(ctx, raw)
		if err != nil {
			return nil, "", err
		}
		settings = append(settings, personal...)
	}
	env := append(gitOperatorEnv(), "GIT_CONFIG_GLOBAL="+os.DevNull)
	allowed := ""
	if operation.usesNetwork() {
		allowed = "https:ssh"
		helper := os.Getenv("SKYVIEW_GIT_CREDENTIAL_HELPER")
		switch helper {
		case "":
		case "manager", "manager-core", "libsecret", "osxkeychain", "wincred", "cache":
			settings = append(settings, "credential.helper="+helper)
		default:
			return nil, "", fmt.Errorf("unsupported SKYVIEW_GIT_CREDENTIAL_HELPER setting")
		}
		if caFile := os.Getenv("SKYVIEW_GIT_CA_FILE"); caFile != "" {
			if !filepath.IsAbs(caFile) {
				return nil, "", fmt.Errorf("SKYVIEW_GIT_CA_FILE must be an absolute path")
			}
			settings = append(settings, "http.sslCAInfo="+caFile)
		}
		ssh := "ssh -F " + shellGitQuote(os.DevNull) + " -oBatchMode=yes -oStrictHostKeyChecking=yes -oClearAllForwardings=yes -oPermitLocalCommand=no" +
			" -oConnectTimeout=10 -oServerAliveInterval=20 -oServerAliveCountMax=2"
		if knownHosts := os.Getenv("SKYVIEW_GIT_SSH_KNOWN_HOSTS"); knownHosts != "" {
			if !filepath.IsAbs(knownHosts) {
				return nil, "", fmt.Errorf("SKYVIEW_GIT_SSH_KNOWN_HOSTS must be an absolute path")
			}
			ssh += " " + shellGitQuote("-oUserKnownHostsFile="+knownHosts)
		}
		env = append(env, "GIT_SSH_COMMAND="+ssh, "GIT_SSH_VARIANT=ssh")
	}
	env = append(env, "GIT_ALLOW_PROTOCOL="+allowed, "GIT_CONFIG_COUNT="+strconv.Itoa(len(settings)))
	for i, setting := range settings {
		key, value, _ := strings.Cut(setting, "=")
		index := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+index+"="+key, "GIT_CONFIG_VALUE_"+index+"="+value)
	}
	if checkout := runner.checkout; checkout != nil {
		// Git owns the live worktree and lock files. Recheck the inspected config just before launch.
		raw, err := checkout.common.ReadFile("config", 128<<10)
		if err != nil || sha256.Sum256(raw) != runner.config {
			return nil, "", fmt.Errorf("Git configuration changed. Refresh Git status before retrying.")
		}
		env = append(env, "GIT_DIR="+checkout.metadata.Path, "GIT_COMMON_DIR="+checkout.common.Path, "GIT_WORK_TREE="+checkout.tree.Path)
	}
	return executeGit(ctx, runner.directory, env, runner.stdin, operation)
}

func shellGitQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func (runner gitCommand) personalConfig(ctx context.Context, localConfig []byte) ([]string, error) {
	// Copy only identity and signing from explicitly trusted user settings.
	// Checkout-level identities and signing preferences take precedence.
	env := gitOperatorEnv()
	env = append(env, "GIT_DIR="+runner.checkout.metadata.Path)
	data, _, err := executeGit(ctx, runner.directory, env, "", gitOperation{kind: gitReadGlobalConfig})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Git config may exit 128 when the user has no global configuration.
		// Keep local-only identity supported without silently overriding signing.
		return nil, checkGitGlobalConfigError(err, data)
	}
	settings := map[string]string{}
	for row := range strings.SplitSeq(string(data), "\x00") {
		key, value, _ := strings.Cut(row, "\n")
		switch key {
		case "user.name", "user.email", "user.signingkey", "commit.gpgsign", "gpg.format",
			"gpg.program", "gpg.openpgp.program", "gpg.x509.program", "gpg.ssh.program":
			settings[key] = value
		}
	}
	localData, _, err := executeGit(ctx, runner.directory, env, string(localConfig), gitOperation{kind: gitReadConfigInput})
	if err != nil {
		return nil, fmt.Errorf("Git could not read local identity and signing settings")
	}
	for row := range strings.SplitSeq(string(localData), "\x00") {
		key, _, _ := strings.Cut(row, "\n")
		delete(settings, key)
	}
	result := make([]string, 0, len(settings))
	for key, value := range settings {
		result = append(result, key+"="+value)
	}
	return result, nil
}

func checkGitGlobalConfigError(err error, data []byte) error {
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 128 && len(data) == 0 {
		home, homeErr := os.UserHomeDir()
		if homeErr == nil && gitGlobalConfigMissing(home, os.Getenv("XDG_CONFIG_HOME")) {
			return nil
		}
	}
	return fmt.Errorf("Git could not read the user's identity and signing settings")
}

func gitGlobalConfigMissing(home, configHome string) bool {
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	return filepath.IsAbs(home) && filepath.IsAbs(configHome) &&
		gitConfigMissing(home, ".gitconfig") && gitConfigMissing(configHome, filepath.Join("git", "config"))
}

func gitConfigMissing(directory, name string) bool {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	defer root.Close()
	// An existing symlink can select the user's signing settings even when its target is unavailable.
	_, err = root.Lstat(name)
	return errors.Is(err, os.ErrNotExist)
}

func executeGit(ctx context.Context, directory string, env []string, input string, operation gitOperation) ([]byte, string, error) {
	args, err := operation.arguments()
	if err != nil {
		return nil, "", err
	}
	cmd := exec.CommandContext(ctx, "git")
	if cmd.Err != nil {
		return nil, "", cmd.Err
	}
	if err := checkGitExecutable(cmd.Path); err != nil {
		return nil, "", err
	}
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = directory, env, 2*time.Second
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	output, diagnostics := gitOutput{remaining: 1 << 20}, gitOutput{remaining: 32 << 10}
	cmd.Stdout, cmd.Stderr = &output, &diagnostics
	err = cmd.Run()
	if output.truncated && err == nil {
		err = fmt.Errorf("Git returned too much output")
	}
	return output.Bytes(), diagnostics.String(), err
}

type gitOutput struct {
	bytes.Buffer
	remaining int
	truncated bool
}

func (output *gitOutput) Write(data []byte) (int, error) {
	count := len(data)
	if count > output.remaining {
		data = data[:output.remaining]
		output.truncated = true
	}
	written, err := output.Buffer.Write(data)
	output.remaining -= written
	return count, err
}
