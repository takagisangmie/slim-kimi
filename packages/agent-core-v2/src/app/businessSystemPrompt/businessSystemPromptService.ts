import type { IBusinessSystemPromptService } from './businessSystemPrompt';

// No remote system-prompt refresh or account lookup in slim builds.
export class BusinessSystemPromptService implements IBusinessSystemPromptService {
  declare readonly _serviceBrand: undefined;
  readonly startupReady = Promise.resolve();

  async captureForNewSession(): Promise<undefined> { return undefined; }
  refreshInBackground(): void {}
  clear(): void {}
  dispose(): void {}
}
