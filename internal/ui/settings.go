package ui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/updater"
)

func (u *AppUI) renderSettingsPage(palMemo *ui.Memo[theme.Palette], isCompactMemo *ui.Memo[bool]) {
	ui.ScrollView().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				if isCompactMemo.Get() {
					return s.Padding(14, 24)
				}
				return s.Padding(20, 24)
			}),
		).
		TrackScroll(u.MainScroll).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(18)).Children(func() {
					ui.Dynamic(func() {
						u.UIRev.Get()
						subTab := u.SettingsSubTabSig.Get()
						flatTabs(subTab, func(idx int) {
							u.SettingsSubTab = idx
							u.SettingsSubTabSig.Set(idx)
							if idx == 2 {
								u.RefreshStorageStatsAsync()
								u.RefreshBackendsAsync()
							}
						},
							u.T("settings.tab_general"),
							u.T("settings.tab_appearance"),
							u.T("settings.tab_storage"),
							u.T("settings.tab_about"),
						)
					})

					ui.DynamicOn(u.SettingsSubTabSig.Get, func(subTab int) {
						switch subTab {
						case 0:
							u.renderSettingsGeneral(palMemo)
						case 1:
							u.renderSettingsAppearance(palMemo)
						case 2:
							u.renderSettingsStorage(palMemo, isCompactMemo)
						default:
							u.renderSettingsAbout(isCompactMemo)
						}
					})
				})
			})
		})
}

func (u *AppUI) renderSettingsGeneral(palMemo *ui.Memo[theme.Palette]) {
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
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).
			Children(func() {
				ui.Dynamic(func() {
					u.FastRev.Get()
					u.UIRev.Get()
					pal := palMemo.Get()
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
						flatSegmented(pal, curIdx, func(idx int) {
							chosen := levels[idx]
							delay := uint32(u.AutostartDelay.Peek())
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
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).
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

func (u *AppUI) renderSettingsAppearance(palMemo *ui.Memo[theme.Palette]) {
	syncCustomColor := func() {
		cfg := u.App.Core.Config()
		u.CustomColorVal.Set(theme.AccentFor(cfg.Ui, palMemo.Peek().Dark))
	}

	// 1. Theme & Accent
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_preset") }).
			Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		ui.Column().
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).
			Children(func() {
				ui.Dynamic(func() {
					u.UIRev.Get()
					pal := palMemo.Get()
					cfg := u.App.Core.Config()
					modes := []config.ThemeSetting{config.ThemeSystem, config.ThemeLight, config.ThemeDark}
					modeIdx := 0
					for i, m := range modes {
						if m == cfg.Ui.Theme {
							modeIdx = i
							break
						}
					}
					settingRow(u.T("settings.theme"), "", func() {
						flatSegmented(pal, modeIdx, func(idx int) {
							next := u.App.Core.Config()
							next.Ui.Theme = modes[idx]
							_ = u.App.Core.SaveConfig(next)
							theme.SyncSource(next.Ui.Theme)
							u.bumpUI()
						}, u.T("settings.theme_system"), u.T("settings.theme_light"), u.T("settings.theme_dark"))
					})
				})

				ui.Divider()

				// Preset swatches + Custom Color Picker Popover (kept stable so ColorPicker stays open while dragging!)
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_preset") }).
							Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
					})

					ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
						for i, pr := range theme.Presets {
							preset := pr
							isSelected := func() bool {
								u.UIRev.Get()
								return u.App.Core.Config().Ui.ThemePreset == preset.ID
							}
							sw := ui.ButtonBase().
								Style(
									s.Width(22),
									s.Height(22),
									s.Radius(11),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Cursor(s.CursorPointer),
									s.Background(func() s.Color {
										if palMemo.Get().Dark {
											return preset.DarkAccent
										}
										return preset.LightAccent
									}),
									s.Dynamic(func() s.Attr {
										if isSelected() {
											return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
										}
										return s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border))
									}),
								).
								Key(i)
							sw.Children(func() {
								ui.Show(isSelected, func() {
									ui.Icon(IconCheck).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.AccentText))
								})
							})
							sw.OnClick(func() {
								next := u.App.Core.Config()
								next.Ui.ThemePreset = preset.ID
								_ = u.App.Core.SaveConfig(next)
								u.bumpUI()
							})
						}

						isCustom := func() bool {
							u.UIRev.Get()
							return u.App.Core.Config().Ui.ThemePreset == config.PresetCustom
						}
						customBtn := ui.ButtonBase().
							Style(
								s.Height(28),
								s.Padding(0, 10),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.NoShrink(true),
								s.Cursor(s.CursorPointer),
								s.BorderWidth(1),
								s.Radius(6),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
								s.Pressed(s.Background(s.Palette.SurfacePressed)),
								s.Dynamic(func() s.Attr {
									if isCustom() {
										return s.Of(s.Background(s.Palette.Accent.Alpha(0.12)), s.BorderColor(s.Palette.Accent.Alpha(0.45)))
									}
									return s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border))
								}),
							)
						customBtn.Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Icon(IconPalette).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(func() s.Color {
									if isCustom() {
										return s.Palette.Accent
									}
									return s.Palette.Text
								}))
								ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_custom") }).
									Style(s.FontSize(12), s.FontWeight(500), s.NoWrap(true), s.TextColor(func() s.Color {
										if isCustom() {
											return s.Palette.Accent
										}
										return s.Palette.Text
									}))
							})
						})
						customBtn.OnClick(func() {
							next := !u.CustomColorOpen.Peek()
							if next {
								syncCustomColor()
							}
							u.CustomColorOpen.Set(next)
						})

						ui.Popover(customBtn, u.CustomColorOpen, func(panel ui.Element) {
							ui.Column().Style(s.Width(240), s.Padding(10), s.Gap(8)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
									ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_custom_color") }).
										Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Grow(1))
									ui.Row().
										Style(s.Height(19), s.Padding(0, 6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(s.Palette.Accent.Alpha(0.12)), s.Radius(4)).
										Children(func() {
											ui.Text(func() string {
												col := u.CustomColorVal.Get()
												return fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
											}).Style(s.FontSize(10.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Accent), s.NoWrap(true))
										})
								})
								ui.ColorPicker(u.CustomColorVal).OnChange(func() {
									col := u.CustomColorVal.Peek()
									next := u.App.Core.Config()
									next.Ui.ThemePreset = config.PresetCustom
									next.Ui.CustomPrimaryHex = fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
									_ = u.App.Core.SaveConfig(next)
									u.bumpUI()
								})
							})
						})
					})
				})
			})
	})

	// 2. Language & Font
	if !u.FontsLoaded {
		u.FontsLoaded = true
		sysDefault := u.T("settings.font_system_default")
		opts := []string{sysDefault}
		for _, ff := range ui.FontFamilies() {
			if !strings.HasPrefix(ff.Name, "@") && ff.Name != "" {
				opts = append(opts, ff.Name)
			}
		}
		u.FontOptions = opts
	}

	curFontVal := u.App.Core.Config().Ui.FontFamily
	if curFontVal == "" {
		curFontVal = u.T("settings.font_system_default")
	}
	fontSig := ui.NewSignal(curFontVal)
	ui.Watch(func() uint64 { return u.UIRev.Get() }, func(_, _ uint64) {
		sysDef := u.T("settings.font_system_default")
		if len(u.FontOptions) > 0 {
			u.FontOptions[0] = sysDef
		}
		f := u.App.Core.Config().Ui.FontFamily
		if f == "" {
			f = sysDef
		}
		fontSig.Set(f)
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("settings.interface_group") }).
			Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		ui.Column().
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).
			Children(func() {
				ui.Dynamic(func() {
					u.UIRev.Get()
					pal := palMemo.Get()
					cfg := u.App.Core.Config()
					langs := []config.LanguageSetting{config.LangAuto, config.LangZhCN, config.LangEnUS}
					langIdx := 0
					for i, l := range langs {
						if l == cfg.Ui.Language {
							langIdx = i
							break
						}
					}
					settingRow(u.T("settings.language"), "", func() {
						flatSegmented(pal, langIdx, func(idx int) {
							next := u.App.Core.Config()
							next.Ui.Language = langs[idx]
							_ = u.App.Core.SaveConfig(next)
							u.bumpUI()
						}, u.T("settings.language_auto"), "简体中文", "English")
					})
				})

				ui.Divider()

				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("settings.font") }).
							Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
					})
					ui.Combobox(fontSig, func() []string {
						u.UIRev.Get()
						sysDef := u.T("settings.font_system_default")
						out := make([]string, len(u.FontOptions))
						copy(out, u.FontOptions)
						if len(out) > 0 {
							out[0] = sysDef
						}
						return out
					}).Style(s.Width(210)).
						Label(func() string { u.UIRev.Get(); return u.T("settings.font") }).
						OnChange(func() {
							chosen := fontSig.Peek()
							next := u.App.Core.Config()
							if chosen == u.T("settings.font_system_default") {
								next.Ui.FontFamily = ""
							} else {
								next.Ui.FontFamily = chosen
							}
							_ = u.App.Core.SaveConfig(next)
							u.bumpUI()
						})
				})
			})
	})
}

func (u *AppUI) renderSettingsStorage(palMemo *ui.Memo[theme.Palette], isCompactMemo *ui.Memo[bool]) {
	// 1. SQLite Storage Stats & Retention
	ui.Dynamic(func() {
		u.DataRev.Get()
		u.UIRev.Get()
		pal := palMemo.Get()
		isCompact := isCompactMemo.Get()
		cfg := u.App.Core.Config()
		stats := u.StorageStats

		flatSection(u.T("storage.title"), "", func() {
			renderStatCell := func(label, mainVal, subVal string) {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(12, 14), s.Gap(3)).Children(func() {
					ui.Text(label).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Text(mainVal).Style(s.FontSize(16), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.SingleLine(true))
					if subVal != "" {
						ui.Text(subVal).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
			}

			renderDB := func() {
				renderStatCell(
					u.T("storage.db_size"),
					format.FormatBytes(stats.DBSizeBytes+stats.WALSizeBytes),
					"DB "+format.FormatBytes(stats.DBSizeBytes)+" · WAL "+format.FormatBytes(stats.WALSizeBytes),
				)
			}
			renderDetail := func() {
				renderStatCell(u.T("storage.detail_rows"), format.FormatCount(stats.DetailRowCount), "")
			}
			renderSummary := func() {
				renderStatCell(u.T("storage.summary_rows"), format.FormatCount(stats.SummaryRowCount), "")
			}

			if isCompact {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					renderDB()
					ui.Divider()
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
						renderDetail()
						ui.Divider()
						renderSummary()
					})
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
					renderDB()
					ui.Divider()
					renderDetail()
					ui.Divider()
					renderSummary()
				})
			}

			ui.Divider()

			spanStr := "-"
			var oldest *int64
			if stats.OldestSummaryTs != nil {
				oldest = stats.OldestSummaryTs
			}
			if stats.OldestDetailTs != nil && (oldest == nil || *stats.OldestDetailTs < *oldest) {
				oldest = stats.OldestDetailTs
			}
			if oldest != nil && stats.NewestTs != nil {
				spanStr = format.FormatTimestampTooltip(*oldest, true) + " → " + format.FormatTimestampTooltip(*stats.NewestTs, true)
			}
			settingRow(u.T("storage.time_span"), "", func() {
				ui.Text(spanStr).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
			})

			ui.Divider()

			settingRow(u.T("storage.db_path"), u.App.Paths.DBPath, func() {
				iconBtn(IconFolderOpen, 28, false, s.Palette.Accent, u.App.Paths.DataDir).OnClick(func() {
					_ = platform.OpenInFileManager(u.App.Paths.DataDir)
				})
			})

			ui.Divider()

			retOpts := []uint32{7, 30, 90, 365}
			retLabels := make([]string, len(retOpts))
			retIdx := 1
			for i, d := range retOpts {
				retLabels[i] = u.T("storage.retention_days", "days", fmt.Sprint(d))
				if cfg.Monitor.RetentionDays == d {
					retIdx = i
				}
			}
			settingRow(u.T("storage.retention_title"), "", func() {
				flatSegmented(pal, retIdx, func(idx int) {
					next := u.App.Core.Config()
					next.Monitor.RetentionDays = retOpts[idx]
					_ = u.App.Core.SaveConfig(next)
					u.bumpUI()
				}, retLabels...)
			})

			ui.Divider()

			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
				flatBtn(IconRotateCw, u.T("storage.flush"), false, false).OnClick(func() {
					go func() {
						if err := u.App.Collector.FlushAllBuckets(); err != nil {
							u.App.NotifyErr(err.Error())
						} else {
							u.App.NotifyOK(u.T("toast.flushed_buffer"))
							u.RefreshStorageStatsAsync()
						}
						u.Invalidate()
					}()
				})
				flatBtn(IconSparkles, u.T("storage.vacuum"), false, false).OnClick(func() {
					go func() {
						before, after, err := u.App.Store.Vacuum()
						if err != nil {
							u.App.NotifyErr(err.Error())
						} else {
							u.App.NotifyOK(u.T("toast.vacuum_done", "before", format.FormatBytes(before), "after", format.FormatBytes(after)))
							u.RefreshStorageStatsAsync()
						}
						u.Invalidate()
					}()
				})
			})
		})
	})

	// 2. Traffic Data Cleanup (keeps DateInputs mounted)
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("storage.cleanup_title") }).
			Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))
		ui.Column().
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), s.Radius(6), s.Padding(14), s.Gap(10)).
			Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					pal := palMemo.Get()
					if len(u.BackendsCache) > 1 {
						scopeLabels := []string{u.T("common.all_backends")}
						for _, b := range u.BackendsCache {
							scopeLabels = append(scopeLabels, b.Name)
						}
						if u.CleanupScopeIdx >= len(scopeLabels) {
							u.CleanupScopeIdx = 0
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Text(u.T("storage.cleanup_scope")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							flatSegmented(pal, u.CleanupScopeIdx, func(idx int) {
								u.CleanupScopeIdx = idx
								u.bumpUI()
							}, scopeLabels...)
						})
					}
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
					for _, d := range []struct {
						days int
						key  string
					}{
						{7, "storage.older_7d"},
						{30, "storage.older_30d"},
						{90, "storage.older_90d"},
					} {
						days, key := d.days, d.key
						ui.Button(func() string { u.UIRev.Get(); return u.T(key) }).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
							u.ConfirmKind = "older"
							u.ConfirmDays = days
							u.bumpUI()
							u.ConfirmModalOpen.Set(true)
						})
					}
					ui.Button(func() string { u.UIRev.Get(); return u.T("storage.clear_removed_rules") }).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
						u.ConfirmKind = "removed_rules"
						u.bumpUI()
						u.ConfirmModalOpen.Set(true)
					})
					ui.Spacer()
					ui.Dynamic(func() {
						u.UIRev.Get()
						flatBtn(IconTrash, u.T("storage.clear_all"), false, true).OnClick(func() {
							u.ConfirmKind = "all"
							u.bumpUI()
							u.ConfirmModalOpen.Set(true)
						})
					})
				})

				ui.Divider()
				ui.Text(func() string { u.UIRev.Get(); return u.T("storage.range_title") }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

				renderRangeRow := func() {
					ui.DateInput(u.CleanupStartDate).Style(s.Cursor(s.CursorPointer))
					ui.Text("→").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.DateInput(u.CleanupEndDate).Style(s.Cursor(s.CursorPointer))
					ui.Dynamic(func() {
						u.UIRev.Get()
						flatBtn(IconTrash, u.T("storage.clear_range"), false, true).OnClick(func() {
							if u.CleanupEndDate.Peek().Before(u.CleanupStartDate.Peek()) {
								u.App.NotifyErr(u.T("storage.range_required"))
								u.bumpFast()
							} else {
								u.CleanupStartStr.Set(u.CleanupStartDate.Peek().Format("2006-01-02"))
								u.CleanupEndStr.Set(u.CleanupEndDate.Peek().Format("2006-01-02"))
								u.ConfirmKind = "range"
								u.bumpUI()
								u.ConfirmModalOpen.Set(true)
							}
						})
					})
				}
				ui.Show(isCompactMemo, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(renderRangeRow)
				}, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(renderRangeRow)
				})
			})
	})

	// Confirmation Dialog
	ui.Dialog(u.ConfirmModalOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			u.UIRev.Get()
			u.DataRev.Get()
			isCompact := isCompactMemo.Peek()

			var scopePtr *int64
			scopeName := u.T("common.all_backends")
			if u.CleanupScopeIdx > 0 && u.CleanupScopeIdx-1 < len(u.BackendsCache) {
				id := u.BackendsCache[u.CleanupScopeIdx-1].ID
				scopePtr = &id
				scopeName = u.BackendsCache[u.CleanupScopeIdx-1].Name
			}

			title := u.T("storage.confirm_clear_all_title")
			desc := u.T("storage.confirm_clear_all_desc") + " (" + scopeName + ")"
			switch u.ConfirmKind {
			case "range":
				title = u.T("storage.confirm_clear_range_title")
				desc = u.T("storage.confirm_clear_range_desc") + " " + u.CleanupStartStr.Peek() + " → " + u.CleanupEndStr.Peek() + " (" + scopeName + ")"
			case "older":
				title = u.T("storage.confirm_clear_range_title")
				desc = fmt.Sprintf("%s (%s, > %dd)", u.T("storage.confirm_clear_range_desc"), scopeName, u.ConfirmDays)
			case "removed_rules":
				title = u.T("storage.confirm_clear_removed_rules_title")
				desc = u.T("storage.confirm_clear_removed_rules_desc") + " (" + scopeName + ")"
			}

			ui.Column().Style(s.Width(360), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(IconAlertTriangle).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Danger))
					ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				})
				ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
					ui.Button(u.T("common.cancel")).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
						u.ConfirmModalOpen.Set(false)
					})
					flatBtn(IconTrash, u.T("common.delete"), false, true).OnClick(func() {
						kind := u.ConfirmKind
						days := u.ConfirmDays
						sStr, eStr := u.CleanupStartStr.Peek(), u.CleanupEndStr.Peek()
						u.ConfirmModalOpen.Set(false)
						go func() {
							switch kind {
							case "all":
								u.App.Collector.ClearBuffer(scopePtr)
								if err := u.App.Store.ClearTraffic(scopePtr); err != nil {
									u.App.NotifyErr(err.Error())
								} else {
									u.App.NotifyOK(u.T("toast.cleared_all_traffic"))
								}
							case "older":
								cutoff := storage.DailyBucketMs * int64(days)
								nowMs := time.Now().UnixMilli()
								endBound := nowMs - cutoff
								u.App.Collector.ClearBufferRange(scopePtr, nil, &endBound)
								det, day, err := u.App.Store.ClearTrafficRange(scopePtr, nil, &endBound)
								if err != nil {
									u.App.NotifyErr(err.Error())
								} else {
									u.App.NotifyOK(u.T("toast.deleted_older_rows", "days", fmt.Sprint(days), "detail", fmt.Sprint(det), "daily", fmt.Sprint(day)))
								}
							case "removed_rules":
								u.App.Collector.ClearRemovedRuleBuffer(scopePtr)
								res, err := u.App.Store.ClearRemovedRuleData(scopePtr)
								if err != nil {
									u.App.NotifyErr(err.Error())
								} else if res.CatalogDeleted == 0 && res.DetailDeleted == 0 && res.DailyDeleted == 0 {
									u.App.NotifyOK(u.T("toast.no_removed_rules_data"))
								} else {
									u.App.NotifyOK(u.T("toast.deleted_removed_rules",
										"catalog", fmt.Sprint(res.CatalogDeleted),
										"detail", fmt.Sprint(res.DetailDeleted),
										"daily", fmt.Sprint(res.DailyDeleted),
									))
								}
							case "range":
								sMs, eMs, err := storage.ParseDateRangeMs(sStr, eStr)
								if err != nil {
									u.App.NotifyErr(err.Error())
								} else {
									u.App.Collector.ClearBufferRange(scopePtr, sMs, eMs)
									det, day, err := u.App.Store.ClearTrafficRange(scopePtr, sMs, eMs)
									if err != nil {
										u.App.NotifyErr(err.Error())
									} else {
										u.App.NotifyOK(u.T("toast.deleted_range_rows", "detail", fmt.Sprint(det), "daily", fmt.Sprint(day)))
									}
								}
							}
							u.App.Collector.BumpDataVersion()
							u.RefreshStorageStatsAsync()
							u.TriggerOverviewQuery(true, isCompact)
							u.Invalidate()
						}()
					})
				})
			})
		})
	})
}

func (u *AppUI) renderSettingsAbout(isCompactMemo *ui.Memo[bool]) {
	ui.Dynamic(func() {
		u.UIRev.Get()
		isCompact := isCompactMemo.Get()
		flatSection("", "", func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(44), s.Height(44), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
						ui.Image(IconLogo).Style(s.Width(28), s.Height(28))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text("mipulse").Style(s.FontSize(15), s.FontWeight(600), s.TextColor(s.Palette.Text))
							inlineTag("v"+config.AppVersion, s.Palette.Accent, s.Palette.Accent.Alpha(0.12))
						})
						ui.Text(u.T("app.subtitle")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
					})
					flatBtn(IconExternalLink, u.T("about.open_github"), false, false).OnClick(func() {
						_ = mygo.Shell.OpenExternal("https://github.com/" + updater.RepoSlug)
					})
				})

				ui.Text(u.T("about.description")).Style(s.FontSize(12), s.TextColor(s.Palette.Text))

				renderKV := func(k, v string) {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(k).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						ui.Text(v).Style(s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text))
					})
				}
				if isCompact {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						renderKV(u.T("about.version"), "v"+config.AppVersion)
						renderKV(u.T("about.license"), "AGPL-3.0-only")
						renderKV(u.T("about.tech_stack"), "Go · MyGo · SQLite")
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Gap(24)).Children(func() {
						renderKV(u.T("about.version"), "v"+config.AppVersion)
						renderKV(u.T("about.license"), "AGPL-3.0-only")
						renderKV(u.T("about.tech_stack"), "Go · MyGo · SQLite")
					})
				}
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("update.section_title") }).
			Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		ui.Column().
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("update.auto_check") }).
							Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
						ui.Text(func() string { u.UIRev.Get(); return u.T("update.auto_check_desc") }).
							Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
					ui.Switch(u.AutoCheckUpdatesSwitch, "").
						Label(func() string { u.UIRev.Get(); return u.T("update.auto_check") }).
						OnChange(func() {
							next := u.App.Core.Config()
							next.Ui.AutoCheckUpdates = u.AutoCheckUpdatesSwitch.Peek()
							_ = u.App.Core.SaveConfig(next)
							u.bumpUI()
						})
				})

				ui.Divider()

				ui.Dynamic(func() {
					u.FastRev.Get()
					u.UIRev.Get()
					upd := u.UpdateState
					busy := upd.Phase == updater.PhaseChecking || upd.Phase == updater.PhaseDownloading || upd.Phase == updater.PhaseInstalling

					ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						switch upd.Phase {
						case updater.PhaseChecking:
							ui.Text(u.T("update.checking")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						case updater.PhaseUpToDate:
							inlineTag(u.T("update.up_to_date"), s.Palette.Success, s.Palette.Success.Alpha(0.14))
						case updater.PhaseAvailable:
							ver := ""
							if upd.Release != nil {
								ver = upd.Release.Version
							}
							inlineTag(u.T("update.available_title")+" · v"+ver, s.Palette.Accent, s.Palette.Accent.Alpha(0.14))
						case updater.PhaseDownloading:
							ui.Text(u.T("update.downloading")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
						case updater.PhaseInstalling:
							ui.Text(u.T("update.installing")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
						case updater.PhaseError:
							inlineTag(u.T("update.failed_prefix")+upd.ErrorMessage, s.Palette.Danger, s.Palette.Danger.Alpha(0.14))
						default:
							ui.Text("v"+config.AppVersion).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
						}

						ui.Spacer()

						flatBtn(IconRotateCw, u.T("update.check_btn"), false, false).Disabled(busy).OnClick(func() {
							if busy {
								return
							}
							go func() {
								rel, avail, err := u.App.Updater.CheckForUpdates(false)
								if err != nil {
									u.App.NotifyErr(err.Error())
								} else if avail && rel != nil {
									u.App.NotifyOK(u.T("toast.update_available", "version", rel.Version))
								} else {
									u.App.NotifyOK(u.T("toast.update_up_to_date", "version", config.AppVersion))
								}
								u.Invalidate()
							}()
						})

						if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
							rel := upd.Release
							if rel.CanSelfUpdate {
								ui.PrimaryButton(u.T("update.install_btn")).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
									go func() {
										if err := u.App.Updater.DownloadAndInstall(); err != nil {
											u.App.NotifyErr(err.Error())
											u.Invalidate()
										}
									}()
								})
							}
							flatBtn(IconExternalLink, u.T("update.open_release_btn"), false, false).OnClick(func() {
								target := rel.HTMLURL
								if target == "" {
									target = updater.ReleasesPageURL
								}
								_ = mygo.Shell.OpenExternal(target)
							})
						}
					})

					if upd.Phase == updater.PhaseDownloading {
						frac := -1.0
						progText := format.FormatBytes(upd.Downloaded)
						if upd.Total > 0 {
							frac = float64(upd.Downloaded) / float64(upd.Total)
							progText += " / " + format.FormatBytes(upd.Total)
						}
						ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 14), s.Gap(4)).Children(func() {
							ui.Text(progText).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
							ui.ProgressBar(frac).Style(s.Width(s.Fill), s.Height(6))
						})
					}

					if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
						if !upd.Release.CanSelfUpdate {
							ui.Text(u.T("update.manual_hint")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning), s.Padding(0, 14, 10, 14))
						}
						if body := truncateReleaseNotes(upd.Release.Body); body != "" {
							ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 14, 14)).Children(func() {
								ui.Box().Style(s.Width(s.Fill), s.Padding(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).Children(func() {
									ui.Text(body).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
							})
						}
					}
				})
			})
	})
}

func truncateReleaseNotes(raw string) string {
	var lines []string
	for ln := range strings.SplitSeq(raw, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			lines = append(lines, t)
			if len(lines) >= 10 {
				break
			}
		}
	}
	joined := strings.Join(lines, "\n")
	if len(joined) > 600 {
		return joined[:600] + "..."
	}
	return joined
}
