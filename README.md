<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>Cross-Platform Mihomo Desktop Controller &amp; Persistent Traffic Monitor</strong></p>

  <p>
    English · <a href="README.zh-CN.md">简体中文</a>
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

## Project Overview

A cross-platform Mihomo desktop controller and persistent traffic monitor providing local core lifecycle management, read-only profile switching, system proxy and TUN controls, and multi-backend historical traffic analytics.

## Development Setup

- Go `1.27` or later
- Portable-first storage layout storing `mipulse.db` and remote profile caches (`cache/profiles/`) at (overridable via `MIPULSE_DATA_DIR`):
  - Windows: `<executable dir>/data/`
  - macOS: `~/Library/Application Support/mipulse/`
  - Linux: `$XDG_DATA_HOME/mipulse/` or `~/.local/share/mipulse/`

```bash
go test ./...
```

## Build & Deployment

Windows:

```powershell
$env:CGO_ENABLED="0"
go generate .
go build -trimpath -tags "mygo_nowebview,mygo_noinspector" -ldflags="-s -w -H=windowsgui" -o mipulse.exe .
```

macOS / Linux:

```bash
CGO_ENABLED=0 go build -trimpath -tags "mygo_nowebview,mygo_noinspector" -ldflags="-s -w" -o mipulse .
```

Cross-compilation from any host is supported directly via `GOOS`/`GOARCH` with `CGO_ENABLED=0`; see `.github/workflows/release.yml` for automated releases.

## License

Licensed under [AGPL-3.0](LICENSE).
