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
