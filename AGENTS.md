# AGENTS.md

## Repository Scope

These instructions apply to the entire `mipulse` repository (native Rust + GPUI Kit desktop client architecture).

## Project Overview

- `mipulse` is a native cross-platform Rust desktop Mihomo controller & traffic monitor built with **GPUI Kit (`gpui-kit`)**, **Tokio**, and embedded **SQLite (`rusqlite`)** — zero WebView, zero local HTTP port.
- Integrates local Mihomo core management (profiles, local/remote YAML caching without mutating user YAML, system proxy, TUN toggle, platform-native autostart, quick external WebUI launch) with deep traffic analytics (Fake-IP attribution, multi-backend monitoring, minute buckets + permanent daily summaries) — redirecting live connection inspection directly to the external WebUI.
- Canonical brand logo lives at `assets/logo.svg`, with 3-state tray variants at `assets/tray-stopped.svg`, `assets/tray-running.svg`, and `assets/tray-active.svg`.
- Bundled Twemoji COLR color font lives at `assets/fonts/Twemoji.Mozilla.ttf` (family `"Twemoji Mozilla"`) so flag emojis render natively inline on Windows without ever injecting synthetic flags before node names.
- Source modules live under `src/`:
  - `config`: SQLite-persisted app settings (with one-time legacy `mipulse.toml` migration), portable/platform data paths, profiles.
  - `mihomo`: Mihomo REST & WebSocket API client (`/version`, `/configs`, `/connections`), YAML connection extractor, Fake-IP CIDR detector.
  - `storage`: Modular SQLite layer (`schema`, `traffic`, `query`) with WAL, minute-level aggregated traffic buckets, permanent daily summaries, multi-backend records, preferences, VACUUM & pruning.
  - `collector`: Multi-backend WS `/connections` collector (with HTTP poll fallback), in-memory minute bucket buffer, live telemetry telemetry & 60s speed snapshots, periodic maintenance.
  - `core_manager`: Managed local Mihomo process controller, remote profile download & fallback cache, proxy/TUN toggling, automatic sync with collector.
  - `platform`: `PlatformAdapter` trait + `PlatformCapabilities`, with `windows`, `macos`, and `linux` implementations (autostart, system proxy, process find/start/stop, elevation).
  - `icons`: Brand logo + 3-state tray icon SVG rasterizer (`resvg`) & Twemoji font/run helpers.
  - `i18n` & `locales/*.yml`: Bilingual `zh-CN` / `en-US` YAML copy via `rust-i18n`, synchronized with GPUI Kit's locale.
  - `tray`: Cross-platform system tray (`tray-icon`) with 3-state dynamic icon and diff-gated menu updates.
  - `updater`: GitHub Releases update checker, SHA-256 checksum verifier, and `self-replace` in-place restart updater.
  - `ui`: Modular GPUI Kit views (`overview/`, `core/`, `settings/`, `charts/`, `shell`, `actions`, `state`, `components`) with segmented titlebar navigation, Lucide icons, monotone spline & stacked bar charts, and external WebUI launch.

## Working Agreements

- Use `mipulse` (all lowercase) and `mihomo` terminology consistently.
- Never mutate user's original Mihomo YAML files; TUN toggles use runtime `PATCH /configs`.
- Never auto-prepend synthetic flag icons before node/outbound names; rely on bundled Twemoji COLR font for inline emoji rendering.
- Keep all text files on LF line endings (`.gitattributes`).
- Preserve layered platform abstractions (`src/platform/`); never hardcode Windows-only assumptions into UI code.
- Keep background footprint minimal: closing the main window destroys the GPUI window while tray + collector stay alive.

## Validation

```bash
cargo fmt --check
cargo test
cargo clippy --all-targets
```
