#![cfg(target_os = "windows")]

use super::{
    AUTOSTART_ARG, AutostartLevel, AutostartStatus, PlatformAdapter, PlatformCapabilities,
    PlatformKind, SystemProxySpec, SystemProxyStatus, args_contain_autostart,
};
use crate::config::ThemeSetting;
use anyhow::{Context, Result, anyhow};
use sha2::{Digest, Sha256};
use std::ffi::OsStr;
use std::os::windows::ffi::OsStrExt;
use std::os::windows::process::CommandExt;
use std::path::{Path, PathBuf};
use std::process::Command;
use windows::Win32::Foundation::{
    CloseHandle, ERROR_NO_MORE_FILES, HANDLE, WAIT_OBJECT_0, WAIT_TIMEOUT,
};
use windows::Win32::Networking::WinInet::{
    INTERNET_OPTION_REFRESH, INTERNET_OPTION_SETTINGS_CHANGED, InternetSetOptionW,
};
use windows::Win32::Security::{
    GetTokenInformation, TOKEN_ELEVATION, TOKEN_QUERY, TOKEN_USER, TokenElevation, TokenUser,
};
use windows::Win32::System::Diagnostics::ToolHelp::{
    CreateToolhelp32Snapshot, PROCESSENTRY32W, Process32FirstW, Process32NextW, TH32CS_SNAPPROCESS,
};
use windows::Win32::System::LibraryLoader::{GetProcAddress, LoadLibraryW};
use windows::Win32::System::Memory::{
    SETPROCESSWORKINGSETSIZEEX_FLAGS, SetProcessWorkingSetSizeEx,
};
use windows::Win32::System::Registry::{
    HKEY, HKEY_CURRENT_USER, KEY_QUERY_VALUE, KEY_SET_VALUE, REG_DWORD, REG_SZ, RegCloseKey,
    RegOpenKeyExW, RegQueryValueExW, RegSetValueExW,
};
use windows::Win32::System::Threading::{
    CREATE_NO_WINDOW, GetCurrentProcess, OpenProcess, OpenProcessToken, PROCESS_NAME_WIN32,
    PROCESS_QUERY_LIMITED_INFORMATION, PROCESS_SYNCHRONIZE, PROCESS_TERMINATE,
    QueryFullProcessImageNameW, TerminateProcess, WaitForSingleObject,
};
use windows::Win32::UI::Shell::ShellExecuteW;
use windows::Win32::UI::WindowsAndMessaging::{GetSystemMetrics, SM_CXSMICON, SW_SHOWNORMAL};
use windows::core::{PCSTR, PCWSTR, PWSTR};

const INTERNET_SETTINGS_KEY: &str = r"Software\Microsoft\Windows\CurrentVersion\Internet Settings";

/// Enables dark-mode & Win11 themed rendering for Win32 HMENU context menus (used by `tray-icon`/`muda`)
/// by invoking `uxtheme.dll`'s `SetPreferredAppMode` (ordinal 135) and `FlushMenuThemes` (ordinal 136).
pub fn sync_native_menu_theme(setting: ThemeSetting) {
    // PreferredAppMode: 0 = Default, 1 = AllowDark (follows Windows), 2 = ForceDark, 3 = ForceLight
    let mode: i32 = match setting {
        ThemeSetting::System => 1,
        ThemeSetting::Dark => 2,
        ThemeSetting::Light => 3,
    };
    unsafe {
        let dll = to_wide("uxtheme.dll");
        let Ok(hmod) = LoadLibraryW(PCWSTR(dll.as_ptr())) else {
            return;
        };
        if let Some(proc) = GetProcAddress(hmod, PCSTR(135usize as *const u8)) {
            let set_preferred_app_mode: unsafe extern "system" fn(i32) -> i32 =
                std::mem::transmute(proc);
            let _ = set_preferred_app_mode(mode);
        }
        if let Some(proc) = GetProcAddress(hmod, PCSTR(136usize as *const u8)) {
            let flush_menu_themes: unsafe extern "system" fn() = std::mem::transmute(proc);
            flush_menu_themes();
        }
    }
}

/// Returns the exact native small-icon dimension (`SM_CXSMICON`) for the current Windows DPI
/// (e.g. 16px at 100%, 20px at 125%, 24px at 150%, 32px at 200%) so tray icons render 1:1
/// without blurry OS downscaling.
pub fn tray_icon_size() -> u32 {
    let px = unsafe { GetSystemMetrics(SM_CXSMICON) };
    if (16..=64).contains(&px) {
        px as u32
    } else {
        32
    }
}

/// Advises Windows to trim idle pages from the process working set when the main GUI window closes.
pub fn trim_working_set() {
    unsafe {
        let _ = SetProcessWorkingSetSizeEx(
            GetCurrentProcess(),
            usize::MAX,
            usize::MAX,
            SETPROCESSWORKINGSETSIZEEX_FLAGS(0),
        );
    }
}

pub struct WindowsPlatform;

impl PlatformAdapter for WindowsPlatform {
    fn capabilities(&self) -> PlatformCapabilities {
        PlatformCapabilities {
            platform: PlatformKind::Windows,
            platform_name: "Windows",
            supports_system_proxy: true,
            supports_admin_autostart: true,
            supports_autostart_delay: true,
            supports_elevate_relaunch: true,
        }
    }

    fn find_process_by_path(&self, exe: &Path) -> Result<Option<u32>> {
        let Some(base_name) = exe.file_name().and_then(|s| s.to_str()) else {
            return Ok(None);
        };
        let target = canonical_lowercase(exe);

        unsafe {
            let snap = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0)
                .context("CreateToolhelp32Snapshot failed")?;
            let _snap_guard = HandleGuard(snap);

            let mut entry = PROCESSENTRY32W {
                dwSize: std::mem::size_of::<PROCESSENTRY32W>() as u32,
                ..Default::default()
            };

            let mut found: Option<u32> = None;
            if Process32FirstW(snap, &mut entry).is_ok() {
                loop {
                    let proc_name = utf16_z_to_string(&entry.szExeFile);
                    if proc_name.eq_ignore_ascii_case(base_name)
                        && let Ok(proc_h) = OpenProcess(
                            PROCESS_QUERY_LIMITED_INFORMATION,
                            false,
                            entry.th32ProcessID,
                        )
                    {
                        let _pg = HandleGuard(proc_h);
                        if let Ok(img_path) = query_process_image(proc_h)
                            && canonical_lowercase(Path::new(&img_path)) == target
                        {
                            if found.is_some() {
                                return Err(anyhow!(
                                    "Multiple Mihomo processes found for {}",
                                    exe.display()
                                ));
                            }
                            found = Some(entry.th32ProcessID);
                        }
                    }
                    if let Err(err) = Process32NextW(snap, &mut entry) {
                        if err.code() == ERROR_NO_MORE_FILES.to_hresult() {
                            break;
                        }
                        break;
                    }
                }
            }
            Ok(found)
        }
    }

    fn start_core_hidden(&self, exe: &Path, config_path: &Path, work_dir: &Path) -> Result<u32> {
        let child = Command::new(exe)
            .arg("-d")
            .arg(work_dir)
            .arg("-f")
            .arg(config_path)
            .current_dir(work_dir)
            .creation_flags(CREATE_NO_WINDOW.0)
            .spawn()
            .with_context(|| format!("Failed to spawn Mihomo: {}", exe.display()))?;
        Ok(child.id())
    }

    fn is_process_alive(&self, pid: u32, exe: &Path) -> bool {
        if pid == 0 {
            return false;
        }
        unsafe {
            let Ok(h) = OpenProcess(
                PROCESS_QUERY_LIMITED_INFORMATION | PROCESS_SYNCHRONIZE,
                false,
                pid,
            ) else {
                return false;
            };
            let _guard = HandleGuard(h);
            if WaitForSingleObject(h, 0) != WAIT_TIMEOUT {
                return false;
            }
            match query_process_image(h) {
                Ok(p) => canonical_lowercase(Path::new(&p)) == canonical_lowercase(exe),
                Err(_) => false,
            }
        }
    }

    fn stop_process(&self, pid: u32, exe: &Path) -> Result<()> {
        if pid == 0 {
            return Ok(());
        }
        unsafe {
            let Ok(h) = OpenProcess(
                PROCESS_TERMINATE | PROCESS_QUERY_LIMITED_INFORMATION | PROCESS_SYNCHRONIZE,
                false,
                pid,
            ) else {
                return Ok(());
            };
            let _guard = HandleGuard(h);
            if WaitForSingleObject(h, 0) == WAIT_OBJECT_0 {
                return Ok(());
            }
            let img = query_process_image(h)?;
            if canonical_lowercase(Path::new(&img)) != canonical_lowercase(exe) {
                return Err(anyhow!("Process PID {pid} no longer matches Mihomo binary"));
            }
            TerminateProcess(h, 0).context("TerminateProcess failed")?;
            if WaitForSingleObject(h, 5000) == WAIT_TIMEOUT {
                return Err(anyhow!(
                    "Timed out waiting for Mihomo process {pid} to exit"
                ));
            }
            Ok(())
        }
    }

    fn get_system_proxy(&self) -> Result<SystemProxyStatus> {
        unsafe {
            let key_w = to_wide(INTERNET_SETTINGS_KEY);
            let mut hkey = HKEY::default();
            RegOpenKeyExW(
                HKEY_CURRENT_USER,
                PCWSTR(key_w.as_ptr()),
                0,
                KEY_QUERY_VALUE,
                &mut hkey,
            )
            .ok()
            .context("Open Internet Settings registry key")?;
            let _kg = RegKeyGuard(hkey);

            let enabled = query_reg_dword(hkey, "ProxyEnable").unwrap_or(0) != 0;
            let server = query_reg_string(hkey, "ProxyServer").unwrap_or_default();
            Ok(SystemProxyStatus { enabled, server })
        }
    }

    fn set_system_proxy(&self, enabled: bool, spec: Option<&SystemProxySpec>) -> Result<()> {
        let spec = if enabled {
            let s = spec.ok_or_else(|| anyhow!("Missing system proxy configuration"))?;
            if s.port == 0 {
                return Err(anyhow!("No valid local proxy port configured in YAML"));
            }
            Some(s)
        } else {
            None
        };
        unsafe {
            let key_w = to_wide(INTERNET_SETTINGS_KEY);
            let mut hkey = HKEY::default();
            RegOpenKeyExW(
                HKEY_CURRENT_USER,
                PCWSTR(key_w.as_ptr()),
                0,
                KEY_SET_VALUE,
                &mut hkey,
            )
            .ok()
            .context("Open Internet Settings for writing")?;
            let _kg = RegKeyGuard(hkey);

            if let Some(s) = spec {
                let host = if s.host.trim().is_empty() {
                    "127.0.0.1"
                } else {
                    s.host.trim()
                };
                set_reg_string(hkey, "ProxyServer", &format!("{host}:{}", s.port))?;
                let bypass = s.bypass.join(";");
                set_reg_string(hkey, "ProxyOverride", &bypass)?;
            }
            set_reg_dword(hkey, "ProxyEnable", if enabled { 1 } else { 0 })?;

            let _ = InternetSetOptionW(None, INTERNET_OPTION_SETTINGS_CHANGED, None, 0);
            let _ = InternetSetOptionW(None, INTERNET_OPTION_REFRESH, None, 0);
            Ok(())
        }
    }

    fn get_autostart(&self, exe: &Path) -> Result<AutostartStatus> {
        let name = scheduled_task_name(exe);
        let out = run_schtasks(&["/Query", "/TN", &name, "/XML"]);
        match out {
            Ok(bytes) => {
                let text = decode_windows_xml(&bytes);
                let enabled = !text.contains("<Enabled>false</Enabled>");
                let is_admin = text.contains("<RunLevel>HighestAvailable</RunLevel>");
                let delay = extract_xml_tag(&text, "Delay")
                    .map(|d| parse_iso_delay(&d))
                    .unwrap_or(15);
                let level = if !enabled {
                    AutostartLevel::Off
                } else if is_admin {
                    AutostartLevel::Admin
                } else {
                    AutostartLevel::Normal
                };
                let has_launch_arg = level != AutostartLevel::Off
                    && extract_xml_tag(&text, "Arguments")
                        .is_some_and(|a| args_contain_autostart(&a));
                Ok(AutostartStatus {
                    level,
                    delay_seconds: delay,
                    has_launch_arg,
                })
            }
            Err(_) => Ok(AutostartStatus::default()),
        }
    }

    fn set_autostart(&self, exe: &Path, status: AutostartStatus) -> Result<()> {
        let name = scheduled_task_name(exe);
        if status.level == AutostartLevel::Off {
            let _ = run_schtasks(&["/Delete", "/TN", &name, "/F"]);
            return Ok(());
        }
        let delay = status.delay_seconds.min(600);
        let run_level = if status.level == AutostartLevel::Admin {
            "HighestAvailable"
        } else {
            "LeastPrivilege"
        };
        let sid = current_user_sid().unwrap_or_else(|_| String::new());
        let exe_str = xml_escape(&exe.display().to_string());
        let work_dir = xml_escape(
            &exe.parent()
                .map(|p| p.display().to_string())
                .unwrap_or_default(),
        );
        let user_id_tag = if sid.is_empty() {
            String::new()
        } else {
            format!("<UserId>{}</UserId>", xml_escape(&sid))
        };

        let xml = format!(
            "<?xml version=\"1.0\" encoding=\"UTF-16\"?>\r\n\
<Task version=\"1.2\" xmlns=\"http://schemas.microsoft.com/windows/2004/02/mit/task\">\r\n\
  <Triggers><LogonTrigger><Enabled>true</Enabled>{user_id_tag}<Delay>PT{delay}S</Delay></LogonTrigger></Triggers>\r\n\
  <Principals><Principal id=\"Author\">{user_id_tag}<LogonType>InteractiveToken</LogonType><RunLevel>{run_level}</RunLevel></Principal></Principals>\r\n\
  <Settings><MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy><DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries><StopIfGoingOnBatteries>false</StopIfGoingOnBatteries><StartWhenAvailable>true</StartWhenAvailable><RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable><AllowStartOnDemand>true</AllowStartOnDemand><Enabled>true</Enabled><ExecutionTimeLimit>PT0S</ExecutionTimeLimit></Settings>\r\n\
  <Actions Context=\"Author\"><Exec><Command>{exe_str}</Command><Arguments>{AUTOSTART_ARG}</Arguments><WorkingDirectory>{work_dir}</WorkingDirectory></Exec></Actions>\r\n\
</Task>"
        );

        let tmp_path = std::env::temp_dir().join(format!(
            "mipulse-task-{}.xml",
            chrono::Utc::now().timestamp_millis()
        ));
        let mut utf16_bytes = vec![0xFFu8, 0xFEu8];
        for u in xml.encode_utf16() {
            utf16_bytes.extend_from_slice(&u.to_le_bytes());
        }
        std::fs::write(&tmp_path, utf16_bytes)?;
        let res = run_schtasks(&[
            "/Create",
            "/TN",
            &name,
            "/XML",
            &tmp_path.display().to_string(),
            "/F",
        ]);
        let _ = std::fs::remove_file(&tmp_path);
        res.map(|_| ()).context(
            "Failed to create scheduled task (Admin autostart requires running as Administrator)",
        )
    }

    fn is_elevated(&self) -> bool {
        unsafe {
            let mut token = HANDLE::default();
            if OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &mut token).is_err() {
                return false;
            }
            let _tg = HandleGuard(token);
            let mut elev = TOKEN_ELEVATION::default();
            let mut ret_len = 0u32;
            if GetTokenInformation(
                token,
                TokenElevation,
                Some(&mut elev as *mut _ as *mut _),
                std::mem::size_of::<TOKEN_ELEVATION>() as u32,
                &mut ret_len,
            )
            .is_ok()
            {
                elev.TokenIsElevated != 0
            } else {
                false
            }
        }
    }

    fn relaunch_elevated(&self, exe: &Path) -> Result<()> {
        let verb = to_wide("runas");
        let file = to_wide(&exe.display().to_string());
        unsafe {
            let h = ShellExecuteW(
                None,
                PCWSTR(verb.as_ptr()),
                PCWSTR(file.as_ptr()),
                PCWSTR::null(),
                PCWSTR::null(),
                SW_SHOWNORMAL,
            );
            if (h.0 as isize) <= 32 {
                return Err(anyhow!("ShellExecuteW runas cancelled or failed"));
            }
        }
        Ok(())
    }
}

struct HandleGuard(HANDLE);
impl Drop for HandleGuard {
    fn drop(&mut self) {
        if !self.0.is_invalid() {
            unsafe {
                let _ = CloseHandle(self.0);
            }
        }
    }
}

struct RegKeyGuard(HKEY);
impl Drop for RegKeyGuard {
    fn drop(&mut self) {
        if !self.0.is_invalid() {
            unsafe {
                let _ = RegCloseKey(self.0);
            }
        }
    }
}

fn to_wide(s: &str) -> Vec<u16> {
    OsStr::new(s).encode_wide().chain(Some(0)).collect()
}

fn utf16_z_to_string(buf: &[u16]) -> String {
    let end = buf.iter().position(|&c| c == 0).unwrap_or(buf.len());
    String::from_utf16_lossy(&buf[..end])
}

fn canonical_lowercase(p: &Path) -> String {
    let resolved: PathBuf = std::fs::canonicalize(p).unwrap_or_else(|_| p.to_path_buf());
    resolved
        .to_string_lossy()
        .trim_start_matches(r"\\?\")
        .to_ascii_lowercase()
}

unsafe fn query_process_image(h: HANDLE) -> Result<String> {
    let mut buf = vec![0u16; 4096];
    let mut len = buf.len() as u32;
    unsafe {
        QueryFullProcessImageNameW(h, PROCESS_NAME_WIN32, PWSTR(buf.as_mut_ptr()), &mut len)
            .context("QueryFullProcessImageNameW")?;
    }
    Ok(String::from_utf16_lossy(&buf[..len as usize]))
}

unsafe fn query_reg_dword(hkey: HKEY, name: &str) -> Result<u32> {
    let name_w = to_wide(name);
    let mut val = 0u32;
    let mut size = std::mem::size_of::<u32>() as u32;
    unsafe {
        RegQueryValueExW(
            hkey,
            PCWSTR(name_w.as_ptr()),
            None,
            None,
            Some(&mut val as *mut u32 as *mut u8),
            Some(&mut size),
        )
        .ok()?;
    }
    Ok(val)
}

unsafe fn query_reg_string(hkey: HKEY, name: &str) -> Result<String> {
    let name_w = to_wide(name);
    let mut size = 0u32;
    unsafe {
        RegQueryValueExW(
            hkey,
            PCWSTR(name_w.as_ptr()),
            None,
            None,
            None,
            Some(&mut size),
        )
        .ok()?;
        let mut buf = vec![0u16; (size as usize / 2) + 1];
        RegQueryValueExW(
            hkey,
            PCWSTR(name_w.as_ptr()),
            None,
            None,
            Some(buf.as_mut_ptr() as *mut u8),
            Some(&mut size),
        )
        .ok()?;
        Ok(utf16_z_to_string(&buf))
    }
}

unsafe fn set_reg_dword(hkey: HKEY, name: &str, val: u32) -> Result<()> {
    let name_w = to_wide(name);
    let bytes = val.to_le_bytes();
    unsafe {
        RegSetValueExW(hkey, PCWSTR(name_w.as_ptr()), 0, REG_DWORD, Some(&bytes)).ok()?;
    }
    Ok(())
}

unsafe fn set_reg_string(hkey: HKEY, name: &str, val: &str) -> Result<()> {
    let name_w = to_wide(name);
    let val_w = to_wide(val);
    let bytes = unsafe { std::slice::from_raw_parts(val_w.as_ptr() as *const u8, val_w.len() * 2) };
    unsafe {
        RegSetValueExW(hkey, PCWSTR(name_w.as_ptr()), 0, REG_SZ, Some(bytes)).ok()?;
    }
    Ok(())
}

fn scheduled_task_name(exe: &Path) -> String {
    let canonical = canonical_lowercase(exe);
    let digest = Sha256::digest(canonical.as_bytes());
    let short_hash = hex::encode(&digest[..4]);
    format!("mipulse-{short_hash}")
}

fn run_schtasks(args: &[&str]) -> Result<Vec<u8>> {
    let output = Command::new("schtasks.exe")
        .args(args)
        .creation_flags(CREATE_NO_WINDOW.0)
        .output()
        .context("Invoke schtasks.exe")?;
    if !output.status.success() {
        return Err(anyhow!(
            "schtasks failed ({}): {}",
            output.status,
            String::from_utf8_lossy(&output.stderr)
        ));
    }
    Ok(output.stdout)
}

fn decode_windows_xml(bytes: &[u8]) -> String {
    if bytes.len() >= 2 && ((bytes[0] == 0xFF && bytes[1] == 0xFE) || bytes[1] == 0) {
        let slice = if bytes[0] == 0xFF && bytes[1] == 0xFE {
            &bytes[2..]
        } else {
            bytes
        };
        let words: Vec<u16> = slice
            .as_chunks::<2>()
            .0
            .iter()
            .map(|c| u16::from_le_bytes([c[0], c[1]]))
            .collect();
        String::from_utf16_lossy(&words)
    } else {
        String::from_utf8_lossy(bytes).to_string()
    }
}

fn extract_xml_tag(xml: &str, tag: &str) -> Option<String> {
    let open = format!("<{tag}>");
    let close = format!("</{tag}>");
    let start = xml.find(&open)? + open.len();
    let end = xml[start..].find(&close)? + start;
    Some(xml[start..end].trim().to_string())
}

fn parse_iso_delay(raw: &str) -> u32 {
    let Some(rest) = raw.trim().strip_prefix("PT") else {
        return 15;
    };
    let mut total = 0u32;
    let mut num = String::new();
    for ch in rest.chars() {
        if ch.is_ascii_digit() {
            num.push(ch);
        } else if let Ok(v) = num.parse::<u32>() {
            match ch {
                'H' => total = total.saturating_add(v * 3600),
                'M' => total = total.saturating_add(v * 60),
                'S' => total = total.saturating_add(v),
                _ => return 15,
            }
            num.clear();
        }
    }
    total.min(600)
}

fn xml_escape(s: &str) -> String {
    s.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&apos;")
}

fn current_user_sid() -> Result<String> {
    use windows::Win32::Foundation::LocalFree;
    use windows::Win32::Security::Authorization::ConvertSidToStringSidW;
    unsafe {
        let mut token = HANDLE::default();
        OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &mut token)?;
        let _tg = HandleGuard(token);
        let mut len = 0u32;
        let _ = GetTokenInformation(token, TokenUser, None, 0, &mut len);
        let mut buf = vec![0u8; len as usize];
        GetTokenInformation(
            token,
            TokenUser,
            Some(buf.as_mut_ptr() as *mut _),
            len,
            &mut len,
        )?;
        let user = &*(buf.as_ptr() as *const TOKEN_USER);
        let mut sid_pwstr = PWSTR::null();
        ConvertSidToStringSidW(user.User.Sid, &mut sid_pwstr)?;
        let sid_str = sid_pwstr.to_string().unwrap_or_default();
        let _ = LocalFree(windows::Win32::Foundation::HLOCAL(sid_pwstr.0 as *mut _));
        Ok(sid_str)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_autostart_arguments_from_task_xml() {
        let xml = r#"<Actions Context="Author"><Exec><Command>C:\mipulse.exe</Command><Arguments>--autostart</Arguments><WorkingDirectory>C:\</WorkingDirectory></Exec></Actions>"#;
        let args = extract_xml_tag(xml, "Arguments").expect("Arguments tag");
        assert!(args_contain_autostart(&args));

        let legacy_xml = r#"<Actions Context="Author"><Exec><Command>C:\mipulse.exe</Command><WorkingDirectory>C:\</WorkingDirectory></Exec></Actions>"#;
        assert!(extract_xml_tag(legacy_xml, "Arguments").is_none());
    }
}
