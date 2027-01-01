package storage

import (
	"database/sql"
	"sort"
	"strings"

	"github.com/tom2almighty/mipulse/internal/mihomo"
)

type RuleCatalogEntry struct {
	BackendID  int64
	RuleType   string
	Payload    string
	Proxy      string
	RuleIndex  int
	Size       int
	Disabled   bool
	Active     bool
	RawHit     int64
	RawMiss    int64
	LastHitAt  int64
	LastMissAt int64
	UpdatedAt  int64
}

type RuleHitBucketEntry struct {
	BackendID   int64
	BucketStart int64
	BucketEnd   int64
	RuleType    string
	Payload     string
	Proxy       string
	HitCount    int64
	MissCount   int64
	LastHitAt   int64
}

type RuleSortBy string

const (
	RuleSortHits    RuleSortBy = "hits"
	RuleSortMisses  RuleSortBy = "misses"
	RuleSortHitRate RuleSortBy = "hit_rate"
	RuleSortLastHit RuleSortBy = "last_hit"
	RuleSortIndex   RuleSortBy = "index"
)

type RuleFilter string

const (
	RuleFilterAll      RuleFilter = "all"
	RuleFilterHit      RuleFilter = "hit"
	RuleFilterZeroHit  RuleFilter = "zero_hit"
	RuleFilterDisabled RuleFilter = "disabled"
)

type RuleStatsRow struct {
	Key       string
	RuleType  string
	Payload   string
	Proxy     string
	RuleIndex int
	Size      int
	Disabled  bool
	Active    bool
	IsMatch   bool
	HitCount  int64
	MissCount int64
	HitRate   float64
	HitShare  float64
	LastHitAt int64
}

type RuleTrendPoint struct {
	Timestamp int64
	HitCount  int64
	MissCount int64
}

type RuleOverviewStats struct {
	TotalRules   int64
	MatchedRules int64
	ZeroHitRules int64
	TotalHits    int64
	TotalMisses  int64
	MatchHits    int64
	MatchShare   float64
	HasSupport   bool
}

type RuleQueryOpts struct {
	BackendID     *int64
	StartMs       int64
	EndMs         int64
	UseSummary    bool
	ExcludeDirect bool
	ProxyFilter   string
	TrafficBuffer []TrafficBucketEntry
	Buffer        []RuleHitBucketEntry
}

type RuleAnalyticsSnapshot struct {
	Overview          RuleOverviewStats
	Rows              []RuleStatsRow
	Proxies           []string
	Trend             []RuleTrendPoint
	SelectedKey       string
	SelectedRow       *RuleStatsRow
	SelectedTrend     []RuleTrendPoint
	SelectedHosts     []AggregatedRow
	SelectedProcesses []AggregatedRow
}

func RuleRowKey(ruleType, payload, proxy string) string {
	return ruleType + "\x00" + payload + "\x00" + proxy
}

func splitRuleRowKey(key string) (ruleType, payload, proxy string, ok bool) {
	parts := strings.Split(key, "\x00")
	if len(parts) != 3 {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

func (s *Storage) LoadRuleCatalog(backendID int64) ([]RuleCatalogEntry, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return nil, sql.ErrConnDone
	}

	rows, err := s.readDB.Query(`
		SELECT backend_id, rule_type, payload, proxy, rule_index, size, disabled, active, raw_hit, raw_miss, last_hit_at, last_miss_at, updated_at
		FROM rule_catalog
		WHERE backend_id = ?
		ORDER BY rule_index ASC, rule_type ASC, payload ASC, proxy ASC
	`, backendID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RuleCatalogEntry
	for rows.Next() {
		var e RuleCatalogEntry
		var dis, act int
		if err := rows.Scan(
			&e.BackendID, &e.RuleType, &e.Payload, &e.Proxy,
			&e.RuleIndex, &e.Size, &dis, &act,
			&e.RawHit, &e.RawMiss, &e.LastHitAt, &e.LastMissAt, &e.UpdatedAt,
		); err != nil {
			return nil, err
		}
		e.Disabled = dis != 0
		e.Active = act != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Storage) SyncRuleCatalog(backendID int64, entries []RuleCatalogEntry) error {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`UPDATE rule_catalog SET active = 0 WHERE backend_id = ?`, backendID); err != nil {
		return err
	}

	if len(entries) > 0 {
		stmt, err := tx.Prepare(`
			INSERT INTO rule_catalog (
				backend_id, rule_type, payload, proxy,
				rule_index, size, disabled, active,
				raw_hit, raw_miss, last_hit_at, last_miss_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?)
			ON CONFLICT(backend_id, rule_type, payload, proxy)
			DO UPDATE SET
				rule_index = excluded.rule_index,
				size = excluded.size,
				disabled = excluded.disabled,
				active = 1,
				raw_hit = excluded.raw_hit,
				raw_miss = excluded.raw_miss,
				last_hit_at = MAX(last_hit_at, excluded.last_hit_at),
				last_miss_at = MAX(last_miss_at, excluded.last_miss_at),
				updated_at = excluded.updated_at
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, e := range entries {
			dis := 0
			if e.Disabled {
				dis = 1
			}
			if _, err := stmt.Exec(
				backendID, e.RuleType, e.Payload, e.Proxy,
				e.RuleIndex, e.Size, dis,
				e.RawHit, e.RawMiss, e.LastHitAt, e.LastMissAt, e.UpdatedAt,
			); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

func (s *Storage) FlushRuleHitBuckets(entries []RuleHitBucketEntry) error {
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
		INSERT INTO rule_hit_buckets (
			backend_id, bucket_start, bucket_end,
			rule_type, payload, proxy,
			hit_count, miss_count, last_hit_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(backend_id, bucket_start, bucket_end, rule_type, payload, proxy)
		DO UPDATE SET
			hit_count = hit_count + excluded.hit_count,
			miss_count = miss_count + excluded.miss_count,
			last_hit_at = MAX(last_hit_at, excluded.last_hit_at)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range entries {
		if _, err := stmt.Exec(
			e.BackendID, e.BucketStart, e.BucketEnd,
			e.RuleType, e.Payload, e.Proxy,
			e.HitCount, e.MissCount, e.LastHitAt,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Storage) backfillRuleDailyLocked(beforeMs int64) error {
	var startMs int64
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(day_end), 0) FROM rule_hit_daily`).Scan(&startMs); err != nil {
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

	_, err = tx.Exec(`
		INSERT INTO rule_hit_daily (
			backend_id, day_start, day_end, rule_type, payload, proxy, hit_count, miss_count, last_hit_at
		)
		SELECT
			backend_id,
			(bucket_start / 86400000) * 86400000 AS d_start,
			((bucket_start / 86400000) * 86400000) + 86400000 AS d_end,
			rule_type,
			payload,
			proxy,
			SUM(hit_count),
			SUM(miss_count),
			MAX(last_hit_at)
		FROM rule_hit_buckets
		WHERE bucket_start >= ? AND bucket_start < ?
		GROUP BY backend_id, d_start, rule_type, payload, proxy
		ON CONFLICT(backend_id, day_start, day_end, rule_type, payload, proxy)
		DO UPDATE SET
			hit_count = excluded.hit_count,
			miss_count = excluded.miss_count,
			last_hit_at = MAX(last_hit_at, excluded.last_hit_at)
	`, startMs, endExclusive)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Storage) ruleSummaryCoveredEndLocked() int64 {
	var v int64
	_ = s.readDB.QueryRow(`SELECT COALESCE(MAX(day_end), 0) FROM rule_hit_daily`).Scan(&v)
	return v
}

func appendRuleSQLFilters(q *strings.Builder, args *[]any, backendID *int64, startCol, endCol string, startMs, endMs int64, excludeDirect bool) {
	q.WriteString(" AND ")
	q.WriteString(endCol)
	q.WriteString(" > ? AND ")
	q.WriteString(startCol)
	q.WriteString(" <= ?")
	*args = append(*args, startMs, endMs)
	if backendID != nil && *backendID > 0 {
		q.WriteString(" AND backend_id = ?")
		*args = append(*args, *backendID)
	}
	if excludeDirect {
		q.WriteString(" AND UPPER(proxy) != 'DIRECT'")
	}
}

func matchesRuleEntry(e RuleHitBucketEntry, opts RuleQueryOpts) bool {
	if opts.BackendID != nil && *opts.BackendID > 0 && e.BackendID != *opts.BackendID {
		return false
	}
	if e.BucketEnd <= opts.StartMs || e.BucketStart > opts.EndMs {
		return false
	}
	if opts.ExcludeDirect && strings.EqualFold(e.Proxy, mihomo.DirectOutbound) {
		return false
	}
	return true
}

func (s *Storage) QueryRuleAnalyticsSnapshot(
	opts RuleQueryOpts,
	bucketMs int64,
	filter RuleFilter,
	sortBy RuleSortBy,
	selectedKey string,
	hasSupport bool,
) (RuleAnalyticsSnapshot, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return RuleAnalyticsSnapshot{}, sql.ErrConnDone
	}

	type ruleAgg struct {
		row       RuleStatsRow
		hasIndex  bool
		inCatalog bool
	}

	agg := make(map[string]*ruleAgg)
	getOrCreate := func(ruleType, payload, proxy string) *ruleAgg {
		k := RuleRowKey(ruleType, payload, proxy)
		if cur, ok := agg[k]; ok {
			return cur
		}
		cur := &ruleAgg{
			row: RuleStatsRow{
				Key:      k,
				RuleType: ruleType,
				Payload:  payload,
				Proxy:    proxy,
				Size:     -1,
			},
		}
		agg[k] = cur
		return cur
	}

	// 1. Load catalog metadata (enables 0-hit rule inspection and rule order/size/disabled state).
	{
		var q strings.Builder
		var args []any
		q.WriteString(`SELECT rule_type, payload, proxy, rule_index, size, disabled, active, last_hit_at FROM rule_catalog WHERE 1=1`)
		if opts.BackendID != nil && *opts.BackendID > 0 {
			q.WriteString(` AND backend_id = ?`)
			args = append(args, *opts.BackendID)
		}
		if opts.ExcludeDirect {
			q.WriteString(` AND UPPER(proxy) != 'DIRECT'`)
		}
		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return RuleAnalyticsSnapshot{}, err
		}
		for rows.Next() {
			var rt, pl, px string
			var rIdx, sz, dis, act int
			var lastHit int64
			if err := rows.Scan(&rt, &pl, &px, &rIdx, &sz, &dis, &act, &lastHit); err != nil {
				_ = rows.Close()
				return RuleAnalyticsSnapshot{}, err
			}
			item := getOrCreate(rt, pl, px)
			item.inCatalog = true
			if act != 0 {
				item.row.Active = true
				if !item.hasIndex || rIdx < item.row.RuleIndex {
					item.row.RuleIndex = rIdx
					item.hasIndex = true
				}
				if sz >= 0 && item.row.Size < 0 {
					item.row.Size = sz
				}
				if dis != 0 {
					item.row.Disabled = true
				}
			} else if !item.hasIndex {
				item.row.RuleIndex = rIdx
				item.hasIndex = true
				if sz >= 0 && item.row.Size < 0 {
					item.row.Size = sz
				}
				if dis != 0 {
					item.row.Disabled = true
				}
			}
			if lastHit > item.row.LastHitAt {
				item.row.LastHitAt = lastHit
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return RuleAnalyticsSnapshot{}, err
		}
		_ = rows.Close()
	}

	// 2. Aggregate persisted rule_hit_daily + rule_hit_buckets + in-memory buffer.
	detailStart := opts.StartMs
	if opts.UseSummary {
		var q strings.Builder
		var args []any
		q.WriteString(`SELECT rule_type, payload, proxy, SUM(hit_count), SUM(miss_count), MAX(last_hit_at) FROM rule_hit_daily WHERE 1=1`)
		appendRuleSQLFilters(&q, &args, opts.BackendID, "day_start", "day_end", opts.StartMs, opts.EndMs, opts.ExcludeDirect)
		q.WriteString(` GROUP BY rule_type, payload, proxy`)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return RuleAnalyticsSnapshot{}, err
		}
		for rows.Next() {
			var rt, pl, px string
			var hits, misses, lastHit int64
			if err := rows.Scan(&rt, &pl, &px, &hits, &misses, &lastHit); err != nil {
				_ = rows.Close()
				return RuleAnalyticsSnapshot{}, err
			}
			item := getOrCreate(rt, pl, px)
			item.row.HitCount += hits
			item.row.MissCount += misses
			if lastHit > item.row.LastHitAt {
				item.row.LastHitAt = lastHit
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return RuleAnalyticsSnapshot{}, err
		}
		_ = rows.Close()

		covered := s.ruleSummaryCoveredEndLocked()
		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= opts.EndMs {
		var q strings.Builder
		var args []any
		q.WriteString(`SELECT rule_type, payload, proxy, SUM(hit_count), SUM(miss_count), MAX(last_hit_at) FROM rule_hit_buckets WHERE 1=1`)
		appendRuleSQLFilters(&q, &args, opts.BackendID, "bucket_start", "bucket_end", detailStart, opts.EndMs, opts.ExcludeDirect)
		q.WriteString(` GROUP BY rule_type, payload, proxy`)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return RuleAnalyticsSnapshot{}, err
		}
		for rows.Next() {
			var rt, pl, px string
			var hits, misses, lastHit int64
			if err := rows.Scan(&rt, &pl, &px, &hits, &misses, &lastHit); err != nil {
				_ = rows.Close()
				return RuleAnalyticsSnapshot{}, err
			}
			item := getOrCreate(rt, pl, px)
			item.row.HitCount += hits
			item.row.MissCount += misses
			if lastHit > item.row.LastHitAt {
				item.row.LastHitAt = lastHit
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return RuleAnalyticsSnapshot{}, err
		}
		_ = rows.Close()
	}

	for _, e := range opts.Buffer {
		if !matchesRuleEntry(e, opts) {
			continue
		}
		item := getOrCreate(e.RuleType, e.Payload, e.Proxy)
		item.row.HitCount += e.HitCount
		item.row.MissCount += e.MissCount
		if e.LastHitAt > item.row.LastHitAt {
			item.row.LastHitAt = e.LastHitAt
		}
	}

	// 3. Build overview metrics and filtered/sorted rows.
	ov := RuleOverviewStats{HasSupport: hasSupport}
	proxySet := make(map[string]struct{})
	allRows := make([]RuleStatsRow, 0, len(agg))
	for _, item := range agg {
		r := item.row
		// Skip inactive historical catalog entries that have no hits/misses in the selected window.
		if !r.Active && r.HitCount == 0 && r.MissCount == 0 {
			continue
		}
		r.IsMatch = strings.EqualFold(r.RuleType, "Match")
		if denom := r.HitCount + r.MissCount; denom > 0 {
			r.HitRate = float64(r.HitCount) / float64(denom)
		}
		if r.Proxy != "" {
			proxySet[r.Proxy] = struct{}{}
		}
		if r.Active {
			ov.TotalRules++
			if r.HitCount == 0 {
				ov.ZeroHitRules++
			}
		}
		if r.HitCount > 0 {
			ov.MatchedRules++
		}
		ov.TotalHits += r.HitCount
		ov.TotalMisses += r.MissCount
		if r.IsMatch {
			ov.MatchHits += r.HitCount
		}
		allRows = append(allRows, r)
	}
	if ov.TotalHits > 0 {
		ov.MatchShare = float64(ov.MatchHits) / float64(ov.TotalHits)
		for i := range allRows {
			allRows[i].HitShare = float64(allRows[i].HitCount) / float64(ov.TotalHits)
		}
	}
	if ov.TotalHits > 0 || ov.TotalMisses > 0 {
		ov.HasSupport = true
	}

	proxies := make([]string, 0, len(proxySet))
	for p := range proxySet {
		proxies = append(proxies, p)
	}
	sort.Strings(proxies)

	proxyFilter := strings.TrimSpace(opts.ProxyFilter)
	filtered := make([]RuleStatsRow, 0, len(allRows))
	for _, r := range allRows {
		if proxyFilter != "" && r.Proxy != proxyFilter {
			continue
		}
		switch filter {
		case RuleFilterHit:
			if r.HitCount <= 0 {
				continue
			}
		case RuleFilterZeroHit:
			if !r.Active || r.HitCount > 0 {
				continue
			}
		case RuleFilterDisabled:
			if !r.Disabled {
				continue
			}
		}
		filtered = append(filtered, r)
	}

	sortRuleRows(filtered, sortBy)

	var selRow *RuleStatsRow
	effSelectedKey := ""
	if selectedKey != "" {
		for i := range filtered {
			if filtered[i].Key == selectedKey {
				cp := filtered[i]
				selRow = &cp
				effSelectedKey = selectedKey
				break
			}
		}
	}

	trend, err := s.queryRuleTrendLocked(opts, bucketMs, "", "", "")
	if err != nil {
		return RuleAnalyticsSnapshot{}, err
	}

	var selTrend []RuleTrendPoint
	var selHosts, selProcs []AggregatedRow
	if effSelectedKey != "" {
		if rt, pl, px, ok := splitRuleRowKey(effSelectedKey); ok {
			selTrend, err = s.queryRuleTrendLocked(opts, bucketMs, rt, pl, px)
			if err != nil {
				return RuleAnalyticsSnapshot{}, err
			}
			ruleGroup := mihomo.RuleGroupLabel(rt, pl)
			trafficOpts := QueryOpts{
				BackendID:     opts.BackendID,
				StartMs:       opts.StartMs,
				EndMs:         opts.EndMs,
				UseSummary:    opts.UseSummary,
				ExcludeDirect: opts.ExcludeDirect,
				Buffer:        opts.TrafficBuffer,
			}
			var covered int64
			if opts.UseSummary {
				covered = s.summaryCoveredEndLocked()
			}
			if hosts, hErr := s.querySubstatsLocked(DimRule, ruleGroup, DimHost, trafficOpts, covered); hErr == nil {
				if len(hosts) > 8 {
					hosts = hosts[:8]
				}
				selHosts = hosts
			}
			if !opts.UseSummary {
				if procs, pErr := s.querySubstatsLocked(DimRule, ruleGroup, DimProcess, trafficOpts, covered); pErr == nil {
					if len(procs) > 8 {
						procs = procs[:8]
					}
					selProcs = procs
				}
			}
		}
	}

	return RuleAnalyticsSnapshot{
		Overview:          ov,
		Rows:              filtered,
		Proxies:           proxies,
		Trend:             trend,
		SelectedKey:       effSelectedKey,
		SelectedRow:       selRow,
		SelectedTrend:     selTrend,
		SelectedHosts:     selHosts,
		SelectedProcesses: selProcs,
	}, nil
}

func sortRuleRows(rows []RuleStatsRow, by RuleSortBy) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch by {
		case RuleSortMisses:
			if a.MissCount != b.MissCount {
				return a.MissCount > b.MissCount
			}
		case RuleSortHitRate:
			if a.IsMatch != b.IsMatch {
				return !a.IsMatch
			}
			if a.HitRate != b.HitRate {
				return a.HitRate > b.HitRate
			}
			if a.HitCount != b.HitCount {
				return a.HitCount > b.HitCount
			}
		case RuleSortLastHit:
			if a.LastHitAt != b.LastHitAt {
				return a.LastHitAt > b.LastHitAt
			}
		case RuleSortIndex:
			if a.Active != b.Active {
				return a.Active
			}
			if a.RuleIndex != b.RuleIndex {
				return a.RuleIndex < b.RuleIndex
			}
		default: // RuleSortHits
			if a.HitCount != b.HitCount {
				return a.HitCount > b.HitCount
			}
			if a.MissCount != b.MissCount {
				return a.MissCount > b.MissCount
			}
		}
		if a.HitCount != b.HitCount {
			return a.HitCount > b.HitCount
		}
		if a.Active != b.Active {
			return a.Active
		}
		if a.RuleIndex != b.RuleIndex {
			return a.RuleIndex < b.RuleIndex
		}
		return a.Key < b.Key
	})
}

func (s *Storage) resolveRuleTrendWindowLocked(opts RuleQueryOpts, bucketMs int64, ruleType, payload, proxy string) (effStart int64, effBucketMs int64, ok bool) {
	if bucketMs <= 0 {
		return 0, 0, false
	}
	effStart = opts.StartMs
	if effStart <= 0 {
		var minTs *int64
		updateMin := func(v int64) {
			if v > 0 && (minTs == nil || v < *minTs) {
				cp := v
				minTs = &cp
			}
		}

		var q1 strings.Builder
		var a1 []any
		q1.WriteString("SELECT MIN(day_start) FROM rule_hit_daily WHERE 1=1")
		if ruleType != "" {
			q1.WriteString(" AND rule_type = ? AND payload = ? AND proxy = ?")
			a1 = append(a1, ruleType, payload, proxy)
		}
		appendRuleSQLFilters(&q1, &a1, opts.BackendID, "day_start", "day_end", 0, opts.EndMs, opts.ExcludeDirect)
		var dMin sql.NullInt64
		if err := s.readDB.QueryRow(q1.String(), a1...).Scan(&dMin); err == nil && dMin.Valid {
			updateMin(dMin.Int64)
		}

		var q2 strings.Builder
		var a2 []any
		q2.WriteString("SELECT MIN(bucket_start) FROM rule_hit_buckets WHERE 1=1")
		if ruleType != "" {
			q2.WriteString(" AND rule_type = ? AND payload = ? AND proxy = ?")
			a2 = append(a2, ruleType, payload, proxy)
		}
		appendRuleSQLFilters(&q2, &a2, opts.BackendID, "bucket_start", "bucket_end", 0, opts.EndMs, opts.ExcludeDirect)
		var bMin sql.NullInt64
		if err := s.readDB.QueryRow(q2.String(), a2...).Scan(&bMin); err == nil && bMin.Valid {
			updateMin(bMin.Int64)
		}

		for _, e := range opts.Buffer {
			if ruleType != "" && (e.RuleType != ruleType || e.Payload != payload || e.Proxy != proxy) {
				continue
			}
			if matchesRuleEntry(e, RuleQueryOpts{
				BackendID:     opts.BackendID,
				StartMs:       0,
				EndMs:         opts.EndMs,
				ExcludeDirect: opts.ExcludeDirect,
			}) {
				updateMin(e.BucketStart)
			}
		}

		if minTs == nil {
			return 0, 0, false
		}
		effStart = *minTs
		span := opts.EndMs - effStart
		if span > 365*DailyBucketMs {
			if bucketMs < 7*DailyBucketMs {
				bucketMs = 7 * DailyBucketMs
			}
		} else if bucketMs < DailyBucketMs {
			bucketMs = DailyBucketMs
		}
	}
	return effStart, bucketMs, true
}

func (s *Storage) queryRuleTrendLocked(opts RuleQueryOpts, bucketMs int64, ruleType, payload, proxy string) ([]RuleTrendPoint, error) {
	effStart, effBucket, ok := s.resolveRuleTrendWindowLocked(opts, bucketMs, ruleType, payload, proxy)
	if !ok {
		return nil, nil
	}
	subOpts := opts
	subOpts.StartMs = effStart
	buckets := make(map[int64][2]int64)
	detailStart := effStart

	if subOpts.UseSummary {
		var q strings.Builder
		var args []any
		q.WriteString("SELECT (day_start / ?) * ? AS b_ts, SUM(hit_count), SUM(miss_count) FROM rule_hit_daily WHERE 1=1")
		args = append(args, effBucket, effBucket)
		if ruleType != "" {
			q.WriteString(" AND rule_type = ? AND payload = ? AND proxy = ?")
			args = append(args, ruleType, payload, proxy)
		}
		appendRuleSQLFilters(&q, &args, subOpts.BackendID, "day_start", "day_end", effStart, subOpts.EndMs, subOpts.ExcludeDirect)
		q.WriteString(" GROUP BY b_ts")

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ts, hits, misses int64
			if err := rows.Scan(&ts, &hits, &misses); err != nil {
				_ = rows.Close()
				return nil, err
			}
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + hits, cur[1] + misses}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		covered := s.ruleSummaryCoveredEndLocked()
		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= subOpts.EndMs {
		var q strings.Builder
		var args []any
		q.WriteString("SELECT (bucket_start / ?) * ? AS b_ts, SUM(hit_count), SUM(miss_count) FROM rule_hit_buckets WHERE 1=1")
		args = append(args, effBucket, effBucket)
		if ruleType != "" {
			q.WriteString(" AND rule_type = ? AND payload = ? AND proxy = ?")
			args = append(args, ruleType, payload, proxy)
		}
		appendRuleSQLFilters(&q, &args, subOpts.BackendID, "bucket_start", "bucket_end", detailStart, subOpts.EndMs, subOpts.ExcludeDirect)
		q.WriteString(" GROUP BY b_ts")

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ts, hits, misses int64
			if err := rows.Scan(&ts, &hits, &misses); err != nil {
				_ = rows.Close()
				return nil, err
			}
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + hits, cur[1] + misses}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	for _, e := range subOpts.Buffer {
		if ruleType != "" && (e.RuleType != ruleType || e.Payload != payload || e.Proxy != proxy) {
			continue
		}
		if !matchesRuleEntry(e, subOpts) {
			continue
		}
		ts := (e.BucketStart / effBucket) * effBucket
		cur := buckets[ts]
		buckets[ts] = [2]int64{cur[0] + e.HitCount, cur[1] + e.MissCount}
	}

	return finalizeRuleTrendPoints(buckets, effStart, subOpts.EndMs, effBucket), nil
}

type RemovedRuleCleanupResult struct {
	CatalogDeleted int64
	DetailDeleted  int64
	DailyDeleted   int64
}

// ClearRemovedRuleData deletes hit buckets, daily summaries, and inactive catalog rows
// for rules that are no longer active in rule_catalog (only affecting backends that have
// at least one synced catalog entry).
func (s *Storage) ClearRemovedRuleData(backendID *int64) (RemovedRuleCleanupResult, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return RemovedRuleCleanupResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	buildCleanup := func(table string) (string, []any) {
		var q strings.Builder
		var args []any
		q.WriteString("DELETE FROM ")
		q.WriteString(table)
		q.WriteString(" WHERE EXISTS (SELECT 1 FROM rule_catalog rc_any WHERE rc_any.backend_id = ")
		q.WriteString(table)
		q.WriteString(".backend_id) AND NOT EXISTS (SELECT 1 FROM rule_catalog rc WHERE rc.backend_id = ")
		q.WriteString(table)
		q.WriteString(".backend_id AND rc.rule_type = ")
		q.WriteString(table)
		q.WriteString(".rule_type AND rc.payload = ")
		q.WriteString(table)
		q.WriteString(".payload AND rc.proxy = ")
		q.WriteString(table)
		q.WriteString(".proxy AND rc.active = 1)")
		if backendID != nil && *backendID > 0 {
			q.WriteString(" AND backend_id = ?")
			args = append(args, *backendID)
		}
		return q.String(), args
	}

	var out RemovedRuleCleanupResult

	q1, a1 := buildCleanup("rule_hit_buckets")
	r1, err := tx.Exec(q1, a1...)
	if err != nil {
		return RemovedRuleCleanupResult{}, err
	}
	out.DetailDeleted, _ = r1.RowsAffected()

	q2, a2 := buildCleanup("rule_hit_daily")
	r2, err := tx.Exec(q2, a2...)
	if err != nil {
		return RemovedRuleCleanupResult{}, err
	}
	out.DailyDeleted, _ = r2.RowsAffected()

	var r3 sql.Result
	if backendID != nil && *backendID > 0 {
		r3, err = tx.Exec(`DELETE FROM rule_catalog WHERE active = 0 AND backend_id = ?`, *backendID)
	} else {
		r3, err = tx.Exec(`DELETE FROM rule_catalog WHERE active = 0`)
	}
	if err != nil {
		return RemovedRuleCleanupResult{}, err
	}
	out.CatalogDeleted, _ = r3.RowsAffected()

	if err := tx.Commit(); err != nil {
		return RemovedRuleCleanupResult{}, err
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return out, nil
}

func finalizeRuleTrendPoints(buckets map[int64][2]int64, startMs, endMs, bucketMs int64) []RuleTrendPoint {
	if bucketMs <= 0 || startMs > endMs {
		return nil
	}
	first := (startMs / bucketMs) * bucketMs
	last := (endMs / bucketMs) * bucketMs
	count := int((last-first)/bucketMs) + 1
	if count < 0 || count > 20000 {
		count = 0
	}
	out := make([]RuleTrendPoint, 0, count)
	for t := first; t <= endMs; t += bucketMs {
		v := buckets[t]
		out = append(out, RuleTrendPoint{
			Timestamp: t,
			HitCount:  v[0],
			MissCount: v[1],
		})
	}
	return out
}
