import { resolveKimiHome, type KimiConfig, type TelemetryClient } from '@moonshot-ai/kimi-code-sdk/lite';

import type { PromptHarness } from './prompt-session';

export interface CliTelemetryBootstrap {
  readonly homeDir: string;
  readonly deviceId: string;
  readonly firstLaunch: boolean;
}

export interface InitializeCliTelemetryOptions {
  readonly harness: PromptHarness;
  readonly bootstrap: CliTelemetryBootstrap;
  readonly config: Pick<KimiConfig, 'defaultModel' | 'telemetry'>;
  readonly version: string;
  readonly uiMode: string;
  readonly model?: string;
  readonly sessionId?: string;
}

export function createCliTelemetryBootstrap(): CliTelemetryBootstrap {
  return { homeDir: resolveKimiHome(), deviceId: 'slim-kimi-local', firstLaunch: false };
}

export function initializeCliTelemetry(_options: InitializeCliTelemetryOptions): void {}

export interface InitializeServerTelemetryOptions {
  readonly version: string;
}

export function initializeServerTelemetry(_options: InitializeServerTelemetryOptions): TelemetryClient {
  return {
    track: () => {},
    withContext: () => ({
      track: () => {},
      withContext: function self() { return this; },
      setContext: () => {},
      setIdentity: () => {},
      flush: async () => {},
    }),
    setContext: () => {},
    setIdentity: () => {},
    flush: async () => {},
  };
}
