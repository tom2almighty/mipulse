package ui

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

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
				u.iconBtn(IconFolderOpen, theme.ControlMD, u.App.Paths.DataDir).OnClick(func() {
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
				retLabels[i] = u.T("storage.retention_days", "days", strconv.FormatUint(uint64(d), 10))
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
					backends := u.backendsCache()
					if len(backends) > 1 {
						scopeLabels := make([]string, 0, 1+len(backends))
						scopeLabels = append(scopeLabels, u.T("common.all_backends"))
						for _, b := range backends {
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
			backends := u.backendsCache()
			if u.CleanupScopeIdx > 0 && u.CleanupScopeIdx-1 < len(backends) {
				id := backends[u.CleanupScopeIdx-1].ID
				scopePtr = &id
				scopeName = backends[u.CleanupScopeIdx-1].Name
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
									u.App.NotifyOK(u.T("toast.deleted_older_rows", "days", strconv.Itoa(days), "detail", strconv.FormatInt(det, 10), "daily", strconv.FormatInt(day, 10)))
								}
							case "removed_rules":
								u.App.Collector.ClearRemovedRuleBuffer(scopePtr)
								res, err := u.App.Store.ClearRemovedRuleData(scopePtr)
								switch {
								case err != nil:
									u.App.NotifyErr(err.Error())
								case res.CatalogDeleted == 0 && res.DetailDeleted == 0 && res.DailyDeleted == 0:
									u.App.NotifyOK(u.T("toast.no_removed_rules_data"))
								default:
									u.App.NotifyOK(u.T("toast.deleted_removed_rules",
										"catalog", strconv.FormatInt(res.CatalogDeleted, 10),
										"detail", strconv.FormatInt(res.DetailDeleted, 10),
										"daily", strconv.FormatInt(res.DailyDeleted, 10),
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
										u.App.NotifyOK(u.T("toast.deleted_range_rows", "detail", strconv.FormatInt(det, 10), "daily", strconv.FormatInt(day, 10)))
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
