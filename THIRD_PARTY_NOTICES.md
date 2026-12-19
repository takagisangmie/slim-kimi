# Third-Party Notices

`slim-kimi` is derived from Moonshot AI's `kimi-code` TypeScript monorepo (`apps/kimi-code` and supporting `@moonshot-ai/*` workspace packages), licensed under the MIT License (see `LICENSE`).

When packaged as a standalone Node.js 24 Single Executable Application (SEA), the binary embeds workspace TypeScript/JavaScript bundles and platform-specific runtime assets already present in `node_modules`:

1. **Node.js (Single Executable Application host)** — MIT License / Node.js license components (https://nodejs.org/)
2. **ripgrep (`@vscode/ripgrep` / `rg`)** — Dual-licensed under the MIT License and The Unlicense (https://github.com/BurntSushi/ripgrep)
3. **tree-sitter & tree-sitter-bash** — MIT License (https://github.com/tree-sitter/tree-sitter)
4. **node-pty / better-sqlite3 / clipboard / ssh2 / zod / commander / pi-tui dependencies** — MIT / ISC / BSD / Apache-2.0 licenses per their respective packages in `pnpm-lock.yaml`.
