#![cfg(all(unix, not(target_os = "macos")))]

use super::{
    AUTOSTART_ARG, AutostartLevel, AutostartStatus, PlatformAdapter, PlatformCapabilities,
    PlatformKind, SystemProxySpec, SystemProxyStatus, args_contain_autostart,
};
use anyhow::{Context, Result, anyhow};
use std::path::{Path, PathBuf};
use std::process::Command;

pub struct LinuxPlatform;

impl PlatformAdapter for LinuxPlatform {
    fn capabilities(&self) -> PlatformCapabilities {
        let supports_proxy = detect_desktop_proxy_backend().is_some();
        PlatformCapabilities {
            platform: PlatformKind::Linux,
            platform_name: "Linux",
            supports_system_proxy: supports_proxy,
            supports_admin_autostart: false,
            supports_autostart_delay: false,
            supports_elevate_relaunch: false,
        }
    }

    fn find_process_by_path(&self, exe: &Path) -> Result<Option<u32>> {
        let target = std::fs::canonicalize(exe).unwrap_or_else(|_| exe.to_path_buf());
        let Ok(entries) = std::fs::read_dir("/proc") else {
            return Ok(None);
        };
        for entry in entries.flatten() {
            let Ok(pid) = entry.file_name().to_string_lossy().parse::<u32>() else {
                continue;
            };
            let exe_link = entry.path().join("exe");
            if let Ok(resolved) = std::fs::read_link(&exe_link)
                && resolved == target
            {
                return Ok(Some(pid));
            }
        }
        Ok(None)
    }

    fn start_core_hidden(&self, exe: &Path, config_path: &Path, work_dir: &Path) -> Result<u32> {
        let child = Command::new(exe)
            .arg("-d")
            .arg(work_dir)
            .arg("-f")
            .arg(config_path)
            .current_dir(work_dir)
            .spawn()
            .with_context(|| format!("Spawn mihomo on Linux: {}", exe.display()))?;
        Ok(child.id())
    }

    fn is_process_alive(&self, pid: u32, exe: &Path) -> bool {
        if pid == 0 {
            return false;
        }
        let target = std::fs::canonicalize(exe).unwrap_or_else(|_| exe.to_path_buf());
        std::fs::read_link(format!("/proc/{pid}/exe"))
            .map(|p| p == target)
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
        match detect_desktop_proxy_backend() {
            Some("gnome") => {
                let mode = Command::new("gsettings")
                    .args(["get", "org.gnome.system.proxy", "mode"])
                    .output()?;
                let enabled = String::from_utf8_lossy(&mode.stdout).contains("manual");
                let host = Command::new("gsettings")
                    .args(["get", "org.gnome.system.proxy.http", "host"])
                    .output()
                    .map(|o| {
                        String::from_utf8_lossy(&o.stdout)
                            .trim()
                            .trim_matches('\'')
                            .to_string()
                    })
                    .unwrap_or_default();
                let port = Command::new("gsettings")
                    .args(["get", "org.gnome.system.proxy.http", "port"])
                    .output()
                    .map(|o| String::from_utf8_lossy(&o.stdout).trim().to_string())
                    .unwrap_or_default();
                let server = if !host.is_empty() && !port.is_empty() {
                    format!("{host}:{port}")
                } else {
                    String::new()
                };
                Ok(SystemProxyStatus { enabled, server })
            }
            _ => Ok(SystemProxyStatus::default()),
        }
    }

    fn set_system_proxy(&self, enabled: bool, spec: Option<&SystemProxySpec>) -> Result<()> {
        match detect_desktop_proxy_backend() {
            Some("gnome") => {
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
                    for schema in [
                        "org.gnome.system.proxy.http",
                        "org.gnome.system.proxy.https",
                        "org.gnome.system.proxy.socks",
                    ] {
                        let _ = Command::new("gsettings")
                            .args(["set", schema, "host", host])
                            .status();
                        let _ = Command::new("gsettings")
                            .args(["set", schema, "port", &p])
                            .status();
                    }
                    let ignore_items: Vec<String> = s
                        .bypass
                        .iter()
                        .filter(|d| !d.eq_ignore_ascii_case("<local>"))
                        .map(|d| format!("'{}'", d.replace('\'', "\\'")))
                        .collect();
                    let ignore_list = format!("[{}]", ignore_items.join(", "));
                    let _ = Command::new("gsettings")
                        .args([
                            "set",
                            "org.gnome.system.proxy",
                            "ignore-hosts",
                            &ignore_list,
                        ])
                        .status();
                    Command::new("gsettings")
                        .args(["set", "org.gnome.system.proxy", "mode", "manual"])
                        .status()?;
                } else {
                    Command::new("gsettings")
                        .args(["set", "org.gnome.system.proxy", "mode", "none"])
                        .status()?;
                }
                Ok(())
            }
            _ => Err(anyhow!(
                "System proxy toggling is not supported on this Linux desktop environment"
            )),
        }
    }

    fn get_autostart(&self, _exe: &Path) -> Result<AutostartStatus> {
        let desktop = xdg_autostart_path()?;
        if desktop.exists() {
            let text = std::fs::read_to_string(&desktop).unwrap_or_default();
            let has_launch_arg = text
                .lines()
                .filter_map(|line| line.strip_prefix("Exec="))
                .any(args_contain_autostart);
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
        let desktop = xdg_autostart_path()?;
        if status.level == AutostartLevel::Off {
            if desktop.exists() {
                let _ = std::fs::remove_file(&desktop);
            }
            return Ok(());
        }
        if let Some(parent) = desktop.parent() {
            std::fs::create_dir_all(parent)?;
        }
        let body = format!(
            "[Desktop Entry]\nType=Application\nName=mipulse\nComment=Mihomo Desktop Controller & Traffic Monitor\nExec=\"{}\" {AUTOSTART_ARG}\nTerminal=false\nX-GNOME-Autostart-enabled=true\n",
            exe.display()
        );
        std::fs::write(&desktop, body)?;
        Ok(())
    }

    fn is_elevated(&self) -> bool {
        false
    }

    fn relaunch_elevated(&self, _exe: &Path) -> Result<()> {
        Err(anyhow!(
            "Use setcap on the mihomo binary instead of elevating GUI on Linux"
        ))
    }
}

fn xdg_autostart_path() -> Result<PathBuf> {
    if let Ok(xdg) = std::env::var("XDG_CONFIG_HOME")
        && !xdg.trim().is_empty()
    {
        return Ok(PathBuf::from(xdg).join("autostart").join("mipulse.desktop"));
    }
    let home = std::env::var("HOME").context("HOME not set")?;
    Ok(PathBuf::from(home)
        .join(".config")
        .join("autostart")
        .join("mipulse.desktop"))
}

fn detect_desktop_proxy_backend() -> Option<&'static str> {
    let de = std::env::var("XDG_CURRENT_DESKTOP")
        .unwrap_or_default()
        .to_ascii_lowercase();
    if de.contains("gnome") || de.contains("ubuntu") || de.contains("cinnamon") {
        return Some("gnome");
    }
    None
}
