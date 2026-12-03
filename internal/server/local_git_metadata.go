package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Git status uses a private metadata directory so it cannot load checkout-owned
// configuration when it checks worktree contents.
func prepareGitStatus(ctx context.Context, git string, metadata *os.Root, snapshot string) ([]string, error) {
	destination, err := os.OpenRoot(snapshot)
	if err != nil {
		return nil, fmt.Errorf("Git status could not open temporary storage")
	}
	defer destination.Close()
	copy := gitMetadataCopy{ctx: ctx, source: metadata, destination: destination, bytesLeft: 32 << 20, filesLeft: 8192}
	if err := copy.file("config", "config.input", true); err != nil {
		return nil, err
	}
	settings, err := gitStatusSettings(ctx, git, snapshot)
	if err != nil {
		return nil, err
	}
	if err := copy.file("HEAD", "HEAD", false); err != nil {
		return nil, err
	}
	if err := destination.Mkdir("refs", 0o700); err != nil {
		return nil, fmt.Errorf("Git status could not prepare temporary storage")
	}
	for _, name := range []string{"index", "packed-refs", "shallow", "info/exclude", "info/attributes"} {
		if err := copy.file(name, name, true); err != nil {
			return nil, err
		}
	}
	for _, tree := range []string{"refs", "reftable"} {
		err := fs.WalkDir(metadata.FS(), tree, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			return copy.file(name, name, false)
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("Git status could not snapshot %s: %w", tree, err)
		}
	}
	sharedIndexes, err := fs.Glob(metadata.FS(), "sharedindex.*")
	if err != nil {
		return nil, err
	}
	for _, name := range sharedIndexes {
		if err := copy.file(name, name, true); err != nil {
			return nil, err
		}
	}
	return settings, nil
}

func gitStatusSettings(ctx context.Context, git, snapshot string) ([]string, error) {
	settings := []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.attributesFile=" + os.DevNull, "-c", "core.excludesFile=" + os.DevNull}
	if _, err := os.Stat(filepath.Join(snapshot, "config.input")); errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	// Use Git's parser on a single bounded copy of the input. The private config
	// contains only the options needed to open the index, object format and refs.
	data, err := boundedGitRead(ctx, git, snapshot, nil, "config", "--no-includes", "--file", "config.input", "--null", "--list")
	if err != nil {
		return nil, fmt.Errorf("Git could not read the checkout settings")
	}
	var config strings.Builder
	escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\t", "\\t", "\b", "\\b")
	for row := range strings.SplitSeq(string(data), "\x00") {
		key, value, hasValue := strings.Cut(row, "\n")
		switch {
		case strings.HasPrefix(key, "filter."), key == "include.path", strings.HasPrefix(key, "includeif."),
			key == "extensions.worktreeconfig":
			return nil, fmt.Errorf("This checkout uses Git filters, included settings or worktree settings. Run git status in its terminal.")
		case strings.ContainsAny(key, "\r\n"):
			continue
		case safeGitStatusSetting(key):
			if !hasValue {
				value = "true"
			}
			section, name, _ := strings.Cut(key, ".")
			if separator := strings.LastIndexByte(name, '.'); separator >= 0 {
				fmt.Fprintf(&config, "[%s \"%s\"]\n", section, escape.Replace(name[:separator]))
				name = name[separator+1:]
			} else {
				fmt.Fprintf(&config, "[%s]\n", section)
			}
			fmt.Fprintf(&config, "\t%s = \"%s\"\n", name, escape.Replace(value))
		}
	}
	if err := os.WriteFile(filepath.Join(snapshot, "config"), []byte(config.String()), 0o600); err != nil {
		return nil, fmt.Errorf("Git status could not write its temporary settings")
	}
	return settings, nil
}

func safeGitStatusSetting(key string) bool {
	switch key {
	case "core.repositoryformatversion", "extensions.objectformat", "extensions.refstorage",
		"core.filemode", "core.ignorecase", "core.symlinks", "core.autocrlf", "core.eol",
		"core.checkstat", "core.trustctime", "core.precomposeunicode":
		return true
	}
	return (strings.HasPrefix(key, "branch.") && (strings.HasSuffix(key, ".remote") || strings.HasSuffix(key, ".merge"))) ||
		(strings.HasPrefix(key, "remote.") && strings.HasSuffix(key, ".fetch"))
}

type gitMetadataCopy struct {
	ctx         context.Context
	source      *os.Root
	destination *os.Root
	bytesLeft   int64
	filesLeft   int
}

func (copy *gitMetadataCopy) file(name, target string, optional bool) error {
	if err := copy.ctx.Err(); err != nil {
		return err
	}
	info, err := copy.source.Lstat(name)
	if optional && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("Git metadata is unavailable or uses an unsupported layout")
	}
	if copy.filesLeft == 0 || info.Size() > copy.bytesLeft {
		return fmt.Errorf("Git metadata exceeds the status read limit")
	}
	input, err := copy.source.Open(name)
	if err != nil {
		return fmt.Errorf("Git metadata changed while reading it")
	}
	defer input.Close()
	opened, err := input.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return fmt.Errorf("Git metadata changed while reading it")
	}
	if err := copy.destination.MkdirAll(path.Dir(target), 0o700); err != nil {
		return fmt.Errorf("Git status could not prepare temporary storage")
	}
	output, err := copy.destination.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("Git status could not prepare temporary storage")
	}
	size, readErr := io.Copy(output, io.LimitReader(input, copy.bytesLeft+1))
	if err := output.Close(); err != nil || readErr != nil {
		return fmt.Errorf("Git status could not copy metadata")
	}
	if size > copy.bytesLeft {
		return fmt.Errorf("Git metadata exceeds the status read limit")
	}
	// Git uses the index timestamp to detect worktree edits within the same tick.
	if name == "index" {
		if err := copy.destination.Chtimes(target, info.ModTime(), info.ModTime()); err != nil {
			return fmt.Errorf("Git status could not preserve the index timestamp")
		}
	}
	copy.filesLeft--
	copy.bytesLeft -= size
	return nil
}
