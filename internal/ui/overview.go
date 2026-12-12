package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) workspaceWidth(winW float32, isCompact bool) float32 {
	var side float32 = 205
	if u.SidebarCollapsed || isCompact {
		side = 53
	}
	w := winW - side
	if w < 280 {
		return 280
	}
	return w
}

func (u *AppUI) renderMonitorSubToolbar(c *ui.Context, pal theme.Palette, wsW float32, isCompact bool) {
	t := c.Theme()
	ui.Row(c).
		FillWidth().
		Padding(6, 16).
		Background(t.Background).
		AlignItems(ui.Center).
		Gap(8).
		Wrap().
		Shrink(0).
		Children(func() {
			u.renderMonitorFilterControls(c, pal, wsW, false, isCompact)
		})
}

func (u *AppUI) renderMonitorHeaderFilters(c *ui.Context, pal theme.Palette, wsW float32, isCompact bool) {
	u.renderMonitorFilterControls(c, pal, wsW, true, isCompact)
}

func (u *AppUI) renderMonitorFilterControls(c *ui.Context, pal theme.Palette, wsW float32, showRefresh bool, isCompact bool) {
	t := c.Theme()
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

	ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Shrink(0).Children(func() {
		// Compact range switcher
		ui.Row(c).
			Height(28).
			Background(t.Surface).
			Border(1, t.Border.Alpha(0.75)).
			Radius(7).
			Padding(2.5).
			Gap(2).
			AlignItems(ui.Center).
			Children(func() {
				for i, rt := range rangeTabs {
					active := rangeIdx == i
					btn := ui.ButtonBase(c).
						Height(23).
						Radius(5).
						Padding(0, 9).
						Center().
						Cursor(ui.CursorPointer).
						Key(i)

					if active {
						btn.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12))
					}
					btn.Draw(func(painter *ui.Painter, r ui.Rect) {
						if active {
							painter.Fill(r, pal.SegmentThumb, 5)
						} else if btn.Hovered() {
							painter.Fill(r, t.SurfaceHover.Alpha(0.7), 5)
						}
					})

					fg := t.TextMuted
					fw := 500
					if active {
						fg = t.Text
						fw = 600
					} else if btn.Hovered() {
						fg = t.Text
					}
					btn.Children(func() {
						ui.Text(c, u.T(rt.key)).FontSize(11.5).FontWeight(fw).TextColor(fg).NoWrap()
					})
					if btn.Clicked() {
						u.Range = rt.r
						u.CustomStartStr = ""
						u.CustomEndStr = ""
						u.CustomRangeOpen = false
						u.TriggerOverviewQuery(true, isCompact)
					}
				}
			})

		var dateBtn ui.Element
		if u.Range == RangeCustom && (u.CustomStartStr != "" || u.CustomEndStr != "") {
			lbl := fmt.Sprintf("%s → %s", u.CustomStartDate.Format("01-02"), u.CustomEndDate.Format("01-02"))
			dateBtn = flatBtn(c, IconCalendar, lbl, true, false)
		} else {
			dateBtn = iconBtn(c, IconCalendar, 28, false, t.Accent, u.T("range.custom_placeholder"))
		}
		if dateBtn.Clicked() {
			u.CustomRangeOpen = !u.CustomRangeOpen
			if u.CustomRangeOpen {
				u.CustomDateStep = 0
			}
		}
		ui.Popover(c, dateBtn, &u.CustomRangeOpen, func() {
			ui.Column(c).Padding(10).Gap(10).Children(func() {
				renderSlot := func(title, val string, step int) {
					activeSlot := u.CustomDateStep == step
					borderCol := t.Border
					bgCol := t.Surface
					if activeSlot {
						borderCol = t.Accent
						bgCol = t.Accent.Alpha(0.08)
					}
					slot := ui.ButtonBase(c).
						Grow(1).
						Padding(5, 8).
						Background(bgCol).
						Border(1, borderCol).
						Radius(6).
						Cursor(ui.CursorPointer).
						Children(func() {
							ui.Column(c).Gap(1).Children(func() {
								ui.Text(c, title).FontSize(10).TextColor(t.TextMuted).NoWrap()
								ui.Text(c, val).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(t.Text).NoWrap()
							})
						})
					if slot.Clicked() {
						u.CustomDateStep = step
					}
				}

				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					renderSlot(u.T("range.start_date"), u.CustomStartDate.Format("2006-01-02"), 0)
					ui.Text(c, "→").FontSize(11).TextColor(t.TextMuted)
					renderSlot(u.T("range.end_date"), u.CustomEndDate.Format("2006-01-02"), 1)
				})

				activePtr := &u.CustomStartDate
				if u.CustomDateStep == 1 {
					activePtr = &u.CustomEndDate
				}
				if ui.Calendar(c, activePtr).Browse().Changed() {
					if u.CustomDateStep == 0 {
						if u.CustomStartDate.After(u.CustomEndDate) {
							u.CustomEndDate = u.CustomStartDate
						}
						u.CustomDateStep = 1
					} else if u.CustomEndDate.Before(u.CustomStartDate) {
						u.CustomStartDate = u.CustomEndDate
					}
				}

				ui.Row(c).FillWidth().Gap(6).Justify(ui.End).Children(func() {
					if ui.Button(c, u.T("common.cancel")).Cursor(ui.CursorPointer).Clicked() {
						u.CustomStartStr = ""
						u.CustomEndStr = ""
						if u.Range == RangeCustom {
							u.Range = Range24H
						}
						u.CustomRangeOpen = false
						u.TriggerOverviewQuery(true, isCompact)
					}
					if ui.PrimaryButton(c, u.T("common.apply")).Cursor(ui.CursorPointer).Clicked() {
						u.CustomStartStr = u.CustomStartDate.Format("2006-01-02")
						u.CustomEndStr = u.CustomEndDate.Format("2006-01-02")
						u.Range = RangeCustom
						u.CustomRangeOpen = false
						u.TriggerOverviewQuery(true, isCompact)
					}
				})
			})
		})

		if u.ActivePage != PageRules {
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
			sel := ui.Select(c, &curDNSLabel, dnsLabels).Width(104).Label(u.T("dns.all"))
			if sel.Changed() {
				for i, lbl := range dnsLabels {
					if lbl == curDNSLabel {
						u.DNSFilter = dnsValues[i]
						break
					}
				}
				u.TriggerOverviewQuery(true, isCompact)
			}
		}

		// Native Switch for Hide DIRECT
		hideDirect := cfg.Monitor.FilterDirectTraffic
		ui.Row(c).Gap(6).AlignItems(ui.Center).Tooltip(u.T("overview.filter_hide_direct")).Children(func() {
			if ui.Switch(c, &hideDirect).Label(u.T("overview.filter_hide_direct")).Changed() {
				next := cfg
				next.Monitor.FilterDirectTraffic = hideDirect
				_ = u.App.Core.SaveConfig(next)
				u.TriggerOverviewQuery(true, isCompact)
			}
			ui.Text(c, u.T("overview.filter_hide_direct")).FontSize(12).TextColor(t.TextMuted).NoWrap()
		})

		if showRefresh {
			if iconBtn(c, IconRotateCw, 28, false, t.Accent, u.T("common.refresh")).Clicked() {
				if u.ActivePage == PageRules {
					u.syncRulesManual(isCompact)
				} else {
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		}
	})
}

func (u *AppUI) renderMetricRibbon(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	ov := u.TrendSnap.Overview
	if u.ActivePage == PageExplorer || u.ActivePage == PageFlow {
		ov = u.AnalyticsSnap.Overview
	}
	agg := u.AggStatus

	renderCell := func(label, mainVal, subVal string, subColor ui.Color, footer func()) {
		ui.Column(c).Grow(1).MinWidth(0).Padding(16, 20).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(t.TextMuted).SingleLine().Ellipsis("...")
			ui.Text(c, mainVal).FontSize(20).FontWeight(600).FontFeatures("tnum").TextColor(t.Text).SingleLine()
			if subVal != "" {
				ui.Text(c, subVal).FontSize(11.5).FontFeatures("tnum").TextColor(subColor).SingleLine().Ellipsis("...")
			}
			if footer != nil {
				footer()
			}
		})
	}

	renderSpeed := func() {
		renderCell(
			u.T("overview.kpi_realtime_speed"),
			"↓ "+format.FormatSpeed(agg.DownloadSpeed),
			"↑ "+format.FormatSpeed(agg.UploadSpeed),
			t.TextMuted,
			func() {
				u.renderInlineSparkline(c, pal, 20)
			},
		)
	}

	renderTotal := func() {
		renderCell(
			u.T("overview.kpi_total_traffic"),
			format.FormatBytes(ov.TotalBytes),
			"↓ "+format.FormatBytes(ov.TotalDownload)+" · ↑ "+format.FormatBytes(ov.TotalUpload),
			t.TextMuted,
			func() {
				ui.Box(c).Padding(4, 0, 0, 0).FillWidth().Children(func() {
					ratioBar(c, pal, ov.TotalDownload, ov.TotalUpload, 3.5)
				})
			},
		)
	}

	renderFakeIP := func() {
		sub := format.FormatBytes(ov.FakeIPBytes)
		if ov.UnresolvedFakeIPBytes > 0 {
			sub += " · " + u.T("dns.unresolved") + " " + format.FormatBytes(ov.UnresolvedFakeIPBytes)
		}
		renderCell(
			u.T("overview.kpi_fakeip_ratio"),
			format.FormatPercent(ov.FakeIPRatio),
			sub,
			t.TextMuted,
			nil,
		)
	}

	renderConns := func() {
		sub := fmt.Sprintf("%s %s · %s %s",
			format.FormatCount(ov.ProcessCount), u.T("explorer.dim_process"),
			format.FormatCount(ov.HostCount), u.T("explorer.dim_host"),
		)
		renderCell(
			u.T("overview.kpi_active_connections"),
			format.FormatCount(int64(agg.ActiveConnections)),
			sub,
			t.TextMuted,
			nil,
		)
	}

	if isCompact {
		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
				renderSpeed()
				ui.Divider(c)
				renderTotal()
			})
			ui.Divider(c)
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
				renderFakeIP()
				ui.Divider(c)
				renderConns()
			})
		})
		return
	}

	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
		renderSpeed()
		ui.Divider(c)
		renderTotal()
		ui.Divider(c)
		renderFakeIP()
		ui.Divider(c)
		renderConns()
	})
}
