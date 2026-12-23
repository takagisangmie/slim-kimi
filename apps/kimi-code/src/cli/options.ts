export type UIMode = 'shell' | 'print';
export type PromptOutputFormat = 'text' | 'json' | 'stream-json';
export type CliProvider = 'anthropic' | 'openai' | 'responses';
export type CliPermission = 'allow' | 'ask' | 'deny';

export const OUTPUT_FORMAT_ENV = 'KIMI_MODEL_OUTPUT_FORMAT';

const OUTPUT_FORMATS = ['text', 'json', 'stream-json'] as const;
const PROVIDERS = ['anthropic', 'openai', 'responses'] as const;
const PERMISSIONS = ['allow', 'ask', 'deny'] as const;

function isOutputFormat(value: string): value is PromptOutputFormat {
  return (OUTPUT_FORMATS as readonly string[]).includes(value);
}

export function resolveOutputFormat(
  opts: Pick<CLIOptions, 'print' | 'prompt' | 'outputFormat'>,
  env: Readonly<Record<string, string | undefined>> = process.env,
): PromptOutputFormat {
  if (opts.outputFormat !== undefined) return opts.outputFormat;
  if (opts.print !== true && opts.prompt === undefined) return 'text';
  const raw = (env[OUTPUT_FORMAT_ENV] ?? '').trim();
  if (raw.length === 0) return 'text';
  if (!isOutputFormat(raw)) {
    throw new OptionConflictError(
      `Invalid ${OUTPUT_FORMAT_ENV} value "${raw}". Expected one of: text, json, stream-json.`,
    );
  }
  return raw;
}

export interface CLIOptions {
  session: string | undefined;
  continue: boolean;
  yolo: boolean;
  auto: boolean;
  plan: boolean;
  model: string | undefined;
  provider?: CliProvider;
  baseUrl?: string;
  apiKey?: string;
  permission?: CliPermission;
  dangerouslySkipPermissions?: boolean;
  maxTokens?: number;
  contextWindow?: number;
  outputFormat: PromptOutputFormat | undefined;
  print?: boolean;
  prompt: string | undefined;
  promptStdin?: boolean;
  promptFile?: string;
  skillsDirs: string[];
  agent: string | undefined;
  agentFiles: string[];
  addDirs?: string[];
  environment: string | undefined;
  environmentCwd?: string;
  worktree?: string;
  worktreeBase?: string;
}

export interface ValidatedOptions {
  options: CLIOptions;
  uiMode: UIMode;
}

export class OptionConflictError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'OptionConflictError';
  }
}

export function validateOptions(
  opts: CLIOptions,
  env: Readonly<Record<string, string | undefined>> = process.env,
): ValidatedOptions {
  const prompt = opts.prompt;
  const promptStdin = opts.promptStdin === true;
  const promptFile = opts.promptFile;
  const promptMode = opts.print === true || prompt !== undefined;
  if (!promptMode && (promptStdin || promptFile !== undefined)) {
    throw new OptionConflictError('--stdin and --file are only supported in prompt mode.');
  }
  if (promptMode && prompt === undefined && !promptStdin && promptFile === undefined) {
    throw new OptionConflictError('--prompt requires inline text, --stdin, or --file.');
  }
  if (prompt !== undefined && (promptStdin || promptFile !== undefined)) {
    throw new OptionConflictError('Cannot combine an inline prompt with --stdin or --file.');
  }
  if (promptStdin && promptFile !== undefined) {
    throw new OptionConflictError('Cannot combine --stdin with --file.');
  }
  if (promptFile !== undefined && promptFile.trim().length === 0) {
    throw new OptionConflictError('Prompt file path cannot be empty.');
  }
  if (promptMode && prompt !== undefined && prompt.trim().length === 0) {
    throw new OptionConflictError('Prompt cannot be empty.');
  }
  if (opts.model !== undefined && opts.model.trim().length === 0) {
    throw new OptionConflictError('Model cannot be empty.');
  }
  if (opts.provider !== undefined && !(PROVIDERS as readonly string[]).includes(opts.provider)) {
    throw new OptionConflictError(
      `Invalid --provider "${String(opts.provider)}". Expected one of: anthropic, openai, responses.`,
    );
  }
  if (opts.baseUrl !== undefined && opts.baseUrl.trim().length === 0) {
    throw new OptionConflictError('Base URL cannot be empty.');
  }
  if (opts.apiKey !== undefined && !opts.apiKey.trim()) {
    throw new OptionConflictError('API key cannot be empty.');
  }
  if (opts.permission !== undefined && !(PERMISSIONS as readonly string[]).includes(opts.permission)) {
    throw new OptionConflictError(
      `Invalid --permission "${String(opts.permission)}". Expected one of: allow, ask, deny.`,
    );
  }
  if (
    opts.dangerouslySkipPermissions === true &&
    opts.permission !== undefined &&
    opts.permission !== 'allow'
  ) {
    throw new OptionConflictError(
      'Cannot combine --dangerously-skip-permissions with --permission ask or deny.',
    );
  }
  if (opts.maxTokens !== undefined && (!Number.isInteger(opts.maxTokens) || opts.maxTokens <= 0)) {
    throw new OptionConflictError('--max-tokens must be a positive integer.');
  }
  if (opts.contextWindow !== undefined && (!Number.isInteger(opts.contextWindow) || opts.contextWindow <= 0)) {
    throw new OptionConflictError('--context-window must be a positive integer.');
  }
  if (!promptMode && opts.outputFormat !== undefined) {
    throw new OptionConflictError('Output format is only supported in prompt mode.');
  }
  if (promptMode && opts.yolo) {
    throw new OptionConflictError('Cannot combine --prompt with --yolo.');
  }
  if (promptMode && opts.auto) {
    throw new OptionConflictError('Cannot combine --prompt with --auto.');
  }
  if (promptMode && opts.plan) {
    throw new OptionConflictError('Cannot combine --prompt with --plan.');
  }
  if (opts.agent !== undefined && opts.agent.trim().length === 0) {
    throw new OptionConflictError('Agent cannot be empty.');
  }
  if (opts.environment !== undefined && opts.environment.trim().length === 0) {
    throw new OptionConflictError('Environment cannot be empty.');
  }
  if (opts.environmentCwd !== undefined && opts.environmentCwd.trim().length === 0) {
    throw new OptionConflictError('Environment cwd cannot be empty.');
  }
  if (opts.environmentCwd !== undefined && opts.environment === undefined) {
    throw new OptionConflictError('--environment-cwd requires --environment.');
  }
  if (opts.environment !== undefined && (opts.session !== undefined || opts.continue)) {
    throw new OptionConflictError(
      'Cannot combine --environment with --session/--continue: the environment is bound at session creation and the bound environment is restored automatically on resume.',
    );
  }
  if (opts.agentFiles.length > 1) {
    throw new OptionConflictError('--agent-file may only be specified once.');
  }
  if (opts.agentFiles.some((file) => file.trim().length === 0)) {
    throw new OptionConflictError('Agent file path cannot be empty.');
  }
  if (opts.agent !== undefined && opts.agentFiles.length > 0) {
    throw new OptionConflictError('Cannot combine --agent with --agent-file.');
  }
  if (
    (opts.agent !== undefined || opts.agentFiles.length > 0) &&
    (opts.session !== undefined || opts.continue)
  ) {
    throw new OptionConflictError(
      'Cannot combine --agent/--agent-file with --session/--continue: the agent is bound at session creation and the bound agent is restored automatically on resume.',
    );
  }
  if (promptMode && opts.session === '') {
    throw new OptionConflictError('Cannot use --session without an id in prompt mode.');
  }
  if (opts.continue && opts.session !== undefined) {
    throw new OptionConflictError('Cannot combine --continue, --session.');
  }
  if (opts.yolo && opts.auto) {
    throw new OptionConflictError('Cannot combine --yolo with --auto.');
  }
  if (opts.worktreeBase !== undefined && opts.worktree === undefined) {
    throw new OptionConflictError('--worktree-base requires -w/--worktree.');
  }
  if (opts.worktreeBase !== undefined && opts.worktreeBase.trim().length === 0) {
    throw new OptionConflictError('Worktree base cannot be empty.');
  }
  if (opts.worktree !== undefined && (opts.session !== undefined || opts.continue)) {
    throw new OptionConflictError(
      'Cannot combine -w/--worktree with -c/--continue or -S/--session: -w starts a new session in a new worktree.',
    );
  }
  if (opts.worktree !== undefined && opts.environment !== undefined) {
    throw new OptionConflictError(
      'Cannot combine -w/--worktree with --environment: a worktree session runs in a local checkout.',
    );
  }
  if (promptMode) resolveOutputFormat(opts, env);
  return { options: opts, uiMode: promptMode ? 'print' : 'shell' };
}
