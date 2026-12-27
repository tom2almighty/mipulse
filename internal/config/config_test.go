package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAppConfigNormalizeAndJSONRoundTrip(t *testing.T) {
	cfg := DefaultAppConfig()
	cfg.SystemProxy.Host = "  "
	cfg.Monitor.RetentionDays = 0
	cfg.Monitor.PollIntervalMs = 100
	cfg.Monitor.FlushIntervalMs = 1000
	cfg.Profiles["b"] = ProfileConfig{Type: ProfileURL, URL: "https://example.com/sub.yaml"}
	cfg.Profiles["a"] = ProfileConfig{Type: ProfileLocal, Path: "config.yaml"}
	cfg.Ui.Accent = AccentCustom
	cfg.Ui.CustomAccent = "  #e11d48  "
	cfg.Normalize()

	if cfg.Ui.CustomAccent != "#e11d48" {
		t.Fatalf("CustomAccent = %q, want #e11d48", cfg.Ui.CustomAccent)
	}
	if cfg.SystemProxy.Host != DefaultProxyHost {
		t.Fatalf("host = %q", cfg.SystemProxy.Host)
	}
	if cfg.Monitor.RetentionDays != 1 || cfg.Monitor.PollIntervalMs != 500 || cfg.Monitor.FlushIntervalMs != 10000 {
		t.Fatalf("monitor clamps failed: %+v", cfg.Monitor)
	}
	if cfg.Core.ActiveProfile != "a" {
		t.Fatalf("active profile = %q, want a", cfg.Core.ActiveProfile)
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var decoded AppConfig
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Ui.Accent != AccentCustom || decoded.Ui.CustomAccent != "#e11d48" || decoded.Profiles["b"].Type != ProfileURL {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}
}

func TestAtomicWriteAndLegacyTOML(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "test.yaml")
	if err := AtomicWrite(p, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(p, []byte("world")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "world" {
		t.Fatalf("got %q, err=%v", string(b), err)
	}

	legacy := `
[core]
path = "mihomo.exe"
active_profile = "main"

[profiles.main]
type = "local"
path = "clash.yaml"
`
	cfg, err := ParseLegacyTOML([]byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Core.Path != "mihomo.exe" || cfg.Core.ActiveProfile != "main" {
		t.Fatalf("unexpected legacy parse: %+v", cfg)
	}
}
