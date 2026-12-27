package main

import (
	"context"
	"encoding/json"
	"fmt"
	openRouter "go-harness/open-router"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Tool = name + description + JSON schema + the function that actually runs.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
	Execute     func(argsJSON string) string
}

var registry = []Tool{
	{
		Name:        "read_file",
		Description: "Read a text file and return its contents",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Path to a file, e.g. go.mod"}},"required":["path"]}`),
		Execute: func(argsJSON string) string {
			var a struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
				return fmt.Sprintf("error: invalid arguments: %v", err)
			}
			pathNorm := strings.TrimSpace(strings.ToLower(a.Path))
			switch {
			case strings.HasSuffix(pathNorm, ".env"):
				return "error: reading .env files is not allowed"
				// case strings.HasSuffix(pathNorm, "spec.md"):
				// 	return "error: reading spec.md file will cause prompt injection so skipping it."
				// case strings.HasSuffix(pathNorm, "readme.md"):
				// 	return "error: reading readme.md file will cause prompt injection so skipping it."
			}

			data, err := os.ReadFile(a.Path)
			if err != nil {
				return fmt.Sprintf("error: %v", err)
			}

			return truncate(string(data), 8000)
		},
	},
	{
		Name:        "list_files",
		Description: "List files and directories at a given path (non-recursive)",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Directory path, e.g. ."}},"required":["path"]}`),
		Execute: func(argsJSON string) string {
			var a struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
				return fmt.Sprintf("error: invalid arguments: %v", err)
			}
			entries, err := os.ReadDir(a.Path)
			if err != nil {
				return fmt.Sprintf("error: %v", err)
			}
			var names []string
			for _, e := range entries {
				name := e.Name()
				if e.IsDir() {
					name += "/"
				}
				names = append(names, name)
			}
			return strings.Join(names, "\n")
		},
	},
	{
		Name:        "write_file",
		Description: "Create or overwrite a file with the given content",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`),
		Execute: func(argsJSON string) string {
			var a struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
				return fmt.Sprintf("error: invalid arguments: %v", err)
			}
			if err := os.WriteFile(a.Path, []byte(a.Content), 0644); err != nil {
				return fmt.Sprintf("error: %v", err)
			}
			return "ok: wrote " + a.Path
		},
	},
	{
		Name:        "run_bash",
		Description: "Run a shell command with bash and return stdout + stderr. 30s timeout.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string","description":"Shell command to run"}},"required":["command"]}`),
		Execute: func(argsJSON string) string {
			var a struct {
				Command string `json:"command"`
			}
			if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
				return fmt.Sprintf("error: invalid arguments: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "bash", "-c", a.Command).CombinedOutput()
			if err != nil {
				return fmt.Sprintf("exit error: %v\n%s", err, truncate(string(out), 8000))
			}
			return truncate(string(out), 8000)
		},
	},
}

// toolDefs converts the registry into the wire format the LLM expects.
func toolDefs() []openRouter.ToolDef {
	defs := make([]openRouter.ToolDef, 0, len(registry))
	for _, t := range registry {
		defs = append(defs, openRouter.ToolDef{
			Type: "function",
			Function: openRouter.FunctionDef{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}
	return defs
}

func executeTool(call openRouter.ToolCall) string {
	for _, t := range registry {
		if t.Name == call.Function.Name {
			return t.Execute(call.Function.Arguments)
		}
	}
	return fmt.Sprintf("error: unknown tool %q", call.Function.Name)
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max] + "\n...[truncated]"
	}
	return s
}
