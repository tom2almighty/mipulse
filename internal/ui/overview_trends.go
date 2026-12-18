package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderTrendsPage(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(u.MainScroll).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			// 1. Subtle elevated Metric Ribbon
			u.renderMetricRibbon(palMemo, isCompactMemo)

			ui.Divider()

			// 2 & 3. Trend Stage + Insights Split (subscribes only to DataRev / UIRev / layout, not FastRev)
			ui.Dynamic(func() {
				u.DataRev.Get()
				u.UIRev.Get()
				pal := palMemo.Get()
				sz := sizeReader.Get()
				winW, winH := sz.Width, sz.Height
				isCompact := isCompactMemo.Get()
				wsW := u.workspaceWidth(winW, isCompact)
				isNarrow := isCompact || wsW < 740
				hPad := float32(22)
				if isCompact {
					hPad = 14
				}

				snap := u.TrendSnap
				_, _, bucketMs, useSummary := u.resolveQueryWindow()
				daily := useSummary
				if len(snap.Trend) >= 2 && snap.Trend[1].Timestamp-snap.Trend[0].Timestamp >= storage.DailyBucketMs {
					daily = true
				}

				var peak, sum int64
				for _, pt := range snap.Trend {
					var v int64
					switch u.TrendMetric {
					case 1:
						v = pt.Download
					case 2:
						v = pt.Upload
					default:
						v = pt.Download + pt.Upload
					}
					sum += v
					if v > peak {
						peak = v
					}
				}
				var avg int64
				if len(snap.Trend) > 0 {
					avg = sum / int64(len(snap.Trend))
				}

				trendH := float32(244)
				if winH > 820 {
					trendH = 272
				} else if isCompact {
					trendH = 195
				}

				ui.Column().Style(s.Width(s.Fill), s.Padding(18, hPad), s.Gap(theme.Space3)).Children(func() {
					sectionTitleRow(u.T("overview.chart_traffic_trend"), func() {
						ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
							if len(snap.Trend) > 0 {
								ui.Textf("%s %s · %s %s", u.T("overview.chart_peak"), format.FormatBytes(peak), u.T("overview.chart_avg"), format.FormatBytes(avg)).
									Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
							}
							if !isNarrow {
								if u.TrendMetric != 2 {
									ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
										statusDot(pal.Down)
										ui.Text(u.T("common.download")).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
									})
								}
								if u.TrendMetric != 1 {
									ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
										statusDot(pal.Up)
										ui.Text(u.T("common.upload")).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
									})
								}
							}
							u.shSegmented(u.TrendChartTypeSig, func(idx int) {
								u.TrendChartType = idx
								u.bumpUI()
							}, u.T("overview.chart_type_bar"), u.T("overview.chart_type_area"))
							u.shSegmented(u.TrendMetricSig, func(idx int) {
								u.TrendMetric = idx
								u.bumpUI()
							}, u.T("overview.metric_both"), u.T("overview.metric_download"), u.T("overview.metric_upload"))
						})
					})

					renderTrendChart(pal, u, snap.Trend, daily, bucketMs, u.TrendChartType, u.TrendMetric, trendH, wsW-hPad*2)
				})

				ui.Divider()

				// 3. Insights Split (Breakdown / DNS Resolution with subtle tonal separation)
				renderBreakdownSection := func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(18, hPad), s.Gap(10)).Children(func() {
						sectionTitleRow(u.T("overview.traffic_breakdown_title"), func() {
							ui.Row().Style(s.Gap(theme.Space2), s.Align(s.Center)).Children(func() {
								if u.BreakdownTab == 2 {
									ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
										ui.Switch(u.DomainGroupingSwitch, "").
											Label(u.T("overview.toggle_domain_grouping_short")).
											OnChange(func() {
												next := u.App.Core.Config()
												next.Monitor.DomainGroupingEnabled = u.DomainGroupingSwitch.Peek()
												_ = u.App.Core.SaveConfig(next)
												u.bumpUI()
												u.TriggerOverviewQuery(true, isCompact)
											})
										ui.Text(u.T("overview.toggle_domain_grouping_short")).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
									})
								}
								u.shBtn(BtnSecondary, IconArrowRight, u.T("overview.view_full_ranking")).OnClick(func() {
									switch u.BreakdownTab {
									case 1:
										u.AnalyticsDimIdx = 0
									case 2:
										u.AnalyticsDimIdx = 1
									default:
										u.AnalyticsDimIdx = 2
									}
									u.AnalyticsDimSig.Set(u.AnalyticsDimIdx)
									u.navigateTo(PageExplorer)
									u.TriggerOverviewQuery(true, isCompact)
								})
							})
						})

						u.shTabs(u.BreakdownTabSig, false, func(idx int) {
							u.BreakdownTab = idx
							u.bumpUI()
							u.TriggerOverviewQuery(true, isCompact)
						},
							TabItem{Label: u.T("overview.chart_top_outbounds")},
							TabItem{Label: u.T("overview.chart_top_processes")},
							TabItem{Label: u.T("overview.chart_top_hosts")},
						)

						if len(snap.BreakdownRows) == 0 {
							emptyState(IconLayers, u.T("common.no_data"), "")
							return
						}

						var maxRow int64 = 1
						var sumRow int64
						for _, r := range snap.BreakdownRows {
							if r.Total > maxRow {
								maxRow = r.Total
							}
							sumRow += r.Total
						}
						if sumRow <= 0 {
							sumRow = 1
						}

						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(260)).TrackScroll(u.BreakdownScroll).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
								for i, r := range snap.BreakdownRows {
									share := float32(r.Total) / float32(maxRow)
									pctStr := format.FormatShare(float64(r.Total) * 100 / float64(sumRow))
									rowLabel := r.Label
									rowBtn := proportionalRow(
										i+1,
										rowLabel,
										format.FormatBytes(r.Total),
										pctStr,
										share,
										pal.Down,
										false,
									).Key(i)
									rowBtn.OnClick(func() {
										switch u.BreakdownTab {
										case 1:
											u.AnalyticsDimIdx = 0
										case 2:
											u.AnalyticsDimIdx = 1
										default:
											u.AnalyticsDimIdx = 2
										}
										u.AnalyticsDimSig.Set(u.AnalyticsDimIdx)
										u.setSelectedEntity(rowLabel)
										u.navigateTo(PageExplorer)
										u.TriggerOverviewQuery(true, isCompact)
									})
								}
							})
						})
					})
				}

				renderDNSSection := func() {
					donutSize := float32(132)
					if isNarrow {
						donutSize = 112
					}
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.InspectorBg), s.Padding(18, hPad), s.Gap(theme.Space3)).Children(func() {
						sectionTitleRow(u.T("overview.chart_dns_breakdown"), nil)
						renderDNSDonut(pal, u, snap.DNSRows, snap.Overview.FakeIPRatio, donutSize)
					})
				}

				if !isNarrow {
					donutW := wsW * 0.36
					if donutW < 290 {
						donutW = 290
					} else if donutW > 380 {
						donutW = 380
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(renderBreakdownSection)
						ui.Divider()
						ui.Box().Style(s.Width(donutW), s.NoShrink(true)).Children(renderDNSSection)
					})
				} else {
					renderBreakdownSection()
					ui.Divider()
					renderDNSSection()
				}
			})
		})
	})
}
