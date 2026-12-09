package llm

import "errors"

// errKeychainUnsupported means the platform has no supported secret store.
var errKeychainUnsupported = errors.New("no OS keychain integration on this platform; set TEAMMATE_API_KEY instead")
