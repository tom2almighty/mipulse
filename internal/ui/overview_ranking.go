package ui

import (
	"fmt"
	"math"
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
			pal := palMemo.Get()
			isCompact := isCompactMemo.Get()
			ov := u.AnalyticsSnap.Overview
			showGrouping := u.FlowKindIdx == 2 || u.FlowKindIdx == 3

			ui.Row().
				Style(
					style.Width(style.Fill),
					style.Padding(10, 20),
					style.BorderColor(style.Palette.Border),
					style.Gap(10),
					style.Align(style.Center),
					style.Wrap(true),
					style.NoShrink(true),
					style.BorderWidth(0, 0, 1, 0),
				).
				Children(func() {
					flatSegmented(pal, u.FlowKindIdx, func(idx int) {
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
							ui.Text(u.T("overview.toggle_domain_grouping_short")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
						})
					}
					ui.Text(u.T("common.total")+" "+format.FormatBytes(ov.TotalBytes)).
						Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
				})
		})

		ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill), style.Padding(20, 24)).TrackScroll(u.MainScroll).Children(func() {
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
		// Sub-header bar: Dimensions + Search + Metric + Scale (keeps TextInput mounted)
		ui.Column().
			Style(
				style.Width(style.Fill),
				style.Padding(4, 20, 8, 20),
				style.BorderColor(style.Palette.Border),
				style.Gap(8),
				style.NoShrink(true),
				style.BorderWidth(0, 0, 1, 0),
			).
			Children(func() {
				ui.Dynamic(func() {
					u.UIRev.Get()
					isCompact := isCompactMemo.Get()
					curDim := u.analyticsDimension()

					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							flatTabs(u.AnalyticsDimIdx, func(idx int) {
								u.AnalyticsDimIdx = idx
								u.SelectedEntity = ""
								u.bumpUI()
								u.TriggerOverviewQuery(true, isCompact)
							},
								u.T("explorer.dim_process"),
								u.T("explorer.dim_host"),
								u.T("explorer.dim_outbound"),
								u.T("explorer.dim_rule"),
								u.T("explorer.dim_source_ip"),
								u.T("explorer.dim_dns_mode"),
							)
						})
						if curDim == storage.DimHost {
							ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
								ui.Switch(u.DomainGroupingSwitch, "").
									Label(u.T("overview.toggle_domain_grouping_short")).
									OnChange(func() {
										next := u.App.Core.Config()
										next.Monitor.DomainGroupingEnabled = u.DomainGroupingSwitch.Peek()
										_ = u.App.Core.SaveConfig(next)
										u.bumpUI()
										u.TriggerOverviewQuery(true, isCompact)
									})
								ui.Text(u.T("overview.toggle_domain_grouping_short")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
							})
						}
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.TextInput(u.SearchQuery).
						Placeholder(func() string { u.UIRev.Get(); return u.T("explorer.search_placeholder") }).
						Style(style.Width(func() style.Length {
							if isCompactMemo.Get() {
								return style.Px(150)
							}
							return style.Px(210)
						})).
						Label(func() string { u.UIRev.Get(); return u.T("explorer.search_placeholder") })

					ui.Dynamic(func() {
						u.UIRev.Get()
						pal := palMemo.Get()
						isCompact := isCompactMemo.Get()

						flatSegmented(pal, u.RankingMetric, func(idx int) {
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
							u.TriggerOverviewQuery(true, isCompact)
						},
							u.T("overview.metric_both"),
							u.T("overview.metric_download"),
							u.T("overview.metric_upload"),
						)
					})

					ui.Spacer()

					ui.Dynamic(func() {
						u.UIRev.Get()
						pal := palMemo.Get()
						scaleIdx := 0
						if u.ScaleBalanced {
							scaleIdx = 1
						}
						ui.Box().Tooltip(u.T("explorer.scale_tooltip")).Children(func() {
							flatSegmented(pal, scaleIdx, func(idx int) {
								u.ScaleBalanced = idx == 1
								u.bumpUI()
							}, u.T("explorer.scale_linear"), u.T("explorer.scale_sqrt"))
						})
					})
				})
			})

		// Body: Ranking list + Inspector panel
		ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				u.DataRev.Get()
				u.UIRev.Get()
				pal := palMemo.Get()
				sz := sizeReader.Get()
				winW, winH := sz.Width, sz.Height
				isCompact := isCompactMemo.Get()
				wsW := u.workspaceWidth(winW, isCompact)
				isNarrow := isCompact || wsW < 740
				snap := u.AnalyticsSnap
				curDim := u.analyticsDimension()

				listH := winH - 220
				if listH < 320 {
					listH = 320
				}

				q := strings.ToLower(strings.TrimSpace(u.SearchQuery.Get()))
				filtered := snap.Rows
				if q != "" {
					filtered = make([]storage.AggregatedRow, 0, len(snap.Rows))
					for _, r := range snap.Rows {
						if strings.Contains(strings.ToLower(r.Label), q) {
							filtered = append(filtered, r)
						}
					}
				}

				if isNarrow {
					ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(u.MainScroll).Children(func() {
						if u.SelectedEntity != "" {
							u.renderInspectorSection(pal, snap, curDim, true, isCompact)
						} else {
							u.renderRankingSection(pal, filtered, isCompact, listH)
						}
					})
					return
				}

				inspectorW := wsW * 0.36
				if inspectorW < 310 {
					inspectorW = 310
				} else if inspectorW > 410 {
					inspectorW = 410
				}

				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						u.renderRankingSection(pal, filtered, isCompact, listH)
					})
					ui.Divider()
					ui.ScrollView().Style(style.Width(inspectorW), style.NoShrink(true)).TrackScroll(u.DrillScroll).Children(func() {
						u.renderInspectorSection(pal, snap, curDim, false, isCompact)
					})
				})
			})
		})
	})
}

func (u *AppUI) renderRankingSection(pal theme.Palette, rows []storage.AggregatedRow, isCompact bool, listH float32) {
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

	ui.Column().Style(style.Width(style.Fill), style.Padding(14, 20), style.Gap(8)).Children(func() {
		renderCompositionBar(pal, u, rows, u.SelectedEntity, 4)
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(u.T("explorer.top3_concentration")+": "+format.FormatShare(top3Share)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
			ui.Spacer()
			ui.Text(u.T("explorer.active_items")+": "+format.FormatCount(int64(len(rows)))).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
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
			b := ui.ButtonBase().Style(style.Width(w), style.Height(22), style.Padding(0, 4), style.NoShrink(true), style.Cursor(style.CursorPointer)).Children(func() {
				ui.Text(label).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(fg), style.TextAlign(style.End), style.NoWrap(true))
			})
			b.OnClick(func() {
				u.SortBy = target
				switch target {
				case storage.SortDownload:
					u.RankingMetric = 1
				case storage.SortUpload:
					u.RankingMetric = 2
				case storage.SortTotal:
					u.RankingMetric = 0
				}
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})
		}

		ui.Row().Style(style.Width(style.Fill), style.Padding(4, 10), style.BorderColor(style.Palette.Border), style.Gap(6), style.Align(style.Center), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("#").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Width(22), style.NoShrink(true))
			ui.Text(u.T("explorer.col_name")).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
			if !isCompact {
				sortBtn(u.T("common.download"), storage.SortDownload, 72)
				sortBtn(u.T("common.upload"), storage.SortUpload, 72)
			}
			sortBtn(u.T("common.total"), storage.SortTotal, 76)
			if !isCompact {
				sortBtn(u.T("explorer.col_hits"), storage.SortHits, 50)
			}
			ui.Text(u.T("explorer.col_share")).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Width(44), style.TextAlign(style.End), style.NoShrink(true))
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
				style.Radius(6),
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
					alpha := float32(0.09)
					if selected {
						alpha = 0.16
					}
					painter.Clip(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, 6, func() {
						if metric == 0 && r.Total > 0 {
							dFrac := float32(r.Download) / float32(r.Total)
							dw := fillW * dFrac
							if dw > 0 {
								painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: dw, H: rect.H}, pal.Down.Alpha(alpha), 0)
							}
							if dw < fillW {
								painter.Fill(ui.Rect{X: rect.X + dw, Y: rect.Y, W: fillW - dw, H: rect.H}, pal.Up.Alpha(alpha), 0)
							}
						} else if metric == 2 {
							painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, pal.Up.Alpha(alpha), 0)
						} else {
							painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, pal.Down.Alpha(alpha), 0)
						}
					})
				}
				if selected {
					painter.Fill(ui.Rect{X: rect.X + 2, Y: rect.Y + 6, W: 2.5, H: rect.H - 12}, style.Palette.Accent, 1)
				}
			})

			btn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 10), style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("%d", row.Index()+1) }).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(22), style.NoShrink(true))
					lblAttrs := []style.Attr{style.FontSize(12.5), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("...")}
					if selected {
						lblAttrs = append(lblAttrs, style.FontWeight(600), style.TextColor(style.Palette.Accent))
					} else {
						lblAttrs = append(lblAttrs, style.TextColor(style.Palette.Text))
					}
					ui.Text(r.Label).Style(lblAttrs...)
					if !isCompact {
						ui.Text(format.FormatBytes(r.Download)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(72), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
						ui.Text(format.FormatBytes(r.Upload)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(72), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
					}
					ui.Text(format.FormatBytes(r.Total)).Style(style.FontSize(12), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.Width(76), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
					if !isCompact {
						ui.Text(format.FormatCount(r.Count)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(50), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
					}
					ui.Text(format.FormatShare(share)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.Width(44), style.TextAlign(style.End), style.NoWrap(true), style.NoShrink(true))
				})
			})
			rowLabel := r.Label
			btn.OnClick(func() {
				u.SelectedEntity = rowLabel
				u.EntityHoverIdx.Set(-1)
				u.bumpUI()
				u.TriggerOverviewQuery(true, isCompact)
			})
		}).KeepOffset(true).Style(style.Width(style.Fill), style.Height(listH))
	})
}

func (u *AppUI) renderInspectorSection(pal theme.Palette, snap storage.OverviewAnalyticsSnapshot, parentDim storage.Dimension, showBack bool, isCompact bool) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(16, 20), style.Gap(10)).Children(func() {
		if u.SelectedEntity == "" {
			emptyState(IconCompass, u.T("explorer.substats_title"), u.T("explorer.select_item_hint"))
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
				flatBtn(IconArrowLeft, u.T("explorer.back_to_list"), false, false).OnClick(func() {
					u.SelectedEntity = ""
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}
			inlineTag(u.dimLabel(parentDim), style.Palette.TextMuted, style.Palette.Surface)
			inlineTag(fmt.Sprintf("%d %s", len(snap.Substats), u.T("explorer.items_suffix")), style.Palette.TextMuted, style.Palette.Surface)
			ui.Spacer()
			if selRow != nil && grand > 0 {
				share := float64(selRow.Total) * 100 / float64(grand)
				inlineTag(format.FormatShare(share), style.Palette.Accent, style.Palette.Accent.Alpha(0.12))
			}
			if !showBack {
				iconBtn(IconClose, 24, false, style.Palette.TextMuted, u.T("common.cancel")).OnClick(func() {
					u.SelectedEntity = ""
					u.bumpUI()
					u.TriggerOverviewQuery(true, isCompact)
				})
			}
		})

		ui.Text(u.SelectedEntity).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("..."))

		if selRow != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(format.FormatBytes(selRow.Total)).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text))
					ui.Spacer()
					ui.Text("↓ "+format.FormatBytes(selRow.Download)+" · ↑ "+format.FormatBytes(selRow.Upload)).
						Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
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
			ui.Column().Style(style.Width(style.Fill), style.Gap(4), style.Padding(10), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(6)).Children(func() {
				ui.Text(u.T("explorer.entity_trend")).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
				renderSparklineSeries(pal, xs, downs, ups, tss, daily, 64, true, u.EntityHoverIdx)
			})
		}

		ui.Divider()

		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text(u.T("explorer.substats_title")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Text))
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
				flatSegmented(pal, curIdx, func(idx int) {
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
				pct := float64(sub.Total) * 100 / float64(subTotal)
				proportionalRow(
					i+1,
					sub.Label,
					format.FormatBytes(sub.Total),
					format.FormatShare(pct),
					float32(sub.Total)/float32(maxSub),
					pal.Down,
					false,
				).Key(i)
			}
		})
	})
}
