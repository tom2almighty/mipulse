#![allow(dead_code)]

pub mod linux;
pub mod macos;
pub mod windows;

use anyhow::Result;
use std::path::Path;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AutostartLevel {
    Off,
    Normal,
    Admin,
}

impl AutostartLevel {
    pub fn as_str(self) -> &'static str {
        match self {
            AutostartLevel::Off => "off",
            AutostartLevel::Normal => "normal",
            AutostartLevel::Admin => "admin",
        }
    }
}

pub const AUTOSTART_ARG: &str = "--autostart";

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AutostartStatus {
    pub level: AutostartLevel,
    pub delay_seconds: u32,
    pub has_launch_arg: bool,
}

impl Default for AutostartStatus {
    fn default() -> Self {
        Self {
            level: AutostartLevel::Off,
            delay_seconds: 15,
            has_launch_arg: false,
        }
    }
}

pub fn args_contain_autostart(raw: &str) -> bool {
    raw.split_whitespace().any(|tok| tok == AUTOSTART_ARG)
}

#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct SystemProxyStatus {
    pub enabled: bool,
    pub server: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SystemProxySpec {
    pub host: String,
    pub port: u16,
    pub bypass: Vec<String>,
}

pub fn parse_proxy_bypass(raw: &str) -> Vec<String> {
    raw.split([';', ',', '\n', '\r'])
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_string)
        .collect()
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum PlatformKind {
    Windows,
    MacOs,
    Linux,
}

/// Explicit capabilities declared by each platform adapter so the UI never displays
/// broken controls on desktop environments that lack a given OS integration.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct PlatformCapabilities {
    pub platform: PlatformKind,
    pub platform_name: &'static str,
    pub supports_system_proxy: bool,
    pub supports_admin_autostart: bool,
    pub supports_autostart_delay: bool,
    pub supports_elevate_relaunch: bool,
}

/// Synchronizes OS native popup menus (e.g. Win32 tray context menu) with the app's
/// color mode (`System` follows OS dark mode, `Light`/`Dark` force light/dark menus).
pub fn sync_native_menu_theme(setting: crate::config::ThemeSetting) {
    #[cfg(target_os = "windows")]
    windows::sync_native_menu_theme(setting);
    #[cfg(not(target_os = "windows"))]
    let _ = setting;
}

/// Native pixel size for system tray icon rasterization (DPI-aware on Windows).
pub fn tray_icon_size() -> u32 {
    #[cfg(target_os = "windows")]
    {
        windows::tray_icon_size()
    }
    #[cfg(not(target_os = "windows"))]
    {
        32
    }
}

/// Releases idle working-set pages back to the OS when the UI window is closed to tray.
pub fn trim_working_set() {
    #[cfg(target_os = "windows")]
    windows::trim_working_set();
}

pub trait PlatformAdapter: Send + Sync {
    fn capabilities(&self) -> PlatformCapabilities;

    // --- Process management for local Mihomo core ---
    fn find_process_by_path(&self, exe: &Path) -> Result<Option<u32>>;
    fn start_core_hidden(&self, exe: &Path, config_path: &Path, work_dir: &Path) -> Result<u32>;
    fn is_process_alive(&self, pid: u32, exe: &Path) -> bool;
    fn stop_process(&self, pid: u32, exe: &Path) -> Result<()>;

    // --- System proxy ---
    fn get_system_proxy(&self) -> Result<SystemProxyStatus>;
    fn set_system_proxy(&self, enabled: bool, spec: Option<&SystemProxySpec>) -> Result<()>;

    // --- Launch at login ---
    fn get_autostart(&self, exe: &Path) -> Result<AutostartStatus>;
    fn set_autostart(&self, exe: &Path, status: AutostartStatus) -> Result<()>;

    // --- Privilege & desktop helpers ---
    fn is_elevated(&self) -> bool;
    fn relaunch_elevated(&self, exe: &Path) -> Result<()>;
    fn open_path_or_url(&self, target: &str) -> Result<()> {
        open::that(target)?;
        Ok(())
    }
}

pub fn current_platform() -> Box<dyn PlatformAdapter> {
    #[cfg(target_os = "windows")]
    {
        Box::new(windows::WindowsPlatform)
    }
    #[cfg(target_os = "macos")]
    {
        Box::new(macos::MacOsPlatform)
    }
    #[cfg(all(unix, not(target_os = "macos")))]
    {
        Box::new(linux::LinuxPlatform)
    }
}

pub fn proxy_env_snippet(shell: &str, host: &str, port: u16) -> String {
    let h = if host.trim().is_empty() {
        "127.0.0.1"
    } else {
        host.trim()
    };
    let addr = format!("http://{h}:{port}");
    match shell {
        "powershell" => format!(
            "$env:HTTP_PROXY=\"{addr}\"; $env:HTTPS_PROXY=\"{addr}\"; $env:ALL_PROXY=\"socks5://{h}:{port}\""
        ),
        "cmd" => format!(
            "set HTTP_PROXY={addr} && set HTTPS_PROXY={addr} && set ALL_PROXY=socks5://{h}:{port}"
        ),
        _ => format!("export http_proxy={addr} https_proxy={addr} all_proxy=socks5://{h}:{port}"),
    }
}

pub fn proxy_server_targets(server: &str, expected_host: &str, port: u16) -> bool {
    if port == 0 {
        return false;
    }
    let norm_expected = expected_host
        .trim()
        .trim_matches(|c| c == '[' || c == ']')
        .to_ascii_lowercase();
    for part in server.split(';') {
        let mut entry = part.trim();
        if let Some((_, rhs)) = entry.split_once('=') {
            entry = rhs.trim();
        }
        if let Some((host, p_str)) = entry.rsplit_once(':')
            && p_str.parse::<u16>().ok() == Some(port)
        {
            let h = host
                .trim_matches(|c| c == '[' || c == ']')
                .to_ascii_lowercase();
            if matches!(h.as_str(), "127.0.0.1" | "localhost" | "::1")
                || (!norm_expected.is_empty() && h == norm_expected)
            {
                return true;
            }
        }
    }
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn detects_autostart_arg_token() {
        assert!(args_contain_autostart("--autostart"));
        assert!(args_contain_autostart(" --foo   --autostart --bar "));
        assert!(!args_contain_autostart(""));
        assert!(!args_contain_autostart("--autostart-foo"));
        assert!(!args_contain_autostart("--tray"));
    }

    #[test]
    fn parses_bypass_and_matches_proxy_server() {
        assert_eq!(
            parse_proxy_bypass("localhost; 127.*, 10.*\n<local>;"),
            vec!["localhost", "127.*", "10.*", "<local>"]
        );
        assert!(proxy_server_targets("127.0.0.1:7890", "127.0.0.1", 7890));
        assert!(proxy_server_targets(
            "http=192.168.1.10:7897",
            "192.168.1.10",
            7897
        ));
        assert!(!proxy_server_targets("127.0.0.1:7890", "127.0.0.1", 7897));
        assert!(proxy_env_snippet("powershell", "192.168.1.5", 7897).contains("192.168.1.5:7897"));
    }
}
