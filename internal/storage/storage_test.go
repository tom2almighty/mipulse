package storage

import (
	"path/filepath"
	"testing"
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
	if err != nil || stats.DetailRowCount == 0 || stats.SummaryRowCount == 0 {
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
