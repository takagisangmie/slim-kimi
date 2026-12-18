# slim-kimi

[English](README.md) · 2.10.1-slim.1 · MIT

独立实现的终端编程助手，使用原创提示词和 27 个内置工具。单个可执行文件负责模型对话、文件修改、后台命令和本地会话。Go 部分只用标准库，关闭 CGO。客户端没有遥测、厂商登录、自动更新检查或预设的内容拒答模板。模型请求直达你选择的服务。

## 开始使用

下载对应平台的产物，对照 `SHA256SUMS.txt` 校验。Unix 用户用 `chmod +x` 添加执行权限。在项目目录中运行。以下示例使用本地兼容 OpenAI 的服务，请换成实际部署的模型名。

```sh
slim-kimi --version
slim-kimi --provider openai --base-url http://127.0.0.1:8000/v1 --model local-model --plan
slim-kimi --provider openai --base-url http://127.0.0.1:8000/v1 --model local-model \
  --permission deny --output-format stream-json -p '解释 @README.md 里的测试流程'
```

需要密钥时，可设环境变量，也可以通过隐藏回显的交互提示或标准输入登录。先将示例地址和模型改成自己的配置。

```sh
slim-kimi auth login --global --provider openai --base-url https://gateway.example/v1 -m deepseek/deepseek-v4.1-flash
slim-kimi auth status --global
slim-kimi -p '检查 @"spaces 中文.txt" 和 @diagram.png'
slim-kimi -c
slim-kimi auth logout --global
```

| `--provider` | 路径与特性 | 密钥 |
|---|---|---|
| `openai` | `/v1/chat/completions`，适用兼容的 DeepSeek、Moonshot、OpenRouter 和 vLLM 服务 | `OPENAI_API_KEY` |
| `anthropic` | `/v1/messages`，使用 `x-api-key`，在系统指令、末尾工具和最近用户块设置三处临时缓存标记 | `ANTHROPIC_API_KEY` |
| `responses` | `/v1/responses`，设定 `store=false` | `OPENAI_API_KEY` |

`KIMI_API_KEY` 可作备用密钥。请同时指定 `KIMI_BASE_URL`，程序未内置 Kimi 服务地址。也可用 `OPENAI_BASE_URL` 或 `ANTHROPIC_BASE_URL`。地址可以是服务根、以 `/v1` 结尾的前缀或完整接口。通过 `--model` 或 `KIMI_MODEL` 指定模型。输出上限默认 32768，可用 `--max-tokens` 或 `KIMI_MAX_TOKENS` 覆盖。单次请求超时 600 秒，HTTP 400 直接返回错误，每轮长度截断最多续写两次。

## 交互与脚本

- `--cwd DIR` 指定工作区。`-w [NAME]` 调用已安装的 Git 创建同级工作树和分支。`-p` 或 `--print` 运行单轮任务，省略内容则从标准输入读取。`--output-format text|json|stream-json` 可选择文本、单个 JSON 结果或逐行输出缓存观测、助手消息、工具结果与最终结果。
- ↑/↓ 浏览历史，Tab 补全命令和文件名。终端支持括号粘贴，Windows 还检测 ConPTY 突发输入。带空格的 `@` 路径要加引号。JPEG、PNG、GIF、WebP 图片会发给所选模型，保存上下文时用占位符替代。
- `/help` 和未知斜杠命令由本地处理。`/model 名称` 和 `/plan on|off` 在 `-c` / `--continue` 或 `-S ID` / `--session ID` 恢复后保留。`/fork` 将状态复制到新会话。`/undo` 回滚上一轮对话及 Write、Edit 记录的文件原始内容，先检查外部修改。最多保留 12 个检查点。Shell、MCP 的副作用及新建目录不在回滚范围。
- `slim-kimi acp` 通过标准输入输出交换逐行 JSON-RPC，支持 initialize、session/new、session/load、文本 session/prompt 和 session/update。启动时用 `--cwd` 指定目录。ACP 和单轮模式没有交互审批界面。

## 权限和隐私

`--permission` 支持默认的 `ask`、`allow`、`deny`。本地只读检查始终可用。写入、Shell、FetchURL 和 MCP 调用等操作在 ask 模式下需要授权。输入 `y` 仅本次、`s` 本进程内同一工具、`e` 本进程全部工具或 `n` 拒绝。无人值守时 ask 拒绝需要确认的操作。计划模式进一步限制修改，直到明确退出。

内置文件工具检查工作区路径，拒绝链接与受保护目录，并在写入前检测读取后发生的外部修改。Shell 从工作区内启动。**获准运行的命令和 MCP 服务继承当前用户的系统权限**，可以访问其他目录或网络。请只连接可信服务。程序会遮蔽已知密钥，清除传给子进程的敏感环境变量。FetchURL 默认检查解析结果和重定向，阻止私网目标。`--allow-private-fetch` 可放宽此限制。

项目登录保存到 `.slim-kimi/auth.json`，请将此目录排除在版本控制之外。`--global` 改用用户目录。Windows 凭据文件使用仅当前用户可访问的受保护 DACL，Unix 使用 0700 目录和 0600 文件。登出只删除指定文件，环境变量仍然生效。`~/.slim-kimi/sessions` 下的 `state.json` 和 `wire.jsonl` 含会话记录，状态文件可能含敏感文件备份。请按工作区资料的敏感程度妥善保护。用 `SLIM_KIMI_HOME` 可单独指定配置和存储根目录。

## 配置与扩展

`~/.kimi-code/config.toml` 支持顶层或 `[slim-kimi]` 下的简单标量，包括 `provider`、`base_url`、`model`、`permission`、`max_tokens` 和 `context_window`。项目 `.kimi-code/config.json` 可以设置模型、预算或请求 deny，不能重定向环境密钥或提升授权。命令行参数优先于环境变量和配置文件。

先读取 `~/.kimi-code/AGENTS.md` 与 `~/.agents/AGENTS.md`，再从 Git 根逐层至工作区读取 `.kimi-code/AGENTS.md` 和 `AGENTS.md`，后者缺失时尝试 `agents.md`。规则变化在下一轮作为工作区信息传入，保持系统指令及工具定义稳定。技能位于工作区或用户目录的 `.kimi-code/skills/名称/SKILL.md` 或 `.agents/skills/名称/SKILL.md`，可用 `/skills` 查看。

通过 `--mcp-config servers.json` 显式启用可信服务。HTTP 初始化要求服务端返回会话 ID，接受 JSON 或 SSE 回复，通知必须返回 202。会话过期或 stdio 遇到 EOF 时会重连并重放调用一次，使用非幂等工具时注意重复执行风险。

```json
{"mcpServers":{"local":{"command":"my-server","args":["--stdio"]},"remote":{"url":"https://tools.example/mcp"}}}
```

## 运行机制

- 只读任务可并发，排队中的写入会阻止后续读取插队。Windows 依次选择 PowerShell 7、UTF-8 Windows PowerShell 5.1、cmd。Unix 使用不加载配置的 Bash 或 sh。前台命令按秒计时，超时转后台并返回任务 ID。`/tasks` 列出任务。退出时通过 Windows Job Object 或 Unix 进程组停止任务。
- Agent、AgentSwarm 执行只读调查，批量任务最多四路并发。目标预算可按模型步骤、时间或令牌限制。五字段 cron 仅在交互进程等待输入时按本地时间调度，支持数字列表、区间与步长，退出后无守护进程。
- `/cost` 显示用量、当前哈希和最近一次缓存异常。缓存读取量低于上次的 95% 且减少超过 2000 个令牌时，本地比较系统指令、工具和历史前缀的哈希。前缀稳定时无法仅凭本地观测确定服务端原因。
- `/compact` 使用 head-tail-v1。自动压缩按序列化后约三字节一个令牌估算，阈值取窗口 85% 与窗口减 50000 的较小值，窗口不超过 50000 时用 85%。首轮请求最多保留 2000 字节，先保留近期交流，再摘录中间消息并清理孤立工具块。连续相同调用在第 3、5、8、12 次提醒，第 13 次阻止执行。

## 构建与验证

构建要求 Go 1.24+。Unix 和普通 Go 构建都能使用内置搜索。

```sh
export CGO_ENABLED=0
go vet ./...
go test -count=1 ./...
go build -trimpath -o bin/slim-kimi ./cmd/slim-kimi
```

Windows 下使用 PowerShell 获取固定版本的 ripgrep，校验压缩包和可执行文件的 SHA-256，打包 PE 附加数据并验证全部目标。

```powershell
.\scripts\fetch-rg.ps1
.\scripts\build-standalone.ps1
.\scripts\verify.ps1
.\bin\slim-kimi.exe --version
```

Windows 小范围搜索会验证附加数据及已解压的缓存。大目录、附加数据不可用或设置 `KIMI_DISABLE_EMBEDDED_RG=1` 时使用 Go 搜索。测试使用本地模拟服务，并扫描生产源码与成品程序中的已知遥测端点。CI 在 Windows、Linux、macOS 上运行原生测试。`v*` 标签发布 Linux 和 macOS 的 amd64、arm64 版本，Windows amd64 版本及 `SHA256SUMS.txt`。参见[第三方声明](THIRD_PARTY_NOTICES.md)和[许可证](LICENSE)。
