<div align="center">
  <img src="assets/logo.svg" alt="mipulse logo" width="84" height="84" />
  <h1>mipulse</h1>
  <p><strong>原生跨平台 Mihomo 桌面控制与深度流量监控客户端</strong></p>
  <p>基于 <strong>Rust</strong> · <strong>GPUI Kit</strong> · <strong>Tokio</strong> · <strong>SQLite (WAL)</strong> 构建 —— 零 WebView、零本地 HTTP 端口、常驻托盘低内存</p>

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

### 1. 原生 GPU 界面与完整外观定制
- **跨平台桌面 + 响应式窄屏**：桌面端采用可折叠侧边栏与无边框一体化标题栏；窗口收窄至 `< 820px` 时自动切换为悬浮胶囊底部导航，并将明暗、语言、代理与 TUN 快捷开关汇聚到标题栏左侧。
- **精细化主题系统**：支持跟随系统 / 浅色 / 深色三态切换、6 套内置配色方案 + 自定义主色拾色器、4 档预设圆角 + `0–20px` 自定义圆角滑块、卡片阴影开关，以及可搜索的系统字体下拉选择。
- **原生彩色国旗渲染**：内置 **Twemoji COLR** 彩色字体与完整 **Lucide** 图标集，在 Windows 上直接内联彩色渲染节点名中的国旗 Emoji（如 `🇭🇰`、`🇯🇵`、`🇺🇸`），绝不擅自拼接或篡改节点原名。
- **流畅原生交互组件**：采用 GPUI Kit 分段 Tab、双月日期区间选择器（同步中英文 i18n）、虚拟滚动连接表、原生堆叠通知队列与危险操作二次确认弹窗。

### 2. 本机 Mihomo 核心托管
- **只读原始 YAML**：支持本地 YAML 与远程订阅 URL 多档案切换（远程拉取 + 本地缓存回退），永不覆写用户原始配置文件。
- **轻量运行控制**：一键启停 / 重启 / 接管运行中的本机核心；独立控制**系统代理**与 **TUN 模式**（运行时 `PATCH /configs`）；一键复制 PowerShell / CMD / Bash 终端代理环境变量；一键唤起外部 WebUI 进行节点切换与规则调试。
- **跨平台开机自启**：
  - **Windows**：任务计划程序（支持普通 / 管理员权限与 `0–120s` 自定义登录延迟）
  - **macOS**：`LaunchAgents`
  - **Linux**：`XDG Autostart`
- **3 状态动态系统托盘**：托盘图标随状态实时变色（停止灰 / 运行蓝 / 代理或 TUN 活跃绿标），Windows 托盘菜单支持随应用切换暗/浅色原生主题；关闭主窗口销毁 GPU 视图，仅保留托盘与后台采集器常驻。

### 3. 多后端深度流量监控
- **统一监控视角**：本机托管核心自动联动，支持在设置中添加局域网软路由等远程 Mihomo 后端，在侧边栏底部弹窗中随时切换单节点或聚合视图。
- **单屏流量总览**：紧凑摘要带 + 流量趋势图（支持曲线 / 柱状与独立的下载/上传**拆分视图**、自适应横轴刻度）+ 可点击跳转下钻的流量构成排行（出站节点 / 热门进程 / 热门域名）+ DNS 归因环形图与收发比例条。
- **多维分析 & 虚拟化实时连接**：支持按进程、域名、出站、规则、设备、DNS 模式与全部/下载/上传排序下钻；完整识别 `Fake-IP`（已解析 / 未解析）、`Redir-Host` 与普通 DNS；支持 `eTLD+1` 主域名归并；实时连接表使用虚拟滚动轻松承载上千条连接。
- **精简 SQLite（WAL）存储**：分钟级明细按保留期自动滚动清理，日级汇总永久保留；支持按日历日期区间精准清理、立即落盘与 `VACUUM` 空间回收。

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
  cmake pkg-config libfontconfig1-dev libwayland-dev libxkbcommon-dev \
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
