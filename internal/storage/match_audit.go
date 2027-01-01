package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/tom2almighty/mipulse/internal/mihomo"
)

const (
	MatchStatusPending  = "pending"
	MatchStatusResolved = "resolved"
	MatchStatusIgnored  = "ignored"
)

type MatchSortBy string

const (
	MatchSortHits    MatchSortBy = "hits"
	MatchSortTraffic MatchSortBy = "traffic"
	MatchSortRecent  MatchSortBy = "recent"
)

type MatchExportFormat string

const (
	MatchExportYAML      MatchExportFormat = "yaml"
	MatchExportClassical MatchExportFormat = "classical"
	MatchExportDomainSet MatchExportFormat = "domain"
)

type MatchDimension string

const (
	MatchDimAll     MatchDimension = "all"
	MatchDimDomain  MatchDimension = "domain"
	MatchDimProcess MatchDimension = "process"
	MatchDimIP      MatchDimension = "ip"
)

type MatchRecord struct {
	Key          string
	BackendID    int64
	Host         string
	Process      string
	LastOutbound string
	LastDstIP    string
	DNSMode      string
	FirstSeen    int64
	LastSeen     int64
	HitCount     int64
	Upload       int64
	Download     int64
	Total        int64
	Status       string
	UpdatedAt    int64
	SubCount     int // Distinct hostnames merged (domain grouping or process aggregation)
	IsProcessRow bool
}

type MatchAuditQuery struct {
	BackendID     *int64
	Dimension     MatchDimension // "all", "domain", "process", "ip"
	ProcessFilter string         // optional exact process filter for non-process dimensions
	Status        string         // "", "pending", "resolved", "ignored"
	Search        string
	SortBy        MatchSortBy
	GroupDomain   bool
	TrafficBuffer []TrafficBucketEntry
}

type MatchAuditSnapshot struct {
	PendingCount  int
	ResolvedCount int
	IgnoredCount  int
	TotalCount    int
	Processes     []string // distinct processes sorted by hit count
	Rows          []MatchRecord
}

func (s *Storage) backfillMatchRecordsIfEmptyLocked() error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM match_records`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	dstIPExpr := `''`
	if hasDstIP, err := s.tableHasColumnLocked("traffic_buckets", "destination_ip"); err == nil && hasDstIP {
		dstIPExpr = `MAX(destination_ip)`
	}
	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO match_records (
			backend_id, host, process, last_outbound, last_dst_ip, dns_mode,
			first_seen, last_seen, hit_count, upload, download, status, updated_at
		)
		SELECT
			backend_id,
			TRIM(host) AS h,
			TRIM(process) AS p,
			MAX(outbound),
			` + dstIPExpr + `,
			MAX(dns_mode),
			MIN(bucket_start),
			MAX(bucket_end),
			SUM(hit_count),
			SUM(upload),
			SUM(download),
			'pending',
			MAX(bucket_end)
		FROM traffic_buckets
		WHERE LOWER(rule_group) = 'match' AND TRIM(host) != ''
		GROUP BY backend_id, h, p
	`)
	return err
}

func normalizeMatchStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case MatchStatusResolved:
		return MatchStatusResolved
	case MatchStatusIgnored:
		return MatchStatusIgnored
	default:
		return MatchStatusPending
	}
}

func (s *Storage) QueryMatchPendingCount(backendID *int64, groupDomain bool, buf []TrafficBucketEntry) (int, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return 0, sql.ErrConnDone
	}

	keyFor := func(host, proc string) string {
		if groupDomain {
			if _, ipErr := netip.ParseAddr(strings.TrimSpace(host)); ipErr != nil {
				return mihomo.NormalizeHost(host)
			}
		}
		return host + "\x00" + proc
	}

	q := `SELECT host, process FROM match_records WHERE status = 'pending'`
	var args []any
	if backendID != nil && *backendID > 0 {
		q += ` AND backend_id = ?`
		args = append(args, *backendID)
	}
	rows, err := s.readDB.Query(q, args...)
	if err != nil {
		return 0, err
	}
	seen := make(map[string]struct{})
	for rows.Next() {
		var host, proc string
		if err := rows.Scan(&host, &proc); err != nil {
			_ = rows.Close()
			return 0, err
		}
		seen[keyFor(host, proc)] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()

	for _, e := range buf {
		if !strings.EqualFold(e.RuleGroup, "match") {
			continue
		}
		if backendID != nil && *backendID > 0 && e.BackendID != *backendID {
			continue
		}
		host := strings.TrimSpace(e.Host)
		if host == "" {
			continue
		}
		proc := strings.TrimSpace(e.Process)
		k := keyFor(host, proc)
		if _, ok := seen[k]; ok {
			continue
		}
		var status string
		err := s.readDB.QueryRow(
			`SELECT status FROM match_records WHERE backend_id = ? AND host = ? AND process = ?`,
			e.BackendID, host, proc,
		).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && normalizeMatchStatus(status) == MatchStatusPending) {
			seen[k] = struct{}{}
		}
	}

	return len(seen), nil
}

func (s *Storage) QueryMatchAudit(opts MatchAuditQuery) (MatchAuditSnapshot, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return MatchAuditSnapshot{}, sql.ErrConnDone
	}

	dim := opts.Dimension
	if dim == "" {
		dim = MatchDimAll
	}
	procFilter := strings.TrimSpace(opts.ProcessFilter)
	pushProcFilter := dim != MatchDimProcess && procFilter != ""

	// When pushing process filter into SQL, collect distinct processes separately for the dropdown.
	procHits := make(map[string]int64)
	if pushProcFilter {
		pq := `SELECT process, SUM(hit_count) FROM match_records WHERE process != ''`
		var pArgs []any
		if opts.BackendID != nil && *opts.BackendID > 0 {
			pq += ` AND backend_id = ?`
			pArgs = append(pArgs, *opts.BackendID)
		}
		pq += ` GROUP BY process`
		pRows, err := s.readDB.Query(pq, pArgs...)
		if err != nil {
			return MatchAuditSnapshot{}, err
		}
		for pRows.Next() {
			var p string
			var hits int64
			if err := pRows.Scan(&p, &hits); err != nil {
				_ = pRows.Close()
				return MatchAuditSnapshot{}, err
			}
			procHits[p] += hits
		}
		if err := pRows.Err(); err != nil {
			_ = pRows.Close()
			return MatchAuditSnapshot{}, err
		}
		_ = pRows.Close()
	}

	type rawKey struct {
		backendID int64
		host      string
		process   string
	}
	merged := make(map[rawKey]*MatchRecord)

	q := `
		SELECT backend_id, host, process, last_outbound, last_dst_ip, dns_mode,
		       first_seen, last_seen, hit_count, upload, download, status, updated_at
		FROM match_records
	`
	var clauses []string
	args := make([]any, 0, 2)
	if opts.BackendID != nil && *opts.BackendID > 0 {
		clauses = append(clauses, `backend_id = ?`)
		args = append(args, *opts.BackendID)
	}
	if pushProcFilter {
		clauses = append(clauses, `LOWER(process) = LOWER(?)`)
		args = append(args, procFilter)
	}
	if len(clauses) > 0 {
		q += ` WHERE ` + strings.Join(clauses, ` AND `)
	}

	rows, err := s.readDB.Query(q, args...)
	if err != nil {
		return MatchAuditSnapshot{}, err
	}
	for rows.Next() {
		var r MatchRecord
		if err := rows.Scan(
			&r.BackendID, &r.Host, &r.Process, &r.LastOutbound, &r.LastDstIP, &r.DNSMode,
			&r.FirstSeen, &r.LastSeen, &r.HitCount, &r.Upload, &r.Download, &r.Status, &r.UpdatedAt,
		); err != nil {
			_ = rows.Close()
			return MatchAuditSnapshot{}, err
		}
		r.Status = normalizeMatchStatus(r.Status)
		r.Total = r.Upload + r.Download
		k := rawKey{backendID: r.BackendID, host: r.Host, process: r.Process}
		cp := r
		merged[k] = &cp
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return MatchAuditSnapshot{}, err
	}
	_ = rows.Close()

	// Merge live unflushed in-memory MATCH entries from collector buffer.
	for _, e := range opts.TrafficBuffer {
		if !strings.EqualFold(e.RuleGroup, "match") {
			continue
		}
		if opts.BackendID != nil && *opts.BackendID > 0 && e.BackendID != *opts.BackendID {
			continue
		}
		host := strings.TrimSpace(e.Host)
		if host == "" {
			continue
		}
		proc := strings.TrimSpace(e.Process)
		if pushProcFilter && proc != "" {
			procHits[proc] += e.HitCount
		}
		if pushProcFilter && !strings.EqualFold(proc, procFilter) {
			continue
		}
		seenAt := e.BucketEnd
		if seenAt <= 0 {
			seenAt = e.BucketStart
		}
		k := rawKey{backendID: e.BackendID, host: host, process: proc}
		if cur, ok := merged[k]; ok {
			if e.BucketStart > 0 && (cur.FirstSeen == 0 || e.BucketStart < cur.FirstSeen) {
				cur.FirstSeen = e.BucketStart
			}
			if seenAt >= cur.LastSeen {
				cur.LastSeen = seenAt
				if ob := strings.TrimSpace(e.Outbound); ob != "" {
					cur.LastOutbound = ob
				}
				if ip := strings.TrimSpace(e.DestinationIP); ip != "" {
					cur.LastDstIP = ip
				}
				if dm := strings.TrimSpace(e.DNSMode); dm != "" {
					cur.DNSMode = dm
				}
			}
			cur.HitCount += e.HitCount
			cur.Upload += e.Upload
			cur.Download += e.Download
			cur.Total = cur.Upload + cur.Download
		} else {
			merged[k] = &MatchRecord{
				BackendID:    e.BackendID,
				Host:         host,
				Process:      proc,
				LastOutbound: strings.TrimSpace(e.Outbound),
				LastDstIP:    strings.TrimSpace(e.DestinationIP),
				DNSMode:      strings.TrimSpace(e.DNSMode),
				FirstSeen:    e.BucketStart,
				LastSeen:     seenAt,
				HitCount:     e.HitCount,
				Upload:       e.Upload,
				Download:     e.Download,
				Total:        e.Upload + e.Download,
				Status:       MatchStatusPending,
				UpdatedAt:    seenAt,
			}
		}
	}

	// Collect distinct processes (sorted by hit count) for the Process filter dropdown.
	if !pushProcFilter {
		for _, r := range merged {
			if r.Process != "" {
				procHits[r.Process] += r.HitCount
			}
		}
	}
	procs := make([]string, 0, len(procHits))
	for p := range procHits {
		procs = append(procs, p)
	}
	slices.SortFunc(procs, func(a, b string) int {
		if procHits[a] != procHits[b] {
			if procHits[a] > procHits[b] {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})

	// Aggregate across backends, by process, or by eTLD+1 root domain if GroupDomain is enabled.
	type aggAcc struct {
		rec           MatchRecord
		firstHost     string
		distinctHosts map[string]struct{}
		topProcTotal  int64
		hasPending    bool
		hasResolved   bool
	}
	aggMap := make(map[string]*aggAcc, len(merged))

	for _, r := range merged {
		_, ipErr := netip.ParseAddr(strings.TrimSpace(r.Host))
		isIP := ipErr == nil
		switch dim {
		case MatchDimDomain:
			if isIP {
				continue
			}
		case MatchDimIP:
			if !isIP {
				continue
			}
		}
		if pushProcFilter && !strings.EqualFold(r.Process, procFilter) {
			continue
		}

		dispHost := r.Host
		dispProc := r.Process
		isProcRow := false
		key := r.Host + "\x00" + r.Process
		if dim == MatchDimProcess {
			isProcRow = true
			if dispProc == "" {
				dispProc = "(unknown)"
			}
			dispHost = dispProc
			key = "proc:" + dispProc
		} else if opts.GroupDomain && !isIP {
			dispHost = mihomo.NormalizeHost(r.Host)
			key = dispHost
		}

		acc, ok := aggMap[key]
		if !ok {
			acc = &aggAcc{
				rec: MatchRecord{
					Key:          key,
					BackendID:    r.BackendID,
					Host:         dispHost,
					Process:      dispProc,
					LastOutbound: r.LastOutbound,
					LastDstIP:    r.LastDstIP,
					DNSMode:      r.DNSMode,
					FirstSeen:    r.FirstSeen,
					LastSeen:     r.LastSeen,
					HitCount:     r.HitCount,
					Upload:       r.Upload,
					Download:     r.Download,
					Total:        r.Total,
					Status:       r.Status,
					UpdatedAt:    r.UpdatedAt,
					IsProcessRow: isProcRow,
				},
				firstHost:    r.Host,
				topProcTotal: r.Total,
			}
			switch r.Status {
			case MatchStatusPending:
				acc.hasPending = true
			case MatchStatusResolved:
				acc.hasResolved = true
			}
			aggMap[key] = acc
			continue
		}

		if r.Host != acc.firstHost {
			if acc.distinctHosts == nil {
				acc.distinctHosts = map[string]struct{}{acc.firstHost: {}, r.Host: {}}
			} else {
				acc.distinctHosts[r.Host] = struct{}{}
			}
		}
		if r.FirstSeen > 0 && (acc.rec.FirstSeen == 0 || r.FirstSeen < acc.rec.FirstSeen) {
			acc.rec.FirstSeen = r.FirstSeen
		}
		if r.LastSeen >= acc.rec.LastSeen {
			acc.rec.LastSeen = r.LastSeen
			if r.LastOutbound != "" {
				acc.rec.LastOutbound = r.LastOutbound
			}
			if r.LastDstIP != "" {
				acc.rec.LastDstIP = r.LastDstIP
			}
			if r.DNSMode != "" {
				acc.rec.DNSMode = r.DNSMode
			}
		}
		if r.UpdatedAt > acc.rec.UpdatedAt {
			acc.rec.UpdatedAt = r.UpdatedAt
		}
		if !isProcRow && r.Process != "" && (acc.rec.Process == "" || r.Total > acc.topProcTotal) {
			acc.rec.Process = r.Process
			acc.topProcTotal = r.Total
		}
		acc.rec.HitCount += r.HitCount
		acc.rec.Upload += r.Upload
		acc.rec.Download += r.Download
		acc.rec.Total = acc.rec.Upload + acc.rec.Download
		switch r.Status {
		case MatchStatusPending:
			acc.hasPending = true
		case MatchStatusResolved:
			acc.hasResolved = true
		}
	}

	snap := MatchAuditSnapshot{
		Processes: procs,
		Rows:      make([]MatchRecord, 0, len(aggMap)),
	}
	search := strings.ToLower(strings.TrimSpace(opts.Search))
	wantStatus := strings.ToLower(strings.TrimSpace(opts.Status))

	for _, acc := range aggMap {
		switch {
		case acc.hasPending:
			acc.rec.Status = MatchStatusPending
		case acc.hasResolved:
			acc.rec.Status = MatchStatusResolved
		default:
			acc.rec.Status = MatchStatusIgnored
		}
		if acc.distinctHosts == nil {
			acc.rec.SubCount = 1
		} else {
			acc.rec.SubCount = len(acc.distinctHosts)
		}

		snap.TotalCount++
		switch acc.rec.Status {
		case MatchStatusPending:
			snap.PendingCount++
		case MatchStatusResolved:
			snap.ResolvedCount++
		case MatchStatusIgnored:
			snap.IgnoredCount++
		}

		if wantStatus != "" && wantStatus != "all" && acc.rec.Status != wantStatus {
			continue
		}
		if search != "" {
			if !strings.Contains(strings.ToLower(acc.rec.Host), search) &&
				!strings.Contains(strings.ToLower(acc.rec.Process), search) &&
				!strings.Contains(strings.ToLower(acc.rec.LastOutbound), search) &&
				!strings.Contains(strings.ToLower(acc.rec.LastDstIP), search) {
				continue
			}
		}
		snap.Rows = append(snap.Rows, acc.rec)
	}

	slices.SortFunc(snap.Rows, func(a, b MatchRecord) int {
		switch opts.SortBy {
		case MatchSortTraffic:
			if a.Total != b.Total {
				if a.Total > b.Total {
					return -1
				}
				return 1
			}
			if a.HitCount != b.HitCount {
				if a.HitCount > b.HitCount {
					return -1
				}
				return 1
			}
		case MatchSortRecent:
			if a.LastSeen != b.LastSeen {
				if a.LastSeen > b.LastSeen {
					return -1
				}
				return 1
			}
			if a.HitCount != b.HitCount {
				if a.HitCount > b.HitCount {
					return -1
				}
				return 1
			}
		default: // MatchSortHits
			if a.HitCount != b.HitCount {
				if a.HitCount > b.HitCount {
					return -1
				}
				return 1
			}
			if a.Total != b.Total {
				if a.Total > b.Total {
					return -1
				}
				return 1
			}
		}
		return strings.Compare(a.Host, b.Host)
	})

	return snap, nil
}

// BatchSetMatchStatus updates the triage status for one or more MATCH audit items in a single transaction.
func (s *Storage) BatchSetMatchStatus(backendID *int64, items []MatchRecord, groupDomain bool, status string) error {
	if len(items) == 0 {
		return nil
	}
	normStatus := normalizeMatchStatus(status)
	nowMs := time.Now().UnixMilli()

	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Pre-load existing hosts if groupDomain is enabled so we match all subdomains of a root domain.
	var existingHosts []struct {
		backendID int64
		host      string
		process   string
	}
	if groupDomain {
		q := `SELECT backend_id, host, process FROM match_records`
		var args []any
		if backendID != nil && *backendID > 0 {
			q += ` WHERE backend_id = ?`
			args = append(args, *backendID)
		}
		rows, err := tx.Query(q, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r struct {
				backendID int64
				host      string
				process   string
			}
			if err := rows.Scan(&r.backendID, &r.host, &r.process); err != nil {
				_ = rows.Close()
				return err
			}
			existingHosts = append(existingHosts, r)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
	}

	for _, item := range items {
		var affected int64
		if item.IsProcessRow {
			procVal := item.Process
			if procVal == "(unknown)" {
				procVal = ""
			}
			if backendID != nil && *backendID > 0 {
				if _, err := tx.Exec(
					`UPDATE match_records SET status = ?, updated_at = ? WHERE backend_id = ? AND process = ?`,
					normStatus, nowMs, *backendID, procVal,
				); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(
					`UPDATE match_records SET status = ?, updated_at = ? WHERE process = ?`,
					normStatus, nowMs, procVal,
				); err != nil {
					return err
				}
			}
			continue
		}
		switch {
		case groupDomain:
			root := mihomo.NormalizeHost(item.Host)
			for _, ex := range existingHosts {
				if mihomo.NormalizeHost(ex.host) == root {
					res, err := tx.Exec(
						`UPDATE match_records SET status = ?, updated_at = ? WHERE backend_id = ? AND host = ? AND process = ?`,
						normStatus, nowMs, ex.backendID, ex.host, ex.process,
					)
					if err != nil {
						return err
					}
					n, _ := res.RowsAffected()
					affected += n
				}
			}
		case backendID != nil && *backendID > 0:
			res, err := tx.Exec(
				`UPDATE match_records SET status = ?, updated_at = ? WHERE backend_id = ? AND host = ? AND process = ?`,
				normStatus, nowMs, *backendID, item.Host, item.Process,
			)
			if err != nil {
				return err
			}
			affected, _ = res.RowsAffected()
		default:
			res, err := tx.Exec(
				`UPDATE match_records SET status = ?, updated_at = ? WHERE host = ? AND process = ?`,
				normStatus, nowMs, item.Host, item.Process,
			)
			if err != nil {
				return err
			}
			affected, _ = res.RowsAffected()
		}

		// If the item existed only in the live unflushed buffer, insert a row now so the triage status sticks.
		if affected == 0 && item.BackendID > 0 && strings.TrimSpace(item.Host) != "" {
			seen := item.LastSeen
			if seen <= 0 {
				seen = nowMs
			}
			first := item.FirstSeen
			if first <= 0 {
				first = seen
			}
			if _, err := tx.Exec(`
				INSERT INTO match_records (
					backend_id, host, process, last_outbound, last_dst_ip, dns_mode,
					first_seen, last_seen, hit_count, upload, download, status, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(backend_id, host, process) DO UPDATE SET status = excluded.status, updated_at = excluded.updated_at
			`, item.BackendID, item.Host, item.Process, item.LastOutbound, item.LastDstIP, item.DNSMode,
				first, seen, item.HitCount, item.Upload, item.Download, normStatus, nowMs); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// FormatMatchRules converts MATCH audit records into deduplicated Mihomo rules or RuleSet lines.
func FormatMatchRules(rows []MatchRecord, format MatchExportFormat, proxy string, preferSuffix bool) (string, int) {
	target := strings.TrimSpace(proxy)
	if target == "" {
		target = "PROXY"
	}
	seen := make(map[string]struct{}, len(rows))
	var lines []string

	for _, r := range rows {
		var line string
		if r.IsProcessRow {
			proc := strings.TrimSpace(r.Process)
			if proc == "" || proc == "(unknown)" || format == MatchExportDomainSet {
				continue
			}
			if format == MatchExportClassical {
				line = "PROCESS-NAME," + proc
			} else {
				line = fmt.Sprintf("- PROCESS-NAME,%s,%s", proc, target)
			}
		} else {
			host := strings.TrimSpace(r.Host)
			if host == "" {
				continue
			}
			line = formatHostRuleLine(host, format, target, preferSuffix)
		}
		if line == "" {
			continue
		}
		if _, dup := seen[line]; dup {
			continue
		}
		seen[line] = struct{}{}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), len(lines)
}

// FormatSingleRule formats one MATCH audit row for clipboard copy.
// kind may be "yaml", "classical", "domain", or "process".
func FormatSingleRule(rec MatchRecord, kind string, proxy string, preferSuffix bool) string {
	target := strings.TrimSpace(proxy)
	if target == "" {
		target = "PROXY"
	}
	if kind == "process" {
		proc := strings.TrimSpace(rec.Process)
		if proc == "" {
			return ""
		}
		return fmt.Sprintf("- PROCESS-NAME,%s,%s", proc, target)
	}
	return formatHostRuleLine(strings.TrimSpace(rec.Host), MatchExportFormat(kind), target, preferSuffix)
}

func formatHostRuleLine(host string, format MatchExportFormat, proxy string, preferSuffix bool) string {
	if host == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if format == MatchExportDomainSet {
			return "" // behavior: domain rule-sets only accept domains, not raw IPs
		}
		ruleType := "IP-CIDR"
		cidr := addr.String() + "/32"
		if addr.Is6() {
			ruleType = "IP-CIDR6"
			cidr = addr.String() + "/128"
		}
		if format == MatchExportClassical {
			return fmt.Sprintf("%s,%s,no-resolve", ruleType, cidr)
		}
		return fmt.Sprintf("- %s,%s,%s,no-resolve", ruleType, cidr, proxy)
	}

	if format == MatchExportDomainSet {
		if preferSuffix {
			return "+." + host
		}
		return host
	}
	ruleType := "DOMAIN"
	if preferSuffix {
		ruleType = "DOMAIN-SUFFIX"
	}
	if format == MatchExportClassical {
		return fmt.Sprintf("%s,%s", ruleType, host)
	}
	return fmt.Sprintf("- %s,%s,%s", ruleType, host, proxy)
}
