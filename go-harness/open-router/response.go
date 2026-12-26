package openrouter

type CompletionsResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Role       string     `json:"role"`
			Content    string     `json:"content"`
			ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
			ToolCallID string     `json:"tool_call_id,omitempty"`
			Images     []struct {
				Type     string `json:"type,omitempty"`
				ImageUrl struct {
					Url string `json:"url,omitempty"`
				} `json:"image_url,omitempty"`
			} `json:"images,omitempty"`
		} `json:"message"`
	} `json:"choices"`
}
