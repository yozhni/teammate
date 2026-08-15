package index

import "github.com/yozhni/teammate/internal/types"

// Message is a re-export of types.Message for convenience.
// Both index and llm packages use this type, so it lives in internal/types
// to avoid import cycles.
type Message = types.Message
