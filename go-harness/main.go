package main

import (
	"bufio"
	"fmt"
	openRouter "go-harness/open-router"
	"io"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		fmt.Println("Error loading .env file")
	}
	fmt.Println("Welcome. Type /exit to quit.")
	client := openRouter.NewClient()
	messages := []openRouter.RequestMessage{
		{Role: "system", Content: "You are a helpful assistant."},
	}
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("Enter your prompt: ")
		var prompt string
		prompt, err = reader.ReadString('\n')
		prompt = strings.TrimSpace(prompt)
		if prompt == "" {
			continue
		}
		if err == io.EOF || strings.ToLower(prompt) == "/exit" {
			break
		}
		fmt.Print("AI: ")
		messages = append(messages, openRouter.RequestMessage{Role: "user", Content: prompt})
		messages, err = runAgent(client, messages)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
		}
	}
}
