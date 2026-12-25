package rulematch

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// encodeTestMrsDomainSet encodes domain patterns into Mihomo MRS v1 DomainSet format for round-trip testing.
func encodeTestMrsDomainSet(t *testing.T, reversedKeys []string) []byte {
	t.Helper()
	sort.Strings(reversedKeys)

	var leaves, labelBitmap []uint64
	var labels []byte
	setBit := func(bm *[]uint64, i int, v int) {
		for i>>6 >= len(*bm) {
			*bm = append(*bm, 0)
		}
		(*bm)[i>>6] |= uint64(v) << uint(i&63)
	}

	type qElt struct{ s, e int }
	queue := []qElt{{0, len(reversedKeys)}}
	var next []qElt
	nodeID, lIdx := 0, 0
	for col := 0; len(queue) > 0; col++ {
		for _, elt := range queue {
			if col == len(reversedKeys[elt.s]) {
				elt.s++
				setBit(&leaves, nodeID, 1)
			}
			for j := elt.s; j < elt.e; {
				frm := j
				for ; j < elt.e && reversedKeys[j][col] == reversedKeys[frm][col]; j++ {
				}
				next = append(next, qElt{frm, j})
				labels = append(labels, reversedKeys[frm][col])
				setBit(&labelBitmap, lIdx, 0)
				lIdx++
			}
			setBit(&labelBitmap, lIdx, 1)
			lIdx++
			nodeID++
		}
		queue, next = next, queue[:0]
	}

	var raw bytes.Buffer
	raw.Write(mrsMagicBytes[:])
	raw.WriteByte(mrsBehaviorDomain)
	_ = binary.Write(&raw, binary.BigEndian, int64(len(reversedKeys)))
	_ = binary.Write(&raw, binary.BigEndian, int64(0)) // extraLen
	raw.WriteByte(1)                                   // version
	_ = binary.Write(&raw, binary.BigEndian, int64(len(leaves)))
	_ = binary.Write(&raw, binary.BigEndian, leaves)
	_ = binary.Write(&raw, binary.BigEndian, int64(len(labelBitmap)))
	_ = binary.Write(&raw, binary.BigEndian, labelBitmap)
	_ = binary.Write(&raw, binary.BigEndian, int64(len(labels)))
	raw.Write(labels)

	var compressed bytes.Buffer
	enc, err := zstd.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return compressed.Bytes()
}

func encodeTestMrsIPSet(t *testing.T, cidrs []string) []byte {
	t.Helper()
	ranges := make([]ipRange16, 0, len(cidrs))
	for _, c := range cidrs {
		p := netip.MustParsePrefix(c)
		from := p.Masked().Addr().Unmap().As16()
		to := lastAddrOfPrefix(p).As16()
		ranges = append(ranges, ipRange16{from: from, to: to})
	}
	sort.Slice(ranges, func(i, j int) bool {
		return compareIP16(ranges[i].from, ranges[j].from) < 0
	})

	var raw bytes.Buffer
	raw.Write(mrsMagicBytes[:])
	raw.WriteByte(mrsBehaviorIPCIDR)
	_ = binary.Write(&raw, binary.BigEndian, int64(len(ranges)))
	_ = binary.Write(&raw, binary.BigEndian, int64(0))
	raw.WriteByte(1)
	_ = binary.Write(&raw, binary.BigEndian, int64(len(ranges)))
	for _, r := range ranges {
		raw.Write(r.from[:])
		raw.Write(r.to[:])
	}

	var compressed bytes.Buffer
	enc, err := zstd.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = enc.Write(raw.Bytes())
	_ = enc.Close()
	return compressed.Bytes()
}

func lastAddrOfPrefix(p netip.Prefix) netip.Addr {
	p = p.Masked()
	a := p.Addr().Unmap()
	if a.Is4() {
		b := a.As4()
		hostBits := uint(32 - p.Bits())
		var mask uint32
		if hostBits == 32 {
			mask = ^uint32(0)
		} else {
			mask = (uint32(1) << hostBits) - 1
		}
		v := (uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])) | mask
		return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
	}
	return a
}

func TestMrsDecodersAndEvaluate(t *testing.T) {
	homeDir := t.TempDir()
	rulesDir := filepath.Join(homeDir, "rules")
	if err := os.MkdirAll(rulesDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Create MRS domain rule-set (exact "github.com" + suffix "+.github.com" -> reversed "moc.buhtig" and "moc.buhtig.+")
	// cached via MD5(url) under homeDir/rules/
	ghURL := "https://example.invalid/github.mrs"
	ghHash := md5.Sum([]byte(ghURL))
	ghPath := filepath.Join(rulesDir, hex.EncodeToString(ghHash[:]))
	mrsDomainBytes := encodeTestMrsDomainSet(t, []string{
		reverseRunes("github.com"),
		reverseRunes("+.github.com"),
		reverseRunes("*.cdn.example.org"),
	})
	if err := os.WriteFile(ghPath, mrsDomainBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Create MRS ipcidr rule-set
	ipMrsPath := filepath.Join(homeDir, "cloudflare.mrs")
	if err := os.WriteFile(ipMrsPath, encodeTestMrsIPSet(t, []string{"1.1.1.0/24", "140.82.112.0/20"}), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Create YAML classical rule-set
	devYAMLPath := filepath.Join(homeDir, "dev.yaml")
	if err := os.WriteFile(devYAMLPath, []byte("payload:\n  - DOMAIN-SUFFIX,github.com\n  - PROCESS-NAME,git.exe\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfgYAML := `
rule-providers:
  github_mrs:
    type: http
    behavior: domain
    format: mrs
    url: "` + ghURL + `"
  dev_classical:
    type: file
    behavior: classical
    format: yaml
    path: ./dev.yaml
  cf_ip:
    type: file
    behavior: ipcidr
    format: mrs
    path: ./cloudflare.mrs
  inline_domains:
    type: inline
    behavior: domain
    payload:
      - "+.github.com"

rules:
  - GEOIP,LAN,DIRECT,no-resolve
  - RULE-SET,github_mrs,Github
  - RULE-SET,dev_classical,DevGroup
  - RULE-SET,inline_domains,Proxy
  - AND,((DOMAIN-SUFFIX,github.com),(DST-PORT,443)),StrictHTTPS
  - RULE-SET,cf_ip,Cloudflare
  - MATCH,Fallback
`
	yamlPath := filepath.Join(homeDir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Evaluate api.github.com:443 -> winner should be #1 github_mrs, other matches should include #2 dev_classical, #3 inline_domains, #4 AND, #5 cf_ip (via DNS).
	res := Evaluate(context.Background(), EvalRequest{
		YAMLPath: yamlPath,
		HomeDir:  homeDir,
		Target:   "https://api.github.com:443/repos",
		ResolveDNS: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("140.82.112.6")}, nil
		},
	})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Winner == nil || res.Winner.RuleIndex != 1 || res.Winner.Payload != "github_mrs" || res.Winner.Proxy != "Github" {
		t.Fatalf("unexpected winner: %+v", res.Winner)
	}
	if len(res.Unverified) != 1 || res.Unverified[0].RuleType != "GEOIP" {
		t.Fatalf("expected 1 skipped prior GEOIP rule, got: %+v", res.Unverified)
	}
	if len(res.OtherMatches) != 4 {
		t.Fatalf("expected 4 other matching rules (dev_classical, inline_domains, AND, cf_ip), got %d: %+v", len(res.OtherMatches), res.OtherMatches)
	}

	// Evaluate wildcard domain in MRS: a.cdn.example.org matches, a.b.cdn.example.org does not.
	w1 := Evaluate(context.Background(), EvalRequest{YAMLPath: yamlPath, HomeDir: homeDir, Target: "a.cdn.example.org"})
	if w1.Winner == nil || w1.Winner.Payload != "github_mrs" {
		t.Fatalf("expected single-label wildcard match in MRS, got: %+v", w1.Winner)
	}
	w2 := Evaluate(context.Background(), EvalRequest{YAMLPath: yamlPath, HomeDir: homeDir, Target: "a.b.cdn.example.org"})
	if w2.Winner == nil || w2.Winner.RuleType != "MATCH" {
		t.Fatalf("expected multi-label domain to miss *.cdn.example.org and hit MATCH, got: %+v", w2.Winner)
	}

	// Evaluate direct IP matching MRS ipcidr.
	ipRes := Evaluate(context.Background(), EvalRequest{YAMLPath: yamlPath, HomeDir: homeDir, Target: "1.1.1.1"})
	if ipRes.Winner == nil || ipRes.Winner.Payload != "cf_ip" || ipRes.Winner.Proxy != "Cloudflare" {
		t.Fatalf("expected 1.1.1.1 to hit cf_ip MRS, got: %+v", ipRes.Winner)
	}
}
