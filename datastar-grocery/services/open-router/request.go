package openrouter

type OpenRouterRequest struct {
	Model    string                     `json:"model"`
	Messages []OpenRouterRequestMessage `json:"messages"`
}

type OpenRouterRequestMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
