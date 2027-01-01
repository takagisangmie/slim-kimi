import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

import { createKimiHarness, type Session } from '@moonshot-ai/kimi-code-sdk';
import { call, httpError, say, startFakeModel } from '@moonshot-ai/testkit/model';
import { expect, it, vi } from 'vitest';

import { applyCliEnvOverrides } from '#/cli/cli-env-overrides';
import { createKimiCodeHostIdentity } from '#/cli/host-identity';

async function turn(session: Session, text: string): Promise<void> {
  const ended = Promise.withResolvers<string>();
  const unsubscribe = session.onEvent((event) => {
    if (event.type === 'turn.ended') ended.resolve(event.reason);
  });
  try {
    await session.prompt(text);
    expect(await ended.promise).toBe('completed');
  } finally {
    unsubscribe();
  }
}

// Exercise the SDK and real protocol clients over loopback HTTP. Recreating
// the harness ensures that resume cannot pass by reusing the old requester.
it.each([
  ['anthropic', '/v1/messages'],
  ['openai', '/v1/chat/completions'],
  ['responses', '/v1/responses'],
] as const)('sends the active conversation ID on %s requests', async (provider, route) => {
  const root = await mkdtemp(join(tmpdir(), 'session-header-'));
  const homeDir = join(root, 'home');
  const workDir = join(root, 'project');
  await mkdir(homeDir, { recursive: true });
  await writeFile(join(homeDir, 'config.toml'), '[prompt_prediction]\nenabled = false\n');
  await mkdir(join(workDir, '.git'), { recursive: true });
  await writeFile(join(workDir, 'fixture.txt'), 'tool-result-from-disk');
  // Direct protocols omit the vendor-specific step metadata used by the fake
  // server to distinguish compaction from other tool-free requests.
  let compacting = false;
  const server = await startFakeModel({ roleOf: () => compacting ? 'compaction' : undefined });
  const create = () => createKimiHarness({ homeDir, identity: createKimiCodeHostIdentity('test') });
  const env: Record<string, string> = {};
  applyCliEnvOverrides({
    provider,
    baseUrl: provider === 'anthropic' ? server.origin : server.baseUrl,
    model: 'testkit-model',
    apiKey: 'local-fixture',
  }, env);
  for (const [key, value] of Object.entries(env)) vi.stubEnv(key, value);
  vi.stubEnv('KIMI_CODE_MODEL_CATALOG_REFRESH_ON_START', '0');
  vi.stubEnv('KIMI_CODE_MODEL_CATALOG_REFRESH_INTERVAL_MS', '0');
  let harness = create();
  try {
    server.script(httpError(503), say('ready'), call('Read', { path: 'fixture.txt' }),
      say('read done'), say('resumed'), say('new session'));
    server.lane('compaction').script(say('summary'));
    const first = await harness.createSession({ workDir });
    await turn(first, 'hello');
    await turn(first, 'read the fixture');
    const compacted = Promise.withResolvers<void>();
    const unsubscribe = first.onEvent((event) => {
      if (event.type === 'compaction.completed') compacted.resolve();
      if (event.type === 'compaction.cancelled' || event.type === 'error') {
        compacted.reject(new Error(event.type));
      }
    });
    compacting = true;
    try {
      await first.compact();
      await compacted.promise;
    } finally {
      compacting = false;
      unsubscribe();
    }
    await harness.close();

    harness = create();
    const resumed = await harness.resumeSession({ id: first.id });
    await turn(resumed, 'continue');
    const next = await harness.createSession({ workDir });
    await turn(next, 'new');
    expect(next.id).not.toBe(first.id);
    const main = server.requests('main');
    expect(main).toHaveLength(6);
    expect(main[3]?.rawBody).toContain('tool-result-from-disk');
    expect(server.requests('compaction')).toHaveLength(1);
    for (const request of server.requests()) {
      expect(request.path.split('?')[0]).toBe(route);
      const id = request === main.at(-1) ? next.id : first.id;
      expect(request.headers['x-session-id']).toBe(id);
      expect(request.body).toMatchObject(provider === 'anthropic'
        ? { metadata: { user_id: id } }
        : { prompt_cache_key: id });
    }
  } finally {
    await harness.close();
    await server.close();
    await rm(root, { recursive: true, force: true, maxRetries: 5 });
  }
}, 90_000);
