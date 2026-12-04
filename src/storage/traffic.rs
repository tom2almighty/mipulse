use super::{DAILY_BUCKET_MS, Storage, StorageStats, TrafficBucketEntry};
use anyhow::{Result, anyhow};
use rusqlite::{OptionalExtension, params};
use std::path::PathBuf;

impl Storage {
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

    pub fn summary_covered_end(&self) -> Result<i64> {
        let conn = self.conn.lock();
        let v: Option<i64> = conn
            .query_row("SELECT MAX(day_end) FROM traffic_daily", [], |r| r.get(0))
            .optional()?
            .flatten();
        Ok(v.unwrap_or(0))
    }
}
