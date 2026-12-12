package ui

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/appstate"
	"github.com/tom2almighty/mipulse/internal/collector"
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
	Range1H     TimeRange = "1h"
	Range24H    TimeRange = "24h"
	Range7D     TimeRange = "7d"
	Range30D    TimeRange = "30d"
	RangeAll    TimeRange = "all"
	RangeCustom TimeRange = "custom"
)

type AppUI struct {
	App *appstate.AppState

	winMu sync.Mutex
	win   *mygo.Window

	ActivePage           string
	SidebarCollapsed     bool
	SettingsSubTab       int // 0: General, 1: Appearance, 2: Storage, 3: About
	MainScroll           ui.ScrollState
	BreakdownScroll      ui.ScrollState
	DrillScroll          ui.ScrollState
	RankingListState     ui.ListState
	RulesListState       ui.ListState
	RulesInspectorScroll ui.ScrollState

	// Shared Monitor Filters
	Range              TimeRange
	CustomStartStr     string
	CustomEndStr       string
	CustomStartDate    time.Time
	CustomEndDate      time.Time
	CustomDateStep     int // 0: start, 1: end
	CustomRangeOpen    bool
	DNSFilter          string // "", "fake-ip", "fake-ip-unresolved", "normal"
	SelectedBackendID  *int64
	BackendPopoverOpen bool

	// Trends state
	TrendChartType int // 0: Bar, 1: Curve
	TrendMetric    int // 0: Total, 1: Down, 2: Up
	BreakdownTab   int // 0: Outbounds, 1: Processes, 2: Hosts
	TrendHoverIdx  int
	DonutHoverIdx  int

	// Explorer & Flow state
	AnalyticsDimIdx int // 0: Process, 1: Host, 2: Outbound, 3: Rule, 4: Device, 5: DNS
	SearchQuery     string
	SortBy          storage.SortBy
	RankingMetric   int // 0: Total, 1: Down, 2: Up
	ScaleBalanced   bool
	SelectedEntity  string
	DrillDim        storage.Dimension
	EntityHoverIdx  int
	FlowKindIdx     int // 0: Proc->Out, 1: Rule->Out, 2: Host->Out, 3: Proc->Host
	SankeyHoverSide int // -1 none, 0 src, 1 dst
	SankeyHoverIdx  int

	// Rules analytics state
	RuleFilterIdx        int // 0: All, 1: Hit, 2: ZeroHit, 3: Disabled
	RuleProxyFilter      string
	RuleSortBy           storage.RuleSortBy
	RuleSearchQuery      string
	SelectedRuleKey      string
	RuleDetailSubTab     int // 0: Hosts, 1: Processes
	RuleTrendHoverIdx    int
	RuleSyncing          atomic.Bool
	RuleTestModalOpen    bool
	RuleTestTarget       string
	RuleTestPort         string
	RuleTestProcess      string
	RuleTestNetworkIdx   int // 0: TCP, 1: UDP
	RuleTestRunning      atomic.Bool
	RuleTestHasResult    bool
	RuleTestResult       rulematch.EvalResult
	RuleTestResultScroll ui.ScrollState

	// Core & Backends form states
	CoreSettingsOpen    bool
	CoreSettingsInited  bool
	CorePathInput       string
	SysProxyDrawerOpen  bool
	SysProxyUseCustom   int // 0: Default, 1: Custom
	SysProxyHost        string
	SysProxyPort        string
	SysProxyBypass      string
	ProxyEnvPopoverOpen bool
	AddProfileOpen      bool
	AddProfileKind      int // 0: Local, 1: URL
	AddProfileName      string
	AddProfileSource    string
	AddBackendOpen      bool
	AddBackendName      string
	AddBackendURL       string
	AddBackendSecret    string

	// Settings form states
	AutostartDelay       float64
	AutostartDelaySynced bool
	FontOptions          []string
	FontsLoaded          bool
	CustomColorOpen      bool
	CustomColorVal       ui.Color
	CustomColorSynced    bool
	CleanupScopeIdx      int
	CleanupStartStr      string
	CleanupEndStr        string
	CleanupStartDate     time.Time
	CleanupEndDate       time.Time
	ConfirmModalOpen     bool
	ConfirmKind          string // "all", "older", "range"
	ConfirmDays          int

	// Cached snapshots updated off-UI-thread
	CoreSnap        coremanager.CoreSnapshot
	AggStatus       collector.BackendStatus
	SpeedHistory    []collector.SpeedPoint
	BackendStatuses []collector.BackendStatus
	BackendsCache   []storage.BackendRecord
	TrendSnap       storage.OverviewTrendSnapshot
	AnalyticsSnap   storage.OverviewAnalyticsSnapshot
	RuleSnap        storage.RuleAnalyticsSnapshot
	StorageStats    storage.StorageStats
	UpdateState     updater.State

	// Query throttling / deduplication
	querySeq       atomic.Uint64
	lastDataVer    uint64
	lastQueryKey   string
	lastQueryAt    time.Time
	statsSeq       atomic.Uint64
	lastStatsAt    time.Time
	lastMyGoLocale string
}

func NewAppUI(app *appstate.AppState) *AppUI {
	cfg := app.Core.Config()
	now := time.Now()
	u := &AppUI{
		App:               app,
		ActivePage:        PageTrends,
		SidebarCollapsed:  cfg.Ui.SidebarCollapsed,
		Range:             Range24H,
		CustomStartDate:   now.AddDate(0, 0, -7),
		CustomEndDate:     now,
		CleanupStartDate:  now.AddDate(0, 0, -30),
		CleanupEndDate:    now,
		SortBy:            storage.SortTotal,
		DrillDim:          storage.DimHost,
		RuleSortBy:        storage.RuleSortIndex,
		TrendHoverIdx:     -1,
		DonutHoverIdx:     -1,
		EntityHoverIdx:    -1,
		SankeyHoverSide:   -1,
		SankeyHoverIdx:    -1,
		RuleTrendHoverIdx: -1,
		CorePathInput:     cfg.Core.Path,
		CoreSettingsOpen:  cfg.Core.Path == "",
		SysProxyHost:      cfg.SystemProxy.Host,
		SysProxyBypass:    cfg.SystemProxy.Bypass,
		AutostartDelay:    15,
	}
	if cfg.SystemProxy.UseCustom {
		u.SysProxyUseCustom = 1
	}
	if cfg.SystemProxy.Port > 0 {
		u.SysProxyPort = fmt.Sprint(cfg.SystemProxy.Port)
	} else {
		u.SysProxyPort = "0"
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

func (u *AppUI) Invalidate() {
	if w := u.Window(); w != nil && !w.IsDestroyed() {
		w.Invalidate()
	}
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
	switch page {
	case PageCore, PageBackends:
		u.RefreshBackendsAsync()
	case PageSettings:
		if time.Since(u.lastStatsAt) > 10*time.Second {
			u.RefreshStorageStatsAsync()
		}
	}
}

func (u *AppUI) SyncFastSnapshots() {
	u.CoreSnap = u.App.Core.Snapshot()
	u.AggStatus = u.App.Collector.AggregatedStatus(u.SelectedBackendID)
	u.SpeedHistory = u.App.Collector.SpeedHistory(u.SelectedBackendID)
	u.BackendStatuses = u.App.Collector.AllStatuses()
	u.UpdateState = u.App.Updater.State()
	if !u.AutostartDelaySynced && u.CoreSnap.Autostart.DelaySeconds > 0 {
		u.AutostartDelay = float64(u.CoreSnap.Autostart.DelaySeconds)
		u.AutostartDelaySynced = true
	}
}

func (u *AppUI) RefreshBackendsAsync() {
	go func() {
		list, err := u.App.Store.ListBackends()
		if err != nil {
			return
		}
		if w := u.Window(); w != nil && !w.IsDestroyed() {
			w.Update(func() {
				u.BackendsCache = list
			})
		} else {
			u.BackendsCache = list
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
			})
		}
	}()
}

func (u *AppUI) resolveQueryWindow() (startMs, endMs int64, bucketMs int64, useSummary bool) {
	nowMs := time.Now().UnixMilli()
	switch u.Range {
	case Range1H:
		return nowMs - 3600_000, nowMs, 60_000, false
	case Range7D:
		return nowMs - 7*storage.DailyBucketMs, nowMs, storage.DailyBucketMs, true
	case Range30D:
		return nowMs - 30*storage.DailyBucketMs, nowMs, storage.DailyBucketMs, true
	case RangeAll:
		return 0, nowMs, storage.DailyBucketMs, true
	case RangeCustom:
		sPtr, ePtr, err := storage.ParseDateRangeMs(u.CustomStartStr, u.CustomEndStr)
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
			if span <= 2*3600_000 {
				return s, e, 60_000, false
			}
			if span <= 2*storage.DailyBucketMs {
				return s, e, 3600_000, false
			}
			return s, e, storage.DailyBucketMs, true
		}
		fallthrough
	default: // Range24H
		return nowMs - storage.DailyBucketMs, nowMs, 3600_000, false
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
	key := fmt.Sprintf("%s|%s|%s|%s|%s|%d|%v|%v|%d|%d|%d|%s|%s|%s|%d|%s|%s|%s|%v",
		page, u.Range, u.CustomStartStr, u.CustomEndStr, u.DNSFilter,
		bidVal, cfg.Monitor.FilterDirectTraffic, cfg.Monitor.DomainGroupingEnabled,
		u.BreakdownTab, u.AnalyticsDimIdx, u.FlowKindIdx,
		u.SortBy, u.SelectedEntity, u.DrillDim,
		u.RuleFilterIdx, u.RuleProxyFilter, u.RuleSortBy, u.SelectedRuleKey, isCompact,
	)

	ver := u.App.Collector.DataVersion()
	now := time.Now()
	keyChanged := key != u.lastQueryKey
	verChanged := ver != u.lastDataVer
	rollingWindow := u.Range == Range1H || u.Range == Range24H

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
		rFilter := u.ruleFilter()
		rSort := u.RuleSortBy
		rSel := u.SelectedRuleKey
		rSupport := u.App.Collector.RulesSupported(u.SelectedBackendID)

		go func() {
			snap, err := u.App.Store.QueryRuleAnalyticsSnapshot(ruleOpts, bucketMs, rFilter, rSort, rSel, rSupport)
			if err != nil || seq != u.querySeq.Load() {
				return
			}
			if w := u.Window(); w != nil && !w.IsDestroyed() {
				w.Update(func() {
					u.RuleSnap = snap
					u.SelectedRuleKey = snap.SelectedKey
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
				u.SelectedEntity = snap.SelectedLabel
				if snap.ActiveDrillDim != "" {
					u.DrillDim = snap.ActiveDrillDim
				}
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

func (u *AppUI) SyncThemeAndLocale(c *ui.Context) theme.Palette {
	cfg := u.App.Core.Config()
	u.SyncMyGoLocale()
	theme.SyncSource(cfg.Ui.Theme)
	pal := theme.Resolve(c, cfg.Ui)
	c.SetTheme(pal.UI)
	return pal
}
