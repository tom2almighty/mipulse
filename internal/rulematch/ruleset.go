package rulematch

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type rawRuleProvider struct {
	Type     string   `yaml:"type"`
	Behavior string   `yaml:"behavior"`
	Format   string   `yaml:"format"`
	Path     string   `yaml:"path"`
	URL      string   `yaml:"url"`
	Payload  []string `yaml:"payload"`
}

type loadedRuleSet struct {
	name      string
	behavior  string // "domain", "ipcidr", "classical"
	format    string // "yaml", "text", "mrs", "inline"
	mrsDomain *MrsDomainSet
	mrsIP     *MrsIPCidrSet
	domains   []string
	cidrs     []netip.Prefix
	classical []parsedRule
	loadErr   string
}

func resolveProviderFilePath(spec rawRuleProvider, homeDir, yamlDir string) string {
	resolve := func(base, rel string) string {
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(base, rel)
	}

	if p := strings.TrimSpace(spec.Path); p != "" {
		cand := resolve(homeDir, p)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
		if yamlDir != "" && yamlDir != homeDir {
			alt := resolve(yamlDir, p)
			if _, err := os.Stat(alt); err == nil {
				return alt
			}
		}
		return cand
	}

	if strings.EqualFold(strings.TrimSpace(spec.Type), "http") && strings.TrimSpace(spec.URL) != "" {
		sum := md5.Sum([]byte(spec.URL))
		name := hex.EncodeToString(sum[:])
		cand := filepath.Join(homeDir, "rules", name)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
		if yamlDir != "" && yamlDir != homeDir {
			alt := filepath.Join(yamlDir, "rules", name)
			if _, err := os.Stat(alt); err == nil {
				return alt
			}
		}
		return cand
	}

	return ""
}

func loadRuleSet(name string, spec rawRuleProvider, homeDir, yamlDir string) *loadedRuleSet {
	behavior := strings.ToLower(strings.TrimSpace(spec.Behavior))
	if behavior == "" {
		behavior = "classical"
	}
	format := strings.ToLower(strings.TrimSpace(spec.Format))
	if format == "" {
		format = "yaml"
	}
	typ := strings.ToLower(strings.TrimSpace(spec.Type))

	rs := &loadedRuleSet{
		name:     name,
		behavior: behavior,
		format:   format,
	}

	if typ == "inline" {
		rs.format = "inline"
		rs.populateEntries(spec.Payload)
		return rs
	}

	filePath := resolveProviderFilePath(spec, homeDir, yamlDir)
	if filePath == "" {
		if len(spec.Payload) > 0 {
			rs.populateEntries(spec.Payload)
			return rs
		}
		rs.loadErr = "missing rule-set file path"
		return rs
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		if len(spec.Payload) > 0 {
			rs.populateEntries(spec.Payload)
			return rs
		}
		rs.loadErr = fmt.Sprintf("cache file not found: %s", filepath.Base(filePath))
		return rs
	}

	if format == "mrs" {
		switch behavior {
		case "domain":
			ds, err := DecodeMrsDomainSet(raw)
			if err != nil {
				rs.loadErr = err.Error()
				return rs
			}
			rs.mrsDomain = ds
		case "ipcidr":
			is, err := DecodeMrsIPCidrSet(raw)
			if err != nil {
				rs.loadErr = err.Error()
				return rs
			}
			rs.mrsIP = is
		default:
			rs.loadErr = fmt.Sprintf("unsupported mrs behavior: %s", behavior)
		}
		return rs
	}

	entries, err := parseTextOrYAMLEntries(raw, format)
	if err != nil {
		rs.loadErr = err.Error()
		return rs
	}
	rs.populateEntries(entries)
	return rs
}

func parseTextOrYAMLEntries(raw []byte, format string) ([]string, error) {
	if format == "text" {
		return parseTextLines(raw), nil
	}

	var doc struct {
		Payload []string `yaml:"payload"`
		Rules   []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(raw, &doc); err == nil && (len(doc.Payload) > 0 || len(doc.Rules) > 0) {
		if len(doc.Payload) > 0 {
			return doc.Payload, nil
		}
		return doc.Rules, nil
	}

	// Fallback line parser for loose YAML payloads.
	var out []string
	inBody := false
	for _, rawLine := range bytes.Split(raw, []byte{'\n'}) {
		line := strings.TrimSpace(string(rawLine))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !inBody {
			if strings.HasPrefix(line, "payload:") || strings.HasPrefix(line, "rules:") {
				inBody = true
			}
			continue
		}
		if strings.HasPrefix(line, "-") {
			item := strings.TrimSpace(strings.TrimPrefix(line, "-"))
			item = strings.Trim(item, `"'`)
			if item != "" {
				out = append(out, item)
			}
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	return parseTextLines(raw), nil
}

func parseTextLines(raw []byte) []string {
	var out []string
	for _, rawLine := range bytes.Split(raw, []byte{'\n'}) {
		line := strings.TrimSpace(string(rawLine))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		line = strings.Trim(line, `"'`)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (rs *loadedRuleSet) populateEntries(entries []string) {
	switch rs.behavior {
	case "domain":
		rs.domains = make([]string, 0, len(entries))
		for _, e := range entries {
			if s := strings.TrimSpace(e); s != "" {
				rs.domains = append(rs.domains, s)
			}
		}
	case "ipcidr":
		rs.cidrs = make([]netip.Prefix, 0, len(entries))
		for _, e := range entries {
			s := strings.TrimSpace(e)
			if s == "" {
				continue
			}
			if p, err := netip.ParsePrefix(s); err == nil {
				rs.cidrs = append(rs.cidrs, p)
			} else if addr, err := netip.ParseAddr(s); err == nil {
				bits := 32
				if addr.Is6() {
					bits = 128
				}
				rs.cidrs = append(rs.cidrs, netip.PrefixFrom(addr.Unmap(), bits))
			}
		}
	default: // classical
		rs.classical = make([]parsedRule, 0, len(entries))
		for _, e := range entries {
			if pr, ok := parseRuleLine(e, false); ok {
				rs.classical = append(rs.classical, pr)
			}
		}
	}
}

func (rs *loadedRuleSet) match(input *evalInput, noResolve bool) (matched bool, detail string, unverifiedReason string) {
	if rs.loadErr != "" {
		return false, "", rs.loadErr
	}

	switch rs.behavior {
	case "domain":
		if input.host == "" {
			return false, "", ""
		}
		if rs.mrsDomain != nil {
			if rs.mrsDomain.Has(input.host) {
				return true, "mrs:domain", ""
			}
			return false, "", ""
		}
		for _, pat := range rs.domains {
			if matchDomainPattern(pat, input.host) {
				return true, pat, ""
			}
		}
		return false, "", ""

	case "ipcidr":
		ips := input.effectiveIPs(noResolve)
		if len(ips) == 0 {
			return false, "", ""
		}
		if rs.mrsIP != nil {
			for _, ip := range ips {
				if ok, rng := rs.mrsIP.Contains(ip); ok {
					return true, ip.String() + " ∈ " + rng, ""
				}
			}
			return false, "", ""
		}
		for _, ip := range ips {
			for _, pfx := range rs.cidrs {
				if pfx.Contains(ip) {
					return true, ip.String() + " ∈ " + pfx.String(), ""
				}
			}
		}
		return false, "", ""

	default: // classical
		for _, sub := range rs.classical {
			effNoResolve := noResolve || sub.noResolve
			ok, det, _ := matchParsedRule(sub, input, nil, effNoResolve)
			if ok {
				if det != "" {
					return true, sub.raw + " (" + det + ")", ""
				}
				return true, sub.raw, ""
			}
		}
		return false, "", ""
	}
}

// matchDomainPattern implements Mihomo domain rule-set syntax:
//   - "example.com"         exact match
//   - ".example.com"        subdomain only (not apex)
//   - "+.example.com"       apex and any subdomain
//   - "*.example.com"       single-label wildcard
//   - "sub.*.example.com"   interior single-label wildcard
func matchDomainPattern(pattern, host string) bool {
	pat := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(pattern)), ".")
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if pat == "" || h == "" {
		return false
	}
	if strings.HasPrefix(pat, "+.") {
		base := pat[2:]
		return h == base || strings.HasSuffix(h, "."+base)
	}
	if strings.HasPrefix(pat, ".") {
		return strings.HasSuffix(h, pat)
	}
	if !strings.ContainsAny(pat, "*+") {
		return h == pat
	}
	pLabels := strings.Split(pat, ".")
	hLabels := strings.Split(h, ".")
	return matchDomainLabels(pLabels, hLabels)
}

func matchDomainLabels(pat, host []string) bool {
	if len(pat) == 0 && len(host) == 0 {
		return true
	}
	if len(pat) == 0 || len(host) == 0 {
		return false
	}
	if pat[0] == "+" {
		// "+" matches one or more labels.
		if matchDomainLabels(pat[1:], host) {
			return true
		}
		return matchDomainLabels(pat, host[1:])
	}
	if pat[0] == "*" || pat[0] == host[0] {
		return matchDomainLabels(pat[1:], host[1:])
	}
	return false
}
