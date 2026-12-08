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

func (u *AppUI) dimIndex(d storage.Dimension) int {
	switch d {
	case storage.DimProcess:
		return 0
	case storage.DimHost:
		return 1
	case storage.DimOutbound:
		return 2
	case storage.DimRule:
		return 3
	case storage.DimSourceIP:
		return 4
	case storage.DimDNSMode:
		return 5
	default:
		return 0
	}
}

func (u *AppUI) renderOverviewRanking(c *ui.Context, pal theme.Palette, contentW float32, isNarrow, isCompact bool) {
	if u.AnalyticsMode == 1 {
		u.renderFlowMode(c, pal, isCompact)
		return
	}
	u.renderRankingMode(c, pal, contentW, isNarrow, isCompact)
}

func (u *AppUI) renderFlowMode(c *ui.Context, pal theme.Palette, isCompact bool) {
	cfg := u.App.Core.Config()
	showGrouping := u.FlowKindIdx == 2 || u.FlowKindIdx == 3

	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		if ui.Segmented(c, &u.FlowKindIdx,
			u.T("flow.proc_outbound"),
			u.T("flow.rule_outbound"),
			u.T("flow.proc_host"),
			u.T("flow.outbound_host"),
		).Label(u.T("explorer.view_flow")).Changed() {
			u.TriggerOverviewQuery(true, isCompact)
		}
		ui.Spacer(c)
		if showGrouping {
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
		if ui.Segmented(c, &u.AnalyticsMode, u.T("explorer.view_ranking"), u.T("explorer.view_flow")).Changed() {
			u.TriggerOverviewQuery(true, isCompact)
		}
	})

	cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Children(func() {
		renderFlowSankey(c, pal, u, u.AnalyticsSnap.FlowEdges, 440)
	})
}

func (u *AppUI) renderRankingMode(c *ui.Context, pal theme.Palette, contentW float32, isNarrow, isCompact bool) {
	cfg := u.App.Core.Config()
	snap := u.AnalyticsSnap
	curDim := u.analyticsDimension()

	// Row 1: Dimension tabs + Mode switch
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		if ui.Tabs(c, &u.AnalyticsDimIdx,
			u.T("explorer.dim_process"),
			u.T("explorer.dim_host"),
			u.T("explorer.dim_outbound"),
			u.T("explorer.dim_rule"),
			u.T("explorer.dim_source_ip"),
			u.T("explorer.dim_dns_mode"),
		).Changed() {
			u.SelectedEntity = ""
			u.TriggerOverviewQuery(true, isCompact)
		}
		ui.Spacer(c)
		if ui.Segmented(c, &u.AnalyticsMode, u.T("explorer.view_ranking"), u.T("explorer.view_flow")).Changed() {
			u.TriggerOverviewQuery(true, isCompact)
		}
	})

	// Row 2: Search + Metric + Scale + eTLD+1
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		sw := float32(200)
		if isCompact {
			sw = 145
		}
		if ui.TextInput(c, &u.SearchQuery).Width(sw).Placeholder(u.T("explorer.search_placeholder")).Label(u.T("explorer.search_placeholder")).Changed() {
			u.RankingListState.ScrollTo(0, ui.Start)
		}

		if ui.Segmented(c, &u.RankingMetric,
			u.T("overview.metric_both"),
			u.T("overview.metric_download"),
			u.T("overview.metric_upload"),
		).Label(u.T("overview.metric_both")).Changed() {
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
		if ui.Segmented(c, &scaleIdx, u.T("explorer.scale_linear"), u.T("explorer.scale_sqrt")).
			Tooltip(u.T("explorer.scale_tooltip")).Changed() {
			u.ScaleBalanced = scaleIdx == 1
		}

		if curDim == storage.DimHost {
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
	})

	// Client-side search filter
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

	if isCompact || isNarrow {
		if u.SelectedEntity != "" {
			u.renderDrilldownCard(c, pal, snap, curDim, true, isCompact)
		} else {
			u.renderRankingTableCard(c, pal, filtered, isCompact)
		}
		return
	}

	inspW := contentW * 0.38
	if inspW < 330 {
		inspW = 330
	} else if inspW > 460 {
		inspW = 460
	}
	ui.Row(c).FillWidth().Gap(pal.Metrics.SectionGap).AlignItems(ui.Stretch).Children(func() {
		ui.Box(c).Grow(1).Children(func() {
			u.renderRankingTableCard(c, pal, filtered, isCompact)
		})
		ui.Box(c).Width(inspW).Children(func() {
			u.renderDrilldownCard(c, pal, snap, curDim, false, isCompact)
		})
	})
}

func (u *AppUI) renderRankingTableCard(c *ui.Context, pal theme.Palette, rows []storage.AggregatedRow, isCompact bool) {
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

	cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Gap(8).Children(func() {
		// Embedded composition strip + concentration summary
		renderCompositionBar(c, pal, u, rows, u.SelectedEntity, 6)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, u.T("explorer.top3_concentration")+": "+format.FormatShare(top3Share)).FontSize(11).TextColor(pal.UI.TextMuted)
			ui.Spacer(c)
			ui.Text(c, u.T("explorer.active_items")+": "+format.FormatCount(int64(len(rows)))).FontSize(11).TextColor(pal.UI.TextMuted)
		})

		if len(rows) == 0 {
			emptyState(c, pal, IconTrophy, u.T("common.no_data"), u.T("common.empty_hint"))
			return
		}

		// Sortable header
		sortBtn := func(label string, target storage.SortBy, w float32) {
			active := u.SortBy == target
			fg := pal.UI.TextMuted
			if active {
				fg = pal.UI.Accent
				label = "↓ " + label
			}
			b := ui.ButtonBase(c).Width(w).Padding(3, 4).Children(func() {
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

		ui.Row(c).FillWidth().Padding(4, 6).BorderWidth(0, 0, 1, 0).BorderColor(pal.UI.Border).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "#").FontSize(11).FontWeight(600).TextColor(pal.UI.TextMuted).Width(24)
			ui.Text(c, u.T("explorer.col_name")).FontSize(11).FontWeight(600).TextColor(pal.UI.TextMuted).Grow(1)
			if !isCompact {
				sortBtn(u.T("common.download"), storage.SortDownload, 76)
				sortBtn(u.T("common.upload"), storage.SortUpload, 76)
			}
			sortBtn(u.T("common.total"), storage.SortTotal, 80)
			if !isCompact {
				sortBtn(u.T("explorer.col_hits"), storage.SortHits, 54)
			}
			ui.Text(c, u.T("explorer.col_share")).FontSize(11).FontWeight(600).TextColor(pal.UI.TextMuted).Width(48).TextAlign(ui.End)
		})

		rowH := pal.Metrics.RankRowHeight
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
			barPct := float32(ratio * 100)
			if barPct < 0 {
				barPct = 0
			} else if barPct > 100 {
				barPct = 100
			}

			alpha := float32(0.13)
			bg := ui.Transparent
			border := ui.Transparent
			if selected {
				alpha = 0.22
				bg = pal.ListActive
				border = pal.ListActiveBorder
			}

			share := float64(0)
			if grand > 0 {
				share = float64(r.Total) * 100 / float64(grand)
			}

			btn := ui.ButtonBase(c).
				FillWidth().
				Height(rowH).
				MarginBottom(3).
				Background(bg).
				Border(1, border).
				Radius(pal.RadiusBase).
				Clip().
				Children(func() {
					ui.Box(c).Fill().Children(func() {
						// Proportional background fill bar
						if barPct > 0 {
							ui.Row(c).WidthPercent(barPct).FillHeight().Children(func() {
								if u.RankingMetric == 0 && r.Total > 0 {
									dPct := float32(r.Download) * 100 / float32(r.Total)
									if dPct > 0 {
										ui.Box(c).WidthPercent(dPct).FillHeight().Background(pal.Chart[0].Alpha(alpha))
									}
									if dPct < 100 {
										ui.Box(c).Grow(1).FillHeight().Background(pal.Chart[1].Alpha(alpha))
									}
								} else if u.RankingMetric == 2 {
									ui.Box(c).Fill().Background(pal.Chart[1].Alpha(alpha))
								} else {
									ui.Box(c).Fill().Background(pal.Chart[0].Alpha(alpha))
								}
							})
						}

						ui.Row(c).Fill().Padding(0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
							rankCol := pal.UI.TextMuted
							if i < 3 {
								rankCol = pal.Warning
							}
							ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(11).Bold().TextColor(rankCol).Width(24)
							ui.Text(c, r.Label).FontSize(12).TextColor(pal.UI.Text).Grow(1).NoWrap().Ellipsis("...")
							if !isCompact {
								ui.Text(c, format.FormatBytes(r.Download)).FontSize(11).TextColor(pal.UI.TextMuted).Width(76).TextAlign(ui.End).NoWrap()
								ui.Text(c, format.FormatBytes(r.Upload)).FontSize(11).TextColor(pal.UI.TextMuted).Width(76).TextAlign(ui.End).NoWrap()
							}
							ui.Text(c, format.FormatBytes(r.Total)).FontSize(12).FontWeight(600).TextColor(pal.UI.Text).Width(80).TextAlign(ui.End).NoWrap()
							if !isCompact {
								ui.Text(c, format.FormatCount(r.Count)).FontSize(11).TextColor(pal.UI.TextMuted).Width(54).TextAlign(ui.End).NoWrap()
							}
							ui.Text(c, format.FormatShare(share)).FontSize(11).TextColor(pal.UI.TextMuted).Width(48).TextAlign(ui.End).NoWrap()
							ui.Icon(c, IconChevronRight).Size(12, 12).TextColor(pal.UI.TextMuted)
						})
					})
				})
			if btn.Clicked() {
				u.SelectedEntity = r.Label
				u.EntityHoverIdx = -1
				u.TriggerOverviewQuery(true, isCompact)
			}
		}).FillWidth().Height(420)
	})
}

func (u *AppUI) renderDrilldownCard(c *ui.Context, pal theme.Palette, snap storage.OverviewAnalyticsSnapshot, parentDim storage.Dimension, showBack bool, isCompact bool) {
	cardBox(c, pal, pal.Metrics.CardPad).FillWidth().Gap(10).Children(func() {
		if u.SelectedEntity == "" {
			emptyState(c, pal, IconCompass, u.T("explorer.substats_title"), u.T("explorer.select_item_hint"))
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

		// Header
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if showBack {
				backBtn := ghostIconButton(c, pal, IconArrowLeft, u.T("explorer.back_to_list"), false)
				if backBtn.Clicked() {
					u.SelectedEntity = ""
					u.TriggerOverviewQuery(true, isCompact)
					return
				}
			}
			statusTag(c, u.dimLabel(parentDim), pal.UI.TextMuted, pal.UI.Surface)
			statusTag(c, fmt.Sprintf("%d %s", len(snap.Substats), u.T("explorer.items_suffix")), pal.UI.TextMuted, pal.UI.Surface)
			ui.Spacer(c)
			if selRow != nil && grand > 0 {
				share := float64(selRow.Total) * 100 / float64(grand)
				statusTag(c, format.FormatShare(share), pal.UI.Accent, pal.UI.Accent.Alpha(0.14))
			}
			if !showBack {
				if iconToggleButton(c, pal, IconClose, false, pal.UI.TextMuted, u.T("common.cancel")).Clicked() {
					u.SelectedEntity = ""
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		})

		ui.Text(c, u.SelectedEntity).FontSize(14).Bold().TextColor(pal.UI.Text).NoWrap().Ellipsis("...")

		if selRow != nil {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, format.FormatBytes(selRow.Total)).FontSize(13).Bold().TextColor(pal.UI.Text)
					ui.Spacer(c)
					ui.Text(c, "↓ "+format.FormatBytes(selRow.Download)+" · ↑ "+format.FormatBytes(selRow.Upload)).FontSize(11).TextColor(pal.UI.TextMuted)
				})
				ratioBar(c, pal, selRow.Download, selRow.Upload, 4)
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
			ui.Column(c).FillWidth().Gap(4).Padding(8).Background(pal.UI.Surface).Radius(pal.RadiusBase).Children(func() {
				ui.Text(c, u.T("explorer.entity_trend")).FontSize(11).FontWeight(600).TextColor(pal.UI.TextMuted)
				renderSparkline(c, pal, u, xs, downs, ups, tss, daily, 72, true, &u.EntityHoverIdx)
			})
		}

		ui.Divider(c)

		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, u.T("explorer.substats_title")).FontSize(12).Bold().TextColor(pal.UI.Text)
			ui.Spacer(c)
			for _, d := range snap.AvailableDrillDims {
				lbl := u.dimLabel(d)
				if parentDim == storage.DimHost && d == storage.DimHost {
					lbl = u.T("explorer.subdomains")
				}
				chip := filterChip(c, pal, lbl, snap.ActiveDrillDim == d)
				if chip.Clicked() {
					u.DrillDim = d
					u.TriggerOverviewQuery(true, isCompact)
				}
			}
		})

		renderCompositionBar(c, pal, u, snap.Substats, "", 5)

		if len(snap.Substats) == 0 {
			emptyState(c, pal, IconLayers, u.T("common.no_data"), "")
			return
		}

		var subTotal int64
		for _, s := range snap.Substats {
			subTotal += s.Total
		}
		if subTotal <= 0 {
			subTotal = 1
		}

		ui.Scroll(c).FillWidth().MaxHeight(240).TrackScroll(&u.DrillScroll).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for i, r := range snap.Substats {
					share := format.FormatShare(float64(r.Total) * 100 / float64(subTotal))
					canPivot := snap.ActiveDrillDim != parentDim
					lbl := r.Label
					btn := ui.ButtonBase(c).FillWidth().Padding(5, 8).Radius(pal.RadiusBase).Background(pal.UI.Surface).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, lbl).FontSize(12).TextColor(pal.UI.Text).Grow(1).NoWrap().Ellipsis("...")
							ui.Text(c, format.FormatBytes(r.Total)).FontSize(11).FontWeight(600).TextColor(pal.UI.Text).NoWrap()
							ui.Text(c, share).FontSize(11).TextColor(pal.UI.TextMuted).Width(42).TextAlign(ui.End).NoWrap()
							if canPivot {
								ui.Icon(c, IconArrowRight).Size(12, 12).TextColor(pal.UI.Accent)
							}
						})
					}).Key(i)
					if btn.Clicked() && canPivot {
						u.AnalyticsDimIdx = u.dimIndex(snap.ActiveDrillDim)
						u.SelectedEntity = lbl
						u.EntityHoverIdx = -1
						u.TriggerOverviewQuery(true, isCompact)
					}
				}
			})
		})
	})
}
