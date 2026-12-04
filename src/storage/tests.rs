use super::*;
use crate::mihomo::DNS_MODE_FAKE_IP;
use parking_lot::Mutex;
use rusqlite::Connection;
use std::sync::Arc;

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
            dns_mode: crate::mihomo::DNS_MODE_NORMAL.into(),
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
        dns_mode: crate::mihomo::DNS_MODE_NORMAL.into(),
        network: "tcp".into(),
        upload: 50,
        download: 50,
        hit_count: 1,
    }];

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
