import {
  defaultCompactionRetention,
  type CompactionRetentionStrategy,
} from '#/agent/contextMemory/compactionRetention';
import type { ProfileModelContext } from '#/agent/profile/profile';

export const COMPACTION_HYSTERESIS_RETENTION_RATIO = 0.75;
export const COMPACTION_RESERVED_WINDOW_MAX_RATIO = 0.25;

export const DEFAULT_COMPACTION_CONFIG = {
  triggerRatio: 0.85,
  blockRatio: 0.85,
  reservedContextSize: 50_000,
  maxOverflowCompactionAttempts: 3,
} as const;

type CompactionContext = {
  readonly model: Pick<ProfileModelContext['model'], 'maxInputSize' | 'maxContextSize'>;
  readonly compactionTriggerRatio?: number;
  readonly reservedContextSize?: number;
};

function thresholds(context: CompactionContext) {
  const window = context.model.maxInputSize ?? context.model.maxContextSize ?? 0;
  const reserve = context.reservedContextSize ?? Math.min(
    DEFAULT_COMPACTION_CONFIG.reservedContextSize,
    Math.floor(window * COMPACTION_RESERVED_WINDOW_MAX_RATIO),
  );
  const triggerRatio = context.compactionTriggerRatio ?? DEFAULT_COMPACTION_CONFIG.triggerRatio;
  const blockRatio = Math.max(triggerRatio, DEFAULT_COMPACTION_CONFIG.blockRatio);
  const threshold = (ratio: number): number => {
    if (!Number.isFinite(window) || window <= 0) return Infinity;
    return reserve > 0 && reserve < window ? Math.min(window * ratio, window - reserve) : window * ratio;
  };
  return {
    window,
    trigger: threshold(triggerRatio),
    block: threshold(blockRatio),
    checkAfterStep: triggerRatio !== blockRatio,
  };
}

export class RuntimeCompactionStrategy {
  constructor(
    private readonly context: () => CompactionContext,
    readonly retentionStrategy: CompactionRetentionStrategy = defaultCompactionRetention,
  ) {}

  shouldCompact(usedSize: number): boolean {
    return usedSize >= thresholds(this.context()).trigger;
  }

  shouldBlock(usedSize: number): boolean {
    return usedSize >= thresholds(this.context()).block;
  }

  postCompactionMessageBudget(baseOverheadTokens: number): number {
    const { trigger: triggerTarget, window } = thresholds(this.context());
    if (!Number.isFinite(triggerTarget)) return Infinity;
    const softTarget = Math.floor(triggerTarget * COMPACTION_HYSTERESIS_RETENTION_RATIO);
    const overhead = Math.max(0, baseOverheadTokens);
    const outputReserve = Math.min(2_048, Math.floor(window * 0.05));
    const hardBudget = Math.max(0, window - outputReserve - overhead);
    const softBudget = Math.max(0, softTarget - overhead);
    const viableFloor = Math.min(hardBudget, 4_096);
    return Math.floor(Math.max(softBudget, viableFloor));
  }

  get checkAfterStep(): boolean {
    return thresholds(this.context()).checkAfterStep;
  }
}
