import type { CLIOptions } from './options';
import { ENV_MODEL_ALIAS_KEY } from '@moonshot-ai/agent-core-v2';

export function normalizeCliProvider(raw: string | undefined): 'anthropic' | 'openai' | 'openai_responses' | undefined {
  if (raw === undefined) return undefined;
  const lower = raw.trim().toLowerCase();
  if (lower === 'anthropic') return 'anthropic';
  if (lower === 'openai') return 'openai';
  if (lower === 'responses' || lower === 'openai_responses') return 'openai_responses';
  return undefined;
}

export const KIMI_PERMISSION_DENY_ENV = 'KIMI_PERMISSION_DENY';

export function applyCliEnvOverrides(
  opts: Partial<
    Pick<
      CLIOptions,
      'provider' | 'baseUrl' | 'model' | 'maxTokens' | 'contextWindow' | 'permission' | 'dangerouslySkipPermissions'
    >
  >,
  env: Record<string, string | undefined> = process.env,
): void {
  if (opts.permission === 'deny') {
    env[KIMI_PERMISSION_DENY_ENV] = '1';
  } else if (
    opts.dangerouslySkipPermissions === true ||
    opts.permission === 'allow' ||
    opts.permission === 'ask'
  ) {
    delete env[KIMI_PERMISSION_DENY_ENV];
  }
  if (opts.contextWindow !== undefined) {
    env['KIMI_CONTEXT_WINDOW'] = String(opts.contextWindow);
  }
  if (opts.maxTokens !== undefined) {
    env['KIMI_MAX_TOKENS'] = String(opts.maxTokens);
  }
  const provider = normalizeCliProvider(opts.provider);
  if (provider !== undefined) {
    env['KIMI_PROVIDER'] = provider;
    env['KIMI_MODEL_PROVIDER_TYPE'] = provider;
  }
  if (opts.baseUrl !== undefined) {
    env['KIMI_BASE_URL'] = opts.baseUrl;
    env['KIMI_MODEL_BASE_URL'] = opts.baseUrl;
  }
  if (
    opts.model !== undefined &&
    (provider !== undefined ||
      opts.baseUrl !== undefined ||
      env['KIMI_PROVIDER'] !== undefined ||
      env['KIMI_BASE_URL'] !== undefined ||
      env['KIMI_MODEL_BASE_URL'] !== undefined)
  ) {
    env['KIMI_MODEL_NAME'] = opts.model;
  }
}

export function resolveCliModelAlias(
  opts: Pick<CLIOptions, 'provider' | 'baseUrl' | 'model'>,
  models: Readonly<Record<string, unknown>> | undefined,
): string | undefined {
  if (opts.model === undefined) return undefined;
  if (opts.provider !== undefined || opts.baseUrl !== undefined) {
    if (models?.[ENV_MODEL_ALIAS_KEY] !== undefined) {
      return ENV_MODEL_ALIAS_KEY;
    }
  }
  if (models?.[opts.model] !== undefined) {
    return opts.model;
  }
  if (models?.[ENV_MODEL_ALIAS_KEY] !== undefined) {
    return ENV_MODEL_ALIAS_KEY;
  }
  return opts.model;
}

export const READ_ONLY_ALLOWED_TOOLS: readonly string[] = [
  'Read',
  'Grep',
  'Glob',
  'ReadMediaFile',
  'SetTodoList',
  'TodoList',
  'TaskList',
  'TaskOutput',
  'WaitFor',
  'CronList',
  'Skill',
  'GetGoal',
];

export const DENY_ALL_MUTATING_TOOLS: readonly string[] = [
  'Write',
  'Edit',
  'MultiEdit',
  'NotebookEdit',
  'Bash',
  'TaskStop',
  'CronCreate',
  'CronDelete',
  'FetchURL',
  'WebSearch',
  'CreateGoal',
  'SetGoalBudget',
  'UpdateGoal',
  'ExitPlanMode',
  'Agent',
  'AgentSwarm',
  'TowerExec',
];

export function resolveEffectivePermissionMode(
  opts: Pick<CLIOptions, 'permission' | 'dangerouslySkipPermissions' | 'auto' | 'yolo'>,
  defaultForPrint: 'auto' | 'manual' = 'auto',
): 'auto' | 'yolo' | 'manual' {
  if (opts.dangerouslySkipPermissions === true || opts.permission === 'allow' || opts.auto) {
    return 'auto';
  }
  if (opts.permission === 'ask' || opts.permission === 'deny') {
    return 'manual';
  }
  if (opts.yolo) {
    return 'yolo';
  }
  return defaultForPrint;
}
