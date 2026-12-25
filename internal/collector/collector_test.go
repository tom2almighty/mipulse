package collector

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/storage"
)

func TestProcessSnapshotTrafficDeltaAndReconnect(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "collector-traffic.db")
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
	svc.runtimes[b.ID] = &backendRuntime{
		record:    b,
		lastConns: make(map[string]connTraffic),
		detector:  mihomo.NewFakeIPDetector([]string{"198.18.0.0/16"}),
	}

	// Initial connection snapshot: Fake-IP proxy + direct connection.
	svc.processSnapshot(b.ID, "ws", mihomo.ConnectionsSnapshot{
		UploadTotal:   150,
		DownloadTotal: 700,
		Connections: []mihomo.RawConnection{
			{
				ID:       "c1",
				Upload:   100,
				Download: 500,
				Chains:   []string{"Proxy"},
				Rule:     "DomainSuffix",
				Metadata: mihomo.ConnectionMetadata{
					SourceIP:      "192.168.1.10",
					DestinationIP: "198.18.0.42",
					Host:          "api.example.com",
					Process:       "curl.exe",
				},
			},
			{
				ID:       "c2",
				Upload:   50,
				Download: 200,
				Chains:   []string{"DIRECT"},
				Rule:     "Match",
				Metadata: mihomo.ConnectionMetadata{
					SourceIP:      "192.168.1.10",
					DestinationIP: "1.1.1.1",
					Host:          "direct.example.com",
					Process:       "app.exe",
				},
			},
		},
	})

	// Second snapshot: c1 increments, c2 counter resets (simulates reused ID / core restart).
	svc.processSnapshot(b.ID, "ws", mihomo.ConnectionsSnapshot{
		UploadTotal:   240,
		DownloadTotal: 1050,
		Connections: []mihomo.RawConnection{
			{
				ID:       "c1",
				Upload:   160, // delta +60
				Download: 800, // delta +300
				Chains:   []string{"Proxy"},
				Rule:     "DomainSuffix",
				Metadata: mihomo.ConnectionMetadata{
					SourceIP:      "192.168.1.10",
					DestinationIP: "198.18.0.42",
					Host:          "api.example.com",
					Process:       "curl.exe",
				},
			},
			{
				ID:       "c2",
				Upload:   30, // dropped below 50 -> full +30
				Download: 50, // dropped below 200 -> full +50
				Chains:   []string{"DIRECT"},
				Rule:     "Match",
				Metadata: mihomo.ConnectionMetadata{
					SourceIP:      "192.168.1.10",
					DestinationIP: "1.1.1.1",
					Host:          "direct.example.com",
					Process:       "app.exe",
				},
			},
		},
	})

	buf := svc.BufferSnapshot()
	var totalUp, totalDown, totalHits int64
	var proxySeen, directSeen bool
	for _, e := range buf {
		totalUp += e.Upload
		totalDown += e.Download
		totalHits += e.HitCount
		switch e.Host {
		case "api.example.com":
			proxySeen = true
			if e.DNSMode != mihomo.DNSModeFakeIP || e.IsDirect {
				t.Fatalf("unexpected proxy entry flags: %+v", e)
			}
			if e.Upload != 160 || e.Download != 800 || e.HitCount != 2 {
				t.Fatalf("unexpected proxy entry totals: %+v", e)
			}
		case "direct.example.com":
			directSeen = true
			if e.DNSMode != mihomo.DNSModeNormal || !e.IsDirect {
				t.Fatalf("unexpected direct entry flags: %+v", e)
			}
			if e.Upload != 80 || e.Download != 250 || e.HitCount != 2 {
				t.Fatalf("unexpected direct entry totals: %+v", e)
			}
		}
	}
	if !proxySeen || !directSeen {
		t.Fatalf("expected both proxy and direct entries, got %+v", buf)
	}
	if totalUp != 240 || totalDown != 1050 || totalHits != 4 {
		t.Fatalf("totals = (up=%d, down=%d, hits=%d), want (240, 1050, 4)", totalUp, totalDown, totalHits)
	}
}

func TestConcurrentFlushAllBucketsNoDoubleCount(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "collector-concurrent.db")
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
	svc.runtimes[b.ID] = &backendRuntime{
		record:    b,
		lastConns: make(map[string]connTraffic),
		detector:  mihomo.NewFakeIPDetector(nil),
	}

	const iterations = 100
	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		for i := 1; i <= iterations; i++ {
			svc.processSnapshot(b.ID, "ws", mihomo.ConnectionsSnapshot{
				UploadTotal:   int64(i * 10),
				DownloadTotal: int64(i * 100),
				Connections: []mihomo.RawConnection{
					{
						ID:       "conn-1",
						Upload:   int64(i * 10),
						Download: int64(i * 100),
						Chains:   []string{"Proxy"},
						Metadata: mihomo.ConnectionMetadata{Host: "bench.example.com", Process: "go.exe"},
					},
				},
			})
		}
	}()

	for range 4 {
		go func() {
			defer wg.Done()
			for range iterations {
				if err := svc.FlushAllBuckets(); err != nil {
					t.Errorf("FlushAllBuckets failed: %v", err)
				}
			}
		}()
	}

	wg.Wait()
	if err := svc.FlushAllBuckets(); err != nil {
		t.Fatal(err)
	}

	ov, err := st.QueryOverview(storage.QueryOpts{
		StartMs: 0,
		EndMs:   time.Now().Add(time.Hour).UnixMilli(),
		Buffer:  svc.BufferSnapshot(),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantUp := int64(iterations * 10)
	wantDown := int64(iterations * 100)
	if ov.TotalUpload != wantUp || ov.TotalDownload != wantDown {
		t.Fatalf("persisted+buffer totals = (up=%d, down=%d), want (%d, %d)", ov.TotalUpload, ov.TotalDownload, wantUp, wantDown)
	}
}

func TestShutdownAndFlushIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "collector-shutdown.db")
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
	svc.Start()
	svc.mu.Lock()
	svc.buffer[BucketKey{BackendID: b.ID, BucketStart: storage.HourlyBucketMs, Host: "once.example.com"}] = storage.TrafficBucketEntry{
		BackendID:   b.ID,
		BucketStart: storage.HourlyBucketMs,
		BucketEnd:   2 * storage.HourlyBucketMs,
		Host:        "once.example.com",
		Upload:      42,
		Download:    84,
		HitCount:    1,
	}
	svc.mu.Unlock()

	svc.ShutdownAndFlush()
	svc.ShutdownAndFlush()

	ov, err := st.QueryOverview(storage.QueryOpts{StartMs: 0, EndMs: 3 * storage.HourlyBucketMs})
	if err != nil {
		t.Fatal(err)
	}
	if ov.TotalUpload != 42 || ov.TotalDownload != 84 {
		t.Fatalf("totals after double shutdown = (up=%d, down=%d), want (42, 84)", ov.TotalUpload, ov.TotalDownload)
	}
}
