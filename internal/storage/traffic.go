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
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
		INSERT INTO traffic_buckets (
			backend_id, bucket_start, bucket_end,
			source_ip, host, process, outbound, is_direct, rule_group, dns_mode,
			upload, download, hit_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(backend_id, bucket_start, bucket_end, source_ip, host, process, outbound, is_direct, rule_group, dns_mode)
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
		isDir := 0
		if isDirectEntry(e) {
			isDir = 1
		}
		if _, err := stmt.Exec(
			e.BackendID, e.BucketStart, e.BucketEnd,
			e.SourceIP, e.Host, e.Process, e.Outbound, isDir, e.RuleGroup, e.DNSMode,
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
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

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

	const directExpr = `is_direct`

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

// CompactToHourlyBuckets compacts any sub-hour buckets in traffic_buckets and rule_hit_buckets
// into 1-hour buckets and reclaims freed SQLite pages incrementally.
func (s *Storage) CompactToHourlyBuckets() (int64, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	removed, err := s.compactSubHourBucketsLocked()
	if err != nil {
		return 0, err
	}
	if removed > 0 {
		_, _ = s.db.Exec("PRAGMA incremental_vacuum(512);")
		_, _ = s.db.Exec("PRAGMA wal_checkpoint(PASSIVE);")
	}
	return removed, nil
}

func (s *Storage) compactSubHourBucketsLocked() (int64, error) {
	var trafficSub, ruleSub int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM traffic_buckets WHERE (bucket_end - bucket_start) < ?`, HourlyBucketMs).Scan(&trafficSub); err != nil {
		return 0, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM rule_hit_buckets WHERE (bucket_end - bucket_start) < ?`, HourlyBucketMs).Scan(&ruleSub); err != nil {
		return 0, err
	}
	if trafficSub == 0 && ruleSub == 0 {
		return 0, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var totalRemoved int64

	if trafficSub > 0 {
		if _, err := tx.Exec(`
			INSERT INTO traffic_buckets (
				backend_id, bucket_start, bucket_end,
				source_ip, host, process, outbound, is_direct, rule_group, dns_mode,
				upload, download, hit_count
			)
			SELECT
				backend_id,
				(bucket_start / 3600000) * 3600000 AS hs,
				((bucket_start / 3600000) * 3600000) + 3600000 AS he,
				source_ip, host, process, outbound, is_direct, rule_group, dns_mode,
				SUM(upload), SUM(download), SUM(hit_count)
			FROM traffic_buckets
			WHERE (bucket_end - bucket_start) < ?
			GROUP BY backend_id, hs, he, source_ip, host, process, outbound, is_direct, rule_group, dns_mode
			ON CONFLICT(backend_id, bucket_start, bucket_end, source_ip, host, process, outbound, is_direct, rule_group, dns_mode)
			DO UPDATE SET
				upload = upload + excluded.upload,
				download = download + excluded.download,
				hit_count = hit_count + excluded.hit_count
		`, HourlyBucketMs); err != nil {
			return 0, err
		}
		res, err := tx.Exec(`DELETE FROM traffic_buckets WHERE (bucket_end - bucket_start) < ?`, HourlyBucketMs)
		if err != nil {
			return 0, err
		}
		if n, err := res.RowsAffected(); err == nil {
			totalRemoved += n
		}
	}

	if ruleSub > 0 {
		if _, err := tx.Exec(`
			INSERT INTO rule_hit_buckets (
				backend_id, bucket_start, bucket_end,
				rule_type, payload, proxy,
				hit_count, miss_count, last_hit_at
			)
			SELECT
				backend_id,
				(bucket_start / 3600000) * 3600000 AS hs,
				((bucket_start / 3600000) * 3600000) + 3600000 AS he,
				rule_type, payload, proxy,
				SUM(hit_count), SUM(miss_count), MAX(last_hit_at)
			FROM rule_hit_buckets
			WHERE (bucket_end - bucket_start) < ?
			GROUP BY backend_id, hs, he, rule_type, payload, proxy
			ON CONFLICT(backend_id, bucket_start, bucket_end, rule_type, payload, proxy)
			DO UPDATE SET
				hit_count = hit_count + excluded.hit_count,
				miss_count = miss_count + excluded.miss_count,
				last_hit_at = MAX(last_hit_at, excluded.last_hit_at)
		`, HourlyBucketMs); err != nil {
			return 0, err
		}
		res, err := tx.Exec(`DELETE FROM rule_hit_buckets WHERE (bucket_end - bucket_start) < ?`, HourlyBucketMs)
		if err != nil {
			return 0, err
		}
		if n, err := res.RowsAffected(); err == nil {
			totalRemoved += n
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return totalRemoved, nil
}

func (s *Storage) CleanupExpiredDetails(nowMs int64, retentionDays uint32) (int64, error) {
	days := int64(retentionDays)
	if days < 1 {
		days = 1
	} else if days > 365 {
		days = 365
	}
	cutoff := nowMs - days*DailyBucketMs

	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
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
	if affected > 0 {
		_, _ = s.db.Exec("PRAGMA incremental_vacuum(512);")
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return affected, nil
}

func (s *Storage) WalCheckpointPassive() {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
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
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	_, _, beforeBytes = s.fileDiskSizesLocked()
	if _, err = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
		return beforeBytes, beforeBytes, err
	}
	if _, err = s.db.Exec("PRAGMA auto_vacuum = INCREMENTAL;"); err != nil {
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
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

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

	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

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
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return StorageStats{}, sql.ErrConnDone
	}

	dbSize, walSize, _ := s.fileDiskSizesLocked()
	stats := StorageStats{
		DBSizeBytes:  dbSize,
		WALSizeBytes: walSize,
	}

	var trafficDetailRows, trafficDailyRows, ruleDetailRows, ruleDailyRows, ruleCatalogRows, matchRows int64
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM traffic_buckets`).Scan(&trafficDetailRows)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM traffic_daily`).Scan(&trafficDailyRows)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM rule_hit_buckets`).Scan(&ruleDetailRows)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM rule_hit_daily`).Scan(&ruleDailyRows)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM rule_catalog`).Scan(&ruleCatalogRows)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM match_records`).Scan(&matchRows)
	stats.DetailRowCount = trafficDetailRows + ruleDetailRows
	stats.SummaryRowCount = trafficDailyRows + ruleDailyRows

	var pageSize, pageCount, freelistCount int64
	_ = s.readDB.QueryRow(`PRAGMA page_size`).Scan(&pageSize)
	_ = s.readDB.QueryRow(`PRAGMA page_count`).Scan(&pageCount)
	_ = s.readDB.QueryRow(`PRAGMA freelist_count`).Scan(&freelistCount)
	stats.FreelistBytes = freelistCount * pageSize
	stats.Breakdown = s.computeStorageBreakdownLocked(
		dbSize, walSize, stats.FreelistBytes,
		trafficDetailRows, trafficDailyRows,
		ruleDetailRows+ruleDailyRows+ruleCatalogRows,
		matchRows,
	)

	var od, osum, nd, nsum sql.NullInt64
	var rod, rosum, rnd, rnsum sql.NullInt64
	_ = s.readDB.QueryRow(`SELECT MIN(bucket_start), MAX(bucket_end) FROM traffic_buckets`).Scan(&od, &nd)
	_ = s.readDB.QueryRow(`SELECT MIN(day_start), MAX(day_end) FROM traffic_daily`).Scan(&osum, &nsum)
	_ = s.readDB.QueryRow(`SELECT MIN(bucket_start), MAX(bucket_end) FROM rule_hit_buckets`).Scan(&rod, &rnd)
	_ = s.readDB.QueryRow(`SELECT MIN(day_start), MAX(day_end) FROM rule_hit_daily`).Scan(&rosum, &rnsum)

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

func classifyStorageObject(tableName string) string {
	switch strings.ToLower(strings.TrimSpace(tableName)) {
	case "traffic_buckets":
		return "traffic_detail"
	case "traffic_daily":
		return "traffic_daily"
	case "rule_hit_buckets", "rule_hit_daily", "rule_catalog":
		return "rule_data"
	case "match_records":
		return "match_records"
	default:
		return "other"
	}
}

func (s *Storage) computeStorageBreakdownLocked(
	dbSize, walSize, freelistBytes int64,
	trafficDetailRows, trafficDailyRows, ruleRows, matchRows int64,
) []StorageBreakdownItem {
	bucketBytes := map[string]int64{
		"traffic_detail": 0,
		"traffic_daily":  0,
		"rule_data":      0,
		"match_records":  0,
		"other":          0,
	}

	// Map every table and index name to its parent table so index pages count toward the right logical section.
	objToTable := make(map[string]string)
	if mRows, err := s.readDB.Query(`SELECT name, tbl_name FROM sqlite_master WHERE type IN ('table', 'index')`); err == nil {
		for mRows.Next() {
			var name, tbl string
			if scanErr := mRows.Scan(&name, &tbl); scanErr == nil {
				objToTable[name] = tbl
			}
		}
		_ = mRows.Err()
		_ = mRows.Close()
	}

	usedDBStat := false
	if dsRows, err := s.readDB.Query(`SELECT name, SUM(pgsize) FROM dbstat GROUP BY name`); err == nil {
		var sumPages int64
		for dsRows.Next() {
			var name string
			var sz int64
			if scanErr := dsRows.Scan(&name, &sz); scanErr == nil {
				tbl := name
				if parent, ok := objToTable[name]; ok {
					tbl = parent
				}
				bucketBytes[classifyStorageObject(tbl)] += sz
				sumPages += sz
			}
		}
		if dsRows.Err() == nil && sumPages > 0 {
			usedDBStat = true
		}
		_ = dsRows.Close()
	}

	// Fallback if dbstat virtual table is unavailable: allocate active DB bytes proportionally by stored row payload weight.
	if !usedDBStat {
		activeBytes := max(dbSize-freelistBytes, 0)
		var wDetail, wDaily, wRule, wMatch, wOther int64
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(source_ip)+LENGTH(host)+LENGTH(process)+LENGTH(outbound)+LENGTH(rule_group)+LENGTH(dns_mode)+128), 0) FROM traffic_buckets`).Scan(&wDetail)
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(dimension)+LENGTH(label)+LENGTH(secondary_label)+LENGTH(dns_mode)+120), 0) FROM traffic_daily`).Scan(&wDaily)
		var wr1, wr2, wr3 int64
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(rule_type)+LENGTH(payload)+LENGTH(proxy)+110), 0) FROM rule_hit_buckets`).Scan(&wr1)
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(rule_type)+LENGTH(payload)+LENGTH(proxy)+110), 0) FROM rule_hit_daily`).Scan(&wr2)
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(rule_type)+LENGTH(payload)+LENGTH(proxy)+96), 0) FROM rule_catalog`).Scan(&wr3)
		wRule = wr1 + wr2 + wr3
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(host)+LENGTH(process)+LENGTH(last_outbound)+LENGTH(last_dst_ip)+LENGTH(dns_mode)+LENGTH(status)+128), 0) FROM match_records`).Scan(&wMatch)
		_ = s.readDB.QueryRow(`SELECT COALESCE(SUM(LENGTH(key)+LENGTH(value)+48), 0) FROM app_settings`).Scan(&wOther)
		if wOther < 4096 && activeBytes > 0 {
			wOther = 4096
		}
		totalW := wDetail + wDaily + wRule + wMatch + wOther
		if totalW > 0 && activeBytes > 0 {
			alloc := func(w int64) int64 { return int64(float64(activeBytes) * (float64(w) / float64(totalW))) }
			bucketBytes["traffic_detail"] = alloc(wDetail)
			bucketBytes["traffic_daily"] = alloc(wDaily)
			bucketBytes["rule_data"] = alloc(wRule)
			bucketBytes["match_records"] = alloc(wMatch)
			assigned := bucketBytes["traffic_detail"] + bucketBytes["traffic_daily"] + bucketBytes["rule_data"] + bucketBytes["match_records"]
			bucketBytes["other"] = max(activeBytes-assigned, 0)
		}
	}

	items := []StorageBreakdownItem{
		{Key: "traffic_detail", Rows: trafficDetailRows, Bytes: bucketBytes["traffic_detail"]},
		{Key: "traffic_daily", Rows: trafficDailyRows, Bytes: bucketBytes["traffic_daily"]},
		{Key: "rule_data", Rows: ruleRows, Bytes: bucketBytes["rule_data"]},
		{Key: "match_records", Rows: matchRows, Bytes: bucketBytes["match_records"]},
	}
	if bucketBytes["other"] > 0 {
		items = append(items, StorageBreakdownItem{Key: "other", Rows: -1, Bytes: bucketBytes["other"]})
	}
	if walSize > 0 {
		items = append(items, StorageBreakdownItem{Key: "wal", Rows: -1, Bytes: walSize})
	}
	if freelistBytes > 0 {
		items = append(items, StorageBreakdownItem{Key: "freelist", Rows: -1, Bytes: freelistBytes})
	}
	return items
}

func (s *Storage) summaryCoveredEndLocked() int64 {
	var v int64
	_ = s.readDB.QueryRow(`SELECT COALESCE(MAX(day_end), 0) FROM traffic_daily`).Scan(&v)
	return v
}
