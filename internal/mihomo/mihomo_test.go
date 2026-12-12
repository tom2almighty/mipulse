package mihomo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadYAMLConnection(t *testing.T) {
	yml := `
mixed-port: 7897
external-controller: 0.0.0.0:9090
secret: "my-secret"
global-ua: "clash.meta/1.19"
tun:
  enable: true
`
	got, err := ReadYAMLConnection([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	if got.Endpoint != "http://127.0.0.1:9090" {
		t.Fatalf("endpoint = %q", got.Endpoint)
	}
	if got.Secret != "my-secret" || got.ProxyPort != 7897 || !got.HasTun || !got.TunEnabled || got.GlobalUA != "clash.meta/1.19" {
		t.Fatalf("unexpected yaml conn: %+v", got)
	}

	ymlListeners := `
external-controller: "[::]:9091"
listeners:
  - name: l1
    type: http
    listen: 127.0.0.1
    port: 7890
  - name: l2
    type: mixed
    listen: 0.0.0.0
    port: 7892
`
	got2, err := ReadYAMLConnection([]byte(ymlListeners))
	if err != nil {
		t.Fatal(err)
	}
	if got2.Endpoint != "http://[::1]:9091" || got2.ProxyPort != 7892 {
		t.Fatalf("unexpected listener parse: %+v", got2)
	}
}

func TestFakeIPAndNormalizeHost(t *testing.T) {
	det := NewFakeIPDetector([]string{"198.19.0.0/16"})
	if !det.IsFakeIP("198.18.0.5") || !det.IsFakeIP("198.19.1.2") || det.IsFakeIP("1.1.1.1") {
		t.Fatal("fakeip detection mismatch")
	}

	res := det.ResolveConnection(RawConnection{
		Metadata: ConnectionMetadata{
			Network:           "TCP",
			DestinationIP:     "198.18.0.10",
			RemoteDestination: "93.184.216.34",
			DNSMode:           "fake-ip",
			ProcessPath:       `C:\Apps\curl.exe`,
		},
		Chains:      []string{"HK-01", "Proxy"},
		Rule:        "DomainSuffix",
		RulePayload: "example.com",
	})
	if res.DNSMode != DNSModeFakeIPUnres {
		t.Fatalf("dnsMode = %q, want unresolved", res.DNSMode)
	}
	if res.DestinationIP != "93.184.216.34" || res.Host != "93.184.216.34" || res.Process != "curl.exe" || res.RuleGroup != "domainsuffix:example.com" {
		t.Fatalf("unexpected resolved conn: %+v", res)
	}

	cases := map[string]string{
		"api.github.com:443": "github.com",
		"a.b.com.cn:80":      "b.com.cn",
		"[2001:db8::1]:443":  "2001:db8::1",
		"127.0.0.1:7890":     "127.0.0.1",
		"LOCALHOST.":         "localhost",
	}
	for in, want := range cases {
		if got := NormalizeHost(in); got != want {
			t.Errorf("NormalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClientRules(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rules" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"rules": [
				{
					"index": 0,
					"type": "DomainSuffix",
					"payload": "github.com",
					"proxy": "Proxy",
					"size": -1,
					"extra": {
						"disabled": false,
						"hitCount": 42,
						"hitAt": "2026-12-12T08:00:00Z",
						"missCount": 100,
						"missAt": "2026-12-12T08:01:00Z"
					}
				},
				{
					"index": 1,
					"type": "Match",
					"payload": "",
					"proxy": "DIRECT",
					"size": -1
				}
			]
		}`))
	}))
	defer srv.Close()

	c := NewClient()
	resp, err := c.Rules(context.Background(), ControllerSettings{URL: srv.URL, Secret: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Rules) != 2 {
		t.Fatalf("got %d rules, want 2", len(resp.Rules))
	}
	if resp.Rules[0].Extra == nil || resp.Rules[0].Extra.HitCount != 42 || resp.Rules[0].Extra.MissCount != 100 {
		t.Fatalf("unexpected rule[0] extra: %+v", resp.Rules[0].Extra)
	}
	if resp.Rules[1].Extra != nil || resp.Rules[1].Type != "Match" {
		t.Fatalf("unexpected rule[1]: %+v", resp.Rules[1])
	}
}
