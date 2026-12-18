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
	side := theme.SidebarExpandedWidth + 1
	if u.SidebarCollapsed || isCompact {
		side = theme.SidebarCompactWidth + 1
	}
	w := winW - side
	if w < 280 {
		return 280
	}
	return w
}

func (u *AppUI) renderMonitorSubToolbar(isCompactMemo *ui.Memo[bool]) {
	ui.Row().
		Style(s.Width(s.Fill), s.Padding(6, 16), s.Background(s.Palette.Background), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.NoShrink(true)).
		Children(func() {
			u.renderMonitorFilterControls(false, isCompactMemo)
		})
}

func (u *AppUI) renderMonitorHeaderFilters(isCompactMemo *ui.Memo[bool]) {
	u.renderMonitorFilterControls(true, isCompactMemo)
}

func (u *AppUI) renderMonitorFilterControls(
	showRefresh bool,
	isCompactMemo *ui.Memo[bool],
) {
	rangeValues := []TimeRange{Range1H, Range24H, Range7D, Range30D, RangeAll}

	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
		// Unified skin-aware range switcher
		ui.DynamicOn(u.Locale, func(_ string) {
			u.shSegmented(u.RangeSig, func(idx int) {
				if idx < 0 || idx >= len(rangeValues) {
					return
				}
				u.Range = rangeValues[idx]
				u.CustomStartStr.Set("")
				u.CustomEndStr.Set("")
				u.CustomRangeOpen.Set(false)
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompactMemo.Peek())
			},
				u.T("range.h1"),
				u.T("range.h24"),
				u.T("range.d7"),
				u.T("range.d30"),
				u.T("range.all"),
			)
		})

		// Custom date range trigger + popover (with quick presets)
		hasCustomRange := func() bool {
			u.UIRev.Get()
			return u.Range == RangeCustom && (u.CustomStartStr.Get() != "" || u.CustomEndStr.Get() != "")
		}
		dateBtn := ui.ButtonBase().
			Style(
				s.Height(func() s.Length { return s.Px(u.pal().ControlH) }),
				s.HitSlop(3),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
				s.Cursor(s.CursorPointer),
				s.BorderWidth(1),
				s.Radius(func() float32 { return u.pal().Radius }),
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
						s.Width(u.pal().ControlH),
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
					}).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.Accent), s.NoWrap(true))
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

		applyQuickRange := func(daysBack int) {
			now := time.Now()
			start := now.AddDate(0, 0, -daysBack)
			u.CustomStartDate.Set(start)
			u.CustomEndDate.Set(now)
			u.CustomStartStr.Set(start.Format("2006-01-02"))
			u.CustomEndStr.Set(now.Format("2006-01-02"))
			u.Range = RangeCustom
			u.RangeSig.Set(-1)
			u.CustomRangeOpen.Set(false)
			u.bumpUI()
			u.TriggerOverviewQuery(true, isCompactMemo.Peek())
		}

		ui.Popover(dateBtn, u.CustomRangeOpen, func(panel ui.Element) {
			panel.Style(s.Background(func() s.Color { return u.pal().PopoverBg }), s.BorderColor(s.Palette.BorderStrong), s.Shadow(theme.ShadowMD))
			ui.Column().Style(s.Padding(10), s.Gap(10)).Children(func() {
				// Quick presets strip
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					quickPill := func(key string, days int) {
						b := ui.ButtonBase().
							Style(
								s.Grow(1),
								s.Height(24),
								s.Padding(0, 8),
								s.Radius(func() float32 { return u.pal().Radius }),
								s.Background(s.Palette.Surface),
								s.BorderWidth(1),
								s.BorderColor(s.Palette.Border),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							).
							Children(func() {
								ui.Text(func() string { u.UIRev.Get(); return u.T(key) }).
									Style(s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.Text), s.NoWrap(true))
							})
						b.OnClick(func() { applyQuickRange(days) })
					}
					quickPill("range.quick_today", 0)
					quickPill("range.quick_3d", 2)
					quickPill("range.quick_7d", 6)
				})

				renderSlot := func(titleKey string, dateSig *ui.Signal[time.Time], step int) {
					slot := ui.ButtonBase().
						Style(
							s.Grow(1),
							s.Padding(5, 8),
							s.BorderWidth(1),
							s.Radius(func() float32 { return u.pal().Radius }),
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
								ui.Text(func() string { return dateSig.Get().Format("2006-01-02") }).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true))
							})
						})
					slot.OnClick(func() {
						u.CustomDateStep = step
						stepSig.Set(step)
					})
				}

				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					renderSlot("range.start_date", u.CustomStartDate, 0)
					ui.Text("→").Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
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
							u.RangeSig.Set(1)
						}
						u.CustomRangeOpen.Set(false)
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompactMemo.Peek())
					})
					ui.PrimaryButton(func() string { u.UIRev.Get(); return u.T("common.apply") }).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
						u.CustomStartStr.Set(u.CustomStartDate.Peek().Format("2006-01-02"))
						u.CustomEndStr.Set(u.CustomEndDate.Peek().Format("2006-01-02"))
						u.Range = RangeCustom
						u.RangeSig.Set(-1)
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

		// Native Switch for Show DIRECT (ON = include DIRECT traffic, OFF = proxy traffic only)
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Tooltip(func() string { u.UIRev.Get(); return u.T("overview.filter_show_direct") }).Children(func() {
			ui.Switch(u.ShowDirectSwitch, "").
				Label(func() string { u.UIRev.Get(); return u.T("overview.filter_show_direct") }).
				OnChange(func() {
					next := u.App.Core.Config()
					next.Monitor.FilterDirectTraffic = !u.ShowDirectSwitch.Peek()
					_ = u.App.Core.SaveConfig(next)
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompactMemo.Peek())
				})
			ui.Text(func() string { u.UIRev.Get(); return u.T("overview.filter_show_direct") }).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		})

		if showRefresh {
			u.iconBtn(IconRotateCw, theme.ControlMD, false, s.Palette.Accent, u.T("common.refresh")).OnClick(func() {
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
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(14, 18), s.Gap(4)).Children(func() {
			ui.Text(func() string { u.UIRev.Get(); return u.T(labelKey) }).Style(s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
			ui.Text(mainVal).Style(s.FontSize(theme.TextKPI), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.SingleLine(true))
			if subVal != nil {
				ui.Text(subVal).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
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

	ui.Box().Style(s.Width(s.Fill), s.Background(func() s.Color { return palMemo.Get().CardBg })).Children(func() {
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
	})
}
