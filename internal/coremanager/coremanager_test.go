package coremanager

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tom2almighty/mipulse/internal/config"
)

func TestPrepareRemoteSourceAndFallbackCache(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache", "profiles")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}

	const sampleYAML = `
mixed-port: 7890
external-controller: 127.0.0.1:9090
secret: test-secret
`
	var failReq atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if failReq.Load() {
			http.Error(w, "upstream down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(sampleYAML))
	}))
	defer srv.Close()

	mgr := &CoreManager{
		paths: config.AppPaths{ProfileCacheDir: cacheDir},
	}

	// 1. Online fetch downloads and caches YAML.
	src, err := mgr.prepareRemoteSource(srv.URL, false)
	if err != nil {
		t.Fatalf("online prepareRemoteSource failed: %v", err)
	}
	if src.warning != "" {
		t.Fatalf("unexpected warning on online fetch: %q", src.warning)
	}
	if src.conn.ProxyPort != 7890 || src.conn.Endpoint != "http://127.0.0.1:9090" {
		t.Fatalf("unexpected parsed connection: %+v", src.conn)
	}
	if _, err := os.Stat(src.yamlPath); err != nil {
		t.Fatalf("expected cache file %s to exist: %v", src.yamlPath, err)
	}

	// 2. Upstream failure falls back to cached YAML with warning.
	failReq.Store(true)
	fallback, err := mgr.prepareRemoteSource(srv.URL, false)
	if err != nil {
		t.Fatalf("fallback prepareRemoteSource failed: %v", err)
	}
	if fallback.yamlPath != src.yamlPath || !strings.Contains(fallback.warning, "cached") {
		t.Fatalf("expected cached fallback warning, got %+v", fallback)
	}

	// 3. pruneRemoteProfileCache removes unreferenced cache files while keeping active profiles.
	staleFile := filepath.Join(cacheDir, remoteCacheFilename("https://stale.example.com/sub.yaml"))
	if err := os.WriteFile(staleFile, []byte(sampleYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultAppConfig()
	cfg.Profiles = map[string]config.ProfileConfig{
		"active": {Type: config.ProfileURL, URL: srv.URL},
	}
	mgr.pruneRemoteProfileCache(cfg)

	if _, err := os.Stat(src.yamlPath); err != nil {
		t.Fatalf("expected active cache file to remain: %v", err)
	}
	if _, err := os.Stat(staleFile); !os.IsNotExist(err) {
		t.Fatalf("expected stale cache file to be pruned, err=%v", err)
	}
}
