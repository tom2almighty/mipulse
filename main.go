package main

//go:generate go run ./cmd/genwinres

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/appstate"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/tray"
	appUI "github.com/tom2almighty/mipulse/internal/ui"
)

type launchMode uint8

const (
	launchNormal launchMode = iota
	launchAutostart
	launchTray
)

func parseLaunchMode(args []string) launchMode {
	mode := launchNormal
	for _, a := range args {
		if a == "--minimized" || a == "--tray" {
			return launchTray
		}
		if a == platform.AutostartArg {
			mode = launchAutostart
		}
	}
	return mode
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	debug.SetMemoryLimit(64 << 20)

	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}

	app, err := appstate.Bootstrap()
	if err != nil {
		return err
	}
	defer app.Store.Close()

	// Keep MyGo runtime files (crash.log, locale, window state, cache) under mipulse's data directory.
	logsDir := filepath.Join(app.Paths.DataDir, "logs")
	cacheDir := filepath.Join(app.Paths.DataDir, "cache")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}
	mygo.App.SetPath(mygo.PathUserData, app.Paths.DataDir)
	mygo.App.SetPath(mygo.PathLogs, logsDir)
	mygo.App.SetPath(mygo.PathCache, cacheDir)

	mode := parseLaunchMode(os.Args[1:])
	cfg := app.Core.Config()
	theme.EnsurePlatformFonts()
	theme.SyncSource(cfg.Ui.Theme)

	mygo.App.SetName(config.AppName)
	mygo.App.SetVersion(config.AppVersion)
	mygo.App.OnWindowAllClosed(func() {})

	uiState := appUI.NewAppUI(app)
	var trayCtrl *tray.Controller
	var quitOnce sync.Once
	var trayDestroyOnce sync.Once
	stopTray := make(chan struct{})
	var stopTrayOnce sync.Once

	buildTrayState := func() tray.RenderState {
		c := app.Core.Config()
		snap := app.Core.Snapshot()
		agg := app.Collector.AggregatedStatus(nil)
		loc := i18n.ResolveLocale(string(c.Ui.Language))
		tunOn := snap.TunEnabled != nil && *snap.TunEnabled
		return tray.RenderState{
			Locale:              loc,
			UiConfig:            c.Ui,
			CoreRunning:         snap.Running,
			ProxyEnabled:        snap.ProxyEnabled,
			TunEnabled:          tunOn,
			SupportsSystemProxy: snap.Capabilities.SupportsSystemProxy,
			ActiveProfile:       c.Core.ActiveProfile,
			Profiles:            c.SortedProfileNames(),
			HasWebUI:            uiState.HasWebUI(),
			DownloadSpeed:       agg.DownloadSpeed,
			UploadSpeed:         agg.UploadSpeed,
		}
	}

	enterTrayIdle := func() {
		app.Store.ShrinkMemory()
		debug.FreeOSMemory()
		go func() {
			time.Sleep(400 * time.Millisecond)
			app.Platform.TrimWorkingSet()
		}()
	}

	openMainWindow := func() {
		if existing := uiState.Window(); existing != nil && !existing.IsDestroyed() {
			if existing.IsMinimized() {
				existing.Restore()
			}
			existing.Show()
			existing.Focus()
			return
		}

		// Discard any notifications queued while the window was closed so opening the window never replays stale tray toasts.
		app.ClearNotifications()

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          config.AppName,
			Width:          1200,
			Height:         780,
			MinWidth:       460,
			MinHeight:      580,
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: 44,
			Content:        ui.View(uiState.Render),
		})
		if runtime.GOOS != "darwin" {
			if icon := tray.LogoPNG(64); len(icon) > 0 {
				_ = win.SetIcon(icon)
			}
		}
		stopUI := make(chan struct{})
		var stopUIOnce sync.Once
		go func() {
			t := time.NewTicker(1 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-stopUI:
					return
				case <-t.C:
					if w := uiState.Window(); w != nil && !w.IsDestroyed() {
						uiState.Invalidate()
					}
				}
			}
		}()

		uiState.SetWindow(win)
		win.OnClose(func(ev *mygo.CloseEvent) {
			if ev.Quitting {
				return
			}
			// Let window close naturally; OnClosed handles entering tray idle or quitting.
		})
		win.OnClosed(func() {
			stopUIOnce.Do(func() { close(stopUI) })
			uiState.SetWindow(nil)
			c := app.Core.Config()
			if c.Ui.CloseToTray && app.TrayAvailable.Load() {
				enterTrayIdle()
			} else {
				mygo.App.Quit()
			}
		})
		win.Show()
		win.Focus()
	}

	cleanupApp := func() {
		quitOnce.Do(func() {
			_ = app.Core.StopCore(true)
			app.Collector.ShutdownAndFlush()
		})
	}

	destroyTray := func() {
		trayDestroyOnce.Do(func() {
			stopTrayOnce.Do(func() { close(stopTray) })
			if trayCtrl != nil {
				trayCtrl.Destroy()
			}
		})
	}

	shutdownApp := func() {
		cleanupApp()
		mygo.App.Quit()
	}

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		cleanupApp()
		destroyTray()
	})

	mygo.App.OnSecondInstance(func([]string, string) {
		mygo.RunOnMain(openMainWindow)
	})

	mygo.App.WhenReady(func() {
		mygo.App.SetLanguages("zh-Hans", "en")
		uiState.SyncMyGoLocale()
		app.Updater.CleanStaleOldBinary()

		attempts := 1
		if mode == launchAutostart {
			attempts = 6
		}
		notifyIfVisible := func(isErr bool, msg string) {
			w := uiState.Window()
			if w == nil || w.IsDestroyed() {
				return
			}
			if isErr {
				app.NotifyErr(msg)
			} else {
				app.NotifyOK(msg)
			}
			uiState.Invalidate()
		}

		handlers := tray.Handlers{
			OnOpenWindow: func() {
				mygo.RunOnMain(openMainWindow)
			},
			OnStartCore: func() {
				go func() {
					if err := app.Core.StartCore(); err != nil {
						notifyIfVisible(true, err.Error())
					} else {
						notifyIfVisible(false, uiState.T("toast.core_started"))
					}
				}()
			},
			OnRestartCore: func() {
				go func() {
					if err := app.Core.RestartCore(); err != nil {
						notifyIfVisible(true, err.Error())
					} else {
						notifyIfVisible(false, uiState.T("toast.core_restarted"))
					}
				}()
			},
			OnStopCore: func() {
				go func() {
					if err := app.Core.StopCore(true); err != nil {
						notifyIfVisible(true, err.Error())
					} else {
						notifyIfVisible(false, uiState.T("toast.core_stopped"))
					}
				}()
			},
			OnToggleSystemProxy: func() {
				go func() {
					on, err := app.Core.ToggleSystemProxy()
					switch {
					case err != nil:
						notifyIfVisible(true, err.Error())
					case on:
						notifyIfVisible(false, uiState.T("toast.proxy_enabled"))
					default:
						notifyIfVisible(false, uiState.T("toast.proxy_disabled"))
					}
				}()
			},
			OnToggleTun: func() {
				go func() {
					on, err := app.Core.ToggleTun()
					switch {
					case err != nil:
						notifyIfVisible(true, err.Error())
					case on:
						notifyIfVisible(false, uiState.T("toast.tun_enabled"))
					default:
						notifyIfVisible(false, uiState.T("toast.tun_disabled"))
					}
				}()
			},
			OnSwitchProfile: func(name string) {
				go func() {
					if err := app.Core.SwitchProfile(name); err != nil {
						notifyIfVisible(true, err.Error())
					} else {
						notifyIfVisible(false, uiState.T("toast.switched_profile", "name", name))
					}
				}()
			},
			OnCopyProxyEnv: func(shell string) {
				host, port := app.Core.EffectiveProxyHostPort()
				snippet := platform.ProxyEnvSnippet(shell, host, port)
				mygo.Clipboard.WriteText(snippet)
				notifyIfVisible(false, uiState.T("toast.copied_proxy_env", "shell", shell))
			},
			OnOpenYAML: func() {
				uiState.OpenActiveYAML()
			},
			OnOpenWebUI: func() {
				uiState.OpenExternalWebUI()
			},
			OnQuit: func() {
				go shutdownApp()
			},
		}

		for i := 0; i < attempts; i++ {
			tc, err := tray.New(buildTrayState(), handlers)
			if err == nil {
				trayCtrl = tc
				app.TrayAvailable.Store(true)
				break
			}
			if i+1 < attempts {
				time.Sleep(400 * time.Millisecond)
			}
		}

		// Background Core boot & 5s status refresh
		go func() {
			app.Core.Boot()
			uiState.Invalidate()
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for range t.C {
				app.Core.RefreshLiveStatus()
			}
		}()

		// Optional startup update check
		if cfg.Ui.AutoCheckUpdates {
			go func() {
				time.Sleep(4 * time.Second)
				_, avail, _ := app.Updater.CheckForUpdates(true)
				if avail {
					uiState.Invalidate()
				}
			}()
		}

		// 2s Tray refresh loop (only runs when tray exists; 1s UI ticker is scoped to main window)
		if trayCtrl != nil {
			go func() {
				t := time.NewTicker(2 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-stopTray:
						return
					case <-t.C:
						mygo.RunOnMain(func() {
							trayCtrl.Update(buildTrayState())
						})
					}
				}
			}()
		}

		startInTray := app.TrayAvailable.Load() && (mode == launchTray || (mode == launchAutostart && cfg.Ui.AutostartToTray))
		if startInTray {
			enterTrayIdle()
		} else {
			openMainWindow()
		}
	})

	return mygo.App.Run()
}
