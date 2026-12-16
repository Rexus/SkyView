package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestLocalGitStatusRoutePublishesDetachedResult(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses a controlled Linux Git wrapper")
	}
	git, err := findGitExecutable()
	if err != nil {
		t.Skip("git is not installed")
	}
	root, gate := t.TempDir(), t.TempDir()
	init := exec.CommandContext(t.Context(), git, "init", "-b", "design")
	init.Dir = root
	if data, err := init.CombinedOutput(); err != nil {
		t.Fatalf("initialize checkout: %v: %s", err, data)
	}
	const wrapper = `#!/bin/sh
case " $* " in
  *" status --porcelain=v2 "*)
    printf 'started\n' >> "$SKYVIEW_TEST_GIT_GATE/scans"
    while [ ! -f "$SKYVIEW_TEST_GIT_GATE/release" ]; do sleep 0.02; done
    ;;
esac
exec "$SKYVIEW_TEST_GIT_BINARY" "$@"
`
	if err := os.WriteFile(filepath.Join(gate, "git"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", gate+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SKYVIEW_TEST_GIT_GATE", gate)
	t.Setenv("SKYVIEW_TEST_GIT_BINARY", git)
	app := New(t.TempDir())
	if err := app.ConfigureProject("cart", root); err != nil {
		t.Fatal(err)
	}
	project, _, err := app.project("local-cart")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(project.gitStatus.retire)
	const endpoint = "http://localhost/api/projects/local-cart/git-status"
	handler := app.Handler()
	for _, query := range []string{"", "?refresh=1"} {
		response := projectCall(t, handler, "GET", endpoint+query, nil, 202)
		var pending gitProjectState
		if err := json.Unmarshal(response.Body.Bytes(), &pending); err != nil || !pending.Pending || pending.Status != nil ||
			pending.Source != "local" || pending.Writable || response.Header().Get("Retry-After") != "1" {
			t.Fatalf("unexpected pending Git status: %s, %v", response.Body, err)
		}
	}
	project.gitStatus.mu.Lock()
	job := project.gitStatus.job
	project.gitStatus.mu.Unlock()
	if job == nil {
		t.Fatal("pending response lost its checkout scan")
	}
	if err := os.WriteFile(filepath.Join(gate, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-job.done:
	case <-time.After(15 * time.Second):
		t.Fatal("released Git scan did not finish")
	}
	response := projectCall(t, handler, "GET", endpoint, nil, 200)
	var result gitProjectState
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Pending || result.Status == nil || result.Status.Branch != "design" {
		t.Fatalf("polling did not return the checkout status: %s, %v", response.Body, err)
	}
	scans, err := os.ReadFile(filepath.Join(gate, "scans"))
	if err != nil || string(scans) != "started\n" {
		t.Fatalf("initial request and polls did not share one scan: %q, %v", scans, err)
	}
}

func testGitStatusCheckout(t *testing.T) *gitCheckout {
	t.Helper()
	root := t.TempDir()
	metadata := filepath.Join(root, ".git")
	if err := os.Mkdir(metadata, 0o700); err != nil {
		t.Fatal(err)
	}
	directory := projects.Directory{Path: metadata}
	return &gitCheckout{tree: projects.Directory{Path: root}, metadata: directory, common: directory, modelRoot: "."}
}

func testGitStatusTarget(t *testing.T, checkout *gitCheckout) gitStatusTarget {
	t.Helper()
	target, err := identifyGitStatusTarget(checkout)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func TestGitStatusReadContinuesAfterCallerLeaves(t *testing.T) {
	target := testGitStatusTarget(t, testGitStatusCheckout(t))
	synctest.Test(t, func(t *testing.T) {
		var reader gitStatusReader
		defer reader.retire()
		started := make(chan struct{})
		release := make(chan struct{})
		state := gitProjectState{Status: &localGitStatus{Branch: "design"}}
		job, err := reader.start(t.Context(), target, false, gitStatusRunTimeout, func(ctx context.Context) (gitProjectState, error) {
			close(started)
			select {
			case <-release:
				return state, nil
			case <-ctx.Done():
				return gitProjectState{}, ctx.Err()
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		<-started
		caller, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := reader.wait(caller, job, gitStatusResponseWait); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled caller returned %v", err)
		}
		if _, err := reader.wait(t.Context(), job, gitStatusResponseWait); !errors.Is(err, errGitStatusPending) {
			t.Fatalf("slow caller returned %v", err)
		}
		unexpectedScan := func(context.Context) (gitProjectState, error) {
			t.Error("duplicate scan started for the same checkout")
			return gitProjectState{}, errors.New("duplicate scan")
		}
		joined, err := reader.start(t.Context(), target, true, gitStatusRunTimeout, unexpectedScan)
		if err != nil || joined != job {
			t.Fatalf("explicit refresh did not join the active job: %v", err)
		}
		close(release)
		if got, err := reader.wait(t.Context(), job, gitStatusResponseWait); err != nil || got.Status != state.Status {
			t.Fatalf("background result = %+v, %v", got, err)
		}
		collected, err := reader.start(t.Context(), target, false, gitStatusRunTimeout, unexpectedScan)
		if err != nil || collected != job {
			t.Fatalf("plain poll did not collect the finished job: %v", err)
		}
		fresh, err := reader.start(t.Context(), target, true, gitStatusRunTimeout, func(context.Context) (gitProjectState, error) {
			return gitProjectState{Status: &localGitStatus{Branch: "updated"}}, nil
		})
		if err != nil || fresh == job {
			t.Fatalf("explicit refresh did not start a new scan after completion: %v", err)
		}
		if got, err := reader.wait(t.Context(), fresh, gitStatusResponseWait); err != nil || got.Status == nil || got.Status.Branch != "updated" {
			t.Fatalf("fresh result = %+v, %v", got, err)
		}
	})
}

func TestGitStatusReadReportsBackgroundDeadline(t *testing.T) {
	target := testGitStatusTarget(t, testGitStatusCheckout(t))
	synctest.Test(t, func(t *testing.T) {
		var reader gitStatusReader
		defer reader.retire()
		job, err := reader.start(t.Context(), target, false, gitStatusRunTimeout, func(ctx context.Context) (gitProjectState, error) {
			<-ctx.Done()
			return gitProjectState{}, errors.New("underlying Git status command exited")
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reader.wait(t.Context(), job, gitStatusResponseWait); !errors.Is(err, errGitStatusPending) {
			t.Fatalf("foreground budget yielded %v", err)
		}
		<-job.done
		if _, err := reader.wait(t.Context(), job, gitStatusResponseWait); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("background deadline yielded %v", err)
		}
		if len(gitStatusSlots) != 0 {
			t.Fatal("terminal background deadline kept its process slot")
		}
	})
}

func TestGitStatusReadDiscardsRemappedCheckout(t *testing.T) {
	checkout := testGitStatusCheckout(t)
	prior := testGitStatusTarget(t, checkout)
	if err := os.Rename(checkout.metadata.Path, checkout.metadata.Path+"-previous"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(checkout.metadata.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	current := testGitStatusTarget(t, checkout)
	if prior.matches(current) {
		t.Fatal("replaced metadata reused the previous checkout identity")
	}
	synctest.Test(t, func(t *testing.T) {
		var reader gitStatusReader
		defer reader.retire()
		block := func(ctx context.Context) (gitProjectState, error) {
			<-ctx.Done()
			return gitProjectState{}, ctx.Err()
		}
		old, err := reader.start(t.Context(), prior, false, gitStatusRunTimeout, block)
		if err != nil {
			t.Fatal(err)
		}
		newJob, err := reader.start(t.Context(), current, false, gitStatusRunTimeout, block)
		if err != nil || newJob == old {
			t.Fatalf("remapped checkout received the original job: %v", err)
		}
		<-old.done
		if _, err := reader.wait(t.Context(), old, gitStatusResponseWait); !errors.Is(err, errGitStatusChanged) {
			t.Fatalf("obsolete result returned %v", err)
		}
		reader.retire()
		<-newJob.done
		if _, err := reader.start(t.Context(), current, false, gitStatusRunTimeout, block); !errors.Is(err, errGitStatusChanged) {
			t.Fatalf("removed project could start another scan: %v", err)
		}
	})
}
