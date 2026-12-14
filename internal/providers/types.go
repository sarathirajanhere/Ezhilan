package providers

// Message is a single turn in a conversation.
type Message struct {
	Role       string `json:"role"`    // system, user, assistant, tool
	Content    string `json:"content"`
	ToolCallID string `json:"tool_call_id,omitempty"`
}

// ToolDef describes a callable tool the model may invoke.
type ToolDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Parameters is a JSON Schema object describing the tool's arguments.
	Parameters string `json:"parameters"`
}

// ToolCall is a request from the model to invoke a tool.
type ToolCall struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Arguments  string `json:"arguments"`
}

// ToolCallResult is the outcome of executing a tool, sent back to the model.
type ToolCallResult struct {
	ToolCallID string `json:"tool_call_id"`
	Name       string `json:"name"`
	Result     string `json:"result"`
	Error      string `json:"error,omitempty"`
}

// ChatOptions carries generation parameters shared across providers.
type ChatOptions struct {
	Model       string
	Temperature float64
	MaxTokens   int
	System      string // injected as system message where supported
	Tools       []ToolDef
}

// ChatResult is the model's response: text, tool calls, or both.
type ChatResult struct {
	Text         string
	ToolCalls    []ToolCall
	InputTokens  int
	OutputTokens int
}
