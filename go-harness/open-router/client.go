package openrouter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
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
func (c *Client) CreateChatCompletion(aiRequest CompletionsRequest, tools []ToolDef, channel chan<- CompletionsResponse) {
	defer close(channel)
	aiRequest.Model = c.DefaultModel
	aiRequest.Tools = tools
	defaultVal := CompletionsResponse{}
	aiRequestBytes, err := json.Marshal(aiRequest)
	// fmt.Printf("OpenRouter Request:%v\n", string(aiRequestBytes))
	if err != nil {
		fmt.Printf("Error marshaling request: %v\n", err.Error())
		channel <- defaultVal
		return
	}
	client := &http.Client{}
	httpRequest, err := http.NewRequest("POST", c.Url, bytes.NewBuffer(aiRequestBytes))
	if err != nil {
		fmt.Printf("Error creating HTTP request: %v\n", err.Error())
		channel <- defaultVal
		return
	}
	httpRequest.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.Key))
	httpRequest.Header.Set("Content-Type", "application/json")
	response, err := client.Do(httpRequest)
	if err != nil {
		fmt.Printf("Error making HTTP request: %v\n", err.Error())
		channel <- defaultVal
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		fmt.Printf("Error in making openrouter message api call: received status code %d\n", response.StatusCode)
		respBody, err := io.ReadAll(response.Body)
		if err == nil {
			fmt.Printf("Error in making openrouter message api call %v\n", string(respBody))
		}
		channel <- defaultVal
		return
	}
	if aiRequest.Stream == false {
		respBody, err := io.ReadAll(response.Body)
		// fmt.Printf("Non-streaming response body OpenRouter API call: %s\n", string(respBody))
		if err != nil {
			fmt.Printf("Error reading non-streaming response body OpenRouter API call: %v\n", err.Error())
			channel <- defaultVal
			return
		}
		var nonStreamResponse CompletionsResponse
		err = json.Unmarshal(respBody, &nonStreamResponse)
		if err != nil {
			fmt.Printf("Error unmarshaling non-streaming response OpenRouter API call: %v\n", err.Error())
			channel <- defaultVal
			return
		}
		if len(nonStreamResponse.Choices) > 0 {
			channel <- nonStreamResponse
			return
		} else {
			fmt.Printf("No choices in non-streaming response OpenRouter API call\n")
			channel <- defaultVal
			return
		}
	}
	panic("Streaming not implemented yet")
}
