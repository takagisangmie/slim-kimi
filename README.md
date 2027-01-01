# slim-kimi

[简体中文](README.zh-CN.md) · 2.12.0-slim.1 · MIT

A trimmed, standalone terminal coding agent compiled directly from Moonshot AI's MIT-licensed `kimi-code` TypeScript monorepo (`apps/kimi-code`, `@moonshot-ai/agent-core-v2`, `@moonshot-ai/core`, `@moonshot-ai/acp-server`, and supporting packages) into a self-contained Node.js 24 Single Executable Application (SEA).

Zero telemetry (`@moonshot-ai/kimi-telemetry` neutralized to no-ops; no OTLP/Sentry/analytics), no vendor OAuth sign-in wall when using a direct API key or custom endpoint, no automatic update checks, and no commercial content-policy refusal boilerplate. Mechanical workspace safety (workspace containment, secret redaction, permission modes, CRLF/BOM handling, and process-tree cleanup) is preserved.

## Changes in 2.12.0-slim.1

- Added Chinese interface support in the TUI (choose `简体中文` under `Language` in `/settings`).
- Added an early fullscreen loading input box so text typed during startup is kept and submitted in order.
- Enabled prompt prediction by default in the TUI; configure `[prompt_prediction] enabled = false` in `config.toml` to disable it.
- Unified image and video reading into `Read` for new sessions (older sessions retain `ReadMediaFile` compatibility).
- Replaced forced session lock takeover with cooperative handoff requests, confirmation before stopping another instance's background tasks, and read-only takeover notices.
- `AgentSwarm` now starts a single leader subagent first before staggering remaining launches at a 700 ms cadence to reuse KV prefix cache across first requests.
- Synced upstream 2.12.0 ACP improvements (`/undo` in `slim-kimi acp`, `--agent`/`--agent-file`/`--skills-dir` forwarding, compaction replay & history preservation, approval previews, MCP startup warnings) and core result limiters while keeping all slim-kimi defaults, direct protocols, zero telemetry, and Windows ConPTY/scrolling behavior intact.

## Changes in 2.11.1-slim.1

The main agent now adds subagent launch instructions to the system prompt and `Agent` tool description only for `k3.1-pro` and `k3.1-pro-highspeed`. Other models receive shorter prompts. Switching back to a model restores its original request prefix for cache reuse.

## Changes in 2.11.0-slim.1

- `TaskOutput` can wait for background work and return only new output. `TaskList` shows durations and task details. Existing sessions that used `WaitFor` can still call it.
- MCP follows every tool-list page. Plugins can be installed from GitLab, custom Git hosts and monorepo subdirectories. ACP reports session switches and compaction results.
- Fixed token accounting for cached requests, missing provider error details and delayed terminal reports leaking into the editor. The three direct API modes, session headers, large defaults and Windows scrolling behavior are preserved.

## Changes in 2.10.2-slim.4

On Windows, fullscreen mode now tracks mouse motion only while a button is pressed. Clicks, text selection and scrollbar dragging still work. With `wheel_scroll_lines = "auto"`, a single notch moves three lines and faster spins can reach six per event. Set `wheel_scroll_lines = 1` (or another positive integer) in `~/.kimi-code/tui.toml` for a fixed step. Scrolling reuses unchanged terminal rows when that reduces output.

## Changes in 2.10.2-slim.3

Direct Anthropic, OpenAI Chat and OpenAI Responses requests include `x-session-id`. The provider sees the same conversation ID on every turn, tool follow-up, retry and compaction, including after `-S` or `--continue`. Use `/clear` or start a new session to rotate the ID. This header is independent of the existing request body cache keys.

## Changes in 2.10.2-slim.2

Set `ANTHROPIC_API_KEY` and `ANTHROPIC_MODEL` or `OPENAI_API_KEY` and `OPENAI_MODEL`, then run `slim-kimi`. The interactive UI and `-p` use the same direct configuration without a login or config file. Set the matching `ANTHROPIC_BASE_URL` or `OPENAI_BASE_URL` for a custom endpoint. When both models are set, specify `--provider anthropic` or `--provider openai`. For OpenAI Responses, use `--provider responses`.

## Changes in 2.10.2-slim.1

The first prompt now waits for agent and MCP startup. Anthropic tool turns preserve opaque `redacted_thinking` blocks. When a length cutoff produces no usable text or tool call within 1,000 tokens of the context limit, the agent uses reported usage to trigger compaction and continue. Kimi protocols preserve the requested output budget even when the remaining window estimate is smaller. A change to a tool description alone no longer adds a reminder.

See the [release notes](apps/kimi-code/CHANGELOG.md) for upstream issue links and the KAP request limit change.

## Quick start

```sh
slim-kimi --version
slim-kimi --provider openai --base-url http://127.0.0.1:8000/v1 --model local-model --plan
slim-kimi --provider anthropic --base-url http://127.0.0.1:8000 --model claude-sonnet-4-20250514 \
  --permission deny --output-format stream-json -p "Inspect @README.md"
slim-kimi -p "Summarize the workspace" --output-format json
slim-kimi -c
slim-kimi -S <session-id>
slim-kimi acp
```

## Providers and environment variables

| `--provider` | Protocol / Route | Default Key Env |
|---|---|---|
| `openai` | Chat Completions (`/v1/chat/completions`) | `OPENAI_API_KEY` |
| `anthropic` | Anthropic Messages (`/v1/messages`, ephemeral `cache_control` breakpoints) | `ANTHROPIC_API_KEY` |
| `responses` | OpenAI Responses (`/v1/responses`, `store=false`) | `OPENAI_API_KEY` |

- Endpoints may also be set via `--base-url`, `KIMI_BASE_URL`, `OPENAI_BASE_URL`, or `ANTHROPIC_BASE_URL` (with `--base-url` / `KIMI_BASE_URL` taking precedence over provider-specific env vars; local/custom endpoints without OAuth work without an account login, falling back to `KIMI_API_KEY` or `'unused'` when no key is required).
- Model precedence is `-m` / `--model`, then `KIMI_MODEL_NAME`, `KIMI_MODEL`, then the selected provider’s model variable.
- **Context & output defaults**:
  - Default context window: **`500000`** tokens (overridable via `--context-window <n>`, `KIMI_CONTEXT_WINDOW`, or config).
  - Default max output tokens: **`131072`** (128 KiB; overridable via `--max-tokens <n>`, `KIMI_MAX_TOKENS`, or config).

## CLI flags

- `--provider <anthropic|openai|responses>`: Select direct upstream protocol without OAuth.
- `--api-key <key>` overrides the key for this run. Prefer environment variables to keep keys out of shell history.
- `--base-url <url>`: Override provider base URL.
- `-m, --model <model>`: Override model alias or deployment name.
- `--context-window <n>`: Override context window size (default `500000`).
- `--max-tokens <n>`: Override max output tokens (default `131072`).
- `--permission <allow|ask|deny>`: Set tool permission mode (`allow` = auto, `ask` = interactive/manual approval, `deny` = manual + deny mutating/shell/network tools).
- `--dangerously-skip-permissions`: Alias for `--permission allow`.
- `-p, --print`: Non-interactive single-prompt mode (`-p [prompt]`, `--print [prompt]`, `--stdin`, `--file <path>`, or piped stdin).
- `--output-format <text|json|stream-json>`: Print-mode output format.
- `-c, --continue` / `-S, --session [id]`: Resume previous or specific session.
- `--plan` / `--agent` / `--agent-file` / `--add-dir` / `--skills-dir`: Plan mode, custom agent profiles, additional workspace directories, and explicit skill directories.
- `export` / `fork` / `provider` / `session` / `acp` / `doctor` / `migrate` / `import-sessions`: Session management, provider catalog/registry management, ACP JSON-RPC server over stdio, config validation, and migration subcommands.
- `-V, --version`: Print `slim-kimi 2.12.0-slim.1`.

## Agent tools, teamwork & extensibility

- **Core & workspace tools**: `Read` (including images and videos in new sessions; legacy `ReadMediaFile` kept for older sessions), `Write`, `Edit`, `Bash`, `Glob`, `Grep`, `FetchURL`, `WebSearch` (when search endpoint is configured), `TodoList`, `AskUserQuestion`, `NotifyUser`, `ExitPlanMode`, `Skill`, `select_tools`.
- **Multi-agent / Teamwork**:
  - `Agent` subagent spawning (`coder`, `explore`, `plan`, custom `.agents/` / `~/.kimi-code/agents/*.md`, background execution, `resume`, `TaskList`, `TaskOutput`, `TaskStop`).
  - `AgentSwarm` parallel multi-agent execution (toggled via `/swarm on` or `/swarm <task>`).
  - `TowerExec` worktree-isolated multi-agent orchestration (enable via `/lab` -> Tower mode, `[experimental.cli] tower = true`, or `KIMI_CODE_EXPERIMENTAL_TOWER=1`, controlled via `/tower`).
- **Autonomous goals & schedules**: `CreateGoal`, `GetGoal`, `SetGoalBudget`, `UpdateGoal` (`/goal`), `CronCreate`, `CronList`, `CronDelete`.
- **MCP, Skills & Hooks**: Builtin skills (`/mcp-config`, `/update-config`, `/custom-theme`, `/import-from-cc-codex`, `/sub-skill`, `write-goal`), custom skills (`--skills-dir` / `~/.kimi-code/skills`), MCP (`stdio`/`http`/`sse`), and all 20 lifecycle hooks (`PreToolUse`, `PostToolUse`, `SubagentStart`, `PreCompact`, etc.).
- **Windows restricted-PATH discovery**: `Bash` discovers `Git Bash` via `KIMI_SHELL_PATH`, `PATH`, `C:\Program Files\Git`, `C:\Program Files (x86)\Git`, `%LOCALAPPDATA%\Programs\Git`, `%LOCALAPPDATA%\Programs\PortableGit`, and `C:\PortableGit`.
- **Intentionally excluded upstream features**: Telemetry (`@moonshot-ai/kimi-telemetry` no-ops), Moonshot/Kimi Cloud OAuth & quota lock-in, Electron/Desktop/Web UI (`vis`, `web`, `remote-control`, `install-desktop`), and CDN auto-update (`upgrade`).

## Long-horizon & reliability design

- **Non-thrashing compaction hysteresis**: `compaction/strategy.ts` and `compactionRetention.ts` scale `reservedContextSize` proportionally on narrow windows (`min(50000, floor(window * 0.25))` unless explicitly pinned) and retain a hysteresis buffer (`softTarget = floor(triggerTarget * 0.75)`) so runs under `--context-window 64000` do not compact on every consecutive step and break prefix cache.
- **Retry & streaming resilience**: Preserves `@moonshot-ai/core`'s 10-attempt exponential jitter backoff, HTTP 502/429/503/504 handling, and SSE `unexpected EOF` mid-stream recovery.
- **Bounded tool output truncation**: Core result limiters keep inline output bounded and spill oversized tool outputs to `~/.kimi-code/.../tool-results` outside the project root.
- **Tool scheduling & step limits**: Preserves `toolScheduler.ts` and configurable/high step ceilings with no artificial 64-step limit.

## Build and verify from source

Requires **Node.js 24+** (`>=24.16.0`) and **pnpm 12+**.

```sh
pnpm install --prefer-offline
pnpm run typecheck
pnpm --filter @moonshot-ai/core test
pnpm --filter @moonshot-ai/kimi-telemetry test
pnpm --filter @moonshot-ai/kimi-code test
pnpm --filter @moonshot-ai/kimi-code run build:native:sea
pnpm --filter @moonshot-ai/kimi-code run test:native:smoke
```

The Node 24 SEA binary is emitted to `apps/kimi-code/dist-native/bin/<target>/slim-kimi[.exe]` and copied for Windows distribution to `bin/slim-kimi.exe`.

See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and [LICENSE](LICENSE).
