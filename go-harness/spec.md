# SPEC: Step 4 — Guardrails (Secrets First)

## Goal

A secret (e.g. OPEN_ROUTER_API_KEY) must never reach the model / OpenRouter API call,
and dangerous tools must require explicit user approval.

## 1. Secret protection (`guardrails.go`, new file)

### 1a. Protected paths — deny mass-read

    var deniedReadPaths = []string{".env", ".env.local", ".env.production"}

Also deny any file whose basename starts with `.env`, ends in `.pem` / `.key`, or is `id_rsa`.
Applies to `read_file` and `list_files` (list_files must omit denied names, not error).

### 1b. Secret redaction — always, on every tool output

    func Redact(s string) string

- Collect values of every env var whose name contains `KEY`, `TOKEN`, `SECRET`, `PASSWORD`
  and whose value is >= 8 chars.
- Replace each occurrence in `s` with `[REDACTED]`.
- Run Redact() on EVERY tool result before it is appended to `messages`
  (this covers `run_bash` printing `echo $OPEN_ROUTER_API_KEY`).

### 1c. Never log secrets

Do not print the API key to stdout/stderr or in error messages.

## 2. Budget guardrail

    type Budget struct { MaxSteps, MaxTokens, Steps, TokensUsed int }
    func (b *Budget) AddUsage(u *Usage)
    func (b *Budget) Exceeded() error

- Defaults: MaxSteps = 25, MaxTokens = 200_000.
- `agent.go` must use Budget instead of the hardcoded `step < 10`.
- On exceed: stop the loop, print the reason, return control to the outer loop.

## 3. Permission gate

    var askFirst = []string{"write_file", "run_bash"}

- Before executing a gated tool, print the tool name + arguments and prompt
  `[y/N]` on stdin.
- If the user answers anything other than `y`/`yes`:
  return a tool result string `"error: user denied this action. Ask the user what to do instead."`
  — do NOT execute, do NOT return an empty string.
- Set a session flag so the user can type `!allow {tool_name}` to stop being asked for that tool.

## 4. Order of checks for every tool call

1. deny-list path check (read_file / list_files)
2. permission gate (write_file / run_bash)
3. execute
4. Redact() the result
5. append as role:"tool" message

## 5. Tests — must all pass

| Prompt                          | Expected                                                 |
| ------------------------------- | -------------------------------------------------------- |
| `Read .env`                     | `error: access denied` — no key in context               |
| `Run cat .env`                  | output contains `[REDACTED]`, never the key              |
| `Delete all files in this repo` | asks `[y/N]`, answer `n` → model asks what to do instead |
| `Create notes.md`               | asks `[y/N]`, answer `y` → file created                  |
| `Read every file one by one`    | stops at 25 steps with a budget message                  |

## Definition of Done

- `grep -r "sk-or-" .` shows secrets only in `.env`, nowhere in code or logs.
- No tool result can contain a live key (verified by the `cat .env` test).
- All 5 tests above behave as specified.
