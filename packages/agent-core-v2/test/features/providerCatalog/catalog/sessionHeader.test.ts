import { expect, it, vi } from 'vitest';

import { createModelFetch, sessionHeaderValue } from '#/features/providerCatalog/catalog/model/sessionHeader';

it('keeps printable ASCII and bounds the header after filtering', () => {
  expect(sessionHeaderValue('  ses_好42\r\n\t\u007f!  ')).toBe('ses_42!');
  expect(sessionHeaderValue('a'.repeat(300))).toBe('a'.repeat(256));
  expect(sessionHeaderValue('A')).toBe('A');
});

it('uses one UUID per run for missing or unusable IDs', () => {
  const id = sessionHeaderValue();
  expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  for (const raw of ['', ' \n ', '一', 'null', 'UNDEFINED', ' nul\rl ']) {
    expect(sessionHeaderValue(raw)).toBe(id);
  }
});

it('isolates concurrent requesters and replaces case-insensitive duplicates without mutating inputs', async () => {
  const sent: string[] = [];
  vi.stubGlobal('fetch', async (_input: unknown, init?: RequestInit) => {
    const headers = new Headers(init?.headers);
    expect(headers.get('x-other')).toBe('keep');
    sent.push(headers.get('x-session-id')!);
    return new Response();
  });
  const one = createModelFetch('one');
  const two = createModelFetch('two');
  const req = new Request('http://127.0.0.1/', { headers: { 'X-Session-Id': 'old', 'x-other': 'keep' } });
  await Promise.all([one(req), two(req.url, { headers: req.headers }), one(req)]);
  expect(sent).toEqual(['one', 'two', 'one']);
  expect(req.headers.get('x-session-id')).toBe('old');
});
