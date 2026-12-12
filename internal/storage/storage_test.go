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
	if len(snap.Rows) != 2 || snap.Rows[0].Payload != "github.com" || snap.Rows[0].HitCount != 20 || snap.Rows[1].Payload != "unused-set" || snap.Rows[1].HitCount != 0 {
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
