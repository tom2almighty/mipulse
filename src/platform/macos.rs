#![cfg(target_os = "macos")]

use super::{
    AUTOSTART_ARG, AutostartLevel, AutostartStatus, PlatformAdapter, PlatformCapabilities,
    PlatformKind, SystemProxySpec, SystemProxyStatus,
};
use anyhow::{Context, Result, anyhow};
use std::path::Path;
use std::process::Command;

const LAUNCH_AGENT_LABEL: &str = "io.mipulse.desktop";

pub struct MacOsPlatform;

impl PlatformAdapter for MacOsPlatform {
    fn capabilities(&self) -> PlatformCapabilities {
        PlatformCapabilities {
            platform: PlatformKind::MacOs,
            platform_name: "macOS",
            supports_system_proxy: true,
            supports_admin_autostart: false,
            supports_autostart_delay: false,
            supports_elevate_relaunch: false,
        }
    }

    fn find_process_by_path(&self, exe: &Path) -> Result<Option<u32>> {
        let target = std::fs::canonicalize(exe).unwrap_or_else(|_| exe.to_path_buf());
        let output = Command::new("pgrep")
            .arg("-f")
            .arg(target.to_string_lossy().as_ref())
            .output()?;
        if !output.status.success() {
            return Ok(None);
        }
        let pid = String::from_utf8_lossy(&output.stdout)
            .lines()
            .find_map(|l| l.trim().parse::<u32>().ok());
        Ok(pid)
    }

    fn start_core_hidden(&self, exe: &Path, config_path: &Path, work_dir: &Path) -> Result<u32> {
        let child = Command::new(exe)
            .arg("-d")
            .arg(work_dir)
            .arg("-f")
            .arg(config_path)
            .current_dir(work_dir)
            .spawn()
            .with_context(|| format!("Spawn mihomo on macOS: {}", exe.display()))?;
        Ok(child.id())
    }

    fn is_process_alive(&self, pid: u32, _exe: &Path) -> bool {
        if pid == 0 {
            return false;
        }
        Command::new("kill")
            .args(["-0", &pid.to_string()])
            .status()
            .map(|s| s.success())
            .unwrap_or(false)
    }

    fn stop_process(&self, pid: u32, _exe: &Path) -> Result<()> {
        if pid == 0 {
            return Ok(());
        }
        let _ = Command::new("kill")
            .args(["-TERM", &pid.to_string()])
            .status();
        Ok(())
    }

    fn get_system_proxy(&self) -> Result<SystemProxyStatus> {
        let service = active_network_service().unwrap_or_else(|| "Wi-Fi".into());
        let out = Command::new("networksetup")
            .args(["-getwebproxy", &service])
            .output()?;
        let text = String::from_utf8_lossy(&out.stdout);
        let mut enabled = false;
        let mut host = String::new();
        let mut port = String::new();
        for line in text.lines() {
            if let Some(v) = line.strip_prefix("Enabled:") {
                enabled = v.trim().eq_ignore_ascii_case("yes");
            } else if let Some(v) = line.strip_prefix("Server:") {
                host = v.trim().to_string();
            } else if let Some(v) = line.strip_prefix("Port:") {
                port = v.trim().to_string();
            }
        }
        let server = if !host.is_empty() && !port.is_empty() {
            format!("{host}:{port}")
        } else {
            String::new()
        };
        Ok(SystemProxyStatus { enabled, server })
    }

    fn set_system_proxy(&self, enabled: bool, spec: Option<&SystemProxySpec>) -> Result<()> {
        let service = active_network_service().unwrap_or_else(|| "Wi-Fi".into());
        let state = if enabled { "on" } else { "off" };
        if enabled {
            let s = spec.ok_or_else(|| anyhow!("Missing system proxy configuration"))?;
            if s.port == 0 {
                return Err(anyhow!("No valid local proxy port configured"));
            }
            let host = if s.host.trim().is_empty() {
                "127.0.0.1"
            } else {
                s.host.trim()
            };
            let p = s.port.to_string();
            Command::new("networksetup")
                .args(["-setwebproxy", &service, host, &p])
                .status()?;
            Command::new("networksetup")
                .args(["-setsecurewebproxy", &service, host, &p])
                .status()?;
            Command::new("networksetup")
                .args(["-setsocksfirewallproxy", &service, host, &p])
                .status()?;

            let domains: Vec<String> = s
                .bypass
                .iter()
                .filter(|d| !d.eq_ignore_ascii_case("<local>"))
                .cloned()
                .collect();
            let mut bypass_cmd = Command::new("networksetup");
            bypass_cmd.args(["-setproxybypassdomains", &service]);
            if domains.is_empty() {
                bypass_cmd.arg("Empty");
            } else {
                bypass_cmd.args(&domains);
            }
            let _ = bypass_cmd.status();
        }
        Command::new("networksetup")
            .args(["-setwebproxystate", &service, state])
            .status()?;
        Command::new("networksetup")
            .args(["-setsecurewebproxystate", &service, state])
            .status()?;
        Command::new("networksetup")
            .args(["-setsocksfirewallproxystate", &service, state])
            .status()?;
        Ok(())
    }

    fn get_autostart(&self, _exe: &Path) -> Result<AutostartStatus> {
        let plist = launch_agent_path()?;
        if plist.exists() {
            let text = std::fs::read_to_string(&plist).unwrap_or_default();
            let has_launch_arg = text.contains(&format!("<string>{AUTOSTART_ARG}</string>"));
            Ok(AutostartStatus {
                level: AutostartLevel::Normal,
                delay_seconds: 0,
                has_launch_arg,
            })
        } else {
            Ok(AutostartStatus {
                level: AutostartLevel::Off,
                delay_seconds: 0,
                has_launch_arg: false,
            })
        }
    }

    fn set_autostart(&self, exe: &Path, status: AutostartStatus) -> Result<()> {
        let plist = launch_agent_path()?;
        if status.level == AutostartLevel::Off {
            if plist.exists() {
                let _ = std::fs::remove_file(&plist);
            }
            return Ok(());
        }
        if let Some(parent) = plist.parent() {
            std::fs::create_dir_all(parent)?;
        }
        let body = format!(
            r#"<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>{LAUNCH_AGENT_LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>{}</string>
    <string>{AUTOSTART_ARG}</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
</dict>
</plist>
"#,
            exe.display()
        );
        std::fs::write(&plist, body)?;
        Ok(())
    }

    fn is_elevated(&self) -> bool {
        false
    }

    fn relaunch_elevated(&self, _exe: &Path) -> Result<()> {
        Err(anyhow!("GUI elevation is intentionally disabled on macOS"))
    }
}

fn launch_agent_path() -> Result<std::path::PathBuf> {
    let home = std::env::var("HOME").context("HOME not set")?;
    Ok(std::path::PathBuf::from(home)
        .join("Library")
        .join("LaunchAgents")
        .join(format!("{LAUNCH_AGENT_LABEL}.plist")))
}

fn active_network_service() -> Option<String> {
    let out = Command::new("networksetup")
        .arg("-listallnetworkservices")
        .output()
        .ok()?;
    for line in String::from_utf8_lossy(&out.stdout).lines().skip(1) {
        let trimmed = line.trim();
        if !trimmed.is_empty()
            && !trimmed.starts_with('*')
            && (trimmed.eq_ignore_ascii_case("Wi-Fi") || trimmed.contains("Ethernet"))
        {
            return Some(trimmed.to_string());
        }
    }
    None
}
