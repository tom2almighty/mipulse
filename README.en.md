<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>Native Cross-Platform Mihomo Desktop Controller &amp; Deep Traffic Monitor</strong></p>
  <p>Built with <strong>Rust</strong> · <strong>GPUI Kit</strong> · <strong>Tokio</strong> · <strong>SQLite (WAL)</strong></p>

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

- **Pure Native, Low Footprint**: Rendered natively with Rust and GPUI Kit; closing the window releases GPU views while keeping only the tray and collector resident.
- **Read-Only Multi-Profile Management**: Supports local YAML files and remote subscriptions (with cache fallback) without ever overwriting your original configuration files.
- **Quick Runtime Control**: One-click start, stop, restart, or attach to the local core; toggle system proxy and TUN independently (runtime hot-reload); copy shell proxy env commands and launch an external WebUI.
- **Cross-Platform System Integration**: Native autostart via Windows Task Scheduler, macOS `LaunchAgents`, and Linux `XDG Autostart`, paired with a 3-state dynamic system tray icon.
- **Persistent Traffic Auditing**: Locally persists traffic history so you can review domain and process usage across any time range and quickly pinpoint abnormal or high-bandwidth hosts.

---

## Data & Configuration Paths

By default, data is stored in the following directories (overridable via `MIPULSE_DATA_DIR`):

- **Windows (portable-first)**: `<directory of mipulse.exe>/data/`
- **macOS**: `~/Library/Application Support/mipulse/`
- **Linux**: `$XDG_DATA_HOME/mipulse/` or `~/.local/share/mipulse/`

Contents include `mipulse.db` (SQLite settings & traffic database) and `cache/profiles/` (cached remote subscriptions).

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
