package ui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/updater"
)

func (u *AppUI) renderSettingsPage(c *ui.Context, pal theme.Palette, isCompact bool) {
	ui.Scroll(c).Fill().Padding(pal.Metrics.PagePad).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(840).Gap(pal.Metrics.SectionGap).Children(func() {
				ui.Text(c, u.T("settings.title")).FontSize(pal.Metrics.PageTitleSize).Bold().TextColor(pal.UI.Text)

				if ui.Tabs(c, &u.SettingsSubTab,
					u.T("settings.tab_general"),
					u.T("settings.tab_appearance"),
					u.T("settings.tab_storage"),
					u.T("settings.tab_about"),
				).Changed() {
					if u.SettingsSubTab == 2 {
						u.RefreshStorageStatsAsync()
						u.RefreshBackendsAsync()
					}
				}

				switch u.SettingsSubTab {
				case 0:
					u.renderSettingsGeneral(c, pal)
				case 1:
					u.renderSettingsAppearance(c, pal)
				case 2:
					u.renderSettingsStorage(c, pal, isCompact)
				default:
					u.renderSettingsAbout(c, pal, isCompact)
				}
			})
		})
	})
}

func (u *AppUI) renderSettingsGeneral(c *ui.Context, pal theme.Palette) {
	cfg := u.App.Core.Config()
	snap := u.CoreSnap
	loc := u.Locale()
	caps := snap.Capabilities

	// 1. Launch at Login
	title := u.T("settings.autostart_title") + " · " + caps.PlatformName
	groupBox(c, pal, title, i18n.TunPrivilegeHint(loc, runtime.GOOS), func() {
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

		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.autostart_title")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Segmented(c, &curIdx, labels...).Changed() {
				chosen := levels[curIdx]
				delay := uint32(u.AutostartDelay)
				go func() {
					if err := u.App.Core.SetAutostart(chosen, delay); err != nil {
						u.App.NotifyErr(err.Error())
					} else {
						u.App.NotifyOK(i18n.FmtAutostartUpdated(loc, string(chosen), delay))
					}
					u.Invalidate()
				}()
			}
		})

		if caps.SupportsAutostartDelay {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, u.T("settings.autostart_delay")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
				ni := ui.NumberInput(c, &u.AutostartDelay, 0, 120, 5).Width(124).Label(u.T("settings.autostart_delay"))
				if (ni.Submitted() || (ni.Changed() && snap.Autostart.Level != platform.AutostartOff)) && snap.Autostart.Level != platform.AutostartOff {
					// Keep explicit Save button below for clean confirmation, or submit immediately on Enter.
					if ni.Submitted() {
						delay := uint32(u.AutostartDelay)
						lv := snap.Autostart.Level
						go func() {
							if err := u.App.Core.SetAutostart(lv, delay); err != nil {
								u.App.NotifyErr(err.Error())
							} else {
								u.App.NotifyOK(i18n.FmtAutostartUpdated(loc, string(lv), delay))
							}
							u.Invalidate()
						}()
					}
				}
				ui.Text(c, u.T("common.seconds_short")).FontSize(12).TextColor(pal.UI.TextMuted)
				dirty := uint32(u.AutostartDelay) != snap.Autostart.DelaySeconds
				if snap.Autostart.Level != platform.AutostartOff && dirty {
					if ui.PrimaryButton(c, u.T("common.save")).Clicked() {
						delay := uint32(u.AutostartDelay)
						lv := snap.Autostart.Level
						go func() {
							if err := u.App.Core.SetAutostart(lv, delay); err != nil {
								u.App.NotifyErr(err.Error())
							} else {
								u.App.NotifyOK(i18n.FmtAutostartUpdated(loc, string(lv), delay))
							}
							u.Invalidate()
						}()
					}
				}
			})
		}
	})

	// 2. Window & Tray
	trayOK := u.App.TrayAvailable.Load()
	groupBox(c, pal, u.T("settings.tray_behavior_title"), "", func() {
		closeDesc := u.T("settings.close_to_tray_desc")
		if !trayOK {
			closeDesc = u.T("settings.tray_unavailable_desc")
		}
		closeToTray := cfg.Ui.CloseToTray
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, u.T("settings.close_to_tray")).FontSize(13).TextColor(pal.UI.Text)
				ui.Text(c, closeDesc).FontSize(11).TextColor(pal.UI.TextMuted)
			})
			if ui.Switch(c, &closeToTray).Label(u.T("settings.close_to_tray")).Changed() {
				next := cfg
				next.Ui.CloseToTray = closeToTray
				_ = u.App.Core.SaveConfig(next)
			}
		})

		ui.Divider(c)

		autoDesc := u.T("settings.autostart_to_tray_desc")
		if !trayOK {
			autoDesc = u.T("settings.tray_unavailable_desc")
		} else if cfg.Ui.AutostartToTray && !cfg.Ui.CloseToTray {
			autoDesc = u.T("settings.autostart_to_tray_close_warn")
		}
		autoToTray := cfg.Ui.AutostartToTray
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, u.T("settings.autostart_to_tray")).FontSize(13).TextColor(pal.UI.Text)
				ui.Text(c, autoDesc).FontSize(11).TextColor(pal.UI.TextMuted)
			})
			if ui.Switch(c, &autoToTray).Label(u.T("settings.autostart_to_tray")).Changed() {
				next := cfg
				next.Ui.AutostartToTray = autoToTray
				_ = u.App.Core.SaveConfig(next)
				if autoToTray && snap.Autostart.Level != platform.AutostartOff {
					lv := snap.Autostart.Level
					delay := snap.Autostart.DelaySeconds
					go func() {
						_ = u.App.Core.SetAutostart(lv, delay)
						u.Invalidate()
					}()
				}
			}
		})
	})
}

func (u *AppUI) renderSettingsAppearance(c *ui.Context, pal theme.Palette) {
	cfg := u.App.Core.Config()
	loc := u.Locale()

	// 1. Theme Palette
	groupBox(c, pal, u.T("settings.theme_preset"), "", func() {
		modes := []config.ThemeSetting{config.ThemeSystem, config.ThemeLight, config.ThemeDark}
		modeIdx := 0
		for i, m := range modes {
			if m == cfg.Ui.Theme {
				modeIdx = i
				break
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.theme")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Segmented(c, &modeIdx, u.T("settings.theme_system"), u.T("settings.theme_light"), u.T("settings.theme_dark")).Changed() {
				next := cfg
				next.Ui.Theme = modes[modeIdx]
				_ = u.App.Core.SaveConfig(next)
				theme.SyncSource(next.Ui.Theme)
			}
		})

		presetIDs := make([]config.ThemePreset, 0, len(theme.Presets)+1)
		presetNames := make([]string, 0, len(theme.Presets)+1)
		for _, pr := range theme.Presets {
			presetIDs = append(presetIDs, pr.ID)
			presetNames = append(presetNames, theme.PresetDisplayName(loc, pr.ID))
		}
		presetIDs = append(presetIDs, config.PresetCustom)
		presetNames = append(presetNames, theme.PresetDisplayName(loc, config.PresetCustom))

		curPresetName := theme.PresetDisplayName(loc, cfg.Ui.ThemePreset)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.theme_preset")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Select(c, &curPresetName, presetNames).Width(210).Label(u.T("settings.theme_preset")).Changed() {
				for i, n := range presetNames {
					if n == curPresetName {
						next := cfg
						next.Ui.ThemePreset = presetIDs[i]
						_ = u.App.Core.SaveConfig(next)
						break
					}
				}
			}
		})

		if cfg.Ui.ThemePreset == config.PresetCustom {
			col := theme.AccentFor(cfg.Ui, pal.Dark)
			ui.Column(c).FillWidth().Gap(8).Padding(8).Background(pal.UI.Surface).Radius(pal.RadiusBase).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, u.T("settings.theme_custom_color")).FontSize(12).FontWeight(600).TextColor(pal.UI.Text).Grow(1)
					statusTag(c, strings.ToUpper(cfg.Ui.CustomPrimaryHex), pal.UI.Accent, pal.UI.Accent.Alpha(0.14))
				})
				if ui.ColorPicker(c, &col).Changed() {
					next := cfg
					next.Ui.CustomPrimaryHex = fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
					_ = u.App.Core.SaveConfig(next)
				}
			})
		}
	})

	// 2. Interface & Typography
	groupBox(c, pal, u.T("settings.interface_group"), "", func() {
		langs := []config.LanguageSetting{config.LangAuto, config.LangZhCN, config.LangEnUS}
		langIdx := 0
		for i, l := range langs {
			if l == cfg.Ui.Language {
				langIdx = i
				break
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.language")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Segmented(c, &langIdx, u.T("settings.language_auto"), "简体中文", "English").Changed() {
				next := cfg
				next.Ui.Language = langs[langIdx]
				_ = u.App.Core.SaveConfig(next)
			}
		})

		densities := []config.UiDensity{config.DensityCompact, config.DensityStandard, config.DensityComfortable}
		denIdx := 1
		for i, d := range densities {
			if d == cfg.Ui.UiDensity {
				denIdx = i
				break
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.ui_density")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Segmented(c, &denIdx, u.T("settings.density_compact"), u.T("settings.density_standard"), u.T("settings.density_large")).Changed() {
				next := cfg
				next.Ui.UiDensity = densities[denIdx]
				_ = u.App.Core.SaveConfig(next)
			}
		})

		radii := []config.RadiusPreset{config.RadiusNone, config.RadiusSharp, config.RadiusDefault, config.RadiusRounded, config.RadiusCustom}
		radIdx := 2
		for i, r := range radii {
			if r == cfg.Ui.RadiusPreset {
				radIdx = i
				break
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.radius")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Segmented(c, &radIdx,
				u.T("settings.radius_none"),
				u.T("settings.radius_sharp"),
				u.T("settings.radius_default"),
				u.T("settings.radius_rounded"),
				u.T("settings.radius_custom"),
			).Changed() {
				next := cfg
				next.Ui.RadiusPreset = radii[radIdx]
				_ = u.App.Core.SaveConfig(next)
			}
		})

		if cfg.Ui.RadiusPreset == config.RadiusCustom {
			val := float64(cfg.Ui.CustomRadiusPx)
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, u.T("settings.radius_custom_label")).FontSize(12).TextColor(pal.UI.TextMuted)
				if ui.Slider(c, &val, 0, 14).Step(1).Grow(1).Changed() {
					next := cfg
					next.Ui.CustomRadiusPx = uint8(val)
					_ = u.App.Core.SaveConfig(next)
				}
				ui.Text(c, fmt.Sprintf("%dpx", int(val))).FontSize(12).FontWeight(600).TextColor(pal.UI.Text).Width(36).TextAlign(ui.End)
			})
		}

		// Lazy-load system fonts on first render of Appearance tab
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
		sysDefault := u.T("settings.font_system_default")
		if len(u.FontOptions) > 0 {
			u.FontOptions[0] = sysDefault
		}
		curFont := cfg.Ui.FontFamily
		if curFont == "" {
			curFont = sysDefault
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("settings.font")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Combobox(c, &curFont, u.FontOptions).Width(210).Label(u.T("settings.font")).Changed() {
				next := cfg
				if curFont == sysDefault {
					next.Ui.FontFamily = ""
				} else {
					next.Ui.FontFamily = curFont
				}
				_ = u.App.Core.SaveConfig(next)
			}
		})
	})
}

func (u *AppUI) renderSettingsStorage(c *ui.Context, pal theme.Palette, isCompact bool) {
	cfg := u.App.Core.Config()
	stats := u.StorageStats

	// 1. SQLite Storage Maintenance
	groupBox(c, pal, u.T("storage.title"), "", func() {
		renderSizeStat := func() {
			cardBox(c, pal, 10).FillWidth().Background(pal.UI.Surface).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconHardDrive).Size(14, 14).TextColor(pal.UI.Accent)
					ui.Text(c, u.T("storage.db_size")).FontSize(11).TextColor(pal.UI.TextMuted)
				})
				ui.Text(c, format.FormatBytes(stats.DBSizeBytes+stats.WALSizeBytes)).FontSize(16).Bold().TextColor(pal.UI.Text)
				ui.Text(c, "DB "+format.FormatBytes(stats.DBSizeBytes)+" · WAL "+format.FormatBytes(stats.WALSizeBytes)).FontSize(10).TextColor(pal.UI.TextMuted)
			})
		}
		renderDetailStat := func() {
			cardBox(c, pal, 10).FillWidth().Background(pal.UI.Surface).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconClock).Size(14, 14).TextColor(pal.Chart[0])
					ui.Text(c, u.T("storage.detail_rows")).FontSize(11).TextColor(pal.UI.TextMuted)
				})
				ui.Text(c, format.FormatCount(stats.DetailRowCount)).FontSize(16).Bold().TextColor(pal.UI.Text)
			})
		}
		renderDailyStat := func() {
			cardBox(c, pal, 10).FillWidth().Background(pal.UI.Surface).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconCalendar).Size(14, 14).TextColor(pal.Chart[1])
					ui.Text(c, u.T("storage.summary_rows")).FontSize(11).TextColor(pal.UI.TextMuted)
				})
				ui.Text(c, format.FormatCount(stats.SummaryRowCount)).FontSize(16).Bold().TextColor(pal.UI.Text)
			})
		}

		if isCompact {
			renderSizeStat()
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Grow(1).Children(renderDetailStat)
				ui.Box(c).Grow(1).Children(renderDailyStat)
			})
		} else {
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.Box(c).Grow(1).Children(renderSizeStat)
				ui.Box(c).Grow(1).Children(renderDetailStat)
				ui.Box(c).Grow(1).Children(renderDailyStat)
			})
		}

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
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("storage.time_span")).FontSize(12).TextColor(pal.UI.TextMuted)
			ui.Spacer(c)
			ui.Text(c, spanStr).FontSize(12).TextColor(pal.UI.Text)
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("storage.db_path")).FontSize(12).TextColor(pal.UI.TextMuted)
			ui.Text(c, u.App.Paths.DBPath).FontSize(12).TextColor(pal.UI.Text).Grow(1).NoWrap().Ellipsis("...")
			if iconToggleButton(c, pal, IconFolderOpen, false, pal.UI.Accent, u.App.Paths.DataDir).Clicked() {
				_ = platform.OpenInFileManager(u.App.Paths.DataDir)
			}
		})

		retOpts := []uint32{7, 30, 90, 365}
		retLabels := make([]string, len(retOpts))
		retIdx := 1
		for i, d := range retOpts {
			retLabels[i] = u.T("storage.retention_days", "days", fmt.Sprint(d))
			if cfg.Monitor.RetentionDays == d {
				retIdx = i
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("storage.retention_title")).FontSize(13).TextColor(pal.UI.Text).Grow(1)
			if ui.Segmented(c, &retIdx, retLabels...).Changed() {
				next := cfg
				next.Monitor.RetentionDays = retOpts[retIdx]
				_ = u.App.Core.SaveConfig(next)
			}
		})

		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if ghostIconButton(c, pal, IconRotateCw, u.T("storage.flush"), false).Clicked() {
				go func() {
					if err := u.App.Collector.FlushAllBuckets(); err != nil {
						u.App.NotifyErr(err.Error())
					} else {
						u.App.NotifyOK(u.T("toast.flushed_buffer"))
						u.RefreshStorageStatsAsync()
					}
					u.Invalidate()
				}()
			}
			if ghostIconButton(c, pal, IconSparkles, u.T("storage.vacuum"), false).Clicked() {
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
			}
		})
	})

	// 2. Traffic Data Cleanup Card
	ui.Column(c).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Danger.Alpha(0.45)).
		Radius(pal.RadiusLarge).
		Padding(pal.Metrics.CardPad).
		Gap(10).
		Children(func() {
			sectionHeader(c, pal, IconAlertTriangle, u.T("storage.cleanup_title"), nil)

			if len(u.BackendsCache) > 1 {
				scopeLabels := []string{u.T("common.all_backends")}
				for _, b := range u.BackendsCache {
					scopeLabels = append(scopeLabels, b.Name)
				}
				if u.CleanupScopeIdx >= len(scopeLabels) {
					u.CleanupScopeIdx = 0
				}
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, u.T("storage.cleanup_scope")).FontSize(12).TextColor(pal.UI.TextMuted)
					ui.Segmented(c, &u.CleanupScopeIdx, scopeLabels...)
				})
			}

			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				for _, d := range []struct {
					days int
					key  string
				}{
					{7, "storage.older_7d"},
					{30, "storage.older_30d"},
					{90, "storage.older_90d"},
				} {
					if ui.Button(c, u.T(d.key)).Clicked() {
						u.ConfirmKind = "older"
						u.ConfirmDays = d.days
						u.ConfirmModalOpen = true
					}
				}
				ui.Spacer(c)
				if ghostIconButton(c, pal, IconTrash, u.T("storage.clear_all"), true).Clicked() {
					u.ConfirmKind = "all"
					u.ConfirmModalOpen = true
				}
			})

			ui.Divider(c)
			ui.Text(c, u.T("storage.range_title")).FontSize(12).TextColor(pal.UI.TextMuted)
			renderRangeRow := func() {
				ui.TextInput(c, &u.CleanupStartStr).Placeholder("YYYY-MM-DD").Width(135)
				ui.Text(c, "→").FontSize(12).TextColor(pal.UI.TextMuted)
				ui.TextInput(c, &u.CleanupEndStr).Placeholder("YYYY-MM-DD").Width(135)
				hasRange := strings.TrimSpace(u.CleanupStartStr) != "" || strings.TrimSpace(u.CleanupEndStr) != ""
				btn := ghostIconButton(c, pal, IconTrash, u.T("storage.clear_range"), true).Disabled(!hasRange)
				if btn.Clicked() && hasRange {
					if _, _, err := storage.ParseDateRangeMs(u.CleanupStartStr, u.CleanupEndStr); err != nil {
						u.App.NotifyErr(err.Error())
					} else {
						u.ConfirmKind = "range"
						u.ConfirmModalOpen = true
					}
				}
			}
			if isCompact {
				ui.Column(c).FillWidth().Gap(6).Children(renderRangeRow)
			} else {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(renderRangeRow)
			}
		})

	// Confirmation Modal
	ui.Modal(c, &u.ConfirmModalOpen, func() {
		var scopePtr *int64
		scopeName := u.T("common.all_backends")
		if u.CleanupScopeIdx > 0 && u.CleanupScopeIdx-1 < len(u.BackendsCache) {
			id := u.BackendsCache[u.CleanupScopeIdx-1].ID
			scopePtr = &id
			scopeName = u.BackendsCache[u.CleanupScopeIdx-1].Name
		}

		title := u.T("storage.confirm_clear_all_title")
		desc := u.T("storage.confirm_clear_all_desc") + " (" + scopeName + ")"
		if u.ConfirmKind == "range" {
			title = u.T("storage.confirm_clear_range_title")
			desc = u.T("storage.confirm_clear_range_desc") + " " + u.CleanupStartStr + " → " + u.CleanupEndStr + " (" + scopeName + ")"
		} else if u.ConfirmKind == "older" {
			title = u.T("storage.confirm_clear_range_title")
			desc = fmt.Sprintf("%s (%s, > %dd)", u.T("storage.confirm_clear_range_desc"), scopeName, u.ConfirmDays)
		}

		ui.Column(c).Width(360).Gap(12).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconAlertTriangle).Size(18, 18).TextColor(pal.Danger)
				ui.Text(c, title).FontSize(14).Bold().TextColor(pal.UI.Text)
			})
			ui.Text(c, desc).FontSize(12).TextColor(pal.UI.TextMuted)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, u.T("common.cancel")).Clicked() {
					u.ConfirmModalOpen = false
				}
				if ghostIconButton(c, pal, IconTrash, u.T("common.delete"), true).Clicked() {
					kind := u.ConfirmKind
					days := u.ConfirmDays
					sStr, eStr := u.CleanupStartStr, u.CleanupEndStr
					u.ConfirmModalOpen = false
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
				}
			})
		})
	})
}

func (u *AppUI) renderSettingsAbout(c *ui.Context, pal theme.Palette, isCompact bool) {
	cfg := u.App.Core.Config()
	upd := u.UpdateState

	cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Gap(12).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(52, 52).Background(pal.UI.Surface).Border(1, pal.UI.Border).Radius(pal.RadiusLarge).Center().Children(func() {
				ui.Image(c, IconLogo).Size(36, 36)
			})
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "mipulse").FontSize(16).Bold().TextColor(pal.UI.Text)
					statusTag(c, "v"+config.AppVersion, pal.UI.Accent, pal.UI.Accent.Alpha(0.14))
				})
				ui.Text(c, u.T("app.subtitle")).FontSize(12).TextColor(pal.UI.TextMuted)
			})
			if ghostIconButton(c, pal, IconExternalLink, u.T("about.open_github"), false).Clicked() {
				_ = mygo.Shell.OpenExternal("https://github.com/" + updater.RepoSlug)
			}
		})

		ui.Text(c, u.T("about.description")).FontSize(12).TextColor(pal.UI.Text)

		renderKV := func(k, v string) {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, k).FontSize(11).TextColor(pal.UI.TextMuted)
				ui.Text(c, v).FontSize(12).FontWeight(600).TextColor(pal.UI.Text)
			})
		}
		if isCompact {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				renderKV(u.T("about.version"), "v"+config.AppVersion)
				renderKV(u.T("about.license"), "AGPL-3.0-only")
				renderKV(u.T("about.tech_stack"), "Go · MyGo · SQLite")
			})
		} else {
			ui.Row(c).FillWidth().Gap(24).Children(func() {
				renderKV(u.T("about.version"), "v"+config.AppVersion)
				renderKV(u.T("about.license"), "AGPL-3.0-only")
				renderKV(u.T("about.tech_stack"), "Go · MyGo · SQLite")
			})
		}
	})

	groupBox(c, pal, u.T("update.section_title"), "", func() {
		autoCheck := cfg.Ui.AutoCheckUpdates
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, u.T("update.auto_check")).FontSize(13).TextColor(pal.UI.Text)
				ui.Text(c, u.T("update.auto_check_desc")).FontSize(11).TextColor(pal.UI.TextMuted)
			})
			if ui.Switch(c, &autoCheck).Label(u.T("update.auto_check")).Changed() {
				next := cfg
				next.Ui.AutoCheckUpdates = autoCheck
				_ = u.App.Core.SaveConfig(next)
			}
		})

		ui.Divider(c)

		busy := upd.Phase == updater.PhaseChecking || upd.Phase == updater.PhaseDownloading || upd.Phase == updater.PhaseInstalling
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			switch upd.Phase {
			case updater.PhaseChecking:
				ui.Text(c, u.T("update.checking")).FontSize(12).TextColor(pal.UI.TextMuted)
			case updater.PhaseUpToDate:
				statusTag(c, u.T("update.up_to_date"), pal.Success, pal.Success.Alpha(0.14))
			case updater.PhaseAvailable:
				ver := ""
				if upd.Release != nil {
					ver = upd.Release.Version
				}
				statusTag(c, u.T("update.available_title")+" · v"+ver, pal.UI.Accent, pal.UI.Accent.Alpha(0.14))
			case updater.PhaseDownloading:
				ui.Text(c, u.T("update.downloading")).FontSize(12).TextColor(pal.UI.Accent)
			case updater.PhaseInstalling:
				ui.Text(c, u.T("update.installing")).FontSize(12).TextColor(pal.UI.Accent)
			case updater.PhaseError:
				statusTag(c, u.T("update.failed_prefix")+upd.ErrorMessage, pal.Danger, pal.Danger.Alpha(0.14))
			default:
				ui.Text(c, "v"+config.AppVersion).FontSize(12).TextColor(pal.UI.TextMuted)
			}

			ui.Spacer(c)

			if ghostIconButton(c, pal, IconRotateCw, u.T("update.check_btn"), false).Disabled(busy).Clicked() && !busy {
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
			}

			if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
				if upd.Release.CanSelfUpdate {
					if ui.PrimaryButton(c, u.T("update.install_btn")).Clicked() {
						go func() {
							if err := u.App.Updater.DownloadAndInstall(); err != nil {
								u.App.NotifyErr(err.Error())
								u.Invalidate()
							}
						}()
					}
				}
				if ghostIconButton(c, pal, IconExternalLink, u.T("update.open_release_btn"), false).Clicked() {
					target := upd.Release.HTMLURL
					if target == "" {
						target = updater.ReleasesPageURL
					}
					_ = mygo.Shell.OpenExternal(target)
				}
			}
		})

		if upd.Phase == updater.PhaseDownloading {
			frac := -1.0
			progText := format.FormatBytes(upd.Downloaded)
			if upd.Total > 0 {
				frac = float64(upd.Downloaded) / float64(upd.Total)
				progText += " / " + format.FormatBytes(upd.Total)
			}
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, progText).FontSize(11).TextColor(pal.UI.TextMuted)
				ui.Progress(c, frac).FillWidth().Height(6)
			})
		}

		if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
			if !upd.Release.CanSelfUpdate {
				ui.Text(c, u.T("update.manual_hint")).FontSize(11).TextColor(pal.Warning)
			}
			if body := truncateReleaseNotes(upd.Release.Body); body != "" {
				cardBox(c, pal, 10).FillWidth().Background(pal.UI.Surface).Children(func() {
					ui.Text(c, body).FontSize(11).TextColor(pal.UI.TextMuted)
				})
			}
		}
	})
}

func truncateReleaseNotes(raw string) string {
	var lines []string
	for _, ln := range strings.Split(raw, "\n") {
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
