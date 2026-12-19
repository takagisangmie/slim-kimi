import type { IFileSystemStorageService } from '#/persistence/interface/storage';

export type CloudPrimitive = boolean | number | string | undefined | null;
export type CloudProperties = Record<string, CloudPrimitive>;
export type CloudContext = Record<string, CloudPrimitive>;

export interface CloudEvent {
  readonly event_id: string;
  device_id: string | null;
  session_id: string | null;
  readonly event: string;
  readonly timestamp: number;
  readonly properties: CloudProperties;
}

export interface EnrichedCloudEvent extends CloudEvent {
  readonly context: CloudContext;
  user_id?: string;
}

export interface CloudPayload {
  readonly user_id: string;
  readonly events: readonly Record<string, CloudPrimitive>[];
}

export interface CloudTransportOptions {
  readonly storage: IFileSystemStorageService;
  readonly deviceId: string;
  readonly endpoint?: string;
  readonly resolveEndpoint?: () => string | undefined;
  readonly getAccessToken?: () => string | null | Promise<string | null>;
  readonly fetchImpl?: typeof fetch;
  readonly retryBackoffsMs?: readonly number[];
  readonly requestTimeoutMs?: number;
  readonly sleep?: (ms: number, signal?: AbortSignal) => Promise<void>;
  readonly now?: () => number;
}

export const SERVER_EVENT_PREFIX = 'kfc_';
export const USER_ID_PREFIX = 'kfc_device_id_';
export const DISK_EVENT_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;
export const RETRY_BACKOFFS_MS = [1_000, 4_000, 16_000] as const;

export class CloudTransport {
  constructor(_options: CloudTransportOptions) {}
  async send(_events: readonly EnrichedCloudEvent[], _signal?: AbortSignal): Promise<void> {}
  async saveToDisk(_events: readonly EnrichedCloudEvent[]): Promise<void> {}
  async retryDiskEvents(): Promise<void> {}
}
