package providers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// anthropicTool defines a tool in Anthropic's tool-use schema.
type anthropicTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema string `json:"input_schema"`
}

// anthropicToolUse represents one tool_use block in an Anthropic response.
type anthropicToolUse struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Input     string `json:"input"`
}

// anthropicToolResult represents a tool result block sent back to Anthropic.
type anthropicToolResult struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	Error     string `json:"error,omitempty"`
}

// anthropicMessage matches the Anthropic Messages API message schema.
type anthropicMessage struct {
	Role    string `json:"role"`    // user, assistant
	Content string `json:"content"`
}

// anthropicRequest matches the Anthropic /v1/messages body.
type anthropicRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens"`
	Temperature float64            `json:"temperature,omitempty"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Tools       []anthropicTool    `json:"tools,omitempty"`
	ToolChoice  interface{}        `json:"tool_choice,omitempty"`
}

// anthropicResponse matches the Anthropic response body.
type anthropicResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Role    string `json:"role"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
		// tool_use fields
		ID        string `json:"id,omitempty"`
		Name      string `json:"name,omitempty"`
		Input     string `json:"input,omitempty"`
	} `json:"content"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// Anthropic is the Anthropic Messages API provider.
type Anthropic struct {
	apiKey  string
	http    *http.Client
}

// NewAnthropic creates an Anthropic provider.
// The API key is read from ANTHROPIC_API_KEY unless apiKey is provided.
func NewAnthropic(apiKey string) *Anthropic {
	if apiKey == "" {
		apiKey = os.Getenv("ANTHROPIC_API_KEY")
	}
	return &Anthropic{
		apiKey: apiKey,
		http:   &http.Client{},
	}
}

// Name returns the provider name.
func (p *Anthropic) Name() string {
	return "anthropic"
}

// Chat sends a conversation to the Anthropic Messages API.
func (p *Anthropic) Chat(messages []Message, opts ChatOptions) (ChatResult, error) {
	if p.apiKey == "" {
		return ChatResult{}, fmt.Errorf("anthropic: no API key set (ANTHROPIC_API_KEY)")
	}

	// Anthropic doesn't accept a system role in messages; use top-level system.
	amsgs := make([]anthropicMessage, 0, len(messages))
	for _, m := range messages {
		if m.Role == "system" {
			continue // handled via opts.System / top-level system field
		}
		amsgs = append(amsgs, anthropicMessage{Role: m.Role, Content: m.Content})
	}

	var tools []anthropicTool
	for _, td := range opts.Tools {
		tools = append(tools, anthropicTool{
			Name:        td.Name,
			Description: td.Description,
			InputSchema: td.Parameters,
		})
	}

	body := anthropicRequest{
		Model:       opts.Model,
		MaxTokens:   opts.MaxTokens,
		Temperature: opts.Temperature,
		System:      opts.System,
		Messages:    amsgs,
		Tools:       tools,
	}
	if body.MaxTokens == 0 {
		body.MaxTokens = 4096 // Anthropic requires max_tokens
	}
	if len(tools) > 0 {
		body.ToolChoice = map[string]string{"type": "required"}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return ChatResult{}, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return ChatResult{}, fmt.Errorf("anthropic: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.http.Do(req)
	if err != nil {
		return ChatResult{}, fmt.Errorf("anthropic: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return ChatResult{}, fmt.Errorf("anthropic: read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResult{}, fmt.Errorf("anthropic: HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed anthropicResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ChatResult{}, fmt.Errorf("anthropic: unmarshal response: %w", err)
	}

	var text strings.Builder
	var toolCalls []ToolCall
	for _, c := range parsed.Content {
		switch c.Type {
		case "text":
			text.WriteString(c.Text)
		case "tool_use":
			toolCalls = append(toolCalls, ToolCall{
				ID:        c.ID,
				Name:      c.Name,
				Arguments: c.Input,
			})
		}
	}

	return ChatResult{
		Text:         text.String(),
		ToolCalls:    toolCalls,
		InputTokens:  parsed.Usage.InputTokens,
		OutputTokens: parsed.Usage.OutputTokens,
	}, nil
}
