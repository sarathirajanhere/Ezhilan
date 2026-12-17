package server

import (
	"crypto/rand"
	"fmt"
)

// InviteCode management helpers are in store.go.
// This file holds code-generation utilities shared across the server.

// GenerateInviteCode creates a short, human-readable, single-use invite code.
// Format: 8 alphanumeric chars (excluding ambiguous 0/O/1/I/L).
func GenerateInviteCode() (string, error) {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b), nil
}

// ensure fmt is used
var _ = fmt.Sprintf
