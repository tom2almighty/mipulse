package coremanager

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/tom2almighty/mipulse/internal/collector"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/storage"
)

const (
	DefaultMihomoUA    = "clash.meta"
	MaxRemoteYAMLBytes = 16 * 1024 * 1024
)

var profileHTTPClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		Proxy:           nil,
		MaxIdleConns:    4,
		IdleConnTimeout: 30 * time.Second,
	},
}

type preparedSource struct {
	yamlPath string
	conn     mihomo.YAMLConnection
	warning  string
}

type CoreSnapshot struct {
	Running          bool
	PID              uint32
	TunEnabled       *bool
	ProxyEnabled     bool
	ProxyServer      string
	ProxyPort        uint16
	ProxyTargetsCore bool
	Mode             string
	Version          string
	WebURL           string
	Endpoint         string
	ActiveYAMLPath   string
	Autostart        platform.AutostartStatus
	IsElevated       bool
	Notice           string
	LastError        string
	Capabilities     platform.Capabilities
}

type CoreManager struct {
	paths     config.AppPaths
	store     *storage.Storage
	client    *mihomo.Client
	plat      platform.Adapter
	collector *collector.CollectorService

	mu             sync.RWMutex
	cfg            config.AppConfig
	pid            uint32
	ownedPID       uint32
	conn           *mihomo.YAMLConnection
	activeYAMLPath string
	tunEnabled     *bool
	mode           string
	version        string
	proxyState     platform.SystemProxyState
	autostart      platform.AutostartStatus
	isElevated     bool
	notice         string
	lastError      string
}

func New(paths config.AppPaths, store *storage.Storage, cfg config.AppConfig, client *mihomo.Client, plat platform.Adapter, col *collector.CollectorService) *CoreManager {
	return &CoreManager{
		paths:      paths,
		store:      store,
		client:     client,
		plat:       plat,
		collector:  col,
		cfg:        cfg,
		isElevated: plat.IsElevated(),
		autostart:  platform.AutostartStatus{Level: platform.AutostartOff, DelaySeconds: 15},
	}
}

func (m *CoreManager) Config() config.AppConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

func (m *CoreManager) Capabilities() platform.Capabilities {
	return m.plat.Capabilities()
}

func (m *CoreManager) Boot() {
	m.RefreshProxyState()
	m.RefreshAutostartState()
	m.syncAutostartLaunchArg()

	cfg := m.Config()
	if !cfg.HasManagedCoreConfigured() {
		return
	}
	exePath := config.ResolvePath(m.paths.BaseDir, cfg.Core.Path)
	existing, _ := m.plat.FindProcessByPath(exePath)
	if cfg.Core.AutoStartCore || existing > 0 {
		_ = m.StartCore()
	}
}

func (m *CoreManager) RefreshProxyState() {
	st, err := m.plat.GetSystemProxy()
	if err != nil {
		return
	}
	m.mu.Lock()
	m.proxyState = st
	m.mu.Unlock()
}

func (m *CoreManager) RefreshAutostartState() {
	st, err := m.plat.GetAutostart(m.paths.ExePath)
	if err != nil {
		return
	}
	m.mu.Lock()
	m.autostart = st
	m.mu.Unlock()
}

func (m *CoreManager) syncAutostartLaunchArg() {
	m.mu.RLock()
	st := m.autostart
	m.mu.RUnlock()
	if st.Level != platform.AutostartOff && !st.HasLaunchArg {
		_ = m.plat.SetAutostart(m.paths.ExePath, st.Level, st.DelaySeconds)
		m.RefreshAutostartState()
	}
}

func (m *CoreManager) RefreshLiveStatus() {
	m.RefreshProxyState()

	m.mu.Lock()
	cfg := m.cfg
	pid := m.pid
	conn := m.conn
	m.mu.Unlock()

	exePath := config.ResolvePath(m.paths.BaseDir, cfg.Core.Path)

	if pid > 0 && !m.plat.IsProcessAlive(pid, exePath) {
		m.mu.Lock()
		m.pid = 0
		m.ownedPID = 0
		m.tunEnabled = nil
		pid = 0
		m.mu.Unlock()
	}

	if pid == 0 && exePath != "" {
		if found, err := m.plat.FindProcessByPath(exePath); err == nil && found > 0 {
			m.mu.Lock()
			m.pid = found
			m.ownedPID = 0
			pid = found
			m.mu.Unlock()
		}
	}

	if pid > 0 && conn == nil && cfg.HasManagedCoreConfigured() {
		if prep, err := m.prepareSource(cfg, true); err == nil {
			m.mu.Lock()
			m.conn = &prep.conn
			m.activeYAMLPath = prep.yamlPath
			conn = &prep.conn
			m.mu.Unlock()
		}
	}

	if pid > 0 && conn != nil && conn.Endpoint != "" {
		ctrl := mihomo.ControllerSettings{URL: conn.Endpoint, Secret: conn.Secret}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		kc, kcErr := m.client.Configs(ctx, ctrl)
		ver, verErr := m.client.Version(ctx, ctrl)
		cancel()

		m.mu.Lock()
		if kcErr == nil {
			tun := kc.Tun.Enable
			m.tunEnabled = &tun
			m.mode = kc.Mode
			if kc.MixedPort > 0 && m.conn != nil {
				m.conn.ProxyPort = uint16(kc.MixedPort)
			}
		}
		if verErr == nil {
			m.version = ver.Version
		}
		m.mu.Unlock()
	}
}

func (m *CoreManager) Snapshot() CoreSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var endpoint, secret, webURL string
	var yamlPort uint16
	if m.conn != nil {
		endpoint = m.conn.Endpoint
		secret = m.conn.Secret
		yamlPort = m.conn.ProxyPort
		webURL = mihomo.ControllerSettings{URL: endpoint, Secret: secret}.WebUIURL()
	}

	expHost := config.DefaultProxyHost
	effPort := yamlPort
	if m.cfg.SystemProxy.UseCustom {
		if h := strings.TrimSpace(m.cfg.SystemProxy.Host); h != "" {
			expHost = h
		}
		if m.cfg.SystemProxy.Port > 0 {
			effPort = m.cfg.SystemProxy.Port
		}
	}

	return CoreSnapshot{
		Running:          m.pid > 0,
		PID:              m.pid,
		TunEnabled:       m.tunEnabled,
		ProxyEnabled:     m.proxyState.Enabled,
		ProxyServer:      m.proxyState.Server,
		ProxyPort:        yamlPort,
		ProxyTargetsCore: m.proxyState.Enabled && platform.ProxyServerTargets(m.proxyState.Server, expHost, effPort),
		Mode:             m.mode,
		Version:          m.version,
		WebURL:           webURL,
		Endpoint:         endpoint,
		ActiveYAMLPath:   m.activeYAMLPath,
		Autostart:        m.autostart,
		IsElevated:       m.isElevated,
		Notice:           m.notice,
		LastError:        m.lastError,
		Capabilities:     m.plat.Capabilities(),
	}
}

func (m *CoreManager) StartCore() error {
	cfg := m.Config()
	if err := cfg.ValidateCore(m.paths.BaseDir); err != nil {
		m.setError(err.Error())
		return err
	}
	exePath := config.ResolvePath(m.paths.BaseDir, cfg.Core.Path)

	existing, err := m.plat.FindProcessByPath(exePath)
	if err != nil {
		m.setError(err.Error())
		return err
	}

	var prep preparedSource
	var pid, owned uint32
	if existing > 0 {
		prep, err = m.prepareSource(cfg, true)
		if err != nil {
			m.setError(err.Error())
			return err
		}
		pid = existing
		owned = 0
	} else {
		prep, err = m.prepareSource(cfg, false)
		if err != nil {
			m.setError(err.Error())
			return err
		}
		workDir := filepath.Dir(exePath)
		pid, err = m.plat.StartCoreHidden(exePath, workDir, prep.yamlPath)
		if err != nil {
			m.setError(err.Error())
			return err
		}
		owned = pid
	}

	m.mu.Lock()
	m.pid = pid
	m.ownedPID = owned
	m.conn = &prep.conn
	m.activeYAMLPath = prep.yamlPath
	m.notice = prep.warning
	m.lastError = ""
	m.mu.Unlock()

	if prep.conn.Endpoint != "" {
		ctrl := mihomo.ControllerSettings{URL: prep.conn.Endpoint, Secret: prep.conn.Secret}
		deadline := time.Now().Add(15 * time.Second)
		var kc mihomo.KernelConfig
		var ver mihomo.VersionInfo
		ready := false
		for time.Now().Before(deadline) {
			if !m.plat.IsProcessAlive(pid, exePath) {
				err := errors.New("mihomo process exited immediately after start")
				m.mu.Lock()
				m.pid = 0
				m.ownedPID = 0
				m.tunEnabled = nil
				m.lastError = err.Error()
				m.mu.Unlock()
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			var kcErr error
			kc, kcErr = m.client.Configs(ctx, ctrl)
			if kcErr == nil {
				ver, _ = m.client.Version(ctx, ctrl)
				cancel()
				ready = true
				break
			}
			cancel()
			time.Sleep(400 * time.Millisecond)
		}

		if ready {
			m.mu.Lock()
			tun := kc.Tun.Enable
			m.tunEnabled = &tun
			m.mode = kc.Mode
			m.version = ver.Version
			if owned != 0 && prep.conn.TunEnabled && !m.isElevated && !kc.Tun.Enable {
				loc := i18n.ResolveLocale(string(cfg.Ui.Language))
				hint := i18n.TunPrivilegeHint(loc, runtime.GOOS)
				if m.notice != "" {
					m.notice = m.notice + " · " + hint
				} else {
					m.notice = hint
				}
			}
			m.mu.Unlock()
		}
		_ = m.collector.SyncManagedBackend("Local Mihomo", prep.conn.Endpoint, prep.conn.Secret)
	}

	m.RefreshProxyState()
	return nil
}

func (m *CoreManager) StopCore(disableProxyIfTargeted bool) error {
	snap := m.Snapshot()
	if disableProxyIfTargeted && snap.ProxyTargetsCore && m.plat.Capabilities().SupportsSystemProxy {
		_ = m.plat.SetSystemProxy(false, platform.SystemProxySpec{})
	}

	cfg := m.Config()
	exePath := config.ResolvePath(m.paths.BaseDir, cfg.Core.Path)
	pid := snap.PID
	if pid == 0 && exePath != "" {
		pid, _ = m.plat.FindProcessByPath(exePath)
	}
	if pid > 0 {
		if err := m.plat.StopProcess(pid, exePath); err != nil {
			m.setError(err.Error())
			return err
		}
	}

	m.mu.Lock()
	m.pid = 0
	m.ownedPID = 0
	m.tunEnabled = nil
	m.notice = ""
	m.lastError = ""
	m.mu.Unlock()

	m.RefreshProxyState()
	return nil
}

func (m *CoreManager) RestartCore() error {
	cfg := m.Config()
	if err := cfg.ValidateCore(m.paths.BaseDir); err != nil {
		m.setError(err.Error())
		return err
	}
	// Pre-download remote YAML before stopping the running core.
	prep, err := m.prepareSource(cfg, false)
	if err != nil {
		m.setError(err.Error())
		return err
	}
	if err := m.StopCore(false); err != nil {
		return err
	}
	m.mu.Lock()
	m.conn = &prep.conn
	m.activeYAMLPath = prep.yamlPath
	m.mu.Unlock()
	return m.StartCore()
}

func (m *CoreManager) ToggleSystemProxy() (bool, error) {
	if !m.plat.Capabilities().SupportsSystemProxy {
		return false, errors.New("system proxy is not supported on this platform")
	}
	m.RefreshProxyState()
	snap := m.Snapshot()
	if snap.ProxyEnabled {
		if err := m.plat.SetSystemProxy(false, platform.SystemProxySpec{}); err != nil {
			return false, err
		}
		m.RefreshProxyState()
		return false, nil
	}

	spec, err := m.resolveSystemProxySpec()
	if err != nil {
		return false, err
	}
	if err := m.plat.SetSystemProxy(true, spec); err != nil {
		return false, err
	}
	m.RefreshProxyState()
	return true, nil
}

func (m *CoreManager) ApplySystemProxyConfig(sp config.SystemProxyConfig) error {
	cfg := m.Config()
	cfg.SystemProxy = sp
	if err := m.SaveConfig(cfg); err != nil {
		return err
	}
	m.RefreshProxyState()
	if m.Snapshot().ProxyEnabled && m.plat.Capabilities().SupportsSystemProxy {
		spec, err := m.resolveSystemProxySpec()
		if err != nil {
			return err
		}
		if err := m.plat.SetSystemProxy(true, spec); err != nil {
			return err
		}
		m.RefreshProxyState()
	}
	return nil
}

func (m *CoreManager) resolveSystemProxySpec() (platform.SystemProxySpec, error) {
	cfg := m.Config()
	sp := cfg.SystemProxy
	host := config.DefaultProxyHost
	if sp.UseCustom && strings.TrimSpace(sp.Host) != "" {
		host = strings.TrimSpace(sp.Host)
	}
	var port uint16
	if sp.UseCustom && sp.Port > 0 {
		port = sp.Port
	} else {
		p, err := m.ResolveProxyPort()
		if err != nil {
			return platform.SystemProxySpec{}, err
		}
		port = p
	}
	bypassRaw := config.DefaultProxyBypass
	if sp.UseCustom {
		bypassRaw = sp.Bypass
	}
	return platform.SystemProxySpec{
		Host:   host,
		Port:   port,
		Bypass: platform.ParseProxyBypass(bypassRaw),
	}, nil
}

func (m *CoreManager) ResolveProxyPort() (uint16, error) {
	m.mu.RLock()
	conn := m.conn
	cfg := m.cfg
	m.mu.RUnlock()

	if conn != nil && conn.ProxyPort > 0 {
		return conn.ProxyPort, nil
	}
	if prep, err := m.prepareSource(cfg, true); err == nil && prep.conn.ProxyPort > 0 {
		return prep.conn.ProxyPort, nil
	}
	return 0, errors.New("no mixed-port or HTTP proxy port found in active YAML")
}

func (m *CoreManager) EffectiveProxyHostPort() (string, uint16) {
	cfg := m.Config()
	host := config.DefaultProxyHost
	if cfg.SystemProxy.UseCustom && strings.TrimSpace(cfg.SystemProxy.Host) != "" {
		host = strings.TrimSpace(cfg.SystemProxy.Host)
	}
	if cfg.SystemProxy.UseCustom && cfg.SystemProxy.Port > 0 {
		return host, cfg.SystemProxy.Port
	}
	if p, err := m.ResolveProxyPort(); err == nil && p > 0 {
		return host, p
	}
	return host, 7890
}

func (m *CoreManager) ToggleTun() (bool, error) {
	snap := m.Snapshot()
	if !snap.Running {
		return false, errors.New("start Mihomo core before toggling TUN mode")
	}
	if snap.Endpoint == "" {
		return false, errors.New("no external-controller configured in active YAML")
	}
	m.mu.RLock()
	conn := m.conn
	cfg := m.cfg
	m.mu.RUnlock()

	ctrl := mihomo.ControllerSettings{URL: conn.Endpoint, Secret: conn.Secret}
	cur := false
	if snap.TunEnabled != nil {
		cur = *snap.TunEnabled
	}
	target := !cur

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.client.SetTun(ctx, ctrl, target); err != nil {
		return false, err
	}
	time.Sleep(500 * time.Millisecond)

	kc, err := m.client.Configs(ctx, ctrl)
	if err != nil {
		return false, err
	}
	actual := kc.Tun.Enable
	m.mu.Lock()
	m.tunEnabled = &actual
	m.mu.Unlock()

	if target && !actual {
		loc := i18n.ResolveLocale(string(cfg.Ui.Language))
		return false, errors.New(i18n.TunPrivilegeHint(loc, runtime.GOOS))
	}
	return actual, nil
}

func (m *CoreManager) SwitchProfile(name string) error {
	cfg := m.Config()
	if _, ok := cfg.Profiles[name]; !ok {
		return fmt.Errorf("profile %q not found", name)
	}
	cfg.Core.ActiveProfile = name
	if err := m.SaveConfig(cfg); err != nil {
		return err
	}
	if m.Snapshot().Running {
		return m.RestartCore()
	}
	return nil
}

func (m *CoreManager) SaveConfig(next config.AppConfig) error {
	next.Normalize()
	if err := m.store.SaveAppConfig(next); err != nil {
		return err
	}
	m.pruneRemoteProfileCache(next)
	m.collector.UpdateMonitorConfig(next.Monitor)
	m.mu.Lock()
	m.cfg = next
	m.mu.Unlock()
	return nil
}

func (m *CoreManager) SetAutostart(level platform.AutostartLevel, delay uint32) error {
	if err := m.plat.SetAutostart(m.paths.ExePath, level, delay); err != nil {
		return err
	}
	m.RefreshAutostartState()
	return nil
}

func (m *CoreManager) RelaunchElevated() error {
	return m.plat.RelaunchElevated(m.paths.ExePath)
}

func (m *CoreManager) setError(msg string) {
	m.mu.Lock()
	m.lastError = msg
	m.mu.Unlock()
}

func (m *CoreManager) ActiveYAMLFilePath() string {
	m.mu.RLock()
	active := m.activeYAMLPath
	cfg := m.cfg
	m.mu.RUnlock()
	if active != "" {
		if _, err := os.Stat(active); err == nil {
			return active
		}
	}
	if prep, err := m.prepareSource(cfg, true); err == nil {
		return prep.yamlPath
	}
	return ""
}

func (m *CoreManager) CoreHomeDir() string {
	cfg := m.Config()
	if strings.TrimSpace(cfg.Core.Path) != "" {
		exePath := config.ResolvePath(m.paths.BaseDir, cfg.Core.Path)
		return filepath.Dir(exePath)
	}
	if p := m.ActiveYAMLFilePath(); p != "" {
		return filepath.Dir(p)
	}
	return ""
}

func (m *CoreManager) prepareSource(cfg config.AppConfig, cachedOnly bool) (preparedSource, error) {
	p, ok := cfg.Profiles[cfg.Core.ActiveProfile]
	if !ok {
		return preparedSource{}, errors.New("no active profile selected")
	}
	if p.Type == config.ProfileLocal {
		yamlPath := config.ResolvePath(m.paths.BaseDir, p.Path)
		raw, err := os.ReadFile(yamlPath)
		if err != nil {
			return preparedSource{}, fmt.Errorf("cannot read local YAML file %s: %w", yamlPath, err)
		}
		conn, err := mihomo.ReadYAMLConnection(raw)
		if err != nil {
			return preparedSource{}, fmt.Errorf("invalid YAML %s: %w", yamlPath, err)
		}
		return preparedSource{yamlPath: yamlPath, conn: conn}, nil
	}

	return m.prepareRemoteSource(p.URL, cachedOnly)
}

func remoteCacheFilename(rawURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawURL)))
	return hex.EncodeToString(sum[:16]) + ".yaml"
}

func (m *CoreManager) prepareRemoteSource(rawURL string, cachedOnly bool) (preparedSource, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return preparedSource{}, errors.New("remote profile URL is empty")
	}
	cachePath := filepath.Join(m.paths.ProfileCacheDir, remoteCacheFilename(u))

	var cachedBytes []byte
	var cachedConn mihomo.YAMLConnection
	hasCache := false
	if b, err := os.ReadFile(cachePath); err == nil {
		if c, err := mihomo.ReadYAMLConnection(b); err == nil {
			cachedBytes = b
			cachedConn = c
			hasCache = true
		}
	}
	_ = cachedBytes

	if cachedOnly {
		if !hasCache {
			return preparedSource{}, errors.New("remote profile is not cached yet; start or restart core first")
		}
		return preparedSource{yamlPath: cachePath, conn: cachedConn}, nil
	}

	ua := DefaultMihomoUA
	if hasCache && cachedConn.GlobalUA != "" {
		ua = cachedConn.GlobalUA
	}

	dlCtx, dlCancel := context.WithTimeout(context.Background(), 20*time.Second)
	body, err := downloadProfileYAML(dlCtx, u, ua)
	dlCancel()
	if err == nil {
		conn, parseErr := mihomo.ReadYAMLConnection(body)
		if parseErr != nil {
			err = fmt.Errorf("downloaded YAML invalid: %w", parseErr)
		} else if writeErr := config.AtomicWrite(cachePath, body); writeErr != nil {
			err = fmt.Errorf("cache write failed: %w", writeErr)
		} else {
			return preparedSource{yamlPath: cachePath, conn: conn}, nil
		}
	}

	if hasCache {
		return preparedSource{
			yamlPath: cachePath,
			conn:     cachedConn,
			warning:  fmt.Sprintf("Remote subscription fetch failed (%v); using cached profile", err),
		}, nil
	}
	return preparedSource{}, err
}

func downloadProfileYAML(ctx context.Context, rawURL, ua string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := profileHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, MaxRemoteYAMLBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxRemoteYAMLBytes {
		return nil, errors.New("remote YAML exceeds 16 MiB limit")
	}
	return data, nil
}

func (m *CoreManager) pruneRemoteProfileCache(cfg config.AppConfig) {
	keep := make(map[string]struct{})
	for _, p := range cfg.Profiles {
		if p.Type == config.ProfileURL && strings.TrimSpace(p.URL) != "" {
			keep[remoteCacheFilename(p.URL)] = struct{}{}
		}
	}
	entries, err := os.ReadDir(m.paths.ProfileCacheDir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if len(name) == 37 && strings.HasSuffix(name, ".yaml") {
			if _, ok := keep[name]; !ok {
				_ = os.Remove(filepath.Join(m.paths.ProfileCacheDir, name))
			}
		}
	}
}
