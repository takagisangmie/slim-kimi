# Third-Party Notices

The Go source code uses only the Go standard library (zero third-party Go modules).

When packaged into a standalone Windows x64 executable (`slim-kimi-windows-amd64.exe`) via the SHA-256-verified PE Overlay (`KIMOVL01`), the release binary bundles:

1. **ripgrep 16.0.0 (`rg.exe`)**
   - License: Dual-licensed under MIT License and The Unlicense
   - Upstream: https://github.com/BurntSushi/ripgrep
   - Pinned SHA-256: `a140ac0ec5346e6aa59e13bdb09f001237632bafcede54c13b885e08efcecf64`

Linux and macOS releases contain no bundled ripgrep binary.

Transport, platform, search packaging, terminal and selected test components adapted from slim-cdx, copyright (c) 2026 takagisangmie (MIT, see LICENSE).
