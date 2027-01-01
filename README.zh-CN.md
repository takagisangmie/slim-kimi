# slim-kimi

[English](README.md) · 2.12.0-slim.1 · MIT

基于 Moonshot AI MIT 开源 `kimi-code` TypeScript Monorepo（`apps/kimi-code`、`@moonshot-ai/agent-core-v2`、`@moonshot-ai/core`、`@moonshot-ai/acp-server` 等核心工作区包）裁剪并打包为 Node.js 24 Single Executable Application (SEA) 的独立命令行编程助手。

零遥测（`@moonshot-ai/kimi-telemetry` 已空实现化，无 OTLP / Sentry / 数据分析上报）、使用直连 API Key 或自定义端点时无厂商 OAuth 登录墙、无自动更新检查、无商业化拒答模板；保留工作区路径限制、敏感信息脱敏、权限模式（`allow`/`ask`/`deny`）、CRLF/BOM 保留及进程树清理等工程安全机制。

## 2.12.0-slim.1 更新

- 终端界面新增简体中文语言支持（在 `/settings` 的 `Language` 中选择 `简体中文`）。
- 全屏终端启动加载阶段即显示输入框，提前输入的内容会按顺序保留并提交。
- TUI 默认启用提示词预测，可在 `config.toml` 中设置 `[prompt_prediction] enabled = false` 关闭。
- 新会话统一由 `Read` 工具直接读取图片与视频（旧会话保留 `ReadMediaFile` 兼容）。
- 会话锁从强制接管升级为协作移交，终止其他实例后台任务前需确认，并在失去会话控制权时给出只读提示。
- `AgentSwarm` 改为先启动单个主子代理并在收到首个流式输出（或 10 秒超时）后再以 700 ms 间隔错峰启动其余子代理，提升首轮请求的 KV 前缀缓存复用率。
- 同步上游 2.12.0 ACP 修复与增强（`slim-kimi acp` 支持 `/undo`、`--agent`/`--agent-file`/`--skills-dir` 透传、压缩历史回放、审批内容预览与 MCP 启动告警）及核心结果限流器；完整保留零遥测、无 OAuth 登录墙、三种直连协议、500k/128k 默认预算、`x-session-id` 连续性与 Windows ConPTY/滚轮 DECSTBM 优化。

## 2.11.1-slim.1 更新

主智能体仅在使用 `k3.1-pro` 或 `k3.1-pro-highspeed` 时，才会在系统提示词和 `Agent` 工具说明中加入启动子智能体的条件。其他模型收到的提示词更短。切换回原模型时，请求前缀与切换前保持一致，便于复用缓存。

## 2.11.0-slim.1 更新

- `TaskOutput` 支持阻塞等待和增量读取，`TaskList` 补充任务信息与耗时。旧会话仍可使用原有的 `WaitFor`。
- MCP 会读取全部工具分页。插件支持 GitLab、自定义 Git 主机和单仓库子目录。ACP 会提示会话切换并说明压缩结果。
- 修正缓存读写用量统计、上游错误信息缺失和终端延迟响应误入输入框的问题。保留三种 API 直连、会话标识、大上下文默认值与 Windows 滚动优化。

## 2.10.2-slim.4 更新

Windows 全屏模式仅在按住鼠标键时跟踪移动，保留点击、文本选择和滚动条拖动。默认 `wheel_scroll_lines = "auto"` 时，单次滚轮滚动三行，快速连续滚动时每次最多六行。要固定步长，可在 `~/.kimi-code/tui.toml` 设置 `wheel_scroll_lines = 1` 或其他正整数。滚动时会在能减少输出量的情况下复用已有终端行。

## 2.10.2-slim.3 更新

直连 Anthropic、OpenAI Chat 和 OpenAI Responses 时，请求会携带 `x-session-id`。同一会话的多轮消息、工具回传、重试和上下文压缩均向服务商发送同一个会话 ID。使用 `-S` 或 `--continue` 恢复会话时保留该 ID，使用 `/clear` 或新建会话时切换 ID。请求体中的缓存键保持原有逻辑。

## 2.10.2-slim.2 更新

设置 `ANTHROPIC_API_KEY` 和 `ANTHROPIC_MODEL`，或 `OPENAI_API_KEY` 和 `OPENAI_MODEL`，再运行 `slim-kimi`。交互界面与 `-p` 共用直连配置，无需登录或创建配置文件。自定义端点可设置对应的 `ANTHROPIC_BASE_URL` 或 `OPENAI_BASE_URL`。若同时设置了两种模型，请用 `--provider anthropic` 或 `--provider openai` 指定服务商。使用 OpenAI Responses 时请指定 `--provider responses`。

## 2.10.2-slim.1 更新

发送首条提示前会等待 Agent 和 MCP 启动就绪。Anthropic 工具调用后会原样保留 `redacted_thinking` 块。若回复因长度限制截断、没有可用正文或工具调用，且服务端用量显示距离上下文上限不足 1000 个令牌，Agent 会压缩上下文并继续。Kimi 协议会保留请求指定的输出预算。仅修改工具描述时，不再插入更新提醒。

上游修复链接和 KAP 请求体限制调整见[更新日志](apps/kimi-code/CHANGELOG.md)。

## 快速开始

```sh
slim-kimi --version
slim-kimi --provider openai --base-url http://127.0.0.1:8000/v1 --model local-model --plan
slim-kimi --provider anthropic --base-url http://127.0.0.1:8000 --model claude-sonnet-4-20250514 \
  --permission deny --output-format stream-json -p "检查 @README.md"
slim-kimi -p "总结当前工作区" --output-format json
slim-kimi -c
slim-kimi -S <session-id>
slim-kimi acp
```

## 服务商与环境变量

| `--provider` | 协议路径与特性 | 默认密钥环境变量 |
|---|---|---|
| `openai` | Chat Completions（`/v1/chat/completions`） | `OPENAI_API_KEY` |
| `anthropic` | Anthropic Messages（`/v1/messages`，带 `cache_control` 缓存断点） | `ANTHROPIC_API_KEY` |
| `responses` | OpenAI Responses（`/v1/responses`，`store=false`） | `OPENAI_API_KEY` |

- 可通过 `--base-url`、`KIMI_BASE_URL`、`OPENAI_BASE_URL`、`ANTHROPIC_BASE_URL` 指定端点（`--base-url` / `KIMI_BASE_URL` 优先于各服务商环境变量；使用自定义/本地端点且无 OAuth 时可免登录运行，无密钥环境变量时兼容 `KIMI_API_KEY` 或回退为 `'unused'`）。
- 模型选择优先级从高到低依次为 `-m` / `--model`、`KIMI_MODEL_NAME`、`KIMI_MODEL`、所选服务商的模型环境变量。
- **默认上下文与输出预算**：
  - 默认上下文窗口：**`500000`**（500K，可通过 `--context-window <n>`、`KIMI_CONTEXT_WINDOW` 或配置文件覆盖）。
  - 默认最大输出 token：**`131072`**（128 KiB，可通过 `--max-tokens <n>`、`KIMI_MAX_TOKENS` 或配置文件覆盖）。

## 命令行参数

- `--provider <anthropic|openai|responses>`：选择直连协议，无需 OAuth。
- `--api-key <key>` 可覆盖本次运行的密钥。建议用环境变量，以免密钥留在命令历史里。
- `--base-url <url>`：覆盖模型服务端点地址。
- `-m, --model <model>`：指定模型别名或实际模型名。
- `--context-window <n>`：设置上下文窗口大小（默认 `500000`）。
- `--max-tokens <n>`：设置最大输出 token（默认 `131072`）。
- `--permission <allow|ask|deny>`：权限模式（`allow` 自动批准，`ask` 询问确认，`deny` 拒绝修改/Shell/网络类工具）。
- `--dangerously-skip-permissions`：`--permission allow` 的兼容别名。
- `-p, --print`：无头单轮模式（支持 `-p [prompt]`、`--print [prompt]`、`--stdin`、`--file <path>` 与管道 stdin）。
- `--output-format <text|json|stream-json>`：单轮输出格式。
- `-c, --continue` / `-S, --session [id]`：恢复上次或指定会话。
- `--plan` / `--agent` / `--agent-file` / `--add-dir` / `--skills-dir`：计划模式、自定义 Agent、附加工作区目录与显式技能目录。
- `export` / `fork` / `provider` / `session` / `acp` / `doctor` / `migrate` / `import-sessions`：会话导出/分叉/列表、Provider 注册表与目录管理、stdio ACP 服务、配置诊断与迁移子命令。
- `-V, --version`：输出 `slim-kimi 2.12.0-slim.1`。

## Agent 工具、多 Agent 协作与扩展能力

- **基础与工作区工具**：`Read`（新会话直接支持图片与视频，旧会话兼容 `ReadMediaFile`）、`Write`、`Edit`、`Bash`、`Glob`、`Grep`、`FetchURL`、`WebSearch`（配置搜索服务后可用）、`TodoList`、`AskUserQuestion`、`NotifyUser`、`ExitPlanMode`、`Skill`、`select_tools`。
- **多 Agent / 团队协作（Teamwork）**：
  - `Agent` 子代理调度（支持 `coder`、`explore`、`plan` 与自定义 `.agents/` / `~/.kimi-code/agents/*.md`、后台运行、`resume`、`TaskList`、`TaskOutput`、`TaskStop`）。
  - `AgentSwarm` 并行多代理协作（通过 `/swarm on` 或 `/swarm <task>` 启用）。
  - `TowerExec` 基于 Git Worktree 隔离的多 Agent 协同编排（通过 `/lab` 开启 Tower mode、`[experimental.cli] tower = true` 或 `KIMI_CODE_EXPERIMENTAL_TOWER=1` 启用，`/tower` 控制）。
- **自主目标与定时任务**：`CreateGoal`、`GetGoal`、`SetGoalBudget`、`UpdateGoal`（`/goal`）、`CronCreate`、`CronList`、`CronDelete`。
- **MCP、Skills 与 Hooks**：内置技能（`/mcp-config`、`/update-config`、`/custom-theme`、`/import-from-cc-codex`、`/sub-skill`、`write-goal`）、自定义技能（`--skills-dir` / `~/.kimi-code/skills`）、MCP（`stdio`/`http`/`sse`）与完整 20 个生命周期 Hook。
- **Windows 受限 PATH 发现**：`Bash` 支持通过 `KIMI_SHELL_PATH`、`PATH`、`C:\Program Files\Git`、`C:\Program Files (x86)\Git`、`%LOCALAPPDATA%\Programs\Git`、`%LOCALAPPDATA%\Programs\PortableGit` 与 `C:\PortableGit` 自动发现 Git Bash。
- **保留排除项**：遥测已空实现化、无 Moonshot/Kimi Cloud OAuth 登录墙与配额锁、不包含 Electron/Desktop/Web UI（`vis`、`web`、`remote-control`、`install-desktop`）及 CDN 自动更新（`upgrade`）。

## 长程可靠性与内存控制

- **窄窗口防抖动压缩（Hysteresis）**：`compaction/strategy.ts` 与 `compactionRetention.ts` 在未显式固定预留值时按 `min(50000, floor(window * 0.25))` 比例缩放 `reservedContextSize`，并引入 `softTarget = floor(triggerTarget * 0.75)` 滞后回差目标，避免 `--context-window 64000` 下连续频繁触发全量压缩导致前缀缓存震荡。
- **重试与流式恢复**：保留 `@moonshot-ai/core` 原生 10 次指数退避抖动重试，覆盖 HTTP 502/429/503/504 与 SSE `unexpected EOF` 断流恢复。
- **工具输出截断落盘**：核心结果限流器控制内联返回体积，并将超大输出溢出保存至工作区外的 `~/.kimi-code/.../tool-results`。
- **工具调度与步数**：保留原生 `toolScheduler.ts` 与可配置高步数上限，无硬编码 64 步限制。

## 本地构建与验证

环境要求：**Node.js 24+**（`>=24.16.0`）与 **pnpm 12+**。

```sh
pnpm install --prefer-offline
pnpm run typecheck
pnpm --filter @moonshot-ai/core test
pnpm --filter @moonshot-ai/kimi-telemetry test
pnpm --filter @moonshot-ai/kimi-code test
pnpm --filter @moonshot-ai/kimi-code run build:native:sea
pnpm --filter @moonshot-ai/kimi-code run test:native:smoke
```

Node 24 SEA 产物输出至 `apps/kimi-code/dist-native/bin/<target>/slim-kimi[.exe]`，Windows 发布二进制同时归档至 `bin/slim-kimi.exe`。

参见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 [LICENSE](LICENSE)。
