use super::{BackendRecord, Storage};
use anyhow::{Context, Result, anyhow};
use rusqlite::{Connection, OptionalExtension, params};

impl Storage {
    pub(super) fn init_schema(&self) -> Result<()> {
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

    pub(super) fn migrate_traffic_daily_if_needed(conn: &mut Connection) -> Result<()> {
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
}
