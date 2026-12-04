#![allow(dead_code)]

use crate::collector::CollectorService;
use crate::config::{
    self, AppConfig, AppPaths, DEFAULT_PROXY_BYPASS, DEFAULT_PROXY_HOST, ProfileConfig,
    ProfileKind, SystemProxyConfig,
};
use crate::mihomo::{self, MihomoClient, YamlConnection};
use crate::platform::{
    self, AutostartLevel, AutostartStatus, PlatformAdapter, PlatformCapabilities, SystemProxySpec,
    SystemProxyStatus,
};
use crate::storage::Storage;
use anyhow::{Context, Result, anyhow};
use parking_lot::RwLock;
use sha2::{Digest, Sha256};
use std::collections::HashSet;
use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::time::Duration;

const DEFAULT_MIHOMO_UA: &str = "clash.meta";
const MAX_REMOTE_YAML_BYTES: usize = 16 * 1024 * 1024;

#[derive(Debug, Clone)]
pub struct CoreSnapshot {
    pub running: bool,
    pub pid: u32,
    pub tun_enabled: Option<bool>,
    pub proxy_enabled: bool,
    pub proxy_server: String,
    pub proxy_port: u16,
    pub proxy_targets_core: bool,
    pub mode: String,
    pub version: String,
    pub web_url: Option<String>,
    pub endpoint: String,
    pub active_yaml_path: Option<PathBuf>,
    pub autostart: AutostartStatus,
    pub is_elevated: bool,
    pub notice: String,
    pub last_error: String,
    pub capabilities: PlatformCapabilities,
}

struct PreparedSource {
    yaml_path: PathBuf,
    connection: YamlConnection,
    warning: String,
}

struct CoreState {
    pid: u32,
    owned_pid: u32,
    active_exe: PathBuf,
    active_yaml: Option<PathBuf>,
    connection: Option<YamlConnection>,
    tun_enabled: Option<bool>,
    proxy: SystemProxyStatus,
    autostart: AutostartStatus,
    mode: String,
    version: String,
    notice: String,
    last_error: String,
}

#[derive(Clone)]
pub struct CoreManager {
    paths: AppPaths,
    config: Arc<RwLock<AppConfig>>,
    storage: Storage,
    platform: Arc<Box<dyn PlatformAdapter>>,
    client: MihomoClient,
    collector: CollectorService,
    state: Arc<RwLock<CoreState>>,
    is_elevated: bool,
}

impl CoreManager {
    pub fn new(
        paths: AppPaths,
        config: Arc<RwLock<AppConfig>>,
        storage: Storage,
        platform: Arc<Box<dyn PlatformAdapter>>,
        client: MihomoClient,
        collector: CollectorService,
    ) -> Self {
        let proxy = platform.get_system_proxy().unwrap_or_default();
        let is_elevated = platform.is_elevated();
        let state = CoreState {
            pid: 0,
            owned_pid: 0,
            active_exe: PathBuf::new(),
            active_yaml: None,
            connection: None,
            tun_enabled: None,
            proxy,
            autostart: AutostartStatus::default(),
            mode: String::new(),
            version: String::new(),
            notice: String::new(),
            last_error: String::new(),
        };
        Self {
            paths,
            config,
            storage,
            platform,
            client,
            collector,
            state: Arc::new(RwLock::new(state)),
            is_elevated,
        }
    }

    pub fn capabilities(&self) -> PlatformCapabilities {
        self.platform.capabilities()
    }

    pub fn config(&self) -> AppConfig {
        self.config.read().clone()
    }

    pub fn paths(&self) -> &AppPaths {
        &self.paths
    }

    pub fn snapshot(&self) -> CoreSnapshot {
        let st = self.state.read();
        let cfg = self.config.read();
        let yaml_port = st.connection.as_ref().map(|c| c.proxy_port).unwrap_or(0);
        let (expected_host, effective_port) = if cfg.system_proxy.use_custom {
            let h = if cfg.system_proxy.host.trim().is_empty() {
                DEFAULT_PROXY_HOST
            } else {
                cfg.system_proxy.host.trim()
            };
            let p = if cfg.system_proxy.port > 0 {
                cfg.system_proxy.port
            } else {
                yaml_port
            };
            (h, p)
        } else {
            (DEFAULT_PROXY_HOST, yaml_port)
        };
        let endpoint = st
            .connection
            .as_ref()
            .map(|c| c.endpoint.clone())
            .unwrap_or_default();
        let web_url = st.connection.as_ref().and_then(|c| c.web_url());
        let proxy_targets_core = st.proxy.enabled
            && platform::proxy_server_targets(&st.proxy.server, expected_host, effective_port);

        CoreSnapshot {
            running: st.pid != 0,
            pid: st.pid,
            tun_enabled: st.tun_enabled,
            proxy_enabled: st.proxy.enabled,
            proxy_server: st.proxy.server.clone(),
            proxy_port: yaml_port,
            proxy_targets_core,
            mode: st.mode.clone(),
            version: st.version.clone(),
            web_url,
            endpoint,
            active_yaml_path: st.active_yaml.clone(),
            autostart: st.autostart.clone(),
            is_elevated: self.is_elevated,
            notice: st.notice.clone(),
            last_error: st.last_error.clone(),
            capabilities: self.platform.capabilities(),
        }
    }

    pub async fn boot(&self) {
        self.refresh_proxy_state();
        self.refresh_autostart_state_async().await;
        let core = self.clone();
        if let Err(err) = tokio::task::spawn_blocking(move || core.sync_autostart_launch_arg())
            .await
            .unwrap_or_else(|e| Err(anyhow!("join autostart sync: {e}")))
        {
            tracing::warn!("upgrade legacy autostart entry: {err:#}");
        }
        let cfg = self.config();
        if !cfg.has_managed_core_configured() {
            return;
        }
        let exe = config::resolve_path(&self.paths.base_dir, &cfg.core.path);
        let existing = self.platform.find_process_by_path(&exe).ok().flatten();
        if (cfg.core.auto_start_core || existing.is_some())
            && let Err(err) = self.start_core().await
        {
            tracing::warn!("boot managed core: {err}");
            self.state.write().last_error = err.to_string();
        }
    }

    pub fn refresh_proxy_state(&self) {
        let proxy = self.platform.get_system_proxy().unwrap_or_default();
        self.state.write().proxy = proxy;
    }

    pub async fn refresh_autostart_state_async(&self) {
        let platform = self.platform.clone();
        let exe = self.paths.exe_path.clone();
        let autostart =
            tokio::task::spawn_blocking(move || platform.get_autostart(&exe).unwrap_or_default())
                .await
                .unwrap_or_default();
        self.state.write().autostart = autostart;
    }

    pub async fn refresh_live_status(&self) {
        self.refresh_proxy_state();
        let cfg = self.config();
        let exe = config::resolve_path(&self.paths.base_dir, &cfg.core.path);

        let (pid, conn) = {
            let mut st = self.state.write();
            if st.pid != 0 && !self.platform.is_process_alive(st.pid, &st.active_exe) {
                st.pid = 0;
                st.owned_pid = 0;
                st.tun_enabled = None;
            }
            if st.pid == 0
                && !cfg.core.path.trim().is_empty()
                && let Ok(Some(found)) = self.platform.find_process_by_path(&exe)
            {
                st.pid = found;
                st.owned_pid = 0;
                st.active_exe = exe.clone();
            }
            (st.pid, st.connection.clone())
        };

        if pid == 0 {
            return;
        }

        let conn = match conn {
            Some(c) => c,
            None => match self.prepare_source(&cfg, true).await {
                Ok(src) => {
                    self.apply_prepared_source(&src);
                    src.connection
                }
                Err(_) => return,
            },
        };

        if conn.endpoint.is_empty() {
            return;
        }
        let ctrl = conn.controller_settings();
        if let Ok(kc) = self.client.get_configs(&ctrl).await {
            let mut st = self.state.write();
            st.tun_enabled = Some(kc.tun.enable);
            st.mode = kc.mode;
            if kc.mixed_port > 0
                && let Some(c) = st.connection.as_mut()
            {
                c.proxy_port = kc.mixed_port;
            }
        }
        if let Ok(ver) = self.client.get_version(&ctrl).await {
            self.state.write().version = ver.version;
        }
    }

    fn locale(&self) -> crate::i18n::Locale {
        crate::i18n::Locale::resolve(self.config().ui.language)
    }

    pub async fn start_core(&self) -> Result<()> {
        let loc = self.locale().code();
        let cfg = self.config();
        if cfg.core.path.trim().is_empty() {
            return Err(anyhow!(
                "{}",
                rust_i18n::t!("error.core_path_empty", locale = loc)
            ));
        }
        cfg.validate_core(&self.paths.base_dir)?;
        let exe = config::resolve_path(&self.paths.base_dir, &cfg.core.path);
        let existing_pid = self.platform.find_process_by_path(&exe)?;
        let src = self.prepare_source(&cfg, existing_pid.is_some()).await?;
        self.apply_prepared_source(&src);

        let (pid, owned) = if let Some(p) = existing_pid {
            (p, 0)
        } else {
            let work_dir = exe
                .parent()
                .map(Path::to_path_buf)
                .unwrap_or_else(|| self.paths.base_dir.clone());
            let spawned = self
                .platform
                .start_core_hidden(&exe, &src.yaml_path, &work_dir)?;
            (spawned, spawned)
        };

        {
            let mut st = self.state.write();
            st.pid = pid;
            st.owned_pid = owned;
            st.active_exe = exe.clone();
            st.notice = src.warning.clone();
            st.last_error.clear();
        }

        if !src.connection.endpoint.is_empty() {
            // Wait up to 15s for controller API readiness
            let ctrl = src.connection.controller_settings();
            let deadline = tokio::time::Instant::now() + Duration::from_secs(15);
            while tokio::time::Instant::now() < deadline {
                if !self.platform.is_process_alive(pid, &exe) {
                    self.state.write().pid = 0;
                    return Err(anyhow!(
                        "{}",
                        rust_i18n::t!("error.core_exited", locale = loc)
                    ));
                }
                if let Ok(kc) = self.client.get_configs(&ctrl).await {
                    let ver = self.client.get_version(&ctrl).await.ok();
                    let mut st = self.state.write();
                    st.tun_enabled = Some(kc.tun.enable);
                    st.mode = kc.mode;
                    if let Some(v) = ver {
                        st.version = v.version;
                    }
                    if owned != 0
                        && src.connection.tun_enabled
                        && !self.is_elevated
                        && !kc.tun.enable
                    {
                        let locale = self.locale();
                        let hint = crate::i18n::tun_privilege_hint(
                            locale,
                            self.platform.capabilities().platform,
                        );
                        st.notice = hint;
                    }
                    break;
                }
                tokio::time::sleep(Duration::from_millis(400)).await;
            }
            // Auto-sync managed backend into traffic collector!
            let _ = self.collector.sync_managed_backend(
                "Local Mihomo",
                &src.connection.endpoint,
                &src.connection.secret,
            );
        }

        Ok(())
    }

    pub async fn stop_core(&self, disable_proxy_if_targeted: bool) -> Result<()> {
        let snap = self.snapshot();
        if disable_proxy_if_targeted && snap.proxy_targets_core {
            let _ = self.platform.set_system_proxy(false, None);
        }

        let cfg = self.config();
        let (pid, exe) = {
            let st = self.state.read();
            let exe = if !st.active_exe.as_os_str().is_empty() {
                st.active_exe.clone()
            } else {
                config::resolve_path(&self.paths.base_dir, &cfg.core.path)
            };
            let pid = if st.pid != 0 {
                st.pid
            } else {
                self.platform.find_process_by_path(&exe)?.unwrap_or(0)
            };
            (pid, exe)
        };

        if pid != 0 {
            self.platform.stop_process(pid, &exe)?;
        }

        {
            let mut st = self.state.write();
            st.pid = 0;
            st.owned_pid = 0;
            st.tun_enabled = None;
            st.notice.clear();
            st.last_error.clear();
        }
        self.refresh_proxy_state();
        Ok(())
    }

    pub async fn restart_core(&self) -> Result<()> {
        let cfg = self.config();
        cfg.validate_core(&self.paths.base_dir)?;
        // Download remote YAML first before stopping running core
        let src = self.prepare_source(&cfg, false).await?;
        self.stop_core(false).await?;
        self.apply_prepared_source(&src);
        self.start_core().await
    }

    pub async fn resolve_system_proxy_spec(&self) -> Result<SystemProxySpec> {
        let cfg = self.config();
        let sp = &cfg.system_proxy;
        if !sp.use_custom {
            let port = self.resolve_proxy_port().await?;
            return Ok(SystemProxySpec {
                host: DEFAULT_PROXY_HOST.to_string(),
                port,
                bypass: platform::parse_proxy_bypass(DEFAULT_PROXY_BYPASS),
            });
        }
        let host = if sp.host.trim().is_empty() {
            DEFAULT_PROXY_HOST.to_string()
        } else {
            sp.host.trim().to_string()
        };
        let port = if sp.port > 0 {
            sp.port
        } else {
            self.resolve_proxy_port().await?
        };
        Ok(SystemProxySpec {
            host,
            port,
            bypass: platform::parse_proxy_bypass(&sp.bypass),
        })
    }

    pub async fn apply_system_proxy_config(&self, sp: SystemProxyConfig) -> Result<()> {
        let mut next = self.config();
        next.system_proxy = sp;
        self.save_config(next)?;
        if self.platform.get_system_proxy()?.enabled {
            let spec = self.resolve_system_proxy_spec().await?;
            self.platform.set_system_proxy(true, Some(&spec))?;
            self.refresh_proxy_state();
        }
        Ok(())
    }

    pub async fn toggle_system_proxy(&self) -> Result<()> {
        let cur = self.platform.get_system_proxy()?;
        if cur.enabled {
            self.platform.set_system_proxy(false, None)?;
        } else {
            let spec = self.resolve_system_proxy_spec().await?;
            self.platform.set_system_proxy(true, Some(&spec))?;
        }
        self.refresh_proxy_state();
        Ok(())
    }

    pub async fn toggle_tun(&self) -> Result<()> {
        let locale = self.locale();
        let loc = locale.code();
        let (running, ctrl, cur_tun) = {
            let st = self.state.read();
            let ctrl = st
                .connection
                .as_ref()
                .map(|c| c.controller_settings())
                .filter(|c| !c.url.is_empty());
            (st.pid != 0, ctrl, st.tun_enabled)
        };
        if !running {
            return Err(anyhow!(
                "{}",
                rust_i18n::t!("error.start_core_before_tun", locale = loc)
            ));
        }
        let ctrl = ctrl.ok_or_else(|| {
            anyhow!(
                "{}",
                rust_i18n::t!("error.no_controller_yaml", locale = loc)
            )
        })?;
        let target = !cur_tun.unwrap_or(false);
        self.client.patch_tun(&ctrl, target).await?;
        tokio::time::sleep(Duration::from_millis(500)).await;
        if let Ok(kc) = self.client.get_configs(&ctrl).await {
            self.state.write().tun_enabled = Some(kc.tun.enable);
            if target && !kc.tun.enable {
                let hint =
                    crate::i18n::tun_privilege_hint(locale, self.platform.capabilities().platform);
                return Err(anyhow!("{hint}"));
            }
        }
        Ok(())
    }

    pub fn set_autostart(&self, mut status: AutostartStatus) -> Result<()> {
        status.has_launch_arg = status.level != AutostartLevel::Off;
        self.platform
            .set_autostart(&self.paths.exe_path, status.clone())?;
        self.state.write().autostart = status;
        Ok(())
    }

    pub fn sync_autostart_launch_arg(&self) -> Result<bool> {
        let autostart = self.state.read().autostart.clone();
        if autostart.level == AutostartLevel::Off {
            return Ok(false);
        }
        if autostart.has_launch_arg {
            return Ok(true);
        }
        self.set_autostart(autostart)?;
        Ok(true)
    }

    pub fn relaunch_elevated(&self) -> Result<()> {
        self.platform.relaunch_elevated(&self.paths.exe_path)
    }

    pub fn save_config(&self, mut next: AppConfig) -> Result<()> {
        next.normalize();
        self.storage.save_app_config(&next)?;
        prune_remote_profile_cache(&self.paths.profile_cache_dir, &next);
        self.collector.update_monitor_config(next.monitor.clone());
        *self.config.write() = next;
        Ok(())
    }

    pub async fn switch_profile(&self, name: &str) -> Result<()> {
        let loc = self.locale().code();
        let mut cfg = self.config();
        if !cfg.profiles.contains_key(name) {
            return Err(anyhow!(
                "{}",
                rust_i18n::t!("error.profile_not_found", locale = loc, name = name)
            ));
        }
        cfg.core.active_profile = name.to_string();
        self.save_config(cfg)?;
        if self.snapshot().running {
            self.restart_core().await?;
        }
        Ok(())
    }

    pub async fn resolve_proxy_port(&self) -> Result<u16> {
        let loc = self.locale().code();
        if let Some(p) = self
            .state
            .read()
            .connection
            .as_ref()
            .map(|c| c.proxy_port)
            .filter(|&p| p > 0)
        {
            return Ok(p);
        }
        let cfg = self.config();
        let src = self.prepare_source(&cfg, true).await?;
        if src.connection.proxy_port == 0 {
            return Err(anyhow!(
                "{}",
                rust_i18n::t!("error.no_proxy_port_yaml", locale = loc)
            ));
        }
        Ok(src.connection.proxy_port)
    }

    pub fn active_yaml_path(&self) -> Option<PathBuf> {
        if let Some(p) = self.state.read().active_yaml.clone()
            && p.exists()
        {
            return Some(p);
        }
        let cfg = self.config();
        let profile = cfg.active_profile()?;
        match profile.kind {
            ProfileKind::Local => {
                let p = profile.resolve_local_path(&self.paths.base_dir);
                if p.exists() { Some(p) } else { None }
            }
            ProfileKind::Url => {
                let p = self
                    .paths
                    .profile_cache_dir
                    .join(remote_cache_filename(&profile.url));
                if p.exists() { Some(p) } else { None }
            }
        }
    }

    pub fn copy_proxy_env_to_clipboard(&self, shell: &str) -> Result<String> {
        let cfg = self.config();
        let yaml_port = self
            .state
            .read()
            .connection
            .as_ref()
            .map(|c| c.proxy_port)
            .filter(|&p| p > 0)
            .unwrap_or(7890);
        let (host, port) = if cfg.system_proxy.use_custom {
            let h = if cfg.system_proxy.host.trim().is_empty() {
                DEFAULT_PROXY_HOST.to_string()
            } else {
                cfg.system_proxy.host.trim().to_string()
            };
            let p = if cfg.system_proxy.port > 0 {
                cfg.system_proxy.port
            } else {
                yaml_port
            };
            (h, p)
        } else {
            (DEFAULT_PROXY_HOST.to_string(), yaml_port)
        };
        let snippet = platform::proxy_env_snippet(shell, &host, port);
        let mut cb = arboard::Clipboard::new().context("Open system clipboard")?;
        cb.set_text(snippet.clone())
            .context("Write clipboard text")?;
        Ok(snippet)
    }

    fn apply_prepared_source(&self, src: &PreparedSource) {
        let mut st = self.state.write();
        st.active_yaml = Some(src.yaml_path.clone());
        st.connection = Some(src.connection.clone());
    }

    async fn prepare_source(&self, cfg: &AppConfig, cached_only: bool) -> Result<PreparedSource> {
        let loc = self.locale().code();
        let profile = cfg
            .active_profile()
            .ok_or_else(|| anyhow!("{}", rust_i18n::t!("error.no_active_profile", locale = loc)))?;
        match profile.kind {
            ProfileKind::Local => {
                if profile.path.trim().is_empty() {
                    return Err(anyhow!(
                        "{}",
                        rust_i18n::t!("error.profile_yaml_empty", locale = loc)
                    ));
                }
                let path = profile.resolve_local_path(&self.paths.base_dir);
                let data = std::fs::read(&path).map_err(|_| {
                    let path_disp = path.display().to_string();
                    anyhow!(
                        "{}",
                        rust_i18n::t!("error.read_local_yaml", locale = loc, path = path_disp)
                    )
                })?;
                let conn = mihomo::read_yaml_connection(&data)?;
                Ok(PreparedSource {
                    yaml_path: path,
                    connection: conn,
                    warning: String::new(),
                })
            }
            ProfileKind::Url => {
                if profile.url.trim().is_empty() {
                    return Err(anyhow!(
                        "{}",
                        rust_i18n::t!("error.profile_yaml_empty", locale = loc)
                    ));
                }
                self.prepare_remote_source(profile, cached_only).await
            }
        }
    }

    async fn prepare_remote_source(
        &self,
        profile: &ProfileConfig,
        cached_only: bool,
    ) -> Result<PreparedSource> {
        let loc = self.locale().code();
        let cache_path = self
            .paths
            .profile_cache_dir
            .join(remote_cache_filename(&profile.url));
        let mut warning = String::new();
        let mut fresh_data: Option<Vec<u8>> = None;

        if !cached_only {
            let ua = std::fs::read(&cache_path)
                .ok()
                .and_then(|b| mihomo::read_yaml_connection(&b).ok())
                .map(|c| c.global_ua)
                .filter(|u| !u.is_empty())
                .unwrap_or_else(|| DEFAULT_MIHOMO_UA.to_string());

            match download_remote_yaml(&profile.url, &ua).await {
                Ok(bytes) => {
                    if let Err(parse_err) = mihomo::read_yaml_connection(&bytes) {
                        warning =
                            format!("Remote YAML invalid ({parse_err}); falling back to cache");
                    } else if let Err(write_err) = config::atomic_write(&cache_path, &bytes) {
                        warning = format!("Write cache failed ({write_err}); using cached copy");
                    } else {
                        fresh_data = Some(bytes);
                    }
                }
                Err(err) => {
                    warning = format!("Remote profile download failed ({err}); using cached copy");
                }
            }
        }

        let data = match fresh_data {
            Some(b) => b,
            None => std::fs::read(&cache_path).map_err(|_| {
                let err_msg = rust_i18n::t!("error.remote_not_cached", locale = loc);
                if warning.is_empty() {
                    anyhow!("{err_msg}")
                } else {
                    anyhow!("{warning} ({err_msg})")
                }
            })?,
        };

        let conn = mihomo::read_yaml_connection(&data)?;
        Ok(PreparedSource {
            yaml_path: cache_path,
            connection: conn,
            warning,
        })
    }
}

fn remote_cache_filename(url: &str) -> String {
    let digest = Sha256::digest(url.trim().as_bytes());
    format!("{}.yaml", hex::encode(&digest[..16]))
}

fn prune_remote_profile_cache(cache_dir: &Path, cfg: &AppConfig) {
    let keep: HashSet<String> = cfg
        .profiles
        .values()
        .filter(|p| p.kind == ProfileKind::Url && !p.url.trim().is_empty())
        .map(|p| remote_cache_filename(&p.url))
        .collect();
    let Ok(entries) = std::fs::read_dir(cache_dir) else {
        return;
    };
    for entry in entries.flatten() {
        let name = entry.file_name().to_string_lossy().to_string();
        if name.ends_with(".yaml") && name.len() == 37 && !keep.contains(&name) {
            let _ = std::fs::remove_file(entry.path());
        }
    }
}

async fn download_remote_yaml(url: &str, user_agent: &str) -> Result<Vec<u8>> {
    let client = reqwest::Client::builder()
        .no_proxy()
        .timeout(Duration::from_secs(20))
        .build()?;
    let resp = client
        .get(url.trim())
        .header(reqwest::header::USER_AGENT, user_agent)
        .send()
        .await?
        .error_for_status()?;
    let bytes = resp.bytes().await?;
    if bytes.len() > MAX_REMOTE_YAML_BYTES {
        return Err(anyhow!("Remote YAML exceeds 16 MiB safety limit"));
    }
    Ok(bytes.to_vec())
}
