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
	pad := float32(20)
	if isCompact {
		pad = 14
	}

	ui.Scroll(c).Fill().TrackScroll(&u.MainScroll).Padding(pad, 24).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(760).Gap(18).Children(func() {
				if flatTabs(c, &u.SettingsSubTab,
					u.T("settings.tab_general"),
					u.T("settings.tab_appearance"),
					u.T("settings.tab_storage"),
					u.T("settings.tab_about"),
				) {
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
	t := c.Theme()
	cfg := u.App.Core.Config()
	snap := u.CoreSnap
	loc := u.Locale()
	caps := snap.Capabilities

	// 1. Launch at Login
	title := u.T("settings.autostart_title") + " · " + caps.PlatformName
	flatSection(c, title, i18n.TunPrivilegeHint(loc, runtime.GOOS), func() {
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

		settingRow(c, u.T("settings.autostart_title"), "", func() {
			if flatSegmented(c, pal, &curIdx, labels...) {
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
			ui.Divider(c)
			settingRow(c, u.T("settings.autostart_delay"), "", func() {
				ni := ui.NumberInput(c, &u.AutostartDelay, 0, 120, 5).Width(116).Label(u.T("settings.autostart_delay"))
				if ni.Submitted() && snap.Autostart.Level != platform.AutostartOff {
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
				ui.Text(c, u.T("common.seconds_short")).FontSize(12).TextColor(t.TextMuted)
				dirty := uint32(u.AutostartDelay) != snap.Autostart.DelaySeconds
				if snap.Autostart.Level != platform.AutostartOff && dirty {
					if ui.PrimaryButton(c, u.T("common.save")).Cursor(ui.CursorPointer).Clicked() {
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
	flatSection(c, u.T("settings.tray_behavior_title"), "", func() {
		closeDesc := u.T("settings.close_to_tray_desc")
		if !trayOK {
			closeDesc = u.T("settings.tray_unavailable_desc")
		}
		closeToTray := cfg.Ui.CloseToTray
		settingRow(c, u.T("settings.close_to_tray"), closeDesc, func() {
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
		settingRow(c, u.T("settings.autostart_to_tray"), autoDesc, func() {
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
	t := c.Theme()
	cfg := u.App.Core.Config()

	// 1. Theme & Accent
	flatSection(c, u.T("settings.theme_preset"), "", func() {
		modes := []config.ThemeSetting{config.ThemeSystem, config.ThemeLight, config.ThemeDark}
		modeIdx := 0
		for i, m := range modes {
			if m == cfg.Ui.Theme {
				modeIdx = i
				break
			}
		}
		settingRow(c, u.T("settings.theme"), "", func() {
			if flatSegmented(c, pal, &modeIdx, u.T("settings.theme_system"), u.T("settings.theme_light"), u.T("settings.theme_dark")) {
				next := cfg
				next.Ui.Theme = modes[modeIdx]
				_ = u.App.Core.SaveConfig(next)
				theme.SyncSource(next.Ui.Theme)
			}
		})

		ui.Divider(c)

		settingRow(c, u.T("settings.theme_preset"), "", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				for i, pr := range theme.Presets {
					presetID := pr.ID
					selected := cfg.Ui.ThemePreset == presetID
					swatchCol := pr.LightAccent
					if pal.Dark {
						swatchCol = pr.DarkAccent
					}

					sw := ui.ButtonBase(c).
						Size(22, 22).
						Radius(11).
						Background(swatchCol).
						Center().
						Cursor(ui.CursorPointer).
						Key(i)

					if selected {
						sw.Border(2, t.Text)
						sw.Children(func() {
							ui.Icon(c, IconCheck).Size(11, 11).TextColor(t.AccentText)
						})
					} else {
						sw.Border(1, t.Border)
					}

					if sw.Clicked() {
						next := cfg
						next.Ui.ThemePreset = presetID
						_ = u.App.Core.SaveConfig(next)
					}
				}

				isCustom := cfg.Ui.ThemePreset == config.PresetCustom
				customBtn := flatBtn(c, IconPalette, u.T("settings.theme_custom"), isCustom, false)
				if customBtn.Clicked() {
					u.CustomColorOpen = !u.CustomColorOpen
				}

				ui.Popover(c, customBtn, &u.CustomColorOpen, func() {
					col := theme.AccentFor(cfg.Ui, pal.Dark)
					ui.Column(c).Width(240).Padding(10).Gap(8).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, u.T("settings.theme_custom_color")).FontSize(12).FontWeight(600).TextColor(t.Text).Grow(1)
							hexStr := strings.ToUpper(cfg.Ui.CustomPrimaryHex)
							if hexStr == "" {
								hexStr = fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
							}
							inlineTag(c, hexStr, t.Accent, t.Accent.Alpha(0.12))
						})
						if ui.ColorPicker(c, &col).Changed() {
							next := cfg
							next.Ui.ThemePreset = config.PresetCustom
							next.Ui.CustomPrimaryHex = fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
							_ = u.App.Core.SaveConfig(next)
						}
					})
				})
			})
		})
	})

	// 2. Language & Font
	flatSection(c, u.T("settings.interface_group"), "", func() {
		langs := []config.LanguageSetting{config.LangAuto, config.LangZhCN, config.LangEnUS}
		langIdx := 0
		for i, l := range langs {
			if l == cfg.Ui.Language {
				langIdx = i
				break
			}
		}
		settingRow(c, u.T("settings.language"), "", func() {
			if flatSegmented(c, pal, &langIdx, u.T("settings.language_auto"), "简体中文", "English") {
				next := cfg
				next.Ui.Language = langs[langIdx]
				_ = u.App.Core.SaveConfig(next)
			}
		})

		ui.Divider(c)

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

		settingRow(c, u.T("settings.font"), "", func() {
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
	t := c.Theme()
	cfg := u.App.Core.Config()
	stats := u.StorageStats

	// 1. SQLite Storage Stats & Retention
	flatSection(c, u.T("storage.title"), "", func() {
		renderStatCell := func(label, mainVal, subVal string) {
			ui.Column(c).Grow(1).MinWidth(0).Padding(12, 14).Gap(3).Children(func() {
				ui.Text(c, label).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
				ui.Text(c, mainVal).FontSize(16).FontWeight(600).FontFeatures("tnum").TextColor(t.Text).SingleLine()
				if subVal != "" {
					ui.Text(c, subVal).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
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
			renderStatCell(
				u.T("storage.detail_rows"),
				format.FormatCount(stats.DetailRowCount),
				"",
			)
		}
		renderSummary := func() {
			renderStatCell(
				u.T("storage.summary_rows"),
				format.FormatCount(stats.SummaryRowCount),
				"",
			)
		}

		if isCompact {
			ui.Column(c).FillWidth().Children(func() {
				renderDB()
				ui.Divider(c)
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
					renderDetail()
					ui.Divider(c)
					renderSummary()
				})
			})
		} else {
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
				renderDB()
				ui.Divider(c)
				renderDetail()
				ui.Divider(c)
				renderSummary()
			})
		}

		ui.Divider(c)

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
		settingRow(c, u.T("storage.time_span"), "", func() {
			ui.Text(c, spanStr).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
		})

		ui.Divider(c)

		settingRow(c, u.T("storage.db_path"), u.App.Paths.DBPath, func() {
			if iconBtn(c, IconFolderOpen, 28, false, t.Accent, u.App.Paths.DataDir).Clicked() {
				_ = platform.OpenInFileManager(u.App.Paths.DataDir)
			}
		})

		ui.Divider(c)

		retOpts := []uint32{7, 30, 90, 365}
		retLabels := make([]string, len(retOpts))
		retIdx := 1
		for i, d := range retOpts {
			retLabels[i] = u.T("storage.retention_days", "days", fmt.Sprint(d))
			if cfg.Monitor.RetentionDays == d {
				retIdx = i
			}
		}
		settingRow(c, u.T("storage.retention_title"), "", func() {
			if flatSegmented(c, pal, &retIdx, retLabels...) {
				next := cfg
				next.Monitor.RetentionDays = retOpts[retIdx]
				_ = u.App.Core.SaveConfig(next)
			}
		})

		ui.Divider(c)

		ui.Row(c).FillWidth().Padding(10, 14).Gap(8).AlignItems(ui.Center).Children(func() {
			if flatBtn(c, IconRotateCw, u.T("storage.flush"), false, false).Clicked() {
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
			if flatBtn(c, IconSparkles, u.T("storage.vacuum"), false, false).Clicked() {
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

	// 2. Traffic Data Cleanup
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Text(c, u.T("storage.cleanup_title")).FontSize(12).FontWeight(600).TextColor(t.TextMuted).Padding(0, 2)
		ui.Column(c).
			FillWidth().
			Background(t.Background).
			Border(1, t.Danger.Alpha(0.35)).
			Radius(6).
			Padding(14).
			Gap(10).
			Children(func() {
				if len(u.BackendsCache) > 1 {
					scopeLabels := []string{u.T("common.all_backends")}
					for _, b := range u.BackendsCache {
						scopeLabels = append(scopeLabels, b.Name)
					}
					if u.CleanupScopeIdx >= len(scopeLabels) {
						u.CleanupScopeIdx = 0
					}
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, u.T("storage.cleanup_scope")).FontSize(12).TextColor(t.TextMuted)
						flatSegmented(c, pal, &u.CleanupScopeIdx, scopeLabels...)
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
						if ui.Button(c, u.T(d.key)).Cursor(ui.CursorPointer).Clicked() {
							u.ConfirmKind = "older"
							u.ConfirmDays = d.days
							u.ConfirmModalOpen = true
						}
					}
					if ui.Button(c, u.T("storage.clear_removed_rules")).Cursor(ui.CursorPointer).Clicked() {
						u.ConfirmKind = "removed_rules"
						u.ConfirmModalOpen = true
					}
					ui.Spacer(c)
					if flatBtn(c, IconTrash, u.T("storage.clear_all"), false, true).Clicked() {
						u.ConfirmKind = "all"
						u.ConfirmModalOpen = true
					}
				})

				ui.Divider(c)
				ui.Text(c, u.T("storage.range_title")).FontSize(12).TextColor(t.TextMuted)
				renderRangeRow := func() {
					ui.DateInput(c, &u.CleanupStartDate).Cursor(ui.CursorPointer)
					ui.Text(c, "→").FontSize(12).TextColor(t.TextMuted)
					ui.DateInput(c, &u.CleanupEndDate).Cursor(ui.CursorPointer)
					if flatBtn(c, IconTrash, u.T("storage.clear_range"), false, true).Clicked() {
						if u.CleanupEndDate.Before(u.CleanupStartDate) {
							u.App.NotifyErr(u.T("storage.range_required"))
						} else {
							u.CleanupStartStr = u.CleanupStartDate.Format("2006-01-02")
							u.CleanupEndStr = u.CleanupEndDate.Format("2006-01-02")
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
		} else if u.ConfirmKind == "removed_rules" {
			title = u.T("storage.confirm_clear_removed_rules_title")
			desc = u.T("storage.confirm_clear_removed_rules_desc") + " (" + scopeName + ")"
		}

		ui.Column(c).Width(360).Gap(12).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconAlertTriangle).Size(18, 18).TextColor(t.Danger)
				ui.Text(c, title).FontSize(14).Bold().TextColor(t.Text)
			})
			ui.Text(c, desc).FontSize(12).TextColor(t.TextMuted)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, u.T("common.cancel")).Cursor(ui.CursorPointer).Clicked() {
					u.ConfirmModalOpen = false
				}
				if flatBtn(c, IconTrash, u.T("common.delete"), false, true).Clicked() {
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
				}
			})
		})
	})
}

func (u *AppUI) renderSettingsAbout(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	cfg := u.App.Core.Config()
	upd := u.UpdateState

	flatSection(c, "", "", func() {
		ui.Column(c).FillWidth().Padding(14).Gap(12).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(44, 44).Background(t.Surface).Border(1, t.Border).Radius(8).Center().Shrink(0).Children(func() {
					ui.Image(c, IconLogo).Size(28, 28)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "mipulse").FontSize(15).FontWeight(600).TextColor(t.Text)
						inlineTag(c, "v"+config.AppVersion, t.Accent, t.Accent.Alpha(0.12))
					})
					ui.Text(c, u.T("app.subtitle")).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("...")
				})
				if flatBtn(c, IconExternalLink, u.T("about.open_github"), false, false).Clicked() {
					_ = mygo.Shell.OpenExternal("https://github.com/" + updater.RepoSlug)
				}
			})

			ui.Text(c, u.T("about.description")).FontSize(12).TextColor(t.Text)

			renderKV := func(k, v string) {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, k).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, v).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(t.Text)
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
	})

	flatSection(c, u.T("update.section_title"), "", func() {
		autoCheck := cfg.Ui.AutoCheckUpdates
		settingRow(c, u.T("update.auto_check"), u.T("update.auto_check_desc"), func() {
			if ui.Switch(c, &autoCheck).Label(u.T("update.auto_check")).Changed() {
				next := cfg
				next.Ui.AutoCheckUpdates = autoCheck
				_ = u.App.Core.SaveConfig(next)
			}
		})

		ui.Divider(c)

		busy := upd.Phase == updater.PhaseChecking || upd.Phase == updater.PhaseDownloading || upd.Phase == updater.PhaseInstalling
		ui.Row(c).FillWidth().Padding(10, 14).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			switch upd.Phase {
			case updater.PhaseChecking:
				ui.Text(c, u.T("update.checking")).FontSize(12).TextColor(t.TextMuted)
			case updater.PhaseUpToDate:
				inlineTag(c, u.T("update.up_to_date"), t.Success, t.Success.Alpha(0.14))
			case updater.PhaseAvailable:
				ver := ""
				if upd.Release != nil {
					ver = upd.Release.Version
				}
				inlineTag(c, u.T("update.available_title")+" · v"+ver, t.Accent, t.Accent.Alpha(0.14))
			case updater.PhaseDownloading:
				ui.Text(c, u.T("update.downloading")).FontSize(12).TextColor(t.Accent)
			case updater.PhaseInstalling:
				ui.Text(c, u.T("update.installing")).FontSize(12).TextColor(t.Accent)
			case updater.PhaseError:
				inlineTag(c, u.T("update.failed_prefix")+upd.ErrorMessage, t.Danger, t.Danger.Alpha(0.14))
			default:
				ui.Text(c, "v"+config.AppVersion).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
			}

			ui.Spacer(c)

			if flatBtn(c, IconRotateCw, u.T("update.check_btn"), false, false).Disabled(busy).Clicked() && !busy {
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
					if ui.PrimaryButton(c, u.T("update.install_btn")).Cursor(ui.CursorPointer).Clicked() {
						go func() {
							if err := u.App.Updater.DownloadAndInstall(); err != nil {
								u.App.NotifyErr(err.Error())
								u.Invalidate()
							}
						}()
					}
				}
				if flatBtn(c, IconExternalLink, u.T("update.open_release_btn"), false, false).Clicked() {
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
			ui.Column(c).FillWidth().Padding(0, 14, 12, 14).Gap(4).Children(func() {
				ui.Text(c, progText).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
				ui.Progress(c, frac).FillWidth().Height(6)
			})
		}

		if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
			if !upd.Release.CanSelfUpdate {
				ui.Text(c, u.T("update.manual_hint")).FontSize(11).TextColor(t.Warning).Padding(0, 14, 10, 14)
			}
			if body := truncateReleaseNotes(upd.Release.Body); body != "" {
				ui.Column(c).FillWidth().Padding(0, 14, 14, 14).Children(func() {
					ui.Box(c).FillWidth().Padding(10).Background(t.Surface).Border(1, t.Border).Radius(6).Children(func() {
						ui.Text(c, body).FontSize(11).TextColor(t.TextMuted)
					})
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
