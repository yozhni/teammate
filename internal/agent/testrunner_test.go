package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// TestParseTestCommand covers quoting and shell-metacharacter rejection.
func TestParseTestCommand(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    []string
		wantErr bool
	}{
		{"simple", "go test ./...", []string{"go", "test", "./..."}, false},
		{"double quoted", `pytest -k "login flow"`, []string{"pytest", "-k", "login flow"}, false},
		{"single quoted", `pytest -k 'login flow'`, []string{"pytest", "-k", "login flow"}, false},
		{"tabs", "go\ttest", []string{"go", "test"}, false},
		{"empty spaces", "   ", nil, true},
		{"semicolon", "go test; rm -rf /", nil, true},
		{"pipe", "go test | tee out", nil, true},
		{"and", "go test && make", nil, true},
		{"redirect", "go test > out", nil, true},
		{"subshell", "go test $(pwd)", nil, true},
		{"backtick", "go test `pwd`", nil, true},
		{"glob", "go test *.go", nil, true},
		{"newline", "go test\nrm", nil, true},
		{"unterminated", `go test "abc`, nil, true},
		{"backslash", `go test a\ b`, nil, true},
		{"absolute executable", "/bin/sh -c true", nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTestCommand(tt.command)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidCommand) {
					t.Fatalf("error = %v, want ErrInvalidCommand", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("argv = %q, want %q", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("argv[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// TestBuildSandboxCommand verifies the docker isolation flags and the direct
// argv form for the none sandbox.
func TestBuildSandboxCommand(t *testing.T) {
	worktree := t.TempDir()
	moduleCache := t.TempDir()
	argv := []string{"go", "test", "./..."}

	direct, err := BuildSandboxCommand(config.SandboxNone, "", "", worktree, argv)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(direct, " ") != "go test ./..." {
		t.Fatalf("direct argv = %q", direct)
	}

	docker, err := BuildSandboxCommand(config.SandboxDocker, "golang:1.26", "", worktree, argv)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(docker, " ")
	for _, want := range []string{
		"docker run --rm",
		"--network none",
		"--cpus 2",
		"--memory 2g",
		"--pids-limit 256",
		"--read-only",
		"--tmpfs /tmp:exec",
		"-e GOPROXY=off",
		"-v " + worktree + ":/work",
		"-w /work",
		"golang:1.26 go test ./...",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("docker argv missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "docker.sock") {
		t.Error("docker argv exposes the socket")
	}
	if strings.Contains(joined, "/gomodcache") {
		t.Errorf("docker argv mounts a module cache when none is configured: %s", joined)
	}

	withCache, err := BuildSandboxCommand(config.SandboxDocker, "golang:1.26", moduleCache, worktree, argv)
	if err != nil {
		t.Fatal(err)
	}
	cached := strings.Join(withCache, " ")
	for _, want := range []string{
		"-v " + moduleCache + ":/gomodcache:ro",
		"-e GOMODCACHE=/gomodcache",
	} {
		if !strings.Contains(cached, want) {
			t.Errorf("cached argv missing %q: %s", want, cached)
		}
	}

	tests := []struct {
		name        string
		mode        string
		image       string
		moduleCache string
		worktree    string
	}{
		{"empty image", config.SandboxDocker, "", "", worktree},
		{"flag image", config.SandboxDocker, "--privileged", "", worktree},
		{"space image", config.SandboxDocker, "golang 1.26", "", worktree},
		{"relative worktree", config.SandboxDocker, "golang:1.26", "", "repo"},
		{"relative cache", config.SandboxDocker, "golang:1.26", "pkg/mod", worktree},
		{"unknown mode", "podman", "img", "", worktree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := BuildSandboxCommand(tt.mode, tt.image, tt.moduleCache, tt.worktree, argv); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

// TestTestEnv_StripsSecrets verifies only allowlisted variables pass through.
func TestTestEnv_StripsSecrets(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "secret")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("TEAMMATE_API_KEY", "secret")
	t.Setenv("PATH", "/usr/bin:/bin")

	env := strings.Join(testEnv(), "\n")
	for _, secret := range []string{"GITHUB_TOKEN", "AWS_SECRET_ACCESS_KEY", "TEAMMATE_API_KEY"} {
		if strings.Contains(env, secret) {
			t.Errorf("environment leaks %s", secret)
		}
	}
	if !strings.Contains(env, "PATH=/usr/bin:/bin") {
		t.Error("PATH is missing")
	}
	if !strings.Contains(env, "TERM=dumb") {
		t.Error("TERM=dumb is missing")
	}
}

// TestTestRunner_PassFail verifies exit codes are measured, not inferred.
func TestTestRunner_PassFail(t *testing.T) {
	tests := []struct {
		mode string
		want bool
	}{
		{"pass", true},
		{"fail", false},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			runner := helperRunner(t, tt.mode)
			result, err := runner.runArgv(context.Background(), helperArgv())
			if err != nil {
				t.Fatal(err)
			}
			if result.Passed() != tt.want {
				t.Fatalf("passed = %v (exit %d), want %v", result.Passed(), result.ExitCode, tt.want)
			}
			if tt.want && result.ExitCode != 0 {
				t.Fatalf("exit = %d, want 0", result.ExitCode)
			}
			if !tt.want && result.ExitCode == 0 {
				t.Fatal("failing command reported exit 0")
			}
		})
	}
}

// TestTestRunner_Timeout verifies the timeout kills the child.
func TestTestRunner_Timeout(t *testing.T) {
	runner := helperRunner(t, "sleep")
	runner.timeout = 200 * time.Millisecond

	start := time.Now()
	result, err := runner.runArgv(context.Background(), helperArgv())
	if err != nil {
		t.Fatal(err)
	}
	if !result.TimedOut {
		t.Fatal("expected TimedOut")
	}
	if result.Passed() {
		t.Fatal("timed-out run reported pass")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("timeout took %v", elapsed)
	}
}

// TestTestRunner_OutputCap verifies output is capped and flagged.
func TestTestRunner_OutputCap(t *testing.T) {
	runner := helperRunner(t, "output")
	runner.maxOutput = 64

	result, err := runner.runArgv(context.Background(), helperArgv())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated {
		t.Fatal("expected Truncated")
	}
	if len(result.Output) > 64 {
		t.Fatalf("output length = %d, want <= 64", len(result.Output))
	}
}

// TestTestRunner_NotConfigured verifies an empty command cannot report green.
func TestTestRunner_NotConfigured(t *testing.T) {
	runner, err := NewTestRunner(TestRunnerConfig{Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = runner.Run(context.Background())
	if !errors.Is(err, ErrTestNotConfigured) {
		t.Fatalf("error = %v, want ErrTestNotConfigured", err)
	}
}

// TestTestRunner_Cwd verifies the command runs at the worktree root.
func TestTestRunner_Cwd(t *testing.T) {
	root := t.TempDir()
	runner, err := NewTestRunner(TestRunnerConfig{Root: root, Command: "pwd"})
	if err != nil {
		t.Fatal(err)
	}
	runner.env = append(os.Environ(), "TERM=dumb")
	result, err := runner.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed() {
		t.Fatalf("pwd failed: %s", result.Output)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, resolved) && !strings.Contains(result.Output, root) {
		t.Fatalf("output %q does not contain root %q", result.Output, root)
	}
}

// TestTestRunner_MissingBinary verifies a bad command is an error, not a red
// result that could be mistaken for a model failure.
func TestTestRunner_MissingBinary(t *testing.T) {
	runner, err := NewTestRunner(TestRunnerConfig{Root: t.TempDir(), Command: "teammate-no-such-binary"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(context.Background()); err == nil {
		t.Fatal("expected a missing-binary error")
	}
}

// TestTestRunner_DockerUnavailable verifies docker mode never falls back to
// running in the host environment.
func TestTestRunner_DockerUnavailable(t *testing.T) {
	runner, err := NewTestRunner(TestRunnerConfig{
		Root:         t.TempDir(),
		Command:      "go test ./...",
		Sandbox:      config.SandboxDocker,
		SandboxImage: "golang:1.26",
		LookPath: func(string) (string, error) {
			return "", errors.New("not found")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = runner.Run(context.Background())
	if !errors.Is(err, ErrSandboxUnavailable) {
		t.Fatalf("error = %v, want ErrSandboxUnavailable", err)
	}
}

// TestNewTestRunnerRejectsMissingModuleCache verifies a configured cache path
// is checked before any test runs, so a typo is a startup error.
func TestNewTestRunnerRejectsMissingModuleCache(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	_, err := NewTestRunner(TestRunnerConfig{
		Root:               t.TempDir(),
		Command:            "go test ./...",
		Sandbox:            config.SandboxDocker,
		SandboxImage:       "golang:1.26",
		SandboxModuleCache: missing,
	})
	if err == nil || !strings.Contains(err.Error(), "sandbox_module_cache") {
		t.Fatalf("error = %v, want agent.sandbox_module_cache", err)
	}
}

// fakeDocker writes a docker stand-in: it answers the mount probe with the
// sentinel file when FAKE_MOUNT=ok and with nothing otherwise.
func fakeDocker(t *testing.T, root string, mountOK bool) (*TestRunner, string) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "docker")
	// A cold runner pulls the image before the probe; docker writes the pull
	// progress to stderr and, depending on the version, also to stdout.
	body := "#!/bin/sh\n" +
		"if [ \"$1\" = \"image\" ]; then\n" +
		"  echo \"Error: No such image: golang:1.26\" >&2\n" +
		"  exit 1\n" +
		"fi\n" +
		"if [ \"$1\" = \"pull\" ]; then\n" +
		"  echo \"Unable to find image 'golang:1.26' locally\" >&2\n" +
		"  echo \"133e21d3e00f: Pull complete\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"echo \"Unable to find image 'golang:1.26' locally\" >&2\n" +
		"echo \"133e21d3e00f: Pull complete\"\n" +
		"if [ \"$FAKE_MOUNT\" = \"ok\" ]; then\n" +
		"  cat \"$FAKE_WORKTREE/.teammate/mount-probe\"\n" +
		"fi\n" +
		"exit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	mount := "missing"
	if mountOK {
		mount = "ok"
	}
	runner, err := NewTestRunner(TestRunnerConfig{
		Root:         root,
		Command:      "go test ./...",
		Sandbox:      config.SandboxDocker,
		SandboxImage: "golang:1.26",
		LookPath: func(string) (string, error) {
			return script, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	runner.env = append(os.Environ(), "FAKE_MOUNT="+mount, "FAKE_WORKTREE="+root)
	return runner, filepath.Join(root, mountProbePath)
}

// TestTestRunner_DockerMountProbe verifies a worktree missing from the VM is a
// sandbox error, and a visible one passes the probe and is cleaned up.
func TestTestRunner_DockerMountProbe(t *testing.T) {
	t.Run("visible", func(t *testing.T) {
		root := t.TempDir()
		runner, probe := fakeDocker(t, root, true)
		if _, err := runner.Run(context.Background()); err != nil {
			t.Fatalf("probe failed for a visible worktree: %v", err)
		}
		if _, err := os.Stat(probe); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("probe file left behind: %v", err)
		}
	})

	t.Run("not shared", func(t *testing.T) {
		runner, _ := fakeDocker(t, t.TempDir(), false)
		_, err := runner.Run(context.Background())
		if !errors.Is(err, ErrSandboxUnavailable) {
			t.Fatalf("error = %v, want ErrSandboxUnavailable", err)
		}
		if !strings.Contains(err.Error(), "not shared with the Docker VM") {
			t.Fatalf("error does not explain the mount: %v", err)
		}
	})
}

// helperRunner builds a runner that executes the current test binary through
// runArgv with a scripted mode.
func helperRunner(t *testing.T, mode string) *TestRunner {
	t.Helper()
	runner, err := NewTestRunner(TestRunnerConfig{Root: t.TempDir(), MaxOutputBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	runner.env = append(os.Environ(), "TEAMMATE_TEST_HELPER=1", "TEAMMATE_TEST_MODE="+mode)
	return runner
}

// helperArgv invokes the helper process.
func helperArgv() []string {
	return []string{os.Args[0], "-test.run=TestTestHelperProcess", "--"}
}

// TestTestHelperProcess is not a real test: it is the child process used by the
// runner tests.
func TestTestHelperProcess(t *testing.T) {
	if os.Getenv("TEAMMATE_TEST_HELPER") != "1" {
		return
	}
	switch os.Getenv("TEAMMATE_TEST_MODE") {
	case "fail":
		fmt.Fprintln(os.Stderr, "scripted failure")
		os.Exit(1)
	case "sleep":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "output":
		fmt.Print(strings.Repeat("x", 4096))
		os.Exit(0)
	default:
		fmt.Println("scripted pass")
		os.Exit(0)
	}
}

// TestTestRunner_PullsImageBeforeProbe verifies a cold host is not mistaken for
// an unshared worktree. docker pulls a missing image inside the first `run`,
// which used to consume the probe's own 30s budget and kill the command
// mid-pull on CI ("cannot read the worktree inside golang:1.26: signal: killed").
func TestTestRunner_PullsImageBeforeProbe(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	state := filepath.Join(dir, "pulled")
	script := filepath.Join(dir, "docker")
	body := "#!/bin/sh\n" +
		"if [ \"$1\" = \"image\" ]; then exit 1; fi\n" +
		"if [ \"$1\" = \"pull\" ]; then sleep 1; : > \"$FAKE_STATE\"; exit 0; fi\n" +
		"if [ ! -f \"$FAKE_STATE\" ]; then sleep 1; fi\n" +
		"if [ \"$FAKE_MOUNT\" = \"ok\" ]; then\n" +
		"  cat \"$FAKE_WORKTREE/.teammate/mount-probe\"\n" +
		"fi\n" +
		"exit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	runner, err := NewTestRunner(TestRunnerConfig{
		Root:         root,
		Command:      "go test ./...",
		Sandbox:      config.SandboxDocker,
		SandboxImage: "golang:1.26",
		LookPath: func(string) (string, error) {
			return script, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// A short probe budget makes the simulated pull-inside-run exceed it.
	runner.probeTimeout = 200 * time.Millisecond
	runner.pullTimeout = 5 * time.Second
	runner.env = append(os.Environ(), "FAKE_MOUNT=ok", "FAKE_WORKTREE="+root, "FAKE_STATE="+state)

	if _, err := runner.Run(context.Background()); err != nil {
		t.Fatalf("cold-host probe failed: %v", err)
	}
}
