#![allow(dead_code)]

use crate::config::MonitorConfig;
use crate::mihomo::{
    self, ConnectionsSnapshot, ControllerSettings, FakeIpDetector, MihomoClient, RawConnection,
};
use crate::storage::{BackendRecord, Storage, TrafficBucketEntry};
use anyhow::Result;
use parking_lot::RwLock;
use std::collections::{HashMap, HashSet, VecDeque};
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::time::{Duration, Instant};
use tokio::sync::watch;

#[derive(Debug, Clone, Default)]
pub struct BackendLiveStatus {
    pub backend_id: i64,
    pub backend_name: String,
    pub is_managed: bool,
    pub connected: bool,
    pub transport: String,
    pub mihomo_version: String,
    pub mihomo_mode: String,
    pub dns_enhanced_mode: String,
    pub fake_ip_range: String,
    pub tun_enabled: bool,
    pub upload_speed: i64,
    pub download_speed: i64,
    pub upload_total: i64,
    pub download_total: i64,
    pub memory: i64,
    pub active_connections: usize,
    pub active_fake_ip_connections: usize,
    pub unresolved_fake_ip_connections: usize,
    pub last_updated_ms: i64,
    pub last_error: String,
}

#[derive(Debug, Clone)]
pub struct LiveConnection {
    pub backend_id: i64,
    pub backend_name: String,
    pub id: String,
    pub source_ip: String,
    pub host: String,
    pub sniff_host: String,
    pub destination_ip: String,
    pub destination_port: String,
    pub process: String,
    pub process_path: String,
    pub outbound: String,
    pub chains: Vec<String>,
    pub rule_group: String,
    pub dns_mode: String,
    pub network: String,
    pub inbound_type: String,
    pub start: String,
    pub upload: i64,
    pub download: i64,
    pub upload_speed: i64,
    pub download_speed: i64,
}

#[derive(Debug, Clone, PartialEq, Eq, Hash)]
struct BucketKey {
    backend_id: i64,
    bucket_start: i64,
    source_ip: String,
    host: String,
    destination_ip: String,
    process: String,
    outbound: String,
    chains_json: String,
    rule_group: String,
    dns_mode: String,
    network: String,
}

const SPEED_HISTORY_LEN: usize = 60;

struct BackendRuntime {
    backend: BackendRecord,
    status: BackendLiveStatus,
    detector: FakeIpDetector,
    last_connections: HashMap<String, RawConnection>,
    last_upload_total: i64,
    last_download_total: i64,
    last_snapshot_at: Option<Instant>,
    live_connections: Vec<LiveConnection>,
    speed_history: VecDeque<(i64, i64, i64)>,
    stop_tx: Option<watch::Sender<bool>>,
}

struct CollectorInner {
    runtimes: HashMap<i64, BackendRuntime>,
    buffer: HashMap<BucketKey, TrafficBucketEntry>,
    monitor_cfg: MonitorConfig,
    last_summary_at: Instant,
    last_cleanup_at: Instant,
    last_checkpoint_at: Instant,
}

#[derive(Clone)]
pub struct CollectorService {
    storage: Storage,
    client: MihomoClient,
    runtime_handle: tokio::runtime::Handle,
    inner: Arc<RwLock<CollectorInner>>,
    ui_active: Arc<AtomicBool>,
    data_version: Arc<AtomicU64>,
    live_version: Arc<AtomicU64>,
}

impl CollectorService {
    pub fn new(
        storage: Storage,
        client: MihomoClient,
        monitor_cfg: MonitorConfig,
        runtime_handle: tokio::runtime::Handle,
    ) -> Result<Self> {
        let now = Instant::now();
        let inner = CollectorInner {
            runtimes: HashMap::new(),
            buffer: HashMap::new(),
            monitor_cfg,
            last_summary_at: now - Duration::from_secs(600),
            last_cleanup_at: now,
            last_checkpoint_at: now,
        };
        let svc = Self {
            storage,
            client,
            runtime_handle,
            inner: Arc::new(RwLock::new(inner)),
            ui_active: Arc::new(AtomicBool::new(false)),
            data_version: Arc::new(AtomicU64::new(1)),
            live_version: Arc::new(AtomicU64::new(1)),
        };
        svc.reload_backends()?;
        svc.start_maintenance_loop();
        Ok(svc)
    }

    pub fn data_version(&self) -> u64 {
        self.data_version.load(Ordering::Relaxed)
    }

    pub fn bump_data_version(&self) {
        self.data_version.fetch_add(1, Ordering::Relaxed);
    }

    pub fn live_version(&self) -> u64 {
        self.live_version.load(Ordering::Relaxed)
    }

    pub fn bump_live_version(&self) {
        self.live_version.fetch_add(1, Ordering::Relaxed);
    }

    /// Toggles whether the UI window is open. When headless in tray, skips building
    /// per-connection UI snapshots to reduce background RAM usage while continuing
    /// to record all traffic deltas into SQLite.
    pub fn set_ui_active(&self, active: bool) {
        self.ui_active.store(active, Ordering::Relaxed);
        if !active {
            self.clear_live_connections();
        }
    }

    pub fn clear_live_connections(&self) {
        let mut guard = self.inner.write();
        for rt in guard.runtimes.values_mut() {
            rt.live_connections.clear();
            rt.live_connections.shrink_to_fit();
        }
        self.bump_live_version();
    }

    pub fn storage(&self) -> &Storage {
        &self.storage
    }

    pub fn client(&self) -> &MihomoClient {
        &self.client
    }

    pub fn update_monitor_config(&self, cfg: MonitorConfig) {
        self.inner.write().monitor_cfg = cfg;
    }

    pub fn reload_backends(&self) -> Result<()> {
        let records = self.storage.list_backends()?;
        let mut guard = self.inner.write();

        // Stop removed or changed backends
        let new_map: HashMap<i64, BackendRecord> =
            records.iter().cloned().map(|b| (b.id, b)).collect();
        let existing_ids: Vec<i64> = guard.runtimes.keys().copied().collect();
        for id in existing_ids {
            let needs_stop = match new_map.get(&id) {
                None => true,
                Some(nb) => {
                    let old = &guard.runtimes[&id].backend;
                    old.url != nb.url || old.secret != nb.secret || old.enabled != nb.enabled
                }
            };
            if needs_stop
                && let Some(mut rt) = guard.runtimes.remove(&id)
                && let Some(tx) = rt.stop_tx.take()
            {
                let _ = tx.send(true);
            }
        }

        // Start new/reconfigured enabled backends
        for b in records {
            if let Some(rt) = guard.runtimes.get_mut(&b.id) {
                rt.backend = b.clone();
                rt.status.backend_name = b.name.clone();
                rt.status.is_managed = b.is_managed;
                continue;
            }
            let (stop_tx, stop_rx) = watch::channel(false);
            let status = BackendLiveStatus {
                backend_id: b.id,
                backend_name: b.name.clone(),
                is_managed: b.is_managed,
                transport: "disconnected".into(),
                ..Default::default()
            };
            let enabled = b.enabled && !b.url.trim().is_empty();
            let rt = BackendRuntime {
                backend: b.clone(),
                status,
                detector: FakeIpDetector::default(),
                last_connections: HashMap::new(),
                last_upload_total: 0,
                last_download_total: 0,
                last_snapshot_at: None,
                live_connections: Vec::new(),
                speed_history: VecDeque::with_capacity(SPEED_HISTORY_LEN),
                stop_tx: if enabled { Some(stop_tx) } else { None },
            };
            guard.runtimes.insert(b.id, rt);
            if enabled {
                let svc = self.clone();
                let backend = b.clone();
                self.runtime_handle.spawn(async move {
                    svc.run_backend_loop(backend, stop_rx).await;
                });
            }
        }
        self.bump_data_version();
        self.bump_live_version();
        Ok(())
    }

    pub fn sync_managed_backend(
        &self,
        name: &str,
        url: &str,
        secret: &str,
    ) -> Result<BackendRecord> {
        let rec = self.storage.upsert_managed_backend(name, url, secret)?;
        self.reload_backends()?;
        Ok(rec)
    }

    pub fn preferred_controller(
        &self,
        selected_backend_id: Option<i64>,
    ) -> Option<(BackendRecord, ControllerSettings)> {
        let guard = self.inner.read();
        if let Some(bid) = selected_backend_id
            && let Some(rt) = guard.runtimes.get(&bid)
            && !rt.backend.url.trim().is_empty()
        {
            return Some((
                rt.backend.clone(),
                ControllerSettings {
                    url: rt.backend.url.clone(),
                    secret: rt.backend.secret.clone(),
                },
            ));
        }
        // Prefer managed backend, then first connected backend, then first with URL
        let mut list: Vec<&BackendRuntime> = guard.runtimes.values().collect();
        list.sort_by_key(|rt| (!rt.backend.is_managed, !rt.status.connected, rt.backend.id));
        for rt in list {
            if !rt.backend.url.trim().is_empty() {
                return Some((
                    rt.backend.clone(),
                    ControllerSettings {
                        url: rt.backend.url.clone(),
                        secret: rt.backend.secret.clone(),
                    },
                ));
            }
        }
        None
    }

    pub fn all_statuses(&self) -> Vec<BackendLiveStatus> {
        let guard = self.inner.read();
        let mut out: Vec<BackendLiveStatus> = guard
            .runtimes
            .values()
            .map(|rt| rt.status.clone())
            .collect();
        out.sort_by_key(|s| (!s.is_managed, s.backend_id));
        out
    }

    pub fn aggregated_status(&self, backend_id: Option<i64>) -> BackendLiveStatus {
        let guard = self.inner.read();
        if let Some(bid) = backend_id
            && bid > 0
        {
            return guard
                .runtimes
                .get(&bid)
                .map(|rt| rt.status.clone())
                .unwrap_or_default();
        }
        let mut agg = BackendLiveStatus {
            backend_name: "All Backends".into(),
            transport: "disconnected".into(),
            ..Default::default()
        };
        let mut any_ws = false;
        let mut any_http = false;
        for rt in guard.runtimes.values() {
            if rt.status.connected {
                agg.connected = true;
                if rt.status.transport == "ws" {
                    any_ws = true;
                } else if rt.status.transport == "http" {
                    any_http = true;
                }
            }
            if agg.mihomo_version.is_empty() && !rt.status.mihomo_version.is_empty() {
                agg.mihomo_version = rt.status.mihomo_version.clone();
            }
            if agg.mihomo_mode.is_empty() && !rt.status.mihomo_mode.is_empty() {
                agg.mihomo_mode = rt.status.mihomo_mode.clone();
            }
            agg.tun_enabled |= rt.status.tun_enabled;
            agg.upload_speed += rt.status.upload_speed;
            agg.download_speed += rt.status.download_speed;
            agg.upload_total += rt.status.upload_total;
            agg.download_total += rt.status.download_total;
            agg.memory += rt.status.memory;
            agg.active_connections += rt.status.active_connections;
            agg.active_fake_ip_connections += rt.status.active_fake_ip_connections;
            agg.unresolved_fake_ip_connections += rt.status.unresolved_fake_ip_connections;
            if rt.status.last_updated_ms > agg.last_updated_ms {
                agg.last_updated_ms = rt.status.last_updated_ms;
            }
        }
        if any_ws {
            agg.transport = "ws".into();
        } else if any_http {
            agg.transport = "http".into();
        }
        agg
    }

    pub fn live_connections(&self, backend_id: Option<i64>) -> Vec<LiveConnection> {
        let guard = self.inner.read();
        let mut out = Vec::new();
        for rt in guard.runtimes.values() {
            if let Some(bid) = backend_id
                && bid > 0
                && rt.backend.id != bid
            {
                continue;
            }
            out.extend(rt.live_connections.iter().cloned());
        }
        out.sort_by(|a, b| {
            (b.upload + b.download)
                .cmp(&(a.upload + a.download))
                .then_with(|| a.host.cmp(&b.host))
        });
        out
    }

    pub fn speed_history(&self, backend_id: Option<i64>) -> Vec<(i64, i64, i64)> {
        let guard = self.inner.read();
        if let Some(bid) = backend_id
            && bid > 0
        {
            return guard
                .runtimes
                .get(&bid)
                .map(|rt| rt.speed_history.iter().copied().collect())
                .unwrap_or_default();
        }
        let mut by_sec: HashMap<i64, (i64, i64)> = HashMap::new();
        for rt in guard.runtimes.values() {
            for &(ts_ms, down, up) in &rt.speed_history {
                let sec = ts_ms / 1000;
                let entry = by_sec.entry(sec).or_insert((0, 0));
                entry.0 += down;
                entry.1 += up;
            }
        }
        let mut pts: Vec<(i64, i64, i64)> = by_sec
            .into_iter()
            .map(|(sec, (down, up))| (sec * 1000, down, up))
            .collect();
        pts.sort_by_key(|p| p.0);
        if pts.len() > SPEED_HISTORY_LEN {
            pts.drain(..pts.len() - SPEED_HISTORY_LEN);
        }
        pts
    }

    pub fn snapshot_buffer(&self) -> Vec<TrafficBucketEntry> {
        self.inner.read().buffer.values().cloned().collect()
    }

    pub fn clear_buffer(&self, backend_id: Option<i64>) {
        let mut guard = self.inner.write();
        match backend_id {
            Some(bid) => guard.buffer.retain(|k, _| k.backend_id != bid),
            None => guard.buffer.clear(),
        }
        self.bump_data_version();
    }

    pub fn clear_buffer_range(
        &self,
        backend_id: Option<i64>,
        start_ms: Option<i64>,
        end_ms: Option<i64>,
    ) {
        let mut guard = self.inner.write();
        guard.buffer.retain(|k, e| {
            let backend_match = backend_id.is_none_or(|bid| k.backend_id == bid);
            let start_match = start_ms.is_none_or(|s| e.bucket_end >= s);
            let end_match = end_ms.is_none_or(|end| e.bucket_start <= end);
            !(backend_match && start_match && end_match)
        });
        self.bump_data_version();
    }

    pub fn flush_completed_buckets(&self) -> Result<()> {
        let flush_ms = self.inner.read().monitor_cfg.flush_interval_ms as i64;
        let now_ms = chrono::Utc::now().timestamp_millis();
        let cutoff = (now_ms / flush_ms) * flush_ms;
        self.flush_matching(|e| e.bucket_end <= cutoff)
    }

    pub fn flush_all_buckets(&self) -> Result<()> {
        self.flush_matching(|_| true)
    }

    fn flush_matching<F>(&self, pred: F) -> Result<()>
    where
        F: Fn(&TrafficBucketEntry) -> bool,
    {
        let (keys, entries): (Vec<BucketKey>, Vec<TrafficBucketEntry>) = {
            let guard = self.inner.read();
            let mut k = Vec::new();
            let mut v = Vec::new();
            for (bk, entry) in &guard.buffer {
                if pred(entry) {
                    k.push(bk.clone());
                    v.push(entry.clone());
                }
            }
            (k, v)
        };
        if entries.is_empty() {
            return Ok(());
        }
        self.storage.flush_buckets(&entries)?;

        let mut guard = self.inner.write();
        for (i, k) in keys.into_iter().enumerate() {
            let flushed = &entries[i];
            if let Some(cur) = guard.buffer.get_mut(&k) {
                if cur.upload <= flushed.upload
                    && cur.download <= flushed.download
                    && cur.hit_count <= flushed.hit_count
                {
                    guard.buffer.remove(&k);
                } else {
                    cur.upload -= flushed.upload;
                    cur.download -= flushed.download;
                    cur.hit_count -= flushed.hit_count;
                }
            }
        }
        Ok(())
    }

    pub fn shutdown_and_flush(&self) {
        {
            let mut guard = self.inner.write();
            for rt in guard.runtimes.values_mut() {
                if let Some(tx) = rt.stop_tx.take() {
                    let _ = tx.send(true);
                }
            }
        }
        if let Err(err) = self.flush_all_buckets() {
            tracing::error!("flush buckets on shutdown: {err}");
        }
        let now_ms = chrono::Utc::now().timestamp_millis();
        if let Err(err) = self.storage.backfill_daily_summary(now_ms) {
            tracing::error!("backfill daily summary on shutdown: {err}");
        }
        let _ = self.storage.wal_checkpoint_passive();
    }

    fn start_maintenance_loop(&self) {
        let svc = self.clone();
        self.runtime_handle.spawn(async move {
            let mut ticker = tokio::time::interval(Duration::from_secs(30));
            loop {
                ticker.tick().await;
                if let Err(err) = svc.flush_completed_buckets() {
                    tracing::warn!("periodic bucket flush failed: {err}");
                }
                let now = Instant::now();
                let now_ms = chrono::Utc::now().timestamp_millis();
                let (do_summary, do_cleanup, do_ckpt, retention_days) = {
                    let g = svc.inner.read();
                    (
                        now.duration_since(g.last_summary_at) >= Duration::from_secs(600),
                        now.duration_since(g.last_cleanup_at) >= Duration::from_secs(3600),
                        now.duration_since(g.last_checkpoint_at) >= Duration::from_secs(300),
                        g.monitor_cfg.retention_days,
                    )
                };
                if do_summary && svc.storage.backfill_daily_summary(now_ms).is_ok() {
                    svc.inner.write().last_summary_at = now;
                }
                if do_cleanup
                    && svc
                        .storage
                        .cleanup_expired_details(now_ms, retention_days)
                        .is_ok()
                {
                    svc.inner.write().last_cleanup_at = now;
                }
                if do_ckpt && svc.storage.wal_checkpoint_passive().is_ok() {
                    svc.inner.write().last_checkpoint_at = now;
                }
            }
        });
    }

    async fn run_backend_loop(&self, backend: BackendRecord, mut stop_rx: watch::Receiver<bool>) {
        let mut backoff = Duration::from_secs(2);
        let max_backoff = Duration::from_secs(15);
        let settings = ControllerSettings {
            url: backend.url.clone(),
            secret: backend.secret.clone(),
        }
        .normalized();

        loop {
            if *stop_rx.borrow() {
                return;
            }
            self.refresh_kernel_metadata(backend.id, &settings).await;

            let mut ws_connected = false;
            let svc_clone = self.clone();
            let bid = backend.id;
            let ws_res = self
                .client
                .stream_connections(&settings, stop_rx.clone(), |snap| {
                    if !ws_connected {
                        ws_connected = true;
                        svc_clone.set_backend_connected(bid, "ws");
                    }
                    svc_clone.process_snapshot(bid, snap);
                })
                .await;

            if *stop_rx.borrow() {
                return;
            }
            if ws_connected {
                backoff = Duration::from_secs(2);
            }

            // Fallback single HTTP poll when WS fails
            match self.client.get_connections(&settings).await {
                Ok(snap) => {
                    self.set_backend_connected(backend.id, "http");
                    self.process_snapshot(backend.id, snap);
                    let poll_ms = self.inner.read().monitor_cfg.poll_interval_ms;
                    tokio::select! {
                        _ = stop_rx.changed() => return,
                        _ = tokio::time::sleep(Duration::from_millis(poll_ms)) => {}
                    }
                }
                Err(poll_err) => {
                    let msg = ws_res
                        .err()
                        .map(|e| e.to_string())
                        .unwrap_or_else(|| poll_err.to_string());
                    self.set_backend_disconnected(backend.id, msg);
                    tokio::select! {
                        _ = stop_rx.changed() => return,
                        _ = tokio::time::sleep(backoff) => {}
                    }
                    backoff = (backoff * 2).min(max_backoff);
                }
            }
        }
    }

    async fn refresh_kernel_metadata(&self, backend_id: i64, settings: &ControllerSettings) {
        let ver = self.client.get_version(settings).await.ok();
        let cfg = self.client.get_configs(settings).await.ok();
        let mut guard = self.inner.write();
        let Some(rt) = guard.runtimes.get_mut(&backend_id) else {
            return;
        };
        if let Some(v) = ver {
            rt.status.mihomo_version = v.version;
        }
        if let Some(c) = cfg {
            rt.status.mihomo_mode = c.mode;
            rt.status.dns_enhanced_mode = c.dns.enhanced_mode;
            rt.status.fake_ip_range = c.dns.fake_ip_range.clone();
            rt.status.tun_enabled = c.tun.enable;
            rt.detector = FakeIpDetector::new(&[&c.dns.fake_ip_range, &c.dns.fake_ip_range6]);
        }
    }

    fn set_backend_connected(&self, backend_id: i64, transport: &str) {
        let mut guard = self.inner.write();
        if let Some(rt) = guard.runtimes.get_mut(&backend_id) {
            rt.status.connected = true;
            rt.status.transport = transport.to_string();
            rt.status.last_error.clear();
        }
    }

    fn set_backend_disconnected(&self, backend_id: i64, err_msg: String) {
        let now_ms = chrono::Utc::now().timestamp_millis();
        let mut guard = self.inner.write();
        if let Some(rt) = guard.runtimes.get_mut(&backend_id) {
            rt.status.connected = false;
            rt.status.transport = "disconnected".into();
            rt.status.upload_speed = 0;
            rt.status.download_speed = 0;
            rt.status.last_error = err_msg;
            if rt
                .speed_history
                .back()
                .is_none_or(|&(last_ts, _, _)| now_ms - last_ts >= 800)
            {
                if rt.speed_history.len() >= SPEED_HISTORY_LEN {
                    rt.speed_history.pop_front();
                }
                rt.speed_history.push_back((now_ms, 0, 0));
            }
        }
    }

    fn process_snapshot(&self, backend_id: i64, payload: ConnectionsSnapshot) {
        let now = Instant::now();
        let now_ms = chrono::Utc::now().timestamp_millis();
        let bucket_start = (now_ms / 60_000) * 60_000;
        let bucket_end = bucket_start + 60_000;

        let mut guard = self.inner.write();

        let Some(rt) = guard.runtimes.get_mut(&backend_id) else {
            return;
        };

        let counter_reset = payload.upload_total < rt.last_upload_total
            || payload.download_total < rt.last_download_total;
        if counter_reset {
            rt.last_connections.clear();
        }

        let mut upload_speed = 0i64;
        let mut download_speed = 0i64;
        let elapsed_sec = rt
            .last_snapshot_at
            .map(|prev| now.duration_since(prev).as_secs_f64())
            .unwrap_or(0.0);
        if !counter_reset && elapsed_sec >= 0.2 {
            let du = payload.upload_total - rt.last_upload_total;
            let dd = payload.download_total - rt.last_download_total;
            if du > 0 {
                upload_speed = (du as f64 / elapsed_sec) as i64;
            }
            if dd > 0 {
                download_speed = (dd as f64 / elapsed_sec) as i64;
            }
        }
        rt.last_upload_total = payload.upload_total;
        rt.last_download_total = payload.download_total;
        rt.last_snapshot_at = Some(now);

        let build_ui_conns = self.ui_active.load(Ordering::Relaxed);
        let conn_count = payload.connections.len();
        let mut active_ids = HashSet::with_capacity(conn_count);
        let mut live_conns = if build_ui_conns {
            Vec::with_capacity(conn_count)
        } else {
            Vec::new()
        };
        let mut active_fake_ip = 0usize;
        let mut unresolved_fake_ip = 0usize;
        let mut pending_deltas: Vec<(BucketKey, i64, i64)> = Vec::new();

        for conn in payload.connections {
            active_ids.insert(conn.id.clone());
            let (up_delta, down_delta, has_prev) = match rt.last_connections.get(&conn.id) {
                Some(prev) => {
                    let du = conn.upload - prev.upload;
                    let dd = conn.download - prev.download;
                    (
                        if du < 0 { conn.upload } else { du },
                        if dd < 0 { conn.download } else { dd },
                        true,
                    )
                }
                None => (conn.upload, conn.download, false),
            };

            let resolved = rt.detector.resolve_connection(&conn);
            if mihomo::is_fake_ip_mode(&resolved.dns_mode) {
                active_fake_ip += 1;
                if resolved.dns_mode == mihomo::DNS_MODE_FAKE_IP_UNRESOLVED {
                    unresolved_fake_ip += 1;
                }
            }

            let (c_up_speed, c_down_speed) = if has_prev && elapsed_sec >= 0.2 {
                (
                    if up_delta > 0 {
                        (up_delta as f64 / elapsed_sec) as i64
                    } else {
                        0
                    },
                    if down_delta > 0 {
                        (down_delta as f64 / elapsed_sec) as i64
                    } else {
                        0
                    },
                )
            } else {
                (0, 0)
            };

            let chains_json =
                serde_json::to_string(&resolved.chains).unwrap_or_else(|_| "[\"DIRECT\"]".into());

            if up_delta > 0 || down_delta > 0 {
                pending_deltas.push((
                    BucketKey {
                        backend_id,
                        bucket_start,
                        source_ip: resolved.source_ip.clone(),
                        host: resolved.host.clone(),
                        destination_ip: resolved.destination_ip.clone(),
                        process: resolved.process.clone(),
                        outbound: resolved.outbound.clone(),
                        chains_json,
                        rule_group: resolved.rule_group.clone(),
                        dns_mode: resolved.dns_mode.clone(),
                        network: resolved.network.clone(),
                    },
                    up_delta,
                    down_delta,
                ));
            }

            if build_ui_conns {
                live_conns.push(LiveConnection {
                    backend_id,
                    backend_name: rt.backend.name.clone(),
                    id: resolved.id,
                    source_ip: resolved.source_ip,
                    host: resolved.host,
                    sniff_host: resolved.sniff_host,
                    destination_ip: resolved.destination_ip,
                    destination_port: resolved.destination_port,
                    process: resolved.process,
                    process_path: resolved.process_path,
                    outbound: resolved.outbound,
                    chains: resolved.chains,
                    rule_group: resolved.rule_group,
                    dns_mode: resolved.dns_mode,
                    network: resolved.network,
                    inbound_type: resolved.inbound_type,
                    start: resolved.start,
                    upload: resolved.upload,
                    download: resolved.download,
                    upload_speed: c_up_speed,
                    download_speed: c_down_speed,
                });
            }

            rt.last_connections.insert(conn.id.clone(), conn);
        }

        rt.last_connections.retain(|id, _| active_ids.contains(id));
        if build_ui_conns {
            live_conns.sort_by(|a, b| {
                (b.upload + b.download)
                    .cmp(&(a.upload + a.download))
                    .then_with(|| a.host.cmp(&b.host))
            });
            rt.live_connections = live_conns;
        } else {
            rt.live_connections.clear();
        }
        self.bump_live_version();
        rt.status.upload_speed = upload_speed;
        rt.status.download_speed = download_speed;
        rt.status.upload_total = payload.upload_total;
        rt.status.download_total = payload.download_total;
        rt.status.memory = payload.memory;
        rt.status.active_connections = conn_count;
        rt.status.active_fake_ip_connections = active_fake_ip;
        rt.status.unresolved_fake_ip_connections = unresolved_fake_ip;
        rt.status.last_updated_ms = now_ms;
        if rt
            .speed_history
            .back()
            .is_none_or(|&(last_ts, _, _)| now_ms - last_ts >= 800)
        {
            if rt.speed_history.len() >= SPEED_HISTORY_LEN {
                rt.speed_history.pop_front();
            }
            rt.speed_history
                .push_back((now_ms, download_speed, upload_speed));
        }

        // Release borrow on rt and merge deltas into shared bucket buffer
        let has_deltas = !pending_deltas.is_empty();
        for (key, du, dd) in pending_deltas {
            if let Some(entry) = guard.buffer.get_mut(&key) {
                entry.upload += du;
                entry.download += dd;
                entry.hit_count += 1;
            } else {
                let entry = TrafficBucketEntry {
                    backend_id: key.backend_id,
                    bucket_start: key.bucket_start,
                    bucket_end,
                    source_ip: key.source_ip.clone(),
                    host: key.host.clone(),
                    destination_ip: key.destination_ip.clone(),
                    process: key.process.clone(),
                    outbound: key.outbound.clone(),
                    chains_json: key.chains_json.clone(),
                    rule_group: key.rule_group.clone(),
                    dns_mode: key.dns_mode.clone(),
                    network: key.network.clone(),
                    upload: du,
                    download: dd,
                    hit_count: 1,
                };
                guard.buffer.insert(key, entry);
            }
        }
        if has_deltas {
            self.bump_data_version();
        }
    }
}
