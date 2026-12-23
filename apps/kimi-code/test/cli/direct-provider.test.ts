import { mkdtemp, mkdir, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

import { ENV_MODEL_ALIAS_KEY } from '@moonshot-ai/agent-core-v2';
import { createKimiHarness } from '@moonshot-ai/kimi-code-sdk';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { applyCliEnvOverrides, resolveCliModelAlias } from '#/cli/cli-env-overrides';
import { createProgram } from '#/cli/commands';
import { createKimiCodeHostIdentity } from '#/cli/host-identity';
import { type CLIOptions, validateOptions } from '#/cli/options';
import { lazyModelSelection } from '#/tui/utils/model-switch';

function shell(args: string[]) {
  let opts: CLIOptions | undefined;
  createProgram('test', (parsed) => { opts = parsed; }, () => {})
    .exitOverride()
    .parse(args, { from: 'user' });
  if (!opts) throw new Error('Expected the main command');
  const validated = validateOptions(opts);
  expect(validated.uiMode).toBe('shell');
  applyCliEnvOverrides(validated.options);
  delete validated.options.apiKey;
  // runShell reapplies the shared CLI overrides before creating the harness.
  applyCliEnvOverrides(validated.options);
  return validated.options;
}

describe('direct provider interactive startup', () => {
  beforeEach(() => {
    for (const key of [
      'KIMI_MODEL_NAME', 'KIMI_MODEL', 'KIMI_PROVIDER', 'KIMI_MODEL_PROVIDER_TYPE',
      'KIMI_BASE_URL', 'KIMI_MODEL_BASE_URL', 'KIMI_MODEL_API_KEY', 'KIMI_API_KEY',
      'KIMI_MAX_TOKENS', 'KIMI_CONTEXT_WINDOW', 'KIMI_MODEL_MAX_CONTEXT_SIZE',
      'ANTHROPIC_MODEL', 'ANTHROPIC_API_KEY', 'ANTHROPIC_BASE_URL',
      'OPENAI_MODEL', 'OPENAI_API_KEY', 'OPENAI_BASE_URL',
    ]) vi.stubEnv(key, undefined);
    vi.stubEnv('KIMI_CODE_MODEL_CATALOG_REFRESH_ON_START', '0');
    vi.stubEnv('KIMI_CODE_MODEL_CATALOG_REFRESH_INTERVAL_MS', '0');
  });
  afterEach(() => { vi.unstubAllEnvs(); });

  it.each([
    ['anthropic', []],
    ['anthropic', ['--provider', 'anthropic']],
    ['openai', []],
    ['openai', ['--provider', 'openai']],
    ['openai_responses', ['--provider', 'responses']],
  ] as const)('selects %s from a clean home with %j', async (provider, flags) => {
    const prefix = provider === 'anthropic' ? 'ANTHROPIC' : 'OPENAI';
    const url = 'http://127.0.0.1:12345/v1';
    vi.stubEnv(`${prefix}_API_KEY`, 'fixture-secret');
    vi.stubEnv(`${prefix}_BASE_URL`, url);
    vi.stubEnv(`${prefix}_MODEL`, 'test-deployment');
    const opts = shell([...flags]);
    const dir = await mkdtemp(join(tmpdir(), 'direct-tui-'));
    const homeDir = join(dir, 'home');
    const workDir = join(dir, 'work');
    await mkdir(join(workDir, '.git'), { recursive: true });
    const harness = createKimiHarness({ homeDir, identity: createKimiCodeHostIdentity('test') });
    try {
      expect(process.env['KIMI_MODEL_NAME']).toBe('test-deployment');
      const config = await harness.getConfig();
      const selection = lazyModelSelection(config, resolveCliModelAlias(opts, config.models) ?? config.defaultModel);
      expect(selection).toMatchObject({ model: ENV_MODEL_ALIAS_KEY, maxContextTokens: 500000 });
      const model = config.models?.[ENV_MODEL_ALIAS_KEY];
      expect(model?.model).toBe('test-deployment');
      expect(config.providers?.[model!.provider]).toMatchObject({
        type: provider, baseUrl: url, apiKey: 'fixture-secret',
      });
      const session = await harness.createSession({ workDir, model: selection.model });
      expect(await session.getStatus()).toMatchObject({ model: ENV_MODEL_ALIAS_KEY, maxContextTokens: 500000 });
      const written = await readFile(join(homeDir, 'config.toml'), 'utf8').catch((err: NodeJS.ErrnoException) => {
        if (err.code === 'ENOENT') return '';
        throw err;
      });
      expect(written).not.toContain('fixture-secret');
    } finally {
      await harness.close();
      await rm(dir, { recursive: true, force: true, maxRetries: 4 });
    }
  }, 60000);

  it('applies explicit key, model, URL and budgets across both bootstrap passes', () => {
    vi.stubEnv('ANTHROPIC_MODEL', 'old');
    vi.stubEnv('KIMI_MODEL_NAME', 'old');
    vi.stubEnv('KIMI_BASE_URL', 'http://127.0.0.1:1');
    shell(['--provider', 'anthropic', '-m', 'new', '--api-key', 'new-key',
      '--base-url', 'http://127.0.0.1:2', '--context-window', '222222', '--max-tokens', '3333']);
    expect(process.env).toMatchObject({
      KIMI_PROVIDER: 'anthropic', KIMI_MODEL_NAME: 'new', KIMI_MODEL_API_KEY: 'new-key',
      KIMI_BASE_URL: 'http://127.0.0.1:2', KIMI_CONTEXT_WINDOW: '222222', KIMI_MAX_TOKENS: '3333',
    });
  });

  it('does not silently choose between two provider models', () => {
    vi.stubEnv('OPENAI_MODEL', 'one');
    vi.stubEnv('ANTHROPIC_MODEL', 'two');
    shell([]);
    expect(process.env['KIMI_PROVIDER']).toBeUndefined();
    expect(process.env['KIMI_MODEL_NAME']).toBeUndefined();
    shell(['--provider', 'anthropic']);
    expect(process.env['KIMI_MODEL_NAME']).toBe('two');
  });

  it('keeps an unqualified alias local and rejects empty keys', () => {
    shell(['-m', 'local-alias']);
    expect(process.env['KIMI_MODEL_NAME']).toBeUndefined();
    expect(() => shell(['--api-key', '  '])).toThrow('API key cannot be empty');
  });
});
