package storage

import (
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestStorageLifecycleAndHybridQueries(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mipulse.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.UpsertManagedBackend("Local Mihomo", "http://127.0.0.1:9090/", "sec")
	if err != nil {
		t.Fatal(err)
	}
	if b.URL != "http://127.0.0.1:9090" || !b.IsManaged {
		t.Fatalf("unexpected managed backend: %+v", b)
	}

	day1 := int64(20_000) * DailyBucketMs
	day2 := day1 + DailyBucketMs

	err = st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000,
			SourceIP: "192.168.1.2", Host: "api.github.com", DestinationIP: "1.2.3.4",
			Process: "git.exe", Outbound: "Proxy", ChainsJSON: `["Proxy"]`,
			RuleGroup: "domainsuffix:github.com", DNSMode: "fake-ip", Network: "tcp",
			Upload: 100, Download: 900, HitCount: 2,
		},
		{
			BackendID: b.ID, BucketStart: day1 + 180_000, BucketEnd: day1 + 240_000,
			SourceIP: "192.168.1.2", Host: "internal.local", DestinationIP: "10.0.0.1",
			Process: "curl.exe", Outbound: "DIRECT", ChainsJSON: `["DIRECT"]`,
			RuleGroup: "unknown", DNSMode: "normal", Network: "tcp",
			Upload: 50, Download: 150, HitCount: 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Backfill day1 only.
	if err := st.BackfillDailySummary(day2); err != nil {
		t.Fatal(err)
	}

	// Add day2 detail + in-memory buffer entry.
	if err := st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: day2 + 60_000, BucketEnd: day2 + 120_000,
			SourceIP: "192.168.1.2", Host: "gist.github.com", DestinationIP: "1.2.3.5",
			Process: "git.exe", Outbound: "Proxy", ChainsJSON: `["Proxy"]`,
			RuleGroup: "domainsuffix:github.com", DNSMode: "fake-ip-unresolved", Network: "tcp",
			Upload: 200, Download: 800, HitCount: 1,
		},
	}); err != nil {
		t.Fatal(err)
	}

	buf := []TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: day2 + 180_000, BucketEnd: day2 + 240_000,
			SourceIP: "192.168.1.2", Host: "raw.githubusercontent.com", DestinationIP: "1.2.3.6",
			Process: "git.exe", Outbound: "Proxy", ChainsJSON: `["Proxy"]`,
			RuleGroup: "domainsuffix:github.com", DNSMode: "fake-ip", Network: "tcp",
			Upload: 300, Download: 700, HitCount: 1,
		},
	}

	opts := QueryOpts{
		StartMs:        day1,
		EndMs:          day2 + DailyBucketMs - 1,
		UseSummary:     true,
		ExcludeDirect:  true,
		DNSFilter:      "fake-ip",
		DomainGrouping: true,
		Buffer:         buf,
	}

	snap, err := st.QueryOverviewTrendSnapshot(opts, DailyBucketMs, DimHost)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Overview.TotalBytes != 3000 || snap.Overview.FakeIPBytes != 3000 || snap.Overview.UnresolvedFakeIPBytes != 1000 {
		t.Fatalf("unexpected overview: %+v", snap.Overview)
	}
	if len(snap.BreakdownRows) != 2 || snap.BreakdownRows[0].Label != "github.com" || snap.BreakdownRows[0].Total != 2000 {
		t.Fatalf("unexpected grouped host breakdown: %+v", snap.BreakdownRows)
	}

	analytics, err := st.QueryOverviewAnalyticsSnapshot(opts, DailyBucketMs, DimHost, SortTotal, "github.com", false, DimHost, true, FlowProcessToOutbound)
	if err != nil {
		t.Fatal(err)
	}
	if len(analytics.Substats) != 2 || analytics.Substats[0].Label != "api.github.com" {
		t.Fatalf("unexpected subdomain substats: %+v", analytics.Substats)
	}
	if len(analytics.FlowEdges) != 1 || analytics.FlowEdges[0].Total != 3000 {
		t.Fatalf("unexpected flow edges: %+v", analytics.FlowEdges)
	}

	hostFlowSnap, err := st.QueryOverviewAnalyticsSnapshot(opts, DailyBucketMs, DimHost, SortTotal, "github.com", false, DimHost, true, FlowHostToOutbound)
	if err != nil {
		t.Fatal(err)
	}
	if len(hostFlowSnap.FlowEdges) != 2 ||
		hostFlowSnap.FlowEdges[0].Source != "github.com" || hostFlowSnap.FlowEdges[0].Target != "Proxy" || hostFlowSnap.FlowEdges[0].Total != 2000 ||
		hostFlowSnap.FlowEdges[1].Source != "raw.githubusercontent.com" || hostFlowSnap.FlowEdges[1].Target != "Proxy" || hostFlowSnap.FlowEdges[1].Total != 1000 {
		t.Fatalf("unexpected FlowHostToOutbound edges: %+v", hostFlowSnap.FlowEdges)
	}

	if _, _, err := st.Vacuum(); err != nil {
		t.Fatal(err)
	}
	stats, err := st.StorageStats()
	if err != nil || stats.DetailRowCount == 0 || stats.SummaryRowCount == 0 || len(stats.Breakdown) == 0 {
		t.Fatalf("unexpected storage stats: %+v, err=%v", stats, err)
	}
}

func TestRuleHitPersistenceAndRangeQueries(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mipulse-rules.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.UpsertManagedBackend("Local", "http://127.0.0.1:9090", "")
	if err != nil {
		t.Fatal(err)
	}

	day1 := int64(20_000) * DailyBucketMs
	day2 := day1 + DailyBucketMs

	// Sync catalog: 3 active rules (one matched, one zero-hit, one DIRECT).
	if err := st.SyncRuleCatalog(b.ID, []RuleCatalogEntry{
		{BackendID: b.ID, RuleType: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", RuleIndex: 0, Size: -1, RawHit: 100, RawMiss: 500, LastHitAt: day2 + 120_000, UpdatedAt: day2},
		{BackendID: b.ID, RuleType: "RuleSet", Payload: "unused-set", Proxy: "Proxy", RuleIndex: 1, Size: 50, RawHit: 0, RawMiss: 500, UpdatedAt: day2},
		{BackendID: b.ID, RuleType: "GeoIP", Payload: "CN", Proxy: "DIRECT", RuleIndex: 2, Size: 1000, RawHit: 80, RawMiss: 20, LastHitAt: day1 + 60_000, UpdatedAt: day2},
	}); err != nil {
		t.Fatal(err)
	}

	// Day1 bucket -> backfill into rule_hit_daily.
	if err := st.FlushRuleHitBuckets([]RuleHitBucketEntry{
		{BackendID: b.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000, RuleType: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", HitCount: 10, MissCount: 40, LastHitAt: day1 + 90_000},
		{BackendID: b.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000, RuleType: "GeoIP", Payload: "CN", Proxy: "DIRECT", HitCount: 5, MissCount: 5, LastHitAt: day1 + 95_000},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.BackfillDailySummary(day2); err != nil {
		t.Fatal(err)
	}

	// Day2 bucket + in-memory buffer.
	if err := st.FlushRuleHitBuckets([]RuleHitBucketEntry{
		{BackendID: b.ID, BucketStart: day2 + 60_000, BucketEnd: day2 + 120_000, RuleType: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", HitCount: 7, MissCount: 20, LastHitAt: day2 + 100_000},
	}); err != nil {
		t.Fatal(err)
	}
	buf := []RuleHitBucketEntry{
		{BackendID: b.ID, BucketStart: day2 + 180_000, BucketEnd: day2 + 240_000, RuleType: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", HitCount: 3, MissCount: 10, LastHitAt: day2 + 200_000},
	}

	selKey := RuleRowKey("DomainSuffix", "github.com", "Proxy")
	snap, err := st.QueryRuleAnalyticsSnapshot(RuleQueryOpts{
		BackendID:     &b.ID,
		StartMs:       day1,
		EndMs:         day2 + DailyBucketMs - 1,
		UseSummary:    true,
		ExcludeDirect: true,
		Buffer:        buf,
	}, DailyBucketMs, RuleFilterAll, RuleSortHits, selKey, true)
	if err != nil {
		t.Fatal(err)
	}

	if snap.Overview.TotalRules != 2 || snap.Overview.MatchedRules != 1 || snap.Overview.ZeroHitRules != 1 || snap.Overview.TotalHits != 20 || snap.Overview.TotalMisses != 70 {
		t.Fatalf("unexpected rule overview: %+v", snap.Overview)
	}
	if len(snap.Proxies) != 1 || snap.Proxies[0] != "Proxy" {
		t.Fatalf("unexpected proxies list: %+v", snap.Proxies)
	}
	if len(snap.Rows) != 2 || snap.Rows[0].Payload != "github.com" || snap.Rows[0].HitCount != 20 || snap.Rows[0].HitShare != 1 || snap.Rows[1].Payload != "unused-set" || snap.Rows[1].HitCount != 0 {
		t.Fatalf("unexpected rule rows: %+v", snap.Rows)
	}
	if snap.SelectedRow == nil || len(snap.SelectedTrend) != 2 || snap.SelectedTrend[0].HitCount != 10 || snap.SelectedTrend[1].HitCount != 10 {
		t.Fatalf("unexpected selected rule trend: row=%+v trend=%+v", snap.SelectedRow, snap.SelectedTrend)
	}

	// Zero-hit filter should isolate unused-set.
	zeroSnap, err := st.QueryRuleAnalyticsSnapshot(RuleQueryOpts{
		BackendID:     &b.ID,
		StartMs:       day1,
		EndMs:         day2 + DailyBucketMs - 1,
		UseSummary:    true,
		ExcludeDirect: true,
		Buffer:        buf,
	}, DailyBucketMs, RuleFilterZeroHit, RuleSortHits, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(zeroSnap.Rows) != 1 || zeroSnap.Rows[0].Payload != "unused-set" {
		t.Fatalf("unexpected zero-hit filter rows: %+v", zeroSnap.Rows)
	}

	// ClearTraffic must wipe hit buckets/daily while preserving active catalog raw_hit baselines.
	if err := st.ClearTraffic(&b.ID); err != nil {
		t.Fatal(err)
	}
	cat, err := st.LoadRuleCatalog(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat) != 3 || cat[0].RawHit != 100 || cat[0].LastHitAt != 0 {
		t.Fatalf("expected catalog raw baseline preserved and last_hit_at reset after ClearTraffic, got: %+v", cat)
	}
}

func TestClearRemovedRuleData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mipulse-removed-rules.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b1, err := st.UpsertManagedBackend("Local", "http://127.0.0.1:9090", "")
	if err != nil {
		t.Fatal(err)
	}
	b2, err := st.CreateBackend("Remote", "http://10.0.0.2:9090", "", true)
	if err != nil {
		t.Fatal(err)
	}

	day1 := int64(20_000) * DailyBucketMs
	day2 := day1 + DailyBucketMs

	// b1 starts with 2 rules, then rule2 is removed in the next SyncRuleCatalog.
	if err := st.SyncRuleCatalog(b1.ID, []RuleCatalogEntry{
		{BackendID: b1.ID, RuleType: "DomainSuffix", Payload: "keep.com", Proxy: "Proxy", RuleIndex: 0, Size: -1, RawHit: 10, UpdatedAt: day1},
		{BackendID: b1.ID, RuleType: "DomainSuffix", Payload: "old.com", Proxy: "Proxy", RuleIndex: 1, Size: -1, RawHit: 20, UpdatedAt: day1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.FlushRuleHitBuckets([]RuleHitBucketEntry{
		{BackendID: b1.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000, RuleType: "DomainSuffix", Payload: "keep.com", Proxy: "Proxy", HitCount: 5, MissCount: 10},
		{BackendID: b1.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000, RuleType: "DomainSuffix", Payload: "old.com", Proxy: "Proxy", HitCount: 9, MissCount: 15},
		// b2 has no synced rule_catalog yet; its data must not be touched by ClearRemovedRuleData(nil).
		{BackendID: b2.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000, RuleType: "DomainSuffix", Payload: "unsynced.com", Proxy: "Proxy", HitCount: 3, MissCount: 4},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.BackfillDailySummary(day2); err != nil {
		t.Fatal(err)
	}
	if err := st.FlushRuleHitBuckets([]RuleHitBucketEntry{
		{BackendID: b1.ID, BucketStart: day2 + 60_000, BucketEnd: day2 + 120_000, RuleType: "DomainSuffix", Payload: "old.com", Proxy: "Proxy", HitCount: 2, MissCount: 3},
	}); err != nil {
		t.Fatal(err)
	}

	// Remove old.com from b1 active rules.
	if err := st.SyncRuleCatalog(b1.ID, []RuleCatalogEntry{
		{BackendID: b1.ID, RuleType: "DomainSuffix", Payload: "keep.com", Proxy: "Proxy", RuleIndex: 0, Size: -1, RawHit: 12, UpdatedAt: day2},
	}); err != nil {
		t.Fatal(err)
	}

	res, err := st.ClearRemovedRuleData(nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.CatalogDeleted != 1 || res.DetailDeleted != 2 || res.DailyDeleted != 1 {
		t.Fatalf("unexpected cleanup result: %+v", res)
	}

	// Verify keep.com on b1 and unsynced.com on b2 remain intact, while old.com is gone.
	snap1, err := st.QueryRuleAnalyticsSnapshot(RuleQueryOpts{
		BackendID:  &b1.ID,
		StartMs:    day1,
		EndMs:      day2 + DailyBucketMs,
		UseSummary: true,
	}, DailyBucketMs, RuleFilterAll, RuleSortHits, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap1.Rows) != 1 || snap1.Rows[0].Payload != "keep.com" || snap1.Rows[0].HitCount != 5 {
		t.Fatalf("unexpected b1 rows after cleanup: %+v", snap1.Rows)
	}

	snap2, err := st.QueryRuleAnalyticsSnapshot(RuleQueryOpts{
		BackendID:  &b2.ID,
		StartMs:    day1,
		EndMs:      day2 + DailyBucketMs,
		UseSummary: true,
	}, DailyBucketMs, RuleFilterAll, RuleSortHits, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap2.Rows) != 1 || snap2.Rows[0].Payload != "unsynced.com" || snap2.Rows[0].HitCount != 3 {
		t.Fatalf("expected unsynced backend data preserved, got: %+v", snap2.Rows)
	}
}

func TestMatchAuditPersistenceTriageAndExport(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "match_audit.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.CreateBackend("local", "http://127.0.0.1:9090", "", true)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Minute)
	oldTs := now.AddDate(0, 0, -45).UnixMilli()
	recentTs := now.UnixMilli()

	// Flush MATCH hits (subdomains + raw IP) and non-MATCH hits.
	if err := st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: oldTs, BucketEnd: oldTs + 60_000,
			SourceIP: "127.0.0.1", Host: "api.newservice.io", DestinationIP: "1.1.1.1",
			Process: "chrome.exe", Outbound: "🇯🇵 日本 01", ChainsJSON: `["🇯🇵 日本 01"]`,
			RuleGroup: "match", DNSMode: "fake-ip", Network: "tcp",
			Upload: 100, Download: 500, HitCount: 5,
		},
		{
			BackendID: b.ID, BucketStart: recentTs, BucketEnd: recentTs + 60_000,
			SourceIP: "127.0.0.1", Host: "cdn.newservice.io", DestinationIP: "1.1.1.2",
			Process: "chrome.exe", Outbound: "🇯🇵 日本 01", ChainsJSON: `["🇯🇵 日本 01"]`,
			RuleGroup: "match", DNSMode: "fake-ip", Network: "tcp",
			Upload: 200, Download: 800, HitCount: 7,
		},
		{
			BackendID: b.ID, BucketStart: recentTs, BucketEnd: recentTs + 60_000,
			SourceIP: "127.0.0.1", Host: "149.154.167.91", DestinationIP: "149.154.167.91",
			Process: "Telegram.exe", Outbound: "🇸🇬 新加坡 01", ChainsJSON: `["🇸🇬 新加坡 01"]`,
			RuleGroup: "match", DNSMode: "normal", Network: "tcp",
			Upload: 50, Download: 300, HitCount: 3,
		},
		{
			BackendID: b.ID, BucketStart: recentTs, BucketEnd: recentTs + 60_000,
			SourceIP: "127.0.0.1", Host: "github.com", DestinationIP: "140.82.112.4",
			Process: "Code.exe", Outbound: "🇯🇵 日本 01", ChainsJSON: `["🇯🇵 日本 01"]`,
			RuleGroup: "ruleset:github", DNSMode: "fake-ip", Network: "tcp",
			Upload: 100, Download: 900, HitCount: 10,
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Expire old traffic_buckets; match_records must survive!
	if _, err := st.CleanupExpiredDetails(now.UnixMilli(), 30); err != nil {
		t.Fatal(err)
	}

	// Grouped query should collapse api.newservice.io + cdn.newservice.io into newservice.io (12 hits).
	snap, err := st.QueryMatchAudit(MatchAuditQuery{
		BackendID:   &b.ID,
		Status:      MatchStatusPending,
		SortBy:      MatchSortHits,
		GroupDomain: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if snap.PendingCount != 2 || len(snap.Rows) != 2 {
		t.Fatalf("got pending=%d rows=%d, want 2: %+v", snap.PendingCount, len(snap.Rows), snap.Rows)
	}
	if snap.Rows[0].Host != "newservice.io" || snap.Rows[0].HitCount != 12 || snap.Rows[0].SubCount != 2 {
		t.Fatalf("unexpected grouped top row: %+v", snap.Rows[0])
	}

	// Mark newservice.io as resolved; verify status persists even when new hits arrive later.
	if err := st.BatchSetMatchStatus(&b.ID, []MatchRecord{snap.Rows[0]}, true, MatchStatusResolved); err != nil {
		t.Fatal(err)
	}
	if err := st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: recentTs + 60_000, BucketEnd: recentTs + 120_000,
			SourceIP: "127.0.0.1", Host: "api.newservice.io", DestinationIP: "1.1.1.1",
			Process: "chrome.exe", Outbound: "🇯🇵 日本 01", ChainsJSON: `["🇯🇵 日本 01"]`,
			RuleGroup: "match", DNSMode: "fake-ip", Network: "tcp",
			Upload: 10, Download: 20, HitCount: 2,
		},
	}); err != nil {
		t.Fatal(err)
	}

	snap2, err := st.QueryMatchAudit(MatchAuditQuery{
		BackendID:   &b.ID,
		Status:      MatchStatusPending,
		SortBy:      MatchSortHits,
		GroupDomain: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if snap2.PendingCount != 1 || snap2.ResolvedCount != 1 {
		t.Fatalf("expected pending=1 resolved=1, got %+v", snap2)
	}

	// Test Mihomo rule export formats.
	yamlText, yamlN := FormatMatchRules(snap.Rows, MatchExportYAML, "PROXY", true)
	if yamlN != 2 || yamlText != "- DOMAIN-SUFFIX,newservice.io,PROXY\n- IP-CIDR,149.154.167.91/32,PROXY,no-resolve" {
		t.Fatalf("unexpected yaml export (%d):\n%s", yamlN, yamlText)
	}
	domText, domN := FormatMatchRules(snap.Rows, MatchExportDomainSet, "PROXY", true)
	if domN != 1 || domText != "+.newservice.io" {
		t.Fatalf("unexpected domain set export (%d):\n%s", domN, domText)
	}

	// Verify Process dimension grouping + PROCESS-NAME rule export + IP-only dimension.
	procSnap, err := st.QueryMatchAudit(MatchAuditQuery{
		BackendID: &b.ID,
		Dimension: MatchDimProcess,
		Status:    "all",
	})
	if err != nil || len(procSnap.Rows) != 2 || len(procSnap.Processes) != 2 {
		t.Fatalf("unexpected process dim snap: %+v, err=%v", procSnap, err)
	}
	procYAML, procN := FormatMatchRules(procSnap.Rows, MatchExportYAML, "PROXY", true)
	if procN != 2 || procYAML != "- PROCESS-NAME,chrome.exe,PROXY\n- PROCESS-NAME,Telegram.exe,PROXY" {
		t.Fatalf("unexpected process yaml (%d):\n%s", procN, procYAML)
	}
	ipSnap, err := st.QueryMatchAudit(MatchAuditQuery{
		BackendID: &b.ID,
		Dimension: MatchDimIP,
		Status:    "all",
	})
	if err != nil || len(ipSnap.Rows) != 1 || ipSnap.Rows[0].Host != "149.154.167.91" {
		t.Fatalf("unexpected IP dim snap: %+v, err=%v", ipSnap, err)
	}
}

func TestCompactHourlyBucketsAndLegacyMigration(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "hourly_compact.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.CreateBackend("local", "http://127.0.0.1:9090", "", true)
	if err != nil {
		t.Fatal(err)
	}

	nowHour := (time.Now().UnixMilli() / HourlyBucketMs) * HourlyBucketMs
	prevHour := nowHour - HourlyBucketMs

	// Seed sub-hour rows across two hours and verify CompactToHourlyBuckets merges all of them cleanly.
	if err := st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: prevHour + 60_000, BucketEnd: prevHour + 120_000,
			SourceIP: "127.0.0.1", Host: "api.github.com", Process: "chrome.exe",
			Outbound: "🇯🇵 日本 01", RuleGroup: "ruleset:github", DNSMode: "fake-ip",
			Upload: 100, Download: 400, HitCount: 2,
		},
		{
			BackendID: b.ID, BucketStart: prevHour + 180_000, BucketEnd: prevHour + 240_000,
			SourceIP: "127.0.0.1", Host: "api.github.com", Process: "chrome.exe",
			Outbound: "🇯🇵 日本 01", RuleGroup: "ruleset:github", DNSMode: "fake-ip",
			Upload: 150, Download: 600, HitCount: 3,
		},
		{
			BackendID: b.ID, BucketStart: nowHour + 5*60_000, BucketEnd: nowHour + 6*60_000,
			SourceIP: "127.0.0.1", Host: "api.github.com", Process: "chrome.exe",
			Outbound: "🇯🇵 日本 01", RuleGroup: "ruleset:github", DNSMode: "fake-ip",
			Upload: 50, Download: 200, HitCount: 1,
		},
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.FlushRuleHitBuckets([]RuleHitBucketEntry{
		{BackendID: b.ID, BucketStart: prevHour + 60_000, BucketEnd: prevHour + 120_000, RuleType: "RuleSet", Payload: "github", Proxy: "Proxy", HitCount: 4, MissCount: 10, LastHitAt: prevHour + 90_000},
		{BackendID: b.ID, BucketStart: prevHour + 180_000, BucketEnd: prevHour + 240_000, RuleType: "RuleSet", Payload: "github", Proxy: "Proxy", HitCount: 6, MissCount: 20, LastHitAt: prevHour + 210_000},
	}); err != nil {
		t.Fatal(err)
	}

	removed, err := st.CompactToHourlyBuckets()
	if err != nil {
		t.Fatal(err)
	}
	if removed != 5 {
		t.Fatalf("CompactToHourlyBuckets removed = %d, want 5 (3 traffic + 2 rule sub-hour rows)", removed)
	}

	// Expect 2 hourly traffic rows + 1 hourly rule row = 3 total detail rows, with exact totals preserved.
	stats, err := st.StorageStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.DetailRowCount != 3 {
		t.Fatalf("DetailRowCount after compaction = %d, want 3", stats.DetailRowCount)
	}
	ov, err := st.QueryOverview(QueryOpts{
		BackendID: &b.ID,
		StartMs:   prevHour,
		EndMs:     nowHour + HourlyBucketMs,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ov.TotalUpload != 300 || ov.TotalDownload != 1200 {
		t.Fatalf("totals after compaction = (up=%d, down=%d), want (300, 1200)", ov.TotalUpload, ov.TotalDownload)
	}

	// Verify legacy traffic_buckets schema (with destination_ip, chains_json, network) migrates cleanly on Open().
	legacyPath := filepath.Join(t.TempDir(), "legacy.db")
	rawDB, err := sql.Open("sqlite", legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	legacyStmts := []string{
		`CREATE TABLE backends (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, url TEXT NOT NULL, secret TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 1, is_managed INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);`,
		`INSERT INTO backends (id, name, url, created_at, updated_at) VALUES (1, 'Local', 'http://127.0.0.1:9090', 1, 1);`,
		`CREATE TABLE traffic_buckets (id INTEGER PRIMARY KEY AUTOINCREMENT, backend_id INTEGER NOT NULL, bucket_start INTEGER NOT NULL, bucket_end INTEGER NOT NULL, source_ip TEXT NOT NULL, host TEXT NOT NULL, destination_ip TEXT NOT NULL, process TEXT NOT NULL, outbound TEXT NOT NULL, chains_json TEXT NOT NULL, rule_group TEXT NOT NULL, dns_mode TEXT NOT NULL, network TEXT NOT NULL, upload INTEGER NOT NULL DEFAULT 0, download INTEGER NOT NULL DEFAULT 0, hit_count INTEGER NOT NULL DEFAULT 1);`,
		`INSERT INTO traffic_buckets (backend_id, bucket_start, bucket_end, source_ip, host, destination_ip, process, outbound, chains_json, rule_group, dns_mode, network, upload, download, hit_count) VALUES (1, 3600000, 3660000, '127.0.0.1', 'cdn.example.com', '1.1.1.1', 'chrome.exe', 'Proxy', '["Proxy"]', 'match', 'fake-ip', 'tcp', 100, 500, 2);`,
		`INSERT INTO traffic_buckets (backend_id, bucket_start, bucket_end, source_ip, host, destination_ip, process, outbound, chains_json, rule_group, dns_mode, network, upload, download, hit_count) VALUES (1, 3600000, 3660000, '127.0.0.1', 'cdn.example.com', '1.1.1.2', 'chrome.exe', 'Proxy', '["Proxy"]', 'match', 'fake-ip', 'udp', 50, 250, 1);`,
		`INSERT INTO traffic_buckets (backend_id, bucket_start, bucket_end, source_ip, host, destination_ip, process, outbound, chains_json, rule_group, dns_mode, network, upload, download, hit_count) VALUES (1, 3600000, 3660000, '127.0.0.1', 'lan.local', '192.168.1.1', 'curl.exe', 'CustomGroup', '["DIRECT","CustomGroup"]', 'rule:lan', 'normal', 'tcp', 10, 20, 1);`,
	}
	for _, stmt := range legacyStmts {
		if _, err := rawDB.Exec(stmt); err != nil {
			_ = rawDB.Close()
			t.Fatal(err)
		}
	}
	_ = rawDB.Close()

	migrated, err := Open(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()

	// Duplicate tcp/udp & dst_ip rows should collapse into 1 hourly row, and DIRECT in chains_json should set is_direct=1.
	nonDirectOv, err := migrated.QueryOverview(QueryOpts{
		StartMs:       0,
		EndMs:         DailyBucketMs,
		ExcludeDirect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if nonDirectOv.TotalUpload != 150 || nonDirectOv.TotalDownload != 750 {
		t.Fatalf("migrated non-direct totals = (up=%d, down=%d), want (150, 750)", nonDirectOv.TotalUpload, nonDirectOv.TotalDownload)
	}
	// Backfilled match_records should also have preserved last_dst_ip before traffic_buckets dropped destination_ip.
	mSnap, err := migrated.QueryMatchAudit(MatchAuditQuery{Status: "all"})
	if err != nil || len(mSnap.Rows) != 1 || mSnap.Rows[0].LastDstIP == "" {
		t.Fatalf("expected backfilled match_records with last_dst_ip, got: %+v, err=%v", mSnap, err)
	}
}

func TestStorageConcurrentReadsAndWrites(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "concurrent.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.UpsertManagedBackend("Local", "http://127.0.0.1:9090", "")
	if err != nil {
		t.Fatal(err)
	}

	baseTs := int64(20_000) * DailyBucketMs
	var wg sync.WaitGroup
	wg.Add(4)

	// Writer goroutine.
	go func() {
		defer wg.Done()
		for i := range 30 {
			if err := st.FlushBuckets([]TrafficBucketEntry{
				{
					BackendID:   b.ID,
					BucketStart: baseTs + int64(i%4)*HourlyBucketMs,
					BucketEnd:   baseTs + int64(i%4+1)*HourlyBucketMs,
					SourceIP:    "192.168.1.2",
					Host:        "example.com",
					Process:     "curl.exe",
					Outbound:    "Proxy",
					RuleGroup:   "match",
					DNSMode:     "fake-ip",
					Upload:      10,
					Download:    20,
					HitCount:    1,
				},
			}); err != nil {
				t.Errorf("FlushBuckets failed: %v", err)
			}
		}
	}()

	// Concurrent reader goroutines hitting the WAL read-only pool.
	for range 3 {
		go func() {
			defer wg.Done()
			for range 30 {
				if _, err := st.QueryOverviewTrendSnapshot(QueryOpts{
					StartMs: baseTs,
					EndMs:   baseTs + DailyBucketMs,
				}, HourlyBucketMs, DimOutbound); err != nil {
					t.Errorf("QueryOverviewTrendSnapshot failed: %v", err)
				}
				if _, err := st.QueryMatchAudit(MatchAuditQuery{
					Status:        "all",
					ProcessFilter: "curl.exe",
				}); err != nil {
					t.Errorf("QueryMatchAudit failed: %v", err)
				}
				if _, err := st.ListBackends(); err != nil {
					t.Errorf("ListBackends failed: %v", err)
				}
			}
		}()
	}

	wg.Wait()

	if _, _, err := st.Vacuum(); err != nil {
		t.Fatalf("Vacuum failed: %v", err)
	}
	ov, err := st.QueryOverview(QueryOpts{StartMs: baseTs, EndMs: baseTs + DailyBucketMs})
	if err != nil {
		t.Fatal(err)
	}
	if ov.TotalUpload != 300 || ov.TotalDownload != 600 {
		t.Fatalf("concurrent totals = (up=%d, down=%d), want (300, 600)", ov.TotalUpload, ov.TotalDownload)
	}
}

func TestQueryMatchPendingCountAndDistinctOverviewCounts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "counts.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.UpsertManagedBackend("Local", "http://127.0.0.1:9090", "")
	if err != nil {
		t.Fatal(err)
	}

	day1 := int64(20_000) * DailyBucketMs
	day2 := day1 + DailyBucketMs

	// Seed day1 (summary) + day2 (detail) with multiple subdomains under example.com and two processes.
	if err := st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: day1 + 60_000, BucketEnd: day1 + 120_000,
			SourceIP: "127.0.0.1", Host: "a.example.com", Process: "chrome.exe",
			Outbound: "Proxy", RuleGroup: "match", DNSMode: "fake-ip",
			Upload: 100, Download: 200, HitCount: 1,
		},
		{
			BackendID: b.ID, BucketStart: day1 + 120_000, BucketEnd: day1 + 180_000,
			SourceIP: "127.0.0.1", Host: "b.example.com", Process: "curl.exe",
			Outbound: "Proxy", RuleGroup: "match", DNSMode: "fake-ip",
			Upload: 50, Download: 100, HitCount: 1,
		},
		{
			BackendID: b.ID, BucketStart: day1 + 180_000, BucketEnd: day1 + 240_000,
			SourceIP: "127.0.0.1", Host: "149.154.167.91", Process: "telegram.exe",
			Outbound: "Proxy", RuleGroup: "match", DNSMode: "normal",
			Upload: 10, Download: 20, HitCount: 1,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.BackfillDailySummary(day2); err != nil {
		t.Fatal(err)
	}
	if err := st.FlushBuckets([]TrafficBucketEntry{
		{
			BackendID: b.ID, BucketStart: day2 + 60_000, BucketEnd: day2 + 120_000,
			SourceIP: "127.0.0.1", Host: "c.example.com", Process: "chrome.exe",
			Outbound: "Proxy", RuleGroup: "match", DNSMode: "fake-ip",
			Upload: 40, Download: 60, HitCount: 1,
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Mark the IP match record as resolved so buffer replay for it must NOT count as pending.
	if err := st.BatchSetMatchStatus(&b.ID, []MatchRecord{{BackendID: b.ID, Host: "149.154.167.91", Process: "telegram.exe"}}, false, MatchStatusResolved); err != nil {
		t.Fatal(err)
	}

	buf := []TrafficBucketEntry{
		// Resolved in DB -> must NOT increment pending count.
		{
			BackendID: b.ID, BucketStart: day2 + 120_000, BucketEnd: day2 + 180_000,
			SourceIP: "127.0.0.1", Host: "149.154.167.91", Process: "telegram.exe",
			Outbound: "Proxy", RuleGroup: "match", DNSMode: "normal",
			Upload: 5, Download: 5, HitCount: 1,
		},
		// New pending host only in buffer -> must increment pending count.
		{
			BackendID: b.ID, BucketStart: day2 + 120_000, BucketEnd: day2 + 180_000,
			SourceIP: "127.0.0.1", Host: "new.service.org", Process: "git.exe",
			Outbound: "Proxy", RuleGroup: "match", DNSMode: "fake-ip",
			Upload: 20, Download: 30, HitCount: 1,
		},
		// Non-match buffer entry -> must NOT affect pending count.
		{
			BackendID: b.ID, BucketStart: day2 + 120_000, BucketEnd: day2 + 180_000,
			SourceIP: "127.0.0.1", Host: "ignored.nonmatch.io", Process: "git.exe",
			Outbound: "Proxy", RuleGroup: "domain:ignored.nonmatch.io", DNSMode: "fake-ip",
			Upload: 10, Download: 10, HitCount: 1,
		},
	}

	groupedPending, err := st.QueryMatchPendingCount(&b.ID, true, buf)
	if err != nil {
		t.Fatal(err)
	}
	// Expect: example.com + service.org = 2
	if groupedPending != 2 {
		t.Fatalf("QueryMatchPendingCount(grouped) = %d, want 2", groupedPending)
	}
	ungroupedPending, err := st.QueryMatchPendingCount(&b.ID, false, buf)
	if err != nil {
		t.Fatal(err)
	}
	// Expect: a.example.com + b.example.com + c.example.com + new.service.org = 4
	if ungroupedPending != 4 {
		t.Fatalf("QueryMatchPendingCount(ungrouped) = %d, want 4", ungroupedPending)
	}

	// Verify QueryMatchAudit agrees with QueryMatchPendingCount.
	auditGrouped, err := st.QueryMatchAudit(MatchAuditQuery{
		BackendID:     &b.ID,
		Status:        MatchStatusPending,
		GroupDomain:   true,
		TrafficBuffer: buf,
	})
	if err != nil {
		t.Fatal(err)
	}
	if auditGrouped.PendingCount != groupedPending {
		t.Fatalf("audit PendingCount = %d, want %d", auditGrouped.PendingCount, groupedPending)
	}

	// Verify distinct ProcessCount / HostCount match across Trend & Analytics snapshots with DomainGrouping on/off.
	for _, grouped := range []bool{true, false} {
		wantHosts := int64(6) // a, b, c.example.com, 149.154.167.91, new.service.org, ignored.nonmatch.io
		if grouped {
			wantHosts = 4 // example.com, 149.154.167.91, service.org, nonmatch.io
		}
		wantProcs := int64(4) // chrome.exe, curl.exe, telegram.exe, git.exe

		opts := QueryOpts{
			BackendID:      &b.ID,
			StartMs:        day1,
			EndMs:          day2 + DailyBucketMs - 1,
			UseSummary:     true,
			DomainGrouping: grouped,
			Buffer:         buf,
		}
		trendSnap, err := st.QueryOverviewTrendSnapshot(opts, DailyBucketMs, DimHost)
		if err != nil {
			t.Fatal(err)
		}
		if trendSnap.Overview.ProcessCount != wantProcs || trendSnap.Overview.HostCount != wantHosts {
			t.Fatalf("trend(grouped=%v) counts = (proc=%d, host=%d), want (%d, %d)",
				grouped, trendSnap.Overview.ProcessCount, trendSnap.Overview.HostCount, wantProcs, wantHosts)
		}

		analyticsSnap, err := st.QueryOverviewAnalyticsSnapshot(opts, DailyBucketMs, DimProcess, SortTotal, "", true, DimHost, false, FlowProcessToOutbound)
		if err != nil {
			t.Fatal(err)
		}
		if analyticsSnap.Overview.ProcessCount != wantProcs || analyticsSnap.Overview.HostCount != wantHosts {
			t.Fatalf("analytics(grouped=%v) counts = (proc=%d, host=%d), want (%d, %d)",
				grouped, analyticsSnap.Overview.ProcessCount, analyticsSnap.Overview.HostCount, wantProcs, wantHosts)
		}
	}
}
