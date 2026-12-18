package storage

import (
	"database/sql"
	"errors"
	"os"
	"strings"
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

	matchStmt, err := tx.Prepare(`
		INSERT INTO match_records (
			backend_id, host, process, last_outbound, last_dst_ip, dns_mode,
			first_seen, last_seen, hit_count, upload, download, status, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?)
		ON CONFLICT(backend_id, host, process)
		DO UPDATE SET
			last_outbound = CASE WHEN excluded.last_seen >= match_records.last_seen AND excluded.last_outbound != '' THEN excluded.last_outbound ELSE match_records.last_outbound END,
			last_dst_ip = CASE WHEN excluded.last_seen >= match_records.last_seen AND excluded.last_dst_ip != '' THEN excluded.last_dst_ip ELSE match_records.last_dst_ip END,
			dns_mode = CASE WHEN excluded.last_seen >= match_records.last_seen AND excluded.dns_mode != '' THEN excluded.dns_mode ELSE match_records.dns_mode END,
			first_seen = MIN(match_records.first_seen, excluded.first_seen),
			last_seen = MAX(match_records.last_seen, excluded.last_seen),
			hit_count = match_records.hit_count + excluded.hit_count,
			upload = match_records.upload + excluded.upload,
			download = match_records.download + excluded.download
	`)
	if err != nil {
		return err
	}
	defer matchStmt.Close()

	for _, e := range entries {
		if _, err := stmt.Exec(
			e.BackendID, e.BucketStart, e.BucketEnd,
			e.SourceIP, e.Host, e.DestinationIP, e.Process,
			e.Outbound, e.ChainsJSON, e.RuleGroup, e.DNSMode, e.Network,
			e.Upload, e.Download, e.HitCount,
		); err != nil {
			return err
		}
		if strings.EqualFold(e.RuleGroup, "match") {
			host := strings.TrimSpace(e.Host)
			if host != "" {
				seenAt := e.BucketEnd
				if seenAt <= 0 {
					seenAt = e.BucketStart
				}
				if _, err := matchStmt.Exec(
					e.BackendID, host, strings.TrimSpace(e.Process),
					strings.TrimSpace(e.Outbound), strings.TrimSpace(e.DestinationIP), strings.TrimSpace(e.DNSMode),
					e.BucketStart, seenAt, e.HitCount, e.Upload, e.Download, seenAt,
				); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}

func (s *Storage) BackfillDailySummary(beforeMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.backfillTrafficDailyLocked(beforeMs); err != nil {
		return err
	}
	return s.backfillRuleDailyLocked(beforeMs)
}

func (s *Storage) backfillTrafficDailyLocked(beforeMs int64) error {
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
	if res2, err := s.db.Exec(`DELETE FROM rule_hit_buckets WHERE bucket_end < ?`, cutoff); err == nil {
		if a2, err := res2.RowsAffected(); err == nil {
			affected += a2
		}
	}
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
		if _, err := tx.Exec(`DELETE FROM rule_hit_buckets WHERE backend_id = ?`, *backendID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM rule_hit_daily WHERE backend_id = ?`, *backendID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM rule_catalog WHERE backend_id = ? AND active = 0`, *backendID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE rule_catalog SET last_hit_at = 0, last_miss_at = 0 WHERE backend_id = ?`, *backendID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM match_records WHERE backend_id = ?`, *backendID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(`DELETE FROM traffic_buckets`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM traffic_daily`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM rule_hit_buckets`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM rule_hit_daily`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM rule_catalog WHERE active = 0`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE rule_catalog SET last_hit_at = 0, last_miss_at = 0`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM match_records`); err != nil {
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

	q3, a3 := buildDelete("rule_hit_buckets", "bucket_start", "bucket_end")
	r3, err := tx.Exec(q3, a3...)
	if err != nil {
		return 0, 0, err
	}
	if n, _ := r3.RowsAffected(); n > 0 {
		detailDeleted += n
	}

	q4, a4 := buildDelete("rule_hit_daily", "day_start", "day_end")
	r4, err := tx.Exec(q4, a4...)
	if err != nil {
		return 0, 0, err
	}
	if n, _ := r4.RowsAffected(); n > 0 {
		dailyDeleted += n
	}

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

	var ruleDetailRows, ruleDailyRows int64
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM traffic_buckets`).Scan(&stats.DetailRowCount)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM traffic_daily`).Scan(&stats.SummaryRowCount)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM rule_hit_buckets`).Scan(&ruleDetailRows)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM rule_hit_daily`).Scan(&ruleDailyRows)
	stats.DetailRowCount += ruleDetailRows
	stats.SummaryRowCount += ruleDailyRows

	var od, osum, nd, nsum sql.NullInt64
	var rod, rosum, rnd, rnsum sql.NullInt64
	_ = s.db.QueryRow(`SELECT MIN(bucket_start), MAX(bucket_end) FROM traffic_buckets`).Scan(&od, &nd)
	_ = s.db.QueryRow(`SELECT MIN(day_start), MAX(day_end) FROM traffic_daily`).Scan(&osum, &nsum)
	_ = s.db.QueryRow(`SELECT MIN(bucket_start), MAX(bucket_end) FROM rule_hit_buckets`).Scan(&rod, &rnd)
	_ = s.db.QueryRow(`SELECT MIN(day_start), MAX(day_end) FROM rule_hit_daily`).Scan(&rosum, &rnsum)

	pickMin := func(a, b sql.NullInt64) *int64 {
		var best *int64
		if a.Valid {
			v := a.Int64
			best = &v
		}
		if b.Valid && (best == nil || b.Int64 < *best) {
			v := b.Int64
			best = &v
		}
		return best
	}
	pickMax := func(vals ...sql.NullInt64) *int64 {
		var best *int64
		for _, item := range vals {
			if item.Valid && (best == nil || item.Int64 > *best) {
				v := item.Int64
				best = &v
			}
		}
		return best
	}

	stats.OldestDetailTs = pickMin(od, rod)
	stats.OldestSummaryTs = pickMin(osum, rosum)
	stats.NewestTs = pickMax(nd, nsum, rnd, rnsum)
	return stats, nil
}

func (s *Storage) summaryCoveredEndLocked() int64 {
	var v int64
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(day_end), 0) FROM traffic_daily`).Scan(&v)
	return v
}
