#![allow(dead_code, clippy::too_many_arguments)]

use crate::mihomo::{self, DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED};
use anyhow::{Context, Result, anyhow};
use parking_lot::Mutex;
use rusqlite::{Connection, OptionalExtension, params, params_from_iter};
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::Arc;

pub const DAILY_BUCKET_MS: i64 = 86_400_000;

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct BackendRecord {
    pub id: i64,
    pub name: String,
    pub url: String,
    pub secret: String,
    pub enabled: bool,
    pub is_managed: bool,
    pub created_at: i64,
    pub updated_at: i64,
}

#[derive(Debug, Clone)]
pub struct TrafficBucketEntry {
    pub backend_id: i64,
    pub bucket_start: i64,
    pub bucket_end: i64,
    pub source_ip: String,
    pub host: String,
    pub destination_ip: String,
    pub process: String,
    pub outbound: String,
    pub chains_json: String,
    pub rule_group: String,
    pub dns_mode: String,
    pub network: String,
    pub upload: i64,
    pub download: i64,
    pub hit_count: i64,
}

#[derive(Debug, Clone, Default)]
pub struct AggregatedRow {
    pub label: String,
    pub upload: i64,
    pub download: i64,
    pub total: i64,
    pub count: i64,
}

#[derive(Debug, Clone, Default)]
pub struct TrendPoint {
    pub timestamp: i64,
    pub upload: i64,
    pub download: i64,
}

#[derive(Debug, Clone, Default)]
pub struct ConnectionDetail {
    pub destination_ip: String,
    pub source_ip: String,
    pub process: String,
    pub outbound: String,
    pub chains: Vec<String>,
    pub rule_group: String,
    pub dns_mode: String,
    pub network: String,
    pub upload: i64,
    pub download: i64,
    pub total: i64,
    pub count: i64,
}

#[derive(Debug, Clone, Default)]
pub struct OverviewStats {
    pub total_upload: i64,
    pub total_download: i64,
    pub total_bytes: i64,
    pub fake_ip_upload: i64,
    pub fake_ip_download: i64,
    pub fake_ip_bytes: i64,
    pub unresolved_fake_ip_bytes: i64,
    pub normal_bytes: i64,
    pub fake_ip_ratio: f64,
    pub process_count: usize,
    pub host_count: usize,
    pub outbound_count: usize,
    pub source_ip_count: usize,
    pub rule_count: usize,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SortBy {
    Total,
    Download,
    Upload,
    Hits,
}

impl SortBy {
    pub fn value(self, row: &AggregatedRow) -> i64 {
        match self {
            SortBy::Total => row.total,
            SortBy::Download => row.download,
            SortBy::Upload => row.upload,
            SortBy::Hits => row.count,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum FlowKind {
    ProcessToOutbound,
    RuleToOutbound,
    ProcessToHost,
    OutboundToHost,
}

#[derive(Debug, Clone, Default)]
pub struct FlowEdge {
    pub source: String,
    pub target: String,
    pub upload: i64,
    pub download: i64,
    pub total: i64,
}

#[derive(Debug, Clone, Default)]
pub struct OverviewTrendSnapshot {
    pub overview: OverviewStats,
    pub dns_rows: Vec<AggregatedRow>,
    pub trend: Vec<TrendPoint>,
    pub breakdown_rows: Vec<AggregatedRow>,
}

#[derive(Debug, Clone, Default)]
pub struct OverviewAnalyticsSnapshot {
    pub overview: OverviewStats,
    pub rows: Vec<AggregatedRow>,
    pub effective_sel: Option<String>,
    pub substats: Vec<AggregatedRow>,
    pub entity_trend: Vec<TrendPoint>,
    pub available_drill_dims: Vec<Dimension>,
    pub active_drill_dim: Option<Dimension>,
    pub flow_edges: Vec<FlowEdge>,
}

#[derive(Debug, Clone, Default)]
pub struct StorageStats {
    pub db_size_bytes: u64,
    pub wal_size_bytes: u64,
    pub detail_row_count: i64,
    pub summary_row_count: i64,
    pub oldest_detail_ts: i64,
    pub oldest_summary_ts: i64,
    pub newest_ts: i64,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Dimension {
    Process,
    Host,
    Outbound,
    Rule,
    SourceIp,
    DnsMode,
}

impl Dimension {
    pub fn column(self) -> &'static str {
        match self {
            Dimension::Process => "process",
            Dimension::Host => "host",
            Dimension::Outbound => "outbound",
            Dimension::Rule => "rule_group",
            Dimension::SourceIp => "source_ip",
            Dimension::DnsMode => "dns_mode",
        }
    }

    pub fn summary_parts(self) -> (&'static str, &'static str) {
        match self {
            Dimension::Process => ("process", "label"),
            Dimension::SourceIp => ("source_ip", "label"),
            Dimension::Host => ("source_ip", "secondary_label"),
            Dimension::Outbound => ("outbound", "label"),
            Dimension::Rule => ("rule", "label"),
            Dimension::DnsMode => ("dns_mode", "label"),
        }
    }
}

#[derive(Clone)]
pub struct Storage {
    conn: Arc<Mutex<Connection>>,
    db_path: Option<PathBuf>,
}

impl Storage {
    pub fn open(path: &Path) -> Result<Self> {
        if let Some(parent) = path.parent() {
            std::fs::create_dir_all(parent)?;
        }
        let conn = Connection::open(path)
            .with_context(|| format!("Open SQLite database {}", path.display()))?;
        let storage = Self {
            conn: Arc::new(Mutex::new(conn)),
            db_path: Some(path.to_path_buf()),
        };
        storage.init_schema()?;
        Ok(storage)
    }

    pub fn open_in_memory() -> Result<Self> {
        let conn = Connection::open_in_memory()?;
        let storage = Self {
            conn: Arc::new(Mutex::new(conn)),
            db_path: None,
        };
        storage.init_schema()?;
        Ok(storage)
    }

    fn init_schema(&self) -> Result<()> {
        let mut conn = self.conn.lock();
        conn.execute_batch(
            r#"
            PRAGMA journal_mode = WAL;
            PRAGMA synchronous = NORMAL;
            PRAGMA temp_store = MEMORY;
            PRAGMA cache_size = -4096;
            PRAGMA busy_timeout = 5000;
            PRAGMA foreign_keys = ON;

            CREATE TABLE IF NOT EXISTS app_settings (
                key         TEXT PRIMARY KEY,
                value       TEXT NOT NULL,
                updated_at  INTEGER NOT NULL
            );

            CREATE TABLE IF NOT EXISTS backends (
                id          INTEGER PRIMARY KEY AUTOINCREMENT,
                name        TEXT NOT NULL,
                url         TEXT NOT NULL,
                secret      TEXT NOT NULL DEFAULT '',
                enabled     INTEGER NOT NULL DEFAULT 1,
                is_managed  INTEGER NOT NULL DEFAULT 0,
                created_at  INTEGER NOT NULL,
                updated_at  INTEGER NOT NULL
            );

            CREATE TABLE IF NOT EXISTS traffic_buckets (
                id              INTEGER PRIMARY KEY AUTOINCREMENT,
                backend_id      INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
                bucket_start    INTEGER NOT NULL,
                bucket_end      INTEGER NOT NULL,
                source_ip       TEXT NOT NULL,
                host            TEXT NOT NULL,
                destination_ip  TEXT NOT NULL,
                process         TEXT NOT NULL,
                outbound        TEXT NOT NULL,
                chains_json     TEXT NOT NULL,
                rule_group      TEXT NOT NULL,
                dns_mode        TEXT NOT NULL,
                network         TEXT NOT NULL,
                upload          INTEGER NOT NULL DEFAULT 0,
                download        INTEGER NOT NULL DEFAULT 0,
                hit_count       INTEGER NOT NULL DEFAULT 1,
                UNIQUE(backend_id, bucket_start, bucket_end, source_ip, host, destination_ip,
                       process, outbound, chains_json, rule_group, dns_mode, network)
            );

            CREATE INDEX IF NOT EXISTS idx_buckets_time
                ON traffic_buckets (bucket_start, bucket_end);
            CREATE INDEX IF NOT EXISTS idx_buckets_backend_time
                ON traffic_buckets (backend_id, bucket_start, bucket_end);

            CREATE TABLE IF NOT EXISTS traffic_daily (
                id              INTEGER PRIMARY KEY AUTOINCREMENT,
                backend_id      INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
                day_start       INTEGER NOT NULL,
                day_end         INTEGER NOT NULL,
                dimension       TEXT NOT NULL,
                label           TEXT NOT NULL,
                secondary_label TEXT NOT NULL DEFAULT '',
                dns_mode        TEXT NOT NULL,
                is_direct       INTEGER NOT NULL DEFAULT 0,
                upload          INTEGER NOT NULL DEFAULT 0,
                download        INTEGER NOT NULL DEFAULT 0,
                hit_count       INTEGER NOT NULL DEFAULT 0,
                UNIQUE(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct)
            );

            CREATE INDEX IF NOT EXISTS idx_daily_dim_time
                ON traffic_daily (dimension, day_start, day_end);
            CREATE INDEX IF NOT EXISTS idx_daily_backend_dim_time
                ON traffic_daily (backend_id, dimension, day_start, day_end);
            "#,
        )?;
        Self::migrate_traffic_daily_if_needed(&mut conn)?;
        Ok(())
    }

    fn migrate_traffic_daily_if_needed(conn: &mut Connection) -> Result<()> {
        let has_is_direct = {
            let mut stmt = conn.prepare("PRAGMA table_info(traffic_daily)")?;
            let cols = stmt.query_map([], |r| r.get::<_, String>(1))?;
            let mut found = false;
            for col in cols {
                if col? == "is_direct" {
                    found = true;
                    break;
                }
            }
            found
        };
        if has_is_direct {
            return Ok(());
        }

        let tx = conn.transaction()?;
        tx.execute_batch(
            r#"
            CREATE TABLE traffic_daily_v2 (
                id              INTEGER PRIMARY KEY AUTOINCREMENT,
                backend_id      INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
                day_start       INTEGER NOT NULL,
                day_end         INTEGER NOT NULL,
                dimension       TEXT NOT NULL,
                label           TEXT NOT NULL,
                secondary_label TEXT NOT NULL DEFAULT '',
                dns_mode        TEXT NOT NULL,
                is_direct       INTEGER NOT NULL DEFAULT 0,
                upload          INTEGER NOT NULL DEFAULT 0,
                download        INTEGER NOT NULL DEFAULT 0,
                hit_count       INTEGER NOT NULL DEFAULT 0,
                UNIQUE(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct)
            );
            INSERT INTO traffic_daily_v2
            (id, backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct, upload, download, hit_count)
            SELECT id,
                   backend_id,
                   day_start,
                   day_end,
                   dimension,
                   label,
                   secondary_label,
                   dns_mode,
                   CASE WHEN dimension = 'outbound' AND UPPER(label) = 'DIRECT' THEN 1 ELSE 0 END,
                   upload,
                   download,
                   hit_count
            FROM traffic_daily;
            DROP TABLE traffic_daily;
            ALTER TABLE traffic_daily_v2 RENAME TO traffic_daily;
            CREATE INDEX IF NOT EXISTS idx_daily_dim_time
                ON traffic_daily (dimension, day_start, day_end);
            CREATE INDEX IF NOT EXISTS idx_daily_backend_dim_time
                ON traffic_daily (backend_id, dimension, day_start, day_end);
            DELETE FROM traffic_daily
            WHERE day_start >= COALESCE(
                (SELECT (MIN(bucket_start) / 86400000) * 86400000 FROM traffic_buckets),
                9223372036854775807
            );
            "#,
        )?;
        tx.commit()?;
        Ok(())
    }

    // --- App Settings (SQLite-backed configuration) ---

    pub fn load_app_config(&self) -> Result<Option<crate::config::AppConfig>> {
        let conn = self.conn.lock();
        let raw: Option<String> = conn
            .query_row(
                "SELECT value FROM app_settings WHERE key = 'app_config' LIMIT 1",
                [],
                |r| r.get(0),
            )
            .optional()?;
        let Some(json) = raw else {
            return Ok(None);
        };
        let mut cfg: crate::config::AppConfig =
            serde_json::from_str(&json).context("Parse app_config JSON from SQLite")?;
        cfg.normalize();
        Ok(Some(cfg))
    }

    pub fn save_app_config(&self, cfg: &crate::config::AppConfig) -> Result<()> {
        let mut copy = cfg.clone();
        copy.normalize();
        let json = serde_json::to_string(&copy).context("Serialize AppConfig to JSON")?;
        let now = chrono::Utc::now().timestamp_millis();
        let conn = self.conn.lock();
        conn.execute(
            "INSERT INTO app_settings (key, value, updated_at)
             VALUES ('app_config', ?1, ?2)
             ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at",
            params![json, now],
        )?;
        Ok(())
    }

    /// Ask SQLite to release unused page cache memory when running headless in tray.
    pub fn shrink_memory(&self) {
        let conn = self.conn.lock();
        let _ = conn.execute_batch("PRAGMA shrink_memory;");
    }

    // --- Backend CRUD ---

    pub fn list_backends(&self) -> Result<Vec<BackendRecord>> {
        let conn = self.conn.lock();
        let mut stmt = conn.prepare(
            "SELECT id, name, url, secret, enabled, is_managed, created_at, updated_at
             FROM backends ORDER BY is_managed DESC, id ASC",
        )?;
        let rows = stmt.query_map([], |r| {
            Ok(BackendRecord {
                id: r.get(0)?,
                name: r.get(1)?,
                url: r.get(2)?,
                secret: r.get(3)?,
                enabled: r.get::<_, i64>(4)? != 0,
                is_managed: r.get::<_, i64>(5)? != 0,
                created_at: r.get(6)?,
                updated_at: r.get(7)?,
            })
        })?;
        let mut list = Vec::new();
        for row in rows {
            list.push(row?);
        }
        Ok(list)
    }

    pub fn upsert_managed_backend(
        &self,
        name: &str,
        url: &str,
        secret: &str,
    ) -> Result<BackendRecord> {
        let now = chrono::Utc::now().timestamp_millis();
        let conn = self.conn.lock();
        let existing_id: Option<i64> = conn
            .query_row(
                "SELECT id FROM backends WHERE is_managed = 1 LIMIT 1",
                [],
                |r| r.get(0),
            )
            .optional()?;

        let id = if let Some(id) = existing_id {
            conn.execute(
                "UPDATE backends SET name = ?1, url = ?2, secret = ?3, enabled = 1, updated_at = ?4 WHERE id = ?5",
                params![name, url, secret, now, id],
            )?;
            id
        } else {
            conn.execute(
                "INSERT INTO backends (name, url, secret, enabled, is_managed, created_at, updated_at)
                 VALUES (?1, ?2, ?3, 1, 1, ?4, ?4)",
                params![name, url, secret, now],
            )?;
            conn.last_insert_rowid()
        };

        let record = conn.query_row(
            "SELECT id, name, url, secret, enabled, is_managed, created_at, updated_at FROM backends WHERE id = ?1",
            params![id],
            |r| {
                Ok(BackendRecord {
                    id: r.get(0)?,
                    name: r.get(1)?,
                    url: r.get(2)?,
                    secret: r.get(3)?,
                    enabled: r.get::<_, i64>(4)? != 0,
                    is_managed: r.get::<_, i64>(5)? != 0,
                    created_at: r.get(6)?,
                    updated_at: r.get(7)?,
                })
            },
        )?;
        Ok(record)
    }

    pub fn create_backend(
        &self,
        name: &str,
        url: &str,
        secret: &str,
        enabled: bool,
    ) -> Result<BackendRecord> {
        let name = name.trim();
        let url = url.trim().trim_end_matches('/');
        if name.is_empty() || url.is_empty() {
            return Err(anyhow!("Backend name and URL are required"));
        }
        let now = chrono::Utc::now().timestamp_millis();
        let conn = self.conn.lock();
        conn.execute(
            "INSERT INTO backends (name, url, secret, enabled, is_managed, created_at, updated_at)
             VALUES (?1, ?2, ?3, ?4, 0, ?5, ?5)",
            params![name, url, secret.trim(), if enabled { 1 } else { 0 }, now],
        )?;
        let id = conn.last_insert_rowid();
        Ok(BackendRecord {
            id,
            name: name.into(),
            url: url.into(),
            secret: secret.trim().into(),
            enabled,
            is_managed: false,
            created_at: now,
            updated_at: now,
        })
    }

    pub fn delete_backend(&self, id: i64) -> Result<()> {
        let conn = self.conn.lock();
        conn.execute(
            "DELETE FROM backends WHERE id = ?1 AND is_managed = 0",
            params![id],
        )?;
        Ok(())
    }

    // --- Traffic writes & maintenance ---

    pub fn flush_buckets(&self, entries: &[TrafficBucketEntry]) -> Result<()> {
        if entries.is_empty() {
            return Ok(());
        }
        let mut conn = self.conn.lock();
        let tx = conn.transaction()?;
        {
            let mut stmt = tx.prepare_cached(
                r#"
                INSERT INTO traffic_buckets
                (backend_id, bucket_start, bucket_end, source_ip, host, destination_ip,
                 process, outbound, chains_json, rule_group, dns_mode, network,
                 upload, download, hit_count)
                VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15)
                ON CONFLICT(backend_id, bucket_start, bucket_end, source_ip, host, destination_ip,
                            process, outbound, chains_json, rule_group, dns_mode, network)
                DO UPDATE SET
                    upload    = traffic_buckets.upload + excluded.upload,
                    download  = traffic_buckets.download + excluded.download,
                    hit_count = traffic_buckets.hit_count + excluded.hit_count
                "#,
            )?;
            for e in entries {
                stmt.execute(params![
                    e.backend_id,
                    e.bucket_start,
                    e.bucket_end,
                    e.source_ip,
                    e.host,
                    e.destination_ip,
                    e.process,
                    e.outbound,
                    e.chains_json,
                    e.rule_group,
                    e.dns_mode,
                    e.network,
                    e.upload,
                    e.download,
                    e.hit_count,
                ])?;
            }
        }
        tx.commit()?;
        Ok(())
    }

    pub fn backfill_daily_summary(&self, before_ms: i64) -> Result<()> {
        if before_ms <= 0 {
            return Ok(());
        }
        let mut conn = self.conn.lock();
        let last_end: Option<i64> = conn
            .query_row("SELECT MAX(day_end) FROM traffic_daily", [], |r| r.get(0))
            .optional()?
            .flatten();
        let start_ms = last_end.unwrap_or(0);
        let end_exclusive = (before_ms / DAILY_BUCKET_MS) * DAILY_BUCKET_MS;
        if start_ms >= end_exclusive {
            return Ok(());
        }

        let dims = [
            (
                "process",
                "process",
                "host",
                "backend_id, process, host, dns_mode",
            ),
            (
                "source_ip",
                "source_ip",
                "host",
                "backend_id, source_ip, host, dns_mode",
            ),
            (
                "outbound",
                "outbound",
                "host",
                "backend_id, outbound, host, dns_mode",
            ),
            (
                "rule",
                "rule_group",
                "host",
                "backend_id, rule_group, host, dns_mode",
            ),
            (
                "process_outbound",
                "process",
                "outbound",
                "backend_id, process, outbound, dns_mode",
            ),
            (
                "rule_outbound",
                "rule_group",
                "outbound",
                "backend_id, rule_group, outbound, dns_mode",
            ),
            ("dns_mode", "dns_mode", "host", "backend_id, dns_mode, host"),
            ("total", "'total'", "''", "backend_id, dns_mode"),
        ];

        let tx = conn.transaction()?;
        let direct_expr = "CASE WHEN UPPER(outbound) = 'DIRECT' OR LOWER(chains_json) LIKE '%\"direct\"%' THEN 1 ELSE 0 END";
        for (dim, label_expr, sec_expr, group_by) in dims {
            let sql = format!(
                r#"
                INSERT INTO traffic_daily
                (backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct, upload, download, hit_count)
                SELECT backend_id,
                       ((bucket_start / ?1) * ?1) AS d_start,
                       ((bucket_start / ?1) * ?1) + ?1 AS d_end,
                       ?2,
                       {label_expr},
                       {sec_expr},
                       dns_mode,
                       {direct_expr},
                       COALESCE(SUM(upload), 0),
                       COALESCE(SUM(download), 0),
                       COALESCE(SUM(hit_count), 0)
                FROM traffic_buckets
                WHERE bucket_start >= ?3 AND bucket_start < ?4
                GROUP BY ((bucket_start / ?1) * ?1), {group_by}, {direct_expr}
                ON CONFLICT(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct)
                DO UPDATE SET
                    upload    = excluded.upload,
                    download  = excluded.download,
                    hit_count = excluded.hit_count
                "#
            );
            tx.execute(&sql, params![DAILY_BUCKET_MS, dim, start_ms, end_exclusive])?;
        }
        tx.commit()?;
        Ok(())
    }

    pub fn cleanup_expired_details(&self, now_ms: i64, retention_days: u32) -> Result<usize> {
        let days = retention_days.clamp(1, 365) as i64;
        let cutoff = now_ms - days * DAILY_BUCKET_MS;
        let conn = self.conn.lock();
        let deleted = conn.execute(
            "DELETE FROM traffic_buckets WHERE bucket_end < ?1",
            params![cutoff],
        )?;
        let _ = conn.execute_batch("PRAGMA wal_checkpoint(TRUNCATE);");
        Ok(deleted)
    }

    pub fn wal_checkpoint_passive(&self) -> Result<()> {
        let conn = self.conn.lock();
        conn.execute_batch("PRAGMA wal_checkpoint(PASSIVE);")?;
        Ok(())
    }

    pub fn vacuum(&self) -> Result<(u64, u64)> {
        let before = self.total_disk_bytes();
        {
            let conn = self.conn.lock();
            conn.execute_batch(
                "PRAGMA wal_checkpoint(TRUNCATE); VACUUM; PRAGMA wal_checkpoint(TRUNCATE);",
            )?;
        }
        let after = self.total_disk_bytes();
        Ok((before, after))
    }

    pub fn clear_traffic(&self, backend_id: Option<i64>) -> Result<()> {
        let mut conn = self.conn.lock();
        let tx = conn.transaction()?;
        if let Some(bid) = backend_id {
            tx.execute(
                "DELETE FROM traffic_buckets WHERE backend_id = ?1",
                params![bid],
            )?;
            tx.execute(
                "DELETE FROM traffic_daily WHERE backend_id = ?1",
                params![bid],
            )?;
        } else {
            tx.execute("DELETE FROM traffic_buckets", [])?;
            tx.execute("DELETE FROM traffic_daily", [])?;
        }
        tx.commit()?;
        Ok(())
    }

    /// Delete traffic detail buckets & daily summaries overlapping `[start_ms, end_ms]`.
    /// Either bound may be `None` for open-ended cleanup (e.g. "before date X").
    pub fn clear_traffic_range(
        &self,
        backend_id: Option<i64>,
        start_ms: Option<i64>,
        end_ms: Option<i64>,
    ) -> Result<(usize, usize)> {
        if start_ms.is_none() && end_ms.is_none() {
            return Err(anyhow!("Specify at least a start date or end date"));
        }
        if let (Some(s), Some(e)) = (start_ms, end_ms)
            && s > e
        {
            return Err(anyhow!("Start date must be on or before end date"));
        }

        let mut conn = self.conn.lock();
        let tx = conn.transaction()?;
        let del_detail = tx.execute(
            "DELETE FROM traffic_buckets
             WHERE (?1 IS NULL OR backend_id = ?1)
               AND (?2 IS NULL OR bucket_end >= ?2)
               AND (?3 IS NULL OR bucket_start <= ?3)",
            params![backend_id, start_ms, end_ms],
        )?;
        let del_daily = tx.execute(
            "DELETE FROM traffic_daily
             WHERE (?1 IS NULL OR backend_id = ?1)
               AND (?2 IS NULL OR day_end >= ?2)
               AND (?3 IS NULL OR day_start <= ?3)",
            params![backend_id, start_ms, end_ms],
        )?;
        tx.commit()?;
        let _ = conn.execute_batch("PRAGMA wal_checkpoint(TRUNCATE);");
        Ok((del_detail, del_daily))
    }

    pub fn storage_stats(&self) -> Result<StorageStats> {
        let mut stats = StorageStats::default();
        if let Some(path) = &self.db_path {
            if let Ok(m) = std::fs::metadata(path) {
                stats.db_size_bytes = m.len();
            }
            let wal = PathBuf::from(format!("{}-wal", path.display()));
            if let Ok(m) = std::fs::metadata(&wal) {
                stats.wal_size_bytes = m.len();
            }
        }
        let conn = self.conn.lock();
        let (detail_cnt, old_det, new_det): (i64, Option<i64>, Option<i64>) = conn.query_row(
            "SELECT COUNT(*), MIN(bucket_start), MAX(bucket_end) FROM traffic_buckets",
            [],
            |r| Ok((r.get(0)?, r.get(1)?, r.get(2)?)),
        )?;
        stats.detail_row_count = detail_cnt;
        stats.oldest_detail_ts = old_det.unwrap_or(0);
        stats.newest_ts = new_det.unwrap_or(0);

        let (sum_cnt, old_sum, new_sum): (i64, Option<i64>, Option<i64>) = conn.query_row(
            "SELECT COUNT(*), MIN(day_start), MAX(day_end) FROM traffic_daily",
            [],
            |r| Ok((r.get(0)?, r.get(1)?, r.get(2)?)),
        )?;
        stats.summary_row_count = sum_cnt;
        stats.oldest_summary_ts = old_sum.unwrap_or(0);
        if let Some(ns) = new_sum
            && ns > stats.newest_ts
        {
            stats.newest_ts = ns;
        }
        Ok(stats)
    }

    fn total_disk_bytes(&self) -> u64 {
        let Some(path) = &self.db_path else {
            return 0;
        };
        let mut total = 0u64;
        for suffix in ["", "-wal", "-shm"] {
            let p = PathBuf::from(format!("{}{}", path.display(), suffix));
            if let Ok(m) = std::fs::metadata(p) {
                total += m.len();
            }
        }
        total
    }

    // --- Queries (merging SQLite + in-memory buffer) ---

    pub fn summary_covered_end(&self) -> Result<i64> {
        let conn = self.conn.lock();
        let v: Option<i64> = conn
            .query_row("SELECT MAX(day_end) FROM traffic_daily", [], |r| r.get(0))
            .optional()?
            .flatten();
        Ok(v.unwrap_or(0))
    }

    pub fn query_aggregate(
        &self,
        backend_id: Option<i64>,
        dim: Dimension,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<AggregatedRow>> {
        let mut merged: HashMap<String, AggregatedRow> = HashMap::new();

        if use_summary {
            let (sum_dim, label_col) = dim.summary_parts();
            let rows = self.query_daily_table(
                backend_id,
                sum_dim,
                label_col,
                None,
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);

            let covered_end = self.summary_covered_end()?;
            let tail_start = covered_end.max(start_ms);
            if tail_start <= end_ms {
                let tail = self.query_buckets_table(
                    backend_id,
                    dim.column(),
                    None,
                    tail_start,
                    end_ms,
                    dns_filter,
                    exclude_direct,
                )?;
                merge_rows(&mut merged, tail);
            }
        } else {
            let rows = self.query_buckets_table(
                backend_id,
                dim.column(),
                None,
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);
        }

        for e in buffer {
            if !entry_matches_common(e, backend_id, start_ms, end_ms, dns_filter, exclude_direct) {
                continue;
            }
            let label = entry_dim_value(e, dim);
            if label.is_empty() {
                continue;
            }
            merge_one(&mut merged, label, e.upload, e.download, e.hit_count);
        }

        let mut list = sort_rows(merged);
        if dim == Dimension::Host && domain_grouping {
            list = group_hosts(list);
        }
        if dim == Dimension::Rule {
            list.retain(|r| r.label != mihomo::UNKNOWN_RULE_GROUP);
        }
        Ok(list)
    }

    pub fn available_drill_dims(
        dim: Dimension,
        use_summary: bool,
        primary_label: &str,
        domain_grouping: bool,
    ) -> Vec<Dimension> {
        let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
        if !use_summary {
            match dim {
                Dimension::Process => vec![
                    Dimension::Host,
                    Dimension::Outbound,
                    Dimension::Rule,
                    Dimension::SourceIp,
                ],
                Dimension::Host => {
                    if domain_grouping && !is_ip {
                        vec![
                            Dimension::Host,
                            Dimension::Process,
                            Dimension::Outbound,
                            Dimension::Rule,
                        ]
                    } else {
                        vec![
                            Dimension::Process,
                            Dimension::Outbound,
                            Dimension::Rule,
                            Dimension::SourceIp,
                        ]
                    }
                }
                Dimension::Outbound => vec![
                    Dimension::Process,
                    Dimension::Host,
                    Dimension::Rule,
                    Dimension::SourceIp,
                ],
                Dimension::Rule => vec![Dimension::Host, Dimension::Outbound, Dimension::Process],
                Dimension::SourceIp => {
                    vec![Dimension::Host, Dimension::Process, Dimension::Outbound]
                }
                Dimension::DnsMode => {
                    vec![Dimension::Host, Dimension::Process, Dimension::Outbound]
                }
            }
        } else {
            match dim {
                Dimension::Process => vec![Dimension::Host, Dimension::Outbound],
                Dimension::Host => {
                    if domain_grouping && !is_ip {
                        vec![Dimension::Host, Dimension::Process]
                    } else {
                        vec![Dimension::Process]
                    }
                }
                Dimension::Outbound => vec![Dimension::Host, Dimension::Process],
                Dimension::Rule => vec![Dimension::Host, Dimension::Outbound],
                Dimension::SourceIp | Dimension::DnsMode => vec![Dimension::Host],
            }
        }
    }

    pub fn query_substats(
        &self,
        backend_id: Option<i64>,
        dim: Dimension,
        primary_label: &str,
        target_dim: Option<Dimension>,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<AggregatedRow>> {
        let mut merged: HashMap<String, AggregatedRow> = HashMap::new();
        let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
        let avail = Self::available_drill_dims(dim, use_summary, primary_label, domain_grouping);
        let eff_target = target_dim
            .filter(|t| avail.contains(t))
            .or_else(|| avail.first().copied())
            .unwrap_or(if dim == Dimension::Host {
                Dimension::Process
            } else {
                Dimension::Host
            });

        let (extra_where, extra_params): (String, Vec<rusqlite::types::Value>) =
            if dim == Dimension::Host && domain_grouping && !is_ip {
                (
                    "(host = ? OR host LIKE ?)".into(),
                    vec![
                        primary_label.to_string().into(),
                        format!("%.{}", primary_label).into(),
                    ],
                )
            } else {
                (
                    format!("{} = ?", dim.column()),
                    vec![primary_label.to_string().into()],
                )
            };
        let agg_col = eff_target.column();

        if use_summary {
            let (sum_dim, label_col, sum_where, sum_params): (
                &str,
                &str,
                String,
                Vec<rusqlite::types::Value>,
            ) = match (dim, eff_target) {
                (Dimension::Process, Dimension::Outbound) => (
                    "process_outbound",
                    "secondary_label",
                    "label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
                (Dimension::Outbound, Dimension::Process) => (
                    "process_outbound",
                    "label",
                    "secondary_label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
                (Dimension::Rule, Dimension::Outbound) => (
                    "rule_outbound",
                    "secondary_label",
                    "label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
                (Dimension::Host, Dimension::Host) if domain_grouping && !is_ip => (
                    "source_ip",
                    "secondary_label",
                    "(secondary_label = ? OR secondary_label LIKE ?)".into(),
                    vec![
                        primary_label.to_string().into(),
                        format!("%.{}", primary_label).into(),
                    ],
                ),
                (Dimension::Host, Dimension::Process) => (
                    "process",
                    "label",
                    if domain_grouping && !is_ip {
                        "(secondary_label = ? OR secondary_label LIKE ?)".into()
                    } else {
                        "secondary_label = ?".into()
                    },
                    if domain_grouping && !is_ip {
                        vec![
                            primary_label.to_string().into(),
                            format!("%.{}", primary_label).into(),
                        ]
                    } else {
                        vec![primary_label.to_string().into()]
                    },
                ),
                _ => (
                    dim.summary_parts().0,
                    "secondary_label",
                    "label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
            };
            let rows = self.query_daily_table(
                backend_id,
                sum_dim,
                label_col,
                Some((&sum_where, &sum_params)),
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(start_ms);
            if tail_start <= end_ms {
                let tail = self.query_buckets_table(
                    backend_id,
                    agg_col,
                    Some((&extra_where, &extra_params)),
                    tail_start,
                    end_ms,
                    dns_filter,
                    exclude_direct,
                )?;
                merge_rows(&mut merged, tail);
            }
        } else {
            let rows = self.query_buckets_table(
                backend_id,
                agg_col,
                Some((&extra_where, &extra_params)),
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);
        }

        for e in buffer {
            if !entry_matches_common(e, backend_id, start_ms, end_ms, dns_filter, exclude_direct) {
                continue;
            }
            let matches_primary = if dim == Dimension::Host && domain_grouping && !is_ip {
                e.host == primary_label || e.host.ends_with(&format!(".{primary_label}"))
            } else {
                entry_dim_value(e, dim) == primary_label
            };
            if !matches_primary {
                continue;
            }
            let val = entry_dim_value(e, eff_target);
            if !val.is_empty() {
                merge_one(&mut merged, val, e.upload, e.download, e.hit_count);
            }
        }

        let mut list = sort_rows(merged);
        if eff_target == Dimension::Host && dim != Dimension::Host && domain_grouping {
            list = group_hosts(list);
        }
        if eff_target == Dimension::Rule {
            list.retain(|r| r.label != mihomo::UNKNOWN_RULE_GROUP);
        }
        Ok(list)
    }

    pub fn query_overview(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewStats> {
        let dns_rows = self.query_aggregate(
            backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            exclude_direct,
            buffer,
        )?;
        self.build_overview_from_dns(
            backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            exclude_direct,
            &dns_rows,
            None,
            None,
            buffer,
        )
    }

    fn build_overview_from_dns(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        domain_grouping: bool,
        exclude_direct: bool,
        dns_rows: &[AggregatedRow],
        known_process_count: Option<usize>,
        known_host_count: Option<usize>,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewStats> {
        let mut stats = OverviewStats::default();
        for r in dns_rows {
            stats.total_upload += r.upload;
            stats.total_download += r.download;
            stats.total_bytes += r.total;
            match r.label.as_str() {
                DNS_MODE_FAKE_IP => {
                    stats.fake_ip_upload += r.upload;
                    stats.fake_ip_download += r.download;
                    stats.fake_ip_bytes += r.total;
                }
                DNS_MODE_FAKE_IP_UNRESOLVED => {
                    stats.fake_ip_upload += r.upload;
                    stats.fake_ip_download += r.download;
                    stats.fake_ip_bytes += r.total;
                    stats.unresolved_fake_ip_bytes += r.total;
                }
                _ => {
                    stats.normal_bytes += r.total;
                }
            }
        }
        if stats.total_bytes > 0 {
            stats.fake_ip_ratio = stats.fake_ip_bytes as f64 / stats.total_bytes as f64;
        }
        stats.process_count = match known_process_count {
            Some(c) => c,
            None => self
                .query_aggregate(
                    backend_id,
                    Dimension::Process,
                    start_ms,
                    end_ms,
                    use_summary,
                    "",
                    false,
                    exclude_direct,
                    buffer,
                )?
                .len(),
        };
        stats.host_count = match known_host_count {
            Some(c) => c,
            None => self
                .query_aggregate(
                    backend_id,
                    Dimension::Host,
                    start_ms,
                    end_ms,
                    use_summary,
                    "",
                    domain_grouping,
                    exclude_direct,
                    buffer,
                )?
                .len(),
        };
        Ok(stats)
    }

    pub fn query_overview_trend_snapshot(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        breakdown_dim: Dimension,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewTrendSnapshot> {
        let dns_rows = self.query_aggregate(
            backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            exclude_direct,
            buffer,
        )?;
        let mut breakdown_rows = self.query_aggregate(
            backend_id,
            breakdown_dim,
            start_ms,
            end_ms,
            use_summary,
            dns_filter,
            domain_grouping && breakdown_dim == Dimension::Host,
            exclude_direct,
            buffer,
        )?;
        let known_process_count = if dns_filter.is_empty() && breakdown_dim == Dimension::Process {
            Some(breakdown_rows.len())
        } else {
            None
        };
        let known_host_count = if dns_filter.is_empty() && breakdown_dim == Dimension::Host {
            Some(breakdown_rows.len())
        } else {
            None
        };
        breakdown_rows.truncate(12);
        let overview = self.build_overview_from_dns(
            backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            exclude_direct,
            &dns_rows,
            known_process_count,
            known_host_count,
            buffer,
        )?;
        let trend = self.query_trend(
            backend_id,
            start_ms,
            end_ms,
            bucket_ms,
            use_summary,
            dns_filter,
            exclude_direct,
            buffer,
        )?;
        Ok(OverviewTrendSnapshot {
            overview,
            dns_rows,
            trend,
            breakdown_rows,
        })
    }

    pub fn query_overview_analytics_snapshot(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dim: Dimension,
        drill_dim: Option<Dimension>,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        selected_label: Option<&str>,
        is_compact: bool,
        sort_by: SortBy,
        flow_kind: Option<FlowKind>,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewAnalyticsSnapshot> {
        let mut rows = self.query_aggregate(
            backend_id,
            dim,
            start_ms,
            end_ms,
            use_summary,
            dns_filter,
            domain_grouping,
            exclude_direct,
            buffer,
        )?;
        sort_rows_by(&mut rows, sort_by);

        let known_process_count = if dns_filter.is_empty() && dim == Dimension::Process {
            Some(rows.len())
        } else {
            None
        };
        let known_host_count = if dns_filter.is_empty() && dim == Dimension::Host {
            Some(rows.len())
        } else {
            None
        };

        let explicit_sel = selected_label
            .filter(|lbl| rows.iter().any(|r| r.label == *lbl))
            .map(str::to_string);
        let effective_sel = if is_compact {
            explicit_sel
        } else {
            explicit_sel.or_else(|| rows.first().map(|r| r.label.clone()))
        };

        let available_drill_dims = match effective_sel.as_deref() {
            Some(lbl) => Self::available_drill_dims(dim, use_summary, lbl, domain_grouping),
            None => Vec::new(),
        };
        let active_drill_dim = drill_dim
            .filter(|d| available_drill_dims.contains(d))
            .or_else(|| available_drill_dims.first().copied());

        let (mut substats, entity_trend) = match effective_sel.as_deref() {
            Some(lbl) => {
                let sub = self.query_substats(
                    backend_id,
                    dim,
                    lbl,
                    active_drill_dim,
                    start_ms,
                    end_ms,
                    use_summary,
                    dns_filter,
                    domain_grouping,
                    exclude_direct,
                    buffer,
                )?;
                let et = self.query_entity_trend(
                    backend_id,
                    dim,
                    lbl,
                    start_ms,
                    end_ms,
                    bucket_ms,
                    use_summary,
                    dns_filter,
                    domain_grouping,
                    exclude_direct,
                    buffer,
                )?;
                (sub, et)
            }
            None => (Vec::new(), Vec::new()),
        };
        sort_rows_by(&mut substats, sort_by);

        let flow_edges = match flow_kind {
            Some(kind) => self.query_flow_edges(
                backend_id,
                kind,
                start_ms,
                end_ms,
                use_summary,
                dns_filter,
                domain_grouping,
                exclude_direct,
                buffer,
            )?,
            None => Vec::new(),
        };

        let dns_rows = self.query_aggregate(
            backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            exclude_direct,
            buffer,
        )?;
        let overview = self.build_overview_from_dns(
            backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            exclude_direct,
            &dns_rows,
            known_process_count,
            known_host_count,
            buffer,
        )?;

        Ok(OverviewAnalyticsSnapshot {
            overview,
            rows,
            effective_sel,
            substats,
            entity_trend,
            available_drill_dims,
            active_drill_dim,
            flow_edges,
        })
    }

    fn resolve_trend_window(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        mut bucket_ms: i64,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Option<(i64, i64)>> {
        if bucket_ms <= 0 {
            return Err(anyhow!("bucket_ms must be positive"));
        }
        let mut effective_start = start_ms;
        if effective_start <= 0 {
            let earliest = self.earliest_ts(backend_id, buffer)?;
            if earliest == 0 {
                return Ok(None);
            }
            effective_start = earliest;
            if end_ms - effective_start > 365 * DAILY_BUCKET_MS && bucket_ms < 7 * DAILY_BUCKET_MS {
                bucket_ms = 7 * DAILY_BUCKET_MS;
            } else if bucket_ms < DAILY_BUCKET_MS {
                bucket_ms = DAILY_BUCKET_MS;
            }
        }
        Ok(Some((effective_start, bucket_ms)))
    }

    pub fn query_trend(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<TrendPoint>> {
        let Some((effective_start, bucket_ms)) =
            self.resolve_trend_window(backend_id, start_ms, end_ms, bucket_ms, buffer)?
        else {
            return Ok(Vec::new());
        };

        let mut map: HashMap<i64, TrendPoint> = HashMap::new();
        if use_summary {
            for p in self.query_trend_daily(
                backend_id,
                "total",
                None,
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(effective_start);
            if tail_start <= end_ms {
                for p in self.query_trend_buckets(
                    backend_id,
                    None,
                    tail_start,
                    end_ms,
                    bucket_ms,
                    dns_filter,
                    exclude_direct,
                )? {
                    merge_trend(&mut map, p);
                }
            }
        } else {
            for p in self.query_trend_buckets(
                backend_id,
                None,
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }
        }

        for e in buffer {
            if !entry_matches_common(
                e,
                backend_id,
                effective_start,
                end_ms,
                dns_filter,
                exclude_direct,
            ) {
                continue;
            }
            let ts = (e.bucket_start / bucket_ms) * bucket_ms;
            merge_trend(
                &mut map,
                TrendPoint {
                    timestamp: ts,
                    upload: e.upload,
                    download: e.download,
                },
            );
        }

        Ok(finalize_trend_points(
            map,
            effective_start,
            end_ms,
            bucket_ms,
        ))
    }

    pub fn query_entity_trend(
        &self,
        backend_id: Option<i64>,
        dim: Dimension,
        primary_label: &str,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<TrendPoint>> {
        let Some((effective_start, bucket_ms)) =
            self.resolve_trend_window(backend_id, start_ms, end_ms, bucket_ms, buffer)?
        else {
            return Ok(Vec::new());
        };

        let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
        let (bucket_clause, bucket_params): (String, Vec<rusqlite::types::Value>) =
            if dim == Dimension::Host && domain_grouping && !is_ip {
                (
                    "(host = ? OR host LIKE ?)".into(),
                    vec![
                        primary_label.to_string().into(),
                        format!("%.{}", primary_label).into(),
                    ],
                )
            } else {
                (
                    format!("{} = ?", dim.column()),
                    vec![primary_label.to_string().into()],
                )
            };

        let mut map: HashMap<i64, TrendPoint> = HashMap::new();
        if use_summary {
            let (sum_dim, daily_clause, daily_params): (&str, String, Vec<rusqlite::types::Value>) =
                if dim == Dimension::Host {
                    if domain_grouping && !is_ip {
                        (
                            "source_ip",
                            "(secondary_label = ? OR secondary_label LIKE ?)".into(),
                            vec![
                                primary_label.to_string().into(),
                                format!("%.{}", primary_label).into(),
                            ],
                        )
                    } else {
                        (
                            "source_ip",
                            "secondary_label = ?".into(),
                            vec![primary_label.to_string().into()],
                        )
                    }
                } else {
                    (
                        dim.summary_parts().0,
                        "label = ?".into(),
                        vec![primary_label.to_string().into()],
                    )
                };

            for p in self.query_trend_daily(
                backend_id,
                sum_dim,
                Some((&daily_clause, &daily_params)),
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(effective_start);
            if tail_start <= end_ms {
                for p in self.query_trend_buckets(
                    backend_id,
                    Some((&bucket_clause, &bucket_params)),
                    tail_start,
                    end_ms,
                    bucket_ms,
                    dns_filter,
                    exclude_direct,
                )? {
                    merge_trend(&mut map, p);
                }
            }
        } else {
            for p in self.query_trend_buckets(
                backend_id,
                Some((&bucket_clause, &bucket_params)),
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }
        }

        for e in buffer {
            if !entry_matches_common(
                e,
                backend_id,
                effective_start,
                end_ms,
                dns_filter,
                exclude_direct,
            ) {
                continue;
            }
            let matches_primary = if dim == Dimension::Host && domain_grouping && !is_ip {
                e.host == primary_label || e.host.ends_with(&format!(".{primary_label}"))
            } else {
                entry_dim_value(e, dim) == primary_label
            };
            if !matches_primary {
                continue;
            }
            let ts = (e.bucket_start / bucket_ms) * bucket_ms;
            merge_trend(
                &mut map,
                TrendPoint {
                    timestamp: ts,
                    upload: e.upload,
                    download: e.download,
                },
            );
        }

        Ok(finalize_trend_points(
            map,
            effective_start,
            end_ms,
            bucket_ms,
        ))
    }

    pub fn query_flow_edges(
        &self,
        backend_id: Option<i64>,
        kind: FlowKind,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<FlowEdge>> {
        let (bucket_src, bucket_dst, sum_dim, targets_host) = match kind {
            FlowKind::ProcessToOutbound => ("process", "outbound", "process_outbound", false),
            FlowKind::RuleToOutbound => ("rule_group", "outbound", "rule_outbound", false),
            FlowKind::ProcessToHost => ("process", "host", "process", true),
            FlowKind::OutboundToHost => ("outbound", "host", "outbound", true),
        };

        let mut merged: HashMap<(String, String), FlowEdge> = HashMap::new();
        let merge_edge = |map: &mut HashMap<(String, String), FlowEdge>,
                          mut src: String,
                          mut dst: String,
                          up: i64,
                          down: i64| {
            if src.is_empty() || dst.is_empty() {
                return;
            }
            if kind == FlowKind::RuleToOutbound && src == mihomo::UNKNOWN_RULE_GROUP {
                return;
            }
            if targets_host && domain_grouping {
                dst = mihomo::normalize_host(&dst);
            }
            src = src.trim().to_string();
            dst = dst.trim().to_string();
            if src.is_empty() || dst.is_empty() {
                return;
            }
            let entry = map.entry((src.clone(), dst.clone())).or_insert(FlowEdge {
                source: src,
                target: dst,
                upload: 0,
                download: 0,
                total: 0,
            });
            entry.upload += up;
            entry.download += down;
            entry.total += up + down;
        };

        if use_summary {
            let conn = self.conn.lock();
            let mut where_parts = vec![
                "dimension = ?".to_string(),
                "day_end > ?".to_string(),
                "day_start <= ?".to_string(),
            ];
            let mut vals: Vec<rusqlite::types::Value> =
                vec![sum_dim.to_string().into(), start_ms.into(), end_ms.into()];
            append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
            if exclude_direct {
                where_parts.push("is_direct = 0".into());
            }
            let sql = format!(
                "SELECT label, secondary_label, COALESCE(SUM(upload),0), COALESCE(SUM(download),0)
                 FROM traffic_daily WHERE {} GROUP BY label, secondary_label",
                where_parts.join(" AND ")
            );
            let mut stmt = conn.prepare(&sql)?;
            let rows = stmt.query_map(params_from_iter(vals), |r| {
                Ok((
                    r.get::<_, String>(0)?,
                    r.get::<_, String>(1)?,
                    r.get::<_, i64>(2)?,
                    r.get::<_, i64>(3)?,
                ))
            })?;
            for row in rows {
                let (s, t, u, d) = row?;
                merge_edge(&mut merged, s, t, u, d);
            }
            drop(stmt);
            drop(conn);

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(start_ms);
            if tail_start <= end_ms {
                for (s, t, u, d) in self.query_bucket_pairs(
                    backend_id,
                    bucket_src,
                    bucket_dst,
                    tail_start,
                    end_ms,
                    dns_filter,
                    exclude_direct,
                )? {
                    merge_edge(&mut merged, s, t, u, d);
                }
            }
        } else {
            for (s, t, u, d) in self.query_bucket_pairs(
                backend_id,
                bucket_src,
                bucket_dst,
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_edge(&mut merged, s, t, u, d);
            }
        }

        for e in buffer {
            if !entry_matches_common(e, backend_id, start_ms, end_ms, dns_filter, exclude_direct) {
                continue;
            }
            let (s, t) = match kind {
                FlowKind::ProcessToOutbound => (e.process.clone(), e.outbound.clone()),
                FlowKind::RuleToOutbound => (e.rule_group.clone(), e.outbound.clone()),
                FlowKind::ProcessToHost => (e.process.clone(), e.host.clone()),
                FlowKind::OutboundToHost => (e.outbound.clone(), e.host.clone()),
            };
            merge_edge(&mut merged, s, t, e.upload, e.download);
        }

        let mut list: Vec<FlowEdge> = merged.into_values().collect();
        list.sort_by(|a, b| {
            b.total
                .cmp(&a.total)
                .then_with(|| a.source.cmp(&b.source))
                .then_with(|| a.target.cmp(&b.target))
        });
        Ok(list)
    }

    fn query_bucket_pairs(
        &self,
        backend_id: Option<i64>,
        src_col: &str,
        dst_col: &str,
        start_ms: i64,
        end_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<(String, String, i64, i64)>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "bucket_end > ?".to_string(),
            "bucket_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![start_ms.into(), end_ms.into()];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push(SQL_BUCKET_NOT_DIRECT.into());
        }
        let sql = format!(
            "SELECT {src_col}, {dst_col}, COALESCE(SUM(upload),0), COALESCE(SUM(download),0)
             FROM traffic_buckets WHERE {} GROUP BY {src_col}, {dst_col}",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok((r.get(0)?, r.get(1)?, r.get(2)?, r.get(3)?))
        })?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    fn query_trend_daily(
        &self,
        backend_id: Option<i64>,
        dimension: &str,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<TrendPoint>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "dimension = ?".to_string(),
            "day_end > ?".to_string(),
            "day_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![
            bucket_ms.into(),
            bucket_ms.into(),
            dimension.to_string().into(),
            start_ms.into(),
            end_ms.into(),
        ];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push("is_direct = 0".into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT ((day_start / ?) * ?) AS b, COALESCE(SUM(upload), 0), COALESCE(SUM(download), 0)
             FROM traffic_daily WHERE {} GROUP BY b ORDER BY b ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(TrendPoint {
                timestamp: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
            })
        })?;
        let mut pts = Vec::new();
        for row in rows {
            pts.push(row?);
        }
        Ok(pts)
    }

    fn query_trend_buckets(
        &self,
        backend_id: Option<i64>,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<TrendPoint>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "bucket_end > ?".to_string(),
            "bucket_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![
            bucket_ms.into(),
            bucket_ms.into(),
            start_ms.into(),
            end_ms.into(),
        ];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push(SQL_BUCKET_NOT_DIRECT.into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT ((bucket_start / ?) * ?) AS b, COALESCE(SUM(upload), 0), COALESCE(SUM(download), 0)
             FROM traffic_buckets WHERE {} GROUP BY b ORDER BY b ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(TrendPoint {
                timestamp: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
            })
        })?;
        let mut pts = Vec::new();
        for row in rows {
            pts.push(row?);
        }
        Ok(pts)
    }

    fn earliest_ts(&self, backend_id: Option<i64>, buffer: &[TrafficBucketEntry]) -> Result<i64> {
        let mut min_ts = 0i64;
        let mut update = |v: i64| {
            if v > 0 && (min_ts == 0 || v < min_ts) {
                min_ts = v;
            }
        };
        let conn = self.conn.lock();
        let sum_min: Option<i64> = if let Some(bid) = backend_id {
            conn.query_row(
                "SELECT MIN(day_start) FROM traffic_daily WHERE backend_id = ?1",
                params![bid],
                |r| r.get(0),
            )?
        } else {
            conn.query_row("SELECT MIN(day_start) FROM traffic_daily", [], |r| r.get(0))?
        };
        if let Some(v) = sum_min {
            update(v);
        }
        let det_min: Option<i64> = if let Some(bid) = backend_id {
            conn.query_row(
                "SELECT MIN(bucket_start) FROM traffic_buckets WHERE backend_id = ?1",
                params![bid],
                |r| r.get(0),
            )?
        } else {
            conn.query_row("SELECT MIN(bucket_start) FROM traffic_buckets", [], |r| {
                r.get(0)
            })?
        };
        if let Some(v) = det_min {
            update(v);
        }
        for e in buffer {
            if backend_id.is_none() || backend_id == Some(e.backend_id) {
                update(e.bucket_start);
            }
        }
        Ok(min_ts)
    }

    fn query_buckets_table(
        &self,
        backend_id: Option<i64>,
        group_col: &str,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<AggregatedRow>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "bucket_end > ?".to_string(),
            "bucket_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![start_ms.into(), end_ms.into()];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push(SQL_BUCKET_NOT_DIRECT.into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT {group_col}, COALESCE(SUM(upload),0), COALESCE(SUM(download),0),
                    COALESCE(SUM(upload + download),0), COALESCE(SUM(hit_count),0)
             FROM traffic_buckets
             WHERE {}
             GROUP BY {group_col}
             ORDER BY 4 DESC, 1 ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(AggregatedRow {
                label: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
                total: r.get(3)?,
                count: r.get(4)?,
            })
        })?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }

    fn query_daily_table(
        &self,
        backend_id: Option<i64>,
        dim: &str,
        label_col: &str,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<AggregatedRow>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "dimension = ?".to_string(),
            "day_end > ?".to_string(),
            "day_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> =
            vec![dim.to_string().into(), start_ms.into(), end_ms.into()];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push("is_direct = 0".into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT {label_col}, COALESCE(SUM(upload),0), COALESCE(SUM(download),0),
                    COALESCE(SUM(upload + download),0), COALESCE(SUM(hit_count),0)
             FROM traffic_daily
             WHERE {}
             GROUP BY {label_col}
             ORDER BY 4 DESC, 1 ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(AggregatedRow {
                label: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
                total: r.get(3)?,
                count: r.get(4)?,
            })
        })?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }
}

const SQL_BUCKET_NOT_DIRECT: &str =
    "NOT (UPPER(outbound) = 'DIRECT' OR LOWER(chains_json) LIKE '%\"direct\"%')";

fn entry_is_direct(e: &TrafficBucketEntry) -> bool {
    e.outbound.eq_ignore_ascii_case(mihomo::DIRECT_OUTBOUND)
        || e.chains_json.to_ascii_lowercase().contains("\"direct\"")
}

fn sort_rows_by(rows: &mut [AggregatedRow], sort_by: SortBy) {
    rows.sort_by(|a, b| {
        sort_by
            .value(b)
            .cmp(&sort_by.value(a))
            .then_with(|| b.total.cmp(&a.total))
            .then_with(|| a.label.cmp(&b.label))
    });
}

fn append_backend_and_dns(
    where_parts: &mut Vec<String>,
    vals: &mut Vec<rusqlite::types::Value>,
    backend_id: Option<i64>,
    dns_filter: &str,
) {
    if let Some(bid) = backend_id
        && bid > 0
    {
        where_parts.push("backend_id = ?".into());
        vals.push(bid.into());
    }
    match dns_filter.trim().to_ascii_lowercase().as_str() {
        "" | "all" => {}
        DNS_MODE_FAKE_IP => {
            where_parts.push("dns_mode IN (?, ?)".into());
            vals.push(DNS_MODE_FAKE_IP.to_string().into());
            vals.push(DNS_MODE_FAKE_IP_UNRESOLVED.to_string().into());
        }
        other => {
            where_parts.push("dns_mode = ?".into());
            vals.push(other.to_string().into());
        }
    }
}

fn entry_matches_common(
    e: &TrafficBucketEntry,
    backend_id: Option<i64>,
    start_ms: i64,
    end_ms: i64,
    dns_filter: &str,
    exclude_direct: bool,
) -> bool {
    if let Some(bid) = backend_id
        && bid > 0
        && e.backend_id != bid
    {
        return false;
    }
    if !(e.bucket_end > start_ms && e.bucket_start <= end_ms) {
        return false;
    }
    if exclude_direct && entry_is_direct(e) {
        return false;
    }
    match dns_filter.trim().to_ascii_lowercase().as_str() {
        "" | "all" => true,
        DNS_MODE_FAKE_IP => mihomo::is_fake_ip_mode(&e.dns_mode),
        other => e.dns_mode == other,
    }
}

fn entry_dim_value(e: &TrafficBucketEntry, dim: Dimension) -> String {
    match dim {
        Dimension::Process => e.process.clone(),
        Dimension::Host => e.host.clone(),
        Dimension::Outbound => e.outbound.clone(),
        Dimension::Rule => e.rule_group.clone(),
        Dimension::SourceIp => e.source_ip.clone(),
        Dimension::DnsMode => e.dns_mode.clone(),
    }
}

fn merge_one(
    map: &mut HashMap<String, AggregatedRow>,
    label: String,
    upload: i64,
    download: i64,
    count: i64,
) {
    let entry = map.entry(label.clone()).or_insert(AggregatedRow {
        label,
        upload: 0,
        download: 0,
        total: 0,
        count: 0,
    });
    entry.upload += upload;
    entry.download += download;
    entry.total += upload + download;
    entry.count += count;
}

fn merge_rows(map: &mut HashMap<String, AggregatedRow>, rows: Vec<AggregatedRow>) {
    for r in rows {
        merge_one(map, r.label, r.upload, r.download, r.count);
    }
}

fn sort_rows(map: HashMap<String, AggregatedRow>) -> Vec<AggregatedRow> {
    let mut list: Vec<AggregatedRow> = map.into_values().collect();
    list.sort_by(|a, b| b.total.cmp(&a.total).then_with(|| a.label.cmp(&b.label)));
    list
}

fn group_hosts(rows: Vec<AggregatedRow>) -> Vec<AggregatedRow> {
    let mut map: HashMap<String, AggregatedRow> = HashMap::new();
    for r in rows {
        let key = mihomo::normalize_host(&r.label);
        merge_one(&mut map, key, r.upload, r.download, r.count);
    }
    sort_rows(map)
}

fn merge_trend(map: &mut HashMap<i64, TrendPoint>, p: TrendPoint) {
    let entry = map.entry(p.timestamp).or_insert(TrendPoint {
        timestamp: p.timestamp,
        upload: 0,
        download: 0,
    });
    entry.upload += p.upload;
    entry.download += p.download;
}

fn finalize_trend_points(
    mut map: HashMap<i64, TrendPoint>,
    effective_start: i64,
    end_ms: i64,
    bucket_ms: i64,
) -> Vec<TrendPoint> {
    let aligned_start = (effective_start / bucket_ms) * bucket_ms;
    let mut points = Vec::new();
    let mut t = aligned_start;
    while t <= end_ms {
        points.push(map.remove(&t).unwrap_or(TrendPoint {
            timestamp: t,
            upload: 0,
            download: 0,
        }));
        t += bucket_ms;
    }
    points
}

/// Parse optional `YYYY-MM-DD` local calendar dates into inclusive UTC millisecond bounds.
pub fn parse_date_range_ms(start_str: &str, end_str: &str) -> Result<(Option<i64>, Option<i64>)> {
    use chrono::{Local, NaiveDate, TimeZone};

    let parse_start = |raw: &str| -> Result<Option<i64>> {
        let t = raw.trim();
        if t.is_empty() {
            return Ok(None);
        }
        let d = NaiveDate::parse_from_str(t, "%Y-%m-%d")
            .with_context(|| format!("Invalid start date '{t}' (expected YYYY-MM-DD)"))?;
        let dt = d
            .and_hms_opt(0, 0, 0)
            .ok_or_else(|| anyhow!("Invalid start time"))?;
        let local = Local
            .from_local_datetime(&dt)
            .earliest()
            .ok_or_else(|| anyhow!("Cannot resolve local start date"))?;
        Ok(Some(local.timestamp_millis()))
    };

    let parse_end = |raw: &str| -> Result<Option<i64>> {
        let t = raw.trim();
        if t.is_empty() {
            return Ok(None);
        }
        let d = NaiveDate::parse_from_str(t, "%Y-%m-%d")
            .with_context(|| format!("Invalid end date '{t}' (expected YYYY-MM-DD)"))?;
        let dt = d
            .and_hms_milli_opt(23, 59, 59, 999)
            .ok_or_else(|| anyhow!("Invalid end time"))?;
        let local = Local
            .from_local_datetime(&dt)
            .latest()
            .ok_or_else(|| anyhow!("Cannot resolve local end date"))?;
        Ok(Some(local.timestamp_millis()))
    };

    let start = parse_start(start_str)?;
    let end = parse_end(end_str)?;
    if let (Some(s), Some(e)) = (start, end)
        && s > e
    {
        return Err(anyhow!("Start date must be on or before end date"));
    }
    Ok((start, end))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn storage_flush_and_aggregate_query() {
        let db = Storage::open_in_memory().expect("open in-memory db");
        let b = db
            .upsert_managed_backend("Local Mihomo", "http://127.0.0.1:9090", "")
            .expect("upsert managed");
        let ts = 1_700_000_000_000i64;
        db.flush_buckets(&[
            TrafficBucketEntry {
                backend_id: b.id,
                bucket_start: ts,
                bucket_end: ts + 60_000,
                source_ip: "127.0.0.1".into(),
                host: "api.github.com".into(),
                destination_ip: "140.82.112.4".into(),
                process: "git.exe".into(),
                outbound: "HK-01".into(),
                chains_json: r#"["HK-01","Proxy"]"#.into(),
                rule_group: "domain-suffix:github.com".into(),
                dns_mode: DNS_MODE_FAKE_IP.into(),
                network: "tcp".into(),
                upload: 1000,
                download: 5000,
                hit_count: 3,
            },
            TrafficBucketEntry {
                backend_id: b.id,
                bucket_start: ts,
                bucket_end: ts + 60_000,
                source_ip: "127.0.0.1".into(),
                host: "raw.github.com".into(),
                destination_ip: "140.82.112.5".into(),
                process: "git.exe".into(),
                outbound: "HK-01".into(),
                chains_json: r#"["HK-01","Proxy"]"#.into(),
                rule_group: "domain-suffix:github.com".into(),
                dns_mode: DNS_MODE_FAKE_IP.into(),
                network: "tcp".into(),
                upload: 200,
                download: 800,
                hit_count: 1,
            },
        ])
        .expect("flush");

        let hosts = db
            .query_aggregate(
                Some(b.id),
                Dimension::Host,
                ts - 1,
                ts + 120_000,
                false,
                "",
                true,
                false,
                &[],
            )
            .expect("query host");
        assert_eq!(hosts.len(), 1);
        assert_eq!(hosts[0].label, "github.com");
        assert_eq!(hosts[0].total, 7000);

        let ov = db
            .query_overview(Some(b.id), ts - 1, ts + 120_000, false, true, false, &[])
            .expect("overview");
        assert_eq!(ov.total_bytes, 7000);
        assert_eq!(ov.fake_ip_bytes, 7000);
        assert!((ov.fake_ip_ratio - 1.0).abs() < 1e-6);

        let (del_d, _) = db
            .clear_traffic_range(Some(b.id), Some(ts - 1), Some(ts + 120_000))
            .expect("clear range");
        assert_eq!(del_d, 2);

        let after = db
            .query_overview(Some(b.id), ts - 1, ts + 120_000, false, true, false, &[])
            .expect("overview after clear");
        assert_eq!(after.total_bytes, 0);

        let (s_ms, e_ms) = parse_date_range_ms("2026-01-01", "2026-01-31").expect("parse range");
        assert!(s_ms.unwrap() < e_ms.unwrap());
    }

    #[test]
    fn exclude_direct_filters_detail_daily_and_buffer() {
        let db = Storage::open_in_memory().expect("open in-memory db");
        let b = db
            .upsert_managed_backend("Local Mihomo", "http://127.0.0.1:9090", "")
            .expect("upsert managed");
        let day0 = 1_700_006_400_000i64 - (1_700_006_400_000i64 % DAILY_BUCKET_MS);
        db.flush_buckets(&[
            TrafficBucketEntry {
                backend_id: b.id,
                bucket_start: day0 + 60_000,
                bucket_end: day0 + 120_000,
                source_ip: "127.0.0.1".into(),
                host: "proxy.example.com".into(),
                destination_ip: "1.1.1.1".into(),
                process: "chrome.exe".into(),
                outbound: "HK-01".into(),
                chains_json: r#"["HK-01","Proxy"]"#.into(),
                rule_group: "match".into(),
                dns_mode: DNS_MODE_FAKE_IP.into(),
                network: "tcp".into(),
                upload: 100,
                download: 900,
                hit_count: 1,
            },
            TrafficBucketEntry {
                backend_id: b.id,
                bucket_start: day0 + 60_000,
                bucket_end: day0 + 120_000,
                source_ip: "127.0.0.1".into(),
                host: "direct.local".into(),
                destination_ip: "192.168.1.1".into(),
                process: "curl.exe".into(),
                outbound: "DIRECT".into(),
                chains_json: r#"["DIRECT"]"#.into(),
                rule_group: "geoip:private".into(),
                dns_mode: mihomo::DNS_MODE_NORMAL.into(),
                network: "tcp".into(),
                upload: 200,
                download: 800,
                hit_count: 1,
            },
        ])
        .expect("flush");
        db.backfill_daily_summary(day0 + DAILY_BUCKET_MS + 1)
            .expect("backfill");

        let buf = [TrafficBucketEntry {
            backend_id: b.id,
            bucket_start: day0 + DAILY_BUCKET_MS + 60_000,
            bucket_end: day0 + DAILY_BUCKET_MS + 120_000,
            source_ip: "127.0.0.1".into(),
            host: "buf-direct.local".into(),
            destination_ip: "10.0.0.1".into(),
            process: "ping.exe".into(),
            outbound: "DIRECT".into(),
            chains_json: r#"["DIRECT"]"#.into(),
            rule_group: "direct".into(),
            dns_mode: mihomo::DNS_MODE_NORMAL.into(),
            network: "tcp".into(),
            upload: 50,
            download: 50,
            hit_count: 1,
        }];

        // Detail query
        let all_det = db
            .query_aggregate(
                Some(b.id),
                Dimension::Outbound,
                day0,
                day0 + DAILY_BUCKET_MS * 2,
                false,
                "",
                false,
                false,
                &buf,
            )
            .expect("all detail");
        assert_eq!(all_det.len(), 2);

        let no_direct_det = db
            .query_aggregate(
                Some(b.id),
                Dimension::Outbound,
                day0,
                day0 + DAILY_BUCKET_MS * 2,
                false,
                "",
                false,
                true,
                &buf,
            )
            .expect("no direct detail");
        assert_eq!(no_direct_det.len(), 1);
        assert_eq!(no_direct_det[0].label, "HK-01");

        // Summary query
        let sum_no_direct = db
            .query_overview_trend_snapshot(
                Some(b.id),
                day0,
                day0 + DAILY_BUCKET_MS * 2,
                DAILY_BUCKET_MS,
                true,
                "",
                Dimension::Outbound,
                false,
                true,
                &buf,
            )
            .expect("summary snapshot");
        assert_eq!(sum_no_direct.overview.total_bytes, 1000);
        assert_eq!(sum_no_direct.breakdown_rows.len(), 1);
        assert_eq!(sum_no_direct.breakdown_rows[0].label, "HK-01");
    }

    #[test]
    fn migrates_legacy_traffic_daily_without_is_direct() {
        let mut conn = Connection::open_in_memory().expect("open mem");
        conn.execute_batch(
            r#"
            CREATE TABLE backends (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                name TEXT NOT NULL,
                url TEXT NOT NULL,
                secret TEXT NOT NULL DEFAULT '',
                enabled INTEGER NOT NULL DEFAULT 1,
                is_managed INTEGER NOT NULL DEFAULT 0,
                created_at INTEGER NOT NULL,
                updated_at INTEGER NOT NULL
            );
            INSERT INTO backends (id, name, url, created_at, updated_at) VALUES (1, 'b', 'http://127.0.0.1:9090', 0, 0);
            CREATE TABLE traffic_buckets (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                backend_id INTEGER NOT NULL,
                bucket_start INTEGER NOT NULL,
                bucket_end INTEGER NOT NULL,
                source_ip TEXT NOT NULL,
                host TEXT NOT NULL,
                destination_ip TEXT NOT NULL,
                process TEXT NOT NULL,
                outbound TEXT NOT NULL,
                chains_json TEXT NOT NULL,
                rule_group TEXT NOT NULL,
                dns_mode TEXT NOT NULL,
                network TEXT NOT NULL,
                upload INTEGER NOT NULL DEFAULT 0,
                download INTEGER NOT NULL DEFAULT 0,
                hit_count INTEGER NOT NULL DEFAULT 1
            );
            CREATE TABLE traffic_daily (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
                day_start INTEGER NOT NULL,
                day_end INTEGER NOT NULL,
                dimension TEXT NOT NULL,
                label TEXT NOT NULL,
                secondary_label TEXT NOT NULL DEFAULT '',
                dns_mode TEXT NOT NULL,
                upload INTEGER NOT NULL DEFAULT 0,
                download INTEGER NOT NULL DEFAULT 0,
                hit_count INTEGER NOT NULL DEFAULT 0,
                UNIQUE(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode)
            );
            INSERT INTO traffic_daily (backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, upload, download, hit_count)
            VALUES (1, 0, 86400000, 'outbound', 'DIRECT', 'a.com', 'normal', 10, 20, 1);
            "#,
        )
        .expect("setup legacy");

        Storage::migrate_traffic_daily_if_needed(&mut conn).expect("migrate");
        let storage = Storage {
            conn: Arc::new(Mutex::new(conn)),
            db_path: None,
        };
        let rows = storage
            .query_aggregate(
                Some(1),
                Dimension::Outbound,
                0,
                DAILY_BUCKET_MS,
                true,
                "",
                false,
                true,
                &[],
            )
            .expect("query migrated");
        assert!(rows.is_empty());
        let rows_all = storage
            .query_aggregate(
                Some(1),
                Dimension::Outbound,
                0,
                DAILY_BUCKET_MS,
                true,
                "",
                false,
                false,
                &[],
            )
            .expect("query migrated all");
        assert_eq!(rows_all.len(), 1);
        assert_eq!(rows_all[0].total, 30);
    }

    #[test]
    fn sqlite_app_config_round_trip() {
        let db = Storage::open_in_memory().expect("in-memory db");
        assert!(db.load_app_config().expect("load empty").is_none());

        let mut cfg = crate::config::AppConfig::default();
        cfg.core.path = "mihomo.exe".into();
        cfg.ui.ui_density = crate::config::UiDensity::Standard;
        cfg.ui.theme = crate::config::ThemeSetting::Dark;
        db.save_app_config(&cfg).expect("save app config");

        let loaded = db
            .load_app_config()
            .expect("load saved")
            .expect("config present");
        assert_eq!(loaded, cfg);
        db.shrink_memory();
    }

    #[test]
    fn entity_trend_substats_target_and_flow_edges_work() {
        let db = Storage::open_in_memory().expect("open in-memory db");
        let b = db
            .upsert_managed_backend("Local Mihomo", "http://127.0.0.1:9090", "")
            .expect("upsert managed");
        let day0 = 1_700_006_400_000i64 - (1_700_006_400_000i64 % DAILY_BUCKET_MS);
        db.flush_buckets(&[
            TrafficBucketEntry {
                backend_id: b.id,
                bucket_start: day0 + 60_000,
                bucket_end: day0 + 120_000,
                source_ip: "127.0.0.1".into(),
                host: "api.github.com".into(),
                destination_ip: "140.82.112.4".into(),
                process: "git.exe".into(),
                outbound: "HK-01".into(),
                chains_json: r#"["HK-01"]"#.into(),
                rule_group: "domain:github.com".into(),
                dns_mode: DNS_MODE_FAKE_IP.into(),
                network: "tcp".into(),
                upload: 100,
                download: 900,
                hit_count: 2,
            },
            TrafficBucketEntry {
                backend_id: b.id,
                bucket_start: day0 + 120_000,
                bucket_end: day0 + 180_000,
                source_ip: "127.0.0.1".into(),
                host: "www.google.com".into(),
                destination_ip: "142.250.1.1".into(),
                process: "chrome.exe".into(),
                outbound: "US-01".into(),
                chains_json: r#"["US-01"]"#.into(),
                rule_group: "match".into(),
                dns_mode: DNS_MODE_FAKE_IP.into(),
                network: "tcp".into(),
                upload: 200,
                download: 300,
                hit_count: 1,
            },
        ])
        .expect("flush");
        db.backfill_daily_summary(day0 + DAILY_BUCKET_MS + 1)
            .expect("backfill");

        // Detail entity trend for git.exe
        let et = db
            .query_entity_trend(
                Some(b.id),
                Dimension::Process,
                "git.exe",
                day0,
                day0 + 300_000,
                60_000,
                false,
                "",
                true,
                false,
                &[],
            )
            .expect("entity trend");
        assert_eq!(et.iter().map(|p| p.upload + p.download).sum::<i64>(), 1000);

        // Cross-dimension substats target: Process -> Outbound in summary mode
        let sub_out = db
            .query_substats(
                Some(b.id),
                Dimension::Process,
                "git.exe",
                Some(Dimension::Outbound),
                day0,
                day0 + DAILY_BUCKET_MS,
                true,
                "",
                true,
                false,
                &[],
            )
            .expect("substats outbound");
        assert_eq!(sub_out.len(), 1);
        assert_eq!(sub_out[0].label, "HK-01");
        assert_eq!(sub_out[0].total, 1000);

        // Flow edges Process -> Outbound in summary mode
        let flows = db
            .query_flow_edges(
                Some(b.id),
                FlowKind::ProcessToOutbound,
                day0,
                day0 + DAILY_BUCKET_MS,
                true,
                "",
                true,
                false,
                &[],
            )
            .expect("flow edges");
        assert_eq!(flows.len(), 2);
        assert_eq!(flows[0].source, "git.exe");
        assert_eq!(flows[0].target, "HK-01");
    }
}
