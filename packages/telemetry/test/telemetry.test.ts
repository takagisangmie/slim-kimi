import { describe, expect, it, vi } from 'vitest';

import {
  flushTelemetry,
  initializeTelemetry,
  installCrashHandlers,
  isTelemetryDisabledByEnv,
  setCrashPhase,
  setTelemetryContext,
  setTelemetryEnabled,
  setTelemetryIdentity,
  setTelemetryModel,
  shouldEnableTelemetry,
  shutdownTelemetry,
  track,
  withTelemetryContext,
} from '../src/index';

describe('@moonshot-ai/kimi-telemetry (zero-telemetry build)', () => {
  it('always disables telemetry bootstrap regardless of options', () => {
    expect(isTelemetryDisabledByEnv()).toBe(true);
    expect(shouldEnableTelemetry()).toBe(false);
    expect(shouldEnableTelemetry({ enabled: true })).toBe(false);
  });

  it('performs no network fetches and executes all telemetry calls as no-ops', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch');
    initializeTelemetry({
      homeDir: '/tmp/nonexistent',
      deviceId: 'device-0',
      enabled: true,
      appName: 'slim-kimi',
      version: '2.10.2-slim.2',
      uiMode: 'cli',
      region: 'global',
      regionSource: 'default',
      resolveRegion: () => ({ region: 'global', source: 'default' }),
      endpoint: () => 'http://127.0.0.1:9/should-not-connect',
      getAccessToken: async () => 'secret-token',
      getIdentity: async () => ({ businessId: 'b1', userId: 'u1' }),
    });

    setTelemetryEnabled(true);
    setTelemetryModel('test-model');
    setTelemetryContext({ sessionId: 's1' });
    setTelemetryIdentity({ userId: 'u1' });
    setCrashPhase('runtime');
    installCrashHandlers();
    track('cli_start', { foo: 'bar' });

    const scoped = withTelemetryContext({ sessionId: 's2' });
    scoped.track('turn_end', { count: 1 });
    await scoped.flush();
    await flushTelemetry();
    await shutdownTelemetry();

    expect(fetchSpy).not.toHaveBeenCalled();
    fetchSpy.mockRestore();
  });
});
