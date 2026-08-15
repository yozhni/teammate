// Package types provides shared types used across TeamMate packages.
// Placing shared types here avoids import cycles between packages.
package types

// Message represents a chat message with role and content.
// Role should be "system", "user", or "assistant".
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
