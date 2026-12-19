import type { TelemetryIdentity, TelemetryRegion, TelemetryRegionResolution } from './types';

export const TELEMETRY_DISABLE_ENV = 'KIMI_DISABLE_TELEMETRY';

export interface TelemetryBootstrapOptions {
  readonly enabled?: boolean;
  readonly initiallyEnabled?: boolean;
  readonly homeDir: string;
  readonly deviceId: string;
  readonly sessionId?: string;
  readonly appName: string;
  readonly version: string;
  readonly uiMode?: string;
  readonly model?: string;
  readonly buildSha?: string;
  readonly terminal?: string;
  readonly locale?: string;
  readonly region?: TelemetryRegion;
  readonly regionSource?: string;
  readonly resolveRegion?: () => TelemetryRegionResolution;
  readonly getAccessToken?: () => string | null | Promise<string | null>;
  readonly getIdentity?: () => Promise<TelemetryIdentity | null>;
  readonly onUnexpectedError?: (error: Error) => void;
  readonly endpoint?: string | (() => string | undefined);
}

export function isTelemetryDisabledByEnv(_env: NodeJS.ProcessEnv = process.env): boolean {
  return true;
}

export function shouldEnableTelemetry(
  _input: { readonly enabled?: boolean; readonly env?: NodeJS.ProcessEnv } = {},
): boolean {
  return false;
}

export function initializeTelemetry(_options: TelemetryBootstrapOptions): void {}

export function setTelemetryIdentity(_identity: TelemetryIdentity | null): void {}
