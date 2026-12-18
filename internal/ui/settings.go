package ui

import (
	"context"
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

func (u *AppUI) renderSettingsPage(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	ui.ScrollView().
		ScrollbarAxes(false, true).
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
					ui.DynamicOn(u.Locale, func(_ string) {
						u.shTabs(u.SettingsSubTabSig, false, func(idx int) {
							u.SettingsSubTab = idx
							if idx == 2 {
								u.RefreshStorageStatsAsync()
								u.RefreshBackendsAsync()
							}
						},
							TabItem{Label: u.T("settings.tab_general")},
							TabItem{Label: u.T("settings.tab_appearance")},
							TabItem{Label: u.T("settings.tab_storage")},
							TabItem{Label: u.T("settings.tab_about")},
						)
					})

					ui.DynamicOn(u.SettingsSubTabSig.Get, func(subTab int) {
						switch subTab {
						case 0:
							u.renderSettingsGeneral()
						case 1:
							u.renderSettingsAppearance(palMemo, sizeReader, isCompactMemo)
						case 2:
							u.renderSettingsStorage(sizeReader, isCompactMemo)
						default:
							u.renderSettingsAbout(isCompactMemo)
						}
					})
				})
			})
		})
}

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

func (u *AppUI) renderSettingsAppearance(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	// 1. Theme Palette & Color Mode
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 2), s.Gap(8)).Children(func() {
			ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_preset") }).
				Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Grow(1))

			ui.DynamicOn(u.Locale, func(_ string) {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					u.shBtn(BtnGhost, IconExternalLink, u.T("settings.theme_open_tweakcn")).OnClick(func() {
						_ = mygo.Shell.OpenExternal("https://tweakcn.com/editor/theme")
					})
					u.shBtn(BtnSecondary, IconPlus, u.T("settings.theme_import_btn")).OnClick(func() {
						u.ThemeImportErr.Set("")
						u.ThemeImportBusy.Set(false)
						u.ThemeImportOpen.Set(true)
					})
				})
			})
		})

		ui.Column().
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Overflow(s.Clip)).
			Children(func() {
				// Light / Dark / System mode
				ui.Dynamic(func() {
					u.ThemeRev.Get()
					u.UIRev.Get()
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
						u.flatSegmented(modeIdx, func(idx int) {
							next := u.App.Core.Config()
							next.Ui.Theme = modes[idx]
							_ = u.App.Core.SaveConfig(next)
							theme.SyncSource(next.Ui.Theme)
							u.bumpTheme()
						}, u.T("settings.theme_system"), u.T("settings.theme_light"), u.T("settings.theme_dark"))
					})
				})

				ui.Divider()

				// Built-in Shadcn/tweakcn presets + User-imported Custom Themes (3-col wide, 2-col compact)
				ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10)).Children(func() {
					ui.Dynamic(func() {
						u.ThemeRev.Get()
						u.UIRev.Get()
						compact := isCompactMemo.Get()
						cfg := u.App.Core.Config()
						allThemes := theme.AllThemes(cfg.Ui.CustomThemes)
						activeID := theme.FindTheme(cfg.Ui.ThemePreset, cfg.Ui.CustomThemes).ID

						renderCard := func(st theme.ShadcnTheme) {
							th := st
							isSelected := activeID == th.ID
							toneOf := func() theme.ShadcnTone {
								if palMemo.Get().Dark {
									return th.Dark
								}
								return th.Light
							}
							previewRad := th.Light.RadiusPx * 0.55
							if previewRad > 10 {
								previewRad = 10
							}

							borderAttr := s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border))
							bgAttr := s.Background(func() s.Color { return u.pal().CardBg })
							if isSelected {
								borderAttr = s.Of(s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent))
								bgAttr = s.Background(s.Palette.Accent.Alpha(0.06))
							}

							selectTheme := func() {
								next := u.App.Core.Config()
								next.Ui.ThemePreset = th.ID
								_ = u.App.Core.SaveConfig(next)
								u.bumpTheme()
							}

							ui.Column().
								Style(
									s.Grow(1),
									s.MinWidth(0),
									s.Padding(8),
									s.Gap(7),
									s.Radius(func() float32 { return u.pal().RadiusLG }),
									bgAttr,
									borderAttr,
									s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.65))),
								).
								Children(func() {
									// Clickable miniature window preview (--sidebar + --background + --card + --primary + --chart-1..5)
									previewBtn := ui.ButtonBase().
										Style(
											s.Width(s.Fill),
											s.Height(48),
											s.Radius(previewRad),
											s.BorderWidth(1),
											s.BorderColor(func() s.Color { return toneOf().Border }),
											s.Overflow(s.Clip),
											s.Cursor(s.CursorPointer),
										)
									previewBtn.Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
											// Mini sidebar (--sidebar + --sidebar-accent + --primary)
											ui.Column().
												Style(
													s.Width(34),
													s.Height(s.Fill),
													s.Background(func() s.Color { return toneOf().Sidebar }),
													s.BorderColor(func() s.Color { return toneOf().Border }),
													s.BorderWidth(0, 1, 0, 0),
													s.Padding(6, 5),
													s.Gap(4),
												).
												Children(func() {
													ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(2), s.Background(func() s.Color { return toneOf().Primary }))
													ui.Box().Style(s.Width(s.Percent(78)), s.Height(4), s.Radius(2), s.Background(func() s.Color { return toneOf().SidebarAccent }))
													ui.Box().Style(s.Width(s.Percent(60)), s.Height(4), s.Radius(2), s.Background(func() s.Color { return toneOf().SidebarForeground.Alpha(0.32) }))
												})
											// Mini main canvas (--background + --card + --chart-1..5)
											ui.Column().
												Style(
													s.Grow(1),
													s.Height(s.Fill),
													s.Background(func() s.Color { return toneOf().Background }),
													s.Padding(6, 7),
													s.Gap(5),
												).
												Children(func() {
													ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
														ui.Box().Style(s.Width(28), s.Height(5), s.Radius(2), s.Background(func() s.Color { return toneOf().Foreground.Alpha(0.78) }))
														ui.Spacer()
														ui.Box().Style(s.Width(14), s.Height(5), s.Radius(2), s.Background(func() s.Color { return toneOf().Primary }))
													})
													ui.Row().
														Style(
															s.Width(s.Fill),
															s.Grow(1),
															s.Padding(4, 5),
															s.Gap(3),
															s.Align(s.End),
															s.Radius(min(previewRad*0.6, 5)),
															s.Background(func() s.Color { return toneOf().Card }),
															s.BorderWidth(1),
															s.BorderColor(func() s.Color { return toneOf().Border.Alpha(0.85) }),
														).
														Children(func() {
															ui.Box().Style(s.Grow(1), s.Height(s.Percent(78)), s.Radius(1.5), s.Background(func() s.Color { return toneOf().Chart[0] }))
															ui.Box().Style(s.Grow(1), s.Height(s.Percent(52)), s.Radius(1.5), s.Background(func() s.Color { return toneOf().Chart[1] }))
															ui.Box().Style(s.Grow(1), s.Height(s.Percent(92)), s.Radius(1.5), s.Background(func() s.Color { return toneOf().Chart[2] }))
															ui.Box().Style(s.Grow(1), s.Height(s.Percent(64)), s.Radius(1.5), s.Background(func() s.Color { return toneOf().Chart[3] }))
															ui.Box().Style(s.Grow(1), s.Height(s.Percent(44)), s.Radius(1.5), s.Background(func() s.Color { return toneOf().Chart[4] }))
														})
												})
										})
									})
									previewBtn.OnClick(selectTheme)

									// Card footer: Clickable Name/Subtitle + sibling delete button + active check
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
										titleBtn := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer))
										titleBtn.Children(func() {
											ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
												ui.Text(th.Name).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
												ui.Text(fmt.Sprintf("%s · %.0fpx", th.Subtitle, th.Light.RadiusPx)).
													Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
											})
										})
										titleBtn.OnClick(selectTheme)
										if !th.BuiltIn {
											delBtn := u.iconBtn(IconTrash, 20, false, s.Palette.Danger, u.T("settings.theme_delete_tip"))
											delBtn.OnClick(func() {
												next := u.App.Core.Config()
												filtered := make([]config.CustomTheme, 0, len(next.Ui.CustomThemes))
												for _, ct := range next.Ui.CustomThemes {
													if config.ThemePreset(ct.ID) != th.ID {
														filtered = append(filtered, ct)
													}
												}
												next.Ui.CustomThemes = filtered
												if next.Ui.ThemePreset == th.ID {
													next.Ui.ThemePreset = config.PresetDefault
												}
												_ = u.App.Core.SaveConfig(next)
												u.App.NotifyOK(u.T("settings.theme_deleted_ok"))
												u.bumpTheme()
												u.bumpUI()
											})
										}
										if isSelected {
											ui.Box().
												Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
												Children(func() {
													ui.Icon(IconCheck).Style(s.Width(10), s.Height(10), s.TextColor(s.Palette.AccentText))
												})
										}
									})
								})
						}

						cols := 3
						if compact {
							cols = 2
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for r := 0; r < len(allThemes); r += cols {
								ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
									for c := 0; c < cols; c++ {
										if r+c < len(allThemes) {
											renderCard(allThemes[r+c])
										} else {
											ui.Box().Style(s.Grow(1), s.MinWidth(0))
										}
									}
								})
							}
						})
					})

					ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_radius_follow") }).
						Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
				})
			})
	})

	u.renderThemeImportDialog(sizeReader)

	// 2. Language & Font
	if !u.FontsLoaded {
		u.FontsLoaded = true
		sysDefault := u.T("settings.font_system_default")
		opts := []string{sysDefault}
		for _, ff := range ui.FontFamilies() {
			if !strings.HasPrefix(ff.Name, "@") && ff.Name != "" && !strings.EqualFold(ff.Name, theme.WindowsFlagFontFamily) {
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
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Overflow(s.Clip)).
			Children(func() {
				ui.Dynamic(func() {
					u.UIRev.Get()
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
						u.flatSegmented(langIdx, func(idx int) {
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
							Style(s.FontSize(theme.TextBase), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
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
							u.bumpTheme()
						})
				})
			})
	})
}

func (u *AppUI) renderSettingsStorage(sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	// 1. SQLite Storage Stats & Retention
	ui.Dynamic(func() {
		u.DataRev.Get()
		u.UIRev.Get()
		isCompact := isCompactMemo.Get()
		cfg := u.App.Core.Config()
		stats := u.StorageStats

		u.flatSection(u.T("storage.title"), "", func() {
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

			// Detailed database size breakdown by table/segment (guides cleanup & VACUUM)
			if len(stats.Breakdown) > 0 {
				pal := u.pal()
				var totalBytes int64
				for _, item := range stats.Breakdown {
					totalBytes += item.Bytes
				}
				segColor := func(key string) s.Color {
					switch key {
					case "traffic_detail":
						return pal.Chart[0]
					case "traffic_daily":
						return pal.Chart[1]
					case "rule_data":
						return pal.Chart[2]
					case "match_records":
						return pal.Chart[3]
					case "wal":
						return pal.Info
					case "freelist":
						return pal.Warning
					default:
						return pal.Others
					}
				}
				segLabel := func(key string) string {
					return u.T("storage.seg_" + key)
				}

				ui.Divider()
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(u.T("storage.breakdown_title")).Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
						ui.Spacer()
						if stats.FreelistBytes > 0 {
							inlineTag(u.T("storage.reclaimable_hint", "size", format.FormatBytes(stats.FreelistBytes)), pal.Warning, pal.Warning.Alpha(0.14))
						}
					})

					// Stacked proportion bar
					if totalBytes > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Height(7), s.Radius(3.5), s.Overflow(s.Clip), s.Gap(1), s.Background(pal.Muted)).Children(func() {
							for _, item := range stats.Breakdown {
								if item.Bytes <= 0 {
									continue
								}
								pct := float32(item.Bytes) * 100 / float32(totalBytes)
								if pct < 1.0 {
									pct = 1.0
								}
								ui.Box().
									Tooltip(fmt.Sprintf("%s: %s (%.1f%%)", segLabel(item.Key), format.FormatBytes(item.Bytes), float64(item.Bytes)*100/float64(totalBytes))).
									Style(s.Width(s.Percent(pct)), s.Height(s.Fill), s.Background(segColor(item.Key)))
							}
						})
					}

					// Segment breakdown rows
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for _, item := range stats.Breakdown {
							var pct float64
							if totalBytes > 0 {
								pct = float64(item.Bytes) * 100 / float64(totalBytes)
							}
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Radius(2), s.Background(segColor(item.Key)), s.NoShrink(true))
								ui.Text(segLabel(item.Key)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextXS), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
								if item.Rows >= 0 {
									ui.Text(u.T("storage.rows_count", "count", format.FormatCount(item.Rows))).
										Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true))
								}
								ui.Text(format.FormatBytes(item.Bytes)).
									Style(s.Width(68), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
								ui.Text(format.FormatShare(pct)).
									Style(s.Width(44), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
							})
						}
					})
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
				u.iconBtn(IconFolderOpen, theme.ControlMD, false, s.Palette.Accent, u.App.Paths.DataDir).OnClick(func() {
					_ = platform.OpenInFileManager(u.App.Paths.DataDir)
				})
			})

			ui.Divider()

			retOpts := []uint32{3, 7, 30, 90}
			if cfg.Monitor.RetentionDays == 365 {
				retOpts = append(retOpts, 365)
			}
			retLabels := make([]string, len(retOpts))
			retIdx := 1
			for i, d := range retOpts {
				retLabels[i] = u.T("storage.retention_days", "days", fmt.Sprint(d))
				if cfg.Monitor.RetentionDays == d {
					retIdx = i
				}
			}
			settingRow(u.T("storage.retention_title"), u.T("storage.retention_desc"), func() {
				u.flatSegmented(retIdx, func(idx int) {
					next := u.App.Core.Config()
					next.Monitor.RetentionDays = retOpts[idx]
					_ = u.App.Core.SaveConfig(next)
					u.bumpUI()
				}, retLabels...)
			})

			ui.Divider()

			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
				u.flatBtn(IconRotateCw, u.T("storage.flush"), false, false).OnClick(func() {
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
				u.flatBtn(IconSparkles, u.T("storage.vacuum"), false, false).OnClick(func() {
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
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Padding(14), s.Gap(10)).
			Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					if len(u.BackendsCache) > 1 {
						scopeLabels := []string{u.T("common.all_backends")}
						for _, b := range u.BackendsCache {
							scopeLabels = append(scopeLabels, b.Name)
						}
						if u.CleanupScopeIdx >= len(scopeLabels) {
							u.CleanupScopeIdx = 0
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Text(u.T("storage.cleanup_scope")).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted))
							u.flatSegmented(u.CleanupScopeIdx, func(idx int) {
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
						u.flatBtn(IconTrash, u.T("storage.clear_all"), false, true).OnClick(func() {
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
						u.flatBtn(IconTrash, u.T("storage.clear_range"), false, true).OnClick(func() {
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

	// Confirmation Dialog (overflow-safe responsive modal)
	u.shDialog(u.ConfirmModalOpen, sizeReader, 400, func() {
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

			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.Space3)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space2), s.Align(s.Center)).Children(func() {
					ui.Icon(IconAlertTriangle).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Danger), s.NoShrink(true))
					ui.Text(title).Style(s.FontSize(theme.TextMD), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
				})
				ui.Text(desc).Style(s.Width(s.Fill), s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space2), s.Justify(s.End)).Children(func() {
					ui.Button(u.T("common.cancel")).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
						u.ConfirmModalOpen.Set(false)
					})
					u.flatBtn(IconTrash, u.T("common.delete"), false, true).OnClick(func() {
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
		u.flatSection("", "", func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(44), s.Height(44), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
						ui.Image(IconLogo).Style(s.Width(28), s.Height(28))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text("mipulse").Style(s.FontSize(15), s.FontWeight(600), s.TextColor(s.Palette.Text))
							monoTag("v"+config.AppVersion, s.Palette.Accent, s.Palette.Accent.Alpha(0.12), 0)
						})
						ui.Text(u.T("app.subtitle")).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
					})
					u.flatBtn(IconExternalLink, u.T("about.open_github"), false, false).OnClick(func() {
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
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Overflow(s.Clip)).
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

						u.flatBtn(IconRotateCw, u.T("update.check_btn"), false, false).Disabled(busy).OnClick(func() {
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
							u.flatBtn(IconExternalLink, u.T("update.open_release_btn"), false, false).OnClick(func() {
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

func (u *AppUI) renderThemeImportDialog(sizeReader ui.Reader[ui.Size]) {
	applyImported := func(name, sourceURL, raw string, parsed theme.ShadcnTheme) {
		finalName := strings.TrimSpace(name)
		if finalName == "" {
			finalName = parsed.Name
		}
		id := fmt.Sprintf("custom:%d", time.Now().UnixMilli())
		next := u.App.Core.Config()
		next.Ui.CustomThemes = append(next.Ui.CustomThemes, config.CustomTheme{
			ID:        id,
			Name:      finalName,
			SourceURL: sourceURL,
			Raw:       raw,
		})
		next.Ui.ThemePreset = config.ThemePreset(id)
		_ = u.App.Core.SaveConfig(next)

		u.ThemeImportBusy.Set(false)
		u.ThemeImportErr.Set("")
		u.ThemeImportName.Set("")
		u.ThemeImportCSS.Set("")
		u.ThemeImportURL.Set("")
		u.ThemeImportOpen.Set(false)
		u.App.NotifyOK(u.T("settings.theme_imported_ok", "name", finalName))
		u.bumpTheme()
		u.bumpUI()
	}

	submitImport := func() {
		if u.ThemeImportBusy.Peek() {
			return
		}
		u.ThemeImportErr.Set("")
		customName := strings.TrimSpace(u.ThemeImportName.Peek())

		if u.ThemeImportTabSig.Peek() == 0 {
			raw := strings.TrimSpace(u.ThemeImportCSS.Peek())
			parsed, err := theme.ParseTheme(raw, customName)
			if err != nil {
				u.ThemeImportErr.Set(err.Error())
				return
			}
			applyImported(customName, "", raw, parsed)
			return
		}

		rawURL := strings.TrimSpace(u.ThemeImportURL.Peek())
		u.ThemeImportBusy.Set(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			resolvedURL, raw, parsed, err := theme.FetchThemeFromURL(ctx, rawURL)
			if w := u.Window(); w != nil && !w.IsDestroyed() {
				w.Update(func() {
					if err != nil {
						u.ThemeImportBusy.Set(false)
						u.ThemeImportErr.Set(err.Error())
						return
					}
					applyImported(customName, resolvedURL, raw, parsed)
				})
			}
		}()
	}

	u.shDialog(u.ThemeImportOpen, sizeReader, 540, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			// Header
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_import_title") }).
					Style(s.FontSize(theme.TextMD), s.FontWeight(600), s.TextColor(s.Palette.Text))
				ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_import_desc") }).
					Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
			})

			// Mode switch: Paste CSS / JSON vs Fetch URL
			ui.DynamicOn(u.Locale, func(_ string) {
				u.shSegmented(u.ThemeImportTabSig, func(_ int) {
					u.ThemeImportErr.Set("")
				}, u.T("settings.theme_import_tab_css"), u.T("settings.theme_import_tab_url"))
			})

			// Optional Name input
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme_name_label") }).
					Style(s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.TextMuted))
				ui.TextInput(u.ThemeImportName).
					Placeholder(func() string { u.UIRev.Get(); return u.T("settings.theme_name_placeholder") }).
					Style(s.Width(s.Fill))
			})

			// Tab 0: Paste CSS / JSON
			ui.Show(func() bool { return u.ThemeImportTabSig.Get() == 0 }, func() {
				ui.TextArea(u.ThemeImportCSS).
					Placeholder(func() string { u.UIRev.Get(); return u.T("settings.theme_css_placeholder") }).
					Style(
						s.Width(s.Fill),
						s.Height(180),
						s.Font(theme.MonoFont),
						s.FontSize(theme.TextXS),
					)
			}, func() {
				// Tab 1: Fetch URL
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.TextInput(u.ThemeImportURL).
						Placeholder(func() string { u.UIRev.Get(); return u.T("settings.theme_url_placeholder") }).
						Style(s.Width(s.Fill), s.Font(theme.MonoFont), s.FontSize(theme.TextSM)).
						OnKey(func(ev ui.KeyEvent) bool {
							if ev.Key == ui.KeyEnter && ev.Mods == 0 {
								submitImport()
								return true
							}
							return false
						})
					ui.Text("https://tweakcn.com/r/themes/<slug>.json").
						Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
				})
			})

			// Inline validation / fetch error banner
			ui.Show(func() bool { return u.ThemeImportErr.Get() != "" }, func() {
				ui.Box().
					Style(
						s.Width(s.Fill),
						s.Padding(8, 10),
						s.Radius(func() float32 { return u.pal().Radius }),
						s.Background(s.Palette.Danger.Alpha(0.10)),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Danger.Alpha(0.35)),
					).
					Children(func() {
						ui.Text(u.ThemeImportErr).
							Style(s.Width(s.Fill), s.FontSize(theme.TextXS), s.TextColor(s.Palette.Danger))
					})
			})

			// Footer actions
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spacer()
				u.shBtn(BtnSecondary, nil, u.T("common.cancel")).
					Disabled(u.ThemeImportBusy).
					OnClick(func() {
						u.ThemeImportOpen.Set(false)
					})
				ui.PrimaryButton(func() string {
					u.UIRev.Get()
					if u.ThemeImportBusy.Get() {
						return u.T("settings.theme_fetching")
					}
					return u.T("settings.theme_import_confirm")
				}).
					Disabled(u.ThemeImportBusy).
					Style(s.Cursor(s.CursorPointer)).
					OnClick(submitImport)
			})
		})
	})
}
