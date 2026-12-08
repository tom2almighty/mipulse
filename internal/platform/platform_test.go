package platform

import (
	"reflect"
	"testing"
)

func TestPlatformHelpers(t *testing.T) {
	bypass := ParseProxyBypass("localhost; 127.*, 10.*\n<local>;")
	want := []string{"localhost", "127.*", "10.*", "<local>"}
	if !reflect.DeepEqual(bypass, want) {
		t.Fatalf("bypass = %#v, want %#v", bypass, want)
	}

	ps := ProxyEnvSnippet("powershell", "127.0.0.1", 7890)
	if ps != `$env:HTTP_PROXY="http://127.0.0.1:7890"; $env:HTTPS_PROXY="http://127.0.0.1:7890"; $env:ALL_PROXY="socks5://127.0.0.1:7890"` {
		t.Fatalf("powershell snippet = %q", ps)
	}
	cmd := ProxyEnvSnippet("cmd", "127.0.0.1", 7890)
	if cmd != `set HTTP_PROXY=http://127.0.0.1:7890 && set HTTPS_PROXY=http://127.0.0.1:7890 && set ALL_PROXY=socks5://127.0.0.1:7890` {
		t.Fatalf("cmd snippet = %q", cmd)
	}
	bash := ProxyEnvSnippet("bash", "127.0.0.1", 7890)
	if bash != `export http_proxy=http://127.0.0.1:7890 https_proxy=http://127.0.0.1:7890 all_proxy=socks5://127.0.0.1:7890` {
		t.Fatalf("bash snippet = %q", bash)
	}

	if !ProxyServerTargets("http=127.0.0.1:7890;https=127.0.0.1:7890", "127.0.0.1", 7890) {
		t.Fatal("expected ProxyServerTargets to match")
	}
	if ProxyServerTargets("127.0.0.1:7891", "127.0.0.1", 7890) {
		t.Fatal("expected ProxyServerTargets port mismatch")
	}
}
