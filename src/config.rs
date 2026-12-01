#![allow(dead_code)]

use anyhow::{Context, Result, anyhow};
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;
use std::fs;
use std::path::{Path, PathBuf};
use url::Url;

pub const APP_NAME: &str = "mipulse";
pub const APP_VERSION: &str = env!("MIPULSE_VERSION");
pub const LEGACY_CONFIG_FILENAME: &str = "mipulse.toml";
pub const DB_FILENAME: &str = "mipulse.db";
pub const LOG_FILENAME: &str = "mipulse.log";
pub const DEFAULT_PROXY_HOST: &str = "127.0.0.1";
pub const DEFAULT_PROXY_BYPASS: &str = "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>";

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "kebab-case")]
pub enum UiDensity {
    Compact,
    #[default]
    Standard,
    Comfortable,
}

impl UiDensity {
    pub fn to_gpui_size(self) -> gpui_kit::component::Size {
        match self {
            UiDensity::Compact => gpui_kit::component::Size::Small,
            UiDensity::Standard | UiDensity::Comfortable => gpui_kit::component::Size::Medium,
        }
    }

    pub fn max_control_radius(self) -> f32 {
        match self {
            UiDensity::Compact => 8.0,
            UiDensity::Standard => 10.0,
            UiDensity::Comfortable => 12.0,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "kebab-case")]
pub enum LanguageSetting {
    #[default]
    Auto,
    ZhCn,
    EnUs,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "kebab-case")]
pub enum ThemeSetting {
    #[default]
    System,
    Light,
    Dark,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "kebab-case")]
pub enum ThemePreset {
    #[default]
    PulseCobalt,
    ShadcnZinc,
    OceanSlate,
    EmeraldForest,
    VioletDusk,
    WarmAmber,
    Custom,
}

impl ThemePreset {
    pub const BUILTIN: [ThemePreset; 6] = [
        ThemePreset::PulseCobalt,
        ThemePreset::ShadcnZinc,
        ThemePreset::OceanSlate,
        ThemePreset::EmeraldForest,
        ThemePreset::VioletDusk,
        ThemePreset::WarmAmber,
    ];
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "kebab-case")]
pub enum RadiusPreset {
    None,
    Sharp,
    #[default]
    Default,
    Rounded,
    Custom,
}

impl RadiusPreset {
    pub const ALL: [RadiusPreset; 5] = [
        RadiusPreset::None,
        RadiusPreset::Sharp,
        RadiusPreset::Default,
        RadiusPreset::Rounded,
        RadiusPreset::Custom,
    ];

    pub fn resolve_px(self, custom_px: u8, max_control_radius: f32) -> (f32, f32) {
        match self {
            RadiusPreset::None => (0.0, 0.0),
            RadiusPreset::Sharp => (4.0_f32.min(max_control_radius), 6.0),
            RadiusPreset::Default => (6.0_f32.min(max_control_radius), 10.0),
            RadiusPreset::Rounded => (10.0_f32.min(max_control_radius), 14.0),
            RadiusPreset::Custom => {
                let raw = (custom_px as f32).clamp(0.0, 14.0);
                let base = raw.min(max_control_radius);
                let lg = if raw == 0.0 {
                    0.0
                } else {
                    (raw + 4.0).min(18.0)
                };
                (base, lg)
            }
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "lowercase")]
pub enum ProfileKind {
    #[default]
    Local,
    Url,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ProfileConfig {
    #[serde(rename = "type", default)]
    pub kind: ProfileKind,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub url: String,
}

impl Default for ProfileConfig {
    fn default() -> Self {
        Self {
            kind: ProfileKind::Local,
            path: String::new(),
            url: String::new(),
        }
    }
}

impl ProfileConfig {
    pub fn resolve_local_path(&self, base_dir: &Path) -> PathBuf {
        resolve_path(base_dir, &self.path)
    }

    pub fn validate(&self, base_dir: &Path) -> Result<()> {
        match self.kind {
            ProfileKind::Local => {
                if self.path.trim().is_empty() {
                    return Err(anyhow!("Local profile YAML path is empty"));
                }
                let p = self.resolve_local_path(base_dir);
                let meta = fs::metadata(&p)
                    .with_context(|| format!("Cannot access YAML file: {}", p.display()))?;
                if meta.is_dir() {
                    return Err(anyhow!("Profile path is a directory: {}", p.display()));
                }
                Ok(())
            }
            ProfileKind::Url => {
                let parsed = Url::parse(self.url.trim())
                    .map_err(|_| anyhow!("Invalid remote profile URL"))?;
                if parsed.host_str().is_none()
                    || (parsed.scheme() != "http" && parsed.scheme() != "https")
                {
                    return Err(anyhow!("Remote profile URL must use http:// or https://"));
                }
                Ok(())
            }
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct SystemProxyConfig {
    #[serde(default)]
    pub use_custom: bool,
    #[serde(default = "default_proxy_host")]
    pub host: String,
    #[serde(default)]
    pub port: u16,
    #[serde(default = "default_proxy_bypass")]
    pub bypass: String,
}

impl Default for SystemProxyConfig {
    fn default() -> Self {
        Self {
            use_custom: false,
            host: default_proxy_host(),
            port: 0,
            bypass: default_proxy_bypass(),
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct CoreConfig {
    #[serde(default)]
    pub path: String,
    #[serde(default = "default_active_profile")]
    pub active_profile: String,
    #[serde(default = "default_true")]
    pub auto_start_core: bool,
}

impl Default for CoreConfig {
    fn default() -> Self {
        Self {
            path: String::new(),
            active_profile: default_active_profile(),
            auto_start_core: true,
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct UiConfig {
    #[serde(default)]
    pub language: LanguageSetting,
    #[serde(default)]
    pub theme: ThemeSetting,
    #[serde(default)]
    pub theme_preset: ThemePreset,
    #[serde(default = "default_custom_primary_hex")]
    pub custom_primary_hex: String,
    #[serde(default)]
    pub radius_preset: RadiusPreset,
    #[serde(default = "default_custom_radius_px")]
    pub custom_radius_px: u8,
    #[serde(default)]
    pub ui_density: UiDensity,
    #[serde(default = "default_true")]
    pub shadow_enabled: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub font_family: String,
    #[serde(default = "default_true")]
    pub autostart_to_tray: bool,
    #[serde(default = "default_true")]
    pub close_to_tray: bool,
    #[serde(default = "default_true")]
    pub auto_check_updates: bool,
    #[serde(default)]
    pub sidebar_collapsed: bool,
}

impl Default for UiConfig {
    fn default() -> Self {
        Self {
            language: LanguageSetting::Auto,
            theme: ThemeSetting::System,
            theme_preset: ThemePreset::PulseCobalt,
            custom_primary_hex: default_custom_primary_hex(),
            radius_preset: RadiusPreset::Default,
            custom_radius_px: default_custom_radius_px(),
            ui_density: UiDensity::Standard,
            shadow_enabled: true,
            font_family: String::new(),
            autostart_to_tray: true,
            close_to_tray: true,
            auto_check_updates: true,
            sidebar_collapsed: false,
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct MonitorConfig {
    #[serde(default = "default_retention_days")]
    pub retention_days: u32,
    #[serde(default)]
    pub filter_direct_traffic: bool,
    #[serde(default = "default_true")]
    pub domain_grouping_enabled: bool,
    #[serde(default = "default_poll_interval_ms")]
    pub poll_interval_ms: u64,
    #[serde(default = "default_flush_interval_ms")]
    pub flush_interval_ms: u64,
}

impl Default for MonitorConfig {
    fn default() -> Self {
        Self {
            retention_days: default_retention_days(),
            filter_direct_traffic: false,
            domain_grouping_enabled: true,
            poll_interval_ms: default_poll_interval_ms(),
            flush_interval_ms: default_flush_interval_ms(),
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct AppConfig {
    #[serde(default)]
    pub core: CoreConfig,
    #[serde(default)]
    pub system_proxy: SystemProxyConfig,
    #[serde(default)]
    pub ui: UiConfig,
    #[serde(default)]
    pub monitor: MonitorConfig,
    #[serde(default = "default_profiles")]
    pub profiles: BTreeMap<String, ProfileConfig>,
}

impl Default for AppConfig {
    fn default() -> Self {
        Self {
            core: CoreConfig::default(),
            system_proxy: SystemProxyConfig::default(),
            ui: UiConfig::default(),
            monitor: MonitorConfig::default(),
            profiles: default_profiles(),
        }
    }
}

impl AppConfig {
    pub fn active_profile(&self) -> Option<&ProfileConfig> {
        self.profiles.get(&self.core.active_profile)
    }

    pub fn profile_names(&self) -> Vec<String> {
        self.profiles.keys().cloned().collect()
    }

    pub fn has_managed_core_configured(&self) -> bool {
        !self.core.path.trim().is_empty()
            && self
                .active_profile()
                .map(|p| match p.kind {
                    ProfileKind::Local => !p.path.trim().is_empty(),
                    ProfileKind::Url => !p.url.trim().is_empty(),
                })
                .unwrap_or(false)
    }

    pub fn validate_core(&self, base_dir: &Path) -> Result<()> {
        if self.core.path.trim().is_empty() {
            return Err(anyhow!("Mihomo executable path is not configured"));
        }
        let exe_path = resolve_path(base_dir, &self.core.path);
        let meta = fs::metadata(&exe_path)
            .with_context(|| format!("Cannot access Mihomo binary: {}", exe_path.display()))?;
        if meta.is_dir() {
            return Err(anyhow!(
                "Mihomo path is a directory: {}",
                exe_path.display()
            ));
        }
        validate_profile_name(&self.core.active_profile)?;
        let profile = self
            .active_profile()
            .ok_or_else(|| anyhow!("Active profile '{}' not found", self.core.active_profile))?;
        profile.validate(base_dir)?;
        Ok(())
    }

    pub fn normalize(&mut self) {
        self.system_proxy.host = self.system_proxy.host.trim().to_string();
        if self.system_proxy.host.is_empty() {
            self.system_proxy.host = default_proxy_host();
        }
        self.system_proxy.bypass = self.system_proxy.bypass.trim().to_string();
        self.ui.custom_radius_px = self.ui.custom_radius_px.min(14);
        if self.ui.custom_primary_hex.trim().is_empty() {
            self.ui.custom_primary_hex = default_custom_primary_hex();
        }
        self.monitor.retention_days = self.monitor.retention_days.clamp(1, 365);
        if self.monitor.poll_interval_ms < 500 {
            self.monitor.poll_interval_ms = 500;
        }
        if self.monitor.flush_interval_ms < 10_000 {
            self.monitor.flush_interval_ms = 10_000;
        }
        if self.profiles.is_empty() {
            self.profiles = default_profiles();
            self.core.active_profile = default_active_profile();
        }
    }

    /// One-time migration helper for legacy `mipulse.toml` files from earlier versions.
    pub fn load_legacy_toml(path: &Path) -> Result<Option<Self>> {
        if !path.exists() {
            return Ok(None);
        }
        let raw = fs::read_to_string(path)
            .with_context(|| format!("Read legacy config file {}", path.display()))?;
        let mut cfg: AppConfig = toml::from_str(&raw)
            .with_context(|| format!("Parse legacy TOML config {}", path.display()))?;
        cfg.normalize();
        Ok(Some(cfg))
    }
}

#[derive(Debug, Clone)]
pub struct AppPaths {
    pub exe_path: PathBuf,
    pub base_dir: PathBuf,
    pub data_dir: PathBuf,
    pub legacy_config_path: PathBuf,
    pub db_path: PathBuf,
    pub log_path: PathBuf,
    pub profile_cache_dir: PathBuf,
}

impl AppPaths {
    pub fn resolve() -> Result<Self> {
        let exe_path = std::env::current_exe().context("Resolve current executable path")?;
        let base_dir = exe_path
            .parent()
            .map(Path::to_path_buf)
            .ok_or_else(|| anyhow!("Executable has no parent directory"))?;

        let data_dir = resolve_writable_data_dir(&base_dir);
        let paths = Self::from_dirs(exe_path, base_dir, data_dir);
        paths.ensure_dirs()?;
        Ok(paths)
    }

    pub fn from_dirs(exe_path: PathBuf, base_dir: PathBuf, data_dir: PathBuf) -> Self {
        let legacy_config_path = data_dir.join(LEGACY_CONFIG_FILENAME);
        let db_path = data_dir.join(DB_FILENAME);
        let log_path = data_dir.join(LOG_FILENAME);
        let profile_cache_dir = data_dir.join("cache").join("profiles");
        Self {
            exe_path,
            base_dir,
            data_dir,
            legacy_config_path,
            db_path,
            log_path,
            profile_cache_dir,
        }
    }

    pub fn ensure_dirs(&self) -> Result<()> {
        fs::create_dir_all(&self.data_dir)?;
        fs::create_dir_all(&self.profile_cache_dir)?;
        Ok(())
    }
}

fn resolve_writable_data_dir(exe_dir: &Path) -> PathBuf {
    if let Ok(override_dir) = std::env::var("MIPULSE_DATA_DIR") {
        let trimmed = override_dir.trim();
        if !trimmed.is_empty() {
            return PathBuf::from(trimmed);
        }
    }

    // Prefer portable `<exe_dir>/data` on Windows (or whenever portable dir exists/is writable).
    let portable = exe_dir.join("data");
    if cfg!(windows) || portable.exists() {
        return portable;
    }

    // On macOS / Linux installed in system paths (/Applications, /usr/bin), use user data dir.
    #[cfg(target_os = "macos")]
    if let Ok(home) = std::env::var("HOME") {
        return PathBuf::from(home)
            .join("Library")
            .join("Application Support")
            .join("mipulse");
    }

    #[cfg(target_os = "linux")]
    {
        if let Ok(xdg) = std::env::var("XDG_DATA_HOME")
            && !xdg.trim().is_empty()
        {
            return PathBuf::from(xdg).join("mipulse");
        }
        if let Ok(home) = std::env::var("HOME") {
            return PathBuf::from(home)
                .join(".local")
                .join("share")
                .join("mipulse");
        }
    }

    portable
}

pub fn resolve_path(base_dir: &Path, raw: &str) -> PathBuf {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return PathBuf::new();
    }
    let p = PathBuf::from(trimmed);
    if p.is_absolute() { p } else { base_dir.join(p) }
}

pub fn validate_profile_name(name: &str) -> Result<()> {
    let trimmed = name.trim();
    if trimmed.is_empty() {
        return Err(anyhow!("Profile name cannot be empty"));
    }
    if trimmed != name {
        return Err(anyhow!(
            "Profile name cannot have leading or trailing spaces"
        ));
    }
    if name.chars().any(|c| c == '\r' || c == '\n' || c == '\0') {
        return Err(anyhow!("Profile name contains invalid control characters"));
    }
    Ok(())
}

pub fn atomic_write(path: &Path, data: &[u8]) -> Result<()> {
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent)?;
    }
    let tmp = path.with_extension(format!(
        "{}.tmp",
        path.extension().and_then(|s| s.to_str()).unwrap_or("dat")
    ));
    fs::write(&tmp, data).with_context(|| format!("Write temp file {}", tmp.display()))?;
    if let Err(err) = fs::rename(&tmp, path) {
        // Windows rename fails if destination is locked or exists on older FS; fallback replace.
        let _ = fs::remove_file(path);
        fs::rename(&tmp, path).with_context(|| {
            let _ = fs::remove_file(&tmp);
            format!("Move temp file into {} ({err})", path.display())
        })?;
    }
    Ok(())
}

fn default_active_profile() -> String {
    "default".to_string()
}

fn default_proxy_host() -> String {
    DEFAULT_PROXY_HOST.to_string()
}

fn default_proxy_bypass() -> String {
    DEFAULT_PROXY_BYPASS.to_string()
}

fn default_true() -> bool {
    true
}

fn default_custom_primary_hex() -> String {
    "#34619B".to_string()
}

fn default_custom_radius_px() -> u8 {
    6
}

fn default_retention_days() -> u32 {
    30
}

fn default_poll_interval_ms() -> u64 {
    5_000
}

fn default_flush_interval_ms() -> u64 {
    600_000
}

fn default_profiles() -> BTreeMap<String, ProfileConfig> {
    let mut map = BTreeMap::new();
    map.insert("default".to_string(), ProfileConfig::default());
    map
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn config_json_round_trip() {
        let mut cfg = AppConfig::default();
        cfg.core.path = "mihomo.exe".into();
        cfg.core.active_profile = "work".into();
        cfg.system_proxy.use_custom = true;
        cfg.system_proxy.host = "127.0.0.1".into();
        cfg.system_proxy.port = 7897;
        cfg.system_proxy.bypass = "localhost;127.*".into();
        cfg.ui.language = LanguageSetting::ZhCn;
        cfg.ui.theme = ThemeSetting::Dark;
        cfg.ui.theme_preset = ThemePreset::Custom;
        cfg.ui.custom_primary_hex = "#16A34A".into();
        cfg.ui.radius_preset = RadiusPreset::Custom;
        cfg.ui.custom_radius_px = 10;
        cfg.ui.ui_density = UiDensity::Standard;
        cfg.ui.autostart_to_tray = false;
        cfg.ui.close_to_tray = false;
        cfg.ui.auto_check_updates = false;
        cfg.monitor.retention_days = 60;
        cfg.profiles.insert(
            "work".into(),
            ProfileConfig {
                kind: ProfileKind::Url,
                path: String::new(),
                url: "https://example.com/sub.yaml".into(),
            },
        );

        let json = serde_json::to_string(&cfg).expect("serialize config");
        let mut loaded: AppConfig = serde_json::from_str(&json).expect("deserialize config");
        loaded.normalize();
        assert_eq!(loaded, cfg);
    }

    #[test]
    fn profile_name_validation() {
        assert!(validate_profile_name("default").is_ok());
        assert!(validate_profile_name("").is_err());
        assert!(validate_profile_name(" lead").is_err());
        assert!(validate_profile_name("bad\nname").is_err());
    }
}
