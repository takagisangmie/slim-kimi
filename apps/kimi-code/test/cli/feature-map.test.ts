import { Help } from 'commander';
import { describe, expect, it } from 'vitest';

import { createProgram } from '#/cli/commands';

describe('slim-kimi CLI surface', () => {
  it('registers all required CLI options, subcommands, and version output', () => {
    const program = createProgram(
      '2.11.0-slim.1',
      () => {},
      () => {},
    );
    const help = new Help();
    const visibleOptions = new Set(
      help.visibleOptions(program).map((option) => option.long ?? option.short),
    );
    const visibleCommands = new Set(
      help.visibleCommands(program).map((command) => command.name()),
    );

    for (const flag of [
      '--provider',
      '--base-url',
      '--api-key',
      '--permission',
      '--dangerously-skip-permissions',
      '--model',
      '--max-tokens',
      '--context-window',
      '--print',
      '--output-format',
      '--continue',
      '--session',
      '--version',
    ]) {
      expect(visibleOptions.has(flag), `missing option ${flag}`).toBe(true);
    }

    for (const cmd of ['acp', 'export', 'fork', 'provider', 'session', 'doctor', 'migrate', 'import-sessions']) {
      expect(visibleCommands.has(cmd), `missing subcommand ${cmd}`).toBe(true);
    }
    expect(visibleCommands.has('vis')).toBe(false);
    expect(visibleCommands.has('login')).toBe(false);
    expect(visibleCommands.has('upgrade')).toBe(false);
    expect(program.version()).toBe('slim-kimi 2.11.0-slim.1');
  });
});
