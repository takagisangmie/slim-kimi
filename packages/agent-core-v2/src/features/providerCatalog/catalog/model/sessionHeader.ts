import { randomUUID } from 'node:crypto';

import { createLlmHeadersTimeoutFetch } from '@moonshot-ai/core/llm/transport/headers-timeout';

let fallbackId: string | undefined;

export function sessionHeaderValue(sessionId?: string): string {
  const value = sessionId?.replace(/[^\x20-\x7e]/g, '').trim().slice(0, 256).trimEnd();
  if (value && !/^(null|undefined)$/i.test(value)) return value;
  return (fallbackId ??= randomUUID());
}

// Capture the session per requester. A shared catalog may serve several sessions
// concurrently, and cache keys can carry extra suffixes such as :kc_auto_review.
export function createModelFetch(sessionId?: string, transport?: typeof fetch): typeof fetch {
  const id = sessionHeaderValue(sessionId);
  return (input, init) => {
    const headers = new Headers(init?.headers ?? (input instanceof Request ? input.headers : undefined));
    headers.set('x-session-id', id);
    return (transport ?? createLlmHeadersTimeoutFetch())(input, { ...init, headers });
  };
}
