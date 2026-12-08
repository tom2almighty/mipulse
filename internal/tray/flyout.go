package tray

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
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
		if parent != nil && !parent.IsDestroyed() {
			parent.Invalidate()
		}
		return
	}
	c.closeSubFlyout()

	if parent == nil || parent.IsDestroyed() {
		return
	}

	rows := 3 // env
	if kind == "profiles" {
		rows = len(s.Profiles)
		if rows > 6 {
			rows = 6
		}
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
		Content:   ui.View(func(ctx *ui.Context) { c.renderSubFlyout(ctx, kind) }),
	})
	sf.OnClosed(func() {
		c.mu.Lock()
		if c.subFlyout == sf {
			c.subFlyout = nil
			c.subKind = ""
		}
		f := c.flyout
		c.mu.Unlock()
		if f != nil && !f.IsDestroyed() {
			f.Invalidate()
		}
	})
	c.mu.Lock()
	c.subFlyout = sf
	c.subKind = kind
	c.mu.Unlock()
}

func (c *Controller) prepareFlyoutSurface(ctx *ui.Context, s RenderState) (ui.Element, theme.Palette) {
	loc := s.Locale
	tag := "en"
	if strings.HasPrefix(strings.ToLower(loc), "zh") {
		tag = "zh-Hans"
	}
	if mygo.App.Locale() != tag {
		mygo.App.SetLocale(tag)
	}

	theme.SyncSource(s.UiConfig.Theme)
	pal := theme.Resolve(ctx, s.UiConfig)
	ctx.SetTheme(pal.UI)
	t := ctx.Theme()

	ctx.Root().Background(ui.Transparent)
	root := ui.Column(ctx).Fill().Padding(6).Gap(2)
	switch {
	case ctx.Vibrancy():
	case runtime.GOOS == "windows":
		root.Background(t.Background)
	default:
		root.Background(t.Background).Radius(8).Border(1, t.Border)
	}
	return root, pal
}

func flyoutMenuRow(ctx *ui.Context, svg *ui.SVG, label string, active, danger, disabled bool, trailing func()) ui.Element {
	t := ctx.Theme()
	btn := ui.ButtonBase(ctx).
		FillWidth().
		Height(26).
		Padding(0, 8).
		Radius(5).
		Cursor(ui.CursorPointer)
	if disabled {
		btn.Disabled(true)
	}
	btn.Draw(func(painter *ui.Painter, r ui.Rect) {
		if disabled {
			return
		}
		if danger && btn.Hovered() {
			painter.Fill(r, t.Danger.Alpha(0.12), 5)
		} else if btn.Pressed() {
			painter.Fill(r, t.SurfacePressed, 5)
		} else if btn.Hovered() || active {
			painter.Fill(r, t.SurfaceHover, 5)
		}
	})
	fg := t.Text
	icFg := t.TextMuted
	if danger {
		fg = t.Danger
		icFg = t.Danger
	} else if disabled {
		fg = t.TextMuted.Alpha(0.5)
		icFg = t.TextMuted.Alpha(0.45)
	} else if active {
		icFg = t.Accent
	}
	btn.Children(func() {
		ui.Row(ctx).Fill().AlignItems(ui.Center).Gap(7).Children(func() {
			if svg != nil {
				ui.Icon(ctx, svg).Size(13, 13).TextColor(icFg).Shrink(0)
			}
			ui.Text(ctx, label).Grow(1).MinWidth(0).FontSize(12).TextColor(fg).SingleLine().Ellipsis("...")
			if trailing != nil {
				trailing()
			}
		})
	})
	return btn
}

func (c *Controller) renderFlyout(ctx *ui.Context) {
	c.mu.Lock()
	s := c.curState
	subKind := c.subKind
	c.mu.Unlock()

	loc := s.Locale
	root, pal := c.prepareFlyoutSurface(ctx, s)
	t := ctx.Theme()

	root.Children(func() {
		// 1. Compact Status Header
		dotCol := pal.TextDim
		if s.CoreRunning {
			dotCol = t.Success
		}
		ui.Row(ctx).FillWidth().Height(22).Padding(0, 8).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(ctx).Size(6, 6).Radius(3).Background(dotCol).Shrink(0)
			ui.Text(ctx, "mipulse").FontSize(11.5).FontWeight(700).TextColor(t.Text).NoWrap()
			ui.Spacer(ctx)
			ui.Text(ctx, "↓ "+format.FormatSpeed(s.DownloadSpeed)+" ↑ "+format.FormatSpeed(s.UploadSpeed)).
				FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap().Shrink(0)
		})

		// 2. Open Window
		if flyoutMenuRow(ctx, flyIconMonitor, i18n.T(loc, "tray.open_window"), false, false, false, nil).Clicked() {
			c.closeFlyout()
			if c.handlers.OnOpenWindow != nil {
				c.handlers.OnOpenWindow()
			}
		}

		ui.Divider(ctx).Margin(2, 0)

		// 3. Core Lifecycle
		if s.CoreRunning {
			if flyoutMenuRow(ctx, flyIconRestart, i18n.T(loc, "tray.restart_core"), false, false, false, nil).Clicked() {
				c.closeFlyout()
				if c.handlers.OnRestartCore != nil {
					c.handlers.OnRestartCore()
				}
			}
			if flyoutMenuRow(ctx, flyIconStop, i18n.T(loc, "tray.stop_core"), false, true, false, nil).Clicked() {
				c.closeFlyout()
				if c.handlers.OnStopCore != nil {
					c.handlers.OnStopCore()
				}
			}
		} else {
			if flyoutMenuRow(ctx, flyIconPlay, i18n.T(loc, "tray.start_core"), false, false, false, nil).Clicked() {
				c.closeFlyout()
				if c.handlers.OnStartCore != nil {
					c.handlers.OnStartCore()
				}
			}
		}

		// 4. Inline System Proxy & TUN toggles
		if s.SupportsSystemProxy {
			px := s.ProxyEnabled
			ui.Row(ctx).FillWidth().Height(26).Padding(0, 8).AlignItems(ui.Center).Gap(7).Children(func() {
				ic := t.TextMuted
				if px {
					ic = t.Success
				}
				ui.Icon(ctx, flyIconGlobe).Size(13, 13).TextColor(ic).Shrink(0)
				ui.Text(ctx, i18n.T(loc, "tray.system_proxy")).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("...")
				if ui.Switch(ctx, &px).Label(i18n.T(loc, "tray.system_proxy")).Changed() {
					if c.handlers.OnToggleSystemProxy != nil {
						c.handlers.OnToggleSystemProxy()
					}
				}
			})
		}

		tun := s.TunEnabled
		ui.Row(ctx).FillWidth().Height(26).Padding(0, 8).AlignItems(ui.Center).Gap(7).Children(func() {
			ic := t.TextMuted
			if tun {
				ic = t.Success
			}
			ui.Icon(ctx, flyIconShield).Size(13, 13).TextColor(ic).Shrink(0)
			ui.Text(ctx, i18n.T(loc, "tray.tun_mode")).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("...")
			sw := ui.Switch(ctx, &tun).Label(i18n.T(loc, "tray.tun_mode"))
			if !s.CoreRunning {
				sw.Disabled(true)
			}
			if sw.Changed() && s.CoreRunning {
				if c.handlers.OnToggleTun != nil {
					c.handlers.OnToggleTun()
				}
			}
		})

		// 5. Profiles (Popup Submenu)
		if len(s.Profiles) > 0 {
			profBtn := flyoutMenuRow(ctx, flyIconLayers, i18n.T(loc, "tray.profiles"), subKind == "profiles", false, false, func() {
				ui.Icon(ctx, flyIconChevronR).Size(12, 12).TextColor(t.TextMuted).Shrink(0)
			})
			if profBtn.Clicked() {
				c.toggleSubFlyout("profiles", profBtn.Bounds())
			}
		}

		// 6. Copy Proxy Env (Popup Submenu)
		envBtn := flyoutMenuRow(ctx, flyIconTerminal, i18n.T(loc, "tray.copy_env"), subKind == "env", false, false, func() {
			ui.Icon(ctx, flyIconChevronR).Size(12, 12).TextColor(t.TextMuted).Shrink(0)
		})
		if envBtn.Clicked() {
			c.toggleSubFlyout("env", envBtn.Bounds())
		}

		// 7. Open YAML & WebUI
		if flyoutMenuRow(ctx, flyIconFile, i18n.T(loc, "tray.open_yaml"), false, false, false, nil).Clicked() {
			c.closeFlyout()
			if c.handlers.OnOpenYAML != nil {
				c.handlers.OnOpenYAML()
			}
		}
		if flyoutMenuRow(ctx, flyIconExtLink, i18n.T(loc, "tray.open_webui"), false, false, !s.HasWebUI, nil).Clicked() && s.HasWebUI {
			c.closeFlyout()
			if c.handlers.OnOpenWebUI != nil {
				c.handlers.OnOpenWebUI()
			}
		}

		ui.Divider(ctx).Margin(2, 0)

		// 8. Quit
		quitKey := "tray.quit"
		if s.CoreRunning {
			quitKey = "tray.quit_stop_core"
		}
		if flyoutMenuRow(ctx, flyIconPower, i18n.T(loc, quitKey), false, true, false, nil).Clicked() {
			c.closeFlyout()
			if c.handlers.OnQuit != nil {
				c.handlers.OnQuit()
			}
		}
	})
}

func (c *Controller) renderSubFlyout(ctx *ui.Context, kind string) {
	c.mu.Lock()
	s := c.curState
	c.mu.Unlock()

	loc := s.Locale
	root, _ := c.prepareFlyoutSurface(ctx, s)
	t := ctx.Theme()

	root.Children(func() {
		if kind == "profiles" {
			ui.Scroll(ctx).Fill().Children(func() {
				ui.Column(ctx).FillWidth().Gap(2).Children(func() {
					for i, p := range s.Profiles {
						name := p
						active := name == s.ActiveProfile
						row := flyoutMenuRow(ctx, nil, name, active, false, false, func() {
							if active {
								ui.Icon(ctx, flyIconCheck).Size(12, 12).TextColor(t.Accent).Shrink(0)
							}
						}).Key(i)
						if row.Clicked() {
							c.closeFlyout()
							if c.handlers.OnSwitchProfile != nil {
								c.handlers.OnSwitchProfile(name)
							}
						}
					}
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
			if flyoutMenuRow(ctx, flyIconTerminal, i18n.T(loc, item.key), false, false, false, nil).Clicked() {
				c.closeFlyout()
				if c.handlers.OnCopyProxyEnv != nil {
					c.handlers.OnCopyProxyEnv(item.shell)
				}
			}
		}
	})
}
