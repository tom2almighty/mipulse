<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>跨平台 Mihomo 桌面控制与持久化流量监控客户端</strong></p>

  <p>
    <a href="README.md">English</a> · 简体中文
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

## 项目简介

跨平台 Mihomo 桌面控制与持久化流量监控客户端，提供本机内核托管、只读多配置切换、系统代理与 TUN 控制及多后端历史流量统计。

## 开发环境配置

- Go `1.27` 及以上
- 默认采用便携优先策略，数据库 `mipulse.db` 与远程配置缓存 `cache/profiles/` 保存于：
  - Windows：`<程序目录>/data/`
  - macOS：`~/Library/Application Support/mipulse/`
  - Linux：`$XDG_DATA_HOME/mipulse/` 或 `~/.local/share/mipulse/`
  - 可通过环境变量 `MIPULSE_DATA_DIR` 覆盖

```bash
go test ./...
```

## 构建与部署

Windows：

```powershell
$env:CGO_ENABLED="0"
go generate .
go build -trimpath -tags "mygo_nowebview,mygo_noinspector" -ldflags="-s -w -H=windowsgui" -o mipulse.exe .
```

macOS / Linux：

```bash
CGO_ENABLED=0 go build -trimpath -tags "mygo_nowebview,mygo_noinspector" -ldflags="-s -w" -o mipulse .
```

在任意平台均可直接交叉编译多平台产物，发布工作流见 `.github/workflows/release.yml`。

## 开源许可证

本项目采用 [AGPL-3.0](LICENSE) 开源许可证。
