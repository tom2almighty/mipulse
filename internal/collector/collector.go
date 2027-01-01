package collector

import (
	"context"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/storage"
)

type BucketKey struct {
	BackendID   int64
	BucketStart int64
	SourceIP    string
	Host        string
	Process     string
	Outbound    string
	IsDirect    bool
	RuleGroup   string
	DNSMode     string
}

type SpeedPoint struct {
	TimestampMs   int64
	DownloadSpeed int64
	UploadSpeed   int64
}

type BackendStatus struct {
	BackendID               int64
	Name                    string
	URL                     string
	IsManaged               bool
	Connected               bool
	Transport               string
	MihomoVersion           string
	MihomoMode              string
	DNSEnhancedMode         string
	FakeIPRange             string
	TunEnabled              bool
	UploadSpeed             int64
	DownloadSpeed           int64
	UploadTotal             int64
	DownloadTotal           int64
	Memory                  int64
	ActiveConnections       int
	ActiveFakeIPConnections int
	UnresolvedFakeIPConns   int
	RulesSupported          bool
	LastRulesSyncMs         int64
	LastError               string
	LastUpdatedMs           int64
}

const (
	rulesPollInterval      = 5 * time.Minute
	rulesManualMinInterval = 2 * time.Second
)

type RuleKey struct {
	RuleType string
	Payload  string
	Proxy    string
}

type RuleBucketKey struct {
	BackendID   int64
	BucketStart int64
	RuleType    string
	Payload     string
	Proxy       string
}

type ruleBaseline struct {
	rawHit     int64
	rawMiss    int64
	lastHitAt  int64
	lastMissAt int64
	ruleIndex  int
	size       int
	disabled   bool
	active     bool
}

type connTraffic struct {
	upload   int64
	download int64
}

type backendRuntime struct {
	record        storage.BackendRecord
	cancel        context.CancelFunc
	done          chan struct{}
	rulesDone     chan struct{}
	rulesTrigger  chan struct{}
	status        BackendStatus
	speedHistory  []SpeedPoint
	lastSpeedAtMs int64
	lastUpload    int64
	lastDownload  int64
	lastSampleAt  time.Time
	hasSample     bool
	lastConns     map[string]connTraffic
	prevConns     map[string]connTraffic
	detector      mihomo.FakeIPDetector

	rulesMu                 sync.Mutex
	lastRules               map[RuleKey]ruleBaseline
	ruleProviders           map[string]mihomo.RuleProviderInfo
	rulesCatalogLoaded      bool
	lastRulesPollAt         time.Time
	hasActivitySincePoll    atomic.Bool
	hasCompletedInitialPoll atomic.Bool
	rulesForceTrigger       chan struct{}
}

type CollectorService struct {
	store       *storage.Storage
	client      *mihomo.Client
	monitorCfg  atomic.Value // config.MonitorConfig
	dataVersion atomic.Uint64

	mu           sync.RWMutex
	flushMu      sync.Mutex
	shutdownOnce sync.Once
	runtimes     map[int64]*backendRuntime
	buffer       map[BucketKey]storage.TrafficBucketEntry
	ruleBuffer   map[RuleBucketKey]storage.RuleHitBucketEntry

	maintCancel context.CancelFunc
	maintDone   chan struct{}
}

func NewService(store *storage.Storage, client *mihomo.Client, cfg config.MonitorConfig) *CollectorService {
	c := &CollectorService{
		store:      store,
		client:     client,
		runtimes:   make(map[int64]*backendRuntime),
		buffer:     make(map[BucketKey]storage.TrafficBucketEntry),
		ruleBuffer: make(map[RuleBucketKey]storage.RuleHitBucketEntry),
	}
	c.monitorCfg.Store(cfg)
	return c
}

func (c *CollectorService) Start() {
	_ = c.ReloadBackends()
	c.startMaintenanceLoop()
}

func (c *CollectorService) UpdateMonitorConfig(cfg config.MonitorConfig) {
	c.monitorCfg.Store(cfg)
}

func (c *CollectorService) getMonitorConfig() config.MonitorConfig {
	return c.monitorCfg.Load().(config.MonitorConfig)
}

func (c *CollectorService) DataVersion() uint64 {
	return c.dataVersion.Load()
}

func (c *CollectorService) BumpDataVersion() {
	c.dataVersion.Add(1)
}

func (c *CollectorService) SyncManagedBackend(name, url, secret string) error {
	if _, err := c.store.UpsertManagedBackend(name, url, secret); err != nil {
		return err
	}
	return c.ReloadBackends()
}

func (c *CollectorService) ReloadBackends() error {
	records, err := c.store.ListBackends()
	if err != nil {
		return err
	}
	byID := make(map[int64]storage.BackendRecord, len(records))
	for _, r := range records {
		byID[r.ID] = r
	}

	var toStop []*backendRuntime

	c.mu.Lock()
	for id, rt := range c.runtimes {
		rec, exists := byID[id]
		if !exists || rt.record.URL != rec.URL || rt.record.Secret != rec.Secret || rt.record.Enabled != rec.Enabled {
			toStop = append(toStop, rt)
			delete(c.runtimes, id)
		} else {
			rt.record.Name = rec.Name
			rt.record.IsManaged = rec.IsManaged
			rt.status.Name = rec.Name
			rt.status.IsManaged = rec.IsManaged
		}
	}

	for _, rec := range records {
		if !rec.Enabled || strings.TrimSpace(rec.URL) == "" {
			continue
		}
		if _, exists := c.runtimes[rec.ID]; exists {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		rt := &backendRuntime{
			record:            rec,
			cancel:            cancel,
			done:              make(chan struct{}),
			rulesDone:         make(chan struct{}),
			rulesTrigger:      make(chan struct{}, 1),
			rulesForceTrigger: make(chan struct{}, 1),
			lastConns:         make(map[string]connTraffic),
			prevConns:         make(map[string]connTraffic),
			lastRules:         make(map[RuleKey]ruleBaseline),
			ruleProviders:     make(map[string]mihomo.RuleProviderInfo),
			detector:          mihomo.NewFakeIPDetector(nil),
			status: BackendStatus{
				BackendID: rec.ID,
				Name:      rec.Name,
				URL:       rec.URL,
				IsManaged: rec.IsManaged,
				Transport: "disconnected",
			},
		}
		c.runtimes[rec.ID] = rt
		go c.runBackendLoop(ctx, rec.ID, rt)
		go c.runRulesPollLoop(ctx, rec.ID, rt)
	}
	c.mu.Unlock()

	for _, rt := range toStop {
		rt.cancel()
	}
	c.BumpDataVersion()
	return nil
}

func (c *CollectorService) runBackendLoop(ctx context.Context, backendID int64, rt *backendRuntime) {
	defer close(rt.done)

	backoff := 2 * time.Second
	const maxBackoff = 15 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}
		ctrl := mihomo.ControllerSettings{
			URL:    rt.record.URL,
			Secret: rt.record.Secret,
		}
		c.refreshKernelMetadata(ctx, backendID, ctrl)

		var wsConnected bool
		wsErr := c.client.StreamConnections(ctx, ctrl, func(snap mihomo.ConnectionsSnapshot) {
			if !wsConnected {
				wsConnected = true
				triggerRulePoll(rt)
			}
			backoff = 2 * time.Second
			c.processSnapshot(backendID, "ws", snap)
		})
		if ctx.Err() != nil {
			return
		}
		if wsConnected {
			backoff = 2 * time.Second
		}

		// Single HTTP fallback before retrying WS.
		httpCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		snap, err := c.client.Connections(httpCtx, ctrl)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			c.processSnapshot(backendID, "http", snap)
			pollMs := max(c.getMonitorConfig().PollIntervalMs, 500)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(pollMs) * time.Millisecond):
			}
			continue
		}

		errMsg := err.Error()
		if wsErr != nil {
			errMsg = wsErr.Error()
		}
		c.markDisconnected(backendID, errMsg)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (c *CollectorService) refreshKernelMetadata(ctx context.Context, backendID int64, ctrl mihomo.ControllerSettings) {
	subCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	ver, verErr := c.client.Version(subCtx, ctrl)
	kc, kcErr := c.client.Configs(subCtx, ctrl)

	c.mu.Lock()
	defer c.mu.Unlock()
	rt, ok := c.runtimes[backendID]
	if !ok {
		return
	}
	if verErr == nil {
		rt.status.MihomoVersion = strings.TrimSpace(ver.Version)
	}
	if kcErr == nil {
		rt.status.MihomoMode = strings.TrimSpace(kc.Mode)
		rt.status.DNSEnhancedMode = strings.TrimSpace(kc.DNS.EnhancedMode)
		rt.status.FakeIPRange = strings.TrimSpace(kc.DNS.FakeIPRange)
		rt.status.TunEnabled = kc.Tun.Enable
		rt.detector = mihomo.NewFakeIPDetector([]string{kc.DNS.FakeIPRange, kc.DNS.FakeIPRange6})
	}
}

func (c *CollectorService) markDisconnected(backendID int64, errMsg string) {
	now := time.Now()
	nowMs := now.UnixMilli()

	c.mu.Lock()
	defer c.mu.Unlock()
	rt, ok := c.runtimes[backendID]
	if !ok {
		return
	}
	rt.status.Connected = false
	rt.status.Transport = "disconnected"
	rt.status.UploadSpeed = 0
	rt.status.DownloadSpeed = 0
	rt.status.ActiveConnections = 0
	rt.status.ActiveFakeIPConnections = 0
	rt.status.UnresolvedFakeIPConns = 0
	rt.status.LastError = errMsg
	rt.status.LastUpdatedMs = nowMs
	appendSpeedPoint(rt, nowMs, 0, 0)
}

func appendSpeedPoint(rt *backendRuntime, nowMs, downSpeed, upSpeed int64) {
	if nowMs-rt.lastSpeedAtMs < 800 && len(rt.speedHistory) > 0 {
		return
	}
	rt.lastSpeedAtMs = nowMs
	rt.speedHistory = append(rt.speedHistory, SpeedPoint{
		TimestampMs:   nowMs,
		DownloadSpeed: downSpeed,
		UploadSpeed:   upSpeed,
	})
	if len(rt.speedHistory) > 60 {
		rt.speedHistory = rt.speedHistory[len(rt.speedHistory)-60:]
	}
}

func (c *CollectorService) processSnapshot(backendID int64, transport string, snap mihomo.ConnectionsSnapshot) {
	now := time.Now()
	nowMs := now.UnixMilli()
	bucketStart := (nowMs / storage.HourlyBucketMs) * storage.HourlyBucketMs
	bucketEnd := bucketStart + storage.HourlyBucketMs

	c.mu.Lock()
	rt, ok := c.runtimes[backendID]
	if !ok {
		c.mu.Unlock()
		return
	}

	prevUpload := rt.lastUpload
	prevDownload := rt.lastDownload
	prevHasSample := rt.hasSample

	counterReset := rt.hasSample && (snap.UploadTotal < rt.lastUpload || snap.DownloadTotal < rt.lastDownload)
	if counterReset {
		clear(rt.lastConns)
	}

	var upSpeed, downSpeed int64
	if rt.hasSample && !counterReset {
		elapsed := now.Sub(rt.lastSampleAt).Seconds()
		if elapsed >= 0.2 {
			du := snap.UploadTotal - rt.lastUpload
			dd := snap.DownloadTotal - rt.lastDownload
			if du > 0 {
				upSpeed = int64(float64(du) / elapsed)
			}
			if dd > 0 {
				downSpeed = int64(float64(dd) / elapsed)
			}
		} else {
			upSpeed = rt.status.UploadSpeed
			downSpeed = rt.status.DownloadSpeed
		}
	}

	rt.lastUpload = snap.UploadTotal
	rt.lastDownload = snap.DownloadTotal
	rt.lastSampleAt = now
	rt.hasSample = true

	var nextConns map[string]connTraffic
	if rt.prevConns == nil {
		nextConns = make(map[string]connTraffic, len(snap.Connections))
	} else {
		clear(rt.prevConns)
		nextConns = rt.prevConns
	}
	var activeFake, unresolvedFake int
	var hasTrafficDelta bool
	hasNewConn := false

	for _, conn := range snap.Connections {
		nextConns[conn.ID] = connTraffic{upload: conn.Upload, download: conn.Download}
		var du, dd int64
		if prev, seen := rt.lastConns[conn.ID]; seen {
			if conn.Upload >= prev.upload {
				du = conn.Upload - prev.upload
			} else {
				du = conn.Upload
			}
			if conn.Download >= prev.download {
				dd = conn.Download - prev.download
			} else {
				dd = conn.Download
			}
		} else {
			hasNewConn = true
			du = conn.Upload
			dd = conn.Download
		}

		res := rt.detector.ResolveConnection(conn)
		if mihomo.IsFakeIPMode(res.DNSMode) {
			activeFake++
			if res.DNSMode == mihomo.DNSModeFakeIPUnres {
				unresolvedFake++
			}
		}

		if du > 0 || dd > 0 {
			hasTrafficDelta = true
			isDirect := res.IsDirect
			key := BucketKey{
				BackendID:   backendID,
				BucketStart: bucketStart,
				SourceIP:    res.SourceIP,
				Host:        res.Host,
				Process:     res.Process,
				Outbound:    res.Outbound,
				IsDirect:    isDirect,
				RuleGroup:   res.RuleGroup,
				DNSMode:     res.DNSMode,
			}
			cur, exists := c.buffer[key]
			if !exists {
				cur = storage.TrafficBucketEntry{
					BackendID:     backendID,
					BucketStart:   bucketStart,
					BucketEnd:     bucketEnd,
					SourceIP:      res.SourceIP,
					Host:          res.Host,
					DestinationIP: res.DestinationIP,
					Process:       res.Process,
					Outbound:      res.Outbound,
					IsDirect:      isDirect,
					RuleGroup:     res.RuleGroup,
					DNSMode:       res.DNSMode,
				}
			} else if res.DestinationIP != "" {
				cur.DestinationIP = res.DestinationIP
			}
			cur.Upload += du
			cur.Download += dd
			cur.HitCount++
			c.buffer[key] = cur
		}
	}

	if !prevHasSample || hasTrafficDelta || hasNewConn || snap.UploadTotal != prevUpload || snap.DownloadTotal != prevDownload {
		rt.hasActivitySincePoll.Store(true)
	}

	rt.prevConns = rt.lastConns
	rt.lastConns = nextConns
	if len(snap.Connections) == 0 && len(rt.prevConns) > 512 {
		rt.prevConns = nil
	}
	rt.status.Connected = true
	rt.status.Transport = transport
	rt.status.UploadSpeed = upSpeed
	rt.status.DownloadSpeed = downSpeed
	rt.status.UploadTotal = snap.UploadTotal
	rt.status.DownloadTotal = snap.DownloadTotal
	rt.status.Memory = snap.Memory
	rt.status.ActiveConnections = len(snap.Connections)
	rt.status.ActiveFakeIPConnections = activeFake
	rt.status.UnresolvedFakeIPConns = unresolvedFake
	rt.status.LastError = ""
	rt.status.LastUpdatedMs = nowMs
	appendSpeedPoint(rt, nowMs, downSpeed, upSpeed)

	c.mu.Unlock()

	if hasTrafficDelta {
		c.BumpDataVersion()
	}
}

func (c *CollectorService) PreferredController(selectedBackendID *int64) *mihomo.ControllerSettings {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if selectedBackendID != nil && *selectedBackendID > 0 {
		if rt, ok := c.runtimes[*selectedBackendID]; ok && strings.TrimSpace(rt.record.URL) != "" {
			cs := mihomo.ControllerSettings{URL: rt.record.URL, Secret: rt.record.Secret}
			return &cs
		}
	}

	list := make([]*backendRuntime, 0, len(c.runtimes))
	for _, rt := range c.runtimes {
		if strings.TrimSpace(rt.record.URL) != "" {
			list = append(list, rt)
		}
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.record.IsManaged != b.record.IsManaged {
			return a.record.IsManaged
		}
		if a.status.Connected != b.status.Connected {
			return a.status.Connected
		}
		return a.record.ID < b.record.ID
	})
	cs := mihomo.ControllerSettings{URL: list[0].record.URL, Secret: list[0].record.Secret}
	return &cs
}

func (c *CollectorService) AllStatuses() []BackendStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]BackendStatus, 0, len(c.runtimes))
	for _, rt := range c.runtimes {
		out = append(out, rt.status)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsManaged != out[j].IsManaged {
			return out[i].IsManaged
		}
		return out[i].BackendID < out[j].BackendID
	})
	return out
}

func (c *CollectorService) AggregatedStatus(backendID *int64) BackendStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if backendID != nil && *backendID > 0 {
		if rt, ok := c.runtimes[*backendID]; ok {
			return rt.status
		}
		return BackendStatus{BackendID: *backendID, Transport: "disconnected"}
	}

	agg := BackendStatus{Transport: "disconnected"}
	hasWS := false
	hasHTTP := false
	for _, rt := range c.runtimes {
		st := rt.status
		if st.Connected {
			agg.Connected = true
		}
		switch st.Transport {
		case "ws":
			hasWS = true
		case "http":
			hasHTTP = true
		}
		if agg.MihomoVersion == "" && st.MihomoVersion != "" {
			agg.MihomoVersion = st.MihomoVersion
		}
		if agg.MihomoMode == "" && st.MihomoMode != "" {
			agg.MihomoMode = st.MihomoMode
		}
		if st.TunEnabled {
			agg.TunEnabled = true
		}
		if st.RulesSupported {
			agg.RulesSupported = true
		}
		if st.LastRulesSyncMs > agg.LastRulesSyncMs {
			agg.LastRulesSyncMs = st.LastRulesSyncMs
		}
		agg.UploadSpeed += st.UploadSpeed
		agg.DownloadSpeed += st.DownloadSpeed
		agg.UploadTotal += st.UploadTotal
		agg.DownloadTotal += st.DownloadTotal
		agg.Memory += st.Memory
		agg.ActiveConnections += st.ActiveConnections
		agg.ActiveFakeIPConnections += st.ActiveFakeIPConnections
		agg.UnresolvedFakeIPConns += st.UnresolvedFakeIPConns
		if st.LastUpdatedMs > agg.LastUpdatedMs {
			agg.LastUpdatedMs = st.LastUpdatedMs
		}
	}
	if hasWS {
		agg.Transport = "ws"
	} else if hasHTTP {
		agg.Transport = "http"
	}
	return agg
}

func (c *CollectorService) SpeedHistory(backendID *int64) []SpeedPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if backendID != nil && *backendID > 0 {
		rt, ok := c.runtimes[*backendID]
		if !ok {
			return nil
		}
		out := make([]SpeedPoint, len(rt.speedHistory))
		copy(out, rt.speedHistory)
		return out
	}

	bySec := make(map[int64][2]int64)
	for _, rt := range c.runtimes {
		for _, pt := range rt.speedHistory {
			sec := (pt.TimestampMs / 1000) * 1000
			cur := bySec[sec]
			bySec[sec] = [2]int64{cur[0] + pt.DownloadSpeed, cur[1] + pt.UploadSpeed}
		}
	}
	out := make([]SpeedPoint, 0, len(bySec))
	for ts, v := range bySec {
		out = append(out, SpeedPoint{TimestampMs: ts, DownloadSpeed: v[0], UploadSpeed: v[1]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TimestampMs < out[j].TimestampMs })
	if len(out) > 60 {
		out = out[len(out)-60:]
	}
	return out
}

func (c *CollectorService) BufferSnapshot() []storage.TrafficBucketEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]storage.TrafficBucketEntry, 0, len(c.buffer))
	for _, e := range c.buffer {
		out = append(out, e)
	}
	return out
}

func (c *CollectorService) RuleBufferSnapshot() []storage.RuleHitBucketEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]storage.RuleHitBucketEntry, 0, len(c.ruleBuffer))
	for _, e := range c.ruleBuffer {
		out = append(out, e)
	}
	return out
}

func (c *CollectorService) RulesSupported(backendID *int64) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if backendID != nil && *backendID > 0 {
		if rt, ok := c.runtimes[*backendID]; ok {
			return rt.status.RulesSupported
		}
		return false
	}
	for _, rt := range c.runtimes {
		if rt.status.RulesSupported {
			return true
		}
	}
	return false
}

func (c *CollectorService) TriggerRulesRefresh(backendID *int64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if backendID != nil && *backendID > 0 {
		if rt, ok := c.runtimes[*backendID]; ok {
			triggerRulePollForce(rt)
		}
		return
	}
	for _, rt := range c.runtimes {
		triggerRulePollForce(rt)
	}
}

func (c *CollectorService) LastRulesSyncMs(backendID *int64) int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if backendID != nil && *backendID > 0 {
		if rt, ok := c.runtimes[*backendID]; ok {
			return rt.status.LastRulesSyncMs
		}
		return 0
	}
	var latest int64
	for _, rt := range c.runtimes {
		if rt.status.LastRulesSyncMs > latest {
			latest = rt.status.LastRulesSyncMs
		}
	}
	return latest
}

func (c *CollectorService) RuleProviderInfo(backendID *int64, name string) (mihomo.RuleProviderInfo, bool) {
	c.mu.RLock()
	var targets []*backendRuntime
	if backendID != nil && *backendID > 0 {
		if rt, ok := c.runtimes[*backendID]; ok {
			targets = append(targets, rt)
		}
	} else {
		for _, rt := range c.runtimes {
			targets = append(targets, rt)
		}
	}
	c.mu.RUnlock()

	for _, rt := range targets {
		rt.rulesMu.Lock()
		p, ok := rt.ruleProviders[name]
		rt.rulesMu.Unlock()
		if ok {
			return p, true
		}
	}
	return mihomo.RuleProviderInfo{}, false
}

func (c *CollectorService) ClearBuffer(backendID *int64) {
	c.mu.Lock()
	var targets []*backendRuntime
	if backendID == nil || *backendID <= 0 {
		c.buffer = make(map[BucketKey]storage.TrafficBucketEntry)
		c.ruleBuffer = make(map[RuleBucketKey]storage.RuleHitBucketEntry)
		for _, rt := range c.runtimes {
			targets = append(targets, rt)
		}
	} else {
		for k := range c.buffer {
			if k.BackendID == *backendID {
				delete(c.buffer, k)
			}
		}
		for k := range c.ruleBuffer {
			if k.BackendID == *backendID {
				delete(c.ruleBuffer, k)
			}
		}
		if rt, ok := c.runtimes[*backendID]; ok {
			targets = append(targets, rt)
		}
	}
	c.mu.Unlock()

	for _, rt := range targets {
		rt.rulesMu.Lock()
		for k, b := range rt.lastRules {
			b.lastHitAt = 0
			b.lastMissAt = 0
			rt.lastRules[k] = b
		}
		rt.rulesMu.Unlock()
	}
	c.BumpDataVersion()
}

func (c *CollectorService) ClearRemovedRuleBuffer(backendID *int64) {
	c.mu.RLock()
	var targets []*backendRuntime
	if backendID == nil || *backendID <= 0 {
		for _, rt := range c.runtimes {
			targets = append(targets, rt)
		}
	} else if rt, ok := c.runtimes[*backendID]; ok {
		targets = append(targets, rt)
	}
	c.mu.RUnlock()

	activeByBackend := make(map[int64]map[RuleKey]struct{}, len(targets))
	for _, rt := range targets {
		if !rt.hasCompletedInitialPoll.Load() {
			continue
		}
		rt.rulesMu.Lock()
		set := make(map[RuleKey]struct{}, len(rt.lastRules))
		for k := range rt.lastRules {
			set[k] = struct{}{}
		}
		rt.rulesMu.Unlock()
		activeByBackend[rt.record.ID] = set
	}

	if len(activeByBackend) == 0 {
		return
	}

	removed := false
	c.mu.Lock()
	for bk := range c.ruleBuffer {
		activeSet, synced := activeByBackend[bk.BackendID]
		if !synced {
			continue
		}
		rk := RuleKey{RuleType: bk.RuleType, Payload: bk.Payload, Proxy: bk.Proxy}
		if _, ok := activeSet[rk]; !ok {
			delete(c.ruleBuffer, bk)
			removed = true
		}
	}
	c.mu.Unlock()

	if removed {
		c.BumpDataVersion()
	}
}

func (c *CollectorService) ClearBufferRange(backendID *int64, startMs, endMs *int64) {
	c.mu.Lock()
	for k, e := range c.buffer {
		if backendID != nil && *backendID > 0 && k.BackendID != *backendID {
			continue
		}
		if startMs != nil && e.BucketEnd < *startMs {
			continue
		}
		if endMs != nil && e.BucketStart > *endMs {
			continue
		}
		delete(c.buffer, k)
	}
	for k, e := range c.ruleBuffer {
		if backendID != nil && *backendID > 0 && k.BackendID != *backendID {
			continue
		}
		if startMs != nil && e.BucketEnd < *startMs {
			continue
		}
		if endMs != nil && e.BucketStart > *endMs {
			continue
		}
		delete(c.ruleBuffer, k)
	}
	c.mu.Unlock()
	c.BumpDataVersion()
}

func (c *CollectorService) FlushCompletedBuckets() error {
	nowMs := time.Now().UnixMilli()
	cutoff := (nowMs / storage.HourlyBucketMs) * storage.HourlyBucketMs
	if err := c.flushMatching(func(e storage.TrafficBucketEntry) bool {
		return e.BucketEnd <= cutoff
	}); err != nil {
		return err
	}
	return c.flushRuleMatching(func(e storage.RuleHitBucketEntry) bool {
		return e.BucketEnd <= cutoff
	})
}

func (c *CollectorService) FlushAllBuckets() error {
	if err := c.flushMatching(func(storage.TrafficBucketEntry) bool { return true }); err != nil {
		return err
	}
	return c.flushRuleMatching(func(storage.RuleHitBucketEntry) bool { return true })
}

func (c *CollectorService) flushMatching(pred func(storage.TrafficBucketEntry) bool) error {
	c.flushMu.Lock()
	defer c.flushMu.Unlock()

	type snapItem struct {
		key   BucketKey
		entry storage.TrafficBucketEntry
	}

	c.mu.Lock()
	var items []snapItem
	for k, e := range c.buffer {
		if pred(e) {
			items = append(items, snapItem{key: k, entry: e})
			delete(c.buffer, k)
		}
	}
	c.mu.Unlock()

	if len(items) == 0 {
		return nil
	}

	entries := make([]storage.TrafficBucketEntry, len(items))
	for i, it := range items {
		entries[i] = it.entry
	}
	if err := c.store.FlushBuckets(entries); err != nil {
		// Restore drained deltas without losing new traffic recorded during the failed write.
		c.mu.Lock()
		for _, it := range items {
			if cur, ok := c.buffer[it.key]; ok {
				cur.Upload += it.entry.Upload
				cur.Download += it.entry.Download
				cur.HitCount += it.entry.HitCount
				if cur.DestinationIP == "" {
					cur.DestinationIP = it.entry.DestinationIP
				}
				c.buffer[it.key] = cur
			} else {
				c.buffer[it.key] = it.entry
			}
		}
		c.mu.Unlock()
		return err
	}
	return nil
}

func (c *CollectorService) startMaintenanceLoop() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.maintCancel = cancel
	c.maintDone = done

	go func() {
		defer close(done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		lastFlush := time.Now()
		lastBackfill := time.Now().Add(-600 * time.Second)
		lastCleanup := time.Now()
		lastCheckpoint := time.Now()

		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				flushInterval := time.Duration(max(c.getMonitorConfig().FlushIntervalMs, 10_000)) * time.Millisecond
				if now.Sub(lastFlush) >= flushInterval {
					// Upsert current hourly deltas on FlushIntervalMs so crash loss stays bounded without splitting hourly rows.
					_ = c.FlushAllBuckets()
					lastFlush = now
				} else {
					_ = c.FlushCompletedBuckets()
				}
				nowMs := now.UnixMilli()
				if now.Sub(lastBackfill) >= 600*time.Second {
					_ = c.store.BackfillDailySummary(nowMs)
					lastBackfill = now
				}
				if now.Sub(lastCleanup) >= 3600*time.Second {
					days := c.getMonitorConfig().RetentionDays
					_, _ = c.store.CleanupExpiredDetails(nowMs, days)
					lastCleanup = now
				}
				if now.Sub(lastCheckpoint) >= 300*time.Second {
					c.store.WalCheckpointPassive()
					lastCheckpoint = now
				}
			}
		}
	}()
}

func (c *CollectorService) ShutdownAndFlush() {
	c.shutdownOnce.Do(func() {
		if c.maintCancel != nil {
			c.maintCancel()
			<-c.maintDone
		}

		c.mu.Lock()
		rts := make([]*backendRuntime, 0, len(c.runtimes))
		for _, rt := range c.runtimes {
			rts = append(rts, rt)
		}
		c.mu.Unlock()

		for _, rt := range rts {
			rt.cancel()
		}
		for _, rt := range rts {
			<-rt.done
			<-rt.rulesDone
		}

		_ = c.FlushAllBuckets()
		_ = c.store.BackfillDailySummary(time.Now().UnixMilli())
		c.store.WalCheckpointPassive()
	})
}
