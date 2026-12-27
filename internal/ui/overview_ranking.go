package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) dimLabel(d storage.Dimension) string {
	switch d {
	case storage.DimProcess:
		return u.T("explorer.dim_process")
	case storage.DimHost:
		return u.T("explorer.dim_host")
	case storage.DimOutbound:
		return u.T("explorer.dim_outbound")
	case storage.DimRule:
		return u.T("explorer.dim_rule")
	case storage.DimSourceIP:
		return u.T("explorer.dim_source_ip")
	case storage.DimDNSMode:
		return u.T("explorer.dim_dns_mode")
	default:
		return string(d)
	}
}

func (u *AppUI) renderFlowPage(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// Top flat toolbar strip
		ui.Dynamic(func() {
			u.DataRev.Get()
			u.UIRev.Get()
			isCompact := isCompactMemo.Get()
			ov := u.AnalyticsSnap.Overview
			showGrouping := u.FlowKindIdx == 2 || u.FlowKindIdx == 3

			ui.Row().
				Style(
					style.Width(style.Fill),
					style.Padding(9, 20),
					style.Background(style.Palette.Background),
					style.BorderColor(style.Palette.Border),
					style.Gap(10),
					style.Align(style.Center),
					style.Wrap(true),
					style.NoShrink(true),
					style.BorderWidth(0, 0, 1, 0),
				).
				Children(func() {
					u.shSegmented(u.FlowKindSig, func(idx int) {
						u.FlowKindIdx = idx
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompact)
					},
						u.T("flow.proc_outbound"),
						u.T("flow.rule_outbound"),
						u.T("flow.host_outbound"),
						u.T("flow.proc_host"),
					)
					ui.Spacer()
					if showGrouping {
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Switch(u.DomainGroupingSwitch, "").
								Label(u.T("overview.toggle_domain_grouping_short")).
								OnChange(func() {
									next := u.App.Core.Config()
									next.Monitor.DomainGroupingEnabled = u.DomainGroupingSwitch.Peek()
									_ = u.App.Core.SaveConfig(next)
									u.bumpUI()
									u.TriggerOverviewQuery(true, isCompact)
								})
							ui.Text(u.T("overview.toggle_domain_grouping_short")).Style(style.FontSize(theme.TextSM), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
						})
					}
					ui.Text(u.T("common.total")+" "+format.FormatBytes(ov.TotalBytes)).
						Style(style.FontSize(theme.TextSM), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
				})
		})

		ui.ScrollView().ScrollbarAxes(false, true).Style(style.Grow(1), style.Width(style.Fill), style.Padding(20, 24)).TrackScroll(u.MainScroll).Children(func() {
			ui.Dynamic(func() {
				u.DataRev.Get()
				u.UIRev.Get()
				pal := palMemo.Get()
				sankeyH := sizeReader.Get().Height - 150
				if sankeyH < 360 {
					sankeyH = 360
				} else if sankeyH > 620 {
					sankeyH = 620
				}
				renderFlowSankey(pal, u, u.AnalyticsSnap.FlowEdges, sankeyH)
			})
		})
	})
}

func (u *AppUI) renderExplorerPage(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// Compact sub-header bar: Dimensions + Search + Metric + Scale toggle (keeps TextInput mounted)
		ui.Column().
			Style(
				style.Width(style.Fill),
				style.Padding(2, 20, 8, 20),
				style.Background(style.Palette.Background),
				style.BorderColor(style.Palette.Border),
				style.Gap(7),
				style.NoShrink(true),
				style.BorderWidth(0, 0, 1, 0),
			).
			Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.DynamicOn(u.Locale, func(_ string) {
							u.shTabs(u.AnalyticsDimSig, true, func(idx int) {
								u.AnalyticsDimIdx = idx
								u.setSelectedEntity("")
								u.bumpUI()
								u.TriggerOverviewQuery(true, isCompactMemo.Peek())
							},
								TabItem{Label: u.T("explorer.dim_process")},
								TabItem{Label: u.T("explorer.dim_host")},
								TabItem{Label: u.T("explorer.dim_outbound")},
								TabItem{Label: u.T("explorer.dim_rule")},
								TabItem{Label: u.T("explorer.dim_source_ip")},
								TabItem{Label: u.T("explorer.dim_dns_mode")},
							)
						})
					})
					ui.Show(func() bool {
						return u.AnalyticsDimSig.Get() == 1 // storage.DimHost
					}, func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
							ui.Switch(u.DomainGroupingSwitch, "").
								Label(func() string { u.UIRev.Get(); return u.T("overview.toggle_domain_grouping_short") }).
								OnChange(func() {
									next := u.App.Core.Config()
									next.Monitor.DomainGroupingEnabled = u.DomainGroupingSwitch.Peek()
									_ = u.App.Core.SaveConfig(next)
									u.bumpUI()
									u.TriggerOverviewQuery(true, isCompactMemo.Peek())
								})
							ui.Text(func() string { u.UIRev.Get(); return u.T("overview.toggle_domain_grouping_short") }).
								Style(style.FontSize(theme.TextXS), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
						})
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					u.ExplorerSearchEl = u.searchInputWithClear(
						u.SearchQuery,
						func() string { u.UIRev.Get(); return u.T("explorer.search_placeholder") },
						func() style.Length {
							if isCompactMemo.Get() {
								return style.Px(150)
							}
							return style.Px(220)
						},
						nil,
					)

					ui.DynamicOn(u.Locale, func(_ string) {
						u.shSegmented(u.RankingMetricSig, func(idx int) {
							u.RankingMetric = idx
							switch idx {
							case 1:
								u.SortBy = storage.SortDownload
							case 2:
								u.SortBy = storage.SortUpload
							default:
								u.SortBy = storage.SortTotal
							}
							u.bumpUI()
							u.TriggerOverviewQuery(true, isCompactMemo.Peek())
						},
							u.T("overview.metric_both"),
							u.T("overview.metric_download"),
							u.T("overview.metric_upload"),
						)
					})

					ui.Spacer()

					// Compact scale toggle button instead of a second segmented bar
					ui.Dynamic(func() {
						u.UIRev.Get()
						bal := u.ScaleBalanced
						lbl := u.T("explorer.scale_linear")
						v := BtnSecondary
						if bal {
							lbl = u.T("explorer.scale_sqrt")
							v = BtnActive
						}
						u.shBtn(v, IconGauge, lbl).
							Tooltip(u.T("explorer.scale_tooltip")).
							OnClick(func() {
								u.ScaleBalanced = !u.ScaleBalanced
								if u.ScaleBalanced {
									u.ScaleBalancedSig.Set(1)
								} else {
									u.ScaleBalancedSig.Set(0)
								}
								u.bumpUI()
							})
					})
				})
			})

		// Body: Resizable Split with auto-collapsing Inspector (Scheme B: full-width table when nothing selected)
		isNarrowMemo := ui.NewMemo(func() bool {
			isCompact := isCompactMemo.Get()
			wsW := u.workspaceWidth(sizeReader.Get().Width, isCompact)
			return isCompact || wsW < 740
		})

		ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
			ui.Show(isNarrowMemo, func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					pal := palMemo.Get()
					isCompact := isCompactMemo.Get()
					snap := u.AnalyticsSnap
					curDim := u.analyticsDimension()
					filtered := u.filterRankingRows(snap.Rows)

					if u.SelectedEntity != "" {
						ui.ScrollView().ScrollbarAxes(false, true).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(pal.InspectorBg)).TrackScroll(u.MainScroll).Children(func() {
							u.renderInspectorSection(pal, snap, curDim, true, isCompact)
						})
					} else {
						u.renderRankingSection(pal, filtered, len(snap.Rows), curDim, isCompact)
					}
				})
			}, func() {
				ui.Split(u.ExplorerSplitW, func() {
					ui.Dynamic(func() {
						u.DataRev.Get()
						u.UIRev.Get()
						pal := palMemo.Get()
						isCompact := isCompactMemo.Get()
						filtered := u.filterRankingRows(u.AnalyticsSnap.Rows)
						u.renderRankingSection(pal, filtered, len(u.AnalyticsSnap.Rows), u.analyticsDimension(), isCompact)
					})
				}, func() {
					ui.ScrollView().
						ScrollbarAxes(false, true).
						Style(
							style.Width(style.Fill),
							style.Height(style.Fill),
							style.Background(func() style.Color { return palMemo.Get().InspectorBg }),
						).
						TrackScroll(u.DrillScroll).
						Children(func() {
							ui.Dynamic(func() {
								u.DataRev.Get()
								u.UIRev.Get()
								pal := palMemo.Get()
								isCompact := isCompactMemo.Get()
								u.renderInspectorSection(pal, u.AnalyticsSnap, u.analyticsDimension(), false, isCompact)
							})
						})
				}).
					Label(func() string { u.UIRev.Get(); return u.T("explorer.substats_title") }).
					Second().
					Collapsed(func() bool { return u.SelectedEntitySig.Get() == "" }).
					Reset(360).
					LimitsFunc(func(room float32) ui.SplitLimits {
						maxInsp := room * 0.48
						if maxInsp < 300 {
							maxInsp = 300
						} else if maxInsp > 480 {
							maxInsp = 480
						}
						return ui.SplitLimits{
							FirstMin:  360,
							SecondMin: 290,
							SecondMax: maxInsp,
						}
					}).
					Style(style.Width(style.Fill), style.Height(style.Fill))
			})
		})
	})
}

func (u *AppUI) filterRankingRows(rows []storage.AggregatedRow) []storage.AggregatedRow {
	q := strings.ToLower(strings.TrimSpace(u.SearchQuery.Get()))
	if q == "" {
		return rows
	}
	filtered := make([]storage.AggregatedRow, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Label), q) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func (u *AppUI) renderRankingSection(pal theme.Palette, rows []storage.AggregatedRow, totalRows int, curDim storage.Dimension, isCompact bool) {
	var grand, top3 int64
	var maxVal int64 = 1
	for i, r := range rows {
		grand += r.Total
		if i < 3 {
			top3 += r.Total
		}
		v := r.Total
		switch u.RankingMetric {
		case 1:
			v = r.Download
		case 2:
			v = r.Upload
		}
		if v > maxVal {
			maxVal = v
		}
	}
	var top3Share float64
	if grand > 0 {
		top3Share = float64(top3) * 100 / float64(grand)
	}

	useMono := curDim == storage.DimSourceIP || curDim == storage.DimHost

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(12, 20), style.Gap(8)).Children(func() {
		renderCompositionBar(pal, u, rows, u.SelectedEntity, 4)
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			ui.Text(u.T("explorer.top3_concentration")+": "+format.FormatShare(top3Share)).Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			ui.Spacer()
			countText := format.FormatCount(int64(len(rows)))
			if totalRows > len(rows) && strings.TrimSpace(u.SearchQuery.Peek()) != "" {
				countText = fmt.Sprintf("%s / %s", format.FormatCount(int64(len(rows))), format.FormatCount(int64(totalRows)))
			}
			ui.Text(u.T("explorer.active_items")+": "+countText).Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
		})

		if len(rows) == 0 {
			emptyState(IconTrophy, u.T("common.no_data"), u.T("common.empty_hint"))
			return
		}

		sortBtn := func(label string, target storage.SortBy, w float32) {
			active := u.SortBy == target
			fg := style.Palette.TextMuted
			if active {
				fg = style.Palette.Accent
				label = "↓ " + label
			}
			b := ui.ButtonBase().Style(style.Width(w), style.Height(22), style.HitSlop(3), style.Padding(0, 4), style.NoShrink(true), style.Cursor(style.CursorPointer)).Children(func() {
				ui.Text(label).Style(style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(fg), style.TextAlign(style.End), style.NoWrap(true))
			})
			b.OnClick(func() {
				u.SortBy = target
				switch target {
				case storage.SortDownload:
					u.RankingMetric = 1
					u.RankingMetricSig.Set(1)
				case storage.SortUpload:
					u.RankingMetric = 2
					u.RankingMetricSig.Set(2)
				case storage.SortTotal:
					u.RankingMetric = 0
					u.RankingMetricSig.Set(0)
				}
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})
		}

		ui.Row().Style(style.Width(style.Fill), style.Padding(4, 14, 4, 10), style.BorderColor(style.Palette.Border), style.Gap(6), style.Align(style.Center), style.NoShrink(true), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("#").Style(style.Font(theme.MonoFont), style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Width(22), style.NoShrink(true))
			ui.Text(u.T("explorer.col_name")).Style(style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
			if !isCompact {
				sortBtn(u.T("common.download"), storage.SortDownload, 74)
				sortBtn(u.T("common.upload"), storage.SortUpload, 74)
			}
			sortBtn(u.T("common.total"), storage.SortTotal, 78)
			if !isCompact {
				sortBtn(u.T("explorer.col_hits"), storage.SortHits, 52)
			}
			ui.Text(u.T("explorer.col_share")).Style(style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Width(46), style.TextAlign(style.End), style.NoShrink(true))
		})

		metric := u.RankingMetric
		balanced := u.ScaleBalanced
		selEntity := u.SelectedEntity

		ui.List(rows, func(r storage.AggregatedRow) string { return r.Label }, func(r storage.AggregatedRow, row ui.ListRow) {
			selected := r.Label == selEntity
			val := r.Total
			switch metric {
			case 1:
				val = r.Download
			case 2:
				val = r.Upload
			}
			ratio := float64(val) / float64(maxVal)
			if balanced {
				ratio = math.Sqrt(ratio)
			}
			if ratio < 0 {
				ratio = 0
			} else if ratio > 1 {
				ratio = 1
			}

			share := float64(0)
			if grand > 0 {
				share = float64(r.Total) * 100 / float64(grand)
			}

			attrs := []style.Attr{
				style.Width(style.Fill),
				style.Height(32),
				style.Margin(0, 0, 2, 0),
				style.Radius(theme.Radius),
				style.Cursor(style.CursorPointer),
			}
			if selected {
				attrs = append(attrs, style.Background(style.Palette.Accent.Alpha(0.12)))
			} else {
				attrs = append(attrs,
					style.Hover(style.Background(style.Palette.SurfaceHover)),
					style.Pressed(style.Background(style.Palette.SurfacePressed)),
				)
			}
			btn := ui.ButtonBase().Style(attrs...)

			btn.Draw(func(painter *ui.Painter, rect ui.Rect) {
				fillW := rect.W * float32(ratio)
				if fillW > 2 {
					alpha := float32(0.10)
					if selected {
						alpha = 0.17
					}
					painter.Clip(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, theme.Radius, func() {
						switch {
						case metric == 0 && r.Total > 0:
							dFrac := float32(r.Download) / float32(r.Total)
							dw := fillW * dFrac
							if dw > 0 {
								painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: dw, H: rect.H}, pal.Down.Alpha(alpha), 0)
							}
							if dw < fillW {
								painter.Fill(ui.Rect{X: rect.X + dw, Y: rect.Y, W: fillW - dw, H: rect.H}, pal.Up.Alpha(alpha), 0)
							}
						case metric == 2:
							painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, pal.Up.Alpha(alpha), 0)
						default:
							painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, pal.Down.Alpha(alpha), 0)
						}
					})
				}
				if selected {
					painter.Fill(ui.Rect{X: rect.X + 2, Y: rect.Y + 6, W: 2.5, H: rect.H - 12}, style.Palette.Accent, 1)
				}
			})

			btn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 14, 0, 10), style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(func() string { return strconv.Itoa(row.Index() + 1) }).Style(style.Font(theme.MonoFont), style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(22), style.NoShrink(true))
					lblAttrs := []style.Attr{style.FontSize(theme.TextBase), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("...")}
					if useMono {
						lblAttrs = append(lblAttrs, style.Font(theme.MonoFont), style.FontSize(theme.TextSM))
					}
					if selected {
						lblAttrs = append(lblAttrs, style.FontWeight(600), style.TextColor(style.Palette.Accent))
					} else {
						lblAttrs = append(lblAttrs, style.TextColor(style.Palette.Text))
					}
					ui.Text(r.Label).Style(lblAttrs...)
					if !isCompact {
						ui.Text(format.FormatBytes(r.Download)).Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(74), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
						ui.Text(format.FormatBytes(r.Upload)).Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(74), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
					}
					ui.Text(format.FormatBytes(r.Total)).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.Width(78), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
					if !isCompact {
						ui.Text(format.FormatCount(r.Count)).Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(52), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
					}
					ui.Text(format.FormatShare(share)).Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(46), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
				})
			})
			rowLabel := r.Label
			btn.OnClick(func() {
				if u.SelectedEntity == rowLabel && !isCompact {
					u.setSelectedEntity("")
				} else {
					u.setSelectedEntity(rowLabel)
				}
				u.EntityHoverIdx.Set(-1)
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})
			btn.ContextMenu(func(m *ui.Menu) {
				m.Item(u.T("common.copy")).OnClick(func() {
					u.copyWithToast(rowLabel)
				})
				switch curDim {
				case storage.DimHost, storage.DimSourceIP:
					m.Item(u.T("explorer.test_rule")).OnClick(func() {
						u.openRuleTesterWith(rowLabel, "")
					})
				case storage.DimProcess:
					m.Item(u.T("explorer.test_rule")).OnClick(func() {
						u.openRuleTesterWith("", rowLabel)
					})
				}
			})
		}).KeepOffset(true).ScrollbarAxes(false, true).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(120))
	})
}

func (u *AppUI) renderInspectorSection(pal theme.Palette, snap storage.OverviewAnalyticsSnapshot, parentDim storage.Dimension, showBack bool, isCompact bool) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(16, 18), style.Gap(10)).Children(func() {
		if u.SelectedEntity == "" {
			return
		}

		var selRow *storage.AggregatedRow
		var grand int64
		for i := range snap.Rows {
			grand += snap.Rows[i].Total
			if snap.Rows[i].Label == u.SelectedEntity {
				selRow = &snap.Rows[i]
			}
		}

		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			if showBack {
				u.shBtn(BtnSecondary, IconArrowLeft, u.T("explorer.back_to_list")).OnClick(func() {
					u.setSelectedEntity("")
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}
			u.inlineTag(u.dimLabel(parentDim), style.Palette.TextMuted, style.Palette.Surface)
			u.inlineTag(fmt.Sprintf("%d %s", len(snap.Substats), u.T("explorer.items_suffix")), style.Palette.TextMuted, style.Palette.Surface)
			ui.Spacer()
			if selRow != nil && grand > 0 {
				share := float64(selRow.Total) * 100 / float64(grand)
				u.inlineTag(format.FormatShare(share), style.Palette.Accent, style.Palette.Accent.Alpha(0.12))
			}
			if !showBack {
				u.iconBtnCompact(IconClose, u.T("common.cancel")).OnClick(func() {
					u.setSelectedEntity("")
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}
		})

		titleAttrs := []style.Attr{style.FontSize(theme.TextMD), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("...")}
		if parentDim == storage.DimHost || parentDim == storage.DimSourceIP {
			titleAttrs = append(titleAttrs, style.Font(theme.MonoFont))
		}
		ui.Text(u.SelectedEntity).Tooltip(u.SelectedEntity).Style(titleAttrs...)

		if selRow != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(format.FormatBytes(selRow.Total)).Style(style.FontSize(theme.TextBase), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text))
					ui.Spacer()
					ui.Text("↓ "+format.FormatBytes(selRow.Download)+" · ↑ "+format.FormatBytes(selRow.Upload)).
						Style(style.FontSize(theme.TextXS), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
				})
				ratioBar(pal, selRow.Download, selRow.Upload, 3.5)
			})
		}

		if len(snap.EntityTrend) >= 2 {
			n := len(snap.EntityTrend)
			xs := make([]float32, n)
			downs := make([]int64, n)
			ups := make([]int64, n)
			tss := make([]int64, n)
			for i, pt := range snap.EntityTrend {
				xs[i] = float32(i) / float32(n-1)
				downs[i] = pt.Download
				ups[i] = pt.Upload
				tss[i] = pt.Timestamp
			}
			daily := n >= 2 && snap.EntityTrend[1].Timestamp-snap.EntityTrend[0].Timestamp >= storage.DailyBucketMs
			ui.Column().Style(style.Width(style.Fill), style.Gap(4), style.Padding(10), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(theme.Radius)).Children(func() {
				ui.Text(u.T("explorer.entity_trend")).Style(style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
				renderSparklineSeries(pal, xs, downs, ups, tss, daily, 64, true, u.EntityHoverIdx)
			})
		}

		ui.Divider()

		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text(u.T("explorer.substats_title")).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.TextColor(style.Palette.Text))
			ui.Spacer()
			if len(snap.AvailableDrillDims) > 0 {
				dimLabels := make([]string, len(snap.AvailableDrillDims))
				curIdx := 0
				for idx, d := range snap.AvailableDrillDims {
					lbl := u.dimLabel(d)
					if parentDim == storage.DimHost && d == storage.DimHost {
						lbl = u.T("explorer.subdomains")
					}
					dimLabels[idx] = lbl
					if snap.ActiveDrillDim == d {
						curIdx = idx
					}
				}
				avail := snap.AvailableDrillDims
				u.flatSegmented(curIdx, func(idx int) {
					if idx >= 0 && idx < len(avail) {
						u.DrillDim = avail[idx]
						u.bumpUI()
						u.TriggerOverviewQuery(true, isCompact)
					}
				}, dimLabels...)
			}
		})

		renderCompositionBar(pal, u, snap.Substats, "", 4)

		if len(snap.Substats) == 0 {
			emptyState(IconLayers, u.T("common.no_data"), "")
			return
		}

		var maxSub int64 = 1
		var subTotal int64
		for _, sub := range snap.Substats {
			subTotal += sub.Total
			if sub.Total > maxSub {
				maxSub = sub.Total
			}
		}
		if subTotal <= 0 {
			subTotal = 1
		}

		ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
			for i, sub := range snap.Substats {
				subLabel := sub.Label
				pct := float64(sub.Total) * 100 / float64(subTotal)
				rowEl := proportionalRow(
					i+1,
					subLabel,
					format.FormatBytes(sub.Total),
					format.FormatShare(pct),
					float32(sub.Total)/float32(maxSub),
					pal.Down,
					false,
				).Key(i)
				rowEl.ContextMenu(func(m *ui.Menu) {
					m.Item(u.T("common.copy")).OnClick(func() {
						u.copyWithToast(subLabel)
					})
				})
			}
		})
	})
}
