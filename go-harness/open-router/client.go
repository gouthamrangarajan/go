package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type Client struct {
	Url          string
	DefaultModel string
	Key          string
}

func NewClient() *Client {
	return &Client{
		Url:          os.Getenv("OPEN_ROUTER_API_URL"),
		DefaultModel: os.Getenv("OPEN_ROUTER_DEFAULT_MODEL"),
		Key:          os.Getenv("OPEN_ROUTER_API_KEY"),
	}
}

func (c *Client) CreateChatCompletion(aiRequest CompletionsRequest, tools []ToolDef) (CompletionsResponse, error) {
	aiRequest.Model = c.DefaultModel
	aiRequest.Tools = tools

	if aiRequest.Stream {
		return CompletionsResponse{}, fmt.Errorf("streaming not implemented yet")
	}

	aiRequestBytes, err := json.Marshal(aiRequest)
	if err != nil {
		return CompletionsResponse{}, fmt.Errorf("error marshaling request: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	httpRequest, err := http.NewRequestWithContext(ctx, "POST", c.Url, bytes.NewBuffer(aiRequestBytes))
	if err != nil {
		return CompletionsResponse{}, fmt.Errorf("error creating HTTP request: %w", err)
	}
	httpRequest.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.Key))
	httpRequest.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	response, err := client.Do(httpRequest)
	if err != nil {
		return CompletionsResponse{}, fmt.Errorf("error making HTTP request: %w", err)
	}
	defer response.Body.Close()

	respBody, err := io.ReadAll(response.Body)
	if err != nil {
		return CompletionsResponse{}, fmt.Errorf("error reading response body: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return CompletionsResponse{}, fmt.Errorf("API call failed with status code %d: %s", response.StatusCode, string(respBody))
	}

	var nonStreamResponse CompletionsResponse
	if err := json.Unmarshal(respBody, &nonStreamResponse); err != nil {
		return CompletionsResponse{}, fmt.Errorf("error unmarshaling response: %w", err)
	}

	if len(nonStreamResponse.Choices) == 0 {
		return CompletionsResponse{}, fmt.Errorf("no choices in non-streaming response")
	}
	// fmt.Printf("Model Used: %s\n", nonStreamResponse.Model)
	return nonStreamResponse, nil
}
