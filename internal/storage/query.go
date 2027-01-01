package storage

import (
	"database/sql"
	"errors"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tom2almighty/mipulse/internal/mihomo"
)

type Dimension string

const (
	DimProcess  Dimension = "process"
	DimHost     Dimension = "host"
	DimOutbound Dimension = "outbound"
	DimRule     Dimension = "rule"
	DimSourceIP Dimension = "source_ip"
	DimDNSMode  Dimension = "dns_mode"
)

func (d Dimension) DetailCol() string {
	switch d {
	case DimProcess:
		return "process"
	case DimHost:
		return "host"
	case DimOutbound:
		return "outbound"
	case DimRule:
		return "rule_group"
	case DimSourceIP:
		return "source_ip"
	case DimDNSMode:
		return "dns_mode"
	default:
		return "process"
	}
}

func (d Dimension) SummaryParts() (dimName, colName string) {
	switch d {
	case DimProcess:
		return "process", "label"
	case DimHost:
		return "source_ip", "secondary_label"
	case DimOutbound:
		return "outbound", "label"
	case DimRule:
		return "rule", "label"
	case DimSourceIP:
		return "source_ip", "label"
	case DimDNSMode:
		return "dns_mode", "label"
	default:
		return "process", "label"
	}
}

func (d Dimension) EntryValue(e TrafficBucketEntry) string {
	switch d {
	case DimProcess:
		return e.Process
	case DimHost:
		return e.Host
	case DimOutbound:
		return e.Outbound
	case DimRule:
		return e.RuleGroup
	case DimSourceIP:
		return e.SourceIP
	case DimDNSMode:
		return e.DNSMode
	default:
		return e.Process
	}
}

type SortBy string

const (
	SortTotal    SortBy = "total"
	SortDownload SortBy = "download"
	SortUpload   SortBy = "upload"
	SortHits     SortBy = "hits"
)

type FlowKind string

const (
	FlowProcessToOutbound FlowKind = "process_outbound"
	FlowRuleToOutbound    FlowKind = "rule_outbound"
	FlowProcessToHost     FlowKind = "process_host"
	FlowHostToOutbound    FlowKind = "host_outbound"
)

type AggregatedRow struct {
	Label    string
	Upload   int64
	Download int64
	Total    int64
	Count    int64
}

type TrendPoint struct {
	Timestamp int64
	Upload    int64
	Download  int64
}

type FlowEdge struct {
	Source   string
	Target   string
	Upload   int64
	Download int64
	Total    int64
}

type OverviewStats struct {
	TotalUpload           int64
	TotalDownload         int64
	TotalBytes            int64
	FakeIPUpload          int64
	FakeIPDownload        int64
	FakeIPBytes           int64
	UnresolvedFakeIPBytes int64
	NormalBytes           int64
	FakeIPRatio           float64
	ProcessCount          int64
	HostCount             int64
	OutboundCount         int64
	SourceIPCount         int64
	RuleCount             int64
}

type OverviewTrendSnapshot struct {
	Overview      OverviewStats
	DNSRows       []AggregatedRow
	Trend         []TrendPoint
	BreakdownRows []AggregatedRow
}

type OverviewAnalyticsSnapshot struct {
	Rows               []AggregatedRow
	SelectedLabel      string
	AvailableDrillDims []Dimension
	ActiveDrillDim     Dimension
	Substats           []AggregatedRow
	EntityTrend        []TrendPoint
	FlowEdges          []FlowEdge
	Overview           OverviewStats
}

type QueryOpts struct {
	BackendID      *int64
	StartMs        int64
	EndMs          int64
	UseSummary     bool
	ExcludeDirect  bool
	DNSFilter      string
	DomainGrouping bool
	Buffer         []TrafficBucketEntry
}

func isDirectEntry(e TrafficBucketEntry) bool {
	return e.IsDirect ||
		strings.EqualFold(e.Outbound, mihomo.DirectOutbound) ||
		strings.Contains(strings.ToLower(e.ChainsJSON), `"direct"`)
}

func matchesEntryCommon(e TrafficBucketEntry, opts QueryOpts) bool {
	if opts.BackendID != nil && *opts.BackendID > 0 && e.BackendID != *opts.BackendID {
		return false
	}
	if e.BucketEnd <= opts.StartMs || e.BucketStart > opts.EndMs {
		return false
	}
	if opts.ExcludeDirect && isDirectEntry(e) {
		return false
	}
	df := strings.TrimSpace(opts.DNSFilter)
	if df != "" && df != "all" {
		if df == mihomo.DNSModeFakeIP {
			if !mihomo.IsFakeIPMode(e.DNSMode) {
				return false
			}
		} else if e.DNSMode != df {
			return false
		}
	}
	return true
}

func appendSQLCommonFilters(q *strings.Builder, args *[]any, backendID *int64, startCol, endCol string, startMs, endMs int64, excludeDirect bool, dnsFilter string) {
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
		q.WriteString(" AND is_direct = 0")
	}
	df := strings.TrimSpace(dnsFilter)
	if df != "" && df != "all" {
		if df == mihomo.DNSModeFakeIP {
			q.WriteString(" AND dns_mode IN ('fake-ip', 'fake-ip-unresolved')")
		} else {
			q.WriteString(" AND dns_mode = ?")
			*args = append(*args, df)
		}
	}
}

type aggMap map[string]*AggregatedRow

func (m aggMap) add(label string, up, down, count int64) {
	row, ok := m[label]
	if !ok {
		row = &AggregatedRow{Label: label}
		m[label] = row
	}
	row.Upload += up
	row.Download += down
	row.Total += up + down
	row.Count += count
}

func (m aggMap) toSortedSlice() []AggregatedRow {
	out := make([]AggregatedRow, 0, len(m))
	for _, r := range m {
		out = append(out, *r)
	}
	sortRows(out, SortTotal)
	return out
}

func sortRows(rows []AggregatedRow, by SortBy) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch by {
		case SortDownload:
			if a.Download != b.Download {
				return a.Download > b.Download
			}
		case SortUpload:
			if a.Upload != b.Upload {
				return a.Upload > b.Upload
			}
		case SortHits:
			if a.Count != b.Count {
				return a.Count > b.Count
			}
		}
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Label < b.Label
	})
}

func groupHostRows(rows []AggregatedRow) []AggregatedRow {
	m := make(aggMap, len(rows))
	for _, r := range rows {
		norm := mihomo.NormalizeHost(r.Label)
		m.add(norm, r.Upload, r.Download, r.Count)
	}
	return m.toSortedSlice()
}

func filterUnknownRuleRows(rows []AggregatedRow) []AggregatedRow {
	out := rows[:0]
	for _, r := range rows {
		if r.Label != mihomo.UnknownRuleGroup {
			out = append(out, r)
		}
	}
	return out
}

func (s *Storage) queryAggregateLocked(dim Dimension, opts QueryOpts, covered int64) ([]AggregatedRow, error) {
	m := make(aggMap)
	detailStart := opts.StartMs

	if opts.UseSummary {
		sumDim, sumCol := dim.SummaryParts()
		var q strings.Builder
		args := make([]any, 0, 5)
		q.WriteString("SELECT ")
		q.WriteString(sumCol)
		q.WriteString(", SUM(upload), SUM(download), SUM(hit_count) FROM traffic_daily WHERE dimension = ?")
		args = append(args, sumDim)
		appendSQLCommonFilters(&q, &args, opts.BackendID, "day_start", "day_end", opts.StartMs, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		q.WriteString(" GROUP BY ")
		q.WriteString(sumCol)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var label string
			var up, down, cnt int64
			if err := rows.Scan(&label, &up, &down, &cnt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			m.add(label, up, down, cnt)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= opts.EndMs {
		col := dim.DetailCol()
		var q strings.Builder
		var args []any
		q.WriteString("SELECT ")
		q.WriteString(col)
		q.WriteString(", SUM(upload), SUM(download), SUM(hit_count) FROM traffic_buckets WHERE 1=1")
		appendSQLCommonFilters(&q, &args, opts.BackendID, "bucket_start", "bucket_end", detailStart, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		q.WriteString(" GROUP BY ")
		q.WriteString(col)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var label string
			var up, down, cnt int64
			if err := rows.Scan(&label, &up, &down, &cnt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			m.add(label, up, down, cnt)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	for _, e := range opts.Buffer {
		if !matchesEntryCommon(e, opts) {
			continue
		}
		m.add(dim.EntryValue(e), e.Upload, e.Download, e.HitCount)
	}

	res := m.toSortedSlice()
	if dim == DimHost && opts.DomainGrouping {
		res = groupHostRows(res)
	}
	if dim == DimRule {
		res = filterUnknownRuleRows(res)
	}
	return res, nil
}

func (s *Storage) QueryAggregate(dim Dimension, opts QueryOpts) ([]AggregatedRow, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return nil, sql.ErrConnDone
	}
	var covered int64
	if opts.UseSummary {
		covered = s.summaryCoveredEndLocked()
	}
	return s.queryAggregateLocked(dim, opts, covered)
}

func AvailableDrillDims(dim Dimension, useSummary bool, primaryLabel string, domainGrouping bool) []Dimension {
	_, err := netip.ParseAddr(strings.TrimSpace(primaryLabel))
	isIP := err == nil

	if !useSummary {
		switch dim {
		case DimProcess:
			return []Dimension{DimHost, DimOutbound, DimRule, DimSourceIP}
		case DimHost:
			if domainGrouping && !isIP {
				return []Dimension{DimHost, DimProcess, DimOutbound, DimRule}
			}
			return []Dimension{DimProcess, DimOutbound, DimRule, DimSourceIP}
		case DimOutbound:
			return []Dimension{DimProcess, DimHost, DimRule, DimSourceIP}
		case DimRule:
			return []Dimension{DimHost, DimOutbound, DimProcess}
		case DimSourceIP, DimDNSMode:
			return []Dimension{DimHost, DimProcess, DimOutbound}
		default:
			return []Dimension{DimHost, DimOutbound}
		}
	}

	switch dim {
	case DimProcess:
		return []Dimension{DimHost, DimOutbound}
	case DimHost:
		if domainGrouping && !isIP {
			return []Dimension{DimHost, DimProcess}
		}
		return []Dimension{DimProcess}
	case DimOutbound:
		return []Dimension{DimHost, DimProcess}
	case DimRule:
		return []Dimension{DimHost, DimOutbound}
	case DimSourceIP, DimDNSMode:
		return []Dimension{DimHost}
	default:
		return []Dimension{DimHost}
	}
}

func effectiveDrillDim(dim Dimension, targetDim Dimension, useSummary bool, primaryLabel string, domainGrouping bool) Dimension {
	avail := AvailableDrillDims(dim, useSummary, primaryLabel, domainGrouping)
	if slices.Contains(avail, targetDim) {
		return targetDim
	}
	if len(avail) > 0 {
		return avail[0]
	}
	return DimHost
}

func hostGroupedMatch(host, primary string) bool {
	return host == primary || strings.HasSuffix(host, "."+primary)
}

func (s *Storage) querySubstatsLocked(dim Dimension, primaryLabel string, targetDim Dimension, opts QueryOpts, covered int64) ([]AggregatedRow, error) {
	effTarget := effectiveDrillDim(dim, targetDim, opts.UseSummary, primaryLabel, opts.DomainGrouping)
	_, ipErr := netip.ParseAddr(strings.TrimSpace(primaryLabel))
	groupedHost := dim == DimHost && opts.DomainGrouping && ipErr != nil

	m := make(aggMap)
	detailStart := opts.StartMs

	if opts.UseSummary {
		var sumDim, selectCol, whereClause string
		var extraArgs []any
		switch {
		case dim == DimProcess && effTarget == DimOutbound:
			sumDim, selectCol, whereClause = "process_outbound", "secondary_label", "label = ?"
			extraArgs = []any{primaryLabel}
		case dim == DimOutbound && effTarget == DimProcess:
			sumDim, selectCol, whereClause = "process_outbound", "label", "secondary_label = ?"
			extraArgs = []any{primaryLabel}
		case dim == DimRule && effTarget == DimOutbound:
			sumDim, selectCol, whereClause = "rule_outbound", "secondary_label", "label = ?"
			extraArgs = []any{primaryLabel}
		case dim == DimHost && effTarget == DimHost && groupedHost:
			sumDim, selectCol, whereClause = "source_ip", "secondary_label", "(secondary_label = ? OR secondary_label LIKE ?)"
			extraArgs = []any{primaryLabel, "%." + primaryLabel}
		case dim == DimHost && effTarget == DimProcess:
			sumDim, selectCol = "process", "label"
			if groupedHost {
				whereClause = "(secondary_label = ? OR secondary_label LIKE ?)"
				extraArgs = []any{primaryLabel, "%." + primaryLabel}
			} else {
				whereClause = "secondary_label = ?"
				extraArgs = []any{primaryLabel}
			}
		default:
			sumDim, _ = dim.SummaryParts()
			selectCol = "secondary_label"
			whereClause = "label = ?"
			extraArgs = []any{primaryLabel}
		}

		var q strings.Builder
		args := make([]any, 0, 1+len(extraArgs)+4)
		q.WriteString("SELECT ")
		q.WriteString(selectCol)
		q.WriteString(", SUM(upload), SUM(download), SUM(hit_count) FROM traffic_daily WHERE dimension = ? AND ")
		q.WriteString(whereClause)
		args = append(args, sumDim)
		args = append(args, extraArgs...)
		appendSQLCommonFilters(&q, &args, opts.BackendID, "day_start", "day_end", opts.StartMs, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		q.WriteString(" GROUP BY ")
		q.WriteString(selectCol)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var label string
			var up, down, cnt int64
			if err := rows.Scan(&label, &up, &down, &cnt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			m.add(label, up, down, cnt)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= opts.EndMs {
		pCol := dim.DetailCol()
		tCol := effTarget.DetailCol()
		var q strings.Builder
		var args []any
		if groupedHost {
			q.WriteString("SELECT ")
			q.WriteString(tCol)
			q.WriteString(", SUM(upload), SUM(download), SUM(hit_count) FROM traffic_buckets WHERE (host = ? OR host LIKE ?)")
			args = append(args, primaryLabel, "%."+primaryLabel)
		} else {
			q.WriteString("SELECT ")
			q.WriteString(tCol)
			q.WriteString(", SUM(upload), SUM(download), SUM(hit_count) FROM traffic_buckets WHERE ")
			q.WriteString(pCol)
			q.WriteString(" = ?")
			args = append(args, primaryLabel)
		}
		appendSQLCommonFilters(&q, &args, opts.BackendID, "bucket_start", "bucket_end", detailStart, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		q.WriteString(" GROUP BY ")
		q.WriteString(tCol)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var label string
			var up, down, cnt int64
			if err := rows.Scan(&label, &up, &down, &cnt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			m.add(label, up, down, cnt)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	for _, e := range opts.Buffer {
		if !matchesEntryCommon(e, opts) {
			continue
		}
		var match bool
		if groupedHost {
			match = hostGroupedMatch(e.Host, primaryLabel)
		} else {
			match = dim.EntryValue(e) == primaryLabel
		}
		if match {
			m.add(effTarget.EntryValue(e), e.Upload, e.Download, e.HitCount)
		}
	}

	res := m.toSortedSlice()
	if effTarget == DimHost && dim != DimHost && opts.DomainGrouping {
		res = groupHostRows(res)
	}
	if effTarget == DimRule {
		res = filterUnknownRuleRows(res)
	}
	return res, nil
}

func (s *Storage) QuerySubstats(dim Dimension, primaryLabel string, targetDim Dimension, opts QueryOpts) ([]AggregatedRow, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return nil, sql.ErrConnDone
	}
	var covered int64
	if opts.UseSummary {
		covered = s.summaryCoveredEndLocked()
	}
	return s.querySubstatsLocked(dim, primaryLabel, targetDim, opts, covered)
}

func (s *Storage) queryDistinctCountLocked(dim Dimension, opts QueryOpts, covered int64) (int64, error) {
	seen := make(map[string]struct{})
	addLabel := func(label string) {
		if dim == DimHost && opts.DomainGrouping {
			label = mihomo.NormalizeHost(label)
		}
		seen[label] = struct{}{}
	}
	detailStart := opts.StartMs

	if opts.UseSummary {
		sumDim, sumCol := dim.SummaryParts()
		var q strings.Builder
		args := make([]any, 0, 5)
		q.WriteString("SELECT DISTINCT ")
		q.WriteString(sumCol)
		q.WriteString(" FROM traffic_daily WHERE dimension = ?")
		args = append(args, sumDim)
		appendSQLCommonFilters(&q, &args, opts.BackendID, "day_start", "day_end", opts.StartMs, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var label string
			if err := rows.Scan(&label); err != nil {
				_ = rows.Close()
				return 0, err
			}
			addLabel(label)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return 0, err
		}
		_ = rows.Close()

		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= opts.EndMs {
		col := dim.DetailCol()
		var q strings.Builder
		var args []any
		q.WriteString("SELECT DISTINCT ")
		q.WriteString(col)
		q.WriteString(" FROM traffic_buckets WHERE 1=1")
		appendSQLCommonFilters(&q, &args, opts.BackendID, "bucket_start", "bucket_end", detailStart, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var label string
			if err := rows.Scan(&label); err != nil {
				_ = rows.Close()
				return 0, err
			}
			addLabel(label)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return 0, err
		}
		_ = rows.Close()
	}

	for _, e := range opts.Buffer {
		if !matchesEntryCommon(e, opts) {
			continue
		}
		addLabel(dim.EntryValue(e))
	}

	return int64(len(seen)), nil
}

func (s *Storage) queryOverviewFromDNSLocked(dnsRows []AggregatedRow, opts QueryOpts, covered, knownProcCount, knownHostCount int64) (OverviewStats, error) {
	var ov OverviewStats
	for _, r := range dnsRows {
		ov.TotalUpload += r.Upload
		ov.TotalDownload += r.Download
		ov.TotalBytes += r.Total
		if mihomo.IsFakeIPMode(r.Label) {
			ov.FakeIPUpload += r.Upload
			ov.FakeIPDownload += r.Download
			ov.FakeIPBytes += r.Total
			if r.Label == mihomo.DNSModeFakeIPUnres {
				ov.UnresolvedFakeIPBytes += r.Total
			}
		} else if r.Label == mihomo.DNSModeNormal {
			ov.NormalBytes += r.Total
		}
	}
	if ov.TotalBytes > 0 {
		ov.FakeIPRatio = float64(ov.FakeIPBytes) / float64(ov.TotalBytes)
	}

	if knownProcCount >= 0 {
		ov.ProcessCount = knownProcCount
	} else {
		cnt, err := s.queryDistinctCountLocked(DimProcess, opts, covered)
		if err != nil {
			return ov, err
		}
		ov.ProcessCount = cnt
	}

	if knownHostCount >= 0 {
		ov.HostCount = knownHostCount
	} else {
		cnt, err := s.queryDistinctCountLocked(DimHost, opts, covered)
		if err != nil {
			return ov, err
		}
		ov.HostCount = cnt
	}
	return ov, nil
}

func (s *Storage) QueryOverview(opts QueryOpts) (OverviewStats, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return OverviewStats{}, sql.ErrConnDone
	}
	var covered int64
	if opts.UseSummary {
		covered = s.summaryCoveredEndLocked()
	}
	dnsRows, err := s.queryAggregateLocked(DimDNSMode, opts, covered)
	if err != nil {
		return OverviewStats{}, err
	}
	return s.queryOverviewFromDNSLocked(dnsRows, opts, covered, -1, -1)
}

func (s *Storage) resolveTrendWindowLocked(opts QueryOpts, bucketMs int64) (effStart int64, effBucketMs int64, ok bool) {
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
		q1.WriteString("SELECT MIN(day_start) FROM traffic_daily WHERE 1=1")
		appendSQLCommonFilters(&q1, &a1, opts.BackendID, "day_start", "day_end", 0, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		var dMin sql.NullInt64
		if err := s.readDB.QueryRow(q1.String(), a1...).Scan(&dMin); err == nil && dMin.Valid {
			updateMin(dMin.Int64)
		}

		var q2 strings.Builder
		var a2 []any
		q2.WriteString("SELECT MIN(bucket_start) FROM traffic_buckets WHERE 1=1")
		appendSQLCommonFilters(&q2, &a2, opts.BackendID, "bucket_start", "bucket_end", 0, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		var bMin sql.NullInt64
		if err := s.readDB.QueryRow(q2.String(), a2...).Scan(&bMin); err == nil && bMin.Valid {
			updateMin(bMin.Int64)
		}

		for _, e := range opts.Buffer {
			if matchesEntryCommon(e, QueryOpts{
				BackendID:     opts.BackendID,
				StartMs:       0,
				EndMs:         opts.EndMs,
				ExcludeDirect: opts.ExcludeDirect,
				DNSFilter:     opts.DNSFilter,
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

func finalizeTrendPoints(buckets map[int64][2]int64, startMs, endMs, bucketMs int64) []TrendPoint {
	if bucketMs <= 0 || startMs > endMs {
		return nil
	}
	first := (startMs / bucketMs) * bucketMs
	last := (endMs / bucketMs) * bucketMs
	count := int((last-first)/bucketMs) + 1
	if count < 0 || count > 20000 {
		count = 0
	}
	out := make([]TrendPoint, 0, count)
	for t := first; t <= endMs; t += bucketMs {
		v := buckets[t]
		out = append(out, TrendPoint{
			Timestamp: t,
			Upload:    v[0],
			Download:  v[1],
		})
	}
	return out
}

func (s *Storage) queryTrendLocked(opts QueryOpts, bucketMs, covered int64) ([]TrendPoint, error) {
	effStart, effBucket, ok := s.resolveTrendWindowLocked(opts, bucketMs)
	if !ok {
		return nil, nil
	}
	subOpts := opts
	subOpts.StartMs = effStart
	buckets := make(map[int64][2]int64)
	detailStart := effStart

	if subOpts.UseSummary {
		var q strings.Builder
		args := make([]any, 0, 6)
		q.WriteString("SELECT (day_start / ?) * ? AS b_ts, SUM(upload), SUM(download) FROM traffic_daily WHERE dimension = 'total'")
		args = append(args, effBucket, effBucket)
		appendSQLCommonFilters(&q, &args, subOpts.BackendID, "day_start", "day_end", effStart, subOpts.EndMs, subOpts.ExcludeDirect, subOpts.DNSFilter)
		q.WriteString(" GROUP BY b_ts")

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ts, up, down int64
			if err := rows.Scan(&ts, &up, &down); err != nil {
				_ = rows.Close()
				return nil, err
			}
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + up, cur[1] + down}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= subOpts.EndMs {
		var q strings.Builder
		args := make([]any, 0, 6)
		q.WriteString("SELECT (bucket_start / ?) * ? AS b_ts, SUM(upload), SUM(download) FROM traffic_buckets WHERE 1=1")
		args = append(args, effBucket, effBucket)
		appendSQLCommonFilters(&q, &args, subOpts.BackendID, "bucket_start", "bucket_end", detailStart, subOpts.EndMs, subOpts.ExcludeDirect, subOpts.DNSFilter)
		q.WriteString(" GROUP BY b_ts")

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ts, up, down int64
			if err := rows.Scan(&ts, &up, &down); err != nil {
				_ = rows.Close()
				return nil, err
			}
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + up, cur[1] + down}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	for _, e := range subOpts.Buffer {
		if !matchesEntryCommon(e, subOpts) {
			continue
		}
		ts := (e.BucketStart / effBucket) * effBucket
		cur := buckets[ts]
		buckets[ts] = [2]int64{cur[0] + e.Upload, cur[1] + e.Download}
	}

	return finalizeTrendPoints(buckets, effStart, subOpts.EndMs, effBucket), nil
}

func (s *Storage) QueryTrend(opts QueryOpts, bucketMs int64) ([]TrendPoint, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return nil, sql.ErrConnDone
	}
	var covered int64
	if opts.UseSummary {
		covered = s.summaryCoveredEndLocked()
	}
	return s.queryTrendLocked(opts, bucketMs, covered)
}

func (s *Storage) queryEntityTrendLocked(dim Dimension, label string, opts QueryOpts, bucketMs, covered int64) ([]TrendPoint, error) {
	effStart, effBucket, ok := s.resolveTrendWindowLocked(opts, bucketMs)
	if !ok {
		return nil, nil
	}
	subOpts := opts
	subOpts.StartMs = effStart
	_, ipErr := netip.ParseAddr(strings.TrimSpace(label))
	groupedHost := dim == DimHost && subOpts.DomainGrouping && ipErr != nil

	buckets := make(map[int64][2]int64)
	detailStart := effStart

	if subOpts.UseSummary {
		sumDim, sumCol := dim.SummaryParts()
		var q strings.Builder
		var args []any
		if groupedHost {
			q.WriteString("SELECT (day_start / ?) * ? AS b_ts, SUM(upload), SUM(download) FROM traffic_daily WHERE dimension = ? AND (")
			q.WriteString(sumCol)
			q.WriteString(" = ? OR ")
			q.WriteString(sumCol)
			q.WriteString(" LIKE ?)")
			args = append(args, effBucket, effBucket, sumDim, label, "%."+label)
		} else {
			q.WriteString("SELECT (day_start / ?) * ? AS b_ts, SUM(upload), SUM(download) FROM traffic_daily WHERE dimension = ? AND ")
			q.WriteString(sumCol)
			q.WriteString(" = ?")
			args = append(args, effBucket, effBucket, sumDim, label)
		}
		appendSQLCommonFilters(&q, &args, subOpts.BackendID, "day_start", "day_end", effStart, subOpts.EndMs, subOpts.ExcludeDirect, subOpts.DNSFilter)
		q.WriteString(" GROUP BY b_ts")

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ts, up, down int64
			if err := rows.Scan(&ts, &up, &down); err != nil {
				_ = rows.Close()
				return nil, err
			}
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + up, cur[1] + down}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= subOpts.EndMs {
		col := dim.DetailCol()
		var q strings.Builder
		var args []any
		if groupedHost {
			q.WriteString("SELECT (bucket_start / ?) * ? AS b_ts, SUM(upload), SUM(download) FROM traffic_buckets WHERE (host = ? OR host LIKE ?)")
			args = append(args, effBucket, effBucket, label, "%."+label)
		} else {
			q.WriteString("SELECT (bucket_start / ?) * ? AS b_ts, SUM(upload), SUM(download) FROM traffic_buckets WHERE ")
			q.WriteString(col)
			q.WriteString(" = ?")
			args = append(args, effBucket, effBucket, label)
		}
		appendSQLCommonFilters(&q, &args, subOpts.BackendID, "bucket_start", "bucket_end", detailStart, subOpts.EndMs, subOpts.ExcludeDirect, subOpts.DNSFilter)
		q.WriteString(" GROUP BY b_ts")

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ts, up, down int64
			if err := rows.Scan(&ts, &up, &down); err != nil {
				_ = rows.Close()
				return nil, err
			}
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + up, cur[1] + down}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	for _, e := range subOpts.Buffer {
		if !matchesEntryCommon(e, subOpts) {
			continue
		}
		var match bool
		if groupedHost {
			match = hostGroupedMatch(e.Host, label)
		} else {
			match = dim.EntryValue(e) == label
		}
		if match {
			ts := (e.BucketStart / effBucket) * effBucket
			cur := buckets[ts]
			buckets[ts] = [2]int64{cur[0] + e.Upload, cur[1] + e.Download}
		}
	}

	return finalizeTrendPoints(buckets, effStart, subOpts.EndMs, effBucket), nil
}

func (s *Storage) queryFlowEdgesLocked(kind FlowKind, opts QueryOpts, covered int64) ([]FlowEdge, error) {
	type edgeKey struct {
		src, dst string
	}
	edges := make(map[edgeKey][2]int64)
	addEdge := func(src, dst string, up, down int64) {
		if kind == FlowRuleToOutbound && src == mihomo.UnknownRuleGroup {
			return
		}
		if kind == FlowProcessToHost && opts.DomainGrouping {
			dst = mihomo.NormalizeHost(dst)
		}
		if kind == FlowHostToOutbound && opts.DomainGrouping {
			src = mihomo.NormalizeHost(src)
		}
		k := edgeKey{src: src, dst: dst}
		cur := edges[k]
		edges[k] = [2]int64{cur[0] + up, cur[1] + down}
	}

	var sumDim, srcCol, dstCol string
	switch kind {
	case FlowProcessToOutbound:
		sumDim, srcCol, dstCol = "process_outbound", "process", "outbound"
	case FlowRuleToOutbound:
		sumDim, srcCol, dstCol = "rule_outbound", "rule_group", "outbound"
	case FlowProcessToHost:
		sumDim, srcCol, dstCol = "process", "process", "host"
	case FlowHostToOutbound:
		sumDim, srcCol, dstCol = "outbound", "host", "outbound"
	default:
		sumDim, srcCol, dstCol = "process_outbound", "process", "outbound"
	}

	detailStart := opts.StartMs
	if opts.UseSummary {
		dailyCols := "label, secondary_label"
		if kind == FlowHostToOutbound {
			dailyCols = "secondary_label, label"
		}
		var q strings.Builder
		args := make([]any, 0, 5)
		q.WriteString("SELECT ")
		q.WriteString(dailyCols)
		q.WriteString(", SUM(upload), SUM(download) FROM traffic_daily WHERE dimension = ?")
		args = append(args, sumDim)
		appendSQLCommonFilters(&q, &args, opts.BackendID, "day_start", "day_end", opts.StartMs, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		q.WriteString(" GROUP BY ")
		q.WriteString(dailyCols)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var src, dst string
			var up, down int64
			if err := rows.Scan(&src, &dst, &up, &down); err != nil {
				_ = rows.Close()
				return nil, err
			}
			addEdge(src, dst, up, down)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		if covered > detailStart {
			detailStart = covered
		}
	}

	if detailStart <= opts.EndMs {
		var q strings.Builder
		var args []any
		q.WriteString("SELECT ")
		q.WriteString(srcCol)
		q.WriteString(", ")
		q.WriteString(dstCol)
		q.WriteString(", SUM(upload), SUM(download) FROM traffic_buckets WHERE 1=1")
		appendSQLCommonFilters(&q, &args, opts.BackendID, "bucket_start", "bucket_end", detailStart, opts.EndMs, opts.ExcludeDirect, opts.DNSFilter)
		q.WriteString(" GROUP BY ")
		q.WriteString(srcCol)
		q.WriteString(", ")
		q.WriteString(dstCol)

		rows, err := s.readDB.Query(q.String(), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var src, dst string
			var up, down int64
			if err := rows.Scan(&src, &dst, &up, &down); err != nil {
				_ = rows.Close()
				return nil, err
			}
			addEdge(src, dst, up, down)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	for _, e := range opts.Buffer {
		if !matchesEntryCommon(e, opts) {
			continue
		}
		var src, dst string
		switch kind {
		case FlowProcessToOutbound:
			src, dst = e.Process, e.Outbound
		case FlowRuleToOutbound:
			src, dst = e.RuleGroup, e.Outbound
		case FlowProcessToHost:
			src, dst = e.Process, e.Host
		case FlowHostToOutbound:
			src, dst = e.Host, e.Outbound
		}
		addEdge(src, dst, e.Upload, e.Download)
	}

	out := make([]FlowEdge, 0, len(edges))
	for k, v := range edges {
		out = append(out, FlowEdge{
			Source:   k.src,
			Target:   k.dst,
			Upload:   v[0],
			Download: v[1],
			Total:    v[0] + v[1],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].Target < out[j].Target
	})
	return out, nil
}

func (s *Storage) QueryOverviewTrendSnapshot(opts QueryOpts, bucketMs int64, breakdownDim Dimension) (OverviewTrendSnapshot, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return OverviewTrendSnapshot{}, sql.ErrConnDone
	}

	var covered int64
	if opts.UseSummary {
		covered = s.summaryCoveredEndLocked()
	}

	dnsRows, err := s.queryAggregateLocked(DimDNSMode, opts, covered)
	if err != nil {
		return OverviewTrendSnapshot{}, err
	}
	breakdown, err := s.queryAggregateLocked(breakdownDim, opts, covered)
	if err != nil {
		return OverviewTrendSnapshot{}, err
	}
	fullBreakdownCount := int64(len(breakdown))
	if len(breakdown) > 12 {
		breakdown = breakdown[:12]
	}

	knownProc, knownHost := int64(-1), int64(-1)
	switch breakdownDim {
	case DimProcess:
		knownProc = fullBreakdownCount
	case DimHost:
		knownHost = fullBreakdownCount
	}
	ov, err := s.queryOverviewFromDNSLocked(dnsRows, opts, covered, knownProc, knownHost)
	if err != nil {
		return OverviewTrendSnapshot{}, err
	}
	trend, err := s.queryTrendLocked(opts, bucketMs, covered)
	if err != nil {
		return OverviewTrendSnapshot{}, err
	}

	return OverviewTrendSnapshot{
		Overview:      ov,
		DNSRows:       dnsRows,
		Trend:         trend,
		BreakdownRows: breakdown,
	}, nil
}

func (s *Storage) QueryOverviewAnalyticsSnapshot(
	opts QueryOpts,
	bucketMs int64,
	dim Dimension,
	sortBy SortBy,
	explicitSel string,
	isCompact bool,
	drillDim Dimension,
	includeFlow bool,
	flowKind FlowKind,
) (OverviewAnalyticsSnapshot, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return OverviewAnalyticsSnapshot{}, sql.ErrConnDone
	}

	var covered int64
	if opts.UseSummary {
		covered = s.summaryCoveredEndLocked()
	}

	rows, err := s.queryAggregateLocked(dim, opts, covered)
	if err != nil {
		return OverviewAnalyticsSnapshot{}, err
	}
	sortRows(rows, sortBy)

	selected := ""
	if explicitSel != "" {
		for _, r := range rows {
			if r.Label == explicitSel {
				selected = explicitSel
				break
			}
		}
	}
	if selected == "" && !isCompact && len(rows) > 0 {
		selected = rows[0].Label
	}

	var availDrill []Dimension
	var activeDrill Dimension
	var substats []AggregatedRow
	var entityTrend []TrendPoint

	if selected != "" {
		availDrill = AvailableDrillDims(dim, opts.UseSummary, selected, opts.DomainGrouping)
		activeDrill = effectiveDrillDim(dim, drillDim, opts.UseSummary, selected, opts.DomainGrouping)
		substats, err = s.querySubstatsLocked(dim, selected, activeDrill, opts, covered)
		if err != nil {
			return OverviewAnalyticsSnapshot{}, err
		}
		sortRows(substats, sortBy)
		entityTrend, err = s.queryEntityTrendLocked(dim, selected, opts, bucketMs, covered)
		if err != nil {
			return OverviewAnalyticsSnapshot{}, err
		}
	}

	var flowEdges []FlowEdge
	if includeFlow {
		flowEdges, err = s.queryFlowEdgesLocked(flowKind, opts, covered)
		if err != nil {
			return OverviewAnalyticsSnapshot{}, err
		}
	}

	dnsRows, err := s.queryAggregateLocked(DimDNSMode, opts, covered)
	if err != nil {
		return OverviewAnalyticsSnapshot{}, err
	}
	knownProc, knownHost := int64(-1), int64(-1)
	switch dim {
	case DimProcess:
		knownProc = int64(len(rows))
	case DimHost:
		knownHost = int64(len(rows))
	}
	ov, err := s.queryOverviewFromDNSLocked(dnsRows, opts, covered, knownProc, knownHost)
	if err != nil {
		return OverviewAnalyticsSnapshot{}, err
	}

	return OverviewAnalyticsSnapshot{
		Rows:               rows,
		SelectedLabel:      selected,
		AvailableDrillDims: availDrill,
		ActiveDrillDim:     activeDrill,
		Substats:           substats,
		EntityTrend:        entityTrend,
		FlowEdges:          flowEdges,
		Overview:           ov,
	}, nil
}

// ParseDateRangeMs parses optional YYYY-MM-DD strings in local timezone into UTC millisecond bounds.
func ParseDateRangeMs(startStr, endStr string) (startMs *int64, endMs *int64, err error) {
	sTrim := strings.TrimSpace(startStr)
	eTrim := strings.TrimSpace(endStr)
	if sTrim != "" {
		t, err := time.ParseInLocation("2006-01-02", sTrim, time.Local)
		if err != nil {
			return nil, nil, err
		}
		v := t.UnixMilli()
		startMs = &v
	}
	if eTrim != "" {
		t, err := time.ParseInLocation("2006-01-02", eTrim, time.Local)
		if err != nil {
			return nil, nil, err
		}
		endDay := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999000000, time.Local)
		v := endDay.UnixMilli()
		endMs = &v
	}
	if startMs != nil && endMs != nil && *startMs > *endMs {
		return nil, nil, errors.New("start date must be <= end date")
	}
	return startMs, endMs, nil
}
