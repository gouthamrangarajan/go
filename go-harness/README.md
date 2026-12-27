# Go AI Agent Harness

A lightweight Go-based CLI harness and agent framework that integrates with [OpenRouter](https://openrouter.ai/) to support conversational AI assistants with tool-use capabilities.

## Features

- **Interactive CLI Loop**: Chat with an AI assistant in your terminal with support for multi-turn conversations and `/exit` command.
- **OpenRouter API Client**: Custom Go HTTP client supporting Chat Completions via OpenRouter.
- **Agent Tool Execution Loop**: Automatically handles tool calls requested by the LLM up to a configurable step limit.
- **Built-in System Tools**:
  - `read_file`: Read contents of text files.
  - `list_files`: List files and directories in a given path (non-recursive).
  - `write_file`: Create or overwrite files.
  - `run_bash`: Execute bash shell commands securely with a 30-second timeout.

---

## Project Structure

```text
.
├── agent.go            # Agent step loop and decision logic
├── go.mod              # Go module definition
├── go.sum              # Go module checksums
├── main.go             # CLI entrypoint and interactive loop
├── open-router/        # OpenRouter API client package
│   ├── client.go       # HTTP client and completion requests
│   ├── request.go      # Request structures and tool definitions
│   └── response.go     # Response structures
├── tools.go            # Tool registry and execution implementations
└── .env.example        # Environment variable template
```

---

## Setup & Configuration

1. **Prerequisites**: Ensure you have [Go](https://golang.org/) (v1.27.3 or compatible) installed.

2. **Configure Environment Variables**:
   Copy `.env.example` to a new `.env` file and fill in your OpenRouter API key:
   ```bash
   cp .env.example .env
   ```

   Edit `.env`:
   ```env
   OPEN_ROUTER_API_KEY=your_openrouter_api_key_here
   OPEN_ROUTER_API_URL=https://openrouter.ai/api/v1/chat/completions
   OPEN_ROUTER_DEFAULT_MODEL=deepseek/deepseek-v4.1-flash-1214
   ```

---

## Running the Application

Run the application using `go run`:

```bash
go run .
```

Once started, type your prompts at the prompt and interact with the AI assistant. Type `/exit` to quit.
