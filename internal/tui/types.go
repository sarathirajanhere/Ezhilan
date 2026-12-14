package tui

import (
	"time"

	"ezhilan/internal/providers"
)

// responseMsg is sent when the provider returns a response.
type responseMsg struct {
	text         string
	toolCalls    []providers.ToolCall
	inputTokens  int
	outputTokens int
	err          error
}

// tickMsg is sent periodically for UI refreshes (cursor blink, etc.).
type tickMsg struct {
	time time.Time
}
