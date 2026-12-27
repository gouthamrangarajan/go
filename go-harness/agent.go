package main

import (
	"fmt"
	openRouter "go-harness/open-router"
	"os"
	"strconv"
)

func runAgent(client *openRouter.Client, messages []openRouter.RequestMessage) ([]openRouter.RequestMessage, error) {
	maxSteps := 10
	if envMax := os.Getenv("AGENT_MAX_STEPS"); envMax != "" {
		if val, err := strconv.Atoi(envMax); err == nil && val > 0 {
			maxSteps = val
		}
	}

	for step := 0; step < maxSteps; step++ {
		reply, err := client.CreateChatCompletion(openRouter.CompletionsRequest{Messages: messages}, toolDefs())
		if err != nil {
			return messages, fmt.Errorf("API error: %w", err)
		}
		if len(reply.Choices) == 0 {
			fmt.Printf("No choices returned from API, continuing...\n")
			continue
		}
		choice := reply.Choices[0]
		messages = append(messages, openRouter.RequestMessage{
			Role:       choice.Message.Role,
			Content:    choice.Message.Content,
			ToolCalls:  choice.Message.ToolCalls,
			ToolCallID: choice.Message.ToolCallID,
		})

		if len(choice.Message.ToolCalls) == 0 {
			fmt.Printf("\nAI: %s\n", choice.Message.Content)
			return messages, nil
		}

		for _, call := range choice.Message.ToolCalls {
			fmt.Printf("[tool] %s %s\n", call.Function.Name, call.Function.Arguments)
			result := executeTool(call)
			messages = append(messages, openRouter.RequestMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    result,
			})
		}
	}

	// Max steps reached: call OpenRouter once more sharing whatever collected so far without tools
	reply, err := client.CreateChatCompletion(openRouter.CompletionsRequest{Messages: messages}, nil)
	if err != nil {
		return messages, fmt.Errorf("stopped: max %d steps reached, and final API call failed: %w", maxSteps, err)
	}

	if len(reply.Choices) > 0 {
		choice := reply.Choices[0]
		messages = append(messages, openRouter.RequestMessage{
			Role:       choice.Message.Role,
			Content:    choice.Message.Content,
			ToolCalls:  choice.Message.ToolCalls,
			ToolCallID: choice.Message.ToolCallID,
		})
		fmt.Printf("\nAI: %s\n", choice.Message.Content)
	}

	fmt.Printf("\n[warning: max %d steps reached]\n", maxSteps)
	return messages, nil
}
