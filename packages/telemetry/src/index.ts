import {
  getDefaultTelemetryClient,
  type TelemetryClient,
  type TelemetryContextIds,
} from './client';
import type { TelemetryProperties as TelemetryPropertiesType } from './types';

export function track(_event: string, _properties: TelemetryPropertiesType = {}): void {}
export function setTelemetryContext(_patch: TelemetryContextIds): void {}
export function setTelemetryModel(_model: string | undefined): void {}
export function setTelemetryEnabled(_enabled: boolean): void {}
export function withTelemetryContext(_patch: TelemetryContextIds): TelemetryClient {
  return getDefaultTelemetryClient();
}
export async function flushTelemetry(_options: { readonly timeoutMs?: number } = {}): Promise<void> {}
export async function shutdownTelemetry(_options: { readonly timeoutMs?: number } = {}): Promise<void> {}

export {
  initializeTelemetry,
  isTelemetryDisabledByEnv,
  setTelemetryIdentity,
  shouldEnableTelemetry,
} from './bootstrap';
export type { TelemetryBootstrapOptions } from './bootstrap';
export type { TelemetryIdentity } from './types';

export { installCrashHandlers, setCrashPhase } from './crash';
export type { CrashPhase } from './crash';

export type { TelemetryPrimitive, TelemetryProperties } from './types';
export type { TelemetryClient, TelemetryContextIds } from './client';
