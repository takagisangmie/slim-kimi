import type { ServicesAccessor } from '#/_base/di/instantiation';
import type { KimiRegionResolution } from '#/features/serviceRegion/resolve';
import type { IBootstrapService } from '#/app/bootstrap/bootstrap';
import type { IFileSystemStorageService } from '#/persistence/interface/storage';

import type { TelemetryIdentity } from './context';
import type { CloudContext, CloudPrimitive, CloudProperties, EnrichedCloudEvent } from './cloudTransport';
import type { ITelemetryAppender, TelemetryAppenderRecord } from './telemetry';

export type { CloudContext, CloudPrimitive, CloudProperties, EnrichedCloudEvent };

export interface CloudAppenderOptions {
  readonly storage: IFileSystemStorageService;
  readonly bootstrap: IBootstrapService;
  readonly resolveRegion: () => KimiRegionResolution;
  readonly deviceId: string;
  readonly sessionId?: string;
  readonly appName: string;
  readonly uiMode?: string;
  readonly model?: string;
  readonly buildSha?: string;
  readonly terminal?: string;
  readonly locale?: string;
  readonly getAccessToken?: () => string | null | Promise<string | null>;
  readonly getIdentity?: () => Promise<TelemetryIdentity | null>;
  readonly endpoint?: string;
  readonly flushThreshold?: number;
  readonly flushIntervalMs?: number;
  readonly fetchImpl?: typeof fetch;
  readonly retryBackoffsMs?: readonly number[];
  readonly requestTimeoutMs?: number;
  readonly sleep?: (ms: number, signal?: AbortSignal) => Promise<void>;
  readonly now?: () => number;
}

export interface CloudAppenderHostOptions {
  readonly deviceId: string;
  readonly appName: string;
  readonly uiMode?: string;
  readonly model?: string;
  readonly buildSha?: string;
  readonly sessionId?: string;
  readonly getAccessToken?: () => string | null | Promise<string | null>;
  readonly getIdentity?: () => Promise<TelemetryIdentity | null>;
}

export function createCloudAppender(
  _accessor: ServicesAccessor,
  _host: CloudAppenderHostOptions,
): CloudAppender {
  return new CloudAppender();
}

export class CloudAppender implements ITelemetryAppender {
  constructor(_options?: CloudAppenderOptions) {}
  setIdentity(_identity: TelemetryIdentity | null): void {}
  async refreshIdentity(): Promise<void> {}
  track(_record: TelemetryAppenderRecord): void {}
  async flush(): Promise<void> {}
  async shutdown(): Promise<void> {}
  startPeriodicFlush(): void {}
  stopPeriodicFlush(): void {}
  async retryDiskEvents(): Promise<void> {}
}
