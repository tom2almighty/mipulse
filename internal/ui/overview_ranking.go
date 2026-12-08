package ui

import (
	"fmt"
	"math"
	"strings"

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

func (u *AppUI) renderFlowPage(c *ui.Context, pal theme.Palette, winW, winH float32, isCompact bool) {
	t := c.Theme()
	cfg := u.App.Core.Config()
	ov := u.AnalyticsSnap.Overview
	showGrouping := u.FlowKindIdx == 2 || u.FlowKindIdx == 3
	sankeyH := winH - 150
	if sankeyH < 360 {
		sankeyH = 360
	} else if sankeyH > 620 {
		sankeyH = 620
	}

	ui.Column(c).Fill().Children(func() {
		// Top flat toolbar strip
		ui.Row(c).
			FillWidth().
			Padding(10, 20).
			BorderWidth(0, 0, 1, 0).
			BorderColor(t.Border).
			Gap(10).
			AlignItems(ui.Center).
			Wrap().
			Shrink(0).
			Children(func() {
				if flatSegmented(c, pal, &u.FlowKindIdx,
					u.T("flow.proc_outbound"),
					u.T("flow.rule_outbound"),
					u.T("flow.proc_host"),
					u.T("flow.outbound_host"),
				) {
					u.TriggerOverviewQuery(true, isCompact)
				}
				ui.Spacer(c)
				if showGrouping {
					grp := cfg.Monitor.DomainGroupingEnabled
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						if ui.Switch(c, &grp).Label(u.T("overview.toggle_domain_grouping_short")).Changed() {
							next := cfg
							next.Monitor.DomainGroupingEnabled = grp
							_ = u.App.Core.SaveConfig(next)
							u.TriggerOverviewQuery(true, isCompact)
						}
						ui.Text(c, u.T("overview.toggle_domain_grouping_short")).FontSize(12).TextColor(t.TextMuted).NoWrap()
					})
				}
				ui.Text(c, u.T("common.total")+" "+format.FormatBytes(ov.TotalBytes)).
					FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
			})

		ui.Scroll(c).Grow(1).FillWidth().TrackScroll(&u.MainScroll).Padding(20, 24).Children(func() {
			renderFlowSankey(c, pal, u, u.AnalyticsSnap.FlowEdges, sankeyH)
		})
	})
}

func (u *AppUI) renderExplorerPage(c *ui.Context, pal theme.Palette, winW, winH float32, isCompact bool) {
	t := c.Theme()
	cfg := u.App.Core.Config()
	snap := u.AnalyticsSnap
	curDim := u.analyticsDimension()

	wsW := u.workspaceWidth(winW, isCompact)
	isNarrow := isCompact || wsW < 740

	listH := winH - 220
	if listH < 320 {
		listH = 320
	}

	ui.Column(c).Fill().Children(func() {
		// Sub-header bar: Dimensions + Search + Metric + Scale
		ui.Column(c).
			FillWidth().
			Padding(4, 20, 8, 20).
			BorderWidth(0, 0, 1, 0).
			BorderColor(t.Border).
			Gap(8).
			Shrink(0).
			Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						if flatTabs(c, &u.AnalyticsDimIdx,
							u.T("explorer.dim_process"),
							u.T("explorer.dim_host"),
							u.T("explorer.dim_outbound"),
							u.T("explorer.dim_rule"),
							u.T("explorer.dim_source_ip"),
							u.T("explorer.dim_dns_mode"),
						) {
							u.SelectedEntity = ""
							u.TriggerOverviewQuery(true, isCompact)
						}
					})
					if curDim == storage.DimHost {
						grp := cfg.Monitor.DomainGroupingEnabled
						ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
							if ui.Switch(c, &grp).Label(u.T("overview.toggle_domain_grouping_short")).Changed() {
								next := cfg
								next.Monitor.DomainGroupingEnabled = grp
								_ = u.App.Core.SaveConfig(next)
								u.TriggerOverviewQuery(true, isCompact)
							}
							ui.Text(c, u.T("overview.toggle_domain_grouping_short")).FontSize(11.5).TextColor(t.TextMuted).NoWrap()
						})
					}
				})

				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					sw := float32(210)
					if isCompact {
						sw = 150
					}
					if ui.TextInput(c, &u.SearchQuery).Width(sw).Placeholder(u.T("explorer.search_placeholder")).Label(u.T("explorer.search_placeholder")).Changed() {
						u.RankingListState.ScrollTo(0, ui.Start)
					}

					if flatSegmented(c, pal, &u.RankingMetric,
						u.T("overview.metric_both"),
						u.T("overview.metric_download"),
						u.T("overview.metric_upload"),
					) {
						switch u.RankingMetric {
						case 1:
							u.SortBy = storage.SortDownload
						case 2:
							u.SortBy = storage.SortUpload
						default:
							u.SortBy = storage.SortTotal
						}
						u.TriggerOverviewQuery(true, isCompact)
					}

					ui.Spacer(c)

					scaleIdx := 0
					if u.ScaleBalanced {
						scaleIdx = 1
					}
					ui.Box(c).Tooltip(u.T("explorer.scale_tooltip")).Children(func() {
						if flatSegmented(c, pal, &scaleIdx, u.T("explorer.scale_linear"), u.T("explorer.scale_sqrt")) {
							u.ScaleBalanced = scaleIdx == 1
						}
					})
				})
			})

		q := strings.ToLower(strings.TrimSpace(u.SearchQuery))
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
			ui.Scroll(c).Grow(1).FillWidth().TrackScroll(&u.MainScroll).Children(func() {
				if u.SelectedEntity != "" {
					u.renderInspectorSection(c, pal, snap, curDim, true, isCompact, listH)
				} else {
					u.renderRankingSection(c, pal, filtered, isCompact, listH)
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

		ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				u.renderRankingSection(c, pal, filtered, isCompact, listH)
			})
			ui.Divider(c)
			ui.Scroll(c).Width(inspectorW).Shrink(0).TrackScroll(&u.DrillScroll).Children(func() {
				u.renderInspectorSection(c, pal, snap, curDim, false, isCompact, listH)
			})
		})
	})
}

func (u *AppUI) renderRankingSection(c *ui.Context, pal theme.Palette, rows []storage.AggregatedRow, isCompact bool, listH float32) {
	t := c.Theme()
	var grand, top3 int64
	var maxVal int64 = 1
	for i, r := range rows {
		grand += r.Total
		if i < 3 {
			top3 += r.Total
		}
		v := r.Total
		if u.RankingMetric == 1 {
			v = r.Download
		} else if u.RankingMetric == 2 {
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

	ui.Column(c).FillWidth().Padding(14, 20).Gap(8).Children(func() {
		renderCompositionBar(c, pal, u, rows, u.SelectedEntity, 4)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("explorer.top3_concentration")+": "+format.FormatShare(top3Share)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, u.T("explorer.active_items")+": "+format.FormatCount(int64(len(rows)))).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
		})

		if len(rows) == 0 {
			emptyState(c, IconTrophy, u.T("common.no_data"), u.T("common.empty_hint"))
			return
		}

		sortBtn := func(label string, target storage.SortBy, w float32) {
			active := u.SortBy == target
			fg := t.TextMuted
			if active {
				fg = t.Accent
				label = "↓ " + label
			}
			b := ui.ButtonBase(c).Width(w).Height(22).Padding(0, 4).Shrink(0).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(fg).TextAlign(ui.End).NoWrap()
			})
			if b.Clicked() {
				u.SortBy = target
				switch target {
				case storage.SortDownload:
					u.RankingMetric = 1
				case storage.SortUpload:
					u.RankingMetric = 2
				case storage.SortTotal:
					u.RankingMetric = 0
				}
				u.TriggerOverviewQuery(true, isCompact)
			}
		}

		ui.Row(c).FillWidth().Padding(4, 10).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "#").FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(22).Shrink(0)
			ui.Text(c, u.T("explorer.col_name")).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Grow(1).MinWidth(0)
			if !isCompact {
				sortBtn(u.T("common.download"), storage.SortDownload, 72)
				sortBtn(u.T("common.upload"), storage.SortUpload, 72)
			}
			sortBtn(u.T("common.total"), storage.SortTotal, 76)
			if !isCompact {
				sortBtn(u.T("explorer.col_hits"), storage.SortHits, 50)
			}
			ui.Text(c, u.T("explorer.col_share")).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Width(44).TextAlign(ui.End).Shrink(0)
		})

		u.RankingListState.KeepOffset = true
		u.RankingListState.Key = func(i int) any {
			if i >= 0 && i < len(rows) {
				return rows[i].Label
			}
			return i
		}

		ui.List(c, &u.RankingListState, len(rows), func(i int) {
			r := rows[i]
			selected := r.Label == u.SelectedEntity
			val := r.Total
			if u.RankingMetric == 1 {
				val = r.Download
			} else if u.RankingMetric == 2 {
				val = r.Upload
			}
			ratio := float64(val) / float64(maxVal)
			if u.ScaleBalanced {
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

			btn := ui.ButtonBase(c).
				FillWidth().
				Height(32).
				MarginBottom(2).
				Radius(6).
				Cursor(ui.CursorPointer)

			btn.Draw(func(painter *ui.Painter, rect ui.Rect) {
				if selected {
					painter.Fill(rect, t.Accent.Alpha(0.12), 6)
				} else if btn.Pressed() {
					painter.Fill(rect, t.SurfacePressed, 6)
				} else if btn.Hovered() {
					painter.Fill(rect, t.SurfaceHover, 6)
				}

				fillW := rect.W * float32(ratio)
				if fillW > 2 {
					alpha := float32(0.09)
					if selected {
						alpha = 0.16
					}
					painter.Clip(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, 6, func() {
						if u.RankingMetric == 0 && r.Total > 0 {
							dFrac := float32(r.Download) / float32(r.Total)
							dw := fillW * dFrac
							if dw > 0 {
								painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: dw, H: rect.H}, pal.Down.Alpha(alpha), 0)
							}
							if dw < fillW {
								painter.Fill(ui.Rect{X: rect.X + dw, Y: rect.Y, W: fillW - dw, H: rect.H}, pal.Up.Alpha(alpha), 0)
							}
						} else if u.RankingMetric == 2 {
							painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, pal.Up.Alpha(alpha), 0)
						} else {
							painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, pal.Down.Alpha(alpha), 0)
						}
					})
				}

				if selected {
					painter.Fill(ui.Rect{X: rect.X + 2, Y: rect.Y + 6, W: 2.5, H: rect.H - 12}, t.Accent, 1)
				}
			})

			btn.Children(func() {
				ui.Row(c).Fill().Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(22).Shrink(0)
					lbl := ui.Text(c, r.Label).FontSize(12.5).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
					if selected {
						lbl.FontWeight(600).TextColor(t.Accent)
					} else {
						lbl.TextColor(t.Text)
					}
					if !isCompact {
						ui.Text(c, format.FormatBytes(r.Download)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(72).TextAlign(ui.End).NoWrap().Shrink(0)
						ui.Text(c, format.FormatBytes(r.Upload)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(72).TextAlign(ui.End).NoWrap().Shrink(0)
					}
					ui.Text(c, format.FormatBytes(r.Total)).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(t.Text).Width(76).TextAlign(ui.End).NoWrap().Shrink(0)
					if !isCompact {
						ui.Text(c, format.FormatCount(r.Count)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(50).TextAlign(ui.End).NoWrap().Shrink(0)
					}
					ui.Text(c, format.FormatShare(share)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(44).TextAlign(ui.End).NoWrap().Shrink(0)
				})
			})
			if btn.Clicked() {
				u.SelectedEntity = r.Label
				u.EntityHoverIdx = -1
				u.TriggerOverviewQuery(true, isCompact)
			}
		}).FillWidth().Height(listH)
	})
}

func (u *AppUI) renderInspectorSection(c *ui.Context, pal theme.Palette, snap storage.OverviewAnalyticsSnapshot, parentDim storage.Dimension, showBack bool, isCompact bool, panelH float32) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(16, 20).Gap(10).Children(func() {
		if u.SelectedEntity == "" {
			emptyState(c, IconCompass, u.T("explorer.substats_title"), u.T("explorer.select_item_hint"))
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

		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if showBack {
				if flatBtn(c, IconArrowLeft, u.T("explorer.back_to_list"), false, false).Clicked() {
					u.SelectedEntity = ""
					u.TriggerOverviewQuery(true, isCompact)
					return
				}
			}
			inlineTag(c, u.dimLabel(parentDim), t.TextMuted, t.Surface)
			inlineTag(c, fmt.Sprintf("%d %s", len(snap.Substats), u.T("explorer.items_suffix")), t.TextMuted, t.Surface)
			ui.Spacer(c)
			if selRow != nil && grand > 0 {
				share := float64(selRow.Total) * 100 / float64(grand)
				inlineTag(c, format.FormatShare(share), t.Accent, t.Accent.Alpha(0.12))
			}
			if !showBack {
				if iconBtn(c, IconClose, 24, false, t.TextMuted, u.T("common.cancel")).Clicked() {
					u.SelectedEntity = ""
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		})

		ui.Text(c, u.SelectedEntity).FontSize(14).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("...")

		if selRow != nil {
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, format.FormatBytes(selRow.Total)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(t.Text)
					ui.Spacer(c)
					ui.Text(c, "↓ "+format.FormatBytes(selRow.Download)+" · ↑ "+format.FormatBytes(selRow.Upload)).
						FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
				})
				ratioBar(c, pal, selRow.Download, selRow.Upload, 3.5)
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
			ui.Column(c).FillWidth().Gap(4).Padding(10).Background(t.Surface).Border(1, t.Border).Radius(6).Children(func() {
				ui.Text(c, u.T("explorer.entity_trend")).FontSize(11).FontWeight(600).TextColor(t.TextMuted)
				renderSparklineSeries(c, pal, u, xs, downs, ups, tss, daily, 64, true, &u.EntityHoverIdx)
			})
		}

		ui.Divider(c)

		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, u.T("explorer.substats_title")).FontSize(12).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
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
				if flatSegmented(c, pal, &curIdx, dimLabels...) && curIdx >= 0 && curIdx < len(snap.AvailableDrillDims) {
					u.DrillDim = snap.AvailableDrillDims[curIdx]
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		})

		renderCompositionBar(c, pal, u, snap.Substats, "", 4)

		if len(snap.Substats) == 0 {
			emptyState(c, IconLayers, u.T("common.no_data"), "")
			return
		}

		var maxSub int64 = 1
		var subTotal int64
		for _, s := range snap.Substats {
			subTotal += s.Total
			if s.Total > maxSub {
				maxSub = s.Total
			}
		}
		if subTotal <= 0 {
			subTotal = 1
		}

		ui.Column(c).FillWidth().Gap(3).Children(func() {
			for i, sub := range snap.Substats {
				pct := float64(sub.Total) * 100 / float64(subTotal)
				proportionalRow(
					c,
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
