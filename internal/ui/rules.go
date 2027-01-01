package ui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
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
	u.Invalidate()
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

func (u *AppUI) renderRulesPage(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Sub-tab bar: Rules Analytics | MATCH Fallback Inbox
		ui.Box().
			Style(
				s.Width(s.Fill),
				s.Padding(0, 20),
				s.Background(s.Palette.Background),
				s.NoShrink(true),
			).
			Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					pendingBadge := ""
					if u.MatchPendingCount > 0 {
						pendingBadge = format.FormatCount(int64(u.MatchPendingCount))
					}
					u.shTabs(u.RulesSubTabSig, true, func(idx int) {
						if idx == 1 {
							u.RefreshMatchAuditAsync()
						} else {
							u.TriggerOverviewQuery(true, isCompactMemo.Peek())
						}
						u.bumpUI()
					},
						TabItem{Label: u.T("rules.tab_analytics")},
						TabItem{Label: u.T("rules.tab_match_audit"), Badge: pendingBadge},
					)
				})
			})

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(u.RulesSubTabSig.Get, func(sub int) {
				if sub == 1 {
					u.renderMatchAuditTab(palMemo, isCompactMemo)
					return
				}
				u.renderRulesAnalyticsTab(palMemo, sizeReader, isCompactMemo)
			})
		})
	})
}

func (u *AppUI) renderRulesAnalyticsTab(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. Top KPI strip
		ui.Dynamic(func() {
			u.DataRev.Get()
			u.UIRev.Get()
			pal := palMemo.Get()
			isCompact := isCompactMemo.Get()
			u.renderRulesKPIRibbon(pal, u.RuleSnap.Overview, isCompact)
		})
		ui.Divider()

		// 2. Filter (with live counts), Search, Test & Sync toolbar (keeps TextInput mounted)
		ui.Row().
			Style(
				s.Width(s.Fill),
				s.Padding(7, 20),
				s.Background(s.Palette.Background),
				s.BorderColor(s.Palette.Border),
				s.Gap(8),
				s.Align(s.Center),
				s.Wrap(true),
				s.NoShrink(true),
				s.BorderWidth(0, 0, 1, 0),
			).
			Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					ov := u.RuleSnap.Overview
					allBadge := ""
					hitBadge := ""
					zeroBadge := ""
					if ov.TotalRules > 0 {
						allBadge = format.FormatCount(ov.TotalRules)
						hitBadge = format.FormatCount(ov.MatchedRules)
						zeroBadge = format.FormatCount(ov.ZeroHitRules)
					}
					u.shSegmentedItems(u.RuleFilterSig, func(idx int) {
						u.RuleFilterIdx = idx
						u.setSelectedRuleKey("")
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompactMemo.Peek())
					},
						TabItem{Label: u.T("rules.filter_all"), Badge: allBadge},
						TabItem{Label: u.T("rules.filter_hit"), Badge: hitBadge},
						TabItem{Label: u.T("rules.filter_zero_hit"), Badge: zeroBadge},
						TabItem{Label: u.T("rules.filter_disabled")},
					)
				})

				// Proxy filter dropdown
				ui.Show(func() bool {
					u.DataRev.Get()
					return len(u.RuleSnap.Proxies) > 1
				}, func() {
					proxyOpts := func() []string {
						u.DataRev.Get()
						u.UIRev.Get()
						allLbl := u.T("rules.proxy_all")
						opts := make([]string, 0, len(u.RuleSnap.Proxies)+1)
						opts = append(opts, allLbl)
						opts = append(opts, u.RuleSnap.Proxies...)
						return opts
					}
					resolveProxyLabel := func() string {
						allLbl := u.T("rules.proxy_all")
						if u.RuleProxyFilter != "" {
							for _, p := range u.RuleSnap.Proxies {
								if p == u.RuleProxyFilter {
									return p
								}
							}
							u.RuleProxyFilter = ""
						}
						return allLbl
					}
					proxyLabelSig := ui.NewSignal(resolveProxyLabel())
					ui.Watch(func() uint64 { return u.DataRev.Get() ^ u.UIRev.Get() }, func(_, _ uint64) {
						proxyLabelSig.Set(resolveProxyLabel())
					})

					ui.Select(proxyLabelSig, proxyOpts).
						Style(s.Width(116)).
						Label(func() string { u.UIRev.Get(); return u.T("rules.proxy_all") }).
						OnChange(func() {
							chosen := proxyLabelSig.Peek()
							if chosen == u.T("rules.proxy_all") {
								u.RuleProxyFilter = ""
							} else {
								u.RuleProxyFilter = chosen
							}
							u.setSelectedRuleKey("")
							u.bumpUI()
							u.TriggerOverviewQuery(true, isCompactMemo.Peek())
						})
				})

				// Removable active proxy filter chip
				ui.Dynamic(func() {
					u.UIRev.Get()
					u.DataRev.Get()
					if u.RuleProxyFilter != "" {
						u.activeFilterChip(u.RuleProxyFilter, func() {
							u.RuleProxyFilter = ""
							u.setSelectedRuleKey("")
							u.bumpUI()
							u.TriggerOverviewQuery(true, isCompactMemo.Peek())
						})
					}
				})

				u.RulesSearchEl = u.searchInputWithClear(
					u.RuleSearchQuery,
					func() string { u.UIRev.Get(); return u.T("rules.search_placeholder") },
					func() s.Length {
						if isCompactMemo.Get() {
							return s.Px(150)
						}
						return s.Px(200)
					},
					nil,
				)

				ui.Spacer()

				ui.Dynamic(func() {
					u.UIRev.Get()
					open := u.RuleTestModalOpen.Get()
					v := BtnSecondary
					if open {
						v = BtnActive
					}
					u.shBtn(v, IconSearch, u.T("rules.test_btn")).OnClick(func() {
						u.RuleTestModalOpen.Set(true)
					})
				})

				ui.Show(func() bool { return !isCompactMemo.Get() }, func() {
					ui.Text(func() string {
						u.FastRev.Get()
						u.UIRev.Get()
						syncMs := u.AggStatus.LastRulesSyncMs
						if syncMs > 0 {
							return u.T("rules.last_sync", "time", time.UnixMilli(syncMs).Local().Format("15:04:05"))
						}
						return u.T("rules.auto_sync_interval")
					}).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				})

				ui.Dynamic(func() {
					u.FastRev.Get()
					u.UIRev.Get()
					syncing := u.RuleSyncing.Load()
					syncLabel := u.T("rules.sync_now")
					v := BtnSecondary
					if syncing {
						syncLabel = u.T("rules.syncing")
						v = BtnActive
					}
					u.shBtn(v, IconRotateCw, syncLabel).OnClick(func() {
						if !u.RuleSyncing.Load() {
							u.syncRulesManual(isCompactMemo.Peek())
						}
					})
				})
			})

		// 3. Body: Resizable Split with auto-collapsing Inspector (Scheme B)
		isNarrowMemo := ui.NewMemo(func() bool {
			isCompact := isCompactMemo.Get()
			wsW := u.workspaceWidth(sizeReader.Get().Width, isCompact)
			return isCompact || wsW < 780
		})

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Show(isNarrowMemo, func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					pal := palMemo.Get()
					isCompact := isCompactMemo.Get()
					wsW := u.workspaceWidth(sizeReader.Get().Width, isCompact)
					snap := u.RuleSnap
					filtered := u.filterRuleRows(snap.Rows)

					if u.SelectedRuleKey != "" && snap.SelectedRow != nil {
						ui.ScrollView().ScrollbarAxes(false, true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.InspectorBg)).TrackScroll(u.MainScroll).Children(func() {
							u.renderRulesInspector(pal, snap, true, isCompact, wsW-40)
						})
					} else {
						u.renderRulesListSection(pal, snap, filtered, isCompact)
					}
				})
			}, func() {
				ui.Split(u.RulesSplitW, func() {
					ui.Dynamic(func() {
						u.DataRev.Get()
						u.UIRev.Get()
						pal := palMemo.Get()
						isCompact := isCompactMemo.Get()
						snap := u.RuleSnap
						filtered := u.filterRuleRows(snap.Rows)
						u.renderRulesListSection(pal, snap, filtered, isCompact)
					})
				}, func() {
					ui.ScrollView().
						ScrollbarAxes(false, true).
						Style(
							s.Width(s.Fill),
							s.Height(s.Fill),
							s.Background(func() s.Color { return palMemo.Get().InspectorBg }),
						).
						TrackScroll(u.RulesInspectorScroll).
						Children(func() {
							ui.Dynamic(func() {
								u.DataRev.Get()
								u.UIRev.Get()
								pal := palMemo.Get()
								isCompact := isCompactMemo.Get()
								inspW := u.RulesSplitW.Get()
								if inspW < 280 {
									inspW = 340
								}
								u.renderRulesInspector(pal, u.RuleSnap, false, isCompact, inspW-40)
							})
						})
				}).
					Label(func() string { u.UIRev.Get(); return u.T("rules.detail_title") }).
					Second().
					Collapsed(func() bool { return u.SelectedRuleKeySig.Get() == "" }).
					Reset(360).
					LimitsFunc(func(room float32) ui.SplitLimits {
						maxInsp := room * 0.48
						if maxInsp < 310 {
							maxInsp = 310
						} else if maxInsp > 480 {
							maxInsp = 480
						}
						return ui.SplitLimits{
							FirstMin:  380,
							SecondMin: 300,
							SecondMax: maxInsp,
						}
					}).
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
	})
}

func (u *AppUI) filterRuleRows(rows []storage.RuleStatsRow) []storage.RuleStatsRow {
	q := strings.ToLower(strings.TrimSpace(u.RuleSearchQuery.Get()))
	if q == "" {
		return rows
	}
	filtered := make([]storage.RuleStatsRow, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.RuleType), q) ||
			strings.Contains(strings.ToLower(r.Payload), q) ||
			strings.Contains(strings.ToLower(r.Proxy), q) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func (u *AppUI) renderRulesKPIRibbon(pal theme.Palette, ov storage.RuleOverviewStats, isCompact bool) {
	renderCell := func(label, mainVal, subVal string, footer func(), onClick func()) {
		content := func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(9, 16), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(label).Style(s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
					ui.Spacer()
					ui.Text(mainVal).Style(s.FontSize(theme.TextLG), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.SingleLine(true), s.NoShrink(true))
				})
				if subVal != "" {
					ui.Text(subVal).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
				}
				if footer != nil {
					footer()
				}
			})
		}

		if onClick != nil {
			b := ui.ButtonBase().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.55))),
			)
			b.Children(content)
			b.OnClick(onClick)
			return
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(content)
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
		nonFallback := max(ov.TotalHits-ov.MatchHits, 0)
		renderCell(
			u.T("rules.kpi_match_fallback"),
			format.FormatPercent(ov.MatchShare),
			u.T("rules.kpi_match_sub", "hits", format.FormatCount(ov.MatchHits), "rate", format.FormatPercent(hitRate)),
			func() {
				ui.Box().Style(s.Padding(3, 0, 0, 0), s.Width(s.Fill)).Children(func() {
					ratioBar(pal, nonFallback, ov.MatchHits, 3)
				})
			},
			func() {
				u.RulesSubTabSig.Set(1)
				u.RefreshMatchAuditAsync()
				u.bumpUI()
			},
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
					u.RuleFilterSig.Set(2)
					u.setSelectedRuleKey("")
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				}
			},
		)
	}

	if isCompact {
		ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
				c1()
				ui.Divider()
				c2()
			})
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
				c3()
				ui.Divider()
				c4()
			})
		})
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
		c1()
		ui.Divider()
		c2()
		ui.Divider()
		c3()
		ui.Divider()
		c4()
	})
}

func (u *AppUI) renderRulesListSection(pal theme.Palette, snap storage.RuleAnalyticsSnapshot, rows []storage.RuleStatsRow, isCompact bool) {
	var maxHits int64 = 1
	for _, r := range rows {
		if r.HitCount > maxHits {
			maxHits = r.HitCount
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(12, 20), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			countText := format.FormatCount(int64(len(rows)))
			if len(snap.Rows) > len(rows) && strings.TrimSpace(u.RuleSearchQuery.Peek()) != "" {
				countText = fmt.Sprintf("%s / %s", format.FormatCount(int64(len(rows))), format.FormatCount(int64(len(snap.Rows))))
			}
			ui.Text(u.T("explorer.active_items")+": "+countText).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
		})

		if len(rows) == 0 {
			switch {
			case u.AggStatus.Connected && !snap.Overview.HasSupport && snap.Overview.TotalRules == 0:
				emptyState(IconAlertTriangle, u.T("rules.unsupported_title"), u.T("rules.unsupported_desc"))
			case snap.Overview.TotalRules > 0 || strings.TrimSpace(u.RuleSearchQuery.Peek()) != "" || u.RuleFilterIdx != 0 || u.RuleProxyFilter != "":
				emptyState(IconListChecks, u.T("rules.empty_filtered"), "")
			default:
				emptyState(IconListChecks, u.T("rules.empty_title"), u.T("rules.empty_desc"))
			}
			return
		}

		sortBtn := func(label string, target storage.RuleSortBy, w float32, align s.Alignment, asc bool) {
			active := u.RuleSortBy == target
			fg := s.Palette.TextMuted
			if active {
				fg = s.Palette.Accent
				if asc {
					label = "↑ " + label
				} else {
					label = "↓ " + label
				}
			}
			b := ui.ButtonBase().Style(s.Width(w), s.Height(22), s.HitSlop(3), s.Padding(0, 4), s.NoShrink(true), s.Cursor(s.CursorPointer)).Children(func() {
				ui.Text(label).Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(fg), s.TextAlign(align), s.NoWrap(true))
			})
			b.OnClick(func() {
				u.RuleSortBy = target
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})
		}

		// Table header: first column is clickable rule-order (#) sort
		ui.Row().Style(s.Width(s.Fill), s.Padding(4, 14, 4, 10), s.BorderColor(s.Palette.Border), s.Gap(6), s.Align(s.Center), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			sortBtn("#", storage.RuleSortIndex, 42, s.Start, true)
			ui.Text(u.T("rules.col_rule")).Style(s.FontSize(theme.TextXS), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
			if !isCompact {
				ui.Text(u.T("rules.col_proxy")).Style(s.FontSize(theme.TextXS), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.Width(104), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
			}
			sortBtn(u.T("rules.col_hits"), storage.RuleSortHits, 60, s.End, false)
			if !isCompact {
				ui.Text(u.T("rules.col_share")).Style(s.FontSize(theme.TextXS), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.Width(46), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
				sortBtn(u.T("rules.col_misses"), storage.RuleSortMisses, 60, s.End, false)
				sortBtn(u.T("rules.col_rate"), storage.RuleSortHitRate, 52, s.End, false)
				sortBtn(u.T("rules.col_last_hit"), storage.RuleSortLastHit, 54, s.End, false)
			}
		})

		selKey := u.SelectedRuleKey
		ui.List(rows, func(r storage.RuleStatsRow) string { return r.Key }, func(r storage.RuleStatsRow, _ ui.ListRow) {
			selected := r.Key == selKey
			var ratio float64
			if r.HitCount > 0 && maxHits > 0 {
				ratio = math.Sqrt(float64(r.HitCount) / float64(maxHits))
			}

			attrs := []s.Attr{
				s.Width(s.Fill),
				s.Height(34),
				s.Margin(0, 0, 2, 0),
				s.Radius(theme.Radius),
				s.Cursor(s.CursorPointer),
			}
			if selected {
				attrs = append(attrs, s.Background(s.Palette.Accent.Alpha(0.12)))
			} else {
				attrs = append(attrs,
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Pressed(s.Background(s.Palette.SurfacePressed)),
				)
			}
			btn := ui.ButtonBase().Style(attrs...)

			btn.Draw(func(painter *ui.Painter, rect ui.Rect) {
				fillW := rect.W * float32(ratio)
				if fillW > 2 {
					alpha := float32(0.08)
					if selected {
						alpha = 0.16
					}
					barCol := s.Palette.Accent
					if r.IsMatch {
						barCol = pal.Up
					}
					painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, barCol.Alpha(alpha), theme.Radius)
				}
				if selected {
					painter.Fill(ui.Rect{X: rect.X + 2, Y: rect.Y + 6, W: 2.5, H: rect.H - 12}, s.Palette.Accent, 1)
				}
			})

			btn.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 14, 0, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
					idxStr := "-"
					if r.Active {
						idxStr = fmt.Sprintf("#%d", r.RuleIndex)
					}
					ui.Text(idxStr).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(42), s.NoWrap(true), s.NoShrink(true))

					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
						u.monoTag(r.RuleType, s.Palette.TextMuted, s.Palette.Surface, 120)
						lblAttrs := []s.Attr{s.Font(theme.MonoFont), s.FontSize(theme.TextSM), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("...")}
						switch {
						case selected:
							lblAttrs = append(lblAttrs, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
						case r.Disabled || !r.Active:
							lblAttrs = append(lblAttrs, s.TextColor(s.Palette.TextMuted))
						default:
							lblAttrs = append(lblAttrs, s.TextColor(s.Palette.Text))
						}
						ui.Text(formatRuleDisplayLabel(r)).Style(lblAttrs...)
						if r.IsMatch {
							u.inlineTag(u.T("rules.badge_fallback"), pal.Up, pal.Up.Alpha(0.14))
						}
						if r.Disabled {
							u.inlineTag(u.T("rules.badge_disabled"), s.Palette.Danger, s.Palette.Danger.Alpha(0.12))
						} else if !r.Active {
							u.inlineTag(u.T("rules.badge_historical"), s.Palette.TextMuted, s.Palette.Surface)
						}
					})

					if !isCompact {
						ui.Text(r.Proxy).Tooltip(r.Proxy).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.Width(104), s.TextAlign(s.End), s.SingleLine(true), s.Ellipsis("..."), s.NoShrink(true))
					}

					hitCol := s.Palette.Text
					if r.HitCount == 0 {
						hitCol = s.Palette.TextMuted
					}
					ui.Text(format.FormatCount(r.HitCount)).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(hitCol), s.Width(60), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))

					if !isCompact {
						shareText := "-"
						if r.HitCount > 0 {
							shareText = format.FormatShare(r.HitShare * 100)
						}
						ui.Text(shareText).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(46), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
						ui.Text(format.FormatCount(r.MissCount)).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(60), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
						rateText := "-"
						if !r.IsMatch && r.HitCount+r.MissCount > 0 {
							rateText = format.FormatPercent(r.HitRate)
						}
						ui.Text(rateText).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(52), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
						ui.Text(formatRuleLastHitShort(r.LastHitAt)).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(54), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
					}
				})
			})

			rowKey := r.Key
			rowCopy := formatRuleDisplayLabel(r)
			rowProxy := r.Proxy
			rowType := r.RuleType
			btn.OnClick(func() {
				if u.SelectedRuleKey == rowKey && !isCompact {
					u.setSelectedRuleKey("")
				} else {
					u.setSelectedRuleKey(rowKey)
				}
				u.RuleTrendHoverIdx.Set(-1)
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})
			btn.ContextMenu(func(m *ui.Menu) {
				m.Item(u.T("common.copy")).OnClick(func() {
					u.copyWithToast(rowCopy)
				})
				if rowProxy != "" {
					m.Item(u.T("common.copy_proxy")).OnClick(func() {
						u.copyWithToast(rowProxy)
					})
				}
				if rowCopy != "" && !strings.EqualFold(rowType, "MATCH") && !strings.EqualFold(rowType, "RuleSet") {
					m.Separator()
					m.Item(u.T("explorer.test_rule")).OnClick(func() {
						if strings.Contains(strings.ToUpper(rowType), "PROCESS") {
							u.openRuleTesterWith("", rowCopy)
						} else {
							u.openRuleTesterWith(rowCopy, "")
						}
					})
				}
			})
		}).KeepOffset(true).ScrollbarAxes(false, true).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(120))
	})
}

func (u *AppUI) renderRulesInspector(pal theme.Palette, snap storage.RuleAnalyticsSnapshot, showBack bool, isCompact bool, contentW float32) {
	sel := snap.SelectedRow

	ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(12)).Children(func() {
		if sel == nil {
			return
		}

		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			if showBack {
				u.shBtn(BtnSecondary, IconArrowLeft, u.T("explorer.back_to_list")).OnClick(func() {
					u.setSelectedRuleKey("")
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}
			u.monoTag(sel.RuleType, s.Palette.Accent, s.Palette.Accent.Alpha(0.12), 140)
			if sel.IsMatch {
				u.inlineTag(u.T("rules.badge_fallback"), pal.Up, pal.Up.Alpha(0.14))
			}
			if sel.Disabled {
				u.inlineTag(u.T("rules.badge_disabled"), s.Palette.Danger, s.Palette.Danger.Alpha(0.12))
			} else if !sel.Active {
				u.inlineTag(u.T("rules.badge_historical"), s.Palette.TextMuted, s.Palette.Surface)
			}
			ui.Spacer()
			if !showBack {
				u.iconBtnCompact(IconClose, u.T("common.cancel")).OnClick(func() {
					u.setSelectedRuleKey("")
					u.RuleTrendHoverIdx.Set(-1)
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}
		})

		ui.Text(formatRuleDisplayLabel(*sel)).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextBase), s.FontWeight(600), s.TextColor(s.Palette.Text))

		if sel.IsMatch {
			u.shBtn(BtnActive, IconArrowRight, u.T("match.open_inbox")).OnClick(func() {
				u.RulesSubTabSig.Set(1)
				u.RefreshMatchAuditAsync()
				u.bumpUI()
			})
		}

		// Hit / Miss / Share summary card
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(u.T("rules.col_hits")+": "+format.FormatCount(sel.HitCount)).Style(s.FontSize(theme.TextBase), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text))
				ui.Spacer()
				if sel.HitCount > 0 {
					ui.Text(u.T("rules.col_share")+" "+format.FormatShare(sel.HitShare*100)).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.Accent))
				}
			})
			ratioBar(pal, sel.HitCount, sel.MissCount, 3.5)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				sub := u.T("rules.col_misses") + ": " + format.FormatCount(sel.MissCount)
				if !sel.IsMatch && sel.HitCount+sel.MissCount > 0 {
					sub += " · " + u.T("rules.col_rate") + " " + format.FormatPercent(sel.HitRate)
				}
				ui.Text(sub).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
				ui.Spacer()
				ui.Text(formatRuleLastHitFull(sel.LastHitAt)).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
			})
		})

		// Selected rule trend chart
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(u.T("rules.trend_rule_title")).Style(s.FontSize(theme.TextSM), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			u.renderRuleTrendChart(pal, snap.SelectedTrend, 130, contentW)
		})

		// Related hosts / processes traffic breakdown
		if len(snap.SelectedHosts) > 0 || len(snap.SelectedProcesses) > 0 {
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(u.T("rules.related_traffic_title")).Style(s.FontSize(theme.TextSM), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				ui.Spacer()
				if len(snap.SelectedProcesses) > 0 {
					u.flatSegmented(u.RuleDetailSubTab, func(idx int) {
						u.RuleDetailSubTab = idx
						u.bumpUI()
					}, u.T("explorer.dim_host"), u.T("explorer.dim_process"))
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
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				for i, sr := range subRows {
					pct := float64(sr.Total) * 100 / float64(sumSub)
					proportionalRow(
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

		ui.Divider()

		// Metadata fields (overflow-safe right-aligned value with ellipsis + tooltip)
		metaRow := func(label, val string) {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(5, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(label).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Text(val).
					Tooltip(val).
					Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextSM), s.FontWeight(500), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.TextAlign(s.End), s.SingleLine(true), s.Ellipsis("..."))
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

func (u *AppUI) renderRuleTrendChart(pal theme.Palette, points []storage.RuleTrendPoint, height float32, contentW float32) {
	if len(points) == 0 {
		ui.Box().Style(s.Width(s.Fill), s.Height(height), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(u.T("rules.empty_title")).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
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
	for i := range n {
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
		Gap:    8,
		Label: func(side chart.Side, tk chart.Tick) {
			attrs := []s.Attr{s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)}
			if side == chart.Bottom {
				if tk.At < 0.08 {
					attrs = append(attrs, s.Margin(0, 0, 0, 14))
				} else if tk.At > 0.92 {
					attrs = append(attrs, s.Margin(0, 14, 0, 0))
				}
			}
			ui.Text(tk.Label).Style(attrs...)
		},
	}

	chart.Plot(axes, func(area ui.Element) {
		area.Draw(func(painter *ui.Painter, r ui.Rect) {
			hoverIdx := u.RuleTrendHoverIdx.Peek()
			for _, tk := range yTicks {
				yy := chart.Y(r, tk.At)
				painter.Line(r.X, yy, r.X+r.W, yy, 1, pal.ChartGrid)
			}
			const maxBarW = float32(28)
			baseY := chart.Y(r, y.At(0))
			for i := range n {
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
				if hoverIdx >= 0 && hoverIdx != i {
					alpha = 0.35
				}
				rad := minFloat32(3, bw/2)
				painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: barH}, s.Palette.Accent.Alpha(alpha), rad)
			}
		})

		ui.Effect(func() {
			u.RuleTrendHoverIdx.Get()
			area.Repaint()
		})

		describe := func(i int) string {
			if i < 0 || i >= n {
				return ""
			}
			pt := points[i]
			return fmt.Sprintf("%s: %s", format.FormatTimestampTooltip(pt.Timestamp, daily), format.FormatCount(pt.HitCount))
		}
		chart.Select(area, chart.Selection{
			Index:    u.RuleTrendHoverIdx,
			Xs:       func() []float32 { return xs },
			Describe: describe,
		})

		ui.Dynamic(func() {
			idx := u.RuleTrendHoverIdx.Get()
			if idx < 0 || idx >= n {
				return
			}
			pt := points[idx]
			chart.RuleX(xs[idx], 1).Style(s.Background(s.Palette.TextMuted.Alpha(0.5)))
			hAlign := s.Center
			if xs[idx] < 0.25 {
				hAlign = s.Start
			} else if xs[idx] > 0.75 {
				hAlign = s.End
			}
			chart.Anchor(xs[idx], 1, hAlign, s.Start, func() {
				ui.Column().
					Style(
						s.Background(s.Palette.Background),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.BorderStrong),
						s.Radius(theme.Radius),
						s.Padding(5, 8),
						s.Gap(2),
						s.Shadow(theme.ShadowMD),
					).
					Children(func() {
						ui.Text(format.FormatTimestampTooltip(pt.Timestamp, daily)).Style(s.FontSize(theme.TextXS), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true))
						ui.Text(u.T("rules.col_hits")+": "+format.FormatCount(pt.HitCount)).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.Accent), s.NoWrap(true))
						if pt.MissCount > 0 {
							ui.Text(u.T("rules.col_misses")+": "+format.FormatCount(pt.MissCount)).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						}
					})
			})
		})
	}).Style(s.Width(s.Fill), s.Height(height))
}
