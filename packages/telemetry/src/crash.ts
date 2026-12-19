import type { TelemetryClient } from './client';

export type CrashPhase = 'startup' | 'runtime' | 'shutdown';

export function setCrashPhase(_nextPhase: CrashPhase): void {}
export function installCrashHandlers(): () => void {
  return () => {};
}
export function installCrashHandlersForClient(_client: TelemetryClient): () => void {
  return () => {};
}
export function uninstallCrashHandlers(): void {}
