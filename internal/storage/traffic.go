package storage

import (
	"database/sql"
	"errors"
	"os"
)

func (s *Storage) FlushBuckets(entries []TrafficBucketEntry) error {
	if len(entries) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
		INSERT INTO traffic_buckets (
			backend_id, bucket_start, bucket_end,
			source_ip, host, destination_ip, process,
			outbound, chains_json, rule_group, dns_mode, network,
			upload, download, hit_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(backend_id, bucket_start, bucket_end, source_ip, host, destination_ip, process, outbound, chains_json, rule_group, dns_mode, network)
		DO UPDATE SET
			upload = upload + excluded.upload,
			download = download + excluded.download,
			hit_count = hit_count + excluded.hit_count
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range entries {
		if _, err := stmt.Exec(
			e.BackendID, e.BucketStart, e.BucketEnd,
			e.SourceIP, e.Host, e.DestinationIP, e.Process,
			e.Outbound, e.ChainsJSON, e.RuleGroup, e.DNSMode, e.Network,
			e.Upload, e.Download, e.HitCount,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Storage) BackfillDailySummary(beforeMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var startMs int64
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(day_end), 0) FROM traffic_daily`).Scan(&startMs); err != nil {
		return err
	}
	endExclusive := (beforeMs / DailyBucketMs) * DailyBucketMs
	if startMs >= endExclusive {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	const directExpr = `CASE WHEN UPPER(outbound) = 'DIRECT' OR LOWER(chains_json) LIKE '%"direct"%' THEN 1 ELSE 0 END`

	dims := []struct {
		dimension     string
		labelExpr     string
		secondaryExpr string
	}{
		{"process", "process", "host"},
		{"source_ip", "source_ip", "host"},
		{"outbound", "outbound", "host"},
		{"rule", "rule_group", "host"},
		{"process_outbound", "process", "outbound"},
		{"rule_outbound", "rule_group", "outbound"},
		{"dns_mode", "dns_mode", "host"},
		{"total", "'total'", "''"},
	}

	for _, d := range dims {
		q := `
			INSERT INTO traffic_daily (
				backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct, upload, download, hit_count
			)
			SELECT
				backend_id,
				(bucket_start / 86400000) * 86400000 AS d_start,
				((bucket_start / 86400000) * 86400000) + 86400000 AS d_end,
				'` + d.dimension + `',
				` + d.labelExpr + `,
				` + d.secondaryExpr + `,
				dns_mode,
				` + directExpr + ` AS is_dir,
				SUM(upload),
				SUM(download),
				SUM(hit_count)
			FROM traffic_buckets
			WHERE bucket_start >= ? AND bucket_start < ?
			GROUP BY backend_id, d_start, ` + d.labelExpr + `, ` + d.secondaryExpr + `, dns_mode, is_dir
			ON CONFLICT(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct)
			DO UPDATE SET
				upload = excluded.upload,
				download = excluded.download,
				hit_count = excluded.hit_count
		`
		if _, err := tx.Exec(q, startMs, endExclusive); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Storage) CleanupExpiredDetails(nowMs int64, retentionDays uint32) (int64, error) {
	days := int64(retentionDays)
	if days < 1 {
		days = 1
	} else if days > 365 {
		days = 365
	}
	cutoff := nowMs - days*DailyBucketMs

	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM traffic_buckets WHERE bucket_end < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return affected, nil
}

func (s *Storage) WalCheckpointPassive() {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(PASSIVE);")
}

func (s *Storage) fileDiskSizesLocked() (dbSize int64, walSize int64, total int64) {
	if fi, err := os.Stat(s.dbPath); err == nil {
		dbSize = fi.Size()
	}
	if fi, err := os.Stat(s.dbPath + "-wal"); err == nil {
		walSize = fi.Size()
	}
	var shmSize int64
	if fi, err := os.Stat(s.dbPath + "-shm"); err == nil {
		shmSize = fi.Size()
	}
	return dbSize, walSize, dbSize + walSize + shmSize
}

func (s *Storage) Vacuum() (beforeBytes int64, afterBytes int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _, beforeBytes = s.fileDiskSizesLocked()
	if _, err = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
		return beforeBytes, beforeBytes, err
	}
	if _, err = s.db.Exec("VACUUM;"); err != nil {
		return beforeBytes, beforeBytes, err
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	_, _, afterBytes = s.fileDiskSizesLocked()
	return beforeBytes, afterBytes, nil
}

func (s *Storage) ClearTraffic(backendID *int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if backendID != nil && *backendID > 0 {
		if _, err := tx.Exec(`DELETE FROM traffic_buckets WHERE backend_id = ?`, *backendID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM traffic_daily WHERE backend_id = ?`, *backendID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(`DELETE FROM traffic_buckets`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM traffic_daily`); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return nil
}

func (s *Storage) ClearTrafficRange(backendID *int64, startMs, endMs *int64) (detailDeleted, dailyDeleted int64, err error) {
	if startMs == nil && endMs == nil {
		return 0, 0, errors.New("at least one date bound is required")
	}
	if startMs != nil && endMs != nil && *startMs > *endMs {
		return 0, 0, errors.New("start date must be <= end date")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	buildDelete := func(table, startCol, endCol string) (string, []any) {
		q := "DELETE FROM " + table + " WHERE 1=1"
		var args []any
		if backendID != nil && *backendID > 0 {
			q += " AND backend_id = ?"
			args = append(args, *backendID)
		}
		if startMs != nil {
			q += " AND " + endCol + " >= ?"
			args = append(args, *startMs)
		}
		if endMs != nil {
			q += " AND " + startCol + " <= ?"
			args = append(args, *endMs)
		}
		return q, args
	}

	q1, a1 := buildDelete("traffic_buckets", "bucket_start", "bucket_end")
	r1, err := tx.Exec(q1, a1...)
	if err != nil {
		return 0, 0, err
	}
	detailDeleted, _ = r1.RowsAffected()

	q2, a2 := buildDelete("traffic_daily", "day_start", "day_end")
	r2, err := tx.Exec(q2, a2...)
	if err != nil {
		return 0, 0, err
	}
	dailyDeleted, _ = r2.RowsAffected()

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return detailDeleted, dailyDeleted, nil
}

func (s *Storage) StorageStats() (StorageStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dbSize, walSize, _ := s.fileDiskSizesLocked()
	stats := StorageStats{
		DBSizeBytes:  dbSize,
		WALSizeBytes: walSize,
	}

	_ = s.db.QueryRow(`SELECT COUNT(*) FROM traffic_buckets`).Scan(&stats.DetailRowCount)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM traffic_daily`).Scan(&stats.SummaryRowCount)

	var od, osum, nd, nsum sql.NullInt64
	_ = s.db.QueryRow(`SELECT MIN(bucket_start), MAX(bucket_end) FROM traffic_buckets`).Scan(&od, &nd)
	_ = s.db.QueryRow(`SELECT MIN(day_start), MAX(day_end) FROM traffic_daily`).Scan(&osum, &nsum)

	if od.Valid {
		v := od.Int64
		stats.OldestDetailTs = &v
	}
	if osum.Valid {
		v := osum.Int64
		stats.OldestSummaryTs = &v
	}
	if nd.Valid && nsum.Valid {
		v := nd.Int64
		if nsum.Int64 > v {
			v = nsum.Int64
		}
		stats.NewestTs = &v
	} else if nd.Valid {
		v := nd.Int64
		stats.NewestTs = &v
	} else if nsum.Valid {
		v := nsum.Int64
		stats.NewestTs = &v
	}
	return stats, nil
}

func (s *Storage) summaryCoveredEndLocked() int64 {
	var v int64
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(day_end), 0) FROM traffic_daily`).Scan(&v)
	return v
}
