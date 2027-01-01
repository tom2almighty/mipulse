package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/net/publicsuffix"
	"gopkg.in/yaml.v3"
)

const (
	DirectOutbound     = "DIRECT"
	UnknownRuleGroup   = "unknown"
	DNSModeNormal      = "normal"
	DNSModeFakeIP      = "fake-ip"
	DNSModeFakeIPUnres = "fake-ip-unresolved"
	DNSModeRedirHost   = "redir-host"
)

type ControllerSettings struct {
	URL    string
	Secret string
}

func (c ControllerSettings) Normalized() ControllerSettings {
	return ControllerSettings{
		URL:    strings.TrimRight(strings.TrimSpace(c.URL), "/"),
		Secret: strings.TrimSpace(c.Secret),
	}
}

func (c ControllerSettings) WebUIURL() string {
	n := c.Normalized()
	if n.URL == "" {
		return ""
	}
	base := n.URL + "/ui/"
	if n.Secret != "" {
		return base + "?secret=" + url.QueryEscape(n.Secret)
	}
	return base
}

type YAMLConnection struct {
	Endpoint   string
	Secret     string
	ProxyPort  uint16
	HasTun     bool
	TunEnabled bool
	GlobalUA   string
}

type rawYAMLConfig struct {
	ExternalController string `yaml:"external-controller"`
	Secret             string `yaml:"secret"`
	MixedPort          int    `yaml:"mixed-port"`
	Port               int    `yaml:"port"`
	GlobalUA           string `yaml:"global-ua"`
	Listeners          []struct {
		Type   string `yaml:"type"`
		Listen string `yaml:"listen"`
		Port   int    `yaml:"port"`
	} `yaml:"listeners"`
	Tun *struct {
		Enable *bool `yaml:"enable"`
	} `yaml:"tun"`
}

// ReadYAMLConnection parses Mihomo YAML read-only without mutating the source file.
func ReadYAMLConnection(data []byte) (YAMLConnection, error) {
	var parsed rawYAMLConfig
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return YAMLConnection{}, err
	}
	endpoint, err := normalizeControllerEndpoint(parsed.ExternalController)
	if err != nil {
		return YAMLConnection{}, err
	}

	var proxyPort uint16
	switch {
	case parsed.MixedPort > 0 && parsed.MixedPort <= 65535:
		proxyPort = uint16(parsed.MixedPort)
	case parsed.Port > 0 && parsed.Port <= 65535:
		proxyPort = uint16(parsed.Port)
	default:
		var httpFallback uint16
		for _, l := range parsed.Listeners {
			if l.Port <= 0 || l.Port > 65535 || !isLocalListenAddr(l.Listen) {
				continue
			}
			typ := strings.ToLower(strings.TrimSpace(l.Type))
			if typ == "mixed" {
				proxyPort = uint16(l.Port)
				break
			}
			if typ == "http" && httpFallback == 0 {
				httpFallback = uint16(l.Port)
			}
		}
		if proxyPort == 0 {
			proxyPort = httpFallback
		}
	}

	hasTun := parsed.Tun != nil
	tunEnabled := hasTun && parsed.Tun.Enable != nil && *parsed.Tun.Enable

	return YAMLConnection{
		Endpoint:   endpoint,
		Secret:     parsed.Secret,
		ProxyPort:  proxyPort,
		HasTun:     hasTun,
		TunEnabled: tunEnabled,
		GlobalUA:   strings.TrimSpace(parsed.GlobalUA),
	}, nil
}

func isLocalListenAddr(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	switch s {
	case "", "0.0.0.0", "::", "*", "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

func normalizeControllerEndpoint(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid external-controller: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("invalid external-controller URL: %s", s)
	}
	host := u.Hostname()
	port := u.Port()
	switch host {
	case "0.0.0.0", "*":
		host = "127.0.0.1"
	case "::", "[::]":
		host = "::1"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if port != "" {
		u.Host = host + ":" + port
	} else {
		u.Host = host
	}
	return strings.TrimRight(u.String(), "/"), nil
}

type FakeIPDetector struct {
	prefixes []netip.Prefix
}

func NewFakeIPDetector(extraCIDRs []string) FakeIPDetector {
	defaults := []string{"198.18.0.0/15", "fc00::/18"}
	seen := make(map[netip.Prefix]struct{})
	prefixes := make([]netip.Prefix, 0, len(defaults)+len(extraCIDRs))
	add := func(raw string) {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		prefixes = append(prefixes, p)
	}
	for _, d := range defaults {
		add(d)
	}
	for _, e := range extraCIDRs {
		if strings.TrimSpace(e) != "" {
			add(e)
		}
	}
	return FakeIPDetector{prefixes: prefixes}
}

func (d FakeIPDetector) IsFakeIP(ipStr string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	for _, p := range d.prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func IsFakeIPMode(mode string) bool {
	return mode == DNSModeFakeIP || mode == DNSModeFakeIPUnres
}

type ConnectionMetadata struct {
	Network           string `json:"network"`
	Type              string `json:"type"`
	SourceIP          string `json:"sourceIP"`
	DestinationIP     string `json:"destinationIP"`
	DestinationPort   string `json:"destinationPort"`
	RemoteDestination string `json:"remoteDestination"`
	Host              string `json:"host"`
	SniffHost         string `json:"sniffHost"`
	DNSMode           string `json:"dnsMode"`
	Process           string `json:"process"`
	ProcessPath       string `json:"processPath"`
}

type RawConnection struct {
	ID          string             `json:"id"`
	Metadata    ConnectionMetadata `json:"metadata"`
	Upload      int64              `json:"upload"`
	Download    int64              `json:"download"`
	Start       string             `json:"start"`
	Chains      []string           `json:"chains"`
	Rule        string             `json:"rule"`
	RulePayload string             `json:"rulePayload"`
}

type ConnectionsSnapshot struct {
	Connections   []RawConnection `json:"connections"`
	UploadTotal   int64           `json:"uploadTotal"`
	DownloadTotal int64           `json:"downloadTotal"`
	Memory        int64           `json:"memory"`
}

type RuleExtra struct {
	Disabled  bool      `json:"disabled"`
	HitCount  uint64    `json:"hitCount"`
	HitAt     time.Time `json:"hitAt"`
	MissCount uint64    `json:"missCount"`
	MissAt    time.Time `json:"missAt"`
}

type RawRule struct {
	Index   int        `json:"index"`
	Type    string     `json:"type"`
	Payload string     `json:"payload"`
	Proxy   string     `json:"proxy"`
	Size    int        `json:"size"`
	Extra   *RuleExtra `json:"extra,omitempty"`
}

type RulesResponse struct {
	Rules []RawRule `json:"rules"`
}

type RuleProviderInfo struct {
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Behavior    string    `json:"behavior"`
	Format      string    `json:"format"`
	RuleCount   int       `json:"ruleCount"`
	VehicleType string    `json:"vehicleType"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type RuleProvidersResponse struct {
	Providers map[string]RuleProviderInfo `json:"providers"`
}

type DNSAnswer struct {
	Name string `json:"name"`
	Type int    `json:"type"`
	TTL  int    `json:"TTL"`
	Data string `json:"data"`
}

type DNSQueryResponse struct {
	Status int         `json:"Status"`
	Answer []DNSAnswer `json:"Answer"`
}

type ResolvedConnection struct {
	SourceIP      string
	Host          string
	DestinationIP string
	Process       string
	Outbound      string
	IsDirect      bool
	RuleGroup     string
	DNSMode       string
	Network       string
}

func (d FakeIPDetector) ResolveConnection(raw RawConnection) ResolvedConnection {
	m := raw.Metadata
	rawDNS := strings.ToLower(strings.TrimSpace(m.DNSMode))
	isFake := rawDNS == DNSModeFakeIP || d.IsFakeIP(m.DestinationIP)

	hostTrim := strings.TrimSpace(m.Host)
	sniffTrim := strings.TrimSpace(m.SniffHost)
	remoteTrim := strings.TrimSpace(m.RemoteDestination)
	destTrim := strings.TrimSpace(m.DestinationIP)

	var dnsMode string
	switch {
	case isFake:
		if hostTrim == "" && sniffTrim == "" {
			dnsMode = DNSModeFakeIPUnres
		} else {
			dnsMode = DNSModeFakeIP
		}
	case rawDNS == DNSModeRedirHost:
		dnsMode = DNSModeRedirHost
	default:
		dnsMode = DNSModeNormal
	}

	host := firstNonEmpty(hostTrim, sniffTrim, remoteTrim, destTrim, "Unknown")

	destIP := destTrim
	if remoteTrim != "" && (destTrim == "" || d.IsFakeIP(destTrim)) {
		destIP = remoteTrim
	}

	proc := strings.TrimSpace(m.Process)
	if proc == "" {
		proc = processBasename(m.ProcessPath)
	}
	if proc == "" {
		proc = "Unknown"
	}

	netName := strings.ToLower(strings.TrimSpace(m.Network))
	if netName == "" {
		netName = "unknown"
	}

	outbound := firstOutbound(raw.Chains)
	isDirect := IsDirectConnection(raw.Chains)

	srcIP := strings.TrimSpace(m.SourceIP)
	if srcIP == "" {
		srcIP = "Inner"
	}

	return ResolvedConnection{
		SourceIP:      srcIP,
		Host:          host,
		DestinationIP: destIP,
		Process:       proc,
		Outbound:      outbound,
		IsDirect:      isDirect,
		RuleGroup:     RuleGroupLabel(raw.Rule, raw.RulePayload),
		DNSMode:       dnsMode,
		Network:       netName,
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func processBasename(path string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(path), `/\`)
	if trimmed == "" {
		return ""
	}
	idx := strings.LastIndexAny(trimmed, `/\`)
	if idx >= 0 {
		return strings.TrimSpace(trimmed[idx+1:])
	}
	return trimmed
}

func SanitizeChains(chains []string) []string {
	out := make([]string, 0, len(chains))
	for _, c := range chains {
		if t := strings.TrimSpace(c); t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return []string{DirectOutbound}
	}
	return out
}

func firstOutbound(chains []string) string {
	for _, c := range chains {
		if t := strings.TrimSpace(c); t != "" {
			return t
		}
	}
	return DirectOutbound
}

func IsDirectConnection(chains []string) bool {
	sawAny := false
	for _, c := range chains {
		t := strings.TrimSpace(c)
		if t == "" {
			continue
		}
		sawAny = true
		if strings.EqualFold(t, DirectOutbound) {
			return true
		}
	}
	return !sawAny
}

func RuleGroupLabel(rule, payload string) string {
	r := strings.ToLower(strings.TrimSpace(rule))
	p := strings.TrimSpace(payload)
	if r == "" {
		return UnknownRuleGroup
	}
	if p == "" {
		return r
	}
	return r + ":" + p
}

// NormalizeHost groups subdomains to eTLD+1 while preserving IP addresses and stripping optional ports safely.
func NormalizeHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end > 0 {
			inner := s[1:end]
			rest := s[end+1:]
			if rest == "" || (strings.HasPrefix(rest, ":") && isAllDigits(rest[1:])) {
				s = inner
			}
		}
	} else if colon := strings.LastIndexByte(s, ':'); colon > 0 {
		left, right := s[:colon], s[colon+1:]
		if !strings.Contains(left, ":") && isAllDigits(right) {
			s = left
		}
	}

	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.String()
	}

	lower := strings.TrimSuffix(strings.ToLower(s), ".")
	if lower == "" || !strings.Contains(lower, ".") {
		return lower
	}
	if dom, err := publicsuffix.EffectiveTLDPlusOne(lower); err == nil && dom != "" {
		return dom
	}
	return lower
}

func isAllDigits(s string) bool {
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

type VersionInfo struct {
	Version string `json:"version"`
	Meta    bool   `json:"meta"`
	Premium bool   `json:"premium"`
}

type KernelTunConfig struct {
	Enable bool   `json:"enable"`
	Stack  string `json:"stack"`
}

type KernelDNSConfig struct {
	Enable       bool   `json:"enable"`
	EnhancedMode string `json:"enhanced-mode"`
	FakeIPRange  string `json:"fake-ip-range"`
	FakeIPRange6 string `json:"fake-ip-range6"`
}

type KernelConfig struct {
	Mode      string          `json:"mode"`
	AllowLAN  bool            `json:"allow-lan"`
	MixedPort int             `json:"mixed-port"`
	Port      int             `json:"port"`
	Tun       KernelTunConfig `json:"tun"`
	DNS       KernelDNSConfig `json:"dns"`
}

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				Proxy: nil,
			},
		},
	}
}

func (c *Client) doJSON(ctx context.Context, method string, ctrl ControllerSettings, path string, body any, dst any) error {
	norm := ctrl.Normalized()
	if norm.URL == "" {
		return errors.New("empty controller URL")
	}
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, norm.URL+path, bodyReader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if norm.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+norm.Secret)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("mihomo API %s %s failed (%d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if dst != nil {
		return json.NewDecoder(resp.Body).Decode(dst)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (c *Client) Version(ctx context.Context, ctrl ControllerSettings) (VersionInfo, error) {
	var out VersionInfo
	err := c.doJSON(ctx, http.MethodGet, ctrl, "/version", nil, &out)
	return out, err
}

func (c *Client) Configs(ctx context.Context, ctrl ControllerSettings) (KernelConfig, error) {
	var out KernelConfig
	err := c.doJSON(ctx, http.MethodGet, ctrl, "/configs", nil, &out)
	return out, err
}

func (c *Client) SetTun(ctx context.Context, ctrl ControllerSettings, enable bool) error {
	payload := map[string]any{
		"tun": map[string]bool{
			"enable": enable,
		},
	}
	return c.doJSON(ctx, http.MethodPatch, ctrl, "/configs", payload, nil)
}

func (c *Client) Connections(ctx context.Context, ctrl ControllerSettings) (ConnectionsSnapshot, error) {
	var out ConnectionsSnapshot
	err := c.doJSON(ctx, http.MethodGet, ctrl, "/connections", nil, &out)
	return out, err
}

func (c *Client) Rules(ctx context.Context, ctrl ControllerSettings) (RulesResponse, error) {
	var out RulesResponse
	err := c.doJSON(ctx, http.MethodGet, ctrl, "/rules", nil, &out)
	return out, err
}

func (c *Client) RuleProviders(ctx context.Context, ctrl ControllerSettings) (RuleProvidersResponse, error) {
	var out RuleProvidersResponse
	err := c.doJSON(ctx, http.MethodGet, ctrl, "/providers/rules", nil, &out)
	return out, err
}

func (c *Client) QueryDNS(ctx context.Context, ctrl ControllerSettings, name, qType string) (DNSQueryResponse, error) {
	q := url.Values{}
	q.Set("name", strings.TrimSpace(name))
	if strings.TrimSpace(qType) != "" {
		q.Set("type", strings.TrimSpace(qType))
	}
	var out DNSQueryResponse
	err := c.doJSON(ctx, http.MethodGet, ctrl, "/dns/query?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) StreamConnections(ctx context.Context, ctrl ControllerSettings, onSnapshot func(ConnectionsSnapshot)) error {
	norm := ctrl.Normalized()
	if norm.URL == "" {
		return errors.New("empty controller URL")
	}
	u, err := url.Parse(norm.URL)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	default:
		u.Scheme = "ws"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/connections"
	q := u.Query()
	if norm.Secret != "" {
		q.Set("token", norm.Secret)
	}
	u.RawQuery = q.Encode()

	dialer := websocket.Dialer{
		HandshakeTimeout: 8 * time.Second,
		Proxy:            nil,
	}
	headers := http.Header{}
	if norm.Secret != "" {
		headers.Set("Authorization", "Bearer "+norm.Secret)
	}

	conn, resp, err := dialer.DialContext(ctx, u.String(), headers)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return err
	}
	defer conn.Close()

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
			_ = conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if msgType != websocket.TextMessage {
			continue
		}
		var snap ConnectionsSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			continue
		}
		onSnapshot(snap)
	}
}

func FormatPort(p uint16) string {
	if p == 0 {
		return "-"
	}
	return strconv.Itoa(int(p))
}
