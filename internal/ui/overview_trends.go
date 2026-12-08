package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderOverviewTrends(c *ui.Context, pal theme.Palette, contentW, winH float32, isNarrow, isCompact bool) {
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

	trendH := float32(230)
	if winH > 780 {
		trendH = 260
	} else if isCompact {
		trendH = 195
	}

	// 1. Traffic Trend Card
	cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Gap(10).Children(func() {
		sectionHeader(c, pal, IconChartArea, u.T("overview.chart_traffic_trend"), func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if len(snap.Trend) > 0 {
					ui.Text(c, fmt.Sprintf("%s %s · %s %s", u.T("overview.chart_peak"), format.FormatBytes(peak), u.T("overview.chart_avg"), format.FormatBytes(avg))).
						FontSize(11).TextColor(pal.UI.TextMuted).NoWrap()
				}
				if !isNarrow {
					if u.TrendMetric != 2 {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(4).Background(pal.Chart[0])
							ui.Text(c, u.T("common.download")).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap()
						})
					}
					if u.TrendMetric != 1 {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(4).Background(pal.Chart[1])
							ui.Text(c, u.T("common.upload")).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap()
						})
					}
				}
				ui.Segmented(c, &u.TrendChartType, u.T("overview.chart_type_bar"), u.T("overview.chart_type_area")).
					Label(u.T("overview.chart_traffic_trend"))
				ui.Segmented(c, &u.TrendMetric, u.T("overview.metric_both"), u.T("overview.metric_download"), u.T("overview.metric_upload")).
					Label(u.T("overview.metric_both"))
			})
		})

		renderTrendChart(c, pal, u, snap.Trend, daily, bucketMs, u.TrendChartType, u.TrendMetric, trendH, contentW-pal.Metrics.CardPad*2)
	})

	// 2. Insights Row (Top Breakdown + DNS Mode Donut)
	renderBreakdownCard := func() {
		cfg := u.App.Core.Config()
		cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Gap(8).Children(func() {
			sectionHeader(c, pal, IconLayers, u.T("overview.traffic_breakdown_title"), func() {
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
							ui.Text(c, u.T("overview.toggle_domain_grouping_short")).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap()
						})
					}
					fullBtn := ghostIconButton(c, pal, IconArrowRight, u.T("overview.view_full_ranking"), false)
					if fullBtn.Clicked() {
						switch u.BreakdownTab {
						case 1:
							u.AnalyticsDimIdx = 0 // Process
						case 2:
							u.AnalyticsDimIdx = 1 // Host
						default:
							u.AnalyticsDimIdx = 2 // Outbound
						}
						u.OverviewSubTab = 1
						u.AnalyticsMode = 0
						u.TriggerOverviewQuery(true, isCompact)
					}
				})
			})

			if ui.Tabs(c, &u.BreakdownTab, u.T("overview.chart_top_outbounds"), u.T("overview.chart_top_processes"), u.T("overview.chart_top_hosts")).Changed() {
				u.TriggerOverviewQuery(true, isCompact)
			}

			if len(snap.BreakdownRows) == 0 {
				emptyState(c, pal, IconLayers, u.T("common.no_data"), "")
			} else {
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

				ui.Scroll(c).FillWidth().MaxHeight(250).TrackScroll(&u.BreakdownScroll).Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						for i, r := range snap.BreakdownRows {
							pct := float32(r.Total) * 100 / float32(maxRow)
							share := format.FormatShare(float64(r.Total) * 100 / float64(sumRow))
							rowLabel := r.Label
							btn := ui.ButtonBase(c).FillWidth().Radius(pal.RadiusBase).Padding(5, 8).Background(pal.UI.Surface).Children(func() {
								ui.Box(c).FillWidth().Children(func() {
									ui.Box(c).WidthPercent(pct).FillHeight().Background(pal.Chart[0].Alpha(0.14)).Radius(pal.RadiusBase)
									ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
										rankCol := pal.UI.TextMuted
										if i < 3 {
											rankCol = pal.Warning
										}
										ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(11).Bold().TextColor(rankCol).Width(18)
										ui.Text(c, rowLabel).FontSize(12).TextColor(pal.UI.Text).Grow(1).NoWrap().Ellipsis("...")
										ui.Text(c, format.FormatBytes(r.Total)).FontSize(12).FontWeight(600).TextColor(pal.UI.Text).NoWrap()
										ui.Text(c, share).FontSize(11).TextColor(pal.UI.TextMuted).Width(42).TextAlign(ui.End).NoWrap()
									})
								})
							}).Key(i)
							if btn.Clicked() {
								switch u.BreakdownTab {
								case 1:
									u.AnalyticsDimIdx = 0
								case 2:
									u.AnalyticsDimIdx = 1
								default:
									u.AnalyticsDimIdx = 2
								}
								u.OverviewSubTab = 1
								u.AnalyticsMode = 0
								u.SelectedEntity = rowLabel
								u.TriggerOverviewQuery(true, isCompact)
							}
						}
					})
				})
			}
		})
	}

	renderDNSCard := func() {
		donutSize := float32(132)
		if isNarrow {
			donutSize = 112
		}
		cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Gap(10).Children(func() {
			sectionHeader(c, pal, IconChartPie, u.T("overview.chart_dns_breakdown"), nil)
			renderDNSDonut(c, pal, u, snap.DNSRows, snap.Overview.FakeIPRatio, donutSize)
		})
	}

	if contentW >= 760 && !isNarrow {
		donutW := contentW * 0.30
		if donutW < 285 {
			donutW = 285
		} else if donutW > 380 {
			donutW = 380
		}
		ui.Row(c).FillWidth().Gap(pal.Metrics.SectionGap).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Grow(1).Children(renderBreakdownCard)
			ui.Box(c).Width(donutW).Children(renderDNSCard)
		})
	} else {
		renderBreakdownCard()
		renderDNSCard()
	}
}
