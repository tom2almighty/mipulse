package ui

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/platform"
)

func (u *AppUI) renderSettingsGeneral() {
	saveDelay := func() {
		snap := u.CoreSnap
		if snap.Autostart.Level == platform.AutostartOff {
			return
		}
		delay := uint32(u.AutostartDelay.Peek())
		lv := snap.Autostart.Level
		loc := u.Locale()
		go func() {
			if err := u.App.Core.SetAutostart(lv, delay); err != nil {
				u.App.NotifyErr(err.Error())
			} else {
				u.App.NotifyOK(i18n.FmtAutostartUpdated(loc, string(lv), delay))
			}
			u.Invalidate()
		}()
	}

	// 1. Launch at Login
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string {
			u.UIRev.Get()
			u.FastRev.Get()
			return u.T("settings.autostart_title") + " · " + u.CoreSnap.Capabilities.PlatformName
		}).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		ui.Column().
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Overflow(s.Clip)).
			Children(func() {
				ui.Dynamic(func() {
					u.UIRev.Get()
					snap := u.CoreSnap
					caps := snap.Capabilities
					loc := u.Locale()

					levels := []platform.AutostartLevel{platform.AutostartOff, platform.AutostartNormal}
					labels := []string{u.T("settings.autostart_off"), u.T("settings.autostart_normal")}
					if caps.SupportsAdminAutostart {
						levels = append(levels, platform.AutostartAdmin)
						labels = append(labels, u.T("settings.autostart_admin"))
					}
					curIdx := 0
					for i, lv := range levels {
						if lv == snap.Autostart.Level {
							curIdx = i
							break
						}
					}

					settingRow(u.T("settings.autostart_title"), "", func() {
						u.flatSegmented(curIdx, func(idx int) {
							chosen := levels[idx]
							delay := uint32(u.AutostartDelay.Peek())
							if u.PreviewMode {
								u.CoreSnap.Autostart.Level = chosen
								u.App.NotifyOK(i18n.FmtAutostartUpdated(loc, string(chosen), delay))
								u.bumpUI()
								return
							}
							go func() {
								if err := u.App.Core.SetAutostart(chosen, delay); err != nil {
									u.App.NotifyErr(err.Error())
								} else {
									u.App.NotifyOK(i18n.FmtAutostartUpdated(loc, string(chosen), delay))
								}
								u.Invalidate()
							}()
						}, labels...)
					})
				})

				// Keep NumberInput mounted outside FastRev rebuilds
				ui.Show(func() bool {
					u.FastRev.Get()
					return u.CoreSnap.Capabilities.SupportsAutostartDelay
				}, func() {
					ui.Divider()
					ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(func() string { u.UIRev.Get(); return u.T("settings.autostart_delay") }).
								Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
						})
						ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.NumberInput(u.AutostartDelay, 0, 120, 5).
								Style(s.Width(116)).
								Label(func() string { u.UIRev.Get(); return u.T("settings.autostart_delay") }).
								OnKey(func(ev ui.KeyEvent) bool {
									if ev.Key == ui.KeyEnter && ev.Mods == 0 {
										saveDelay()
										return true
									}
									return false
								})
							ui.Text(func() string { u.UIRev.Get(); return u.T("common.seconds_short") }).
								Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							ui.Show(func() bool {
								u.FastRev.Get()
								return u.CoreSnap.Autostart.Level != platform.AutostartOff && uint32(u.AutostartDelay.Get()) != u.CoreSnap.Autostart.DelaySeconds
							}, func() {
								ui.PrimaryButton(func() string { u.UIRev.Get(); return u.T("common.save") }).
									Style(s.Cursor(s.CursorPointer)).
									OnClick(saveDelay)
							})
						})
					})
				})
			})

		ui.Text(func() string { u.UIRev.Get(); return i18n.TunPrivilegeHint(u.Locale(), runtime.GOOS) }).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))
	})

	// 2. Window & Tray
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("settings.tray_behavior_title") }).
			Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		ui.Column().
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Overflow(s.Clip)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("settings.close_to_tray") }).
							Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
						ui.Text(func() string {
							u.UIRev.Get()
							if !u.App.TrayAvailable.Load() {
								return u.T("settings.tray_unavailable_desc")
							}
							return u.T("settings.close_to_tray_desc")
						}).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
					ui.Switch(u.CloseToTraySwitch, "").
						Label(func() string { u.UIRev.Get(); return u.T("settings.close_to_tray") }).
						OnChange(func() {
							next := u.App.Core.Config()
							next.Ui.CloseToTray = u.CloseToTraySwitch.Peek()
							_ = u.App.Core.SaveConfig(next)
							u.bumpUI()
						})
				})

				ui.Divider()

				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("settings.autostart_to_tray") }).
							Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
						ui.Text(func() string {
							u.UIRev.Get()
							if !u.App.TrayAvailable.Load() {
								return u.T("settings.tray_unavailable_desc")
							}
							cfg := u.App.Core.Config()
							if cfg.Ui.AutostartToTray && !cfg.Ui.CloseToTray {
								return u.T("settings.autostart_to_tray_close_warn")
							}
							return u.T("settings.autostart_to_tray_desc")
						}).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
					ui.Switch(u.AutostartToTraySwitch, "").
						Label(func() string { u.UIRev.Get(); return u.T("settings.autostart_to_tray") }).
						OnChange(func() {
							on := u.AutostartToTraySwitch.Peek()
							next := u.App.Core.Config()
							next.Ui.AutostartToTray = on
							_ = u.App.Core.SaveConfig(next)
							u.bumpUI()
							snap := u.CoreSnap
							if on && snap.Autostart.Level != platform.AutostartOff {
								lv := snap.Autostart.Level
								delay := snap.Autostart.DelaySeconds
								go func() {
									_ = u.App.Core.SetAutostart(lv, delay)
									u.Invalidate()
								}()
							}
						})
				})
			})
	})
}
