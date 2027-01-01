import { describe, expect, it } from 'vitest';

import {
  HEAD_TAIL_RETENTION_STRATEGY_ID,
  defaultCompactionRetention,
  defaultTokenEstimate,
  type CompactionRetentionStrategy,
} from '#/agent/contextMemory/compactionRetention';
import { createUserMessage, createAssistantMessage } from '@moonshot-ai/core/llm/message';
import { RuntimeCompactionStrategy } from '#/features/compaction/strategy';

describe('default compaction thresholds', () => {
  it('reserves response context by default before the ratio threshold is reached', () => {
    const strategy = new RuntimeCompactionStrategy(() => ({ model: { maxContextSize: 256_000 } }));

    expect(strategy.shouldCompact(210_000)).toBe(true);
    expect(strategy.shouldBlock(210_000)).toBe(true);
  });

  it('ignores reserved context when the reserve is not smaller than the model window', () => {
    const strategy = new RuntimeCompactionStrategy(() => ({
      model: { maxContextSize: 32_000 },
      reservedContextSize: 50_000,
    }));

    const implicit = new RuntimeCompactionStrategy(() => ({ model: { maxContextSize: 32_000 } }));
    expect(implicit.shouldCompact(23_999)).toBe(false);
    expect(implicit.shouldCompact(24_000)).toBe(true);
    expect(strategy.shouldCompact(1)).toBe(false);
    expect(strategy.shouldBlock(1)).toBe(false);
    expect(strategy.shouldCompact(24_000)).toBe(false);
    expect(strategy.shouldBlock(27_200)).toBe(true);
  });

  it.each([
    { name: '64k window scales reserve to 16k and applies hysteresis', maxSize: 64_000, config: {}, overhead: 2_000, expected: 34_000 },
    { name: '128k window scales reserve to 32768 and applies hysteresis', maxSize: 131_072, config: {}, overhead: 1_072, expected: 72_656 },
    { name: '1M window aligns with the 85% ratio threshold and hysteresis', maxSize: 1_048_576, config: {}, overhead: 48_576, expected: 619_891 },
    { name: '32k window scales reserve to 8k with hysteresis', maxSize: 32_000, config: {}, overhead: 1_000, expected: 17_000 },
    { name: 'zero reserve uses the ratio threshold with hysteresis', maxSize: 10_000, config: { reservedContextSize: 0 }, overhead: 500, expected: 5_875 },
    { name: 'overhead above the soft target keeps the hard-ceiling floor', maxSize: 10_000, config: { reservedContextSize: 0 }, overhead: 9_000, expected: 500 },
    { name: 'overhead above the hard ceiling clamps to zero', maxSize: 10_000, config: { reservedContextSize: 0 }, overhead: 9_600, expected: 0 },
    { name: 'high overhead falls back to the hard-window viable floor', maxSize: 8_000, config: { reservedContextSize: 0 }, overhead: 6_600, expected: 1_000 },
    { name: 'heavy tool schemas keep a viable floor within a 5% output reserve', maxSize: 20_000, config: { reservedContextSize: 4_000 }, overhead: 18_032, expected: 968 },
    { name: 'unknown window leaves the budget unbounded', maxSize: 0, config: {}, overhead: 500, expected: Number.POSITIVE_INFINITY },
  ])('computes post-compaction message budget: $name', ({ maxSize, config, overhead, expected }) => {
    const strategy = new RuntimeCompactionStrategy(() => ({ model: { maxContextSize: maxSize }, ...config }));

    expect(strategy.postCompactionMessageBudget(overhead)).toBe(expected);
  });
});

describe('RuntimeCompactionStrategy', () => {
  it('uses the resolved model ratios and exposes the configured retention strategy', () => {
    const custom: CompactionRetentionStrategy = {
      id: 'custom-retention',
      retain: () => ({ beforeSummary: [], afterSummary: [], keptUserMessageCount: 0 }),
    };
    const context = {
      model: { maxContextSize: 200_000, maxInputSize: 100_000 },
      compactionTriggerRatio: 0.8,
      reservedContextSize: 10_000,
    };
    const strategy = new RuntimeCompactionStrategy(() => context, custom);

    expect(strategy.retentionStrategy).toBe(custom);
    expect(strategy.postCompactionMessageBudget(5_000)).toBe(55_000);
    expect(new RuntimeCompactionStrategy(() => context).retentionStrategy.id).toBe(HEAD_TAIL_RETENTION_STRATEGY_ID);
  });

  it('prevents narrow 64K retention from exceeding post-compaction hysteresis budget', () => {
    const strategy = new RuntimeCompactionStrategy(() => ({ model: { maxContextSize: 64_000 } }));
    const budget = strategy.postCompactionMessageBudget(2_000);
    const history = Array.from({ length: 20 }, (_, i) =>
      i % 2 === 0
        ? createUserMessage(`User message ${i}: ` + 'x'.repeat(2400))
        : createAssistantMessage([{ type: 'text', text: `Reply ${i}: ` + 'y'.repeat(1200) }]),
    );
    const summaryMessage = createUserMessage('Summary of prior work.');
    const retained = defaultCompactionRetention.retain({
      history,
      compactedCount: 16,
      summaryMessage,
      maxTokens: budget,
      estimate: defaultTokenEstimate,
    });
    const totalRetainedTokens =
      defaultTokenEstimate.messages(retained.beforeSummary) +
      defaultTokenEstimate.message(summaryMessage) +
      defaultTokenEstimate.messages(retained.afterSummary);

    expect(totalRetainedTokens).toBeLessThanOrEqual(budget);
    expect(strategy.shouldCompact(totalRetainedTokens + 2_000)).toBe(false);
  });
});
