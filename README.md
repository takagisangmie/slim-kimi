# slim-kimi

[简体中文](README.zh-CN.md) · 2.10.1-slim.1 · MIT

An independent terminal coding agent with a clean-room prompt and 27 built-in tools. One executable handles the conversation, file changes, background jobs and local session history. It uses the Go standard library with CGO disabled. There are no analytics, vendor sign-in, update checks or built-in content policy prompts. Model calls go directly to the endpoint you select.

## Start a session

Download the binary for your system and check it against `SHA256SUMS.txt`. On Unix, mark it executable with `chmod +x`. Run it from your project. The following shell example uses a local OpenAI-compatible server. Substitute a model served there.

```sh
slim-kimi --version
slim-kimi --provider openai --base-url http://127.0.0.1:8000/v1 --model local-model --plan
slim-kimi --provider openai --base-url http://127.0.0.1:8000/v1 --model local-model \
  --permission deny --output-format stream-json -p 'Explain the tests in @README.md'
```

For a keyed service, supply an environment variable or enter the key at the hidden prompt. Replace the example URL and model first. Piped keys are accepted on standard input.

```sh
slim-kimi auth login --global --provider openai --base-url https://gateway.example/v1 -m deepseek/deepseek-v4.1-flash
slim-kimi auth status --global
slim-kimi -p 'Review @"spaces 中文.txt" and @diagram.png'
slim-kimi -c
slim-kimi auth logout --global
```

| `--provider` | Route | Key |
|---|---|---|
| `openai` | `/v1/chat/completions`, including compatible DeepSeek, Moonshot, OpenRouter and vLLM services | `OPENAI_API_KEY` |
| `anthropic` | `/v1/messages`, `x-api-key` and ephemeral cache markers on system, last tool and latest user block | `ANTHROPIC_API_KEY` |
| `responses` | `/v1/responses`, `store=false` | `OPENAI_API_KEY` |

Set `KIMI_BASE_URL` explicitly when using `KIMI_API_KEY` as the fallback key. No Kimi service URL is built in. The client also accepts provider-specific `OPENAI_BASE_URL` and `ANTHROPIC_BASE_URL`. A service root, a `/v1` prefix or the complete route works. Use `--model` or `KIMI_MODEL` to select your deployment. The output limit defaults to 32768, adjustable by `--max-tokens` or `KIMI_MAX_TOKENS`. Requests time out after 600 seconds. HTTP 400 fails immediately. A length cutoff can trigger up to two continuations per turn.

## Work interactively or in scripts

- `--cwd DIR` sets the workspace. `-w [NAME]` creates a sibling Git worktree and branch using installed Git. Use `-p` or `--print` for a single prompt, or leave its value empty to read stdin. Choose `--output-format text|json|stream-json`. The last form emits request observations, assistant messages, tool results and a final result as JSON lines.
- Use ↑/↓ for history, Tab for slash commands or file paths, and bracketed paste for multiple lines. Windows also checks queued ConPTY input. Quoted `@` paths allow spaces. JPEG, PNG, GIF and WebP bytes are sent to the selected model and omitted from saved context.
- `/help` and unknown slash commands stay local. `/model NAME` and `/plan on|off` persist across `-c` / `--continue` and `-S ID` / `--session ID`. `/fork` copies the current state to a new session. `/undo` restores the preceding turn and the original bytes of files changed by Write or Edit. It prechecks for external edits. Shell commands, MCP actions and newly created directories cannot be rolled back. Up to 12 checkpoints are kept.
- `slim-kimi acp` accepts newline-delimited JSON-RPC on stdio. It implements initialize, session/new, session/load and text session/prompt with session/update. Choose the workspace at startup with `--cwd`. No interactive approval UI runs in ACP or print mode.

## Privacy and permissions

Choose `--permission ask` (default), `allow` or `deny`. Read-only local inspection remains available. Actions such as writes, shell execution, FetchURL and MCP calls require approval in ask mode. Answer `y` once, `s` for this tool, `e` for all tools in this process or `n` to deny. Unattended ask mode declines actions requiring consent. Planning further restricts mutations until explicitly exited.

Built-in file operations check workspace paths, reject links and protected paths, and detect stale reads before overwriting files. Shell commands start in the workspace. **Approved shells and MCP servers run with your OS permissions** and can reach other paths or networks. Only connect trusted servers. API keys and known secrets are redacted, and sensitive environment names are stripped from child processes. FetchURL checks DNS results and redirects and blocks private destinations by default. `--allow-private-fetch` relaxes that check.

Local login stores `.slim-kimi/auth.json` under the workspace. Exclude this directory from version control. `--global` uses the home directory. Credential files use a user-only protected Windows DACL or Unix mode 0600 in a 0700 directory. Logout clears the selected file. Environment keys remain active. Sessions in `~/.slim-kimi/sessions` contain `state.json` and `wire.jsonl`, including conversation data and potentially sensitive file backups. Protect these as you would the workspace. `SLIM_KIMI_HOME` overrides the home used for configuration and storage.

## Configuration and extensions

The lightweight reader accepts simple scalar settings at the top level or under `[slim-kimi]` in `~/.kimi-code/config.toml`. Supported names include `provider`, `base_url`, `model`, `permission`, `max_tokens` and `context_window`. Workspace `.kimi-code/config.json` can set model and token budgets or request deny. It cannot redirect environment credentials or grant permission. Explicit flags take priority over environment and configuration.

Rules are loaded from `~/.kimi-code/AGENTS.md` and `~/.agents/AGENTS.md`, then `.kimi-code/AGENTS.md` and `AGENTS.md` (fallback `agents.md`) from Git root through the workspace. Changed rules are sent as workspace context on the next turn. Skills use `.kimi-code/skills/NAME/SKILL.md` or `.agents/skills/NAME/SKILL.md` under the workspace or home. Use `/skills` to list them.

Pass an explicit `--mcp-config servers.json` to start trusted servers. HTTP requires a session ID at initialization, JSON or SSE replies and HTTP 202 for notifications. An expired session or stdio EOF gets one reconnect and call replay. Consider this when using non-idempotent tools.

```json
{"mcpServers":{"local":{"command":"my-server","args":["--stdio"]},"remote":{"url":"https://tools.example/mcp"}}}
```

## Execution details

- Read leases run together. FIFO write barriers prevent later readers overtaking queued mutations. Bash uses PowerShell 7, Windows PowerShell 5.1 with UTF-8, or cmd on Windows. Unix uses Bash without profiles or sh. Foreground timeouts in seconds return a background task ID. `/tasks` lists jobs. Exit stops jobs via Windows Job Objects or Unix process groups.
- Agent and AgentSwarm delegate read-only workspace investigations, with up to four simultaneous swarm workers. Goals support model-step, time and token budgets. Five-field cron schedules run while the interactive client is waiting for input. They use local time with numeric lists, ranges and steps. No background daemon runs.
- `/cost` shows usage, current hashes and the latest cache break. The local detector checks for a drop below 95% of the prior request and more than 2000 cached tokens lost. It compares system, tools and prior history hashes. A stable prefix alone cannot establish why a provider evicted data.
- `/compact` runs head-tail-v1. Automatic compaction estimates tokens at three serialized bytes each and uses the smaller of 85% of the context and the context minus 50000 tokens, falling back to 85% for small contexts. The original request gets up to 2000 bytes, recent exchanges take priority and middle messages become an extractive summary. Orphan tool blocks are removed. Identical calls warn at 3, 5, 8 and 12 and stop on 13.

## Build and verify

Go 1.24+ is required to build. Unix and ordinary Go builds have a built-in search implementation.

```sh
export CGO_ENABLED=0
go vet ./...
go test -count=1 ./...
go build -trimpath -o bin/slim-kimi ./cmd/slim-kimi
```

On Windows, use PowerShell to fetch the pinned ripgrep archive, check both SHA-256 hashes, pack the PE overlay and verify all targets.

```powershell
.\scripts\fetch-rg.ps1
.\scripts\build-standalone.ps1
.\scripts\verify.ps1
.\bin\slim-kimi.exe --version
```

The Windows binary validates the overlay and extracted cache before running ripgrep on small searches. Large trees, unavailable payloads and `KIMI_DISABLE_EMBEDDED_RG=1` use Go search. Tests use local fixtures and include a source and binary endpoint scan. CI runs native tests on Windows, Linux and macOS. A `v*` tag publishes Linux and macOS amd64/arm64 binaries, Windows amd64 and `SHA256SUMS.txt`. See [third-party notices](THIRD_PARTY_NOTICES.md) and [license](LICENSE).
