package mcp

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// WritePolicy gates the MCP write surface. The zero value is read-only: a
// server built without an explicit policy exposes no tool that can change the
// workspace or run a command.
//
// The policy is decided by the caller that already owns the tri-state edit
// setting (`teammate serve`), never by the MCP client. An MCP client cannot
// ask for writes at runtime; the tool either exists for the whole session or
// it does not.
type WritePolicy struct {
	// Enabled registers write_file, apply_patch and run_tests.
	Enabled bool
	// Root is the absolute project root every write is confined to.
	Root string
	// MaxFileSize caps the bytes a single write may contain. Zero disables the
	// cap; serve passes the same value the read tools use.
	MaxFileSize int
	// TestCommand is the single configured command run_tests may execute.
	TestCommand string
	// TestTimeout bounds one run_tests call. Zero uses five minutes.
	TestTimeout time.Duration
	// Sandbox is "none" or "docker", matching agent.sandbox.
	Sandbox string
	// SandboxImage is the container image for the docker sandbox.
	SandboxImage string
	// SandboxModuleCache is the host module cache mounted read-only into the
	// docker sandbox.
	SandboxModuleCache string
}

// WritePolicyFor decides the MCP write surface from the agent configuration.
// `agent.edits: allow` enables writes; `agent.edits: ask` needs the explicit
// --allow-edits flag, because an MCP client has no human in the loop to answer
// a prompt; `agent.edits: deny` stays read-only and the flag cannot override
// it. The error is returned for an invalid agent.test_timeout so the caller
// reports it instead of running tests with a surprise default.
func WritePolicyFor(root string, cfg config.AgentConfig, allowEdits bool) (WritePolicy, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return WritePolicy{}, fmt.Errorf("resolve write root: %w", err)
	}
	policy := WritePolicy{
		Root:               absRoot,
		TestCommand:        cfg.TestCommand,
		Sandbox:            cfg.EffectiveSandbox(),
		SandboxImage:       cfg.SandboxImage,
		SandboxModuleCache: cfg.SandboxModuleCache,
	}
	switch cfg.EffectiveEdits() {
	case config.EditsDeny:
		return policy, nil
	case config.EditsAllow:
		policy.Enabled = true
	default:
		policy.Enabled = allowEdits
	}
	if timeout, err := cfg.TestTimeoutDuration(); err == nil {
		policy.TestTimeout = timeout
	} else {
		return policy, err
	}
	return policy, nil
}
