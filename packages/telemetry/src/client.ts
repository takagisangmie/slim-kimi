import type { TelemetryIdentity, TelemetryProperties } from './types';

export interface TelemetryContextIds {
  readonly deviceId?: string | null;
  readonly sessionId?: string | null;
}

export interface TelemetryShutdownOptions {
  readonly timeoutMs?: number;
}

export class TelemetryClient {
  setContext(_input: TelemetryContextIds): void {}
  setUnexpectedErrorHandler(_handler: ((error: Error) => void) | null): void {}
  withContext(_input: TelemetryContextIds): TelemetryClient {
    return this;
  }
  setIdentity(_identity: TelemetryIdentity | null): void {}
  setEnabled(_enabled: boolean): void {}
  setModel(_model: string): void {}
  track(_event: string, _properties: TelemetryProperties = {}): void {}
  flushSync(): void {}
  async flush(_signal?: AbortSignal): Promise<void> {}
  teardown(): void {}
}

const noopClient = new TelemetryClient();

export function getDefaultTelemetryClient(): TelemetryClient {
  return noopClient;
}

export function track(_event: string, _properties: TelemetryProperties = {}): void {}
export function setContext(_patch: TelemetryContextIds): void {}
export function setEnabled(_enabled: boolean): void {}
export function withContext(_patch: TelemetryContextIds): TelemetryClient {
  return noopClient;
}
export async function shutdown(_options: TelemetryShutdownOptions = {}): Promise<void> {}
