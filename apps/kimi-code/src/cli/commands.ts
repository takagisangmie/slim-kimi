import { CLI_COMMAND_NAME } from '#/constant/app';
import { registerMigrateCommand, type MigrateCommandOptions } from '#/migration/index';
import { registerImportSessionsCommand } from '#/session-import/index';
import { Command, InvalidArgumentError, Option } from 'commander';

import { EXEC_SERVER_COMMAND } from './exec-server';
import type { CLIOptions, CliPermission, CliProvider } from './options';
import { registerAcpCommand } from './sub/acp';
import { registerDoctorCommand } from './sub/doctor';
import { registerExportCommand } from './sub/export';
import { registerForkCommand } from './sub/fork';
import { registerProviderCommand } from './sub/provider';
import { registerSessionCommand } from './sub/session';

export type MainCommandHandler = (opts: CLIOptions) => void;
export type MigrateCommandHandler = (options: MigrateCommandOptions) => void;
export type PluginNodeRunnerHandler = (entry: string, args: readonly string[]) => void;
export type ExecServerCommandHandler = (listen: string) => void;

function parsePositiveIntOption(flagName: string) {
  return (value: string): number => {
    const trimmed = value.trim();
    if (!/^\d+$/.test(trimmed)) {
      throw new InvalidArgumentError(`${flagName} must be a positive integer.`);
    }
    const parsed = Number.parseInt(trimmed, 10);
    if (!Number.isSafeInteger(parsed) || parsed <= 0) {
      throw new InvalidArgumentError(`${flagName} must be a positive integer.`);
    }
    return parsed;
  };
}

export function createProgram(
  version: string,
  onMain: MainCommandHandler,
  onMigrate: MigrateCommandHandler,
  onPluginNodeRunner: PluginNodeRunnerHandler = () => {},
  _onUpgrade: unknown = () => {},
  _onUpdateDownload: unknown = () => {},
  onExecServer: ExecServerCommandHandler = () => {},
): Command {
  const versionOutput = version.startsWith('slim-kimi ') ? version : `slim-kimi ${version}`;
  const program = new Command(CLI_COMMAND_NAME)
    .description('Slim standalone terminal coding agent')
    .version(versionOutput, '-V, --version')
    .allowUnknownOption(false)
    .enablePositionalOptions()
    .configureHelp({ helpWidth: 100 })
    .helpOption('-h, --help', 'Show help.')
    .usage('[options] [command]');

  program
    .addOption(
      new Option(
        '-S, --session [id]',
        'Resume a session. With ID: resume that session. Without ID: interactively pick.',
      ).argParser((val: string | boolean) => (val === true ? '' : (val as string))),
    )
    .addOption(
      new Option('-r, --resume [id]')
        .hideHelp()
        .argParser((val: string | boolean) => (val === true ? '' : (val as string))),
    )
    .option('-c, --continue', 'Continue the previous session for the working directory.', false)
    .addOption(new Option('-C').hideHelp().default(false))
    .option('-y, --yolo', 'Start in Ask When Needed mode: routine edits and commands run automatically; risky actions, questions, and plans still ask.', false)
    .option('--auto', 'Start in Never Ask mode: everything runs and is decided automatically; only plans in Plan mode wait for your review.', false)
    .addOption(
      new Option(
        '--provider <provider>',
        'Direct LLM wire protocol provider (anthropic, openai, responses).',
      )
        .choices(['anthropic', 'openai', 'responses', 'openai_responses'])
        .argParser((value: string): CliProvider => {
          const lower = value.trim().toLowerCase();
          return lower === 'openai_responses' ? 'responses' : (lower as CliProvider);
        }),
    )
    .option('--base-url <url>', 'Override the provider API base URL.')
    .option('--api-key <key>', 'Direct API key for this invocation. Prefer a provider environment variable.')
    .addOption(
      new Option(
        '--permission <mode>',
        'Tool permission mode: allow, ask, or deny.',
      ).choices(['allow', 'ask', 'deny']),
    )
    .option(
      '--dangerously-skip-permissions',
      'Alias for --permission allow: run tools without interactive approval.',
      false,
    )
    .addOption(
      new Option(
        '-m, --model <model>',
        'LLM model name or alias to use for this invocation.',
      ),
    )
    .addOption(
      new Option(
        '--max-tokens <n>',
        'Maximum output tokens per response (default: 131072, or KIMI_MAX_TOKENS).',
      ).argParser(parsePositiveIntOption('--max-tokens')),
    )
    .addOption(
      new Option(
        '--context-window <n>',
        'Context window token budget (default: 500000, or KIMI_CONTEXT_WINDOW).',
      ).argParser(parsePositiveIntOption('--context-window')),
    )
    .addOption(
      new Option(
        '-p, --prompt [prompt]',
        'Run one prompt non-interactively and print the response. Use --stdin or --file to read the prompt.',
      ),
    )
    .option('--print', 'Run one prompt non-interactively and exit (alias for -p/--prompt).', false)
    .option('--stdin', 'Read the prompt from standard input. Requires --prompt.', false)
    .option('--file <file-path>', 'Read the prompt from a file. Requires --prompt.')
    .addOption(
      new Option(
        '--output-format <format>',
        'Output format for prompt mode (text, json, stream-json). Defaults to text.',
      ).choices(['text', 'json', 'stream-json']),
    )
    .addOption(
      new Option(
        '--skills-dir <dir>',
        'Load skills from this directory instead of auto-discovered user and project directories. Can be repeated.',
      )
        .argParser((value: string, previous: string[] | undefined) => [...(previous ?? []), value])
        .default([]),
    )
    .addOption(
      new Option(
        '--agent <name>',
        'Agent profile to start the new session with. Custom profiles are discovered from agent directories or loaded via --agent-file. Cannot be combined with --session/--continue.',
      )
        .argParser((value: string, previous: string | undefined) => {
          if (previous !== undefined) {
            throw new InvalidArgumentError('--agent may only be specified once.');
          }
          return value;
        })
        .conflicts('agentFile'),
    )
    .addOption(
      new Option(
        '--agent-file <path>',
        'Load an agent definition from a Markdown file and select it for the new session. Cannot be combined with --session/--continue.',
      )
        .argParser((value: string, previous: string[] | undefined) => {
          if ((previous?.length ?? 0) > 0) {
            throw new InvalidArgumentError('--agent-file may only be specified once.');
          }
          return [value];
        })
        .conflicts('agent')
        .default([]),
    )
    .addOption(
      new Option(
        '--add-dir <dir>',
        'Add an additional workspace directory for this session only. Saved with the session and loaded again on resume. Can be repeated.',
      )
        .argParser((value: string, previous: string[] | undefined) => [...(previous ?? []), value])
        .default([]),
    )
    .addOption(new Option('--yes').hideHelp().default(false))
    .addOption(new Option('--auto-approve').hideHelp().default(false))
    .addOption(
      new Option('--environment <id>', 'Bind the new session to the configured environment <id>.')
        .hideHelp(),
    )
    .addOption(
      new Option(
        '--environment-cwd <path>',
        'Set the working directory on the environment selected by --environment.',
      ).hideHelp(),
    )
    .addOption(
      new Option('-w, --worktree [name]', 'Start a new session in a new git worktree, optionally named <name>.')
        .hideHelp()
        .argParser((val: string | boolean) => (val === true ? '' : (val as string))),
    )
    .addOption(
      new Option('--worktree-base <ref>', 'Create the -w worktree from <ref> instead of HEAD.').hideHelp(),
    )
    .option('--plan', 'Start in plan mode.', false);

  registerExportCommand(program);
  registerForkCommand(program);
  registerProviderCommand(program);
  registerSessionCommand(program);
  registerAcpCommand(program);
  registerDoctorCommand(program);
  registerMigrateCommand(program, onMigrate);
  registerImportSessionsCommand(program);

  program
    .command('__plugin_run_node', { hidden: true })
    .argument('<entry>')
    .argument('[args...]')
    .allowUnknownOption(true)
    .action((entry: string, args: string[]) => {
      onPluginNodeRunner(entry, args);
    });

  program
    .command(EXEC_SERVER_COMMAND, { hidden: true })
    .option('--listen <transport>', 'Transport to listen on. Only "stdio" is supported.', 'stdio')
    .allowExcessArguments(false)
    .action((options: { listen: string }) => {
      onExecServer(options.listen);
    });

  program.argument('[args...]').action((args: string[]) => {
    const raw = program.opts<Record<string, unknown>>();
    const positionalPrompt =
      args.length === 1 &&
      raw['print'] === true &&
      raw['prompt'] === undefined &&
      raw['stdin'] !== true &&
      raw['file'] === undefined
        ? args[0]
        : undefined;
    if (args.length > 0 && positionalPrompt === undefined) {
      program.error(`unknown command '${args[0]}'. See '${CLI_COMMAND_NAME} --help'.`);
    }

    const rawSession = raw['session'] ?? raw['resume'];
    const sessionValue = rawSession === true ? '' : (rawSession as string | undefined);
    const yoloValue = raw['yolo'] === true || raw['yes'] === true || raw['autoApprove'] === true;
    const autoValue = raw['auto'] === true;
    const dangerouslySkip = raw['dangerouslySkipPermissions'] === true;
    const permissionValue = (raw['permission'] as CliPermission | undefined) ?? (dangerouslySkip ? 'allow' : undefined);
    const printFlag = raw['print'] === true || raw['prompt'] !== undefined;

    const opts: CLIOptions = {
      session: sessionValue,
      continue: raw['continue'] === true || raw['C'] === true,
      yolo: yoloValue,
      auto: autoValue,
      plan: raw['plan'] as boolean,
      model: raw['model'] as string | undefined,
      provider: raw['provider'] as CliProvider | undefined,
      baseUrl: raw['baseUrl'] as string | undefined,
      ...(raw['apiKey'] === undefined ? {} : { apiKey: raw['apiKey'] as string }),
      permission: permissionValue,
      dangerouslySkipPermissions: dangerouslySkip,
      maxTokens: raw['maxTokens'] as number | undefined,
      contextWindow: raw['contextWindow'] as number | undefined,
      outputFormat: raw['outputFormat'] as CLIOptions['outputFormat'],
      print: printFlag,
      prompt: positionalPrompt ?? (raw['prompt'] === true ? undefined : (raw['prompt'] as string | undefined)),
      promptStdin: raw['stdin'] === true,
      promptFile: raw['file'] as string | undefined,
      skillsDirs: raw['skillsDir'] as string[],
      agent: raw['agent'] as string | undefined,
      agentFiles: raw['agentFile'] as string[],
      addDirs: raw['addDir'] as string[],
      environment: raw['environment'] as string | undefined,
      environmentCwd: raw['environmentCwd'] as string | undefined,
      worktree: raw['worktree'] === true ? '' : (raw['worktree'] as string | undefined),
      worktreeBase: raw['worktreeBase'] as string | undefined,
    };

    onMain(opts);
  });

  return program;
}
