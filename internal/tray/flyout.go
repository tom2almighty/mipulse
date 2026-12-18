package tray

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func parseTrayIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	flyIconMonitor  = parseTrayIcon(`<rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/>`)
	flyIconPlay     = parseTrayIcon(`<polygon points="6 3 20 12 6 21 6 3"/>`)
	flyIconRestart  = parseTrayIcon(`<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>`)
	flyIconStop     = parseTrayIcon(`<rect width="18" height="18" x="3" y="3" rx="2"/>`)
	flyIconGlobe    = parseTrayIcon(`<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>`)
	flyIconShield   = parseTrayIcon(`<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>`)
	flyIconLayers   = parseTrayIcon(`<path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/>`)
	flyIconTerminal = parseTrayIcon(`<polyline points="4 17 10 11 4 5"/><line x1="12" x2="20" y1="19" y2="19"/>`)
	flyIconFile     = parseTrayIcon(`<path d="M10 12.5 8 15l2 2.5"/><path d="m14 12.5 2 2.5-2 2.5"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7z"/>`)
	flyIconExtLink  = parseTrayIcon(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	flyIconPower    = parseTrayIcon(`<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>`)
	flyIconChevronR = parseTrayIcon(`<path d="m9 18 6-6-6-6"/>`)
	flyIconCheck    = parseTrayIcon(`<path d="M20 6 9 17l-5-5"/>`)
)

const (
	trayFlyoutWidth = 224
	subFlyoutWidth  = 180
)

func (c *Controller) flyoutHeight(s RenderState) int {
	h := 14 // vertical padding
	h += 24 // status header row
	h += 28 // Open window row
	h += 7  // divider

	if s.CoreRunning {
		h += 56 // Restart + Stop rows
	} else {
		h += 28 // Start row
	}
	if s.SupportsSystemProxy {
		h += 28
	}
	h += 28 // TUN row

	if len(s.Profiles) > 0 {
		h += 28
	}

	h += 28 // Copy Proxy Env
	h += 28 // Open YAML
	h += 28 // Open WebUI
	h += 7  // divider
	h += 28 // Quit
	return h
}

func (c *Controller) closeSubFlyout() {
	c.mu.Lock()
	sf := c.subFlyout
	c.subFlyout = nil
	c.subKind = ""
	c.mu.Unlock()
	c.subKindSig.Set("")
	if sf != nil && !sf.IsDestroyed() {
		sf.Close()
	}
}

func (c *Controller) closeFlyout() {
	c.closeSubFlyout()
	c.mu.Lock()
	f := c.flyout
	c.flyout = nil
	c.mu.Unlock()
	if f != nil && !f.IsDestroyed() {
		f.Close()
	}
}

func (c *Controller) toggleFlyout() {
	c.mu.Lock()
	if c.flyout != nil && !c.flyout.IsDestroyed() {
		c.mu.Unlock()
		c.closeFlyout()
		return
	}
	s := c.curState
	h := c.flyoutHeight(s)
	t := c.tray
	c.mu.Unlock()

	if t == nil {
		return
	}

	c.syncFlyoutSignals(s)
	c.subKindSig.Set("")

	p := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      t,
		Placement: mygo.PlacementBottom,
		Gap:       6,
		Width:     trayFlyoutWidth,
		Height:    h,
		Focusable: true,
		Shadow:    true,
		Popover:   true,
		Content:   ui.View(c.renderFlyout),
	})
	p.OnClosed(func() {
		c.closeSubFlyout()
		c.mu.Lock()
		if c.flyout == p {
			c.flyout = nil
		}
		c.mu.Unlock()
	})
	c.mu.Lock()
	c.flyout = p
	c.mu.Unlock()
}

func (c *Controller) toggleSubFlyout(kind string, anchor ui.Rect) {
	c.mu.Lock()
	parent := c.flyout
	existing := c.subFlyout
	curKind := c.subKind
	s := c.curState
	c.mu.Unlock()

	if existing != nil && !existing.IsDestroyed() && curKind == kind {
		c.closeSubFlyout()
		return
	}
	c.closeSubFlyout()

	if parent == nil || parent.IsDestroyed() {
		return
	}

	rows := 3 // env
	if kind == "profiles" {
		rows = min(len(s.Profiles), 6)
		if rows < 1 {
			return
		}
	}
	subH := rows*28 + 10

	sf := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent: parent,
		Anchor: mygo.Rectangle{
			X:      int(anchor.X),
			Y:      int(anchor.Y),
			Width:  int(anchor.W),
			Height: int(anchor.H),
		},
		Placement: mygo.PlacementRightStart,
		Gap:       4,
		Width:     subFlyoutWidth,
		Height:    subH,
		Focusable: false,
		Shadow:    true,
		Content:   ui.View(func() { c.renderSubFlyout(kind) }),
	})
	sf.OnClosed(func() {
		c.mu.Lock()
		if c.subFlyout == sf {
			c.subFlyout = nil
			c.subKind = ""
		}
		c.mu.Unlock()
		c.subKindSig.Set("")
	})
	c.mu.Lock()
	c.subFlyout = sf
	c.subKind = kind
	c.mu.Unlock()
	c.subKindSig.Set(kind)
}

func (c *Controller) prepareFlyoutSurface() (ui.Element, *ui.Memo[theme.Palette]) {
	ctx := ui.Current()
	palMemo := ui.NewMemoFunc(func() theme.Palette {
		s := c.stateSig.Get()
		return theme.Resolve(s.UiConfig)
	}, func(a, b theme.Palette) bool {
		return a.Key == b.Key
	})

	ui.Effect(func() {
		s := c.stateSig.Get()
		tag := "en"
		if strings.HasPrefix(strings.ToLower(s.Locale), "zh") {
			tag = "zh-Hans"
		}
		if mygo.App.Locale() != tag {
			mygo.App.SetLocale(tag)
		}
		theme.SyncSource(s.UiConfig.Theme)
		ctx.SetTheme(palMemo.Get().UI)
	})

	ctx.Root().Style(style.Background(style.Transparent))
	root := ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(6),
		style.Gap(2),
		style.Dynamic(func() style.Attr {
			pal := palMemo.Get()
			if runtime.GOOS == "windows" {
				return style.Background(pal.PopoverBg)
			}
			return style.Of(
				style.Background(pal.PopoverBg),
				style.Radius(pal.RadiusLG),
				style.BorderWidth(1),
				style.BorderColor(style.Palette.BorderStrong),
			)
		}),
	)
	return root, palMemo
}

func flyoutMenuRow(palMemo *ui.Memo[theme.Palette], svg *ui.SVG, label func() string, active, disabled func() bool, danger bool, trailing func()) ui.Element {
	if active == nil {
		active = func() bool { return false }
	}
	if disabled == nil {
		disabled = func() bool { return false }
	}
	hoverBg := style.Palette.SurfaceHover
	if danger {
		hoverBg = style.Palette.Danger.Alpha(0.12)
	}
	btn := ui.ButtonBase().
		Disabled(disabled).
		Style(
			style.Width(style.Fill),
			style.Height(26),
			style.Padding(0, 8),
			style.Radius(func() float32 { return min(palMemo.Get().Radius, 8) }),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Background(hoverBg)),
			style.Pressed(style.Background(style.Palette.SurfacePressed)),
			style.Dynamic(func() style.Attr {
				if active() && !disabled() {
					return style.Background(style.Palette.SurfaceHover)
				}
				return style.Attr{}
			}),
		)
	btn.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Gap(7)).Children(func() {
			if svg != nil {
				ui.Icon(svg).Style(
					style.Width(13),
					style.Height(13),
					style.NoShrink(true),
					style.TextColor(func() style.Color {
						if danger {
							return style.Palette.Danger
						}
						if disabled() {
							return style.Palette.TextMuted.Alpha(0.45)
						}
						if active() {
							return style.Palette.Accent
						}
						return style.Palette.TextMuted
					}),
				)
			}
			ui.Text(label).Style(
				style.Grow(1),
				style.MinWidth(0),
				style.FontSize(12),
				style.SingleLine(true),
				style.Ellipsis("..."),
				style.TextColor(func() style.Color {
					if danger {
						return style.Palette.Danger
					}
					if disabled() {
						return style.Palette.TextMuted.Alpha(0.5)
					}
					return palMemo.Get().PopoverFg
				}),
			)
			if trailing != nil {
				trailing()
			}
		})
	})
	return btn
}

func (c *Controller) renderFlyout() {
	root, palMemo := c.prepareFlyoutSurface()
	tStr := func(key string) func() string {
		return func() string { return i18n.T(c.stateSig.Get().Locale, key) }
	}

	root.Children(func() {
		// 1. Compact Status Header
		ui.Row().Style(style.Width(style.Fill), style.Height(22), style.Padding(0, 8), style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Box().Style(
				style.Width(6),
				style.Height(6),
				style.Radius(3),
				style.NoShrink(true),
				style.Background(func() style.Color {
					if c.stateSig.Get().CoreRunning {
						return style.Palette.Success
					}
					return palMemo.Get().TextDim
				}),
			)
			ui.Text("mipulse").Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(style.Palette.Text), style.NoWrap(true))
			ui.Spacer()
			ui.Text(func() string {
				s := c.stateSig.Get()
				return "↓ " + format.FormatSpeed(s.DownloadSpeed) + " ↑ " + format.FormatSpeed(s.UploadSpeed)
			}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoWrap(true), style.NoShrink(true))
		})

		// 2. Open Window
		flyoutMenuRow(palMemo, flyIconMonitor, tStr("tray.open_window"), nil, nil, false, nil).OnClick(func() {
			c.closeFlyout()
			if c.handlers.OnOpenWindow != nil {
				c.handlers.OnOpenWindow()
			}
		})

		ui.Divider().Style(style.Margin(2, 0))

		// 3. Core Lifecycle
		ui.Show(func() bool { return c.stateSig.Get().CoreRunning }, func() {
			flyoutMenuRow(palMemo, flyIconRestart, tStr("tray.restart_core"), nil, nil, false, nil).OnClick(func() {
				c.closeFlyout()
				if c.handlers.OnRestartCore != nil {
					c.handlers.OnRestartCore()
				}
			})
			flyoutMenuRow(palMemo, flyIconStop, tStr("tray.stop_core"), nil, nil, true, nil).OnClick(func() {
				c.closeFlyout()
				if c.handlers.OnStopCore != nil {
					c.handlers.OnStopCore()
				}
			})
		}, func() {
			flyoutMenuRow(palMemo, flyIconPlay, tStr("tray.start_core"), nil, nil, false, nil).OnClick(func() {
				c.closeFlyout()
				if c.handlers.OnStartCore != nil {
					c.handlers.OnStartCore()
				}
			})
		})

		// 4. Inline System Proxy & TUN toggles
		ui.Show(func() bool { return c.stateSig.Get().SupportsSystemProxy }, func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Padding(0, 8), style.Align(style.Center), style.Gap(7)).Children(func() {
				ui.Icon(flyIconGlobe).Style(
					style.Width(13),
					style.Height(13),
					style.NoShrink(true),
					style.TextColor(func() style.Color {
						if c.proxySig.Get() {
							return style.Palette.Success
						}
						return style.Palette.TextMuted
					}),
				)
				ui.Text(tStr("tray.system_proxy")).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("..."))
				ui.Switch(c.proxySig, "").
					Label(tStr("tray.system_proxy")).
					OnChange(func() {
						if c.handlers.OnToggleSystemProxy != nil {
							c.handlers.OnToggleSystemProxy()
						}
					})
			})
		})

		ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Padding(0, 8), style.Align(style.Center), style.Gap(7)).Children(func() {
			ui.Icon(flyIconShield).Style(
				style.Width(13),
				style.Height(13),
				style.NoShrink(true),
				style.TextColor(func() style.Color {
					if c.tunSig.Get() {
						return style.Palette.Success
					}
					return style.Palette.TextMuted
				}),
			)
			ui.Text(tStr("tray.tun_mode")).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("..."))
			ui.Switch(c.tunSig, "").
				Label(tStr("tray.tun_mode")).
				Disabled(func() bool { return !c.stateSig.Get().CoreRunning }).
				OnChange(func() {
					if c.stateSig.Peek().CoreRunning && c.handlers.OnToggleTun != nil {
						c.handlers.OnToggleTun()
					}
				})
		})

		// 5. Profiles (Popup Submenu)
		ui.Show(func() bool { return len(c.stateSig.Get().Profiles) > 0 }, func() {
			profBtn := flyoutMenuRow(
				palMemo,
				flyIconLayers,
				tStr("tray.profiles"),
				func() bool { return c.subKindSig.Get() == "profiles" },
				nil,
				false,
				func() {
					ui.Icon(flyIconChevronR).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				},
			)
			profBtn.OnClick(func() {
				c.toggleSubFlyout("profiles", profBtn.Bounds())
			})
		})

		// 6. Copy Proxy Env (Popup Submenu)
		envBtn := flyoutMenuRow(
			palMemo,
			flyIconTerminal,
			tStr("tray.copy_env"),
			func() bool { return c.subKindSig.Get() == "env" },
			nil,
			false,
			func() {
				ui.Icon(flyIconChevronR).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			},
		)
		envBtn.OnClick(func() {
			c.toggleSubFlyout("env", envBtn.Bounds())
		})

		// 7. Open YAML & WebUI
		flyoutMenuRow(palMemo, flyIconFile, tStr("tray.open_yaml"), nil, nil, false, nil).OnClick(func() {
			c.closeFlyout()
			if c.handlers.OnOpenYAML != nil {
				c.handlers.OnOpenYAML()
			}
		})
		flyoutMenuRow(
			palMemo,
			flyIconExtLink,
			tStr("tray.open_webui"),
			nil,
			func() bool { return !c.stateSig.Get().HasWebUI },
			false,
			nil,
		).OnClick(func() {
			if !c.stateSig.Peek().HasWebUI {
				return
			}
			c.closeFlyout()
			if c.handlers.OnOpenWebUI != nil {
				c.handlers.OnOpenWebUI()
			}
		})

		ui.Divider().Style(style.Margin(2, 0))

		// 8. Quit
		flyoutMenuRow(
			palMemo,
			flyIconPower,
			func() string {
				s := c.stateSig.Get()
				if s.CoreRunning {
					return i18n.T(s.Locale, "tray.quit_stop_core")
				}
				return i18n.T(s.Locale, "tray.quit")
			},
			nil,
			nil,
			true,
			nil,
		).OnClick(func() {
			c.closeFlyout()
			if c.handlers.OnQuit != nil {
				c.handlers.OnQuit()
			}
		})
	})
}

func (c *Controller) renderSubFlyout(kind string) {
	root, palMemo := c.prepareFlyoutSurface()

	root.Children(func() {
		if kind == "profiles" {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					ui.For(
						func() []string { return c.stateSig.Get().Profiles },
						func(name string) string { return name },
						func(name string) {
							isActive := func() bool { return c.stateSig.Get().ActiveProfile == name }
							flyoutMenuRow(palMemo, nil, func() string { return name }, isActive, nil, false, func() {
								ui.Show(isActive, func() {
									ui.Icon(flyIconCheck).Style(style.Width(12), style.Height(12), style.TextColor(style.Palette.Accent), style.NoShrink(true))
								})
							}).OnClick(func() {
								c.closeFlyout()
								if c.handlers.OnSwitchProfile != nil {
									c.handlers.OnSwitchProfile(name)
								}
							})
						},
					)
				})
			})
			return
		}

		// "env"
		for _, item := range []struct {
			shell string
			key   string
		}{
			{"powershell", "core.copy_proxy_ps"},
			{"cmd", "core.copy_proxy_cmd"},
			{"bash", "core.copy_proxy_bash"},
		} {
			shell, key := item.shell, item.key
			flyoutMenuRow(
				palMemo,
				flyIconTerminal,
				func() string { return i18n.T(c.stateSig.Get().Locale, key) },
				nil,
				nil,
				false,
				nil,
			).OnClick(func() {
				c.closeFlyout()
				if c.handlers.OnCopyProxyEnv != nil {
					c.handlers.OnCopyProxyEnv(shell)
				}
			})
		}
	})
}
