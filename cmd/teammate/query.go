package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/conv"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/router"
)

func createQueryCmd() *cobra.Command {
	var topK int
	var prompt string
	var useAgent bool
	var session string
	var refresh bool

	cmd := &cobra.Command{
		Use:   "query [question]",
		Short: "Ask a question about your codebase",
		Long:  "Query your indexed codebase using natural language. Requires a running Ollama instance.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) > 1 {
				root = args[1]
			}
			return runQuery(cmd, queryOptions{
				root:     root,
				question: args[0],
				prompt:   prompt,
				useAgent: useAgent,
				session:  session,
				refresh:  refresh,
			})
		},
	}

	cmd.Flags().IntVar(&topK, "top-k", 8, "number of code chunks to include")
	cmd.Flags().StringVar(&prompt, "prompt", "code_explain", "prompt template name")
	cmd.Flags().BoolVar(&useAgent, "agent", false, "use multi-step agent instead of single-turn")
	cmd.Flags().StringVar(&session, "session", "", "persist conversation history under this session name")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "start a fresh session (clear prior history)")

	return cmd
}

// queryOptions holds the parsed `query` command inputs.
type queryOptions struct {
	root     string
	question string
	prompt   string
	useAgent bool
	session  string
	refresh  bool
}

// runQuery executes a single query or agent run and prints the answer.
func runQuery(cmd *cobra.Command, opts queryOptions) error {
	timer := newStartupTimer()

	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	timer.mark("config")

	hist, histPath, err := loadSession(opts.root, opts.session, opts.refresh)
	if err != nil {
		return err
	}
	timer.mark("session")

	idx, cleanup, err := loadSearchIndexer(opts.root)
	if err != nil {
		return err
	}
	defer cleanup()
	defer index.CloseIndex(idx)
	timer.mark("open index")

	if err := idx.Load(); err != nil {
		return fmt.Errorf("load index (run 'teammate index' first): %w", err)
	}
	timer.mark("load index")

	r, err := router.CreateRouter(cfg, idx, idx.StackPath())
	if err != nil {
		return fmt.Errorf("create router: %w", err)
	}
	if hist != nil {
		r.SetHistory(hist.Messages)
	}
	if os.Getenv("TEAMMATE_DEBUG") != "" {
		r.SetDebug(os.Stderr)
	}
	absRoot, err := filepath.Abs(opts.root)
	if err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}
	r.SetProjectRoot(absRoot)
	timer.mark("router")

	fmt.Fprintln(os.Stderr, "Response:")
	result, err := routeQuery(cmd, r, opts.question, opts.prompt, opts.useAgent)
	if err != nil {
		return fmt.Errorf("query failed: %w", err)
	}
	timer.mark("answer")

	if err := printQueryResult(os.Stdout, opts.useAgent, result.Response); err != nil {
		return fmt.Errorf("print answer: %w", err)
	}
	if result.TokensUsed > 0 {
		fmt.Fprintf(os.Stderr, "\nTokens used: %d\n", result.TokensUsed)
	}

	if hist != nil {
		saveSession(hist, histPath, opts.question, opts.session, result.Response, cfg.LLM.MaxHistoryTurns)
	}
	return nil
}

// printQueryResult writes the final answer. Streamed answers were already
// printed chunk by chunk, so only a newline is written; agent answers are
// returned whole and must be printed here.
func printQueryResult(w io.Writer, useAgent bool, response string) error {
	if useAgent {
		_, err := fmt.Fprintln(w, response)
		return err
	}
	_, err := fmt.Fprintln(w)
	return err
}

// loadSession loads (and optionally resets) a named session. It returns nil
// when no session was requested.
func loadSession(root, name string, refresh bool) (*conv.History, string, error) {
	if name == "" {
		return nil, "", nil
	}
	path, err := conv.SessionPath(root, name)
	if err != nil {
		return nil, "", err
	}
	hist, err := conv.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: load session %q: %v\n", name, err)
		hist = &conv.History{}
	}
	if refresh {
		hist.Clear()
	}
	return hist, path, nil
}

// saveSession appends the completed turn and persists the session.
func saveSession(hist *conv.History, path, question, name, answer string, maxTurns int) {
	if answer == "" {
		return
	}
	hist.Append(question, answer)
	hist.Trim(maxTurns)
	if err := hist.Save(path); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: save session %q: %v\n", name, err)
	}
}

// routeQuery dispatches to the agent or single-turn streaming path.
func routeQuery(cmd *cobra.Command, r *router.Router, question, prompt string, useAgent bool) (*router.RouteResult, error) {
	if useAgent {
		return r.RouteAgent(cmd.Context(), question)
	}
	return r.RouteStream(cmd.Context(), question, prompt, func(s string) bool {
		fmt.Print(s)
		return true
	})
}
