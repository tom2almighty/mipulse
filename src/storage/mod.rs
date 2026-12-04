#![allow(dead_code, clippy::too_many_arguments)]

mod query;
mod schema;
#[cfg(test)]
mod tests;
mod traffic;

pub use query::parse_date_range_ms;

use anyhow::{Context, Result};
use parking_lot::Mutex;
use rusqlite::Connection;
use serde::{Deserialize, Serialize};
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
    pub(super) conn: Arc<Mutex<Connection>>,
    pub(super) db_path: Option<PathBuf>,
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

    /// Ask SQLite to release unused page cache memory when running headless in tray.
    pub fn shrink_memory(&self) {
        let conn = self.conn.lock();
        let _ = conn.execute_batch("PRAGMA shrink_memory;");
    }
}
