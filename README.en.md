# mipulse

[简体中文](README.md) | English

## Project Overview

A native cross-platform Mihomo desktop controller and persistent traffic monitor built with Go, MyGo native GPU UI (`CGO_ENABLED=0`, zero WebView), and SQLite (WAL). It provides local core lifecycle management, read-only profile switching, system proxy and runtime TUN toggles, multi-backend traffic collection, and historical traffic analytics while releasing UI memory to the system tray on window close.

## Development Setup

- Go `1.27` or later (pure Go build; no C/C++ toolchain or CGO required)
- Default data directories (overridable via `MIPULSE_DATA_DIR`):
  - Windows: `<executable dir>/data/`
  - macOS: `~/Library/Application Support/mipulse/`
  - Linux: `$XDG_DATA_HOME/mipulse/` or `~/.local/share/mipulse/`

```bash
go test ./...
```

## Build & Deployment

Windows (without WebView2):

```powershell
$env:CGO_ENABLED="0"
go build -tags=mygo_nowebview -ldflags="-s -w -H=windowsgui" -o mipulse.exe .
```

macOS / Linux:

```bash
CGO_ENABLED=0 go build -ldflags="-s -w" -o mipulse .
```

Cross-compilation from any host is supported directly via `GOOS`/`GOARCH` with `CGO_ENABLED=0`.

## License

Licensed under [AGPL-3.0](LICENSE).
