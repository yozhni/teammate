package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// Test-runner errors are compared with errors.Is.
var (
	// ErrTestNotConfigured means agent.test_command is empty, so an edit
	// cannot be verified.
	ErrTestNotConfigured = errors.New("agent.test_command is not configured")
	// ErrInvalidCommand means the configured command is not a plain argv.
	ErrInvalidCommand = errors.New("test command is not allowed")
	// ErrSandboxUnavailable means the requested sandbox cannot run here.
	ErrSandboxUnavailable = errors.New("test sandbox is unavailable")
)

// defaultMaxOutputBytes caps the combined test output kept in memory.
const defaultMaxOutputBytes = 1 << 20

// shellMetaChars are rejected outside quotes. The runner execs argv directly,
// so any of these would either do nothing or imply a shell that is not used.
const shellMetaChars = ";&|><$`(){}*?\n\r\x00"

// TestRunnerConfig configures one restricted test command.
type TestRunnerConfig struct {
	// Root is the worktree the command runs in.
	Root string
	// Command is the single configured command, parsed to argv.
	Command string
	// Timeout kills the child. Zero uses five minutes.
	Timeout time.Duration
	// Sandbox is "none" or "docker".
	Sandbox string
	// SandboxImage is required for the docker sandbox.
	SandboxImage string
	// SandboxModuleCache is an absolute host path mounted read-only into the
	// docker sandbox as the Go module cache. Empty leaves the container with
	// no module cache, so the tested repository must have no dependencies.
	SandboxModuleCache string
	// MaxOutputBytes caps retained output. Zero uses one megabyte.
	MaxOutputBytes int
	// LookPath resolves executables; nil uses exec.LookPath.
	LookPath func(string) (string, error)
}

// TestResult is the measured outcome of one test run.
type TestResult struct {
	// Command is the argv that ran.
	Command []string `json:"command"`
	// ExitCode is the process exit status; -1 when it did not start.
	ExitCode int `json:"exit_code"`
	// Output is the retained combined stdout and stderr.
	Output string `json:"output"`
	// Truncated reports that Output was cut at the cap.
	Truncated bool `json:"truncated"`
	// TimedOut reports that the timeout killed the child.
	TimedOut bool `json:"timed_out"`
	// Duration is the wall-clock runtime.
	Duration time.Duration `json:"duration"`
}

// Passed reports a green run: started, finished inside the timeout and
// exited zero.
func (r TestResult) Passed() bool {
	return !r.TimedOut && r.ExitCode == 0
}

// TestRunner runs the configured command in a worktree without a shell.
type TestRunner struct {
	root        string
	command     string
	timeout     time.Duration
	sandbox     string
	image       string
	moduleCache string
	maxOutput   int
	lookPath    func(string) (string, error)
	// mountOnce keeps the worktree-visibility probe to one container per run.
	mountOnce sync.Once
	mountErr  error
	// env overrides the sanitized environment; tests set it, production uses
	// testEnv.
	env []string
	// probeTimeout and pullTimeout override the defaults; tests set them.
	probeTimeout time.Duration
	pullTimeout  time.Duration
}

// NewTestRunner validates the runner settings. An empty command is accepted so
// the caller can report the edit as unverified; Run returns
// ErrTestNotConfigured in that case.
func NewTestRunner(cfg TestRunnerConfig) (*TestRunner, error) {
	root := cfg.Root
	if root == "" {
		return nil, fmt.Errorf("test worktree root is empty")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("test worktree root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("test worktree root is not a directory")
	}

	sandbox := cfg.Sandbox
	if sandbox == "" {
		sandbox = config.SandboxNone
	}
	switch sandbox {
	case config.SandboxNone, config.SandboxDocker:
	default:
		return nil, fmt.Errorf("unknown sandbox %q", sandbox)
	}
	if sandbox == config.SandboxDocker && strings.TrimSpace(cfg.SandboxImage) == "" {
		return nil, fmt.Errorf("%w: agent.sandbox_image is empty", ErrSandboxUnavailable)
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	maxOutput := cfg.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = defaultMaxOutputBytes
	}
	lookPath := cfg.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	if err := validateModuleCache(strings.TrimSpace(cfg.SandboxModuleCache)); err != nil {
		return nil, err
	}
	if cfg.Command != "" {
		if _, err := ParseTestCommand(cfg.Command); err != nil {
			return nil, err
		}
	}
	return &TestRunner{
		root:        root,
		command:     cfg.Command,
		timeout:     timeout,
		sandbox:     sandbox,
		image:       cfg.SandboxImage,
		moduleCache: strings.TrimSpace(cfg.SandboxModuleCache),
		maxOutput:   maxOutput,
		lookPath:    lookPath,
	}, nil
}

// validateModuleCache checks an optional host module cache before a run starts.
func validateModuleCache(path string) error {
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("agent.sandbox_module_cache: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("agent.sandbox_module_cache is not a directory")
	}
	return nil
}

// Run executes the configured command once. A failing command is a TestResult
// with a non-zero exit code; infrastructure failures return an error.
func (r *TestRunner) Run(ctx context.Context) (TestResult, error) {
	if strings.TrimSpace(r.command) == "" {
		return TestResult{ExitCode: -1}, ErrTestNotConfigured
	}
	argv, err := ParseTestCommand(r.command)
	if err != nil {
		return TestResult{ExitCode: -1}, err
	}
	return r.runArgv(ctx, argv)
}

// runArgv executes one already-parsed argv through the sandbox. It is split
// from Run so tests can run the current binary as a scripted child.
func (r *TestRunner) runArgv(ctx context.Context, argv []string) (TestResult, error) {
	command, err := BuildSandboxCommand(r.sandbox, r.image, r.moduleCache, r.root, argv)
	if err != nil {
		return TestResult{ExitCode: -1}, err
	}
	binary, err := r.lookPath(command[0])
	if err != nil || binary == "" {
		if r.sandbox == config.SandboxDocker {
			return TestResult{ExitCode: -1}, fmt.Errorf("%w: docker not found; install Docker or set agent.sandbox: none", ErrSandboxUnavailable)
		}
		return TestResult{ExitCode: -1}, fmt.Errorf("test command %q not found: %w", command[0], err)
	}
	if err := r.checkWorktreeMount(ctx, binary); err != nil {
		return TestResult{ExitCode: -1}, err
	}

	runCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	//nolint:gosec // the command is the user's configured allowlist entry, exec'd without a shell.
	cmd := exec.CommandContext(runCtx, binary, command[1:]...)
	cmd.Dir = r.root
	cmd.Env = r.commandEnv()
	prepareCommand(cmd)
	output := &cappedBuffer{limit: r.maxOutput}
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.Cancel = func() error { return killProcessTree(cmd.Process) }
	cmd.WaitDelay = 2 * time.Second

	start := time.Now()
	runErr := cmd.Run()
	result := TestResult{
		Command:   command,
		ExitCode:  exitCode(cmd),
		Output:    output.String(),
		Truncated: output.Truncated(),
		Duration:  time.Since(start),
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		result.TimedOut = true
		result.ExitCode = -1
		return result, nil
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return result, fmt.Errorf("run test command: %w", runErr)
		}
	}
	return result, nil
}

// exitCode returns the child status, or -1 when it did not start.
func exitCode(cmd *exec.Cmd) int {
	if cmd.ProcessState == nil {
		return -1
	}
	return cmd.ProcessState.ExitCode()
}

// cappedBuffer keeps at most limit bytes while draining everything.
type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

// Write implements io.Writer.
func (c *cappedBuffer) Write(p []byte) (int, error) {
	total := len(p)
	remaining := c.limit - c.buf.Len()
	if remaining <= 0 {
		c.truncated = c.truncated || total > 0
		return total, nil
	}
	if total > remaining {
		c.truncated = true
		p = p[:remaining]
	}
	if _, err := c.buf.Write(p); err != nil {
		return 0, err
	}
	return total, nil
}

// String returns the retained output.
func (c *cappedBuffer) String() string { return c.buf.String() }

// Truncated reports whether output was dropped.
func (c *cappedBuffer) Truncated() bool { return c.truncated }

// ParseTestCommand splits a configured command into argv without invoking a
// shell. Single and double quotes group words; shell metacharacters are
// rejected.
//
//nolint:gocognit,gocyclo // the state machine has quote and metacharacter branches.
func ParseTestCommand(command string) ([]string, error) {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: command is empty", ErrInvalidCommand)
	}
	var args []string
	var current strings.Builder
	inWord := false
	var quote rune

	flush := func() {
		if inWord {
			args = append(args, current.String())
			current.Reset()
			inWord = false
		}
	}

	for _, ru := range trimmed {
		switch {
		case quote != 0:
			switch ru {
			case quote:
				quote = 0
			case '\\':
				if quote == '"' {
					current.WriteRune(ru)
					inWord = true
					continue
				}
				current.WriteRune(ru)
			default:
				current.WriteRune(ru)
				inWord = true
			}
		case ru == '\'' || ru == '"':
			quote = ru
			inWord = true
		case ru == '\\':
			return nil, fmt.Errorf("%w: backslash escapes are not supported outside quotes", ErrInvalidCommand)
		case strings.ContainsRune(shellMetaChars, ru):
			return nil, fmt.Errorf("%w: shell metacharacter %q", ErrInvalidCommand, ru)
		case ru == ' ' || ru == '\t':
			flush()
		default:
			current.WriteRune(ru)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("%w: unterminated quote", ErrInvalidCommand)
	}
	flush()
	if len(args) == 0 {
		return nil, fmt.Errorf("%w: command is empty", ErrInvalidCommand)
	}
	if strings.ContainsRune(args[0], '/') {
		cleaned := filepath.Clean(args[0])
		if filepath.IsAbs(cleaned) {
			return nil, fmt.Errorf("%w: absolute executable paths are not allowed", ErrInvalidCommand)
		}
		args[0] = cleaned
	}
	return args, nil
}

// testEnv returns a sanitized environment: an allowlist of build and locale
// variables, no credentials, and no inherited agent or CI secrets.
func testEnv() []string {
	allowed := map[string]bool{
		"PATH": true, "HOME": true, "TMPDIR": true, "TMP": true, "TEMP": true,
		"LANG": true, "LC_ALL": true, "LC_CTYPE": true, "TZ": true,
		"GOCACHE": true, "GOPATH": true, "GOMODCACHE": true, "GOFLAGS": true,
		"GOPROXY": true, "GOSUMDB": true, "GONOSUMDB": true, "GOPRIVATE": true,
		"GOTOOLCHAIN": true, "CGO_ENABLED": true, "CC": true, "CXX": true,
		"JAVA_HOME": true, "RUSTUP_HOME": true, "CARGO_HOME": true,
	}
	env := make([]string, 0, len(allowed)+2)
	for _, entry := range os.Environ() {
		name, _, ok := strings.Cut(entry, "=")
		if ok && allowed[name] {
			env = append(env, entry)
		}
	}
	env = append(env, "TERM=dumb", "NO_COLOR=1")
	sort.Strings(env)
	return env
}

// BuildSandboxCommand returns the argv used to run command in the configured
// sandbox. The docker form mounts only the worktree and an optional read-only
// module cache, disables networking and applies CPU, memory and PID limits.
// /tmp is mounted exec: Docker Desktop's tmpfs defaults to noexec, and go test
// runs its compiled test binary from there.
func BuildSandboxCommand(mode, image, moduleCache, worktree string, argv []string) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("%w: command is empty", ErrInvalidCommand)
	}
	if mode == "" {
		mode = config.SandboxNone
	}
	switch mode {
	case config.SandboxNone:
		return append([]string(nil), argv...), nil
	case config.SandboxDocker:
		if err := validateSandboxImage(image); err != nil {
			return nil, err
		}
		if worktree == "" || !filepath.IsAbs(worktree) {
			return nil, fmt.Errorf("sandbox worktree must be an absolute path")
		}
		dockerArgs := []string{
			"docker", "run", "--rm",
			"--network", "none",
			"--cpus", "2",
			"--memory", "2g",
			"--pids-limit", "256",
			"--read-only",
			"--tmpfs", "/tmp:exec",
			"-e", "HOME=/tmp",
			"-e", "GOCACHE=/tmp/go-cache",
			"-e", "GOMODCACHE=/tmp/go-modcache",
			"-e", "TMPDIR=/tmp",
			// The sandbox has no network, so a module download that was not
			// cached must fail with a clear message instead of hanging.
			"-e", "GOPROXY=off",
		}
		if moduleCache != "" {
			if !filepath.IsAbs(moduleCache) {
				return nil, fmt.Errorf("sandbox module cache must be an absolute path")
			}
			dockerArgs = append(dockerArgs,
				"-v", moduleCache+":/gomodcache:ro",
				"-e", "GOMODCACHE=/gomodcache")
		}
		dockerArgs = append(dockerArgs,
			"-v", worktree+":/work",
			"-w", "/work",
			image,
		)
		return append(dockerArgs, argv...), nil
	default:
		return nil, fmt.Errorf("unknown sandbox %q", mode)
	}
}

// mountProbePath is the sentinel, relative to the worktree, that the sandbox
// reads back. It lives in .teammate, which is already excluded from git.
const mountProbePath = ".teammate/mount-probe"

// mountProbeTimeout bounds the visibility check, independently of the test
// timeout.
const mountProbeTimeout = 30 * time.Second

// imagePullTimeout bounds the one-time image download. A cold runner needs
// minutes for a Go image; the probe itself must stay short.
const imagePullTimeout = 15 * time.Minute

// probeBudget returns the visibility-check timeout.
func (r *TestRunner) probeBudget() time.Duration {
	if r.probeTimeout > 0 {
		return r.probeTimeout
	}
	return mountProbeTimeout
}

// pullBudget returns the image-download timeout.
func (r *TestRunner) pullBudget() time.Duration {
	if r.pullTimeout > 0 {
		return r.pullTimeout
	}
	return imagePullTimeout
}

// ensureImage makes the sandbox image present before the probe runs. Docker
// pulls a missing image inside the first `run`, which used to spend the probe's
// own 30s budget pulling and kill the command mid-download; the probe then
// reported a shared worktree as unshared ("cannot read the worktree inside
// golang:1.26: signal: killed").
func (r *TestRunner) ensureImage(ctx context.Context, dockerBinary string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, _, err := r.docker(ctx, dockerBinary, r.probeBudget(), "image", "inspect", r.image)
	if err == nil {
		return nil
	}
	_, stderr, pullErr := r.docker(ctx, dockerBinary, r.pullBudget(), "pull", r.image)
	if pullErr != nil {
		return fmt.Errorf("%w: cannot pull %s: %v: %s",
			ErrSandboxUnavailable, r.image, pullErr, strings.TrimSpace(stderr))
	}
	return nil
}

// docker runs one docker command with a timeout, keeping the streams apart so
// callers can separate the payload from docker's progress output.
func (r *TestRunner) docker(ctx context.Context, dockerBinary string, timeout time.Duration, args ...string) (string, string, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	//nolint:gosec // dockerBinary is resolved by LookPath; args are constructed here.
	cmd := exec.CommandContext(runCtx, dockerBinary, args...)
	cmd.Env = r.commandEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// commandEnv returns the environment for the test child.
func (r *TestRunner) commandEnv() []string {
	if r.env != nil {
		return r.env
	}
	return testEnv()
}

// checkWorktreeMount proves once per runner that the worktree is visible at
// /work inside the sandbox. A runtime that does not share the worktree base
// mount an empty directory; without this check the tests would fail for a
// reason unrelated to the code under test.
func (r *TestRunner) checkWorktreeMount(ctx context.Context, dockerBinary string) error {
	if r.sandbox != config.SandboxDocker {
		return nil
	}
	r.mountOnce.Do(func() {
		r.mountErr = r.probeWorktreeMount(ctx, dockerBinary)
	})
	return r.mountErr
}

// probeWorktreeMount writes a random token into the worktree, reads it back
// from inside a container and reports a mismatch as a sandbox error.
func (r *TestRunner) probeWorktreeMount(ctx context.Context, dockerBinary string) (err error) {
	token := fmt.Sprintf("%s-%d", filepath.Base(r.root), time.Now().UnixNano())
	hostPath := filepath.Join(r.root, mountProbePath)
	if err := os.MkdirAll(filepath.Dir(hostPath), 0o700); err != nil {
		return fmt.Errorf("create mount probe: %w", err)
	}
	if err := os.WriteFile(hostPath, []byte(token), 0o600); err != nil {
		return fmt.Errorf("write mount probe: %w", err)
	}
	defer func() {
		if removeErr := os.Remove(hostPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove mount probe: %w", removeErr))
		}
	}()

	if err := r.ensureImage(ctx, dockerBinary); err != nil {
		return err
	}
	args := []string{
		"run", "--rm", "--network", "none", "--read-only",
		"--entrypoint", "sh",
		"-v", r.root + ":/work",
		"-w", "/work",
		r.image,
		"-c", "cat " + mountProbePath,
	}
	stdout, stderr, err := r.docker(ctx, dockerBinary, r.probeBudget(), args...)
	if err != nil {
		return fmt.Errorf("%w: cannot read the worktree inside %s: %v: %s",
			ErrSandboxUnavailable, r.image, err, strings.TrimSpace(stderr))
	}
	// The token is the last line even when a docker version prints progress on
	// stdout as well.
	if got := lastNonEmptyLine(stdout); got != token {
		detail := strings.TrimSpace(stderr)
		if detail != "" {
			detail = ": " + detail
		}
		return fmt.Errorf("%w: worktree %s is not shared with the Docker VM (read %q)%s; place the worktree under a shared path with --base-dir or configure file sharing",
			ErrSandboxUnavailable, r.root, got, detail)
	}
	return nil
}

// lastNonEmptyLine returns the last non-blank line of s.
func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// validateSandboxImage rejects an image that could be read as a docker flag or
// smuggle extra arguments.
func validateSandboxImage(image string) error {
	if image == "" {
		return fmt.Errorf("%w: agent.sandbox_image is empty", ErrSandboxUnavailable)
	}
	if strings.HasPrefix(image, "-") {
		return fmt.Errorf("%w: invalid image %q", ErrSandboxUnavailable, image)
	}
	for _, ru := range image {
		switch {
		case ru >= 'a' && ru <= 'z', ru >= 'A' && ru <= 'Z', ru >= '0' && ru <= '9':
		case ru == '.', ru == '_', ru == '-', ru == ':', ru == '/', ru == '@', ru == '=':
		default:
			return fmt.Errorf("%w: invalid image %q", ErrSandboxUnavailable, image)
		}
	}
	return nil
}
