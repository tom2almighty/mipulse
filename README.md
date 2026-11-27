<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>原生跨平台 Mihomo 桌面控制与深度流量监控客户端</strong></p>
  <p>基于 <strong>Rust</strong> · <strong>GPUI Kit</strong> · <strong>Tokio</strong> · <strong>SQLite (WAL)</strong> 构建</p>

  <p>
    简体中文 · <a href="README.en.md">English</a>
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

## 核心特性

- **纯原生低占用**：基于 Rust + GPUI Kit 渲染，关闭窗口释放 GPU 视图，仅留托盘与采集常驻。
- **只读多档案管理**：支持本地 YAML 与远程订阅（含缓存回退），永不覆写原始配置文件。
- **快捷运行控制**：一键启停 / 重启 / 接管本机核心，独立开关系统代理与 TUN（运行时热更新），快速复制终端代理变量并唤起外部 WebUI。
- **跨平台系统集成**：原生支持 Windows（任务计划程序）/ macOS（`LaunchAgents`）/ Linux（`XDG Autostart`）开机自启，以及 3 状态动态系统托盘。
- **持久化流量审计**：本地持久化记录流量明细，支持按时间段回溯域名与进程的流量占用，快速定位异常或高耗流主机。

---

## 数据与配置路径

程序默认将数据保存在以下目录（可通过环境变量 `MIPULSE_DATA_DIR` 覆盖）：

- **Windows（便携优先）**：`<mipulse.exe 所在目录>/data/`
- **macOS**：`~/Library/Application Support/mipulse/`
- **Linux**：`$XDG_DATA_HOME/mipulse/` 或 `~/.local/share/mipulse/`

目录内包含：`mipulse.db`（SQLite 配置与流量数据库）与 `cache/profiles/`（远程订阅缓存）。

---

## 本地构建

### Windows（MSVC）

需要安装 Visual Studio 2022 Build Tools（C++ 桌面开发 + Windows SDK）、CMake 与 Rust `stable-x86_64-pc-windows-msvc`：

```powershell
cargo test
cargo build --release
```

产物位于 `target/release/mipulse.exe`（构建脚本会自动内嵌应用图标）。

### macOS

```bash
cargo test
cargo build --release
```

### Linux（Ubuntu / Debian）

```bash
sudo apt-get update && sudo apt-get install -y \
  cmake pkg-config libfontconfig1-dev libwayland-dev \
  libxkbcommon-dev libxkbcommon-x11-dev \
  libxcb1-dev libxcb-render0-dev libxcb-shape0-dev libxcb-xfixes0-dev \
  libx11-dev libvulkan-dev libasound2-dev libdbus-1-dev

cargo test
cargo build --release
```

### 开发校验

```bash
cargo fmt --check
cargo test
cargo clippy --all-targets -- -D warnings
```

---

## License

[AGPL-3.0-only](LICENSE)
