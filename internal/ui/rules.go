package ui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func formatRuleLastHitShort(tsMs int64) string {
	if tsMs <= 0 {
		return "-"
	}
	t := time.UnixMilli(tsMs).Local()
	now := time.Now().Local()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("01-02")
}

func formatRuleLastHitFull(tsMs int64) string {
	if tsMs <= 0 {
		return "-"
	}
	return time.UnixMilli(tsMs).Local().Format("2006-01-02 15:04:05")
}

func formatRuleDisplayLabel(r storage.RuleStatsRow) string {
	if r.Payload == "" {
		return r.RuleType
	}
	return r.Payload
}

func (u *AppUI) syncRulesManual(isCompact bool) {
	if !u.RuleSyncing.CompareAndSwap(false, true) {
		return
	}
	var backendID *int64
	if u.SelectedBackendID != nil {
		cp := *u.SelectedBackendID
		backendID = &cp
	}
	go func() {
		defer func() {
			u.RuleSyncing.Store(false)
			if w := u.Window(); w != nil && !w.IsDestroyed() {
				w.Update(func() {
					u.TriggerOverviewQuery(true, isCompact)
				})
			} else {
				u.TriggerOverviewQuery(true, isCompact)
			}
			u.Invalidate()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		u.App.Collector.SyncRulesNow(ctx, backendID)
	}()
}

func (u *AppUI) renderRulesPage(c *ui.Context, pal theme.Palette, winW, winH float32, isCompact bool) {
	t := c.Theme()
	snap := u.RuleSnap
	ov := snap.Overview

	wsW := u.workspaceWidth(winW, isCompact)
	isNarrow := isCompact || wsW < 780

	listH := winH - 300
	if isCompact {
		listH = winH - 360
	}
	if listH < 260 {
		listH = 260
	}

	ui.Column(c).Fill().Children(func() {
		// 1. Top KPI strip
		u.renderRulesKPIRibbon(c, pal, ov, isCompact)
		ui.Divider(c)

		// 2. Filter, Search, Test & Sync toolbar
		ui.Row(c).
			FillWidth().
			Padding(8, 20).
			BorderWidth(0, 0, 1, 0).
			BorderColor(t.Border).
			Gap(8).
			AlignItems(ui.Center).
			Wrap().
			Shrink(0).
			Children(func() {
				if flatSegmented(c, pal, &u.RuleFilterIdx,
					u.T("rules.filter_all"),
					u.T("rules.filter_hit"),
					u.T("rules.filter_zero_hit"),
					u.T("rules.filter_disabled"),
				) {
					u.SelectedRuleKey = ""
					u.RulesListState.ScrollTo(0, ui.Start)
					u.TriggerOverviewQuery(true, isCompact)
				}

				if len(snap.Proxies) > 1 {
					allLbl := u.T("rules.proxy_all")
					opts := make([]string, 0, len(snap.Proxies)+1)
					opts = append(opts, allLbl)
					opts = append(opts, snap.Proxies...)
					cur := allLbl
					if u.RuleProxyFilter != "" {
						found := false
						for _, p := range snap.Proxies {
							if p == u.RuleProxyFilter {
								cur = p
								found = true
								break
							}
						}
						if !found {
							u.RuleProxyFilter = ""
						}
					}
					if ui.Select(c, &cur, opts).Width(116).Label(allLbl).Changed() {
						if cur == allLbl {
							u.RuleProxyFilter = ""
						} else {
							u.RuleProxyFilter = cur
						}
						u.SelectedRuleKey = ""
						u.RulesListState.ScrollTo(0, ui.Start)
						u.TriggerOverviewQuery(true, isCompact)
					}
				}

				sw := float32(200)
				if isCompact {
					sw = 150
				}
				if ui.TextInput(c, &u.RuleSearchQuery).Width(sw).Placeholder(u.T("rules.search_placeholder")).Label(u.T("rules.search_placeholder")).Changed() {
					u.RulesListState.ScrollTo(0, ui.Start)
				}

				ui.Spacer(c)

				if flatBtn(c, IconSearch, u.T("rules.test_btn"), u.RuleTestModalOpen, false).Clicked() {
					u.RuleTestModalOpen = true
				}

				syncMs := u.AggStatus.LastRulesSyncMs
				if !isCompact {
					metaText := u.T("rules.auto_sync_interval")
					if syncMs > 0 {
						metaText = u.T("rules.last_sync", "time", time.UnixMilli(syncMs).Local().Format("15:04:05"))
					}
					ui.Text(c, metaText).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
				}

				syncing := u.RuleSyncing.Load()
				syncLabel := u.T("rules.sync_now")
				if syncing {
					syncLabel = u.T("rules.syncing")
				}
				if flatBtn(c, IconRotateCw, syncLabel, syncing, false).Clicked() && !syncing {
					u.syncRulesManual(isCompact)
				}
			})

		// Filter rows by search text
		q := strings.ToLower(strings.TrimSpace(u.RuleSearchQuery))
		filtered := snap.Rows
		if q != "" {
			filtered = make([]storage.RuleStatsRow, 0, len(snap.Rows))
			for _, r := range snap.Rows {
				if strings.Contains(strings.ToLower(r.RuleType), q) ||
					strings.Contains(strings.ToLower(r.Payload), q) ||
					strings.Contains(strings.ToLower(r.Proxy), q) {
					filtered = append(filtered, r)
				}
			}
		}

		if isNarrow {
			ui.Scroll(c).Grow(1).FillWidth().TrackScroll(&u.MainScroll).Children(func() {
				if u.SelectedRuleKey != "" && snap.SelectedRow != nil {
					u.renderRulesInspector(c, pal, snap, true, isCompact, wsW-40)
				} else {
					u.renderRulesListSection(c, pal, snap, filtered, isCompact, listH)
				}
			})
		} else {
			inspectorW := wsW * 0.36
			if inspectorW < 310 {
				inspectorW = 310
			} else if inspectorW > 420 {
				inspectorW = 420
			}

			ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					u.renderRulesListSection(c, pal, snap, filtered, isCompact, listH)
				})
				ui.Divider(c)
				ui.Scroll(c).Width(inspectorW).Shrink(0).TrackScroll(&u.RulesInspectorScroll).Children(func() {
					u.renderRulesInspector(c, pal, snap, false, isCompact, inspectorW-40)
				})
			})
		}
	})

	u.renderRuleTesterModal(c, pal)
}

func (u *AppUI) renderRulesKPIRibbon(c *ui.Context, pal theme.Palette, ov storage.RuleOverviewStats, isCompact bool) {
	t := c.Theme()

	renderCell := func(label, mainVal, subVal string, footer func(), onClick func()) {
		content := func() {
			ui.Column(c).FillWidth().Padding(14, 18).Gap(3).Children(func() {
				ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(t.TextMuted).SingleLine().Ellipsis("...")
				ui.Text(c, mainVal).FontSize(20).FontWeight(600).FontFeatures("tnum").TextColor(t.Text).SingleLine()
				if subVal != "" {
					ui.Text(c, subVal).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine().Ellipsis("...")
				}
				if footer != nil {
					footer()
				}
			})
		}

		if onClick != nil {
			b := ui.ButtonBase(c).Grow(1).MinWidth(0).Cursor(ui.CursorPointer)
			b.Draw(func(painter *ui.Painter, r ui.Rect) {
				if b.Hovered() {
					painter.Fill(r, t.SurfaceHover.Alpha(0.55), 0)
				}
			})
			b.Children(content)
			if b.Clicked() {
				onClick()
			}
			return
		}
		ui.Box(c).Grow(1).MinWidth(0).Children(content)
	}

	var hitRate float64
	totalEvals := ov.TotalHits + ov.TotalMisses
	if totalEvals > 0 {
		hitRate = float64(ov.TotalHits) / float64(totalEvals)
	}

	c1 := func() {
		renderCell(
			u.T("rules.kpi_total_rules"),
			format.FormatCount(ov.TotalRules),
			u.T("rules.kpi_matched_sub", "matched", format.FormatCount(ov.MatchedRules), "zero", format.FormatCount(ov.ZeroHitRules)),
			nil,
			nil,
		)
	}
	c2 := func() {
		renderCell(
			u.T("rules.kpi_total_hits"),
			format.FormatCount(ov.TotalHits),
			u.T("rules.kpi_misses_sub", "misses", format.FormatCount(ov.TotalMisses)),
			nil,
			nil,
		)
	}
	c3 := func() {
		nonFallback := ov.TotalHits - ov.MatchHits
		if nonFallback < 0 {
			nonFallback = 0
		}
		renderCell(
			u.T("rules.kpi_match_fallback"),
			format.FormatPercent(ov.MatchShare),
			u.T("rules.kpi_match_sub", "hits", format.FormatCount(ov.MatchHits), "rate", format.FormatPercent(hitRate)),
			func() {
				ui.Box(c).Padding(4, 0, 0, 0).FillWidth().Children(func() {
					ratioBar(c, pal, nonFallback, ov.MatchHits, 3.5)
				})
			},
			nil,
		)
	}
	c4 := func() {
		var zeroRatio float64
		if ov.TotalRules > 0 {
			zeroRatio = float64(ov.ZeroHitRules) / float64(ov.TotalRules)
		}
		renderCell(
			u.T("rules.kpi_zero_hit"),
			format.FormatCount(ov.ZeroHitRules),
			u.T("rules.kpi_zero_share", "pct", format.FormatPercent(zeroRatio)),
			nil,
			func() {
				if u.RuleFilterIdx != 2 {
					u.RuleFilterIdx = 2
					u.SelectedRuleKey = ""
					u.RulesListState.ScrollTo(0, ui.Start)
					u.TriggerOverviewQuery(true, isCompact)
				}
			},
		)
	}

	if isCompact {
		ui.Column(c).FillWidth().Shrink(0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
				c1()
				ui.Divider(c)
				c2()
			})
			ui.Divider(c)
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
				c3()
				ui.Divider(c)
				c4()
			})
		})
		return
	}

	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Shrink(0).Children(func() {
		c1()
		ui.Divider(c)
		c2()
		ui.Divider(c)
		c3()
		ui.Divider(c)
		c4()
	})
}

func (u *AppUI) renderRulesListSection(c *ui.Context, pal theme.Palette, snap storage.RuleAnalyticsSnapshot, rows []storage.RuleStatsRow, isCompact bool, listH float32) {
	t := c.Theme()

	var maxHits int64 = 1
	for _, r := range rows {
		if r.HitCount > maxHits {
			maxHits = r.HitCount
		}
	}

	ui.Column(c).FillWidth().Padding(12, 20).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, u.T("explorer.active_items")+": "+format.FormatCount(int64(len(rows)))).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
			ui.Spacer(c)
		})

		if len(rows) == 0 {
			if u.AggStatus.Connected && !snap.Overview.HasSupport && snap.Overview.TotalRules == 0 {
				emptyState(c, IconAlertTriangle, u.T("rules.unsupported_title"), u.T("rules.unsupported_desc"))
			} else if snap.Overview.TotalRules > 0 || strings.TrimSpace(u.RuleSearchQuery) != "" || u.RuleFilterIdx != 0 || u.RuleProxyFilter != "" {
				emptyState(c, IconListChecks, u.T("rules.empty_filtered"), "")
			} else {
				emptyState(c, IconListChecks, u.T("rules.empty_title"), u.T("rules.empty_desc"))
			}
			return
		}

		sortBtn := func(label string, target storage.RuleSortBy, w float32, align ui.Align, asc bool) {
			active := u.RuleSortBy == target
			fg := t.TextMuted
			if active {
				fg = t.Accent
				if asc {
					label = "↑ " + label
				} else {
					label = "↓ " + label
				}
			}
			b := ui.ButtonBase(c).Width(w).Height(22).Padding(0, 4).Shrink(0).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(fg).TextAlign(align).NoWrap()
			})
			if b.Clicked() {
				u.RuleSortBy = target
				u.TriggerOverviewQuery(true, isCompact)
			}
		}

		// Table header: first column is clickable rule-order (#) sort
		ui.Row(c).FillWidth().Padding(4, 10).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Gap(6).AlignItems(ui.Center).Children(func() {
			sortBtn("#", storage.RuleSortIndex, 42, ui.Start, true)
			ui.Text(c, u.T("rules.col_rule")).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Grow(1).MinWidth(0)
			if !isCompact {
				ui.Text(c, u.T("rules.col_proxy")).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(82).TextAlign(ui.End).NoWrap().Shrink(0)
			}
			sortBtn(u.T("rules.col_hits"), storage.RuleSortHits, 60, ui.End, false)
			if !isCompact {
				ui.Text(c, u.T("rules.col_share")).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(46).TextAlign(ui.End).NoWrap().Shrink(0)
				sortBtn(u.T("rules.col_misses"), storage.RuleSortMisses, 60, ui.End, false)
				sortBtn(u.T("rules.col_rate"), storage.RuleSortHitRate, 52, ui.End, false)
				sortBtn(u.T("rules.col_last_hit"), storage.RuleSortLastHit, 54, ui.End, false)
			}
		})

		u.RulesListState.KeepOffset = true
		u.RulesListState.Key = func(i int) any {
			if i >= 0 && i < len(rows) {
				return rows[i].Key
			}
			return i
		}

		ui.List(c, &u.RulesListState, len(rows), func(i int) {
			r := rows[i]
			selected := r.Key == u.SelectedRuleKey
			var ratio float64
			if r.HitCount > 0 && maxHits > 0 {
				ratio = math.Sqrt(float64(r.HitCount) / float64(maxHits))
			}

			btn := ui.ButtonBase(c).
				FillWidth().
				Height(34).
				MarginBottom(2).
				Radius(6).
				Cursor(ui.CursorPointer)

			btn.Draw(func(painter *ui.Painter, rect ui.Rect) {
				if selected {
					painter.Fill(rect, t.Accent.Alpha(0.12), 6)
				} else if btn.Pressed() {
					painter.Fill(rect, t.SurfacePressed, 6)
				} else if btn.Hovered() {
					painter.Fill(rect, t.SurfaceHover, 6)
				}

				fillW := rect.W * float32(ratio)
				if fillW > 2 {
					alpha := float32(0.08)
					if selected {
						alpha = 0.16
					}
					barCol := t.Accent
					if r.IsMatch {
						barCol = pal.Up
					}
					painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, barCol.Alpha(alpha), 6)
				}

				if selected {
					painter.Fill(ui.Rect{X: rect.X + 2, Y: rect.Y + 6, W: 2.5, H: rect.H - 12}, t.Accent, 1)
				}
			})

			btn.Children(func() {
				ui.Row(c).Fill().Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
					idxStr := "-"
					if r.Active {
						idxStr = fmt.Sprintf("#%d", r.RuleIndex)
					}
					ui.Text(c, idxStr).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(42).NoWrap().Shrink(0)

					ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
						inlineTag(c, r.RuleType, t.TextMuted, t.Surface)
						lbl := ui.Text(c, formatRuleDisplayLabel(r)).FontSize(12.5).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
						if selected {
							lbl.FontWeight(600).TextColor(t.Accent)
						} else if r.Disabled || !r.Active {
							lbl.TextColor(t.TextMuted)
						} else {
							lbl.TextColor(t.Text)
						}
						if r.IsMatch {
							inlineTag(c, u.T("rules.badge_fallback"), pal.Up, pal.Up.Alpha(0.14))
						}
						if r.Disabled {
							inlineTag(c, u.T("rules.badge_disabled"), t.Danger, t.Danger.Alpha(0.12))
						} else if !r.Active {
							inlineTag(c, u.T("rules.badge_historical"), t.TextMuted, t.Surface)
						}
					})

					if !isCompact {
						ui.Text(c, r.Proxy).FontSize(11.5).TextColor(t.TextMuted).Width(82).TextAlign(ui.End).SingleLine().Ellipsis("...").Shrink(0)
					}

					hitCol := t.Text
					if r.HitCount == 0 {
						hitCol = t.TextMuted
					}
					ui.Text(c, format.FormatCount(r.HitCount)).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(hitCol).Width(60).TextAlign(ui.End).NoWrap().Shrink(0)

					if !isCompact {
						shareText := "-"
						if r.HitCount > 0 {
							shareText = format.FormatShare(r.HitShare * 100)
						}
						ui.Text(c, shareText).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(46).TextAlign(ui.End).NoWrap().Shrink(0)
						ui.Text(c, format.FormatCount(r.MissCount)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(60).TextAlign(ui.End).NoWrap().Shrink(0)
						rateText := "-"
						if !r.IsMatch && r.HitCount+r.MissCount > 0 {
							rateText = format.FormatPercent(r.HitRate)
						}
						ui.Text(c, rateText).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(52).TextAlign(ui.End).NoWrap().Shrink(0)
						ui.Text(c, formatRuleLastHitShort(r.LastHitAt)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(54).TextAlign(ui.End).NoWrap().Shrink(0)
					}
				})
			})

			if btn.Clicked() {
				if u.SelectedRuleKey == r.Key && !isCompact {
					u.SelectedRuleKey = ""
				} else {
					u.SelectedRuleKey = r.Key
				}
				u.RuleTrendHoverIdx = -1
				u.TriggerOverviewQuery(true, isCompact)
			}
		}).FillWidth().Height(listH)
	})
}

func (u *AppUI) renderRulesInspector(c *ui.Context, pal theme.Palette, snap storage.RuleAnalyticsSnapshot, showBack bool, isCompact bool, contentW float32) {
	t := c.Theme()
	sel := snap.SelectedRow

	ui.Column(c).FillWidth().Padding(16, 20).Gap(12).Children(func() {
		if sel == nil {
			ui.Text(c, u.T("rules.trend_all_title")).FontSize(13).FontWeight(600).TextColor(t.Text)
			u.renderRuleTrendChart(c, pal, snap.Trend, 150, contentW)
			ui.Divider(c)
			emptyState(c, IconListChecks, u.T("rules.detail_title"), u.T("rules.select_hint"))
			return
		}

		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if showBack {
				if flatBtn(c, IconArrowLeft, u.T("explorer.back_to_list"), false, false).Clicked() {
					u.SelectedRuleKey = ""
					u.TriggerOverviewQuery(true, isCompact)
					return
				}
			}
			inlineTag(c, sel.RuleType, t.Accent, t.Accent.Alpha(0.12))
			if sel.IsMatch {
				inlineTag(c, u.T("rules.badge_fallback"), pal.Up, pal.Up.Alpha(0.14))
			}
			if sel.Disabled {
				inlineTag(c, u.T("rules.badge_disabled"), t.Danger, t.Danger.Alpha(0.12))
			} else if !sel.Active {
				inlineTag(c, u.T("rules.badge_historical"), t.TextMuted, t.Surface)
			}
			ui.Spacer(c)
			if !showBack {
				if iconBtn(c, IconClose, 24, false, t.TextMuted, u.T("common.cancel")).Clicked() {
					u.SelectedRuleKey = ""
					u.RuleTrendHoverIdx = -1
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		})

		ui.Text(c, formatRuleDisplayLabel(*sel)).FontSize(14).FontWeight(600).TextColor(t.Text).Wrap()

		// Hit / Miss / Share summary card
		ui.Column(c).FillWidth().Gap(6).Padding(10, 12).Background(t.Surface).Border(1, t.Border).Radius(6).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, u.T("rules.col_hits")+": "+format.FormatCount(sel.HitCount)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(t.Text)
				ui.Spacer(c)
				if sel.HitCount > 0 {
					ui.Text(c, u.T("rules.col_share")+" "+format.FormatShare(sel.HitShare*100)).FontSize(11.5).FontFeatures("tnum").TextColor(t.Accent)
				}
			})
			ratioBar(c, pal, sel.HitCount, sel.MissCount, 3.5)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				sub := u.T("rules.col_misses") + ": " + format.FormatCount(sel.MissCount)
				if !sel.IsMatch && sel.HitCount+sel.MissCount > 0 {
					sub += " · " + u.T("rules.col_rate") + " " + format.FormatPercent(sel.HitRate)
				}
				ui.Text(c, sub).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
				ui.Spacer(c)
				ui.Text(c, formatRuleLastHitFull(sel.LastHitAt)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
			})
		})

		// Selected rule trend chart
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, u.T("rules.trend_rule_title")).FontSize(12).FontWeight(600).TextColor(t.TextMuted)
			u.renderRuleTrendChart(c, pal, snap.SelectedTrend, 130, contentW)
		})

		// Related hosts / processes traffic breakdown
		if len(snap.SelectedHosts) > 0 || len(snap.SelectedProcesses) > 0 {
			ui.Divider(c)
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, u.T("rules.related_traffic_title")).FontSize(12).FontWeight(600).TextColor(t.Text)
				ui.Spacer(c)
				if len(snap.SelectedProcesses) > 0 {
					flatSegmented(c, pal, &u.RuleDetailSubTab, u.T("explorer.dim_host"), u.T("explorer.dim_process"))
				} else {
					u.RuleDetailSubTab = 0
				}
			})

			subRows := snap.SelectedHosts
			if u.RuleDetailSubTab == 1 && len(snap.SelectedProcesses) > 0 {
				subRows = snap.SelectedProcesses
			}
			var maxSub, sumSub int64 = 1, 0
			for _, sr := range subRows {
				sumSub += sr.Total
				if sr.Total > maxSub {
					maxSub = sr.Total
				}
			}
			if sumSub <= 0 {
				sumSub = 1
			}
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				for i, sr := range subRows {
					pct := float64(sr.Total) * 100 / float64(sumSub)
					proportionalRow(
						c,
						i+1,
						sr.Label,
						format.FormatBytes(sr.Total),
						format.FormatShare(pct),
						float32(sr.Total)/float32(maxSub),
						pal.Down,
						false,
					).Key(i)
				}
			})
		}

		ui.Divider(c)

		// Metadata fields
		metaRow := func(label, val string) {
			ui.Row(c).FillWidth().Padding(5, 0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
				ui.Spacer(c)
				ui.Text(c, val).FontSize(12).FontWeight(500).FontFeatures("tnum").TextColor(t.Text).SingleLine().Ellipsis("...")
			})
		}

		metaRow(u.T("rules.field_type"), sel.RuleType)
		if sel.Payload != "" {
			metaRow(u.T("rules.field_payload"), sel.Payload)
		}
		metaRow(u.T("rules.field_proxy"), sel.Proxy)
		if sel.Active {
			metaRow(u.T("rules.field_index"), fmt.Sprintf("#%d", sel.RuleIndex))
		}
		if sel.Size >= 0 {
			metaRow(u.T("rules.field_size"), format.FormatCount(int64(sel.Size)))
		}
		if strings.EqualFold(sel.RuleType, "RuleSet") && sel.Payload != "" {
			if prov, ok := u.App.Collector.RuleProviderInfo(u.SelectedBackendID, sel.Payload); ok {
				meta := prov.Behavior
				if prov.Format != "" {
					meta += " · " + strings.TrimSuffix(prov.Format, "Rule")
				} else if prov.VehicleType != "" {
					meta += " · " + prov.VehicleType
				}
				if meta != "" {
					metaRow(u.T("rules.field_provider_meta"), meta)
				}
				if !prov.UpdatedAt.IsZero() {
					metaRow(u.T("rules.field_provider_updated"), prov.UpdatedAt.Local().Format("2006-01-02 15:04"))
				}
			}
		}
		statusLabel := u.T("rules.status_active")
		if sel.Disabled {
			statusLabel = u.T("rules.badge_disabled")
		} else if !sel.Active {
			statusLabel = u.T("rules.badge_historical")
		}
		metaRow(u.T("rules.field_status"), statusLabel)
		metaRow(u.T("rules.field_last_hit"), formatRuleLastHitFull(sel.LastHitAt))
	})
}

func (u *AppUI) renderRuleTrendChart(c *ui.Context, pal theme.Palette, points []storage.RuleTrendPoint, height float32, contentW float32) {
	t := c.Theme()
	if len(points) == 0 {
		ui.Box(c).FillWidth().Height(height).Background(t.Surface).Border(1, t.Border).Radius(6).Center().Children(func() {
			ui.Text(c, u.T("rules.empty_title")).FontSize(11.5).TextColor(t.TextMuted)
		})
		return
	}

	n := len(points)
	daily := n >= 2 && points[1].Timestamp-points[0].Timestamp >= storage.DailyBucketMs
	labels := make([]string, n)
	vals := make([]float64, n)
	var maxVal float64
	for i, pt := range points {
		labels[i] = format.FormatTimestampShort(pt.Timestamp, daily)
		vals[i] = float64(pt.HitCount)
		if vals[i] > maxVal {
			maxVal = vals[i]
		}
	}
	if maxVal < 3 {
		maxVal = 3
	}

	y := chart.NewLinear(0, maxVal*1.15).Nice(3)
	y.Format = func(v float64) string {
		if v <= 0 {
			return "0"
		}
		return format.FormatCount(int64(math.Round(v)))
	}
	yTicks := y.Ticks(3)

	maxXTicks := int(math.Floor(float64(contentW) / 90.0))
	if maxXTicks < 2 {
		maxXTicks = 2
	} else if maxXTicks > 6 {
		maxXTicks = 6
	}

	xBand := chart.NewBand(labels...).Padding(0.25, 0.08)
	xs := make([]float32, n)
	for i := 0; i < n; i++ {
		xs[i] = xBand.At(i)
	}
	keepIdx := adaptiveTickIndices(n, maxXTicks)
	var bottomTicks []chart.Tick
	for i, lbl := range labels {
		if keepIdx[i] {
			bottomTicks = append(bottomTicks, chart.Tick{At: xs[i], Label: lbl})
		}
	}

	axes := chart.Axes{
		Left:   yTicks,
		Bottom: bottomTicks,
		Label: func(side chart.Side, tk chart.Tick) {
			txt := ui.Text(c, tk.Label).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
			if side == chart.Bottom {
				if tk.At < 0.08 {
					txt.Margin(0, 0, 0, 14)
				} else if tk.At > 0.92 {
					txt.Margin(0, 14, 0, 0)
				}
			}
		},
	}

	chart.Plot(c, axes, func(area ui.Element) {
		area.Draw(func(painter *ui.Painter, r ui.Rect) {
			for _, tk := range yTicks {
				yy := chart.Y(r, tk.At)
				painter.Line(r.X, yy, r.X+r.W, yy, 1, pal.ChartGrid)
			}
			const maxBarW = float32(28)
			baseY := chart.Y(r, y.At(0))
			for i := 0; i < n; i++ {
				if vals[i] <= 0 {
					continue
				}
				span := xBand.Band(i)
				x0 := r.X + span.Lo*r.W
				bw := (span.Hi - span.Lo) * r.W
				if bw > maxBarW {
					x0 += (bw - maxBarW) / 2
					bw = maxBarW
				}
				if bw < 1.5 {
					bw = 1.5
				}
				topY := chart.Y(r, y.At(vals[i]))
				barH := baseY - topY
				if barH < 2 {
					barH = 2
					topY = baseY - barH
				}
				alpha := float32(0.85)
				if u.RuleTrendHoverIdx >= 0 && u.RuleTrendHoverIdx != i {
					alpha = 0.35
				}
				rad := minFloat32(3, bw/2)
				painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: barH}, t.Accent.Alpha(alpha), rad)
			}
		})

		describe := func(i int) string {
			if i < 0 || i >= n {
				return ""
			}
			pt := points[i]
			return fmt.Sprintf("%s: %s", format.FormatTimestampTooltip(pt.Timestamp, daily), format.FormatCount(pt.HitCount))
		}
		chart.Select(c, area, &u.RuleTrendHoverIdx, xs, describe)

		if idx := u.RuleTrendHoverIdx; idx >= 0 && idx < n {
			pt := points[idx]
			chart.RuleX(c, xs[idx], 1).Background(t.TextMuted.Alpha(0.5))
			hAlign := ui.Center
			if xs[idx] < 0.25 {
				hAlign = ui.Start
			} else if xs[idx] > 0.75 {
				hAlign = ui.End
			}
			chart.Anchor(c, xs[idx], 1, hAlign, ui.Start, func() {
				ui.Column(c).
					Background(t.Surface).
					Border(1, t.Border).
					Radius(6).
					Padding(5, 8).
					Gap(2).
					Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.18)).
					Children(func() {
						ui.Text(c, format.FormatTimestampTooltip(pt.Timestamp, daily)).FontSize(10.5).Bold().FontFeatures("tnum").TextColor(t.Text).NoWrap()
						ui.Text(c, u.T("rules.col_hits")+": "+format.FormatCount(pt.HitCount)).FontSize(10.5).FontFeatures("tnum").TextColor(t.Accent).NoWrap()
						if pt.MissCount > 0 {
							ui.Text(c, u.T("rules.col_misses")+": "+format.FormatCount(pt.MissCount)).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
						}
					})
			})
		}
	}).FillWidth().Height(height).Gap(8)
}
