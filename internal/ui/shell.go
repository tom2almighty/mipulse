package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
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

func (u *AppUI) toggleSidebarAction() {
	next := !u.SidebarCollapsedSig.Peek()
	u.SidebarCollapsed = next
	u.SidebarCollapsedSig.Set(next)
	cfg := u.App.Core.Config()
	cfg.Ui.SidebarCollapsed = next
	_ = u.App.Core.SaveConfig(cfg)
}

func (u *AppUI) Render() {
	c := ui.Current()
	sizeReader := c.Size()

	isCompactMemo := ui.NewMemo(func() bool {
		return sizeReader.Get().Width < 780
	})
	wsWideMemo := ui.NewMemo(func() bool {
		w := sizeReader.Get().Width
		isCompact := w < 780
		return u.workspaceWidth(w, isCompact) >= 880
	})

	// Subscribe only to appearance changes & system preferences, comparing by Key
	// so tab/filter interactions never trigger redundant full-window SetTheme calls.
	palMemo := ui.NewMemoFunc(func() theme.Palette {
		u.ThemeRev.Get()
		_ = c.Preferences()
		cfg := u.App.Core.Config()
		return theme.Resolve(cfg.Ui)
	}, func(a, b theme.Palette) bool {
		return a.Key == b.Key
	})
	u.PalMemo = palMemo

	// Global desktop keyboard shortcuts
	ui.Shortcut(ui.Cmd, ui.Key1, func() { u.navigateTo(PageTrends) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() { u.navigateTo(PageExplorer) })
	ui.Shortcut(ui.Cmd, ui.Key3, func() { u.navigateTo(PageFlow) })
	ui.Shortcut(ui.Cmd, ui.Key4, func() { u.navigateTo(PageRules) })
	ui.Shortcut(ui.Cmd, ui.Key5, func() { u.navigateTo(PageCore) })
	ui.Shortcut(ui.Cmd, ui.Key6, func() { u.navigateTo(PageBackends) })
	ui.Shortcut(ui.Cmd, ui.Key7, func() { u.navigateTo(PageSettings) })
	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if !isCompactMemo.Peek() {
			u.toggleSidebarAction()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		isCompact := isCompactMemo.Peek()
		if u.ActivePage == PageRules {
			u.syncRulesManual(isCompact)
		} else if u.isMonitorPage() {
			u.TriggerOverviewQuery(true, isCompact)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyT, func() {
		u.RuleTestModalOpen.Set(!u.RuleTestModalOpen.Peek())
	})
	focusActiveSearch := func() {
		switch u.ActivePage {
		case PageExplorer:
			u.ExplorerSearchEl.Focus()
		case PageRules:
			if u.RulesSubTabSig.Peek() == 1 {
				u.MatchSearchEl.Focus()
			} else {
				u.RulesSearchEl.Focus()
			}
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyK, focusActiveSearch)
	ui.Shortcut(0, ui.KeySlash, focusActiveSearch)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if u.RuleTestModalOpen.Peek() || u.ConfirmModalOpen.Peek() || u.ThemeImportOpen.Peek() || u.BackendPopoverOpen.Peek() || u.CustomRangeOpen.Peek() {
			return
		}
		if u.ActivePage == PageExplorer && u.SelectedEntity != "" {
			u.setSelectedEntity("")
			u.bumpUI()
		} else if u.ActivePage == PageRules && u.SelectedRuleKey != "" {
			u.setSelectedRuleKey("")
			u.RuleTrendHoverIdx.Set(-1)
			u.bumpUI()
		}
	})

	// Sync MyGo locale on UIRev changes.
	ui.Effect(func() {
		u.UIRev.Get()
		u.SyncMyGoLocale()
	})

	// Sync MyGo theme scoped to this window's ui.Context so reopening a closed window always applies the active theme.
	var appliedThemeKey *theme.Key
	ui.Effect(func() {
		pal := palMemo.Get()
		if appliedThemeKey == nil || *appliedThemeKey != pal.Key {
			cfg := u.App.Core.Config()
			theme.SyncSource(cfg.Ui.Theme)
			c.SetTheme(pal.UI)
			k := pal.Key
			appliedThemeKey = &k
		}
	})

	// Drain queued toast notifications on any fast or UI tick.
	ui.Effect(func() {
		u.FastRev.Get()
		u.UIRev.Get()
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
	})

	// Trigger monitor queries on page/filter/fast tick changes.
	ui.Effect(func() {
		u.FastRev.Get()
		u.UIRev.Get()
		u.ActivePageSig.Get()
		isCompact := isCompactMemo.Get()
		if u.isMonitorPage() {
			u.TriggerOverviewQuery(false, isCompact)
		}
	})

	c.Root().Style(s.Background(func() s.Color {
		return palMemo.Get().SidebarBg
	}))

	collapsedMemo := ui.NewMemo(func() bool {
		return u.SidebarCollapsedSig.Get() || isCompactMemo.Get()
	})
	showAnim := ui.AnimateTo(func() float32 {
		return b2f(!collapsedMemo.Get())
	}, ui.Animation{Duration: 180 * time.Millisecond})

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		// Animated sidebar container
		ui.Box().Style(
			s.Width(func() s.Length {
				w := theme.SidebarCompactWidth + (theme.SidebarExpandedWidth-theme.SidebarCompactWidth)*showAnim.Get()
				return s.Px(w)
			}),
			s.Height(s.Fill),
			s.NoShrink(true),
			s.Overflow(s.Clip),
			s.Background(func() s.Color {
				return palMemo.Get().SidebarBg
			}),
		).Children(func() {
			ui.Show(func() bool { return showAnim.Get() < 0.5 }, func() {
				u.renderMiniIconRail(isCompactMemo)
			}, func() {
				u.renderCalmSidebar(isCompactMemo)
			})
		})

		ui.Divider()

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
			u.renderWorkspaceHeader(isCompactMemo, wsWideMemo)
			ui.Divider()

			ui.Show(func() bool {
				u.ActivePageSig.Get()
				return u.isMonitorPage() && !wsWideMemo.Get()
			}, func() {
				u.renderMonitorSubToolbar(isCompactMemo)
				ui.Divider()
			})

			ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				ui.DynamicOn(u.ActivePageSig.Get, func(page string) {
					switch page {
					case PageExplorer:
						u.renderExplorerPage(palMemo, sizeReader, isCompactMemo)
					case PageFlow:
						u.renderFlowPage(palMemo, sizeReader, isCompactMemo)
					case PageRules:
						u.renderRulesPage(palMemo, sizeReader, isCompactMemo)
					case PageCore:
						u.renderCorePage(isCompactMemo)
					case PageBackends:
						u.renderBackendsPage(isCompactMemo)
					case PageSettings:
						u.renderSettingsPage(palMemo, sizeReader, isCompactMemo)
					default:
						u.renderTrendsPage(palMemo, sizeReader, isCompactMemo)
					}
				})
			})
		})
	})

	// Global rule matcher modal so Ctrl+T and Explorer context menu work from any page.
	u.renderRuleTesterModal(sizeReader)
}

func (u *AppUI) renderMiniIconRail(isCompactMemo *ui.Memo[bool]) {
	c := ui.Current()
	barReader := c.TitleBar()

	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				topPad := float32(0)
				if barReader.Get().Left > 0 {
					topPad = 32
				}
				return s.Padding(topPad, 0, 10, 0)
			}),
		).
		Children(func() {
			// 1. 44px Draggable Logo Header
			ui.Box().Style(s.Width(s.Fill), s.Height(theme.TitleBarHeight), s.Align(s.Center), s.Justify(s.Center)).DragWindow().Children(func() {
				b := ui.ButtonBase().
					Style(
						s.Width(32),
						s.Height(32),
						s.HitSlop(4),
						s.Radius(func() float32 { return u.pal().Radius }),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					).
					Tooltip(func() string {
						u.FastRev.Get()
						u.UIRev.Get()
						if u.CoreSnap.Running {
							return "mipulse · " + u.T("common.running")
						}
						return "mipulse · " + u.T("common.stopped")
					})
				b.Children(func() {
					ui.Image(IconLogo).Style(s.Width(19), s.Height(19))
				})
				b.OnClick(func() {
					u.navigateTo(PageTrends)
				})
			})

			// 2. Navigation Icons
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 0), s.Gap(4)).Children(func() {
				u.railMiniItem(PageTrends, IconActivity, "nav.trends", nil)
				u.railMiniItem(PageExplorer, IconTrophy, "nav.explorer", nil)
				u.railMiniItem(PageFlow, IconGitFork, "nav.flow", nil)
				u.railMiniItem(PageRules, IconListChecks, "nav.rules", nil)

				ui.Box().Style(s.Width(20), s.Height(1), s.Background(s.Palette.Border), s.Margin(4, 0))

				u.railMiniItem(PageCore, IconCpu, "nav.local_core", nil)
				u.railMiniItem(PageBackends, IconServer, "nav.backends", nil)

				ui.Spacer()

				u.railMiniItem(PageSettings, IconSettings, "nav.settings", func() bool {
					u.FastRev.Get()
					return u.UpdateState.Phase == updater.PhaseAvailable
				})
			})

			// 3. Compact Bottom Utility Icons
			ui.Column().
				Style(
					s.Width(s.Fill),
					s.Padding(8, 0, 0, 0),
					s.Gap(4),
					s.Align(s.Center),
					s.NoShrink(true),
					s.BorderColor(s.Palette.Border),
					s.BorderWidth(1, 0, 0, 0),
				).
				Children(func() {
					ui.Show(func() bool {
						u.FastRev.Get()
						return u.CoreSnap.Capabilities.SupportsSystemProxy
					}, func() {
						u.reactiveIconBtn(
							func() *ui.SVG { return IconGlobe },
							30,
							func() bool { return u.SysProxySwitch.Get() },
							s.Palette.Success,
							func() string { u.UIRev.Get(); return u.T("core.system_proxy") },
						).OnClick(func() {
							u.toggleSystemProxyAction()
						})
					})

					u.reactiveIconBtn(
						func() *ui.SVG {
							if u.TunSwitch.Get() {
								return IconShieldCheck
							}
							return IconShield
						},
						30,
						func() bool { return u.TunSwitch.Get() },
						s.Palette.Success,
						func() string { u.UIRev.Get(); return u.T("core.tun_mode") },
					).OnClick(func() {
						u.toggleTunAction()
					})

					u.renderBackendScopeMiniPopover(isCompactMemo)

					u.reactiveIconBtn(
						func() *ui.SVG { return IconExternalLink },
						30,
						nil,
						s.Palette.Accent,
						func() string { u.UIRev.Get(); return u.T("core.open_webui") },
					).OnClick(func() {
						u.OpenExternalWebUI()
					})

					u.reactiveIconBtn(
						func() *ui.SVG {
							u.ThemeRev.Get()
							switch u.App.Core.Config().Ui.Theme {
							case config.ThemeLight:
								return IconSun
							case config.ThemeDark:
								return IconMoon
							default:
								return IconMonitor
							}
						},
						30,
						nil,
						s.Palette.Accent,
						func() string {
							u.ThemeRev.Get()
							u.UIRev.Get()
							key := "settings.theme_system"
							switch u.App.Core.Config().Ui.Theme {
							case config.ThemeLight:
								key = "settings.theme_light"
							case config.ThemeDark:
								key = "settings.theme_dark"
							}
							return u.T("settings.theme") + ": " + u.T(key)
						},
					).OnClick(func() {
						u.cycleThemeAction()
					})

					u.reactiveIconBtn(
						func() *ui.SVG { return IconLanguages },
						30,
						nil,
						s.Palette.Accent,
						func() string {
							u.UIRev.Get()
							langLabel := "English"
							if strings.HasPrefix(u.Locale(), "zh") {
								langLabel = "简体中文"
							}
							return u.T("settings.language") + ": " + langLabel
						},
					).OnClick(func() {
						u.toggleLanguageAction()
					})
				})
		})
}

func (u *AppUI) toggleSystemProxyAction() {
	if u.PreviewMode {
		next := !u.CoreSnap.ProxyEnabled
		u.CoreSnap.ProxyEnabled = next
		u.SysProxySwitch.Set(next)
		if next {
			u.App.NotifyOK(u.T("toast.proxy_enabled"))
		} else {
			u.App.NotifyOK(u.T("toast.proxy_disabled"))
		}
		u.bumpFast()
		return
	}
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

func (u *AppUI) toggleTunAction() {
	if u.PreviewMode {
		cur := u.CoreSnap.TunEnabled != nil && *u.CoreSnap.TunEnabled
		next := !cur
		u.CoreSnap.TunEnabled = &next
		u.TunSwitch.Set(next)
		if next {
			u.App.NotifyOK(u.T("toast.tun_enabled"))
		} else {
			u.App.NotifyOK(u.T("toast.tun_disabled"))
		}
		u.bumpFast()
		return
	}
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

func (u *AppUI) cycleThemeAction() {
	next := u.App.Core.Config()
	switch next.Ui.Theme {
	case config.ThemeSystem:
		next.Ui.Theme = config.ThemeLight
	case config.ThemeLight:
		next.Ui.Theme = config.ThemeDark
	default:
		next.Ui.Theme = config.ThemeSystem
	}
	_ = u.App.Core.SaveConfig(next)
	theme.SyncSource(next.Ui.Theme)
	u.bumpTheme()
}

func (u *AppUI) toggleLanguageAction() {
	next := u.App.Core.Config()
	if strings.HasPrefix(u.Locale(), "zh") {
		next.Ui.Language = config.LangEnUS
	} else {
		next.Ui.Language = config.LangZhCN
	}
	_ = u.App.Core.SaveConfig(next)
	u.bumpUI()
}

func (u *AppUI) reactiveIconBtn(svg func() *ui.SVG, size float32, active func() bool, activeColor s.Color, tooltip func() string) ui.Element {
	isActive := func() bool {
		if active == nil {
			return false
		}
		return active()
	}
	b := ui.ButtonBase().
		Style(
			s.Width(size),
			s.Height(size),
			s.HitSlop(4),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.BorderWidth(1),
			s.Radius(func() float32 { return u.pal().Radius }),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.Dynamic(func() s.Attr {
				if isActive() {
					return s.Of(
						s.Background(activeColor.Alpha(0.12)),
						s.BorderColor(activeColor.Alpha(0.40)),
					)
				}
				return s.Of(
					s.Background(s.Transparent),
					s.BorderColor(s.Transparent),
				)
			}),
		)
	if tooltip != nil {
		b.Tooltip(tooltip)
	}
	b.Checked(isActive)
	b.Children(func() {
		ui.Icon(svg).Style(
			s.Width(14),
			s.Height(14),
			s.NoShrink(true),
			s.TextColor(func() s.Color {
				if isActive() {
					return activeColor
				}
				return s.Palette.TextMuted
			}),
		)
	})
	return b
}

func (u *AppUI) railMiniItem(page string, svg *ui.SVG, tipKey string, showDot func() bool) {
	isActive := func() bool {
		cur := u.ActivePageSig.Get()
		return cur == page || (cur == "" && page == PageTrends)
	}
	b := ui.ButtonBase().
		Style(
			s.Width(36),
			s.Height(34),
			s.HitSlop(3),
			s.Radius(func() float32 { return u.pal().Radius }),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.Dynamic(func() s.Attr {
				pal := u.pal()
				if isActive() {
					return s.Of(s.Background(pal.SidebarAccent), s.TextColor(pal.SidebarAccentFg))
				}
				return s.Of(s.Background(s.Transparent), s.TextColor(pal.SidebarFg.Alpha(0.72)))
			}),
		).
		Tooltip(func() string { u.UIRev.Get(); return u.T(tipKey) })

	b.Draw(func(painter *ui.Painter, r ui.Rect) {
		if ui.Untrack(isActive) {
			painter.Fill(ui.Rect{X: r.X + 1.5, Y: r.Y + 7, W: 2.5, H: r.H - 14}, s.Palette.Accent, 1.25)
		}
		if showDot != nil && ui.Untrack(showDot) {
			painter.Fill(ui.Rect{X: r.X + r.W - 8, Y: r.Y + 5, W: 5, H: 5}, s.Palette.Accent, 2.5)
		}
	})
	ui.Effect(func() {
		_ = isActive()
		if showDot != nil {
			_ = showDot()
		}
		b.Repaint()
	})

	b.Children(func() {
		ui.Icon(svg).Style(s.Width(16), s.Height(16))
	})
	b.OnClick(func() {
		u.navigateTo(page)
	})
}

func (u *AppUI) renderCalmSidebar(isCompactMemo *ui.Memo[bool]) {
	c := ui.Current()
	barReader := c.TitleBar()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 1. 44px Draggable Brand Header
		ui.Row().
			Style(
				s.Width(s.Fill),
				s.Height(theme.TitleBarHeight),
				s.Align(s.Center),
				s.Gap(8),
				s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					leftPad := float32(14)
					if bar := barReader.Get(); bar.Left > 0 {
						leftPad += bar.Left
					}
					return s.Padding(0, 12, 0, leftPad)
				}),
			).
			DragWindow().
			Children(func() {
				ui.Image(IconLogo).Style(s.Width(18), s.Height(18), s.NoShrink(true))
				ui.Text("mipulse").Style(s.FontSize(theme.TextMD), s.FontWeight(700), s.TextColor(s.Palette.Text), s.NoWrap(true))
				ui.Spacer()

				pill := ui.ButtonBase().
					Style(
						s.Height(22),
						s.Padding(0, 7),
						s.Radius(func() float32 { return u.pal().Radius }),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border.Alpha(0.75)),
						s.Background(func() s.Color { return u.pal().CardBg.Alpha(0.75) }),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					).
					Children(func() {
						ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Box().Style(
								s.Width(6),
								s.Height(6),
								s.Radius(3),
								s.NoShrink(true),
								s.Background(func() s.Color {
									u.FastRev.Get()
									if u.CoreSnap.Running {
										return s.Palette.Success
									}
									return u.pal().TextDim
								}),
							)
							ui.Text(func() string {
								u.FastRev.Get()
								u.UIRev.Get()
								if u.CoreSnap.Running {
									return u.T("common.running")
								}
								return u.T("common.stopped")
							}).Style(s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						})
					})
				pill.OnClick(func() {
					u.navigateTo(PageCore)
				})
			})

		// 2. Clean Flat Sidebar Navigation
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(8, 10), s.Gap(2)).Children(func() {
			u.sidebarSectionHeader("nav.section_monitor")
			u.sidebarNavRow(PageTrends, IconActivity, "nav.trends", nil)
			u.sidebarNavRow(PageExplorer, IconTrophy, "nav.explorer", nil)
			u.sidebarNavRow(PageFlow, IconGitFork, "nav.flow", nil)
			u.sidebarNavRow(PageRules, IconListChecks, "nav.rules", nil)

			ui.Box().Style(s.Height(10))

			u.sidebarSectionHeader("nav.section_engine")
			u.sidebarNavRow(PageCore, IconCpu, "nav.local_core", nil)
			u.sidebarNavRow(PageBackends, IconServer, "nav.backends", nil)

			ui.Box().Style(s.Height(10))

			u.sidebarSectionHeader("nav.section_system")
			u.sidebarNavRow(PageSettings, IconSettings, "nav.settings", func() bool {
				u.FastRev.Get()
				return u.UpdateState.Phase == updater.PhaseAvailable
			})
		})

		// 3. Bottom Dock: Proxy/TUN switches + Scope + WebUI/Theme/Language
		ui.Column().
			Style(
				s.Width(s.Fill),
				s.Padding(10, 12, 12, 12),
				s.Gap(8),
				s.NoShrink(true),
				s.BorderColor(s.Palette.Border),
				s.BorderWidth(1, 0, 0, 0),
			).
			Children(func() {
				ui.Show(func() bool {
					u.FastRev.Get()
					return u.CoreSnap.Capabilities.SupportsSystemProxy
				}, func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(theme.ControlSM), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(IconGlobe).Style(
							s.Width(13),
							s.Height(13),
							s.NoShrink(true),
							s.TextColor(func() s.Color {
								if u.SysProxySwitch.Get() {
									return s.Palette.Success
								}
								return s.Palette.TextMuted
							}),
						)
						ui.Text(func() string { u.UIRev.Get(); return u.T("core.system_proxy") }).
							Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextSM), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
						ui.Switch(u.SysProxySwitch, "").
							Label(func() string { u.UIRev.Get(); return u.T("core.system_proxy") }).
							OnChange(func() {
								u.toggleSystemProxyAction()
							})
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Height(theme.ControlSM), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(func() *ui.SVG {
						if u.TunSwitch.Get() {
							return IconShieldCheck
						}
						return IconShield
					}).Style(
						s.Width(13),
						s.Height(13),
						s.NoShrink(true),
						s.TextColor(func() s.Color {
							if u.TunSwitch.Get() {
								return s.Palette.Success
							}
							return s.Palette.TextMuted
						}),
					)
					ui.Text(func() string { u.UIRev.Get(); return u.T("core.tun_mode") }).
						Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextSM), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
					ui.Switch(u.TunSwitch, "").
						Label(func() string { u.UIRev.Get(); return u.T("core.tun_mode") }).
						OnChange(func() {
							u.toggleTunAction()
						})
				})

				ui.Divider()

				u.renderBackendScopePopover(isCompactMemo)

				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
					btn := ui.ButtonBase().
						Style(
							s.Grow(1),
							s.MinWidth(0),
							s.Height(func() s.Length { return s.Px(u.pal().ControlH) }),
							s.Padding(0, 10),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Background(func() s.Color { return u.pal().CardBg }),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Pressed(s.Background(s.Palette.SurfacePressed)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
							s.Radius(func() float32 { return u.pal().Radius }),
						)
					btn.Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(IconExternalLink).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Text), s.NoShrink(true))
							ui.Text(func() string { u.UIRev.Get(); return u.T("common.open_webui_short") }).
								Style(s.FontSize(theme.TextSM), s.FontWeight(500), s.TextColor(s.Palette.Text), s.NoWrap(true))
						})
					})
					btn.OnClick(func() {
						u.OpenExternalWebUI()
					})

					u.reactiveIconBtn(
						func() *ui.SVG {
							u.ThemeRev.Get()
							switch u.App.Core.Config().Ui.Theme {
							case config.ThemeLight:
								return IconSun
							case config.ThemeDark:
								return IconMoon
							default:
								return IconMonitor
							}
						},
						theme.ControlMD,
						nil,
						s.Palette.Accent,
						func() string {
							u.ThemeRev.Get()
							u.UIRev.Get()
							key := "settings.theme_system"
							switch u.App.Core.Config().Ui.Theme {
							case config.ThemeLight:
								key = "settings.theme_light"
							case config.ThemeDark:
								key = "settings.theme_dark"
							}
							return u.T("settings.theme") + ": " + u.T(key)
						},
					).OnClick(func() {
						u.cycleThemeAction()
					})

					u.reactiveIconBtn(
						func() *ui.SVG { return IconLanguages },
						theme.ControlMD,
						nil,
						s.Palette.Accent,
						func() string {
							u.UIRev.Get()
							langLabel := "English"
							if strings.HasPrefix(u.Locale(), "zh") {
								langLabel = "简体中文"
							}
							return u.T("settings.language") + ": " + langLabel
						},
					).OnClick(func() {
						u.toggleLanguageAction()
					})
				})
			})
	})
}

func (u *AppUI) sidebarSectionHeader(labelKey string) {
	ui.Text(func() string { u.UIRev.Get(); return u.T(labelKey) }).
		Style(
			s.FontSize(theme.TextXS),
			s.FontWeight(600),
			s.TextColor(func() s.Color { return u.pal().TextDim }),
			s.Padding(2, 10),
			s.NoWrap(true),
		)
}

func (u *AppUI) sidebarNavRow(page string, svg *ui.SVG, labelKey string, dotAlert func() bool) {
	isActive := func() bool {
		cur := u.ActivePageSig.Get()
		return cur == page || (cur == "" && page == PageTrends)
	}
	btn := ui.ButtonBase().
		Style(
			s.Width(s.Fill),
			s.Height(31),
			s.Padding(0, 10),
			s.Radius(func() float32 { return u.pal().Radius }),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.Dynamic(func() s.Attr {
				if isActive() {
					return s.Background(u.pal().SidebarAccent)
				}
				return s.Background(s.Transparent)
			}),
		)

	btn.Draw(func(painter *ui.Painter, r ui.Rect) {
		if ui.Untrack(isActive) {
			painter.Fill(ui.Rect{X: r.X + 1.5, Y: r.Y + 6, W: 2.5, H: r.H - 12}, s.Palette.Accent, 1.25)
		}
	})
	ui.Effect(func() {
		_ = isActive()
		btn.Repaint()
	})

	btn.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(svg).Style(
				s.Width(14),
				s.Height(14),
				s.NoShrink(true),
				s.TextColor(func() s.Color {
					pal := u.pal()
					if isActive() {
						return pal.SidebarAccentFg
					}
					return pal.SidebarFg.Alpha(0.70)
				}),
			)
			ui.Text(func() string { u.UIRev.Get(); return u.T(labelKey) }).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.FontSize(theme.TextBase),
				s.SingleLine(true),
				s.Ellipsis("..."),
				s.Dynamic(func() s.Attr {
					pal := u.pal()
					if isActive() {
						return s.Of(s.FontWeight(600), s.TextColor(pal.SidebarAccentFg))
					}
					return s.Of(s.FontWeight(500), s.TextColor(pal.SidebarFg.Alpha(0.80)))
				}),
			)
			if dotAlert != nil {
				ui.Show(dotAlert, func() {
					statusDot(s.Palette.Accent)
				})
			}
		})
	})

	btn.OnClick(func() {
		u.navigateTo(page)
	})
}

func (u *AppUI) renderBackendScopeMenu(isCompactMemo *ui.Memo[bool]) {
	ui.Column().Style(s.Width(224), s.Padding(6), s.Gap(4)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("common.backend_select_title") }).
			Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(2, 6))

		ui.Dynamic(func() {
			u.UIRev.Get()
			u.FastRev.Get()
			u.DataRev.Get()
			isCompact := isCompactMemo.Get()
			pal := u.pal()

			u.popoverItemRow(IconServer, u.T("common.all_backends"), s.Color{}, u.SelectedBackendID == nil).OnClick(func() {
				u.SelectedBackendID = nil
				u.BackendPopoverOpen.Set(false)
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})

			for _, st := range u.BackendStatuses {
				id := st.BackendID
				bDot := pal.TextDim
				if st.Connected {
					bDot = s.Palette.Success
				}
				sel := u.SelectedBackendID != nil && *u.SelectedBackendID == id
				u.popoverItemRow(nil, st.Name, bDot, sel).Key(id).OnClick(func() {
					chosen := id
					u.SelectedBackendID = &chosen
					u.BackendPopoverOpen.Set(false)
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}

			ui.Divider().Style(s.Margin(2, 0))
			u.popoverItemRow(IconPlus, u.T("backend.manage"), s.Color{}, false).OnClick(func() {
				u.BackendPopoverOpen.Set(false)
				u.navigateTo(PageBackends)
			})
		})
	})
}

func (u *AppUI) renderBackendScopeMiniPopover(isCompactMemo *ui.Memo[bool]) {
	trigger := u.reactiveIconBtn(
		func() *ui.SVG { return IconServer },
		30,
		func() bool { u.UIRev.Get(); return u.SelectedBackendID != nil },
		s.Palette.Accent,
		func() string {
			u.UIRev.Get()
			u.FastRev.Get()
			scopeName := u.T("common.all_backends")
			for _, st := range u.BackendStatuses {
				if u.SelectedBackendID != nil && st.BackendID == *u.SelectedBackendID {
					scopeName = st.Name
					break
				}
			}
			return u.T("common.backend_select_title") + ": " + scopeName
		},
	)
	trigger.OnClick(func() {
		next := !u.BackendPopoverOpen.Peek()
		u.BackendPopoverOpen.Set(next)
		if next {
			u.RefreshBackendsAsync()
		}
	})
	ui.Popover(trigger, u.BackendPopoverOpen, func(panel ui.Element) {
		panel.Style(s.Background(func() s.Color { return u.pal().PopoverBg }), s.BorderColor(s.Palette.BorderStrong), s.Shadow(theme.ShadowMD))
		u.renderBackendScopeMenu(isCompactMemo)
	})
}

func (u *AppUI) renderBackendScopePopover(isCompactMemo *ui.Memo[bool]) {
	trigger := ui.ButtonBase().
		Style(
			s.Width(s.Fill),
			s.Height(func() s.Length { return s.Px(u.pal().ControlH) }),
			s.Padding(0, 8),
			s.Radius(func() float32 { return u.pal().Radius }),
			s.Background(func() s.Color { return u.pal().CardBg }),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Cursor(s.CursorPointer),
		)
	trigger.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Box().Style(
				s.Width(6.5),
				s.Height(6.5),
				s.Radius(4),
				s.NoShrink(true),
				s.Background(func() s.Color {
					u.FastRev.Get()
					u.UIRev.Get()
					connected := false
					for _, st := range u.BackendStatuses {
						if u.SelectedBackendID == nil {
							if st.Connected {
								connected = true
							}
						} else if st.BackendID == *u.SelectedBackendID {
							connected = st.Connected
						}
					}
					if connected {
						return s.Palette.Success
					}
					return u.pal().TextDim
				}),
			)
			ui.Text(func() string {
				u.FastRev.Get()
				u.UIRev.Get()
				scopeName := u.T("common.all_backends")
				for _, st := range u.BackendStatuses {
					if u.SelectedBackendID != nil && st.BackendID == *u.SelectedBackendID {
						scopeName = st.Name
						break
					}
				}
				return scopeName
			}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextSM), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
			ui.Icon(IconChevronsUpDown).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		})
	})
	trigger.OnClick(func() {
		next := !u.BackendPopoverOpen.Peek()
		u.BackendPopoverOpen.Set(next)
		if next {
			u.RefreshBackendsAsync()
		}
	})

	ui.Popover(trigger, u.BackendPopoverOpen, func(panel ui.Element) {
		panel.Style(s.Background(func() s.Color { return u.pal().PopoverBg }), s.BorderColor(s.Palette.BorderStrong), s.Shadow(theme.ShadowMD))
		u.renderBackendScopeMenu(isCompactMemo)
	})
}

func (u *AppUI) popoverItemRow(svg *ui.SVG, label string, dotColor s.Color, selected bool) ui.Element {
	attrs := []s.Attr{
		s.Width(s.Fill),
		s.Height(theme.ControlMD),
		s.Padding(0, 8),
		s.Radius(func() float32 { return u.pal().Radius }),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	}
	if selected {
		attrs = append(attrs, s.Background(s.Palette.Accent.Alpha(0.10)))
	}
	b := ui.ButtonBase().Style(attrs...)
	b.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
			if svg != nil {
				ui.Icon(svg).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			} else if dotColor.A > 0 {
				statusDot(dotColor)
			}
			ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextSM), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
			if selected {
				ui.Icon(IconCheck).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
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

func (u *AppUI) renderWorkspaceHeader(
	isCompactMemo *ui.Memo[bool],
	wsWideMemo *ui.Memo[bool],
) {
	c := ui.Current()
	barReader := c.TitleBar()

	ui.Row().
		Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(10),
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				bar := barReader.Get()
				barH := theme.TitleBarHeight
				if bar.Height > barH {
					barH = bar.Height
				}
				rightPad := float32(16)
				if bar.Right > 0 {
					rightPad += bar.Right
				}
				return s.Of(s.Height(barH), s.Padding(0, rightPad, 0, 14))
			}),
		).
		DragWindow().
		Children(func() {
			ui.Show(func() bool { return !isCompactMemo.Get() }, func() {
				u.iconBtn(IconSidebar, theme.ControlMD, false, s.Palette.Accent, "").OnClick(func() {
					u.toggleSidebarAction()
				})
			})

			ui.Text(func() string {
				u.ActivePageSig.Get()
				u.UIRev.Get()
				return u.pageTitle()
			}).Style(s.FontSize(theme.TextMD), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoWrap(true), s.NoShrink(true))

			if u.PreviewMode {
				monoTag("PREVIEW", s.Palette.Warning, s.Palette.Warning.Alpha(0.14), 0)
			}

			ui.Dynamic(func() {
				u.ActivePageSig.Get()
				u.UIRev.Get()
				u.FastRev.Get()
				if u.isMonitorPage() && u.SelectedBackendID != nil {
					for _, st := range u.BackendStatuses {
						if st.BackendID == *u.SelectedBackendID {
							inlineTag(st.Name, s.Palette.TextMuted, s.Palette.Surface)
							break
						}
					}
				}
			})

			ui.Spacer()

			u.renderHeaderContextualActions(isCompactMemo, wsWideMemo)
		})
}

type headerActionsKey struct {
	page   string
	wsWide bool
	locale string
}

func (u *AppUI) renderHeaderContextualActions(
	isCompactMemo *ui.Memo[bool],
	wsWideMemo *ui.Memo[bool],
) {
	ui.DynamicOn(func() headerActionsKey {
		u.UIRev.Get()
		return headerActionsKey{
			page:   u.ActivePageSig.Get(),
			wsWide: wsWideMemo.Get(),
			locale: u.Locale(),
		}
	}, func(k headerActionsKey) {
		switch k.page {
		case PageTrends, PageExplorer, PageFlow, PageRules, "":
			if k.wsWide {
				u.renderMonitorHeaderFilters(isCompactMemo)
			} else {
				u.iconBtn(IconRotateCw, theme.ControlMD, false, s.Palette.Accent, u.T("common.refresh")).OnClick(func() {
					isCompact := isCompactMemo.Peek()
					if u.ActivePage == PageRules {
						u.syncRulesManual(isCompact)
					} else {
						u.TriggerOverviewQuery(true, isCompact)
					}
				})
			}
		case PageCore:
			ui.Show(func() bool {
				u.FastRev.Get()
				return !u.CoreSnap.Running
			}, func() {
				u.shBtn(BtnPrimary, IconPlay, u.T("core.start")).OnClick(func() {
					if u.PreviewMode {
						u.CoreSnap.Running = true
						u.App.NotifyOK(u.T("toast.core_started"))
						u.bumpFast()
						return
					}
					go func() {
						if err := u.App.Core.StartCore(); err != nil {
							u.App.NotifyErr(err.Error())
						} else {
							u.App.NotifyOK(u.T("toast.core_started"))
						}
						u.Invalidate()
					}()
				})
			}, func() {
				ui.Row().Style(s.Gap(theme.Space2), s.Align(s.Center)).Children(func() {
					u.shBtn(BtnSecondary, IconRotateCw, u.T("core.restart")).OnClick(func() {
						if u.PreviewMode {
							u.App.NotifyOK(u.T("toast.core_restarted"))
							u.bumpFast()
							return
						}
						go func() {
							if err := u.App.Core.RestartCore(); err != nil {
								u.App.NotifyErr(err.Error())
							} else {
								u.App.NotifyOK(u.T("toast.core_restarted"))
							}
							u.Invalidate()
						}()
					})
					u.shBtn(BtnDanger, IconSquare, u.T("core.stop")).OnClick(func() {
						if u.PreviewMode {
							u.CoreSnap.Running = false
							u.App.NotifyOK(u.T("toast.core_stopped"))
							u.bumpFast()
							return
						}
						go func() {
							if err := u.App.Core.StopCore(true); err != nil {
								u.App.NotifyErr(err.Error())
							} else {
								u.App.NotifyOK(u.T("toast.core_stopped"))
							}
							u.Invalidate()
						}()
					})
				})
			})
		case PageBackends:
			u.shBtn(BtnPrimary, IconPlus, u.T("backend.add_btn")).OnClick(func() {
				u.AddBackendOpen.Set(!u.AddBackendOpen.Peek())
			})
		case PageSettings:
			ui.Row().Style(s.Gap(theme.Space2), s.Align(s.Center)).Children(func() {
				ui.Text("v"+config.AppVersion).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				ui.Dynamic(func() {
					u.FastRev.Get()
					if u.UpdateState.Phase == updater.PhaseAvailable && u.UpdateState.Release != nil && u.UpdateState.Release.Version != "" {
						inlineTag(u.UpdateState.Release.Version, s.Palette.Success, s.Palette.Success.Alpha(0.14))
					}
				})
			})
		}
	})
}
