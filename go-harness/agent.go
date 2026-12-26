package main

import (
	"fmt"
	openRouter "go-harness/open-router"
)

func runAgent(client *openRouter.Client, messages []openRouter.RequestMessage) ([]openRouter.RequestMessage, error) {
	for step := 0; step < 10; step++ {
		channel := make(chan openRouter.CompletionsResponse)
		go client.CreateChatCompletion(openRouter.CompletionsRequest{Messages: messages}, toolDefs(), channel)

		reply := <-channel

		messages = append(messages, openRouter.RequestMessage{Role: reply.Choices[0].Message.Role, Content: reply.Choices[0].Message.Content,
			ToolCalls: reply.Choices[0].Message.ToolCalls, ToolCallID: reply.Choices[0].Message.ToolCallID})

		if len(reply.Choices[0].Message.ToolCalls) == 0 {
			fmt.Printf("\nAI: %s\n", reply.Choices[0].Message.Content)
			return messages, nil
		}

		for _, call := range reply.Choices[0].Message.ToolCalls {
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
