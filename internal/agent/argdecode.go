package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// decodeArgs decodes a tool call's arguments into dst, rejecting keys the tool
// does not implement and required keys that are missing or blank. accepted is
// the full key list in wire order; every error repeats it so the model can
// correct the call instead of resending the same unfiltered request.
func decodeArgs(args json.RawMessage, dst any, accepted, required []string) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(args, &raw); err != nil {
		return fmt.Errorf("parse args: %w", err)
	}

	allowed := make(map[string]bool, len(accepted))
	for _, key := range accepted {
		allowed[key] = true
	}

	var unknown []string
	for key := range raw {
		if !allowed[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("unknown argument %q; accepted: %s", unknown[0], strings.Join(accepted, ", "))
	}

	for _, key := range required {
		if isBlankJSONArg(raw[key]) {
			return fmt.Errorf("missing required argument %q; accepted: %s", key, strings.Join(accepted, ", "))
		}
	}

	if err := json.Unmarshal(args, dst); err != nil {
		return fmt.Errorf("parse args: %w", err)
	}
	return nil
}

// isBlankJSONArg reports whether a raw argument is absent, null, or an empty
// string. A required key with no usable value is a schema error, not a call
// the tool should guess at.
func isBlankJSONArg(raw json.RawMessage) bool {
	value := bytes.TrimSpace(raw)
	return len(value) == 0 || bytes.Equal(value, []byte("null")) || bytes.Equal(value, []byte(`""`))
}
