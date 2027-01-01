package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/appstate"
	"github.com/tom2almighty/mipulse/internal/collector"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/coremanager"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/rulematch"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/updater"
)

const (
	PageTrends   = "trends"
	PageExplorer = "explorer"
	PageFlow     = "flow"
	PageRules    = "rules"
	PageCore     = "core"
	PageBackends = "backends"
	PageSettings = "settings"
)

type TimeRange string

const (
	Range24H    TimeRange = "24h"
	Range7D     TimeRange = "7d"
	Range30D    TimeRange = "30d"
	RangeAll    TimeRange = "all"
	RangeCustom TimeRange = "custom"
)

type AppUI struct {
	App *appstate.AppState

	// PreviewMode disables side effects against live local core/system proxy
	// and allows overriding rule evaluation for offline UI previews.
	PreviewMode          bool
	RuleTestEvalOverride func(req rulematch.EvalRequest) rulematch.EvalResult
	PreviewSyncSnapshots func(u *AppUI)

	winMu sync.Mutex
	win   *mygo.Window

	// Reactive version ticks
	FastRev          *ui.Signal[uint64] // 1s live status / speed / notifications
	DataRev          *ui.Signal[uint64] // async SQLite query & backend cache updates
	UIRev            *ui.Signal[uint64] // filter, tab, locale, config changes
	ThemeRev         *ui.Signal[uint64] // appearance-only changes (theme, skin, accent, density, radius, font)
	BackendMetaRev   *ui.Signal[uint64] // low-frequency backend list / connection state changes
	UpdateRev        *ui.Signal[uint64] // low-frequency updater state changes
	LiveCustomAccent *ui.Signal[string]
	PalMemo          *ui.Memo[theme.Palette]
	accentSaveMu     sync.Mutex
	accentSaveTimer  *time.Timer

	ActivePage           string
	ActivePageSig        *ui.Signal[string]
	SidebarCollapsed     bool
	SidebarCollapsedSig  *ui.Signal[bool]
	SettingsSubTab       int // 0: General, 1: Appearance, 2: Storage, 3: About
	SettingsSubTabSig    *ui.Signal[int]
	ExplorerSplitW       *ui.Signal[float32]
	RulesSplitW          *ui.Signal[float32]
	ExplorerSearchEl     ui.Element
	RulesSearchEl        ui.Element
	MainScroll           *ui.ScrollState
	DrillScroll          *ui.ScrollState
	RulesInspectorScroll *ui.ScrollState

	// Shared Monitor Filters
	Range              TimeRange
	RangeSig           *ui.Signal[int]
	CustomStartStr     *ui.Signal[string]
	CustomEndStr       *ui.Signal[string]
	CustomStartDate    *ui.Signal[time.Time]
	CustomEndDate      *ui.Signal[time.Time]
	CustomDateStep     int // 0: start, 1: end
	CustomRangeOpen    *ui.Signal[bool]
	DNSFilter          string // "", "fake-ip", "fake-ip-unresolved", "normal"
	SelectedBackendID  *int64
	BackendPopoverOpen *ui.Signal[bool]

	// Trends state
	TrendChartType    int // 0: Bar, 1: Curve
	TrendChartTypeSig *ui.Signal[int]
	TrendMetric       int // 0: Total, 1: Down, 2: Up
	TrendMetricSig    *ui.Signal[int]
	BreakdownTab      int // 0: Outbounds, 1: Processes, 2: Hosts
	BreakdownTabSig   *ui.Signal[int]
	TrendHoverIdx     *ui.Signal[int]

	// Explorer & Flow state
	AnalyticsDimIdx   int // 0: Process, 1: Host, 2: Outbound, 3: Rule, 4: Device, 5: DNS
	AnalyticsDimSig   *ui.Signal[int]
	SearchQuery       *ui.Signal[string]
	SortBy            storage.SortBy
	RankingMetric     int // 0: Total, 1: Down, 2: Up
	RankingMetricSig  *ui.Signal[int]
	ScaleBalanced     bool
	ScaleBalancedSig  *ui.Signal[int]
	SelectedEntity    string
	SelectedEntitySig *ui.Signal[string]
	DrillDim          storage.Dimension
	EntityHoverIdx    *ui.Signal[int]
	FlowKindIdx       int // 0: Proc->Out, 1: Rule->Out, 2: Host->Out, 3: Proc->Host
	FlowKindSig       *ui.Signal[int]
	SankeyHoverSide   *ui.Signal[int] // -1 none, 0 src, 1 dst
	SankeyHoverIdx    *ui.Signal[int]

	// Rules analytics state
	RulesSubTabSig       *ui.Signal[int] // 0: Rules analytics, 1: MATCH fallback inbox
	RuleFilterIdx        int             // 0: All, 1: Hit, 2: ZeroHit, 3: Disabled
	RuleFilterSig        *ui.Signal[int]
	RuleProxyFilter      string
	RuleSortBy           storage.RuleSortBy
	RuleSearchQuery      *ui.Signal[string]
	SelectedRuleKey      string
	SelectedRuleKeySig   *ui.Signal[string]
	RuleDetailSubTab     int // 0: Hosts, 1: Processes
	RuleTrendHoverIdx    *ui.Signal[int]
	RuleSyncing          atomic.Bool
	RuleTestModalOpen    *ui.Signal[bool]
	RuleTestTarget       *ui.Signal[string]
	RuleTestPort         *ui.Signal[string]
	RuleTestProcess      *ui.Signal[string]
	RuleTestNetworkIdx   int // 0: TCP, 1: UDP
	RuleTestNetworkSig   *ui.Signal[int]
	RuleTestRunning      atomic.Bool
	RuleTestHasResult    bool
	RuleTestResult       rulematch.EvalResult
	RuleTestResultScroll *ui.ScrollState

	// MATCH fallback audit inbox state
	MatchViewModeSig   *ui.Signal[int] // 0: targets (host/IP), 1: processes (aggregated)
	MatchHostTypeSig   *ui.Signal[int] // 0: all targets, 1: domains only, 2: IPs only
	MatchProcessFilter string
	MatchPage          int
	MatchPageSize      int
	MatchStatusSig     *ui.Signal[int] // 0: pending, 1: resolved, 2: ignored, 3: all
	MatchSortSig       *ui.Signal[int] // 0: hits, 1: traffic, 2: recent
	MatchGroupDomain   *ui.Signal[bool]
	MatchSearchQuery   *ui.Signal[string]
	MatchSearchEl      ui.Element
	MatchExportProxy   *ui.Signal[string]
	MatchSelected      map[string]bool
	MatchAuditSnap     storage.MatchAuditSnapshot
	MatchPendingCount  int

	// Core & Backends form states
	CoreSettingsOpen    *ui.Signal[bool]
	CoreSettingsInited  bool
	CorePathInput       *ui.Signal[string]
	SysProxyDrawerOpen  *ui.Signal[bool]
	SysProxyUseCustom   int // 0: Default, 1: Custom
	SysProxyHost        *ui.Signal[string]
	SysProxyPort        *ui.Signal[string]
	SysProxyBypass      *ui.Signal[string]
	ProxyEnvPopoverOpen *ui.Signal[bool]
	AddProfileOpen      *ui.Signal[bool]
	AddProfileKind      int // 0: Local, 1: URL
	AddProfileName      *ui.Signal[string]
	AddProfileSource    *ui.Signal[string]
	AddBackendOpen      *ui.Signal[bool]
	AddBackendName      *ui.Signal[string]
	AddBackendURL       *ui.Signal[string]
	AddBackendSecret    *ui.Signal[string]

	// Settings form states
	AutostartDelay       *ui.Signal[float64]
	AutostartDelaySynced bool
	FontOptions          []string
	FontsLoaded          bool
	CleanupScopeIdx      int
	CleanupStartStr      *ui.Signal[string]
	CleanupEndStr        *ui.Signal[string]
	CleanupStartDate     *ui.Signal[time.Time]
	CleanupEndDate       *ui.Signal[time.Time]
	ConfirmModalOpen     *ui.Signal[bool]
	ConfirmKind          string // "all", "older", "range"
	ConfirmDays          int

	// Shared boolean switch signals synced with snapshots/config
	SysProxySwitch         *ui.Signal[bool]
	TunSwitch              *ui.Signal[bool]
	AutoStartCoreSwitch    *ui.Signal[bool]
	ShowDirectSwitch       *ui.Signal[bool]
	DomainGroupingSwitch   *ui.Signal[bool]
	CloseToTraySwitch      *ui.Signal[bool]
	AutostartToTraySwitch  *ui.Signal[bool]
	AutoCheckUpdatesSwitch *ui.Signal[bool]

	// Cached snapshots updated off-UI-thread
	CoreSnap        coremanager.CoreSnapshot
	AggStatus       collector.BackendStatus
	SpeedHistory    []collector.SpeedPoint
	BackendStatuses []collector.BackendStatus
	backendsMu      sync.RWMutex
	backendsCacheV  []storage.BackendRecord
	TrendSnap       storage.OverviewTrendSnapshot
	AnalyticsSnap   storage.OverviewAnalyticsSnapshot
	RuleSnap        storage.RuleAnalyticsSnapshot
	StorageStats    storage.StorageStats
	UpdateState     updater.State

	// Query throttling / deduplication
	querySeq        atomic.Uint64
	lastDataVer     uint64
	lastQueryKey    string
	lastQueryAt     time.Time
	statsSeq        atomic.Uint64
	backendsSeq     atomic.Uint64
	matchSeq        atomic.Uint64
	lastStatsAt     time.Time
	lastMyGoLocale  string
	hasSyncMeta     bool
	lastBackendMeta []backendMetaSnap
	lastUpdateSig   updateStateSnap
}

type backendMetaSnap struct {
	ID        int64
	Name      string
	Connected bool
}

type updateStateSnap struct {
	Phase         updater.Phase
	Downloaded    int64
	Total         int64
	ErrorMessage  string
	Tag           string
	Version       string
	CanSelfUpdate bool
}

func NewAppUI(app *appstate.AppState) *AppUI {
	cfg := app.Core.Config()
	now := time.Now()
	portStr := "0"
	if cfg.SystemProxy.Port > 0 {
		portStr = strconv.FormatUint(uint64(cfg.SystemProxy.Port), 10)
	}
	u := &AppUI{
		App:                    app,
		FastRev:                ui.NewSignal(uint64(0)),
		DataRev:                ui.NewSignal(uint64(0)),
		UIRev:                  ui.NewSignal(uint64(0)),
		ThemeRev:               ui.NewSignal(uint64(0)),
		BackendMetaRev:         ui.NewSignal(uint64(0)),
		UpdateRev:              ui.NewSignal(uint64(0)),
		LiveCustomAccent:       ui.NewSignal(""),
		ActivePage:             PageTrends,
		ActivePageSig:          ui.NewSignal(PageTrends),
		SidebarCollapsed:       cfg.Ui.SidebarCollapsed,
		SidebarCollapsedSig:    ui.NewSignal(cfg.Ui.SidebarCollapsed),
		SettingsSubTabSig:      ui.NewSignal(0),
		ExplorerSplitW:         ui.NewSignal(float32(360)),
		RulesSplitW:            ui.NewSignal(float32(360)),
		MainScroll:             ui.NewScrollState(),
		DrillScroll:            ui.NewScrollState(),
		RulesInspectorScroll:   ui.NewScrollState(),
		RuleTestResultScroll:   ui.NewScrollState(),
		Range:                  Range24H,
		RangeSig:               ui.NewSignal(0),
		CustomStartStr:         ui.NewSignal(""),
		CustomEndStr:           ui.NewSignal(""),
		CustomStartDate:        ui.NewSignal(now.AddDate(0, 0, -7)),
		CustomEndDate:          ui.NewSignal(now),
		CustomRangeOpen:        ui.NewSignal(false),
		BackendPopoverOpen:     ui.NewSignal(false),
		TrendChartTypeSig:      ui.NewSignal(0),
		TrendMetricSig:         ui.NewSignal(0),
		BreakdownTabSig:        ui.NewSignal(0),
		TrendHoverIdx:          ui.NewSignal(-1),
		AnalyticsDimSig:        ui.NewSignal(0),
		SearchQuery:            ui.NewSignal(""),
		SortBy:                 storage.SortTotal,
		RankingMetricSig:       ui.NewSignal(0),
		ScaleBalancedSig:       ui.NewSignal(0),
		SelectedEntitySig:      ui.NewSignal(""),
		DrillDim:               storage.DimHost,
		EntityHoverIdx:         ui.NewSignal(-1),
		FlowKindSig:            ui.NewSignal(0),
		SankeyHoverSide:        ui.NewSignal(-1),
		SankeyHoverIdx:         ui.NewSignal(-1),
		RulesSubTabSig:         ui.NewSignal(0),
		RuleFilterSig:          ui.NewSignal(0),
		RuleSortBy:             storage.RuleSortIndex,
		RuleSearchQuery:        ui.NewSignal(""),
		SelectedRuleKeySig:     ui.NewSignal(""),
		RuleTrendHoverIdx:      ui.NewSignal(-1),
		RuleTestModalOpen:      ui.NewSignal(false),
		RuleTestTarget:         ui.NewSignal(""),
		RuleTestPort:           ui.NewSignal(""),
		RuleTestProcess:        ui.NewSignal(""),
		RuleTestNetworkSig:     ui.NewSignal(0),
		MatchViewModeSig:       ui.NewSignal(0),
		MatchHostTypeSig:       ui.NewSignal(0),
		MatchPageSize:          20,
		MatchStatusSig:         ui.NewSignal(0),
		MatchSortSig:           ui.NewSignal(0),
		MatchGroupDomain:       ui.NewSignal(true),
		MatchSearchQuery:       ui.NewSignal(""),
		MatchExportProxy:       ui.NewSignal("PROXY"),
		MatchSelected:          make(map[string]bool),
		CoreSettingsOpen:       ui.NewSignal(cfg.Core.Path == ""),
		CorePathInput:          ui.NewSignal(cfg.Core.Path),
		SysProxyDrawerOpen:     ui.NewSignal(false),
		SysProxyHost:           ui.NewSignal(cfg.SystemProxy.Host),
		SysProxyPort:           ui.NewSignal(portStr),
		SysProxyBypass:         ui.NewSignal(cfg.SystemProxy.Bypass),
		ProxyEnvPopoverOpen:    ui.NewSignal(false),
		AddProfileOpen:         ui.NewSignal(false),
		AddProfileName:         ui.NewSignal(""),
		AddProfileSource:       ui.NewSignal(""),
		AddBackendOpen:         ui.NewSignal(false),
		AddBackendName:         ui.NewSignal(""),
		AddBackendURL:          ui.NewSignal(""),
		AddBackendSecret:       ui.NewSignal(""),
		AutostartDelay:         ui.NewSignal(float64(15)),
		CleanupStartStr:        ui.NewSignal(""),
		CleanupEndStr:          ui.NewSignal(""),
		CleanupStartDate:       ui.NewSignal(now.AddDate(0, 0, -30)),
		CleanupEndDate:         ui.NewSignal(now),
		ConfirmModalOpen:       ui.NewSignal(false),
		SysProxySwitch:         ui.NewSignal(false),
		TunSwitch:              ui.NewSignal(false),
		AutoStartCoreSwitch:    ui.NewSignal(cfg.Core.AutoStartCore),
		ShowDirectSwitch:       ui.NewSignal(!cfg.Monitor.FilterDirectTraffic),
		DomainGroupingSwitch:   ui.NewSignal(cfg.Monitor.DomainGroupingEnabled),
		CloseToTraySwitch:      ui.NewSignal(cfg.Ui.CloseToTray),
		AutostartToTraySwitch:  ui.NewSignal(cfg.Ui.AutostartToTray),
		AutoCheckUpdatesSwitch: ui.NewSignal(cfg.Ui.AutoCheckUpdates),
	}
	if cfg.SystemProxy.UseCustom {
		u.SysProxyUseCustom = 1
	}
	u.SyncFastSnapshots()
	return u
}

func (u *AppUI) SetWindow(w *mygo.Window) {
	u.winMu.Lock()
	u.win = w
	u.winMu.Unlock()
}

func (u *AppUI) Window() *mygo.Window {
	u.winMu.Lock()
	defer u.winMu.Unlock()
	return u.win
}

func (u *AppUI) bumpFast() {
	u.FastRev.Set(u.FastRev.Peek() + 1)
}

func (u *AppUI) bumpData() {
	u.DataRev.Set(u.DataRev.Peek() + 1)
}

func (u *AppUI) bumpUI() {
	u.SyncConfigSwitches()
	u.UIRev.Set(u.UIRev.Peek() + 1)
}

func (u *AppUI) setSelectedEntity(label string) {
	u.SelectedEntity = label
	u.SelectedEntitySig.Set(label)
}

func (u *AppUI) setSelectedRuleKey(key string) {
	u.SelectedRuleKey = key
	u.SelectedRuleKeySig.Set(key)
}

func (u *AppUI) pal() theme.Palette {
	if u.PalMemo != nil {
		return u.PalMemo.Get()
	}
	return theme.Resolve(u.App.Core.Config().Ui)
}

func (u *AppUI) cancelPendingAccentSave() {
	u.accentSaveMu.Lock()
	if u.accentSaveTimer != nil {
		u.accentSaveTimer.Stop()
		u.accentSaveTimer = nil
	}
	u.accentSaveMu.Unlock()
}

func (u *AppUI) scheduleCustomAccentSave(hex string) {
	u.accentSaveMu.Lock()
	if u.accentSaveTimer != nil {
		u.accentSaveTimer.Stop()
	}
	u.accentSaveTimer = time.AfterFunc(150*time.Millisecond, func() {
		next := u.App.Core.Config()
		next.Ui.Accent = config.AccentCustom
		next.Ui.CustomAccent = hex
		_ = u.App.Core.SaveConfig(next)
	})
	u.accentSaveMu.Unlock()
}

func (u *AppUI) copyWithToast(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	ui.Current().WriteClipboard(text)
	u.App.NotifyOK(u.T("common.copied") + ": " + text)
	u.bumpFast()
}

func (u *AppUI) openRuleTesterWith(target, process string) {
	if target != "" {
		u.RuleTestTarget.Set(target)
	}
	if process != "" {
		u.RuleTestProcess.Set(process)
	}
	u.RuleTestModalOpen.Set(true)
	if strings.TrimSpace(u.RuleTestTarget.Peek()) != "" {
		u.runRuleMatchTest()
	}
}

func (u *AppUI) bumpTheme() {
	u.ThemeRev.Set(u.ThemeRev.Peek() + 1)
	u.bumpUI()
}

// Invalidate schedules a snapshot sync and reactive refresh on the UI thread.
func (u *AppUI) Invalidate() {
	if w := u.Window(); w != nil && !w.IsDestroyed() {
		w.Update(func() {
			u.SyncFastSnapshots()
			u.bumpFast()
		})
	}
}

// SyncConfigSwitches aligns boolean switch signals with the latest config & core snapshot.
func (u *AppUI) SyncConfigSwitches() {
	cfg := u.App.Core.Config()
	u.SysProxySwitch.Set(u.CoreSnap.ProxyEnabled)
	tunOn := u.CoreSnap.TunEnabled != nil && *u.CoreSnap.TunEnabled
	u.TunSwitch.Set(tunOn)
	u.AutoStartCoreSwitch.Set(cfg.Core.AutoStartCore)
	u.ShowDirectSwitch.Set(!cfg.Monitor.FilterDirectTraffic)
	u.DomainGroupingSwitch.Set(cfg.Monitor.DomainGroupingEnabled)
	u.CloseToTraySwitch.Set(cfg.Ui.CloseToTray)
	u.AutostartToTraySwitch.Set(cfg.Ui.AutostartToTray)
	u.AutoCheckUpdatesSwitch.Set(cfg.Ui.AutoCheckUpdates)
}

func (u *AppUI) Locale() string {
	return i18n.ResolveLocale(string(u.App.Core.Config().Ui.Language))
}

func (u *AppUI) T(key string, kv ...string) string {
	return i18n.T(u.Locale(), key, kv...)
}

func (u *AppUI) isMonitorPage() bool {
	return u.ActivePage == PageTrends || u.ActivePage == PageExplorer || u.ActivePage == PageFlow || u.ActivePage == PageRules || u.ActivePage == ""
}

func (u *AppUI) navigateTo(page string) {
	if page == "" {
		page = PageTrends
	}
	u.ActivePage = page
	u.ActivePageSig.Set(page)
	u.bumpUI()
	switch page {
	case PageCore, PageBackends:
		u.RefreshBackendsAsync()
	case PageSettings:
		if time.Since(u.lastStatsAt) > 10*time.Second {
			u.RefreshStorageStatsAsync()
		}
	}
}

func (u *AppUI) syncDerivedRevs() {
	meta := make([]backendMetaSnap, len(u.BackendStatuses))
	for i, st := range u.BackendStatuses {
		meta[i] = backendMetaSnap{
			ID:        st.BackendID,
			Name:      st.Name,
			Connected: st.Connected,
		}
	}
	updSig := updateStateSnap{
		Phase:        u.UpdateState.Phase,
		Downloaded:   u.UpdateState.Downloaded,
		Total:        u.UpdateState.Total,
		ErrorMessage: u.UpdateState.ErrorMessage,
	}
	if u.UpdateState.Release != nil {
		updSig.Tag = u.UpdateState.Release.Tag
		updSig.Version = u.UpdateState.Release.Version
		updSig.CanSelfUpdate = u.UpdateState.Release.CanSelfUpdate
	}

	if !u.hasSyncMeta {
		u.hasSyncMeta = true
		u.lastBackendMeta = meta
		u.lastUpdateSig = updSig
		return
	}

	if !slices.Equal(u.lastBackendMeta, meta) {
		u.lastBackendMeta = meta
		u.BackendMetaRev.Set(u.BackendMetaRev.Peek() + 1)
	}
	if u.lastUpdateSig != updSig {
		u.lastUpdateSig = updSig
		u.UpdateRev.Set(u.UpdateRev.Peek() + 1)
	}
}

func (u *AppUI) SyncFastSnapshots() {
	if u.PreviewSyncSnapshots != nil {
		u.PreviewSyncSnapshots(u)
		u.SyncConfigSwitches()
		u.syncDerivedRevs()
		return
	}
	u.CoreSnap = u.App.Core.Snapshot()
	u.AggStatus = u.App.Collector.AggregatedStatus(u.SelectedBackendID)
	u.SpeedHistory = u.App.Collector.SpeedHistory(u.SelectedBackendID)
	u.BackendStatuses = u.App.Collector.AllStatuses()
	u.UpdateState = u.App.Updater.State()
	if !u.AutostartDelaySynced && u.CoreSnap.Autostart.DelaySeconds > 0 {
		u.AutostartDelay.Set(float64(u.CoreSnap.Autostart.DelaySeconds))
		u.AutostartDelaySynced = true
	}
	u.SyncConfigSwitches()
	u.syncDerivedRevs()
}

func (u *AppUI) setBackendsCache(list []storage.BackendRecord) {
	u.backendsMu.Lock()
	u.backendsCacheV = list
	u.backendsMu.Unlock()
}

func (u *AppUI) backendsCache() []storage.BackendRecord {
	u.backendsMu.RLock()
	list := u.backendsCacheV
	u.backendsMu.RUnlock()
	return list
}

func (u *AppUI) RefreshBackendsAsync() {
	seq := u.backendsSeq.Add(1)
	go func() {
		list, err := u.App.Store.ListBackends()
		if err != nil || seq != u.backendsSeq.Load() {
			return
		}
		u.setBackendsCache(list)
		if w := u.Window(); w != nil && !w.IsDestroyed() {
			w.Update(func() {
				u.bumpData()
			})
		}
	}()
}

func (u *AppUI) RefreshStorageStatsAsync() {
	seq := u.statsSeq.Add(1)
	go func() {
		stats, err := u.App.Store.StorageStats()
		if err != nil {
			return
		}
		if seq != u.statsSeq.Load() {
			return
		}
		if w := u.Window(); w != nil && !w.IsDestroyed() {
			w.Update(func() {
				u.StorageStats = stats
				u.lastStatsAt = time.Now()
				u.bumpData()
			})
		}
	}()
}

func (u *AppUI) resolveQueryWindow() (startMs, endMs int64, bucketMs int64, useSummary bool) {
	nowMs := time.Now().UnixMilli()
	switch u.Range {
	case Range7D:
		return nowMs - 7*storage.DailyBucketMs, nowMs, storage.DailyBucketMs, true
	case Range30D:
		return nowMs - 30*storage.DailyBucketMs, nowMs, storage.DailyBucketMs, true
	case RangeAll:
		return 0, nowMs, storage.DailyBucketMs, true
	case RangeCustom:
		sPtr, ePtr, err := storage.ParseDateRangeMs(u.CustomStartStr.Peek(), u.CustomEndStr.Peek())
		if err == nil && (sPtr != nil || ePtr != nil) {
			s := int64(0)
			e := nowMs
			if sPtr != nil {
				s = *sPtr
			}
			if ePtr != nil {
				e = *ePtr
			}
			span := e - s
			if span <= 2*storage.DailyBucketMs {
				return s, e, storage.HourlyBucketMs, false
			}
			return s, e, storage.DailyBucketMs, true
		}
		fallthrough
	default: // Range24H (1D)
		return nowMs - storage.DailyBucketMs, nowMs, storage.HourlyBucketMs, false
	}
}

func (u *AppUI) analyticsDimension() storage.Dimension {
	dims := []storage.Dimension{
		storage.DimProcess,
		storage.DimHost,
		storage.DimOutbound,
		storage.DimRule,
		storage.DimSourceIP,
		storage.DimDNSMode,
	}
	if u.AnalyticsDimIdx >= 0 && u.AnalyticsDimIdx < len(dims) {
		return dims[u.AnalyticsDimIdx]
	}
	return storage.DimProcess
}

func (u *AppUI) breakdownDimension() storage.Dimension {
	switch u.BreakdownTab {
	case 1:
		return storage.DimProcess
	case 2:
		return storage.DimHost
	default:
		return storage.DimOutbound
	}
}

func (u *AppUI) flowKind() storage.FlowKind {
	switch u.FlowKindIdx {
	case 1:
		return storage.FlowRuleToOutbound
	case 2:
		return storage.FlowHostToOutbound
	case 3:
		return storage.FlowProcessToHost
	default:
		return storage.FlowProcessToOutbound
	}
}

func (u *AppUI) ruleFilter() storage.RuleFilter {
	switch u.RuleFilterIdx {
	case 1:
		return storage.RuleFilterHit
	case 2:
		return storage.RuleFilterZeroHit
	case 3:
		return storage.RuleFilterDisabled
	default:
		return storage.RuleFilterAll
	}
}

func (u *AppUI) TriggerOverviewQuery(force bool, isCompact bool) {
	if !u.isMonitorPage() {
		return
	}
	page := u.ActivePage
	if page == "" {
		page = PageTrends
	}
	cfg := u.App.Core.Config()
	bidVal := int64(0)
	if u.SelectedBackendID != nil {
		bidVal = *u.SelectedBackendID
	}
	rulesSubTab := 0
	if page == PageRules {
		rulesSubTab = u.RulesSubTabSig.Peek()
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%s|%d|%v|%v|%d|%d|%d|%s|%s|%s|%d|%d|%s|%s|%s|%v",
		page, u.Range, u.CustomStartStr.Peek(), u.CustomEndStr.Peek(), u.DNSFilter,
		bidVal, cfg.Monitor.FilterDirectTraffic, cfg.Monitor.DomainGroupingEnabled,
		u.BreakdownTab, u.AnalyticsDimIdx, u.FlowKindIdx,
		u.SortBy, u.SelectedEntity, u.DrillDim,
		rulesSubTab, u.RuleFilterIdx, u.RuleProxyFilter, u.RuleSortBy, u.SelectedRuleKey, isCompact,
	)

	ver := u.App.Collector.DataVersion()
	now := time.Now()
	keyChanged := key != u.lastQueryKey
	verChanged := ver != u.lastDataVer
	rollingWindow := u.Range == Range24H

	if !force && !keyChanged {
		if verChanged && now.Sub(u.lastQueryAt) < 2*time.Second {
			return
		}
		if !verChanged && (!rollingWindow || now.Sub(u.lastQueryAt) < 15*time.Second) {
			return
		}
	}

	u.lastQueryKey = key
	u.lastDataVer = ver
	u.lastQueryAt = now

	seq := u.querySeq.Add(1)
	startMs, endMs, bucketMs, useSummary := u.resolveQueryWindow()

	if page == PageRules {
		ruleOpts := storage.RuleQueryOpts{
			BackendID:     u.SelectedBackendID,
			StartMs:       startMs,
			EndMs:         endMs,
			UseSummary:    useSummary,
			ExcludeDirect: cfg.Monitor.FilterDirectTraffic,
			ProxyFilter:   u.RuleProxyFilter,
			TrafficBuffer: u.App.Collector.BufferSnapshot(),
			Buffer:        u.App.Collector.RuleBufferSnapshot(),
		}
		if rulesSubTab == 1 {
			matchOpts := u.buildMatchAuditQuery(ruleOpts.TrafficBuffer)
			go func() {
				mSnap, err := u.App.Store.QueryMatchAudit(matchOpts)
				if err != nil || seq != u.querySeq.Load() {
					return
				}
				if w := u.Window(); w != nil && !w.IsDestroyed() {
					w.Update(func() {
						u.MatchAuditSnap = mSnap
						u.MatchPendingCount = mSnap.PendingCount
						u.bumpData()
					})
				}
			}()
			return
		}
		rFilter := u.ruleFilter()
		rSort := u.RuleSortBy
		rSel := u.SelectedRuleKey
		rSupport := u.PreviewMode || u.App.Collector.RulesSupported(u.SelectedBackendID)
		groupDom := u.MatchGroupDomain.Peek()

		go func() {
			snap, err := u.App.Store.QueryRuleAnalyticsSnapshot(ruleOpts, bucketMs, rFilter, rSort, rSel, rSupport)
			if err != nil || seq != u.querySeq.Load() {
				return
			}
			pendingCnt, pErr := u.App.Store.QueryMatchPendingCount(ruleOpts.BackendID, groupDom, ruleOpts.TrafficBuffer)
			if seq != u.querySeq.Load() {
				return
			}
			if w := u.Window(); w != nil && !w.IsDestroyed() {
				w.Update(func() {
					u.RuleSnap = snap
					if pErr == nil {
						u.MatchPendingCount = pendingCnt
					}
					u.setSelectedRuleKey(snap.SelectedKey)
					u.bumpData()
				})
			}
		}()
		return
	}

	opts := storage.QueryOpts{
		BackendID:      u.SelectedBackendID,
		StartMs:        startMs,
		EndMs:          endMs,
		UseSummary:     useSummary,
		ExcludeDirect:  cfg.Monitor.FilterDirectTraffic,
		DNSFilter:      u.DNSFilter,
		DomainGrouping: cfg.Monitor.DomainGroupingEnabled,
		Buffer:         u.App.Collector.BufferSnapshot(),
	}
	bDim := u.breakdownDimension()
	aDim := u.analyticsDimension()
	sortBy := u.SortBy
	sel := u.SelectedEntity
	drill := u.DrillDim
	incFlow := page == PageFlow
	fk := u.flowKind()

	go func() {
		if page == PageTrends {
			snap, err := u.App.Store.QueryOverviewTrendSnapshot(opts, bucketMs, bDim)
			if err != nil || seq != u.querySeq.Load() {
				return
			}
			if w := u.Window(); w != nil && !w.IsDestroyed() {
				w.Update(func() {
					u.TrendSnap = snap
					u.bumpData()
				})
			}
			return
		}
		snap, err := u.App.Store.QueryOverviewAnalyticsSnapshot(opts, bucketMs, aDim, sortBy, sel, isCompact, drill, incFlow, fk)
		if err != nil || seq != u.querySeq.Load() {
			return
		}
		if w := u.Window(); w != nil && !w.IsDestroyed() {
			w.Update(func() {
				u.AnalyticsSnap = snap
				u.setSelectedEntity(snap.SelectedLabel)
				if snap.ActiveDrillDim != "" {
					u.DrillDim = snap.ActiveDrillDim
				}
				u.bumpData()
			})
		}
	}()
}

func (u *AppUI) OpenExternalWebUI() {
	ctrl := u.App.Collector.PreferredController(u.SelectedBackendID)
	url := ""
	if ctrl != nil {
		url = ctrl.WebUIURL()
	}
	if url == "" {
		url = u.CoreSnap.WebURL
	}
	if url == "" {
		u.App.NotifyErr(u.T("toast.no_webui_url"))
		u.Invalidate()
		return
	}
	_ = mygo.Shell.OpenExternal(url)
}

func (u *AppUI) OpenActiveYAML() {
	p := u.App.Core.ActiveYAMLFilePath()
	if p == "" {
		u.App.NotifyErr(u.T("toast.no_active_yaml"))
		u.Invalidate()
		return
	}
	_ = mygo.Shell.OpenPath(p)
}

func (u *AppUI) HasWebUI() bool {
	if ctrl := u.App.Collector.PreferredController(u.SelectedBackendID); ctrl != nil && ctrl.WebUIURL() != "" {
		return true
	}
	return u.CoreSnap.WebURL != ""
}

func (u *AppUI) SyncMyGoLocale() {
	tag := "en"
	if strings.HasPrefix(strings.ToLower(u.Locale()), "zh") {
		tag = "zh-Hans"
	}
	if tag != u.lastMyGoLocale {
		u.lastMyGoLocale = tag
		mygo.App.SetLocale(tag)
	}
}

func (u *AppUI) SyncThemeAndLocale() theme.Palette {
	c := ui.Current()
	cfg := u.App.Core.Config()
	u.SyncMyGoLocale()
	theme.SyncSource(cfg.Ui.Theme)
	pal := theme.Resolve(cfg.Ui)
	c.SetTheme(pal.UI)
	return pal
}
