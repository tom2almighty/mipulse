package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/theme"
)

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
											delBtn := u.iconBtn(IconTrash, 20, u.T("settings.theme_delete_tip"))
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
