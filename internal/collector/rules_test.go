package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/storage"
)

func TestCollectorRuleDeltasResetAndRestartPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "collector-rules.db")
	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.UpsertManagedBackend("Local", "http://127.0.0.1:9090", "")
	if err != nil {
		t.Fatal(err)
	}

	svc := NewService(st, mihomo.NewClient(), config.DefaultAppConfig().Monitor)
	rt := &backendRuntime{
		record:    b,
		lastRules: make(map[RuleKey]ruleBaseline),
	}
	svc.runtimes[b.ID] = rt

	t0 := time.Date(2026, 12, 12, 10, 0, 10, 0, time.UTC)

	// 1. First snapshot establishes baseline only (no historic spike written to current minute bucket).
	rt.rulesMu.Lock()
	svc.processRulesSnapshotLocked(b.ID, rt, []mihomo.RawRule{
		{
			Index: 0, Type: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", Size: -1,
			Extra: &mihomo.RuleExtra{HitCount: 50, HitAt: t0.Add(-time.Hour), MissCount: 200},
		},
		{
			Index: 1, Type: "Match", Payload: "", Proxy: "DIRECT", Size: -1,
			Extra: &mihomo.RuleExtra{HitCount: 10, HitAt: t0.Add(-time.Minute), MissCount: 0},
		},
	}, t0)
	rt.rulesMu.Unlock()

	if len(svc.RuleBufferSnapshot()) != 0 {
		t.Fatalf("expected 0 deltas on initial baseline, got %+v", svc.RuleBufferSnapshot())
	}
	if !svc.RulesSupported(&b.ID) {
		t.Fatal("expected RulesSupported to be true")
	}

	// 2. Normal increment records exact delta.
	t1 := t0.Add(30 * time.Second)
	rt.rulesMu.Lock()
	svc.processRulesSnapshotLocked(b.ID, rt, []mihomo.RawRule{
		{
			Index: 0, Type: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", Size: -1,
			Extra: &mihomo.RuleExtra{HitCount: 58, HitAt: t1, MissCount: 230},
		},
		{
			Index: 1, Type: "Match", Payload: "", Proxy: "DIRECT", Size: -1,
			Extra: &mihomo.RuleExtra{HitCount: 10, HitAt: t0.Add(-time.Minute), MissCount: 0},
		},
	}, t1)
	rt.rulesMu.Unlock()

	if err := svc.FlushAllBuckets(); err != nil {
		t.Fatal(err)
	}

	// 3. Simulate mipulse restart (fresh CollectorService reading persisted baseline from SQLite)
	// while mihomo stayed running and accumulated +4 more hits.
	svc2 := NewService(st, mihomo.NewClient(), config.DefaultAppConfig().Monitor)
	rt2 := &backendRuntime{
		record:    b,
		lastRules: make(map[RuleKey]ruleBaseline),
	}
	svc2.runtimes[b.ID] = rt2

	t2 := t1.Add(60 * time.Second)
	rt2.rulesMu.Lock()
	svc2.processRulesSnapshotLocked(b.ID, rt2, []mihomo.RawRule{
		{
			Index: 0, Type: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", Size: -1,
			Extra: &mihomo.RuleExtra{HitCount: 62, HitAt: t2, MissCount: 245},
		},
	}, t2)
	rt2.rulesMu.Unlock()

	// 4. Simulate mihomo kernel restart (counters reset below previous raw baseline -> delta = cur).
	t3 := t2.Add(30 * time.Second)
	rt2.rulesMu.Lock()
	svc2.processRulesSnapshotLocked(b.ID, rt2, []mihomo.RawRule{
		{
			Index: 0, Type: "DomainSuffix", Payload: "github.com", Proxy: "Proxy", Size: -1,
			Extra: &mihomo.RuleExtra{HitCount: 5, HitAt: t3, MissCount: 12},
		},
	}, t3)
	rt2.rulesMu.Unlock()

	if err := svc2.FlushAllBuckets(); err != nil {
		t.Fatal(err)
	}

	// Total expected hits for github.com: 8 (step2) + 4 (step3) + 5 (step4) = 17; misses: 30 + 15 + 12 = 57.
	snap, err := st.QueryRuleAnalyticsSnapshot(storage.RuleQueryOpts{
		BackendID: &b.ID,
		StartMs:   t0.Add(-time.Minute).UnixMilli(),
		EndMs:     t3.Add(time.Minute).UnixMilli(),
	}, storage.HourlyBucketMs, storage.RuleFilterAll, storage.RuleSortHits, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Overview.TotalHits != 17 || snap.Overview.TotalMisses != 57 {
		t.Fatalf("unexpected accumulated rule stats: %+v", snap.Overview)
	}

	// Verify inactive rules are evicted from in-memory baseline map.
	if len(rt2.lastRules) != 1 {
		t.Fatalf("expected only 1 active rule retained in memory, got %d", len(rt2.lastRules))
	}
}

func TestCollectorIdleSkipAndManualForceSync(t *testing.T) {
	var hits atomic.Int64
	var reqCount atomic.Int32
	hits.Store(10)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rules" {
			http.NotFound(w, r)
			return
		}
		reqCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"rules":[{"index":0,"type":"DomainSuffix","payload":"example.com","proxy":"Proxy","size":-1,"extra":{"disabled":false,"hitCount":` +
			itoa64(hits.Load()) + `,"missCount":5}}]}`))
	}))
	defer srv.Close()

	dbPath := filepath.Join(t.TempDir(), "collector-idle.db")
	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := st.UpsertManagedBackend("Local", srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}

	svc := NewService(st, mihomo.NewClient(), config.DefaultAppConfig().Monitor)
	rt := &backendRuntime{
		record:    b,
		lastRules: make(map[RuleKey]ruleBaseline),
	}
	svc.runtimes[b.ID] = rt

	// Initial poll succeeds and sets baseline.
	svc.pollBackendRules(context.Background(), b.ID, rt, false)
	if reqCount.Load() != 1 {
		t.Fatalf("expected 1 initial request, got %d", reqCount.Load())
	}

	// Backdate lastRulesPollAt to bypass manual debounce, leave hasActivitySincePoll=false -> must skip.
	rt.lastRulesPollAt = time.Now().Add(-time.Minute)
	svc.pollBackendRules(context.Background(), b.ID, rt, false)
	if reqCount.Load() != 1 {
		t.Fatalf("expected idle poll to be skipped, got %d requests", reqCount.Load())
	}

	// Manual force sync bypasses idle check and records delta.
	hits.Store(14)
	svc.SyncRulesNow(context.Background(), &b.ID)
	if reqCount.Load() != 2 {
		t.Fatalf("expected manual sync to bypass idle check, got %d requests", reqCount.Load())
	}
	buf := svc.RuleBufferSnapshot()
	if len(buf) != 1 || buf[0].HitCount != 4 {
		t.Fatalf("expected delta hit=4 after manual sync, got %+v", buf)
	}

	// Add a stale rule entry in ruleBuffer and verify ClearRemovedRuleBuffer removes only inactive rules.
	svc.mu.Lock()
	svc.ruleBuffer[RuleBucketKey{
		BackendID:   b.ID,
		BucketStart: buf[0].BucketStart,
		RuleType:    "DomainSuffix",
		Payload:     "removed.com",
		Proxy:       "Proxy",
	}] = storage.RuleHitBucketEntry{
		BackendID:   b.ID,
		BucketStart: buf[0].BucketStart,
		BucketEnd:   buf[0].BucketEnd,
		RuleType:    "DomainSuffix",
		Payload:     "removed.com",
		Proxy:       "Proxy",
		HitCount:    2,
	}
	svc.mu.Unlock()

	svc.ClearRemovedRuleBuffer(&b.ID)
	after := svc.RuleBufferSnapshot()
	if len(after) != 1 || after[0].Payload != "example.com" {
		t.Fatalf("expected only active rule kept in buffer, got %+v", after)
	}
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
