package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// requireDocker turns a missing daemon into a failure instead of a skip. CI
// sets TEAMMATE_REQUIRE_DOCKER=1 so a runner without a usable daemon cannot
// report a green skip for the isolation suite.
func requireDocker() bool {
	return os.Getenv("TEAMMATE_REQUIRE_DOCKER") == "1"
}

// skipOrFail skips locally and fails in CI when docker is unusable.
func skipOrFail(t *testing.T, format string, args ...any) {
	t.Helper()
	if requireDocker() {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

// Docker sandbox tests need a daemon and a Go image, so they are opt-in:
//
//	TEAMMATE_DOCKER_TEST=1 go test ./internal/agent -run TestDockerSandbox -v
//
// The image defaults to golang:1.26 and can be overridden with
// TEAMMATE_DOCKER_IMAGE.
func dockerImage(t *testing.T) string {
	t.Helper()
	if os.Getenv("TEAMMATE_DOCKER_TEST") != "1" {
		t.Skip("set TEAMMATE_DOCKER_TEST=1 to run the docker sandbox tests")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		skipOrFail(t, "docker is not installed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
		skipOrFail(t, "docker daemon is not reachable: %v", err)
	}
	if image := os.Getenv("TEAMMATE_DOCKER_IMAGE"); image != "" {
		return image
	}
	return "golang:1.26"
}

// runInSandbox executes argv through the docker form of BuildSandboxCommand
// and returns combined output and the exit code.
func runInSandbox(t *testing.T, image, worktree string, argv []string) (string, int) {
	t.Helper()
	args, err := BuildSandboxCommand(config.SandboxDocker, image, "", worktree, argv)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // argv is built by the test.
	cmd.Dir = worktree
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	if err == nil {
		return out.String(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return out.String(), exitErr.ExitCode()
	}
	t.Fatalf("run %v: %v", argv, err)
	return "", -1
}

// TestDockerSandbox_RunsFixture runs a real feature through the docker
// sandbox: plan, visible tests, edits and the measured suite all happen with
// the worktree mounted read-write and nothing else exposed.
func TestDockerSandbox_RunsFixture(t *testing.T) {
	image := dockerImage(t)
	repo := featureRepo(t)
	model := &scriptedModel{
		plan:    subPlan(),
		actions: []FeatureAction{editAction(subImpl), {Kind: ActionTest}, {Kind: ActionDone, Claim: "sub added"}},
	}
	cfg := featureConfig()
	cfg.Sandbox = config.SandboxDocker
	cfg.SandboxImage = image
	// A container start plus a Go build needs more than the default 2m.
	cfg.TestTimeout = "10m"

	report, err := runScripted(t, repo, model, cfg)
	if err != nil {
		t.Fatalf("sandboxed feature run failed: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %s, want green\n%s", report.Status, report.Summary())
	}
	if report.Commit == nil {
		t.Fatal("no commit recorded for a green sandboxed run")
	}
}

// TestDockerSandbox_Isolation checks the claims the docker form makes: the
// root filesystem is read-only, the worktree is writable and visible, and the
// network is disabled.
func TestDockerSandbox_Isolation(t *testing.T) {
	image := dockerImage(t)
	worktree := t.TempDir()

	t.Run("root filesystem is read-only", func(t *testing.T) {
		out, code := runInSandbox(t, image, worktree, []string{"sh", "-c", "echo x > /etc/teammate-probe"})
		if code == 0 {
			t.Fatalf("write outside the worktree succeeded: %s", out)
		}
	})

	t.Run("worktree is writable and visible", func(t *testing.T) {
		out, code := runInSandbox(t, image, worktree, []string{"sh", "-c", "echo host-visible > sandbox-probe.txt"})
		if code != 0 {
			t.Fatalf("write inside the worktree failed: %s", out)
		}
		data, err := os.ReadFile(filepath.Join(worktree, "sandbox-probe.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(string(data)) != "host-visible" {
			t.Fatalf("host file = %q", data)
		}
	})

	t.Run("network is disabled", func(t *testing.T) {
		out, code := runInSandbox(t, image, worktree, []string{"bash", "-c", "exec 3<>/dev/tcp/1.1.1.1/80"})
		if code == 0 {
			t.Fatalf("network connection succeeded: %s", out)
		}
	})
}

// TestDockerSandbox_UsesModuleCache proves a repository with dependencies
// builds offline when agent.sandbox_module_cache is set, and fails with the
// clear GOPROXY=off message when it is not.
func TestDockerSandbox_UsesModuleCache(t *testing.T) {
	image := dockerImage(t)
	cache := os.Getenv("TEAMMATE_GOMODCACHE")
	if cache == "" {
		t.Skip("set TEAMMATE_GOMODCACHE to the host Go module cache (go env GOMODCACHE)")
	}
	repo := t.TempDir()
	writeFixture(t, repo, "go.mod", `module cachedep

go 1.26

require github.com/spf13/cobra v1.10.2

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.0.9 // indirect
)
`)
	writeFixture(t, repo, "go.sum", `github.com/inconshreveable/mousetrap v1.1.0 h1:wN+x4NVGpMsO7ErUn/mUI3vEoE6Jt13X2s0bqwp9tc8=
github.com/inconshreveable/mousetrap v1.1.0/go.mod h1:vpF70FUmC8bwa3OWnCshd2FqLfsEA9PFc4w1p2J65bw=
github.com/spf13/cobra v1.10.2 h1:DMTTonx5m65Ic0GOoRY2c16WCbHxOOw6xxezuLaBpcU=
github.com/spf13/cobra v1.10.2/go.mod h1:7C1pvHqHw5A4vrJfjNwvOdzYu0Gml16OCs2GRiTUUS4=
github.com/spf13/pflag v1.0.9 h1:9exaQaMOCwffKiiiYk6/BndUBv+iRViNW+4lEMi0PvY=
github.com/spf13/pflag v1.0.9/go.mod h1:McXfInJRrz4CZXVZOBLb0bTZqETkiAhM9Iw0y3An2Bg=
`)
	writeFixture(t, repo, "main_test.go", `package cachedep

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestCobra(t *testing.T) {
	if (cobra.Command{}).Use != "" {
		t.Fatal("unexpected command")
	}
}
`)

	t.Run("without cache", func(t *testing.T) {
		out, code := runInSandbox(t, image, repo, []string{"go", "test", "./..."})
		if code == 0 {
			t.Fatal("dependency build succeeded without a module cache and without network")
		}
		if !strings.Contains(out, "GOPROXY=off") && !strings.Contains(out, "module lookup disabled") {
			t.Fatalf("failure does not name the cache/proxy: %s", out)
		}
	})

	t.Run("with cache", func(t *testing.T) {
		args, err := BuildSandboxCommand(config.SandboxDocker, image, cache, repo, []string{"go", "test", "./..."})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // argv is built by the test.
		cmd.Dir = repo
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("offline build with the module cache failed: %v\n%s", err, out.String())
		}
	})
}
