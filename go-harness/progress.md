# Progress

Stack: Go + OpenRouter (chat/completions), no SDK
Model: deepseek/deepseek-v4.1-flash-1214
Note: unset stale MODEL env var in shell if wrong model shows up

## Done

- Step 1: Outer REPL loop in main.go, /exit, /clear
- Step 2: Inner agent loop in agent.go + read_file
- Step 3: Tool registry in tools.go: read_file, list_files, write_file, run_bash
- Fix: rollback messages[:prev] on API error (prevents 403 poisoned history loop)

## Structure

- main.go
- agent.go
- tools.go
- open-router/client.go, request.go, response.go
- SPEC.md (secrets protection)

## Next

1. Implement SPEC.md: block .env reads, redact secrets before API call
2. Step 4 Guardrails: budget + [y/n] gate for write_file/run_bash
3. Step 5 Context: truncation, token logging, compaction
