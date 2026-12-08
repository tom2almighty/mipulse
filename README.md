# mipulse

简体中文 | [English](README.en.md)

## 项目简介

原生跨平台 Mihomo 桌面控制与深度流量监控客户端，基于 Go、MyGo 原生 GPU UI（`CGO_ENABLED=0`，无 WebView）与 SQLite (WAL) 构建。支持本机内核托管、只读多配置切换、系统代理与 TUN 热开关、多后端实时采集及持久化流量统计，关闭主窗口后释放界面内存，仅保留托盘与后台采集常驻。

## 开发环境配置

- Go `1.27` 及以上（纯 Go 构建，无需 C/C++ 工具链与 CGO）
- 数据默认保存于：
  - Windows：`<程序目录>/data/`
  - macOS：`~/Library/Application Support/mipulse/`
  - Linux：`$XDG_DATA_HOME/mipulse/` 或 `~/.local/share/mipulse/`
  - 可通过环境变量 `MIPULSE_DATA_DIR` 覆盖

```bash
go test ./...
```

## 构建与部署

Windows（移除 WebView2 依赖）：

```powershell
$env:CGO_ENABLED="0"
go build -tags=mygo_nowebview -ldflags="-s -w -H=windowsgui" -o mipulse.exe .
```

macOS / Linux：

```bash
CGO_ENABLED=0 go build -ldflags="-s -w" -o mipulse .
```

在任意平台均可直接交叉编译多平台产物，发布工作流见 `.github/workflows/release.yml`。

## 开源许可证

本项目采用 [AGPL-3.0](LICENSE) 开源许可证。
