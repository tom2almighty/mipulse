package ui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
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

func (u *AppUI) renderMonitorSubToolbar(palMemo *ui.Memo[theme.Palette], isCompactMemo *ui.Memo[bool]) {
	ui.Row().
		Style(s.Width(s.Fill), s.Padding(6, 16), s.Background(s.Palette.Background), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.NoShrink(true)).
		Children(func() {
			u.renderMonitorFilterControls(palMemo, false, isCompactMemo)
		})
}

func (u *AppUI) renderMonitorHeaderFilters(palMemo *ui.Memo[theme.Palette], isCompactMemo *ui.Memo[bool]) {
	u.renderMonitorFilterControls(palMemo, true, isCompactMemo)
}

func (u *AppUI) renderMonitorFilterControls(
	palMemo *ui.Memo[theme.Palette],
	showRefresh bool,
	isCompactMemo *ui.Memo[bool],
) {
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

	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
		// Compact range switcher
		ui.Row().
			Style(
				s.Height(28),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border.Alpha(0.75)),
				s.Radius(7),
				s.Padding(2.5),
				s.Gap(2),
				s.Align(s.Center),
			).
			Children(func() {
				for i, rt := range rangeTabs {
					tab := rt
					isActive := func() bool {
						u.UIRev.Get()
						return u.Range == tab.r
					}
					btn := ui.ButtonBase().
						Style(
							s.Height(23),
							s.Radius(5),
							s.Padding(0, 9),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.7)), s.TextColor(s.Palette.Text)),
							s.Dynamic(func() s.Attr {
								if isActive() {
									return s.Of(
										s.Background(palMemo.Get().SegmentThumb),
										s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.12)}),
										s.TextColor(s.Palette.Text),
									)
								}
								return s.Of(
									s.Background(s.Transparent),
									s.TextColor(s.Palette.TextMuted),
								)
							}),
						).
						Key(i)
					btn.Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T(tab.key) }).Style(
							s.FontSize(11.5),
							s.NoWrap(true),
							s.Dynamic(func() s.Attr {
								if isActive() {
									return s.FontWeight(600)
								}
								return s.FontWeight(500)
							}),
						)
					})
					btn.OnClick(func() {
						u.Range = tab.r
						u.CustomStartStr.Set("")
						u.CustomEndStr.Set("")
						u.CustomRangeOpen.Set(false)
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompactMemo.Peek())
					})
				}
			})

		// Custom date range trigger + popover
		hasCustomRange := func() bool {
			u.UIRev.Get()
			return u.Range == RangeCustom && (u.CustomStartStr.Get() != "" || u.CustomEndStr.Get() != "")
		}
		dateBtn := ui.ButtonBase().
			Style(
				s.Height(28),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
				s.Cursor(s.CursorPointer),
				s.BorderWidth(1),
				s.Radius(6),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Pressed(s.Background(s.Palette.SurfacePressed)),
				s.Dynamic(func() s.Attr {
					if hasCustomRange() {
						return s.Of(
							s.Padding(0, 10),
							s.Background(s.Palette.Accent.Alpha(0.12)),
							s.BorderColor(s.Palette.Accent.Alpha(0.45)),
						)
					}
					return s.Of(
						s.Width(28),
						s.Background(s.Transparent),
						s.BorderColor(s.Transparent),
					)
				}),
			).
			Tooltip(func() string { u.UIRev.Get(); return u.T("range.custom_placeholder") })

		dateBtn.Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Icon(IconCalendar).Style(
					s.Width(14),
					s.Height(14),
					s.NoShrink(true),
					s.TextColor(func() s.Color {
						if hasCustomRange() {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}),
				)
				ui.Show(hasCustomRange, func() {
					ui.Text(func() string {
						return fmt.Sprintf("%s → %s", u.CustomStartDate.Get().Format("01-02"), u.CustomEndDate.Get().Format("01-02"))
					}).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Accent), s.NoWrap(true))
				})
			})
		})

		stepSig := ui.NewSignal(u.CustomDateStep)
		dateBtn.OnClick(func() {
			next := !u.CustomRangeOpen.Peek()
			u.CustomRangeOpen.Set(next)
			if next {
				u.CustomDateStep = 0
				stepSig.Set(0)
			}
		})

		ui.Popover(dateBtn, u.CustomRangeOpen, func(panel ui.Element) {
			ui.Column().Style(s.Padding(10), s.Gap(10)).Children(func() {
				renderSlot := func(titleKey string, dateSig *ui.Signal[time.Time], step int) {
					slot := ui.ButtonBase().
						Style(
							s.Grow(1),
							s.Padding(5, 8),
							s.BorderWidth(1),
							s.Radius(6),
							s.Cursor(s.CursorPointer),
							s.Dynamic(func() s.Attr {
								if stepSig.Get() == step {
									return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.08)))
								}
								return s.Of(s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface))
							}),
						).
						Children(func() {
							ui.Column().Style(s.Gap(1)).Children(func() {
								ui.Text(func() string { u.UIRev.Get(); return u.T(titleKey) }).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
								ui.Text(func() string { return dateSig.Get().Format("2006-01-02") }).Style(s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true))
							})
						})
					slot.OnClick(func() {
						u.CustomDateStep = step
						stepSig.Set(step)
					})
				}

				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					renderSlot("range.start_date", u.CustomStartDate, 0)
					ui.Text("→").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					renderSlot("range.end_date", u.CustomEndDate, 1)
				})

				ui.Show(func() bool { return stepSig.Get() == 0 }, func() {
					ui.Calendar(u.CustomStartDate).Browse().OnChange(func() {
						st := u.CustomStartDate.Peek()
						if st.After(u.CustomEndDate.Peek()) {
							u.CustomEndDate.Set(st)
						}
						u.CustomDateStep = 1
						stepSig.Set(1)
					})
				}, func() {
					ui.Calendar(u.CustomEndDate).Browse().OnChange(func() {
						en := u.CustomEndDate.Peek()
						if en.Before(u.CustomStartDate.Peek()) {
							u.CustomStartDate.Set(en)
						}
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Justify(s.End)).Children(func() {
					ui.Button(func() string { u.UIRev.Get(); return u.T("common.cancel") }).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
						u.CustomStartStr.Set("")
						u.CustomEndStr.Set("")
						if u.Range == RangeCustom {
							u.Range = Range24H
						}
						u.CustomRangeOpen.Set(false)
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompactMemo.Peek())
					})
					ui.PrimaryButton(func() string { u.UIRev.Get(); return u.T("common.apply") }).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
						u.CustomStartStr.Set(u.CustomStartDate.Peek().Format("2006-01-02"))
						u.CustomEndStr.Set(u.CustomEndDate.Peek().Format("2006-01-02"))
						u.Range = RangeCustom
						u.CustomRangeOpen.Set(false)
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompactMemo.Peek())
					})
				})
			})
		})

		// DNS filter dropdown (hidden on Rules page)
		ui.Show(func() bool { return u.ActivePageSig.Get() != PageRules }, func() {
			dnsValues := []string{"", "fake-ip", "fake-ip-unresolved", "normal"}
			dnsLabels := func() []string {
				u.UIRev.Get()
				return []string{
					u.T("dns.all"),
					u.T("dns.fakeip"),
					u.T("dns.unresolved"),
					u.T("dns.normal"),
				}
			}
			resolveDNSLabel := func() string {
				labels := []string{
					u.T("dns.all"),
					u.T("dns.fakeip"),
					u.T("dns.unresolved"),
					u.T("dns.normal"),
				}
				for i, v := range dnsValues {
					if v == u.DNSFilter {
						return labels[i]
					}
				}
				return labels[0]
			}
			dnsLabelSig := ui.NewSignal(resolveDNSLabel())
			ui.Watch(func() uint64 { return u.UIRev.Get() }, func(_, _ uint64) {
				dnsLabelSig.Set(resolveDNSLabel())
			})

			ui.Select(dnsLabelSig, dnsLabels).
				Style(s.Width(104)).
				Label(func() string { u.UIRev.Get(); return u.T("dns.all") }).
				OnChange(func() {
					chosen := dnsLabelSig.Peek()
					for i, lbl := range dnsLabels() {
						if lbl == chosen {
							u.DNSFilter = dnsValues[i]
							break
						}
					}
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompactMemo.Peek())
				})
		})

		// Native Switch for Hide DIRECT
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Tooltip(func() string { u.UIRev.Get(); return u.T("overview.filter_hide_direct") }).Children(func() {
			ui.Switch(u.HideDirectSwitch, "").
				Label(func() string { u.UIRev.Get(); return u.T("overview.filter_hide_direct") }).
				OnChange(func() {
					next := u.App.Core.Config()
					next.Monitor.FilterDirectTraffic = u.HideDirectSwitch.Peek()
					_ = u.App.Core.SaveConfig(next)
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompactMemo.Peek())
				})
			ui.Text(func() string { u.UIRev.Get(); return u.T("overview.filter_hide_direct") }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		})

		if showRefresh {
			iconBtn(IconRotateCw, 28, false, s.Palette.Accent, u.T("common.refresh")).OnClick(func() {
				isCompact := isCompactMemo.Peek()
				if u.ActivePage == PageRules {
					u.syncRulesManual(isCompact)
				} else {
					u.TriggerOverviewQuery(true, isCompact)
				}
			})
		}
	})
}

func (u *AppUI) renderMetricRibbon(palMemo *ui.Memo[theme.Palette], isCompactMemo *ui.Memo[bool]) {
	currentOverview := func() storage.OverviewStats {
		u.DataRev.Get()
		p := u.ActivePageSig.Get()
		if p == PageExplorer || p == PageFlow {
			return u.AnalyticsSnap.Overview
		}
		return u.TrendSnap.Overview
	}

	renderCell := func(labelKey string, mainVal, subVal func() string, footer func()) {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(16, 20), s.Gap(4)).Children(func() {
			ui.Text(func() string { u.UIRev.Get(); return u.T(labelKey) }).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
			ui.Text(mainVal).Style(s.FontSize(20), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.SingleLine(true))
			if subVal != nil {
				ui.Text(subVal).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
			}
			if footer != nil {
				footer()
			}
		})
	}

	renderSpeed := func() {
		renderCell(
			"overview.kpi_realtime_speed",
			func() string {
				u.FastRev.Get()
				return "↓ " + format.FormatSpeed(u.AggStatus.DownloadSpeed)
			},
			func() string {
				u.FastRev.Get()
				return "↑ " + format.FormatSpeed(u.AggStatus.UploadSpeed)
			},
			func() {
				u.renderInlineSparkline(palMemo, 20)
			},
		)
	}

	renderTotal := func() {
		renderCell(
			"overview.kpi_total_traffic",
			func() string { return format.FormatBytes(currentOverview().TotalBytes) },
			func() string {
				ov := currentOverview()
				return "↓ " + format.FormatBytes(ov.TotalDownload) + " · ↑ " + format.FormatBytes(ov.TotalUpload)
			},
			func() {
				ui.Box().Style(s.Padding(4, 0, 0, 0), s.Width(s.Fill)).Children(func() {
					bar := ui.Box().Style(s.Width(s.Fill), s.Height(3.5))
					bar.Draw(func(painter *ui.Painter, r ui.Rect) {
						ov := u.TrendSnap.Overview
						if u.ActivePage == PageExplorer || u.ActivePage == PageFlow {
							ov = u.AnalyticsSnap.Overview
						}
						pal := palMemo.Peek()
						rad := r.H / 2
						painter.Fill(r, s.Palette.Border, rad)
						total := ov.TotalDownload + ov.TotalUpload
						if total <= 0 {
							return
						}
						downFrac := float32(ov.TotalDownload) / float32(total)
						painter.Clip(r, rad, func() {
							dw := r.W * downFrac
							if dw > 0 {
								painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: dw, H: r.H}, pal.Down, 0)
							}
							if dw < r.W {
								painter.Fill(ui.Rect{X: r.X + dw, Y: r.Y, W: r.W - dw, H: r.H}, pal.Up, 0)
							}
						})
					})
					ui.Effect(func() {
						u.DataRev.Get()
						u.ActivePageSig.Get()
						palMemo.Get()
						bar.Repaint()
					})
				})
			},
		)
	}

	renderFakeIP := func() {
		renderCell(
			"overview.kpi_fakeip_ratio",
			func() string { return format.FormatPercent(currentOverview().FakeIPRatio) },
			func() string {
				u.UIRev.Get()
				ov := currentOverview()
				sub := format.FormatBytes(ov.FakeIPBytes)
				if ov.UnresolvedFakeIPBytes > 0 {
					sub += " · " + u.T("dns.unresolved") + " " + format.FormatBytes(ov.UnresolvedFakeIPBytes)
				}
				return sub
			},
			nil,
		)
	}

	renderConns := func() {
		renderCell(
			"overview.kpi_active_connections",
			func() string {
				u.FastRev.Get()
				return format.FormatCount(int64(u.AggStatus.ActiveConnections))
			},
			func() string {
				u.UIRev.Get()
				ov := currentOverview()
				return fmt.Sprintf("%s %s · %s %s",
					format.FormatCount(ov.ProcessCount), u.T("explorer.dim_process"),
					format.FormatCount(ov.HostCount), u.T("explorer.dim_host"),
				)
			},
			nil,
		)
	}

	ui.Show(isCompactMemo, func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
				renderSpeed()
				ui.Divider()
				renderTotal()
			})
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
				renderFakeIP()
				ui.Divider()
				renderConns()
			})
		})
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
			renderSpeed()
			ui.Divider()
			renderTotal()
			ui.Divider()
			renderFakeIP()
			ui.Divider()
			renderConns()
		})
	})
}
