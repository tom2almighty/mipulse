package rulematch

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type EvalRequest struct {
	YAMLPath   string
	HomeDir    string
	Target     string // domain, IP, host:port, or URL
	Port       string
	Process    string
	Network    string // "tcp" or "udp"
	ResolveDNS func(ctx context.Context, host string) ([]netip.Addr, error)
}

type MatchEntry struct {
	RuleIndex int
	RuleType  string
	Payload   string
	Proxy     string
	Detail    string
	RawRule   string
}

type SkippedEntry struct {
	RuleIndex int
	RuleType  string
	Payload   string
	Proxy     string
	Reason    string
}

type EvalResult struct {
	Host         string
	Port         string
	InputIP      string
	ResolvedIPs  []string
	Network      string
	Process      string
	TotalRules   int
	Winner       *MatchEntry
	OtherMatches []MatchEntry
	Unverified   []SkippedEntry
	Error        string
}

type rawConfigYAML struct {
	Rules         []string                   `yaml:"rules"`
	RuleProviders map[string]rawRuleProvider `yaml:"rule-providers"`
}

type parsedRule struct {
	ruleType  string // uppercase canonical type, e.g. DOMAIN-SUFFIX, RULE-SET, MATCH
	payload   string
	proxy     string
	noResolve bool
	raw       string
}

type evalInput struct {
	host       string
	inputIP    netip.Addr
	port       int
	hasPort    bool
	process    string
	network    string
	resolveFn  func(ctx context.Context, host string) ([]netip.Addr, error)
	dnsTried   bool
	resolvedIP []netip.Addr
}

func (in *evalInput) effectiveIPs(ctx context.Context, noResolve bool) []netip.Addr {
	if in.inputIP.IsValid() {
		return []netip.Addr{in.inputIP}
	}
	if noResolve || in.host == "" || in.resolveFn == nil {
		return nil
	}
	if !in.dnsTried {
		in.dnsTried = true
		if ips, err := in.resolveFn(ctx, in.host); err == nil {
			for _, ip := range ips {
				if ip.IsValid() {
					in.resolvedIP = append(in.resolvedIP, ip.Unmap())
				}
			}
		}
	}
	return in.resolvedIP
}

func ParseTargetInput(rawTarget, explicitPort string) (host string, ip netip.Addr, port string, err error) {
	s := strings.TrimSpace(rawTarget)
	if s == "" {
		return "", netip.Addr{}, "", errors.New("empty target")
	}

	if strings.Contains(s, "://") {
		if u, parseErr := url.Parse(s); parseErr == nil && u.Host != "" {
			s = u.Host
		}
	} else if slash := strings.IndexByte(s, '/'); slash >= 0 {
		s = s[:slash]
	}

	var parsedPort string
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end > 0 {
			inner := s[1:end]
			rest := s[end+1:]
			s = inner
			if strings.HasPrefix(rest, ":") {
				parsedPort = strings.TrimSpace(rest[1:])
			}
		}
	} else if colon := strings.LastIndexByte(s, ':'); colon > 0 {
		left, right := s[:colon], s[colon+1:]
		if !strings.Contains(left, ":") && isDigits(right) {
			s = left
			parsedPort = right
		}
	}

	port = strings.TrimSpace(explicitPort)
	if port == "" {
		port = parsedPort
	}

	if addr, parseErr := netip.ParseAddr(s); parseErr == nil {
		return "", addr.Unmap(), port, nil
	}
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	if h == "" {
		return "", netip.Addr{}, port, errors.New("invalid target")
	}
	return h, netip.Addr{}, port, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Evaluate parses the active Mihomo YAML configuration on demand and evaluates rules
// top-to-bottom without retaining any rule-set data in memory after returning.
func Evaluate(ctx context.Context, req EvalRequest) EvalResult {
	res := EvalResult{
		Network: strings.ToLower(strings.TrimSpace(req.Network)),
		Process: strings.TrimSpace(req.Process),
	}
	if res.Network == "" {
		res.Network = "tcp"
	}

	host, inputIP, portStr, err := ParseTargetInput(req.Target, req.Port)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Host = host
	res.Port = portStr
	if inputIP.IsValid() {
		res.InputIP = inputIP.String()
	}

	yamlPath := strings.TrimSpace(req.YAMLPath)
	if yamlPath == "" {
		res.Error = "no active YAML config path"
		return res
	}
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		res.Error = fmt.Sprintf("read config failed: %v", err)
		return res
	}

	var cfg rawConfigYAML
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		res.Error = fmt.Sprintf("parse YAML failed: %v", err)
		return res
	}
	res.TotalRules = len(cfg.Rules)

	homeDir := strings.TrimSpace(req.HomeDir)
	yamlDir := filepath.Dir(yamlPath)
	if homeDir == "" {
		homeDir = yamlDir
	}

	input := &evalInput{
		host:      host,
		inputIP:   inputIP,
		process:   res.Process,
		network:   res.Network,
		resolveFn: req.ResolveDNS,
	}
	if portStr != "" {
		if p, pErr := strconv.Atoi(portStr); pErr == nil && p > 0 && p <= 65535 {
			input.port = p
			input.hasPort = true
		}
	}

	// Cache loaded rule-sets strictly for the lifetime of this single Evaluate call.
	rsCache := make(map[string]*loadedRuleSet)
	getRuleSet := func(name string) *loadedRuleSet {
		if rs, ok := rsCache[name]; ok {
			return rs
		}
		spec, exists := cfg.RuleProviders[name]
		if !exists {
			rs := &loadedRuleSet{name: name, loadErr: "rule-provider not defined in YAML"}
			rsCache[name] = rs
			return rs
		}
		rs := loadRuleSet(name, spec, homeDir, yamlDir)
		rsCache[name] = rs
		return rs
	}

	for idx, line := range cfg.Rules {
		pr, ok := parseRuleLine(line, true)
		if !ok {
			continue
		}
		matched, detail, skipReason := matchParsedRule(ctx, pr, input, getRuleSet, pr.noResolve)
		if skipReason != "" && res.Winner == nil {
			res.Unverified = append(res.Unverified, SkippedEntry{
				RuleIndex: idx,
				RuleType:  pr.ruleType,
				Payload:   pr.payload,
				Proxy:     pr.proxy,
				Reason:    skipReason,
			})
			continue
		}
		if matched {
			entry := MatchEntry{
				RuleIndex: idx,
				RuleType:  pr.ruleType,
				Payload:   pr.payload,
				Proxy:     pr.proxy,
				Detail:    detail,
				RawRule:   pr.raw,
			}
			if res.Winner == nil {
				cp := entry
				res.Winner = &cp
			} else if pr.ruleType != "MATCH" {
				res.OtherMatches = append(res.OtherMatches, entry)
			}
		}
	}

	if len(input.resolvedIP) > 0 {
		res.ResolvedIPs = make([]string, len(input.resolvedIP))
		for i, ip := range input.resolvedIP {
			res.ResolvedIPs[i] = ip.String()
		}
	}

	return res
}

func parseRuleLine(line string, hasTarget bool) (parsedRule, bool) {
	raw := strings.TrimSpace(line)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return parsedRule{}, false
	}

	parts := splitTopLevelCommas(raw)
	if len(parts) == 0 {
		return parsedRule{}, false
	}

	rt := strings.ToUpper(strings.TrimSpace(parts[0]))
	if rt == "" {
		return parsedRule{}, false
	}

	pr := parsedRule{
		ruleType: rt,
		raw:      raw,
	}

	if rt == "MATCH" {
		if hasTarget && len(parts) >= 2 {
			pr.proxy = strings.TrimSpace(parts[1])
		}
		return pr, true
	}

	if len(parts) < 2 {
		return parsedRule{}, false
	}

	pr.payload = strings.TrimSpace(parts[1])
	extraStart := 2
	if hasTarget {
		if len(parts) < 3 {
			return parsedRule{}, false
		}
		pr.proxy = strings.TrimSpace(parts[2])
		extraStart = 3
	}

	for i := extraStart; i < len(parts); i++ {
		if strings.EqualFold(strings.TrimSpace(parts[i]), "no-resolve") {
			pr.noResolve = true
		}
	}

	return pr, true
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func matchParsedRule(
	ctx context.Context,
	pr parsedRule,
	in *evalInput,
	getRuleSet func(string) *loadedRuleSet,
	noResolve bool,
) (matched bool, detail string, skipReason string) {
	switch pr.ruleType {
	case "MATCH":
		return true, "", ""

	case "DOMAIN":
		if in.host == "" {
			return false, "", ""
		}
		return strings.EqualFold(in.host, strings.TrimSuffix(pr.payload, ".")), "", ""

	case "DOMAIN-SUFFIX":
		if in.host == "" {
			return false, "", ""
		}
		suf := strings.TrimSuffix(strings.ToLower(pr.payload), ".")
		if suf == "" {
			return false, "", ""
		}
		return in.host == suf || strings.HasSuffix(in.host, "."+suf), "", ""

	case "DOMAIN-KEYWORD":
		if in.host == "" || pr.payload == "" {
			return false, "", ""
		}
		return strings.Contains(in.host, strings.ToLower(pr.payload)), "", ""

	case "DOMAIN-WILDCARD":
		if in.host == "" {
			return false, "", ""
		}
		return matchWildcard(strings.ToLower(pr.payload), in.host), "", ""

	case "DOMAIN-REGEX":
		if in.host == "" {
			return false, "", ""
		}
		re, err := regexp.Compile(pr.payload)
		if err != nil {
			return false, "", ""
		}
		return re.MatchString(in.host), "", ""

	case "IP-CIDR", "IP-CIDR6":
		pfx, err := netip.ParsePrefix(pr.payload)
		if err != nil {
			return false, "", ""
		}
		ips := in.effectiveIPs(ctx, noResolve)
		for _, ip := range ips {
			if pfx.Contains(ip) {
				return true, ip.String(), ""
			}
		}
		return false, "", ""

	case "IP-SUFFIX":
		pfx, err := netip.ParsePrefix(pr.payload)
		if err != nil {
			return false, "", ""
		}
		ips := in.effectiveIPs(ctx, noResolve)
		for _, ip := range ips {
			if matchIPSuffix(ip, pfx) {
				return true, ip.String(), ""
			}
		}
		return false, "", ""

	case "DST-PORT":
		if !in.hasPort {
			return false, "", ""
		}
		return matchPortSpec(pr.payload, in.port), "", ""

	case "NETWORK":
		return strings.EqualFold(in.network, pr.payload), "", ""

	case "PROCESS-NAME":
		if in.process == "" {
			return false, "", ""
		}
		base := processBaseName(in.process)
		return strings.EqualFold(base, pr.payload) || strings.EqualFold(in.process, pr.payload), "", ""

	case "PROCESS-NAME-WILDCARD":
		if in.process == "" {
			return false, "", ""
		}
		return matchWildcard(strings.ToLower(pr.payload), strings.ToLower(processBaseName(in.process))), "", ""

	case "PROCESS-NAME-REGEX":
		if in.process == "" {
			return false, "", ""
		}
		re, err := regexp.Compile(pr.payload)
		if err != nil {
			return false, "", ""
		}
		return re.MatchString(processBaseName(in.process)), "", ""

	case "PROCESS-PATH":
		if in.process == "" {
			return false, "", ""
		}
		return strings.EqualFold(in.process, pr.payload), "", ""

	case "PROCESS-PATH-WILDCARD":
		if in.process == "" {
			return false, "", ""
		}
		return matchWildcard(strings.ToLower(pr.payload), strings.ToLower(in.process)), "", ""

	case "PROCESS-PATH-REGEX":
		if in.process == "" {
			return false, "", ""
		}
		re, err := regexp.Compile(pr.payload)
		if err != nil {
			return false, "", ""
		}
		return re.MatchString(in.process), "", ""

	case "RULE-SET":
		if getRuleSet == nil {
			return false, "", "nested rule-set unavailable"
		}
		rs := getRuleSet(pr.payload)
		return rs.match(ctx, in, noResolve)

	case "AND", "OR", "NOT":
		return matchLogicRule(ctx, pr.ruleType, pr.payload, in, getRuleSet, noResolve)

	case "GEOIP", "GEOSITE", "IP-ASN", "SRC-GEOIP", "SRC-IP-ASN", "SUB-RULE":
		return false, "", "requires " + pr.ruleType + " database"

	default:
		return false, "", ""
	}
}

func matchLogicRule(
	ctx context.Context,
	op, payload string,
	in *evalInput,
	getRuleSet func(string) *loadedRuleSet,
	noResolve bool,
) (bool, string, string) {
	inner := strings.TrimSpace(payload)
	if !strings.HasPrefix(inner, "(") || !strings.HasSuffix(inner, ")") {
		return false, "", ""
	}
	inner = strings.TrimSpace(inner[1 : len(inner)-1])
	items := splitTopLevelCommas(inner)
	if len(items) == 0 {
		return false, "", ""
	}

	evalSub := func(rawItem string) (bool, string, string) {
		sub := strings.TrimSpace(rawItem)
		if strings.HasPrefix(sub, "(") && strings.HasSuffix(sub, ")") {
			sub = strings.TrimSpace(sub[1 : len(sub)-1])
		}
		spr, ok := parseRuleLine(sub, false)
		if !ok {
			return false, "", ""
		}
		return matchParsedRule(ctx, spr, in, getRuleSet, noResolve || spr.noResolve)
	}

	switch op {
	case "NOT":
		ok, _, skip := evalSub(items[0])
		if skip != "" {
			return false, "", skip
		}
		return !ok, "", ""
	case "AND":
		for _, it := range items {
			ok, _, skip := evalSub(it)
			if skip != "" {
				return false, "", skip
			}
			if !ok {
				return false, "", ""
			}
		}
		return true, "", ""
	case "OR":
		var lastSkip string
		for _, it := range items {
			ok, det, skip := evalSub(it)
			if ok {
				return true, det, ""
			}
			if skip != "" {
				lastSkip = skip
			}
		}
		return false, "", lastSkip
	}
	return false, "", ""
}

func matchPortSpec(spec string, port int) bool {
	for seg := range strings.SplitSeq(spec, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if dash := strings.IndexByte(seg, '-'); dash > 0 {
			lo, err1 := strconv.Atoi(strings.TrimSpace(seg[:dash]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(seg[dash+1:]))
			if err1 == nil && err2 == nil && port >= lo && port <= hi {
				return true
			}
		} else if p, err := strconv.Atoi(seg); err == nil && p == port {
			return true
		}
	}
	return false
}

func matchIPSuffix(addr netip.Addr, pfx netip.Prefix) bool {
	a := addr.Unmap()
	b := pfx.Addr().Unmap()
	if a.Is4() != b.Is4() {
		return false
	}
	bits := pfx.Bits()
	if a.Is4() {
		a4 := a.As4()
		b4 := b.As4()
		av := uint32(a4[0])<<24 | uint32(a4[1])<<16 | uint32(a4[2])<<8 | uint32(a4[3])
		bv := uint32(b4[0])<<24 | uint32(b4[1])<<16 | uint32(b4[2])<<8 | uint32(b4[3])
		var mask uint32
		if bits >= 32 {
			mask = ^uint32(0)
		} else if bits > 0 {
			mask = (uint32(1) << uint(bits)) - 1
		}
		return (av & mask) == (bv & mask)
	}
	a16 := a.As16()
	b16 := b.As16()
	rem := bits
	for i := 15; i >= 0 && rem > 0; i-- {
		if rem >= 8 {
			if a16[i] != b16[i] {
				return false
			}
			rem -= 8
		} else {
			mask := byte((1 << uint(rem)) - 1)
			if (a16[i] & mask) != (b16[i] & mask) {
				return false
			}
			rem = 0
		}
	}
	return true
}

func processBaseName(p string) string {
	s := strings.TrimRight(strings.TrimSpace(p), `/\`)
	if idx := strings.LastIndexAny(s, `/\`); idx >= 0 {
		return s[idx+1:]
	}
	return s
}

func matchWildcard(pattern, text string) bool {
	p, t := 0, 0
	starIdx, matchIdx := -1, 0
	for t < len(text) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == text[t]):
			p++
			t++
		case p < len(pattern) && pattern[p] == '*':
			starIdx = p
			matchIdx = t
			p++
		case starIdx != -1:
			p = starIdx + 1
			matchIdx++
			t = matchIdx
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}
