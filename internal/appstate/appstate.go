package appstate

import (
	"os"
	"sync"
	"sync/atomic"

	"github.com/tom2almighty/mipulse/internal/collector"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/coremanager"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/updater"
)

type ToastMessage struct {
	Text    string
	IsError bool
}

type AppState struct {
	Paths     config.AppPaths
	Store     *storage.Storage
	Client    *mihomo.Client
	Platform  platform.Adapter
	Collector *collector.CollectorService
	Core      *coremanager.CoreManager
	Updater   *updater.Manager

	TrayAvailable atomic.Bool

	toastMu sync.Mutex
	toasts  []ToastMessage
}

func Bootstrap() (*AppState, error) {
	paths, err := config.ResolveAppPaths()
	if err != nil {
		return nil, err
	}

	store, err := storage.Open(paths.DBPath)
	if err != nil {
		return nil, err
	}

	cfgPtr, err := store.LoadAppConfig()
	if err != nil {
		_ = store.Close()
		return nil, err
	}

	var cfg config.AppConfig
	if cfgPtr != nil {
		cfg = *cfgPtr
	} else {
		cfg = config.DefaultAppConfig()
		if raw, readErr := os.ReadFile(paths.LegacyConfigPath); readErr == nil {
			if migrated, parseErr := config.ParseLegacyTOML(raw); parseErr == nil {
				cfg = migrated
			}
		}
		cfg.Normalize()
		if err := store.SaveAppConfig(cfg); err != nil {
			_ = store.Close()
			return nil, err
		}
		_ = os.Remove(paths.LegacyConfigPath)
	}

	client := mihomo.NewClient()
	plat := platform.NewAdapter()
	col := collector.NewService(store, client, cfg.Monitor)
	core := coremanager.New(paths, store, cfg, client, plat, col)
	upd := updater.New(paths, core, col)
	upd.CleanStaleOldBinary()
	col.Start()

	return &AppState{
		Paths:     paths,
		Store:     store,
		Client:    client,
		Platform:  plat,
		Collector: col,
		Core:      core,
		Updater:   upd,
	}, nil
}

func (a *AppState) NotifyOK(msg string) {
	a.toastMu.Lock()
	a.toasts = append(a.toasts, ToastMessage{Text: msg, IsError: false})
	a.toastMu.Unlock()
}

func (a *AppState) NotifyErr(msg string) {
	a.toastMu.Lock()
	a.toasts = append(a.toasts, ToastMessage{Text: msg, IsError: true})
	a.toastMu.Unlock()
}

func (a *AppState) DrainNotifications() []ToastMessage {
	a.toastMu.Lock()
	defer a.toastMu.Unlock()
	if len(a.toasts) == 0 {
		return nil
	}
	out := a.toasts
	a.toasts = nil
	return out
}
