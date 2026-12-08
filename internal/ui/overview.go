package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderOverviewPage(c *ui.Context, pal theme.Palette, winW, winH float32, isCompact bool) {
	pad := pal.Metrics.PagePad
	contentW := winW - pad*2
	isNarrow := isCompact || contentW < 740

	ui.Scroll(c).Fill().TrackScroll(&u.MainScroll).Padding(pad).Children(func() {
		ui.Column(c).FillWidth().Gap(pal.Metrics.SectionGap).Children(func() {
			u.renderOverviewHeader(c, pal, isCompact)
			u.renderOverviewFilterBar(c, pal, isCompact)
			u.renderHeroKPIStrip(c, pal, isCompact)

			if u.OverviewSubTab == 0 {
				u.renderOverviewTrends(c, pal, contentW, winH, isNarrow, isCompact)
			} else {
				u.renderOverviewRanking(c, pal, contentW, isNarrow, isCompact)
			}
		})
	})
}

func (u *AppUI) renderOverviewHeader(c *ui.Context, pal theme.Palette, isCompact bool) {
	scopeLabel := u.T("common.all_backends")
	if u.SelectedBackendID != nil {
		for _, st := range u.BackendStatuses {
			if st.BackendID == *u.SelectedBackendID {
				scopeLabel = st.Name
				break
			}
		}
	}

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("nav.overview")).FontSize(pal.Metrics.PageTitleSize).Bold().TextColor(pal.UI.Text)
			statusTag(c, scopeLabel, pal.UI.TextMuted, pal.UI.Surface)
		})
		ui.Spacer(c)

		if ui.Segmented(c, &u.OverviewSubTab, u.T("overview.tab_trend"), u.T("overview.tab_analytics")).
			Label(u.T("nav.overview")).Changed() {
			u.TriggerOverviewQuery(true, isCompact)
		}
	})
}

func (u *AppUI) renderOverviewFilterBar(c *ui.Context, pal theme.Palette, isCompact bool) {
	cfg := u.App.Core.Config()

	rangeTabs := []struct {
		r   TimeRange
		key string
	}{
		{Range1H, "range.h1"},
		{Range24H, "range.h24"},
		{Range7D, "range.d7"},
		{Range30D, "range.d30"},
		{RangeAll, "range.all"},
	}

	rangeIdx := -1
	if u.Range != RangeCustom {
		for i, rt := range rangeTabs {
			if rt.r == u.Range {
				rangeIdx = i
				break
			}
		}
	}

	dnsLabels := []string{
		u.T("dns.all"),
		u.T("dns.fakeip"),
		u.T("dns.unresolved"),
		u.T("dns.normal"),
	}
	dnsValues := []string{"", "fake-ip", "fake-ip-unresolved", "normal"}
	curDNSLabel := dnsLabels[0]
	for i, v := range dnsValues {
		if v == u.DNSFilter {
			curDNSLabel = dnsLabels[i]
			break
		}
	}

	rangeLabel := u.T("range.custom_placeholder")
	if u.Range == RangeCustom && (u.CustomStartStr != "" || u.CustomEndStr != "") {
		rangeLabel = u.CustomStartStr + " → " + u.CustomEndStr
	}

	renderLeft := func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Background(pal.UI.Surface).Border(1, pal.UI.Border).Radius(pal.RadiusBase).Padding(2).Gap(2).Children(func() {
				for i, rt := range rangeTabs {
					active := rangeIdx == i
					bg := ui.Transparent
					fg := pal.UI.TextMuted
					if active {
						bg = pal.UI.Accent
						fg = pal.UI.AccentText
					}
					btn := ui.ButtonBase(c).Background(bg).Radius(pal.RadiusBase-1).Padding(3, 9).Children(func() {
						ui.Text(c, u.T(rt.key)).FontSize(12).FontWeight(600).TextColor(fg).NoWrap()
					}).Key(i)
					if btn.Clicked() {
						u.Range = rt.r
						u.CustomStartStr = ""
						u.CustomEndStr = ""
						u.CustomRangeOpen = false
						u.TriggerOverviewQuery(true, isCompact)
					}
				}
			})

			dateBtn := ghostIconButton(c, pal, IconCalendar, rangeLabel, false)
			if dateBtn.Clicked() {
				u.CustomRangeOpen = !u.CustomRangeOpen
			}
			ui.Popover(c, dateBtn, &u.CustomRangeOpen, func() {
				ui.Column(c).Width(240).Padding(10).Gap(8).Children(func() {
					ui.Text(c, u.T("range.custom_placeholder")).FontSize(12).Bold().TextColor(pal.UI.Text)
					ui.TextInput(c, &u.CustomStartStr).Placeholder("YYYY-MM-DD").Label("Start")
					ui.TextInput(c, &u.CustomEndStr).Placeholder("YYYY-MM-DD").Label("End")
					ui.Row(c).FillWidth().Gap(6).Justify(ui.End).Children(func() {
						if ui.Button(c, u.T("common.cancel")).Clicked() {
							u.CustomStartStr = ""
							u.CustomEndStr = ""
							if u.Range == RangeCustom {
								u.Range = Range24H
							}
							u.CustomRangeOpen = false
							u.TriggerOverviewQuery(true, isCompact)
						}
						if ui.PrimaryButton(c, u.T("common.apply")).Clicked() {
							if _, _, err := storage.ParseDateRangeMs(u.CustomStartStr, u.CustomEndStr); err != nil {
								u.App.NotifyErr(err.Error())
							} else if u.CustomStartStr != "" || u.CustomEndStr != "" {
								u.Range = RangeCustom
								u.CustomRangeOpen = false
								u.TriggerOverviewQuery(true, isCompact)
							}
						}
					})
				})
			})
		})
	}

	renderRight := func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			w := float32(126)
			if isCompact {
				w = 112
			}
			sel := ui.Select(c, &curDNSLabel, dnsLabels).Width(w).Label(u.T("dns.all"))
			if sel.Changed() {
				for i, lbl := range dnsLabels {
					if lbl == curDNSLabel {
						u.DNSFilter = dnsValues[i]
						break
					}
				}
				u.TriggerOverviewQuery(true, isCompact)
			}

			hideDirect := cfg.Monitor.FilterDirectTraffic
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if ui.Switch(c, &hideDirect).Label(u.T("overview.filter_hide_direct")).Changed() {
					next := cfg
					next.Monitor.FilterDirectTraffic = hideDirect
					_ = u.App.Core.SaveConfig(next)
					u.TriggerOverviewQuery(true, isCompact)
				}
				ui.Text(c, u.T("overview.filter_hide_direct")).FontSize(12).TextColor(pal.UI.TextMuted).NoWrap()
			})
		})
	}

	if isCompact {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			renderLeft()
			renderRight()
		})
	} else {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			renderLeft()
			ui.Spacer(c)
			renderRight()
		})
	}
}

func (u *AppUI) renderHeroKPIStrip(c *ui.Context, pal theme.Palette, isCompact bool) {
	ov := u.TrendSnap.Overview
	if u.OverviewSubTab == 1 {
		ov = u.AnalyticsSnap.Overview
	}
	agg := u.AggStatus

	renderSpeedKPI := func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconGauge).Size(14, 14).TextColor(pal.Chart[0])
				ui.Text(c, u.T("overview.kpi_realtime_speed")).FontSize(12).TextColor(pal.UI.TextMuted).NoWrap()
			})
			ui.Text(c, "↓ "+format.FormatSpeed(agg.DownloadSpeed)).FontSize(pal.Metrics.HeroValueSize).Bold().TextColor(pal.UI.Text).NoWrap()
			ui.Text(c, "↑ "+format.FormatSpeed(agg.UploadSpeed)).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap()
			if len(u.SpeedHistory) >= 2 {
				n := len(u.SpeedHistory)
				xs := make([]float32, n)
				downs := make([]int64, n)
				ups := make([]int64, n)
				tss := make([]int64, n)
				for i, sp := range u.SpeedHistory {
					xs[i] = float32(i) / float32(n-1)
					downs[i] = sp.DownloadSpeed
					ups[i] = sp.UploadSpeed
					tss[i] = sp.TimestampMs
				}
				renderSparkline(c, pal, u, xs, downs, ups, tss, false, 20, false, nil)
			}
		})
	}

	renderTotalKPI := func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconZap).Size(14, 14).TextColor(pal.Chart[1])
				ui.Text(c, u.T("overview.kpi_total_traffic")).FontSize(12).TextColor(pal.UI.TextMuted).NoWrap()
			})
			ui.Text(c, format.FormatBytes(ov.TotalBytes)).FontSize(pal.Metrics.HeroValueSize).Bold().TextColor(pal.UI.Text).NoWrap()
			ui.Text(c, "↓ "+format.FormatBytes(ov.TotalDownload)+" · ↑ "+format.FormatBytes(ov.TotalUpload)).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap()
			ratioBar(c, pal, ov.TotalDownload, ov.TotalUpload, 3.5)
		})
	}

	renderFakeIPKPI := func() {
		sub := format.FormatBytes(ov.FakeIPBytes)
		if ov.UnresolvedFakeIPBytes > 0 {
			sub += " · " + u.T("dns.unresolved") + " " + format.FormatBytes(ov.UnresolvedFakeIPBytes)
		}
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconRadio).Size(14, 14).TextColor(pal.Warning)
				ui.Text(c, u.T("overview.kpi_fakeip_ratio")).FontSize(12).TextColor(pal.UI.TextMuted).NoWrap()
			})
			ui.Text(c, format.FormatPercent(ov.FakeIPRatio)).FontSize(pal.Metrics.HeroValueSize).Bold().TextColor(pal.UI.Text).NoWrap()
			ui.Text(c, sub).FontSize(11).TextColor(pal.UI.TextMuted).NoWrap().Ellipsis("...")
		})
	}

	renderConnsKPI := func() {
		sub := fmt.Sprintf("%s %s · %s %s · %s ↗",
			format.FormatCount(ov.ProcessCount), u.T("explorer.dim_process"),
			format.FormatCount(ov.HostCount), u.T("explorer.dim_host"),
			u.T("common.open_webui_short"),
		)
		btn := ui.ButtonBase(c).FillWidth().Tooltip(u.T("overview.open_webui_hint")).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconNetwork).Size(14, 14).TextColor(pal.UI.Accent)
					ui.Text(c, u.T("overview.kpi_active_connections")).FontSize(12).TextColor(pal.UI.TextMuted).NoWrap()
				})
				ui.Text(c, format.FormatCount(int64(agg.ActiveConnections))).FontSize(pal.Metrics.HeroValueSize).Bold().TextColor(pal.UI.Text).NoWrap()
				ui.Text(c, sub).FontSize(11).TextColor(pal.UI.Accent).NoWrap().Ellipsis("...")
			})
		})
		if btn.Clicked() {
			u.OpenExternalWebUI()
		}
	}

	if isCompact {
		ui.Grid(c).FillWidth().Columns(2).Gap(8).Children(func() {
			cardBox(c, pal, pal.Metrics.CardPad).Children(renderSpeedKPI)
			cardBox(c, pal, pal.Metrics.CardPad).Children(renderTotalKPI)
			cardBox(c, pal, pal.Metrics.CardPad).Children(renderFakeIPKPI)
			cardBox(c, pal, pal.Metrics.CardPad).Children(renderConnsKPI)
		})
		return
	}

	cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Grow(1).Children(renderSpeedKPI)
			ui.Box(c).Width(1).Height(56).Background(pal.UI.Border)
			ui.Box(c).Grow(1).Children(renderTotalKPI)
			ui.Box(c).Width(1).Height(56).Background(pal.UI.Border)
			ui.Box(c).Grow(1).Children(renderFakeIPKPI)
			ui.Box(c).Width(1).Height(56).Background(pal.UI.Border)
			ui.Box(c).Grow(1).Children(renderConnsKPI)
		})
	})
}
