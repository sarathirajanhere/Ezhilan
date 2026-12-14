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

// openaiTool defines a tool in OpenAI's function-calling schema.
type openaiTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  string `json:"parameters"`
	} `json:"function"`
}

// openaiToolCall represents one tool_call in an OpenAI response.
type openaiToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// openaiChatCompletionRequest matches the OpenAI /v1/chat/completions body.
type openaiChatCompletionRequest struct {
	Model       string            `json:"model"`
	Messages    []Message         `json:"messages"`
	Temperature float64           `json:"temperature,omitempty"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	Stream      bool              `json:"stream"`
	Tools       []openaiTool      `json:"tools,omitempty"`
	ToolChoice  interface{}       `json:"tool_choice,omitempty"`
}

// openaiChatCompletionResponse matches the OpenAI response body.
type openaiChatCompletionResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Choices []struct {
		Index        int             `json:"index"`
		Message      Message         `json:"message"`
		ToolCalls    []openaiToolCall `json:"tool_calls,omitempty"`
		FinishReason string          `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// OpenAI is an OpenAI-compatible chat provider.
// Works with OpenAI, OpenRouter, Ollama, vLLM, and any endpoint
// implementing the /v1/chat/completions schema.
type OpenAI struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// NewOpenAI creates an OpenAI-compatible provider.
// baseURL defaults to https://api.openai.com/v1 if empty.
// The API key is read from OPENAI_API_KEY unless apiKey is provided.
func NewOpenAI(baseURL, apiKey string) *OpenAI {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if apiKey == "" {
		apiKey = os.Getenv("OPENAI_API_KEY")
	}
	return &OpenAI{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{},
	}
}

// Name returns the provider name.
func (p *OpenAI) Name() string {
	return "openai"
}

// Chat sends a conversation to an OpenAI-compatible endpoint.
func (p *OpenAI) Chat(messages []Message, opts ChatOptions) (ChatResult, error) {
	if p.apiKey == "" {
		return ChatResult{}, fmt.Errorf("openai: no API key set (OPENAI_API_KEY)")
	}

	var tools []openaiTool
	for _, td := range opts.Tools {
		tools = append(tools, openaiTool{
			Type: "function",
			Function: struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Parameters  string `json:"parameters"`
			}{
				Name:        td.Name,
				Description: td.Description,
				Parameters:  td.Parameters,
			},
		})
	}

	body := openaiChatCompletionRequest{
		Model:       opts.Model,
		Messages:    messages,
		Temperature: opts.Temperature,
		MaxTokens:   opts.MaxTokens,
		Stream:      false,
		Tools:       tools,
	}
	if len(tools) > 0 {
		body.ToolChoice = "required"
	}
	if opts.System != "" {
		body.Messages = append([]Message{{Role: "system", Content: opts.System}}, body.Messages...)
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return ChatResult{}, fmt.Errorf("openai: marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", p.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return ChatResult{}, fmt.Errorf("openai: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.http.Do(req)
	if err != nil {
		return ChatResult{}, fmt.Errorf("openai: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return ChatResult{}, fmt.Errorf("openai: read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResult{}, fmt.Errorf("openai: HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed openaiChatCompletionResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ChatResult{}, fmt.Errorf("openai: unmarshal response: %w", err)
	}

	if len(parsed.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("openai: no choices returned")
	}

	choice := parsed.Choices[0]

	var toolCalls []ToolCall
	for _, tc := range choice.ToolCalls {
		toolCalls = append(toolCalls, ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}

	return ChatResult{
		Text:         choice.Message.Content,
		ToolCalls:    toolCalls,
		InputTokens:  parsed.Usage.PromptTokens,
		OutputTokens: parsed.Usage.CompletionTokens,
	}, nil
}
