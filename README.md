<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>原生跨平台 Mihomo 桌面控制与深度流量监控客户端</strong></p>
  <p>基于 <strong>Rust</strong> · <strong>GPUI Kit</strong> · <strong>Tokio</strong> · <strong>SQLite (WAL)</strong> 构建 —— 零 WebView、零本地 HTTP 端口、常驻托盘低内存</p>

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

### 原生界面与外观定制
- **纯原生低占用**：基于 Rust + GPUI Kit 渲染，零 WebView、无本地 HTTP 端口；关闭窗口即释放 GPU 视图，仅留托盘与采集常驻。
- **响应式与主题定制**：桌面侧边栏在窄屏（`< 820px`）自动切换为底部导航；支持浅/深色、多套配色、自定义主色/圆角/字体与中英双语。
- **彩色国旗渲染**：内置 Twemoji COLR 字体，直接彩色渲染节点原名中的国旗 Emoji，不修改节点名称。

### Mihomo 核心托管
- **只读多档案管理**：支持本地 YAML 与远程订阅（含缓存回退），永不覆写原始配置文件。
- **快捷运行控制**：一键启停 / 重启 / 接管本机核心，独立开关系统代理与 TUN（运行时热更新），快速复制终端代理变量并唤起外部 WebUI。
- **跨平台系统集成**：原生支持 Windows（任务计划程序）/ macOS（`LaunchAgents`）/ Linux（`XDG Autostart`）开机自启，以及 3 状态动态系统托盘。

### 多后端深度流量监控
- **单节点与聚合视角**：自动联动本机核心，并可添加远程 Mihomo 后端（如软路由）统一监控。
- **全景分析与实时连接**：提供趋势图（折线 / 柱状 / 上下行拆分）、多维排行下钻（节点 / 进程 / 域名 / 规则 / 设备）、Fake-IP 归因及虚拟滚动实时连接表。
- **轻量 SQLite 存储**：采用 WAL 模式，分钟级明细按保留期滚动清理、日级汇总永久留存，支持按日期清理与 `VACUUM` 空间回收。

---

## 数据与配置路径

程序默认将数据保存在以下目录（可通过环境变量 `MIPULSE_DATA_DIR` 覆盖）：

- **Windows（便携优先）**：`<mipulse.exe 所在目录>/data/`
- **macOS**：`~/Library/Application Support/mipulse/`
- **Linux**：`$XDG_DATA_HOME/mipulse/` 或 `~/.local/share/mipulse/`

目录内包含：`mipulse.toml`（配置）、`mipulse.db`（SQLite 流量库）与 `cache/profiles/`（远程订阅缓存）。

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
