package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) Render(c *ui.Context) {
	pal := u.SyncThemeAndLocale(c)
	u.SyncFastSnapshots()

	for _, msg := range u.App.DrainNotifications() {
		kind := "success"
		if msg.IsError {
			kind = "error"
		}
		c.AddToast(ui.Toast{
			Title: msg.Text,
			Type:  kind,
		})
	}

	w, h := c.Size()
	isCompact := w < pal.Metrics.CompactBP

	if u.ActiveTab == TabOverview {
		u.TriggerOverviewQuery(false, isCompact)
	}

	ui.Column(c).Fill().Background(pal.UI.Background).Children(func() {
		u.renderTitleBar(c, pal, isCompact)
		if isCompact {
			u.renderCompactTopNav(c, pal)
		}

		ui.Box(c).Grow(1).FillWidth().Clip().Children(func() {
			switch u.ActiveTab {
			case TabOverview:
				u.renderOverviewPage(c, pal, w, h, isCompact)
			case TabCore:
				u.renderCorePage(c, pal, isCompact)
			case TabSettings:
				u.renderSettingsPage(c, pal, isCompact)
			}
		})

		u.renderStatusBar(c, pal, isCompact)
	})
}

func (u *AppUI) renderTitleBar(c *ui.Context, pal theme.Palette, isCompact bool) {
	bar := c.TitleBar()
	barH := pal.Metrics.TitlebarHeight
	if bar.Height > barH {
		barH = bar.Height
	}
	cfg := u.App.Core.Config()
	snap := u.CoreSnap

	ui.Row(c).
		FillWidth().
		Height(barH).
		Padding(0, bar.Right+12, 0, bar.Left+12).
		Background(pal.SidebarBg).
		BorderWidth(0, 0, 1, 0).
		BorderColor(pal.UI.Border).
		AlignItems(ui.Center).
		Gap(10).
		DragWindow().
		Children(func() {
			// Brand logo + title
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Image(c, IconLogo).Size(pal.Metrics.LogoSize, pal.Metrics.LogoSize)
				ui.Text(c, "mipulse").FontSize(14).Bold().TextColor(pal.UI.Text).NoWrap()
			})

			ui.Spacer(c)

			// Center primary nav (desktop only)
			if !isCompact {
				u.renderPrimaryNav(c, pal)
				ui.Spacer(c)
			}

			// Right quick toggles
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				if snap.Capabilities.SupportsSystemProxy {
					tip := u.T("core.system_proxy") + ": " + u.T("common.disabled")
					if snap.ProxyEnabled {
						tip = u.T("core.system_proxy") + ": " + u.T("common.enabled")
					}
					if iconToggleButton(c, pal, IconGlobe, snap.ProxyEnabled, pal.Success, tip).Clicked() {
						go func() {
							on, err := u.App.Core.ToggleSystemProxy()
							if err != nil {
								u.App.NotifyErr(err.Error())
							} else if on {
								u.App.NotifyOK(u.T("toast.proxy_enabled"))
							} else {
								u.App.NotifyOK(u.T("toast.proxy_disabled"))
							}
							u.Invalidate()
						}()
					}
				}

				tunOn := snap.TunEnabled != nil && *snap.TunEnabled
				tunIcon := IconShield
				tunTip := u.T("core.tun_mode") + ": " + u.T("common.disabled")
				if tunOn {
					tunIcon = IconShieldCheck
					tunTip = u.T("core.tun_mode") + ": " + u.T("common.enabled")
				}
				if iconToggleButton(c, pal, tunIcon, tunOn, pal.Success, tunTip).Clicked() {
					go func() {
						on, err := u.App.Core.ToggleTun()
						if err != nil {
							u.App.NotifyErr(err.Error())
						} else if on {
							u.App.NotifyOK(u.T("toast.tun_enabled"))
						} else {
							u.App.NotifyOK(u.T("toast.tun_disabled"))
						}
						u.Invalidate()
					}()
				}

				ui.Box(c).Width(1).Height(16).Background(pal.UI.Border).MarginX(2)

				themeIcon := IconMonitor
				themeLabelKey := "settings.theme_system"
				switch cfg.Ui.Theme {
				case config.ThemeLight:
					themeIcon = IconSun
					themeLabelKey = "settings.theme_light"
				case config.ThemeDark:
					themeIcon = IconMoon
					themeLabelKey = "settings.theme_dark"
				}
				if iconToggleButton(c, pal, themeIcon, false, pal.UI.Accent, u.T("settings.theme")+": "+u.T(themeLabelKey)).Clicked() {
					next := cfg
					switch cfg.Ui.Theme {
					case config.ThemeSystem:
						next.Ui.Theme = config.ThemeLight
					case config.ThemeLight:
						next.Ui.Theme = config.ThemeDark
					default:
						next.Ui.Theme = config.ThemeSystem
					}
					_ = u.App.Core.SaveConfig(next)
					theme.SyncSource(next.Ui.Theme)
				}

				langLabel := "English"
				if strings.HasPrefix(u.Locale(), "zh") {
					langLabel = "简体中文"
				}
				if iconToggleButton(c, pal, IconLanguages, false, pal.UI.Accent, u.T("settings.language")+": "+langLabel).Clicked() {
					next := cfg
					if strings.HasPrefix(u.Locale(), "zh") {
						next.Ui.Language = config.LangEnUS
					} else {
						next.Ui.Language = config.LangZhCN
					}
					_ = u.App.Core.SaveConfig(next)
				}
			})
		})
}

func (u *AppUI) renderPrimaryNav(c *ui.Context, pal theme.Palette) {
	items := []struct {
		tab   MainTab
		icon  *ui.SVG
		label string
	}{
		{TabOverview, IconActivity, u.T("nav.overview")},
		{TabCore, IconCpu, u.T("nav.core")},
		{TabSettings, IconSettings, u.T("nav.settings")},
	}
	ui.Row(c).
		Background(pal.UI.Surface).
		Border(1, pal.UI.Border).
		Radius(pal.RadiusBase).
		Padding(2).
		Gap(2).
		Children(func() {
			for _, it := range items {
				active := u.ActiveTab == it.tab
				bg := ui.Transparent
				fg := pal.UI.TextMuted
				if active {
					bg = pal.UI.Accent
					fg = pal.UI.AccentText
				}
				btn := ui.ButtonBase(c).
					Background(bg).
					Radius(pal.RadiusBase-1).
					Padding(4, 12).
					Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, it.icon).Size(pal.Metrics.TabIconSize, pal.Metrics.TabIconSize).TextColor(fg)
							ui.Text(c, it.label).FontSize(12).FontWeight(600).TextColor(fg).NoWrap()
						})
					})
				if btn.Clicked() {
					u.switchMainTab(it.tab)
				}
			}
		})
}

func (u *AppUI) renderCompactTopNav(c *ui.Context, pal theme.Palette) {
	ui.Row(c).
		FillWidth().
		Padding(6, 12).
		Background(pal.SidebarBg).
		BorderWidth(0, 0, 1, 0).
		BorderColor(pal.UI.Border).
		Justify(ui.Center).
		Children(func() {
			u.renderPrimaryNav(c, pal)
		})
}

func (u *AppUI) switchMainTab(tab MainTab) {
	u.ActiveTab = tab
	if tab == TabCore {
		u.RefreshBackendsAsync()
	} else if tab == TabSettings {
		u.RefreshBackendsAsync()
		u.RefreshStorageStatsAsync()
	}
}

func (u *AppUI) renderStatusBar(c *ui.Context, pal theme.Palette, isCompact bool) {
	snap := u.CoreSnap
	cfg := u.App.Core.Config()

	ui.Row(c).
		FillWidth().
		Height(28).
		Padding(0, 12).
		Background(pal.SidebarBg).
		BorderWidth(1, 0, 0, 0).
		BorderColor(pal.UI.Border).
		AlignItems(ui.Center).
		Gap(8).
		Children(func() {
			// Engine status pill
			dotCol := pal.UI.TextMuted
			statusText := u.T("common.stopped")
			if snap.Running {
				dotCol = pal.Success
				statusText = u.T("common.running")
				if !isCompact {
					ver := snap.Version
					if ver == "" {
						ver = "Mihomo"
					}
					statusText += " · " + ver
					if cfg.Core.ActiveProfile != "" {
						statusText += " · " + cfg.Core.ActiveProfile
					}
				}
			}
			engBtn := ui.ButtonBase(c).Padding(2, 6).Radius(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(4).Background(dotCol)
					ui.Text(c, statusText).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap().Ellipsis("...")
				})
			})
			if engBtn.Clicked() {
				u.switchMainTab(TabCore)
			}

			ui.Box(c).Width(1).Height(14).Background(pal.UI.Border)

			// Backend scope selector popover
			scopeName := u.T("common.all_backends")
			scopeConnected := false
			for _, st := range u.BackendStatuses {
				if u.SelectedBackendID == nil {
					if st.Connected {
						scopeConnected = true
					}
				} else if st.BackendID == *u.SelectedBackendID {
					scopeName = st.Name
					scopeConnected = st.Connected
				}
			}
			scopeDot := pal.UI.TextMuted
			if scopeConnected {
				scopeDot = pal.Success
			}

			scopeTrigger := ui.ButtonBase(c).Padding(2, 6).Radius(4).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(6.5, 6.5).Radius(4).Background(scopeDot)
					ui.Text(c, scopeName).FontSize(11).TextColor(pal.UI.Text).NoWrap()
					ui.Icon(c, IconChevronsUpDown).Size(12, 12).TextColor(pal.UI.TextMuted)
				})
			})
			if scopeTrigger.Clicked() {
				u.BackendPopoverOpen = !u.BackendPopoverOpen
				if u.BackendPopoverOpen {
					u.RefreshBackendsAsync()
				}
			}
			ui.Popover(c, scopeTrigger, &u.BackendPopoverOpen, func() {
				ui.Column(c).Width(220).Padding(6).Gap(4).Children(func() {
					ui.Text(c, u.T("common.backend_select_title")).FontSize(11).Bold().TextColor(pal.UI.TextMuted).Padding(2, 6)

					allRow := ui.ButtonBase(c).FillWidth().Padding(5, 8).Radius(4).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, IconServer).Size(13, 13).TextColor(pal.UI.TextMuted)
							ui.Text(c, u.T("common.all_backends")).FontSize(12).TextColor(pal.UI.Text).Grow(1)
							if u.SelectedBackendID == nil {
								ui.Icon(c, IconCheck).Size(13, 13).TextColor(pal.UI.Accent)
							}
						})
					})
					if allRow.Clicked() {
						u.SelectedBackendID = nil
						u.BackendPopoverOpen = false
						u.TriggerOverviewQuery(true, isCompact)
					}

					for _, st := range u.BackendStatuses {
						id := st.BackendID
						bDot := pal.UI.TextMuted
						if st.Connected {
							bDot = pal.Success
						}
						selected := u.SelectedBackendID != nil && *u.SelectedBackendID == id
						rowBtn := ui.ButtonBase(c).FillWidth().Padding(5, 8).Radius(4).Children(func() {
							ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(7, 7).Radius(4).Background(bDot)
								ui.Text(c, st.Name).FontSize(12).TextColor(pal.UI.Text).Grow(1).NoWrap().Ellipsis("...")
								if selected {
									ui.Icon(c, IconCheck).Size(13, 13).TextColor(pal.UI.Accent)
								}
							})
						}).Key(id)
						if rowBtn.Clicked() {
							cp := id
							u.SelectedBackendID = &cp
							u.BackendPopoverOpen = false
							u.TriggerOverviewQuery(true, isCompact)
						}
					}

					ui.Divider(c)
					manageBtn := ui.ButtonBase(c).FillWidth().Padding(5, 8).Radius(4).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, IconSettings).Size(13, 13).TextColor(pal.UI.TextMuted)
							ui.Text(c, u.T("backend.manage")).FontSize(12).TextColor(pal.UI.Text)
						})
					})
					if manageBtn.Clicked() {
						u.BackendPopoverOpen = false
						u.CoreSubTab = 1
						u.switchMainTab(TabCore)
					}
				})
			}).Attach(ui.AnchorTopLeft, ui.AnchorBottomLeft)

			if !isCompact {
				if snap.ProxyEnabled {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, IconGlobe).Size(12, 12).TextColor(pal.Success)
						ui.Text(c, u.T("core.system_proxy")).FontSize(11).TextColor(pal.Success).NoWrap()
					})
				}
				if snap.TunEnabled != nil && *snap.TunEnabled {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, IconShieldCheck).Size(12, 12).TextColor(pal.Success)
						ui.Text(c, u.T("core.tun_mode")).FontSize(11).TextColor(pal.Success).NoWrap()
					})
				}
				if u.UpdateState.Phase == "available" && u.UpdateState.Release != nil {
					updBtn := ui.ButtonBase(c).Padding(2, 6).Radius(4).Background(pal.UI.Accent.Alpha(0.12)).Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, IconDownload).Size(12, 12).TextColor(pal.UI.Accent)
							ui.Text(c, u.T("update.status_badge")+" · v"+u.UpdateState.Release.Version).FontSize(11).FontWeight(600).TextColor(pal.UI.Accent).NoWrap()
						})
					})
					if updBtn.Clicked() {
						u.SettingsSubTab = 3
						u.switchMainTab(TabSettings)
					}
				}
			}

			ui.Spacer(c)

			// Right speeds + active connections
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "↓ "+format.FormatSpeed(u.AggStatus.DownloadSpeed)).FontSize(11).FontWeight(600).TextColor(pal.Chart[0]).NoWrap()
				ui.Text(c, "↑ "+format.FormatSpeed(u.AggStatus.UploadSpeed)).FontSize(11).FontWeight(600).TextColor(pal.Chart[1]).NoWrap()

				if !isCompact {
					ui.Box(c).Width(1).Height(14).Background(pal.UI.Border)
					connBtn := ui.ButtonBase(c).Padding(2, 6).Radius(4).Tooltip(u.T("overview.open_webui_hint")).Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, IconNetwork).Size(12, 12).TextColor(pal.UI.TextMuted)
							ui.Text(c, fmt.Sprint(u.AggStatus.ActiveConnections)).FontSize(11).TextColor(pal.UI.Text).NoWrap()
						})
					})
					if connBtn.Clicked() {
						u.OpenExternalWebUI()
					}
				}
			})
		})
}
