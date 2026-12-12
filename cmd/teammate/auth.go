package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/llm"
)

// createAuthCmd groups the hosted-model credential commands.
func createAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage hosted model credentials",
		Long: "Store hosted-provider API keys in the OS keychain.\n" +
			"Environment variables (TEAMMATE_API_KEY or the provider variable) always win.",
	}
	cmd.AddCommand(createAuthSetKeyCmd(), createAuthClearCmd(), createAuthStatusCmd())
	return cmd
}

// createAuthSetKeyCmd stores a key read from stdin, so it never enters the
// shell history or a typed command line. The keychain backend may still expose
// it briefly: on macOS security(1) takes the password in argv and the value is
// visible in the process list; on Linux it is passed on stdin. runAuthSetKey
// prints that caveat on macOS.
func createAuthSetKeyCmd() *cobra.Command {
	var provider string
	cmd := &cobra.Command{
		Use:   "set-key",
		Short: "Store a provider API key in the OS keychain (reads stdin)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runAuthSetKey(cmd.InOrStdin(), provider, llm.KeychainSet)
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "provider name (openai, google, opencode, openai_compat)")
	if err := cmd.MarkFlagRequired("provider"); err != nil {
		panic(err)
	}
	return cmd
}

// runAuthSetKey validates and stores one key. It is separate from the command
// so the store can be replaced in tests.
func runAuthSetKey(in io.Reader, provider string, store func(string, string) error) error {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return fmt.Errorf("provider is required")
	}
	raw, err := io.ReadAll(io.LimitReader(in, 8192))
	if err != nil {
		return fmt.Errorf("read key: %w", err)
	}
	key := strings.TrimSpace(string(raw))
	if key == "" {
		return fmt.Errorf("no key on stdin")
	}
	if runtime.GOOS == "darwin" {
		fmt.Fprintln(os.Stderr, "note: macOS passes the key to security(1) as an argument; it is briefly visible in the process list")
	}
	if err := store(provider, key); err != nil {
		return fmt.Errorf("store key: %w", err)
	}
	fmt.Fprintf(os.Stderr, "stored %s key in the OS keychain\n", provider)
	return nil
}

// createAuthClearCmd removes a stored key.
func createAuthClearCmd() *cobra.Command {
	var provider string
	cmd := &cobra.Command{
		Use:   "clear",
		Short: "Remove a provider API key from the OS keychain",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := llm.KeychainDelete(provider); err != nil {
				return fmt.Errorf("clear key: %w", err)
			}
			fmt.Fprintf(os.Stderr, "removed %s key from the OS keychain\n", provider)
			return nil
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "provider name")
	if err := cmd.MarkFlagRequired("provider"); err != nil {
		panic(err)
	}
	return cmd
}

// createAuthStatusCmd reports which model is configured and where its key comes
// from. It never prints the key itself.
func createAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the configured model and the source of its API key",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			_, source := llm.ResolveKey(cfg.LLM.Provider, cfg.LLM.APIKey)
			out := fmt.Sprintf("provider: %s\nagent model: %s\n",
				cfg.LLM.Provider, cfg.LLM.EffectiveAgentModel())
			if cfg.LLM.BaseURL != "" {
				out += fmt.Sprintf("base url: %s\n", cfg.LLM.BaseURL)
			}
			out += fmt.Sprintf("key source: %s\n", describeKeySource(source))
			_, err = fmt.Fprint(cmd.OutOrStdout(), out)
			return err
		},
	}
}

// describeKeySource renders a key source for humans, flagging plaintext.
func describeKeySource(source llm.KeySource) string {
	switch source {
	case llm.KeySourceEnv:
		return "environment"
	case llm.KeySourceKeychain:
		return "OS keychain"
	case llm.KeySourceConfig:
		return "config file (plaintext; move it with `teammate auth set-key`)"
	default:
		return "none (local providers need no key)"
	}
}
