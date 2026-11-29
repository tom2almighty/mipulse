use crate::collector::CollectorService;
use crate::config::{AppConfig, AppPaths};
use crate::core_manager::CoreManager;
use crate::i18n::Locale;
use crate::icons::IconCache;
use crate::mihomo::MihomoClient;
use crate::platform;
use crate::storage::Storage;
use crate::updater::UpdateManager;
use anyhow::Result;
use parking_lot::RwLock;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

#[derive(Debug, Clone)]
pub struct ToastMessage {
    pub text: String,
    pub is_error: bool,
}

#[derive(Clone)]
#[allow(dead_code)]
pub struct AppState {
    pub paths: AppPaths,
    pub config: Arc<RwLock<AppConfig>>,
    pub storage: Storage,
    pub client: MihomoClient,
    pub collector: CollectorService,
    pub core: CoreManager,
    pub updater: UpdateManager,
    pub icons: IconCache,
    pub runtime: tokio::runtime::Handle,
    pub notifications: Arc<RwLock<Vec<ToastMessage>>>,
    tray_available: Arc<AtomicBool>,
}

impl AppState {
    pub fn bootstrap(runtime: tokio::runtime::Handle) -> Result<Self> {
        let paths = AppPaths::resolve()?;
        let storage = Storage::open(&paths.db_path)?;

        let cfg = match storage.load_app_config()? {
            Some(saved) => saved,
            None => {
                // One-time migration from legacy mipulse.toml into SQLite, then remove legacy file.
                let migrated = match AppConfig::load_legacy_toml(&paths.legacy_config_path) {
                    Ok(Some(legacy)) => {
                        tracing::info!(
                            "Migrating legacy settings from {} into SQLite",
                            paths.legacy_config_path.display()
                        );
                        Some(legacy)
                    }
                    Ok(None) => None,
                    Err(err) => {
                        tracing::warn!("Failed to parse legacy mipulse.toml: {err:#}");
                        None
                    }
                };
                let initial = migrated.unwrap_or_default();
                storage.save_app_config(&initial)?;
                if paths.legacy_config_path.exists() {
                    let _ = std::fs::remove_file(&paths.legacy_config_path);
                }
                initial
            }
        };
        let config = Arc::new(RwLock::new(cfg.clone()));

        let client = MihomoClient::new();
        let platform = Arc::new(platform::current_platform());
        let collector = CollectorService::new(
            storage.clone(),
            client.clone(),
            cfg.monitor.clone(),
            runtime.clone(),
        )?;
        let core = CoreManager::new(
            paths.clone(),
            config.clone(),
            storage.clone(),
            platform,
            client.clone(),
            collector.clone(),
        );
        let updater = UpdateManager::new(paths.exe_path.clone(), core.clone());
        let icons = IconCache::new();

        Ok(Self {
            paths,
            config,
            storage,
            client,
            collector,
            core,
            updater,
            icons,
            runtime,
            notifications: Arc::new(RwLock::new(Vec::new())),
            tray_available: Arc::new(AtomicBool::new(false)),
        })
    }

    pub fn set_tray_available(&self, available: bool) {
        self.tray_available.store(available, Ordering::Relaxed);
    }

    pub fn is_tray_available(&self) -> bool {
        self.tray_available.load(Ordering::Relaxed)
    }

    pub fn locale(&self) -> Locale {
        Locale::resolve(self.config.read().ui.language)
    }

    pub fn notify_ok(&self, msg: impl Into<String>) {
        self.notifications.write().push(ToastMessage {
            text: msg.into(),
            is_error: false,
        });
    }

    pub fn notify_err(&self, msg: impl Into<String>) {
        self.notifications.write().push(ToastMessage {
            text: msg.into(),
            is_error: true,
        });
    }

    /// Drains all queued notifications so the UI view can push them into GPUI Kit's
    /// native stackable `Notification` layer via `window.push_notification(...)`.
    pub fn drain_notifications(&self) -> Vec<ToastMessage> {
        let mut guard = self.notifications.write();
        std::mem::take(&mut *guard)
    }
}
