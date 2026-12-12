package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/updater"
)

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func (u *AppUI) Render(c *ui.Context) {
	pal := u.SyncThemeAndLocale(c)
	t := c.Theme()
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
	isCompact := w < 780
	wsW := u.workspaceWidth(w, isCompact)

	if u.isMonitorPage() {
		u.TriggerOverviewQuery(false, isCompact)
	}

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(pal.SidebarBg)
	}

	effectiveCollapsed := u.SidebarCollapsed || isCompact

	row := ui.Row(c).Fill().AlignItems(ui.Stretch)
	show := row.Animate("sidebar", b2f(!effectiveCollapsed), 180*time.Millisecond)
	sidebarW := 52 + (204-52)*show

	row.Children(func() {
		if show < 0.5 {
			u.renderMiniIconRail(c, pal, sidebarW, isCompact)
		} else {
			u.renderCalmSidebar(c, pal, sidebarW, isCompact)
		}
		ui.Divider(c)

		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
			u.renderWorkspaceHeader(c, pal, wsW, isCompact)
			ui.Divider(c)
			if u.isMonitorPage() && wsW < 880 {
				u.renderMonitorSubToolbar(c, pal, wsW, isCompact)
				ui.Divider(c)
			}

			ui.Box(c).Grow(1).FillWidth().MinWidth(0).Clip().Children(func() {
				switch u.ActivePage {
				case PageExplorer:
					u.renderExplorerPage(c, pal, w, h, isCompact)
				case PageFlow:
					u.renderFlowPage(c, pal, w, h, isCompact)
				case PageRules:
					u.renderRulesPage(c, pal, w, h, isCompact)
				case PageCore:
					u.renderCorePage(c, pal, isCompact)
				case PageBackends:
					u.renderBackendsPage(c, pal, isCompact)
				case PageSettings:
					u.renderSettingsPage(c, pal, isCompact)
				default:
					u.renderTrendsPage(c, pal, w, h, isCompact)
				}
			})
		})
	})
}

func (u *AppUI) renderMiniIconRail(c *ui.Context, pal theme.Palette, width float32, isCompact bool) {
	t := c.Theme()
	bar := c.TitleBar()
	topPad := float32(0)
	if bar.Left > 0 {
		topPad = 32
	}
	cfg := u.App.Core.Config()
	snap := u.CoreSnap

	rail := ui.Column(c).
		Width(width).
		FillHeight().
		Shrink(0).
		AlignItems(ui.Center).
		Padding(topPad, 0, 10, 0).
		Clip()
	if !c.Vibrancy() {
		rail.Background(pal.SidebarBg)
	}

	rail.Children(func() {
		// 1. 44px Draggable Logo Header
		logoTip := "mipulse · " + u.T("common.stopped")
		if snap.Running {
			logoTip = "mipulse · " + u.T("common.running")
		}
		ui.Box(c).FillWidth().Height(44).Center().DragWindow().Children(func() {
			b := ui.ButtonBase(c).Size(32, 32).Radius(6).Center().Cursor(ui.CursorPointer).Tooltip(logoTip)
			b.Draw(func(painter *ui.Painter, r ui.Rect) {
				if b.Hovered() {
					painter.Fill(r, t.SurfaceHover, 6)
				}
			})
			b.Children(func() {
				ui.Image(c, IconLogo).Size(19, 19)
			})
			if b.Clicked() {
				u.navigateTo(PageTrends)
			}
		})

		// 2. Navigation Icons
		ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Padding(8, 0).Gap(4).Children(func() {
			u.railMiniItem(c, pal, PageTrends, IconActivity, u.T("nav.trends"), false, ui.Color{})
			u.railMiniItem(c, pal, PageExplorer, IconTrophy, u.T("nav.explorer"), false, ui.Color{})
			u.railMiniItem(c, pal, PageFlow, IconGitFork, u.T("nav.flow"), false, ui.Color{})
			u.railMiniItem(c, pal, PageRules, IconListChecks, u.T("nav.rules"), false, ui.Color{})

			ui.Box(c).Width(20).Height(1).Background(t.Border).Margin(4, 0)

			u.railMiniItem(c, pal, PageCore, IconCpu, u.T("nav.local_core"), false, ui.Color{})
			u.railMiniItem(c, pal, PageBackends, IconServer, u.T("nav.backends"), false, ui.Color{})

			ui.Spacer(c)

			u.railMiniItem(c, pal, PageSettings, IconSettings, u.T("nav.settings"), u.UpdateState.Phase == updater.PhaseAvailable, t.Accent)
		})

		// 3. Compact Bottom Utility Icons
		ui.Column(c).
			FillWidth().
			Padding(8, 0, 0, 0).
			Gap(4).
			AlignItems(ui.Center).
			Shrink(0).
			BorderWidth(1, 0, 0, 0).
			BorderColor(t.Border).
			Children(func() {
				if snap.Capabilities.SupportsSystemProxy {
					if iconBtn(c, IconGlobe, 30, snap.ProxyEnabled, t.Success, u.T("core.system_proxy")).Clicked() {
						go func() {
							res, err := u.App.Core.ToggleSystemProxy()
							if err != nil {
								u.App.NotifyErr(err.Error())
							} else if res {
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
				if tunOn {
					tunIcon = IconShieldCheck
				}
				if iconBtn(c, tunIcon, 30, tunOn, t.Success, u.T("core.tun_mode")).Clicked() {
					go func() {
						res, err := u.App.Core.ToggleTun()
						if err != nil {
							u.App.NotifyErr(err.Error())
						} else if res {
							u.App.NotifyOK(u.T("toast.tun_enabled"))
						} else {
							u.App.NotifyOK(u.T("toast.tun_disabled"))
						}
						u.Invalidate()
					}()
				}

				u.renderBackendScopeMiniPopover(c, pal, isCompact)

				if iconBtn(c, IconExternalLink, 30, false, t.Accent, u.T("core.open_webui")).Clicked() {
					u.OpenExternalWebUI()
				}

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
				if iconBtn(c, themeIcon, 30, false, t.Accent, u.T("settings.theme")+": "+u.T(themeLabelKey)).Clicked() {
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
				if iconBtn(c, IconLanguages, 30, false, t.Accent, u.T("settings.language")+": "+langLabel).Clicked() {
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

func (u *AppUI) railMiniItem(c *ui.Context, pal theme.Palette, page string, svg *ui.SVG, tip string, showDot bool, dotCol ui.Color) {
	t := c.Theme()
	active := u.ActivePage == page || (u.ActivePage == "" && page == PageTrends)
	b := ui.ButtonBase(c).
		Size(34, 34).
		Radius(6).
		Center().
		Cursor(ui.CursorPointer).
		Tooltip(tip)

	b.Draw(func(painter *ui.Painter, r ui.Rect) {
		if active {
			painter.Fill(r, t.SurfaceHover, 6)
		} else if b.Pressed() {
			painter.Fill(r, t.SurfacePressed, 6)
		} else if b.Hovered() {
			painter.Fill(r, t.SurfaceHover.Alpha(0.65), 6)
		}
		if showDot && dotCol.A > 0 {
			painter.Fill(ui.Rect{X: r.X + r.W - 8, Y: r.Y + 5, W: 5, H: 5}, dotCol, 2.5)
		}
	})

	icCol := t.TextMuted
	if active {
		icCol = t.Accent
	} else if b.Hovered() {
		icCol = t.Text
	}
	b.Children(func() {
		ui.Icon(c, svg).Size(16, 16).TextColor(icCol)
	})
	if b.Clicked() {
		u.navigateTo(page)
	}
}

func (u *AppUI) renderCalmSidebar(c *ui.Context, pal theme.Palette, width float32, isCompact bool) {
	t := c.Theme()
	bar := c.TitleBar()
	leftPad := float32(14)
	if bar.Left > 0 {
		leftPad += bar.Left
	}
	snap := u.CoreSnap
	cfg := u.App.Core.Config()

	col := ui.Column(c).Width(width).FillHeight().Shrink(0).Clip()
	if !c.Vibrancy() {
		col.Background(pal.SidebarBg)
	}

	col.Children(func() {
		// 1. 44px Draggable Brand Header
		ui.Row(c).
			FillWidth().
			Height(44).
			Padding(0, 12, 0, leftPad).
			AlignItems(ui.Center).
			Gap(8).
			Shrink(0).
			DragWindow().
			Children(func() {
				ui.Image(c, IconLogo).Size(18, 18).Shrink(0)
				ui.Text(c, "mipulse").FontSize(13.5).FontWeight(700).TextColor(t.Text).NoWrap()
				ui.Spacer(c)

				dotCol := pal.TextDim
				statusLbl := u.T("common.stopped")
				if snap.Running {
					dotCol = t.Success
					statusLbl = u.T("common.running")
				}
				pill := ui.ButtonBase(c).
					Height(22).
					Padding(0, 6).
					Radius(5).
					Center().
					Cursor(ui.CursorPointer).
					Children(func() {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							statusDot(c, dotCol)
							ui.Text(c, statusLbl).FontSize(11).TextColor(t.TextMuted).NoWrap()
						})
					})
				pill.Draw(func(painter *ui.Painter, r ui.Rect) {
					if pill.Hovered() {
						painter.Fill(r, t.SurfaceHover, 5)
					}
				})
				if pill.Clicked() {
					u.navigateTo(PageCore)
				}
			})

		// 2. Clean Flat Sidebar Navigation
		ui.Column(c).Grow(1).FillWidth().Padding(8, 10).Gap(2).Children(func() {
			u.sidebarSectionHeader(c, pal, u.T("nav.section_monitor"))
			u.sidebarNavRow(c, pal, PageTrends, IconActivity, u.T("nav.trends"), "", false)
			u.sidebarNavRow(c, pal, PageExplorer, IconTrophy, u.T("nav.explorer"), "", false)
			u.sidebarNavRow(c, pal, PageFlow, IconGitFork, u.T("nav.flow"), "", false)
			u.sidebarNavRow(c, pal, PageRules, IconListChecks, u.T("nav.rules"), "", false)

			ui.Box(c).Height(10)

			u.sidebarSectionHeader(c, pal, u.T("nav.section_engine"))
			u.sidebarNavRow(c, pal, PageCore, IconCpu, u.T("nav.local_core"), "", false)
			u.sidebarNavRow(c, pal, PageBackends, IconServer, u.T("nav.backends"), "", false)

			ui.Box(c).Height(10)

			u.sidebarSectionHeader(c, pal, u.T("nav.section_system"))
			u.sidebarNavRow(c, pal, PageSettings, IconSettings, u.T("nav.settings"), "", u.UpdateState.Phase == updater.PhaseAvailable)
		})

		// 3. Bottom Dock: Proxy/TUN switches + Scope + WebUI/Theme/Language
		ui.Column(c).
			FillWidth().
			Padding(10, 12, 12, 12).
			Gap(8).
			Shrink(0).
			BorderWidth(1, 0, 0, 0).
			BorderColor(t.Border).
			Children(func() {
				if snap.Capabilities.SupportsSystemProxy {
					on := snap.ProxyEnabled
					ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Gap(8).Children(func() {
						icCol := t.TextMuted
						if on {
							icCol = t.Success
						}
						ui.Icon(c, IconGlobe).Size(13, 13).TextColor(icCol).Shrink(0)
						ui.Text(c, u.T("core.system_proxy")).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("...")
						if ui.Switch(c, &on).Label(u.T("core.system_proxy")).Changed() {
							go func() {
								res, err := u.App.Core.ToggleSystemProxy()
								if err != nil {
									u.App.NotifyErr(err.Error())
								} else if res {
									u.App.NotifyOK(u.T("toast.proxy_enabled"))
								} else {
									u.App.NotifyOK(u.T("toast.proxy_disabled"))
								}
								u.Invalidate()
							}()
						}
					})
				}

				tunOn := snap.TunEnabled != nil && *snap.TunEnabled
				tunIcon := IconShield
				if tunOn {
					tunIcon = IconShieldCheck
				}
				ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Gap(8).Children(func() {
					icCol := t.TextMuted
					if tunOn {
						icCol = t.Success
					}
					ui.Icon(c, tunIcon).Size(13, 13).TextColor(icCol).Shrink(0)
					ui.Text(c, u.T("core.tun_mode")).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("...")
					if ui.Switch(c, &tunOn).Label(u.T("core.tun_mode")).Changed() {
						go func() {
							res, err := u.App.Core.ToggleTun()
							if err != nil {
								u.App.NotifyErr(err.Error())
							} else if res {
								u.App.NotifyOK(u.T("toast.tun_enabled"))
							} else {
								u.App.NotifyOK(u.T("toast.tun_disabled"))
							}
							u.Invalidate()
						}()
					}
				})

				ui.Divider(c)

				u.renderBackendScopePopover(c, pal, isCompact)

				ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
					if flatBtn(c, IconExternalLink, u.T("common.open_webui_short"), false, false).Grow(1).MinWidth(0).Clicked() {
						u.OpenExternalWebUI()
					}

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
					if iconBtn(c, themeIcon, 28, false, t.Accent, u.T("settings.theme")+": "+u.T(themeLabelKey)).Clicked() {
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
					if iconBtn(c, IconLanguages, 28, false, t.Accent, u.T("settings.language")+": "+langLabel).Clicked() {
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
	})
}

func (u *AppUI) sidebarSectionHeader(c *ui.Context, pal theme.Palette, label string) {
	ui.Text(c, label).
		FontSize(10.5).
		FontWeight(600).
		TextColor(pal.TextDim).
		Padding(2, 8).
		NoWrap()
}

func (u *AppUI) sidebarNavRow(c *ui.Context, pal theme.Palette, page string, svg *ui.SVG, label, badge string, dotAlert bool) {
	t := c.Theme()
	active := u.ActivePage == page || (u.ActivePage == "" && page == PageTrends)
	btn := ui.ButtonBase(c).
		FillWidth().
		Height(30).
		Padding(0, 8).
		Radius(6).
		Cursor(ui.CursorPointer)

	btn.Draw(func(painter *ui.Painter, r ui.Rect) {
		if active {
			painter.Fill(r, t.SurfaceHover, 6)
		} else if btn.Pressed() {
			painter.Fill(r, t.SurfacePressed, 6)
		} else if btn.Hovered() {
			painter.Fill(r, t.SurfaceHover.Alpha(0.65), 6)
		}
	})

	icCol := t.TextMuted
	lblCol := t.TextMuted
	fw := 500
	if active {
		icCol = t.Accent
		lblCol = t.Text
		fw = 600
	} else if btn.Hovered() {
		lblCol = t.Text
	}

	btn.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, svg).Size(14, 14).TextColor(icCol).Shrink(0)
			ui.Text(c, label).Grow(1).MinWidth(0).FontSize(12.5).FontWeight(fw).TextColor(lblCol).SingleLine().Ellipsis("...")
			if badge != "" {
				ui.Text(c, badge).FontSize(11).FontFeatures("tnum").TextColor(pal.TextDim).NoWrap().Shrink(0)
			} else if dotAlert {
				statusDot(c, t.Accent)
			}
		})
	})

	if btn.Clicked() {
		u.navigateTo(page)
	}
}

func (u *AppUI) renderBackendScopeMenu(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	ui.Column(c).Width(220).Padding(6).Gap(4).Children(func() {
		ui.Text(c, u.T("common.backend_select_title")).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Padding(2, 6)

		if u.popoverItemRow(c, IconServer, u.T("common.all_backends"), ui.Color{}, u.SelectedBackendID == nil).Clicked() {
			u.SelectedBackendID = nil
			u.BackendPopoverOpen = false
			u.TriggerOverviewQuery(true, isCompact)
		}

		for _, st := range u.BackendStatuses {
			id := st.BackendID
			bDot := pal.TextDim
			if st.Connected {
				bDot = t.Success
			}
			sel := u.SelectedBackendID != nil && *u.SelectedBackendID == id
			if u.popoverItemRow(c, nil, st.Name, bDot, sel).Key(id).Clicked() {
				chosen := id
				u.SelectedBackendID = &chosen
				u.BackendPopoverOpen = false
				u.TriggerOverviewQuery(true, isCompact)
			}
		}

		ui.Divider(c).Margin(2, 0)
		if u.popoverItemRow(c, IconPlus, u.T("backend.manage"), ui.Color{}, false).Clicked() {
			u.BackendPopoverOpen = false
			u.navigateTo(PageBackends)
		}
	})
}

func (u *AppUI) renderBackendScopeMiniPopover(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	scopeName := u.T("common.all_backends")
	for _, st := range u.BackendStatuses {
		if u.SelectedBackendID != nil && st.BackendID == *u.SelectedBackendID {
			scopeName = st.Name
			break
		}
	}
	trigger := iconBtn(c, IconServer, 30, u.SelectedBackendID != nil, t.Accent, u.T("common.backend_select_title")+": "+scopeName)
	if trigger.Clicked() {
		u.BackendPopoverOpen = !u.BackendPopoverOpen
		if u.BackendPopoverOpen {
			u.RefreshBackendsAsync()
		}
	}
	ui.Popover(c, trigger, &u.BackendPopoverOpen, func() {
		u.renderBackendScopeMenu(c, pal, isCompact)
	})
}

func (u *AppUI) renderBackendScopePopover(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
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
	scopeDot := pal.TextDim
	if scopeConnected {
		scopeDot = t.Success
	}

	trigger := ui.ButtonBase(c).
		FillWidth().
		Height(28).
		Padding(0, 8).
		Radius(6).
		Border(1, t.Border).
		Cursor(ui.CursorPointer)
	trigger.Draw(func(painter *ui.Painter, r ui.Rect) {
		bg := t.Background
		if trigger.Pressed() {
			bg = t.SurfacePressed
		} else if trigger.Hovered() {
			bg = t.SurfaceHover
		}
		painter.Fill(r, bg, 6)
	})
	trigger.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(7).Children(func() {
			statusDot(c, scopeDot)
			ui.Text(c, scopeName).Grow(1).MinWidth(0).FontSize(12).FontWeight(500).TextColor(t.Text).SingleLine().Ellipsis("...")
			ui.Icon(c, IconChevronsUpDown).Size(12, 12).TextColor(t.TextMuted).Shrink(0)
		})
	})
	if trigger.Clicked() {
		u.BackendPopoverOpen = !u.BackendPopoverOpen
		if u.BackendPopoverOpen {
			u.RefreshBackendsAsync()
		}
	}

	ui.Popover(c, trigger, &u.BackendPopoverOpen, func() {
		u.renderBackendScopeMenu(c, pal, isCompact)
	})
}

func (u *AppUI) popoverItemRow(c *ui.Context, svg *ui.SVG, label string, dotColor ui.Color, selected bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).Radius(6).Cursor(ui.CursorPointer)
	b.Draw(func(painter *ui.Painter, r ui.Rect) {
		if b.Hovered() {
			painter.Fill(r, t.SurfaceHover, 6)
		} else if selected {
			painter.Fill(r, t.Accent.Alpha(0.10), 6)
		}
	})
	b.Children(func() {
		ui.Row(c).Fill().Gap(7).AlignItems(ui.Center).Children(func() {
			if svg != nil {
				ui.Icon(c, svg).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
			} else if dotColor.A > 0 {
				statusDot(c, dotColor)
			}
			ui.Text(c, label).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("...")
			if selected {
				ui.Icon(c, IconCheck).Size(13, 13).TextColor(t.Accent).Shrink(0)
			}
		})
	})
	return b
}

func (u *AppUI) pageTitle() string {
	switch u.ActivePage {
	case PageExplorer:
		return u.T("nav.explorer")
	case PageFlow:
		return u.T("nav.flow")
	case PageRules:
		return u.T("nav.rules")
	case PageCore:
		return u.T("nav.local_core")
	case PageBackends:
		return u.T("nav.backends")
	case PageSettings:
		return u.T("nav.settings")
	default:
		return u.T("nav.trends")
	}
}

func (u *AppUI) renderWorkspaceHeader(c *ui.Context, pal theme.Palette, wsW float32, isCompact bool) {
	t := c.Theme()
	bar := c.TitleBar()
	barH := float32(44)
	if bar.Height > barH {
		barH = bar.Height
	}
	rightPad := float32(16)
	if bar.Right > 0 {
		rightPad += bar.Right
	}

	ui.Row(c).
		FillWidth().
		Height(barH).
		Padding(0, rightPad, 0, 14).
		AlignItems(ui.Center).
		Gap(10).
		Shrink(0).
		DragWindow().
		Children(func() {
			if !isCompact {
				if iconBtn(c, IconSidebar, 28, false, t.Accent, "").Clicked() {
					u.SidebarCollapsed = !u.SidebarCollapsed
					cfg := u.App.Core.Config()
					cfg.Ui.SidebarCollapsed = u.SidebarCollapsed
					_ = u.App.Core.SaveConfig(cfg)
				}
			}

			ui.Text(c, u.pageTitle()).FontSize(15).FontWeight(600).TextColor(t.Text).NoWrap().Shrink(0)

			if u.isMonitorPage() && u.SelectedBackendID != nil {
				for _, st := range u.BackendStatuses {
					if st.BackendID == *u.SelectedBackendID {
						inlineTag(c, st.Name, t.TextMuted, t.Surface)
						break
					}
				}
			}

			ui.Spacer(c)

			u.renderHeaderContextualActions(c, pal, wsW, isCompact)
		})
}

func (u *AppUI) renderHeaderContextualActions(c *ui.Context, pal theme.Palette, wsW float32, isCompact bool) {
	t := c.Theme()
	switch {
	case u.isMonitorPage():
		if wsW >= 880 {
			u.renderMonitorHeaderFilters(c, pal, wsW, isCompact)
		} else {
			if iconBtn(c, IconRotateCw, 28, false, t.Accent, u.T("common.refresh")).Clicked() {
				if u.ActivePage == PageRules {
					u.syncRulesManual(isCompact)
				} else {
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		}
	case u.ActivePage == PageCore:
		snap := u.CoreSnap
		if !snap.Running {
			if ui.PrimaryButton(c, u.T("core.start")).Cursor(ui.CursorPointer).Clicked() {
				go func() {
					if err := u.App.Core.StartCore(); err != nil {
						u.App.NotifyErr(err.Error())
					} else {
						u.App.NotifyOK(u.T("toast.core_started"))
					}
					u.Invalidate()
				}()
			}
		} else {
			if flatBtn(c, IconRotateCw, u.T("core.restart"), false, false).Clicked() {
				go func() {
					if err := u.App.Core.RestartCore(); err != nil {
						u.App.NotifyErr(err.Error())
					} else {
						u.App.NotifyOK(u.T("toast.core_restarted"))
					}
					u.Invalidate()
				}()
			}
			if flatBtn(c, IconSquare, u.T("core.stop"), false, true).Clicked() {
				go func() {
					if err := u.App.Core.StopCore(true); err != nil {
						u.App.NotifyErr(err.Error())
					} else {
						u.App.NotifyOK(u.T("toast.core_stopped"))
					}
					u.Invalidate()
				}()
			}
		}
	case u.ActivePage == PageBackends:
		if ui.PrimaryButton(c, "+ "+u.T("backend.add_btn")).Cursor(ui.CursorPointer).Clicked() {
			u.AddBackendOpen = !u.AddBackendOpen
		}
	case u.ActivePage == PageSettings:
		ui.Text(c, "v"+config.AppVersion).FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
		if u.UpdateState.Phase == updater.PhaseAvailable && u.UpdateState.Release != nil && u.UpdateState.Release.Version != "" {
			inlineTag(c, u.UpdateState.Release.Version, t.Success, t.Success.Alpha(0.14))
		}
	}
}
