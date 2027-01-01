import { fstatSync } from 'node:fs';

import { flushCompileCache } from 'node:module';

import {
  ErrorCodes,
  flushDiagnosticLogs,
  installGlobalProxyDispatcher,
  isKimiError,
  log,
  resolveGlobalLogPath,
  resolveKimiHome,
} from '@moonshot-ai/kimi-code-sdk/lite';
import { takeProgramResumeToken } from '@moonshot-ai/pi-tui';

import { PROCESS_NAME } from '#/constant/app';
import { runHeadlessMigrate, type MigrateCommandOptions } from '#/migration/index';
import { pruneUnusedCompileCaches } from '#/native/compile-cache';
import { installNativeModuleHook } from '#/native/module-hook';
import { cleanupStaleNativeCacheForCurrent, pruneOtherVersionCachesForCurrent } from '#/native/native-assets';
import { runNativeAssetSmokeIfRequested } from '#/native/smoke';
import { startupTrace } from '#/utils/startup-trace';

import { applyCliEnvOverrides } from './cli-env-overrides';
import { createProgram } from './commands';
import { runExecServerCommand } from './exec-server';
import { finalizeHeadlessRun } from './headless-exit';
import type { CLIOptions } from './options';
import { OptionConflictError, validateOptions } from './options';
import { resolvePromptInput, runPrompt } from './run-prompt';
import { formatStartupError } from './startup-error';
import { runPluginNodeEntry } from './sub/plugin-run-node';
import { getVersion } from './version';

export interface MainCommandOutcome {
  readonly headlessCompleted: boolean;
}

function hasPipedStdin(): boolean {
  if (process.stdin.isTTY === true) return false;
  try {
    return !fstatSync(0).isCharacterDevice();
  } catch {
    return false;
  }
}

export async function handleMainCommand(
  opts: CLIOptions,
  version: string,
  programResumeToken?: string,
): Promise<MainCommandOutcome> {
  let validated: ReturnType<typeof validateOptions>;
  startupTrace('main:enter');
  try {
    const initialOpts =
      opts.print === true &&
      opts.prompt === undefined &&
      opts.promptStdin !== true &&
      opts.promptFile === undefined &&
      hasPipedStdin()
        ? { ...opts, promptStdin: true }
        : opts;
    validated = validateOptions(initialOpts);
    if (validated.uiMode === 'print') {
      const resolvedInput = await resolvePromptInput(validated.options);
      validated = validateOptions(resolvedInput);
    }
  } catch (error) {
    if (error instanceof OptionConflictError) {
      process.stderr.write(`error: ${error.message}\n`);
      process.exit(1);
    }
    throw error;
  }

  applyCliEnvOverrides(validated.options);
  // Keep CLI secrets out of the UI startup state and session options.
  delete validated.options.apiKey;

  if (validated.uiMode === 'print') {
    await runPrompt(validated.options, version);
    return { headlessCompleted: true };
  }

  const { runShell } = await import('./run-shell');
  startupTrace('runShell:begin');
  if (programResumeToken === undefined) {
    await runShell(validated.options, version);
  } else {
    await runShell(validated.options, version, { programResumeToken });
  }
  return { headlessCompleted: false };
}

async function handleMigrateCommand(
  version: string,
  options: MigrateCommandOptions,
): Promise<void> {
  if (options.configOnly && !options.run) {
    process.stderr.write('error: --config-only requires --run\n');
    process.exitCode = 2;
    return;
  }
  if (options.run) {
    process.exitCode = await runHeadlessMigrate({ configOnly: options.configOnly });
    return;
  }
  const { runShell } = await import('./run-shell');
  await runShell(MIGRATE_CLI_OPTIONS, version, { migrateOnly: true });
}

export async function handleUpgradeCommand(_version: string, _yes: boolean): Promise<void> {
  process.stderr.write('Auto-update checks are disabled in slim-kimi.\n');
  process.exit(0);
}

const MIGRATE_CLI_OPTIONS: CLIOptions = {
  session: undefined,
  continue: false,
  yolo: false,
  auto: false,
  plan: false,
  model: undefined,
  outputFormat: undefined,
  prompt: undefined,
  skillsDirs: [],
  agent: undefined,
  agentFiles: [],
  environment: undefined,
};

export function main(): void {
  process.title = PROCESS_NAME;
  bootstrap();
}

const OTHER_VERSION_CACHE_PRUNE_DELAY_MS = 5000;

function bootstrap(): void {
  const programResumeToken = takeProgramResumeToken(process.env);
  installGlobalProxyDispatcher();
  installNativeModuleHook();
  if (runNativeAssetSmokeIfRequested()) return;

  queueMicrotask(() => {
    try {
      cleanupStaleNativeCacheForCurrent();
    } catch {}
  });
  setTimeout(() => {
    void pruneOtherVersionCachesForCurrent().catch(() => {});
    flushCompileCache();
    void pruneUnusedCompileCaches(getVersion()).catch(() => {});
  }, OTHER_VERSION_CACHE_PRUNE_DELAY_MS).unref();

  const version = getVersion();

  const program = createProgram(
    version,
    (opts) => {
      void handleMainCommand(opts, version, programResumeToken)
        .then(async (outcome) => {
          if (outcome.headlessCompleted) {
            await finalizeHeadlessRun(
              process,
              [process.stdout, process.stderr],
              () => Number(process.exitCode) || 0,
            );
          }
        })
        .catch(async (error: unknown) => {
          const exitCode = Number(process.exitCode) || 1;
          process.exitCode = exitCode;
          const operation = opts.print === true || opts.prompt !== undefined ? 'run prompt' : 'start shell';
          await logStartupFailure(operation, error);
          process.stderr.write(
            formatStartupError(error, {
              operation,
            }),
          );
          process.stderr.write(`See log: ${resolveGlobalLogPath(resolveKimiHome())}\n`);
          process.exit(exitCode);
        });
    },
    (migrateOptions) => {
      void handleMigrateCommand(version, migrateOptions).catch(async (error: unknown) => {
        await logStartupFailure('run migration', error);
        process.stderr.write(formatStartupError(error, { operation: 'run migration' }));
        process.stderr.write(`See log: ${resolveGlobalLogPath(resolveKimiHome())}\n`);
        process.exit(1);
      });
    },
    (entry, args) => {
      void runPluginNodeEntry(entry, args).catch(async (error: unknown) => {
        await logStartupFailure('run plugin node entry', error);
        process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
        process.exit(1);
      });
    },
    () => {},
    () => {},
    (listen) => {
      void runExecServerCommand(listen).then((code) => {
        process.exitCode = code;
      });
    },
  );

  program.parse(process.argv);
}

async function logStartupFailure(operation: string, error: unknown): Promise<void> {
  log.error('startup failed', {
    operation,
    error,
    details:
      isKimiError(error) && error.code === ErrorCodes.WIRE_VERSION_TOO_LOW
        ? error.details
        : undefined,
  });
  try {
    await flushDiagnosticLogs();
  } catch {}
}
