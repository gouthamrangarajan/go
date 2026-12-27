package main

import (
	"fmt"
	openRouter "go-harness/open-router"
)

func runAgent(client *openRouter.Client, messages []openRouter.RequestMessage) ([]openRouter.RequestMessage, error) {
	for step := 0; step < 10; step++ {
		reply, err := client.CreateChatCompletion(openRouter.CompletionsRequest{Messages: messages}, toolDefs())
		if err != nil {
			return messages, fmt.Errorf("API error: %w", err)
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
	return messages, fmt.Errorf("stopped: max 10 steps")
}
