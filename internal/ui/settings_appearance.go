package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/theme"
)

var (
	customAccentActiveStyle = s.Of(
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.Accent),
		s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Accent.Alpha(0.35)}),
	)
	customAccentInactiveStyle = s.Of(
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
)

func (u *AppUI) renderSettingsAppearance(palMemo *ui.Memo[theme.Palette], _ ui.Reader[ui.Size], _ *ui.Memo[bool]) {
	initCfg := u.App.Core.Config()
	initHex := initCfg.Ui.CustomAccent
	if live := u.LiveCustomAccent.Peek(); live != "" {
		initHex = live
	}
	customColorSig := ui.NewSignal(theme.ParseCustomAccent(initHex, palMemo.Peek().UI.Accent))

	// 1. Appearance (Color Mode Window Previews + AppKit Accent Swatches)
	u.flatSection(u.T("settings.appearance_group"), func() {
		// Color Mode selector with miniature macOS-style window previews
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10)).Children(func() {
			ui.Text(func() string { u.UIRev.Get(); return u.T("settings.theme") }).
				Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))

			ui.Dynamic(func() {
				u.ThemeRev.Get()
				u.UIRev.Get()
				cfg := u.App.Core.Config()
				accentColor := palMemo.Get().UI.Accent

				modes := []struct {
					mode  config.ThemeSetting
					label string
				}{
					{config.ThemeSystem, u.T("settings.theme_system")},
					{config.ThemeLight, u.T("settings.theme_light")},
					{config.ThemeDark, u.T("settings.theme_dark")},
				}

				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
					for _, m := range modes {
						item := m
						selected := cfg.Ui.Theme == item.mode

						ringColor := s.Palette.Border
						ringW := float32(1)
						if selected {
							ringColor = s.Palette.Accent
							ringW = 2
						}

						card := ui.ButtonBase().
							Style(
								s.Grow(1),
								s.MinWidth(96),
								s.MaxWidth(156),
								s.Direction(s.Vertical),
								s.Align(s.Center),
								s.Gap(6),
								s.Cursor(s.CursorPointer),
							)
						card.Children(func() {
							ui.Box().
								Style(
									s.Width(s.Fill),
									s.Height(62),
									s.Radius(theme.RadiusLG),
									s.BorderWidth(ringW),
									s.BorderColor(ringColor),
									s.Overflow(s.Clip),
								).
								Children(func() {
									renderAppearanceMiniPreview(item.mode, accentColor)
								})
							lblAttrs := []s.Attr{s.FontSize(theme.TextSM), s.NoWrap(true)}
							if selected {
								lblAttrs = append(lblAttrs, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
							} else {
								lblAttrs = append(lblAttrs, s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
							}
							ui.Text(item.label).Style(lblAttrs...)
						})
						card.OnClick(func() {
							next := u.App.Core.Config()
							next.Ui.Theme = item.mode
							_ = u.App.Core.SaveConfig(next)
							theme.SyncSource(next.Ui.Theme)
							u.bumpTheme()
						})
					}
				})
			})
		})

		ui.Divider()

		// AppKit circular accent color swatches + permanently mounted native ColorWell
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(theme.Space4)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string { u.UIRev.Get(); return u.T("settings.accent_color") }).
					Style(
						s.FontWeight(s.Medium),
						s.TextColor(s.Palette.Text),
						s.SingleLine(true),
						s.Ellipsis("..."),
					)
				ui.Text(func() string {
					u.ThemeRev.Get()
					u.UIRev.Get()
					live := u.LiveCustomAccent.Get()
					cfg := u.App.Core.Config()
					activeAccent := cfg.Ui.Accent
					if activeAccent == "" {
						activeAccent = config.AccentSystem
					}
					if live != "" || activeAccent == config.AccentCustom {
						hex := live
						if hex == "" {
							hex = theme.FormatHexRGB(theme.ParseCustomAccent(cfg.Ui.CustomAccent, palMemo.Get().UI.Accent))
						}
						return u.T("settings.accent_custom") + " · " + hex
					}
					return u.T(theme.FindAccent(activeAccent).LabelKey)
				}).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
			})

			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Dynamic(func() {
					u.ThemeRev.Get()
					u.UIRev.Get()
					live := u.LiveCustomAccent.Get()
					cfg := u.App.Core.Config()
					dark := palMemo.Get().Dark
					activeAccent := cfg.Ui.Accent
					if activeAccent == "" {
						activeAccent = config.AccentSystem
					}
					if live != "" {
						activeAccent = config.AccentCustom
					}

					for _, sp := range theme.AccentSpecs {
						spec := sp
						selected := activeAccent == spec.ID
						col := spec.Light
						if dark {
							col = spec.Dark
						}
						if spec.ID == config.AccentSystem && selected {
							col = palMemo.Get().UI.Accent
						}

						swatch := ui.ButtonBase().
							Tooltip(u.T(spec.LabelKey)).
							Style(
								s.Width(22),
								s.Height(22),
								s.Radius(11),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Cursor(s.CursorPointer),
								s.NoShrink(true),
							)

						switch {
						case selected:
							swatch.Style(
								s.Background(col),
								s.BorderWidth(2),
								s.BorderColor(s.Palette.Background),
								s.Shadow(s.BoxShadow{Spread: 1.5, Color: col}),
							)
							swatch.Children(func() {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.RGB(255, 255, 255)))
							})
						case spec.ID == config.AccentSystem:
							// Subtle ring indicator for unselected System accent
							swatch.Style(
								s.Background(s.Palette.Surface),
								s.BorderWidth(1.5),
								s.BorderColor(col),
							)
							swatch.Children(func() {
								ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(col))
							})
						default:
							swatch.Style(s.Background(col))
						}

						swatch.OnClick(func() {
							u.cancelPendingAccentSave()
							u.LiveCustomAccent.Set("")
							next := u.App.Core.Config()
							next.Ui.Accent = spec.ID
							_ = u.App.Core.SaveConfig(next)
							u.bumpTheme()
						})
					}
				})

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border), s.NoShrink(true))

				ui.ColorWell(customColorSig).
					Label(func() string { u.UIRev.Get(); return u.T("settings.accent_custom") }).
					Tooltip(func() string { u.UIRev.Get(); return u.T("settings.accent_custom") }).
					Style(
						s.AlignSelf(s.Center),
						s.Cursor(s.CursorPointer),
						s.Dynamic(func() s.Attr {
							u.ThemeRev.Get()
							if u.LiveCustomAccent.Get() != "" || u.App.Core.Config().Ui.Accent == config.AccentCustom {
								return customAccentActiveStyle
							}
							return customAccentInactiveStyle
						}),
					).
					OnChange(func() {
						picked := customColorSig.Peek()
						opaque := s.RGB(picked.R, picked.G, picked.B)
						if picked.A != 255 {
							customColorSig.Set(opaque)
						}
						hex := theme.FormatHexRGB(opaque)
						live := u.LiveCustomAccent.Peek()
						cfg := u.App.Core.Config()
						if live == hex || (live == "" && cfg.Ui.Accent == config.AccentCustom && strings.EqualFold(cfg.Ui.CustomAccent, hex)) {
							return
						}
						u.LiveCustomAccent.Set(hex)
						u.bumpTheme()
						u.scheduleCustomAccentSave(hex)
					})
			})
		})
	})

	// 2. Interface Language & Font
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

	u.flatSection(u.T("settings.interface_group"), func() {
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

		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string { u.UIRev.Get(); return u.T("settings.font") }).
					Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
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
}

func renderAppearanceMiniPreview(mode config.ThemeSetting, accent s.Color) {
	renderHalf := func(dark bool, showDots bool) {
		sideBg := s.Hex("#F5F5F7")
		mainBg := s.Hex("#FFFFFF")
		lineCol := s.Hex("#D9D9DE")
		cardBg := s.Hex("#F4F4F5")
		if dark {
			sideBg = s.Hex("#1C1C20")
			mainBg = s.Hex("#141416")
			lineCol = s.Hex("#3F3F46")
			cardBg = s.Hex("#27272A")
		}
		ui.Row().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().
				Style(s.Width(28), s.Height(s.Fill), s.Background(sideBg), s.BorderWidth(0, 1, 0, 0), s.BorderColor(lineCol), s.Padding(7, 5), s.Gap(4)).
				Children(func() {
					if showDots {
						ui.Row().Style(s.Gap(2.5), s.Margin(0, 0, 3, 0)).Children(func() {
							ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Hex("#FF5F57")))
							ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Hex("#FEBC2E")))
							ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Hex("#28C840")))
						})
					}
					ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(2), s.Background(accent.Alpha(0.24)))
					ui.Box().Style(s.Width(s.Percent(78)), s.Height(4), s.Radius(2), s.Background(lineCol))
					ui.Box().Style(s.Width(s.Percent(62)), s.Height(4), s.Radius(2), s.Background(lineCol.Alpha(0.7)))
				})
			ui.Column().
				Style(s.Grow(1), s.Height(s.Fill), s.Background(mainBg), s.Padding(7, 7), s.Gap(5)).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Box().Style(s.Width(26), s.Height(5), s.Radius(2), s.Background(lineCol))
						ui.Spacer()
						ui.Box().Style(s.Width(12), s.Height(5), s.Radius(2), s.Background(accent))
					})
					ui.Box().
						Style(s.Width(s.Fill), s.Grow(1), s.Radius(3), s.Background(cardBg), s.BorderWidth(1), s.BorderColor(lineCol.Alpha(0.8)), s.Padding(4), s.Align(s.End)).
						Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(2.5), s.Align(s.End)).Children(func() {
								ui.Box().Style(s.Grow(1), s.Height(s.Percent(68)), s.Radius(1.5), s.Background(accent))
								ui.Box().Style(s.Grow(1), s.Height(s.Percent(45)), s.Radius(1.5), s.Background(accent.Alpha(0.55)))
								ui.Box().Style(s.Grow(1), s.Height(s.Percent(88)), s.Radius(1.5), s.Background(accent))
								ui.Box().Style(s.Grow(1), s.Height(s.Percent(58)), s.Radius(1.5), s.Background(accent.Alpha(0.55)))
							})
						})
				})
		})
	}

	if mode == config.ThemeSystem {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderHalf(false, true)
			renderHalf(true, false)
		})
		return
	}
	renderHalf(mode == config.ThemeDark, true)
}
