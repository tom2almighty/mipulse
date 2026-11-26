<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>Native Cross-Platform Mihomo Desktop Controller &amp; Deep Traffic Monitor</strong></p>
  <p>Built with <strong>Rust</strong> · <strong>GPUI Kit</strong> · <strong>Tokio</strong> · <strong>SQLite (WAL)</strong> — zero WebView, zero local HTTP port, lightweight tray footprint</p>

  <p>
    <a href="README.md">简体中文</a> · English
  </p>

  <p>
    <a href="https://github.com/tom2almighty/mipulse/actions/workflows/ci.yml">
      <img src="https://github.com/tom2almighty/mipulse/actions/workflows/ci.yml/badge.svg" alt="CI" />
    </a>
    <a href="https://github.com/tom2almighty/mipulse/releases">
      <img src="https://img.shields.io/github/v/release/tom2almighty/mipulse?label=release" alt="Release" />
    </a>
    <a href="LICENSE">
      <img src="https://img.shields.io/badge/license-AGPL--3.0-blue.svg" alt="License" />
    </a>
  </p>
</div>

---

## Key Features

### Native UI & Appearance
- **Lightweight Native Rendering**: Built with Rust and GPUI Kit with zero WebView and no local HTTP port. Closing the window destroys GPU views while keeping the tray and background collector alive.
- **Responsive & Customizable**: Collapsible desktop sidebar automatically switches to bottom navigation below `820px`; supports light/dark/system modes, curated color palettes, custom accent/radius/font, and Chinese/English UI.
- **Native Color Flag Emoji**: Bundles the Twemoji COLR font to render flag emojis inline inside node names without altering original names.

### Managed Mihomo Core
- **Read-Only Multi-Profile Support**: Switch between local YAML files and remote subscription URLs (with local cache fallback) without ever mutating user YAML files.
- **Quick Runtime Control**: Start, stop, restart, or attach to a running local core; toggle system proxy and TUN independently (runtime `PATCH /configs`); copy shell proxy env snippets or launch an external WebUI in one click.
- **Cross-Platform Integration**: Native autostart via Windows Task Scheduler, macOS `LaunchAgents`, and Linux `XDG Autostart`, paired with a 3-state dynamic system tray icon.

### Multi-Backend Traffic Analytics
- **Unified Monitoring**: Automatically tracks the managed local core and supports adding remote Mihomo backends (e.g. routers) for single-node or aggregated views.
- **Deep Insights & Live Connections**: Traffic trend charts (line, bar, split download/upload), drill-down rankings (outbound, process, domain, rule, device), Fake-IP attribution, and a virtualized live connections table.
- **Compact SQLite Storage**: WAL-mode SQLite with rolling minute-level retention, permanent daily summaries, date-range cleanup, and `VACUUM` space reclamation.

---

## Data & Configuration Paths

By default, data is stored in the following directories (overridable via `MIPULSE_DATA_DIR`):

- **Windows (portable-first)**: `<directory of mipulse.exe>/data/`
- **macOS**: `~/Library/Application Support/mipulse/`
- **Linux**: `$XDG_DATA_HOME/mipulse/` or `~/.local/share/mipulse/`

Contents include `mipulse.toml` (configuration), `mipulse.db` (SQLite traffic database), and `cache/profiles/` (cached remote subscriptions).

---

## Building from Source

### Windows (MSVC)

Requires Visual Studio 2022 Build Tools (Desktop development with C++ and Windows SDK), CMake, and Rust `stable-x86_64-pc-windows-msvc`:

```powershell
cargo test
cargo build --release
```

The release binary is produced at `target/release/mipulse.exe` (with the application icon embedded automatically).

### macOS

```bash
cargo test
cargo build --release
```

### Linux (Ubuntu / Debian)

```bash
sudo apt-get update && sudo apt-get install -y \
  cmake pkg-config libfontconfig1-dev libwayland-dev \
  libxkbcommon-dev libxkbcommon-x11-dev \
  libxcb1-dev libxcb-render0-dev libxcb-shape0-dev libxcb-xfixes0-dev \
  libx11-dev libvulkan-dev libasound2-dev libdbus-1-dev

cargo test
cargo build --release
```

### Development Checks

```bash
cargo fmt --check
cargo test
cargo clippy --all-targets -- -D warnings
```

---

## License

[AGPL-3.0-only](LICENSE)
