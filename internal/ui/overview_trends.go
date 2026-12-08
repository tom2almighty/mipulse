package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderTrendsPage(c *ui.Context, pal theme.Palette, winW, winH float32, isCompact bool) {
	t := c.Theme()
	wsW := u.workspaceWidth(winW, isCompact)
	isNarrow := isCompact || wsW < 740
	hPad := float32(22)
	if isCompact {
		hPad = 14
	}

	ui.Scroll(c).Fill().TrackScroll(&u.MainScroll).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			// 1. Hairline Metric Ribbon (Zero cards)
			u.renderMetricRibbon(c, pal, isCompact)

			ui.Divider(c)

			// 2. Traffic Trend Stage (Flat directly on canvas)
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

			ui.Column(c).FillWidth().Padding(18, hPad).Gap(12).Children(func() {
				sectionTitleRow(c, u.T("overview.chart_traffic_trend"), func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						if len(snap.Trend) > 0 {
							ui.Text(c, fmt.Sprintf("%s %s · %s %s", u.T("overview.chart_peak"), format.FormatBytes(peak), u.T("overview.chart_avg"), format.FormatBytes(avg))).
								FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
						}
						if !isNarrow {
							if u.TrendMetric != 2 {
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									statusDot(c, pal.Down)
									ui.Text(c, u.T("common.download")).FontSize(11.5).TextColor(t.TextMuted).NoWrap()
								})
							}
							if u.TrendMetric != 1 {
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									statusDot(c, pal.Up)
									ui.Text(c, u.T("common.upload")).FontSize(11.5).TextColor(t.TextMuted).NoWrap()
								})
							}
						}
						flatSegmented(c, pal, &u.TrendChartType, u.T("overview.chart_type_bar"), u.T("overview.chart_type_area"))
						flatSegmented(c, pal, &u.TrendMetric, u.T("overview.metric_both"), u.T("overview.metric_download"), u.T("overview.metric_upload"))
					})
				})

				renderTrendChart(c, pal, u, snap.Trend, daily, bucketMs, u.TrendChartType, u.TrendMetric, trendH, wsW-hPad*2)
			})

			ui.Divider(c)

			// 3. Insights Split (62% Breakdown / 38% DNS Resolution, divided by 1px line)
			renderBreakdownSection := func() {
				cfg := u.App.Core.Config()
				ui.Column(c).FillWidth().Padding(18, hPad).Gap(10).Children(func() {
					sectionTitleRow(c, u.T("overview.traffic_breakdown_title"), func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							if u.BreakdownTab == 2 {
								grp := cfg.Monitor.DomainGroupingEnabled
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									if ui.Switch(c, &grp).Label(u.T("overview.toggle_domain_grouping_short")).Changed() {
										next := cfg
										next.Monitor.DomainGroupingEnabled = grp
										_ = u.App.Core.SaveConfig(next)
										u.TriggerOverviewQuery(true, isCompact)
									}
									ui.Text(c, u.T("overview.toggle_domain_grouping_short")).FontSize(11).TextColor(t.TextMuted).NoWrap()
								})
							}
							if flatBtn(c, IconArrowRight, u.T("overview.view_full_ranking"), false, false).Clicked() {
								switch u.BreakdownTab {
								case 1:
									u.AnalyticsDimIdx = 0
								case 2:
									u.AnalyticsDimIdx = 1
								default:
									u.AnalyticsDimIdx = 2
								}
								u.navigateTo(PageExplorer)
								u.TriggerOverviewQuery(true, isCompact)
							}
						})
					})

					if flatTabs(c, &u.BreakdownTab, u.T("overview.chart_top_outbounds"), u.T("overview.chart_top_processes"), u.T("overview.chart_top_hosts")) {
						u.TriggerOverviewQuery(true, isCompact)
					}

					if len(snap.BreakdownRows) == 0 {
						emptyState(c, IconLayers, u.T("common.no_data"), "")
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

					ui.Scroll(c).FillWidth().MaxHeight(260).TrackScroll(&u.BreakdownScroll).Children(func() {
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							for i, r := range snap.BreakdownRows {
								share := float32(r.Total) / float32(maxRow)
								pctStr := format.FormatShare(float64(r.Total) * 100 / float64(sumRow))
								rowLabel := r.Label
								rowBtn := proportionalRow(
									c,
									i+1,
									rowLabel,
									format.FormatBytes(r.Total),
									pctStr,
									share,
									pal.Down,
									false,
								).Key(i)
								if rowBtn.Clicked() {
									switch u.BreakdownTab {
									case 1:
										u.AnalyticsDimIdx = 0
									case 2:
										u.AnalyticsDimIdx = 1
									default:
										u.AnalyticsDimIdx = 2
									}
									u.SelectedEntity = rowLabel
									u.navigateTo(PageExplorer)
									u.TriggerOverviewQuery(true, isCompact)
								}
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
				ui.Column(c).FillWidth().Padding(18, hPad).Gap(12).Children(func() {
					sectionTitleRow(c, u.T("overview.chart_dns_breakdown"), nil)
					renderDNSDonut(c, pal, u, snap.DNSRows, snap.Overview.FakeIPRatio, donutSize)
				})
			}

			if !isNarrow {
				donutW := wsW * 0.36
				if donutW < 290 {
					donutW = 290
				} else if donutW > 380 {
					donutW = 380
				}
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
					ui.Box(c).Grow(1).MinWidth(0).Children(renderBreakdownSection)
					ui.Divider(c)
					ui.Box(c).Width(donutW).Shrink(0).Children(renderDNSSection)
				})
			} else {
				renderBreakdownSection()
				ui.Divider(c)
				renderDNSSection()
			}
		})
	})
}
