package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/appstate"
	"github.com/tom2almighty/mipulse/internal/collector"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/coremanager"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/rulematch"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/tray"
	appUI "github.com/tom2almighty/mipulse/internal/ui"
	"github.com/tom2almighty/mipulse/internal/updater"
)

func main() {
	tmpDir, err := os.MkdirTemp("", "mipulse-preview-*")
	if err != nil {
		log.Fatalf("create preview dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := config.AppPaths{
		BaseDir:          tmpDir,
		DataDir:          tmpDir,
		DBPath:           filepath.Join(tmpDir, "preview.db"),
		LogPath:          filepath.Join(tmpDir, "preview.log"),
		ProfileCacheDir:  filepath.Join(tmpDir, "cache", "profiles"),
		LegacyConfigPath: filepath.Join(tmpDir, "mipulse.toml"),
	}

	store, err := storage.Open(paths.DBPath)
	if err != nil {
		log.Fatalf("open preview db: %v", err)
	}
	defer store.Close()

	cfg := config.DefaultAppConfig()
	cfg.Ui.Language = config.LangZhCN
	cfg.Ui.Theme = config.ThemeSystem
	cfg.Ui.ThemePreset = config.PresetDefault
	cfg.Core.Path = `C:\Tools\mihomo\mihomo.exe`
	cfg.Core.ActiveProfile = "Primary-Sub"
	cfg.Profiles = map[string]config.ProfileConfig{
		"Primary-Sub": {Type: config.ProfileURL, URL: "https://sub.example.com/api/v1/client/subscribe?token=preview"},
		"Work-Split":  {Type: config.ProfileLocal, Path: `D:\Configs\mihomo\work-split.yaml`},
		"Backup-IPLC": {Type: config.ProfileURL, URL: "https://backup.example.org/clash/iplc.yaml"},
	}
	cfg.Normalize()
	if err := store.SaveAppConfig(cfg); err != nil {
		log.Fatalf("save preview config: %v", err)
	}

	b1, err := store.CreateBackend("Local Core", "http://127.0.0.1:9090", "", true)
	if err != nil {
		log.Fatalf("create backend 1: %v", err)
	}
	b2, err := store.CreateBackend("🏠 OpenWrt 旁路由", "http://192.168.1.2:9090", "", false)
	if err != nil {
		log.Fatalf("create backend 2: %v", err)
	}
	b3, err := store.CreateBackend("🇯🇵 Tokyo Edge", "http://10.0.8.12:9090", "", false)
	if err != nil {
		log.Fatalf("create backend 3: %v", err)
	}

	seedMockData(store, b1.ID, b2.ID)

	client := mihomo.NewClient()
	plat := platform.NewAdapter()
	col := collector.NewService(store, client, cfg.Monitor)
	core := coremanager.New(paths, store, cfg, client, plat, col)
	upd := updater.New(paths, core, col)

	app := &appstate.AppState{
		Paths:     paths,
		Store:     store,
		Client:    client,
		Platform:  plat,
		Collector: col,
		Core:      core,
		Updater:   upd,
	}
	app.TrayAvailable.Store(true)

	theme.EnsurePlatformFonts()
	theme.SyncSource(cfg.Ui.Theme)

	mygo.App.SetName("mipulse-preview")
	mygo.App.SetVersion(config.AppVersion + "-preview")

	uiState := appUI.NewAppUI(app)
	uiState.PreviewMode = true
	uiState.RuleTestTarget.Set("api.openai.com")
	uiState.RuleTestPort.Set("443")
	uiState.RuleTestProcess.Set("chrome.exe")

	tunOn := true
	uiState.CoreSnap = coremanager.CoreSnapshot{
		Running:      true,
		PID:          18420,
		Version:      "v1.19.10-meta",
		Endpoint:     "http://127.0.0.1:9090",
		ProxyPort:    7890,
		WebURL:       "http://127.0.0.1:9090/ui",
		ProxyEnabled: true,
		TunEnabled:   &tunOn,
		IsElevated:   true,
		Autostart: platform.AutostartStatus{
			Level:        platform.AutostartNormal,
			DelaySeconds: 15,
		},
		Capabilities: plat.Capabilities(),
	}

	// Pre-fill 60s speed sparkline history.
	nowMs := time.Now().UnixMilli()
	speedHist := make([]collector.SpeedPoint, 0, 60)
	for i := 59; i >= 0; i-- {
		phase := float64(60-i) * 0.25
		down := int64((4.2 + 2.8*math.Sin(phase) + 1.1*math.Cos(phase*2.1)) * 1024 * 1024)
		up := int64((0.8 + 0.45*math.Cos(phase*1.3)) * 1024 * 1024)
		speedHist = append(speedHist, collector.SpeedPoint{
			TimestampMs:   nowMs - int64(i)*1000,
			DownloadSpeed: max(down, 128*1024),
			UploadSpeed:   max(up, 32*1024),
		})
	}
	tickIdx := 60

	updateMockLive := func(u *appUI.AppUI) {
		phase := float64(tickIdx) * 0.25
		d1 := int64((4.5 + 3.0*math.Sin(phase) + 1.2*math.Cos(phase*1.9)) * 1024 * 1024)
		u1 := int64((0.9 + 0.5*math.Cos(phase*1.2)) * 1024 * 1024)
		d2 := int64((1.4 + 0.6*math.Sin(phase*0.8)) * 1024 * 1024)
		u2 := int64((0.25 + 0.1*math.Sin(phase*1.5)) * 1024 * 1024)

		speedHist = append(speedHist[1:], collector.SpeedPoint{
			TimestampMs:   time.Now().UnixMilli(),
			DownloadSpeed: max(d1+d2, 256*1024),
			UploadSpeed:   max(u1+u2, 64*1024),
		})
		cpHist := make([]collector.SpeedPoint, len(speedHist))
		copy(cpHist, speedHist)
		u.SpeedHistory = cpHist

		statuses := []collector.BackendStatus{
			{
				BackendID:         b1.ID,
				Name:              b1.Name,
				URL:               b1.URL,
				Connected:         true,
				Transport:         "ws",
				MihomoVersion:     "v1.19.10-meta",
				ActiveConnections: 64 + (tickIdx % 11),
				DownloadSpeed:     d1,
				UploadSpeed:       u1,
				LastRulesSyncMs:   time.Now().Add(-35 * time.Second).UnixMilli(),
			},
			{
				BackendID:         b2.ID,
				Name:              b2.Name,
				URL:               b2.URL,
				Connected:         true,
				Transport:         "ws",
				MihomoVersion:     "v1.19.8",
				ActiveConnections: 23 + (tickIdx % 7),
				DownloadSpeed:     d2,
				UploadSpeed:       u2,
				LastRulesSyncMs:   time.Now().Add(-35 * time.Second).UnixMilli(),
			},
			{
				BackendID: b3.ID,
				Name:      b3.Name,
				URL:       b3.URL,
				Connected: false,
			},
		}
		u.BackendStatuses = statuses

		if u.SelectedBackendID != nil {
			for _, st := range statuses {
				if st.BackendID == *u.SelectedBackendID {
					u.AggStatus = st
					break
				}
			}
		} else {
			u.AggStatus = collector.BackendStatus{
				Connected:         true,
				ActiveConnections: statuses[0].ActiveConnections + statuses[1].ActiveConnections,
				DownloadSpeed:     d1 + d2,
				UploadSpeed:       u1 + u2,
				LastRulesSyncMs:   statuses[0].LastRulesSyncMs,
			}
		}
		u.UpdateState = updater.State{
			Phase: updater.PhaseUpToDate,
		}
	}

	uiState.PreviewSyncSnapshots = updateMockLive
	uiState.RuleTestEvalOverride = mockRuleEval
	updateMockLive(uiState)
	uiState.RefreshBackendsAsync()
	uiState.RefreshStorageStatsAsync()

	mygo.App.WhenReady(func() {
		mygo.App.SetLanguages("zh-Hans", "en")
		uiState.SyncMyGoLocale()

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "mipulse (UI Preview)",
			Width:          1220,
			Height:         790,
			MinWidth:       460,
			MinHeight:      580,
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: int(theme.TitleBarHeight),
			Content:        ui.View(uiState.Render),
		})
		if runtime.GOOS != "darwin" {
			if icon := tray.LogoPNG(64); len(icon) > 0 {
				_ = win.SetIcon(icon)
			}
		}
		uiState.SetWindow(win)
		win.OnClosed(func() {
			uiState.SetWindow(nil)
			mygo.App.Quit()
		})
		win.Show()
		win.Focus()

		go func() {
			t := time.NewTicker(1 * time.Second)
			defer t.Stop()
			for range t.C {
				tickIdx++
				uiState.Invalidate()
			}
		}()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func mockRuleEval(req rulematch.EvalRequest) rulematch.EvalResult {
	target := strings.TrimSpace(req.Target)
	if strings.EqualFold(target, "error") {
		return rulematch.EvalResult{
			Error: "mock evaluation error: failed to fetch remote rule-provider https://rules.example.com/geosite-ai-very-long-path-segment/providers/ruleset.mrs (context deadline exceeded after 3000ms)",
		}
	}
	return rulematch.EvalResult{
		TotalRules: 148,
		ResolvedIPs: []string{
			"104.18.32.47",
			"172.64.155.209",
			"2606:4700:4400::ac40:9bd1",
			"2606:4700:4400::6812:202f",
			"198.41.208.143",
		},
		Winner: &rulematch.MatchEntry{
			RuleIndex: 14,
			RuleType:  "RuleSet",
			Payload:   "ai-platforms-global-extended",
			Proxy:     "🇺🇸 美国 03 · 洛杉矶 GIA",
			Detail:    fmt.Sprintf("matched DOMAIN-SUFFIX,openai.com via %s (%s:%s, process=%s)", target, strings.ToUpper(req.Network), req.Port, req.Process),
		},
		OtherMatches: []rulematch.MatchEntry{
			{
				RuleIndex: 32,
				RuleType:  "DOMAIN-SUFFIX",
				Payload:   "openai.com",
				Proxy:     "🇯🇵 日本 02 · 东京 BGP",
				Detail:    "direct suffix match after winning rule #14",
			},
			{
				RuleIndex: 58,
				RuleType:  "PROCESS-PATH-REGEX",
				Payload:   `(?i)\\Google\\Chrome\\Application\\chrome\.exe$`,
				Proxy:     "🇳🇱 荷兰 01 · 阿姆斯特丹",
				Detail:    "matched process name chrome.exe",
			},
			{
				RuleIndex: 91,
				RuleType:  "IP-CIDR",
				Payload:   "104.16.0.0/12",
				Proxy:     "🇸🇬 新加坡 01 · 狮城直连",
				Detail:    "matched resolved IP 104.18.32.47 (Cloudflare)",
			},
			{
				RuleIndex: 148,
				RuleType:  "MATCH",
				Payload:   "",
				Proxy:     "🇯🇵 日本 01 · 东京 BGP",
				Detail:    "default fallback rule",
			},
		},
		Unverified: []rulematch.SkippedEntry{
			{
				RuleIndex: 4,
				RuleType:  "GEOSITE",
				Payload:   "category-ads-all",
				Reason:    "GeoSite DB offline",
			},
			{
				RuleIndex: 9,
				RuleType:  "RuleSet",
				Payload:   "private-corp-internal-endpoints-v2",
				Reason:    "Cache file missing",
			},
			{
				RuleIndex: 12,
				RuleType:  "GEOIP",
				Payload:   "CN",
				Reason:    "GeoIP lookup skipped",
			},
		},
	}
}

func seedMockData(store *storage.Storage, b1ID, b2ID int64) {
	now := time.Now().Truncate(time.Minute)
	nowMs := now.UnixMilli()

	type flowSeed struct {
		backendID int64
		process   string
		host      string
		outbound  string
		rule      string
		dnsMode   string
		srcIP     string
		downMB    float64
		upMB      float64
		hits      int64
	}

	seeds := []flowSeed{
		{b1ID, "chrome.exe", "googlevideo.com", "🇯🇵 日本 01 · 东京 BGP", "RuleSet:youtube", "fake-ip", "192.168.1.10", 420, 18, 84},
		{b1ID, "chrome.exe", "youtube.com", "🇯🇵 日本 01 · 东京 BGP", "RuleSet:youtube", "fake-ip", "192.168.1.10", 135, 12, 62},
		{b1ID, "Antigravity.exe", "api.openai.com", "🇺🇸 美国 03 · 洛杉矶 GIA", "RuleSet:openai", "fake-ip", "192.168.1.10", 160, 42, 118},
		{b1ID, "Code.exe", "api.github.com", "🇯🇵 日本 02 · 大阪直连", "RuleSet:github", "fake-ip", "192.168.1.10", 98, 26, 95},
		{b1ID, "Code.exe", "objects.githubusercontent.com", "🇯🇵 日本 02 · 大阪直连", "RuleSet:github", "fake-ip", "192.168.1.10", 210, 14, 44},
		{b1ID, "Telegram.exe", "149.154.167.91", "🇸🇬 新加坡 01 · 狮城", "IP-CIDR:149.154.160.0/20", "normal", "192.168.1.10", 175, 29, 73},
		{b1ID, "chrome.exe", "claude.ai", "🇺🇸 美国 03 · 洛杉矶 GIA", "RuleSet:anthropic", "fake-ip", "192.168.1.10", 88, 21, 56},
		{b1ID, "chrome.exe", "x.com", "🇺🇸 美国 01 · 硅谷", "RuleSet:twitter", "fake-ip", "192.168.1.10", 112, 16, 68},
		{b1ID, "spotify.exe", "audio-ak-spotify-com.akamaized.net", "🇳🇱 荷兰 01 · 阿姆斯特丹", "RuleSet:spotify", "fake-ip", "192.168.1.10", 145, 7, 39},
		{b1ID, "steamwebhelper.exe", "cdn.cloudflare.steamstatic.com", "🇩🇪 德国 01 · 法兰克福", "RuleSet:steam", "fake-ip", "192.168.1.10", 265, 9, 31},
		{b1ID, "chrome.exe", "198.18.0.42", "🇳🇱 荷兰 01 · 阿姆斯特丹", "match", "fake-ip-unresolved", "192.168.1.10", 48, 8, 22},
		{b1ID, "chrome.exe", "api.perplexity.ai", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 74, 15, 64},
		{b1ID, "chrome.exe", "cdn.perplexity.ai", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 36, 4, 29},
		{b1ID, "Code.exe", "registry.npmjs.org", "🇯🇵 日本 02 · 大阪直连", "match", "fake-ip", "192.168.1.10", 122, 6, 85},
		{b1ID, "Antigravity.exe", "api.cursor.sh", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 54, 19, 47},
		{b1ID, "Discord.exe", "gateway.discord.gg", "🇸🇬 新加坡 01 · 狮城", "match", "fake-ip", "192.168.1.10", 62, 14, 93},
		{b1ID, "chrome.exe", "assets.linear.app", "🇩🇪 德国 01 · 法兰克福", "match", "fake-ip", "192.168.1.10", 28, 3, 18},
		{b1ID, "chrome.exe", "telemetry.example-cdn.net", "🇯🇵 日本 01 · 东京 BGP", "match", "fake-ip", "192.168.1.10", 12, 2, 41},
		{b1ID, "Telegram.exe", "91.108.56.130", "🇸🇬 新加坡 01 · 狮城", "match", "normal", "192.168.1.10", 45, 7, 36},
		{b1ID, "chrome.exe", "api.notion.so", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 42, 9, 51},
		{b1ID, "chrome.exe", "cdn.figma.com", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 66, 5, 44},
		{b1ID, "chrome.exe", "vercel.com", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 31, 4, 33},
		{b1ID, "chrome.exe", "tweakcn.com", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 19, 3, 27},
		{b1ID, "chrome.exe", "supabase.co", "🇸🇬 新加坡 01 · 狮城", "match", "fake-ip", "192.168.1.10", 25, 6, 30},
		{b1ID, "chrome.exe", "huggingface.co", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 118, 8, 52},
		{b1ID, "chrome.exe", "cloudflare.com", "🇯🇵 日本 01 · 东京 BGP", "match", "fake-ip", "192.168.1.10", 22, 4, 38},
		{b1ID, "chrome.exe", "reddit.com", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 54, 7, 46},
		{b1ID, "chrome.exe", "medium.com", "🇩🇪 德国 01 · 法兰克福", "match", "fake-ip", "192.168.1.10", 17, 2, 19},
		{b1ID, "chrome.exe", "stackoverflow.com", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 15, 2, 24},
		{b1ID, "Code.exe", "proxy.golang.org", "🇯🇵 日本 02 · 大阪直连", "match", "fake-ip", "192.168.1.10", 95, 5, 61},
		{b1ID, "Code.exe", "crates.io", "🇳🇱 荷兰 01 · 阿姆斯特丹", "match", "fake-ip", "192.168.1.10", 48, 3, 28},
		{b1ID, "Code.exe", "pypi.org", "🇯🇵 日本 02 · 大阪直连", "match", "fake-ip", "192.168.1.10", 72, 4, 42},
		{b1ID, "Code.exe", "marketplace.visualstudio.com", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 39, 3, 21},
		{b1ID, "Antigravity.exe", "generativelanguage.googleapis.com", "🇺🇸 美国 03 · 洛杉矶 GIA", "match", "fake-ip", "192.168.1.10", 88, 24, 79},
		{b1ID, "Antigravity.exe", "api.exa.ai", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 16, 4, 17},
		{b1ID, "Antigravity.exe", "mcp.context7.com", "🇺🇸 美国 01 · 硅谷", "match", "fake-ip", "192.168.1.10", 12, 3, 22},
		{b1ID, "Discord.exe", "media.discordapp.net", "🇸🇬 新加坡 01 · 狮城", "match", "fake-ip", "192.168.1.10", 83, 6, 49},
		{b1ID, "Discord.exe", "162.159.136.234", "🇸🇬 新加坡 01 · 狮城", "match", "normal", "192.168.1.10", 29, 11, 40},
		{b1ID, "steamwebhelper.exe", "store.steampowered.com", "🇩🇪 德国 01 · 法兰克福", "match", "fake-ip", "192.168.1.10", 64, 5, 34},
		{b1ID, "steamwebhelper.exe", "155.133.248.34", "🇩🇪 德国 01 · 法兰克福", "match", "normal", "192.168.1.10", 41, 6, 25},
		{b1ID, "spotify.exe", "apresolve.spotify.com", "🇳🇱 荷兰 01 · 阿姆斯特丹", "match", "fake-ip", "192.168.1.10", 14, 2, 16},
		{b1ID, "chrome.exe", "docker.io", "🇯🇵 日本 01 · 东京 BGP", "match", "fake-ip", "192.168.1.10", 110, 7, 37},
		{b1ID, "chrome.exe", "ghcr.io", "🇯🇵 日本 02 · 大阪直连", "match", "fake-ip", "192.168.1.10", 84, 5, 32},
		{b1ID, "chrome.exe", "bilibili.com", "DIRECT", "GEOIP:CN", "normal", "192.168.1.10", 310, 22, 92},
		{b1ID, "git.exe", "github.com", "🇯🇵 日本 02 · 大阪直连", "RuleSet:github", "fake-ip", "192.168.1.10", 64, 38, 41},
		{b2ID, "AppleTV", "netflix.com", "🇸🇬 新加坡 01 · 狮城", "RuleSet:netflix", "fake-ip", "192.168.1.22", 290, 11, 47},
		{b2ID, "iPhone-16", "icloud.com", "DIRECT", "RuleSet:apple-cn", "normal", "192.168.1.28", 92, 44, 53},
	}

	// Seed 24h hourly buckets (plus fine 1m buckets for last 1h) and 10 prior days for 7D/30D views.
	var buckets []storage.TrafficBucketEntry
	for h := 23; h >= 1; h-- {
		ts := now.Add(-time.Duration(h) * time.Hour).UnixMilli()
		wave := 0.55 + 0.45*math.Sin(float64(h)*0.45+0.6)
		for idx, sd := range seeds {
			scale := wave * (0.7 + 0.3*math.Cos(float64(h+idx))) / 18.0
			down := int64(sd.downMB * 1024 * 1024 * scale)
			up := int64(sd.upMB * 1024 * 1024 * scale)
			if down < 64*1024 {
				down = 64 * 1024
			}
			buckets = append(buckets, storage.TrafficBucketEntry{
				BackendID:     sd.backendID,
				BucketStart:   ts,
				BucketEnd:     ts + 60_000,
				SourceIP:      sd.srcIP,
				Host:          sd.host,
				DestinationIP: "104.18.32.47",
				Process:       sd.process,
				Outbound:      sd.outbound,
				ChainsJSON:    fmt.Sprintf(`["%s"]`, sd.outbound),
				RuleGroup:     sd.rule,
				DNSMode:       sd.dnsMode,
				Network:       "tcp",
				Upload:        up,
				Download:      down,
				HitCount:      max(int64(float64(sd.hits)*scale), 1),
			})
		}
	}
	// Last 60 minutes (every 3 minutes) for crisp 1H chart.
	for m := 57; m >= 0; m -= 3 {
		ts := now.Add(-time.Duration(m) * time.Minute).UnixMilli()
		wave := 0.6 + 0.4*math.Sin(float64(m)*0.22)
		for i := range 6 {
			sd := seeds[i]
			scale := wave / 65.0
			buckets = append(buckets, storage.TrafficBucketEntry{
				BackendID:     sd.backendID,
				BucketStart:   ts,
				BucketEnd:     ts + 60_000,
				SourceIP:      sd.srcIP,
				Host:          sd.host,
				DestinationIP: "104.18.32.47",
				Process:       sd.process,
				Outbound:      sd.outbound,
				ChainsJSON:    fmt.Sprintf(`["%s"]`, sd.outbound),
				RuleGroup:     sd.rule,
				DNSMode:       sd.dnsMode,
				Network:       "tcp",
				Upload:        int64(sd.upMB * 1024 * 1024 * scale),
				Download:      int64(sd.downMB * 1024 * 1024 * scale),
				HitCount:      max(int64(float64(sd.hits)*scale*2), 1),
			})
		}
	}
	// Historical days (2..12 days ago) so 7D / 30D / All have realistic daily charts.
	for d := 2; d <= 12; d++ {
		dayTs := now.AddDate(0, 0, -d).Truncate(24 * time.Hour).Add(12 * time.Hour).UnixMilli()
		wave := 0.7 + 0.35*math.Sin(float64(d)*0.8)
		for _, sd := range seeds[:10] {
			buckets = append(buckets, storage.TrafficBucketEntry{
				BackendID:     sd.backendID,
				BucketStart:   dayTs,
				BucketEnd:     dayTs + 60_000,
				SourceIP:      sd.srcIP,
				Host:          sd.host,
				DestinationIP: "104.18.32.47",
				Process:       sd.process,
				Outbound:      sd.outbound,
				ChainsJSON:    fmt.Sprintf(`["%s"]`, sd.outbound),
				RuleGroup:     sd.rule,
				DNSMode:       sd.dnsMode,
				Network:       "tcp",
				Upload:        int64(sd.upMB * 1024 * 1024 * wave * 0.9),
				Download:      int64(sd.downMB * 1024 * 1024 * wave * 0.9),
				HitCount:      max(int64(float64(sd.hits)*wave*2), 2),
			})
		}
	}
	if err := store.FlushBuckets(buckets); err != nil {
		log.Printf("seed traffic buckets: %v", err)
	}
	// Pre-triage 2 sample MATCH records so Resolved & Ignored tabs also have preview data.
	_ = store.BatchSetMatchStatus(&b1ID, []storage.MatchRecord{{BackendID: b1ID, Host: "assets.linear.app", Process: "chrome.exe"}}, true, storage.MatchStatusResolved)
	_ = store.BatchSetMatchStatus(&b1ID, []storage.MatchRecord{{BackendID: b1ID, Host: "telemetry.example-cdn.net", Process: "chrome.exe"}}, true, storage.MatchStatusIgnored)

	// Seed Rules catalog + hit buckets.
	rules := []storage.RuleCatalogEntry{
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "youtube", Proxy: "🇯🇵 日本 01 · 东京 BGP", RuleIndex: 1, Size: 184, Active: true, RawHit: 1420, RawMiss: 8200, LastHitAt: nowMs - 45_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "openai", Proxy: "🇺🇸 美国 03 · 洛杉矶 GIA", RuleIndex: 2, Size: 96, Active: true, RawHit: 980, RawMiss: 7900, LastHitAt: nowMs - 12_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "github", Proxy: "🇯🇵 日本 02 · 大阪直连", RuleIndex: 3, Size: 128, Active: true, RawHit: 865, RawMiss: 7400, LastHitAt: nowMs - 20_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "anthropic", Proxy: "🇺🇸 美国 03 · 洛杉矶 GIA", RuleIndex: 4, Size: 42, Active: true, RawHit: 512, RawMiss: 7100, LastHitAt: nowMs - 90_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "twitter", Proxy: "🇺🇸 美国 01 · 硅谷", RuleIndex: 5, Size: 78, Active: true, RawHit: 440, RawMiss: 6800, LastHitAt: nowMs - 180_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "IP-CIDR", Payload: "149.154.160.0/20", Proxy: "🇸🇬 新加坡 01 · 狮城", RuleIndex: 6, Size: 1, Active: true, RawHit: 390, RawMiss: 6500, LastHitAt: nowMs - 30_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "spotify", Proxy: "🇳🇱 荷兰 01 · 阿姆斯特丹", RuleIndex: 7, Size: 64, Active: true, RawHit: 275, RawMiss: 6200, LastHitAt: nowMs - 600_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "steam", Proxy: "🇩🇪 德国 01 · 法兰克福", RuleIndex: 8, Size: 210, Active: true, RawHit: 190, RawMiss: 5900, LastHitAt: nowMs - 1_200_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "DOMAIN-SUFFIX", Payload: "enterprise-very-long-internal-artifact-registry.corp.example.com", Proxy: "DIRECT", RuleIndex: 9, Size: 1, Active: true, RawHit: 0, RawMiss: 5800, LastHitAt: 0, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "RuleSet", Payload: "legacy-unused-games-pack", Proxy: "🇩🇪 德国 01 · 法兰克福", RuleIndex: 10, Size: 530, Active: true, RawHit: 0, RawMiss: 5800, LastHitAt: 0, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "PROCESS-NAME", Payload: "qbittorrent.exe", Proxy: "DIRECT", RuleIndex: 11, Size: 1, Disabled: true, Active: true, RawHit: 0, RawMiss: 0, LastHitAt: 0, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "GEOIP", Payload: "CN", Proxy: "DIRECT", RuleIndex: 12, Size: -1, Active: true, RawHit: 2150, RawMiss: 3650, LastHitAt: nowMs - 5_000, UpdatedAt: nowMs},
		{BackendID: b1ID, RuleType: "MATCH", Payload: "", Proxy: "🇯🇵 日本 01 · 东京 BGP", RuleIndex: 13, Size: -1, Active: true, RawHit: 485, RawMiss: 0, LastHitAt: nowMs - 15_000, UpdatedAt: nowMs},
	}
	if err := store.SyncRuleCatalog(b1ID, rules); err != nil {
		log.Printf("seed rule catalog: %v", err)
	}

	var ruleBuckets []storage.RuleHitBucketEntry
	for h := 23; h >= 0; h-- {
		ts := now.Add(-time.Duration(h) * time.Hour).UnixMilli()
		wave := 0.5 + 0.5*math.Sin(float64(h)*0.4)
		for _, r := range rules {
			if r.RawHit == 0 {
				continue
			}
			hits := max(int64(float64(r.RawHit)/24.0*wave), 1)
			misses := int64(float64(r.RawMiss) / 24.0 * wave)
			ruleBuckets = append(ruleBuckets, storage.RuleHitBucketEntry{
				BackendID:   b1ID,
				BucketStart: ts,
				BucketEnd:   ts + 60_000,
				RuleType:    r.RuleType,
				Payload:     r.Payload,
				Proxy:       r.Proxy,
				HitCount:    hits,
				MissCount:   misses,
				LastHitAt:   ts + 30_000,
			})
		}
	}
	if err := store.FlushRuleHitBuckets(ruleBuckets); err != nil {
		log.Printf("seed rule buckets: %v", err)
	}
	_ = store.BackfillDailySummary(nowMs)
}
