# AGENTS.md

## Repository Scope

These instructions apply to the entire `mipulse` repository (pure Go + MyGo native GPU desktop client architecture).

## Project Overview

- `mipulse` is a native cross-platform Go desktop Mihomo controller & traffic monitor built with **MyGo (`github.com/egoist/mygo`)** native GPU UI (`CGO_ENABLED=0`) and embedded pure-Go **SQLite (`modernc.org/sqlite`)**.
- Integrates local Mihomo core management (profiles, local/remote YAML caching without mutating user YAML, system proxy, TUN toggle, platform-native autostart, quick external WebUI launch) with deep traffic analytics (Fake-IP attribution, multi-backend monitoring, hourly buckets + permanent daily summaries) — redirecting live connection inspection directly to the external WebUI.
- Canonical brand logo lives at `assets/logo.svg`, with 3-state tray variants at `assets/tray-stopped.svg`, `assets/tray-running.svg`, and `assets/tray-active.svg`.
- Source packages live under `internal/` and `main.go`:
  - `internal/config`: SQLite-persisted app settings (with one-time legacy `mipulse.toml` migration), portable/platform data paths, profiles.
  - `internal/mihomo`: Mihomo REST & WebSocket API client (`/version`, `/configs`, `/connections`), read-only YAML connection extractor, Fake-IP CIDR detector, eTLD+1 host normalizer.
  - `internal/storage`: Pure-Go SQLite layer (`schema`, `traffic`, `query`) with WAL, hourly aggregated traffic buckets, permanent daily summaries, multi-backend records, incremental auto-vacuum & pruning.
  - `internal/collector`: Multi-backend WS `/connections` collector (with HTTP poll fallback), in-memory hourly bucket buffer, live telemetry & 60s speed snapshots, periodic maintenance.
  - `internal/coremanager`: Managed local Mihomo process controller, remote profile download & fallback cache, proxy/TUN toggling, automatic sync with collector.
  - `internal/platform`: `Adapter` interface + `Capabilities`, with `windows`, `macos`, and `linux` implementations (`CGO_ENABLED=0`).
  - `internal/i18n` & `locales/*.yml`: Bilingual `zh-CN` / `en-US` YAML copy.
  - `internal/tray`: Cross-platform system tray (`mygo.NewTray`) with 3-state dynamic icon and diff-gated menu updates.
  - `internal/updater`: GitHub Releases update checker, SHA-256 checksum verifier, and in-place restart updater.
  - `internal/theme` & `internal/ui`: Native MyGo GPU UI views (`overview`, `core`, `settings`, `charts`, `shell`, `state`, `components`) built on `ui.LightTheme()` / `ui.DarkTheme()` + `WithAccent`.

## Working Agreements

- Use `mipulse` (all lowercase) and `mihomo` terminology consistently.
- Never mutate user's original Mihomo YAML files; TUN toggles use runtime `PATCH /configs`.
- Never auto-prepend synthetic flag icons before node/outbound names.
- Keep all text files on LF line endings (`.gitattributes`).
- Preserve layered platform abstractions (`internal/platform/`); never hardcode Windows-only assumptions into UI code.
- Keep background footprint minimal: closing the main window destroys the GPU window while tray + collector stay alive.

## Validation

```bash
golangci-lint fmt --diff
golangci-lint run ./...
go test ./...
CGO_ENABLED=0 go build -trimpath -tags "mygo_nowebview,mygo_noinspector" -ldflags="-s -w -H=windowsgui" .
```
