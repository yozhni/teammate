package llm

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// KeySource names where a hosted-provider API key came from. It is returned so
// callers can warn when a key sits in plaintext config.
type KeySource string

const (
	// KeySourceEnv means the key came from an environment variable.
	KeySourceEnv KeySource = "env"
	// KeySourceKeychain means the key came from the OS secret store.
	KeySourceKeychain KeySource = "keychain"
	// KeySourceConfig means the key came from plaintext config.
	KeySourceConfig KeySource = "config"
	// KeySourceNone means no key was found.
	KeySourceNone KeySource = ""
)

// KeyLookup resolves provider keys with injectable sources so the order can be
// tested without touching the real environment or keychain.
type KeyLookup struct {
	// Getenv reads an environment variable. Defaults to os.Getenv.
	Getenv func(string) string
	// Keychain reads the OS secret store. Defaults to the platform command.
	Keychain func(provider string) (string, bool)
}

// defaultKeyLookup uses the process environment and the OS secret store.
func defaultKeyLookup() KeyLookup {
	return KeyLookup{Getenv: os.Getenv, Keychain: keychainGet}
}

// Resolve returns the key and where it came from. Environment variables win,
// then the OS keychain, then plaintext config. A plaintext key is used last so
// an existing setup keeps working, and the source lets the caller warn.
func (l KeyLookup) Resolve(provider, configKey string, envs []string) (string, KeySource) {
	getenv := l.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	for _, env := range append([]string{genericKeyEnv}, envs...) {
		if v := strings.TrimSpace(getenv(env)); v != "" {
			return v, KeySourceEnv
		}
	}
	if l.Keychain != nil && provider != "" {
		if v, ok := l.Keychain(provider); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), KeySourceKeychain
		}
	}
	if configKey != "" {
		return configKey, KeySourceConfig
	}
	return "", KeySourceNone
}

// keychainService is the keychain service name shared by get and set.
const keychainService = "teammate-llm"

// keychainGet reads a key from the OS secret store.
func keychainGet(provider string) (string, bool) {
	name, args := keychainGetCommand(provider)
	if name == "" {
		return "", false
	}
	output, err := exec.Command(name, args...).Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(output)), true
}

// keychainGetCommand returns the platform command that reads a key.
func keychainGetCommand(provider string) (string, []string) {
	switch runtime.GOOS {
	case "darwin":
		return "security", []string{"find-generic-password", "-s", keychainService, "-a", provider, "-w"}
	case "linux":
		return "secret-tool", []string{"lookup", "service", keychainService, "account", provider}
	default:
		return "", nil
	}
}

// KeychainSet stores a provider key in the OS secret store. The key is passed
// on stdin or argv as the platform requires and is never written to config.
func KeychainSet(provider, key string) error {
	name, args, stdin := keychainSetCommand(provider, key)
	if name == "" {
		return errKeychainUnsupported
	}
	cmd := exec.Command(name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	return cmd.Run()
}

// KeychainDelete removes a provider key from the OS secret store.
func KeychainDelete(provider string) error {
	name, args := keychainDeleteCommand(provider)
	if name == "" {
		return errKeychainUnsupported
	}
	return exec.Command(name, args...).Run()
}

// keychainSetCommand returns the platform command that stores a key.
func keychainSetCommand(provider, key string) (string, []string, string) {
	return keychainSetCommandFor(runtime.GOOS, provider, key)
}

// keychainSetCommandFor returns the command that stores a key on goos. Linux
// passes the key on stdin; darwin must pass it as an argument because
// security(1) has no documented stdin password input, which makes it briefly
// visible in the process list. The third value is the stdin payload.
func keychainSetCommandFor(goos, provider, key string) (string, []string, string) {
	switch goos {
	case "darwin":
		return "security", []string{"add-generic-password", "-U", "-s", keychainService, "-a", provider, "-w", key}, ""
	case "linux":
		return "secret-tool", []string{"store", "--label", "TeamMate " + provider, "service", keychainService, "account", provider}, key
	default:
		return "", nil, ""
	}
}

// keychainDeleteCommand returns the platform command that removes a key.
func keychainDeleteCommand(provider string) (string, []string) {
	switch runtime.GOOS {
	case "darwin":
		return "security", []string{"delete-generic-password", "-s", keychainService, "-a", provider}
	case "linux":
		return "secret-tool", []string{"clear", "service", keychainService, "account", provider}
	default:
		return "", nil
	}
}

// ProviderKeyEnvs returns the standard environment variables for a provider.
func ProviderKeyEnvs(provider string) []string {
	preset, ok := providerPresets[provider]
	if !ok {
		return nil
	}
	return preset.keyEnvs
}

// ResolveKey reports the key and its source for a provider using the real
// environment and OS keychain.
func ResolveKey(provider, configKey string) (string, KeySource) {
	return defaultKeyLookup().Resolve(provider, configKey, ProviderKeyEnvs(provider))
}
