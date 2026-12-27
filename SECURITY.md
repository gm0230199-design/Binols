# Security Policy — Binols

## Supported Versions

| Version | Supported |
| ------- | --------- |
| 7.2.x   | Yes       |

## Security Architecture

Binols is designed as a **100% offline, local-only Windows desktop and CLI application** built in pure Go (`CGO_ENABLED=0`) with zero external dependencies:

- **No network access or telemetry** at runtime.
- **Zip-Bomb & Zip-Slip protection** in `zip_bridge.go` (in-memory loading only, 64 MiB/entry cap, 512 entries max, `__MACOSX/` ignored).
- **Atomic file writes** with `.bak` backup and `.binols.tmp` rename to prevent ECU image corruption on power loss or crash.
- **XML 1.0 sanitization** on `.xlsx` export (`xlsx.go`) and bounds-checked parsers for `.a2l`, `.xdf`, `.hex`, `.s19`, `.kp`, and `.olc`.

## Reporting a Vulnerability

If you discover a security vulnerability (for example, a parser panic/OOM on crafted `.a2l`/`.xdf`/`.zip` inputs or an integrity issue in checksum calculation), please **do not open a public issue** with exploit details.

Instead, report it privately via GitHub Security Advisories (once the repository is public) or directly to the maintainer (`pucho`) with:

1. Affected version and binary (`binols.exe`, `binols-gui.exe`, or `binols-setup.exe`).
2. Minimal reproduction steps or sample input.
3. Expected vs. actual behavior.

Reports are triaged as soon as possible and verified with regression tests before publishing a fix.
