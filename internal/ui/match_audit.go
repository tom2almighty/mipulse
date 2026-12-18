package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

const matchPageSize = 25

func (u *AppUI) matchDimension() storage.MatchDimension {
	switch u.MatchDimSig.Peek() {
	case 1:
		return storage.MatchDimDomain
	case 2:
		return storage.MatchDimProcess
	case 3:
		return storage.MatchDimIP
	default:
		return storage.MatchDimAll
	}
}

func (u *AppUI) matchStatusFilter() string {
	switch u.MatchStatusSig.Peek() {
	case 1:
		return storage.MatchStatusResolved
	case 2:
		return storage.MatchStatusIgnored
	case 3:
		return "all"
	default:
		return storage.MatchStatusPending
	}
}

func (u *AppUI) matchSortBy() storage.MatchSortBy {
	switch u.MatchSortSig.Peek() {
	case 1:
		return storage.MatchSortTraffic
	case 2:
		return storage.MatchSortRecent
	default:
		return storage.MatchSortHits
	}
}

func (u *AppUI) buildMatchAuditQuery(buf []storage.TrafficBucketEntry) storage.MatchAuditQuery {
	return storage.MatchAuditQuery{
		BackendID:     u.SelectedBackendID,
		Dimension:     u.matchDimension(),
		ProcessFilter: u.MatchProcessFilter,
		Status:        u.matchStatusFilter(),
		Search:        u.MatchSearchQuery.Peek(),
		SortBy:        u.matchSortBy(),
		GroupDomain:   u.MatchGroupDomain.Peek(),
		TrafficBuffer: buf,
	}
}

func (u *AppUI) RefreshMatchAuditAsync() {
	q := u.buildMatchAuditQuery(u.App.Collector.BufferSnapshot())
	go func() {
		snap, err := u.App.Store.QueryMatchAudit(q)
		if err != nil {
			return
		}
		if w := u.Window(); w != nil && !w.IsDestroyed() {
			w.Update(func() {
				u.MatchAuditSnap = snap
				u.bumpData()
			})
		}
	}()
}

func (u *AppUI) setMatchItemsStatus(items []storage.MatchRecord, status string) {
	if len(items) == 0 {
		return
	}
	groupDomain := u.MatchGroupDomain.Peek()
	var bid *int64
	if u.SelectedBackendID != nil {
		cp := *u.SelectedBackendID
		bid = &cp
	}
	go func() {
		if err := u.App.Store.BatchSetMatchStatus(bid, items, groupDomain, status); err != nil {
			u.App.NotifyErr(err.Error())
			u.Invalidate()
			return
		}
		if w := u.Window(); w != nil && !w.IsDestroyed() {
			w.Update(func() {
				for _, it := range items {
					delete(u.MatchSelected, it.Key)
				}
				u.RefreshMatchAuditAsync()
				u.bumpUI()
			})
		}
	}()
}

func (u *AppUI) matchPageBounds(totalRows int) (page, totalPages, start, end int) {
	if totalRows <= 0 {
		return 0, 1, 0, 0
	}
	totalPages = (totalRows + matchPageSize - 1) / matchPageSize
	page = min(max(u.MatchPage, 0), totalPages-1)
	start = page * matchPageSize
	end = min(start+matchPageSize, totalRows)
	return page, totalPages, start, end
}

func (u *AppUI) renderMatchAuditTab(palMemo *ui.Memo[theme.Palette], isCompactMemo *ui.Memo[bool]) {
	getExportTargets := func() []storage.MatchRecord {
		rows := u.MatchAuditSnap.Rows
		if len(u.MatchSelected) == 0 {
			return rows
		}
		out := make([]storage.MatchRecord, 0, len(u.MatchSelected))
		for _, r := range rows {
			if u.MatchSelected[r.Key] {
				out = append(out, r)
			}
		}
		if len(out) == 0 {
			return rows
		}
		return out
	}

	copyExport := func(fmtKind storage.MatchExportFormat) {
		targets := getExportTargets()
		proxy := strings.TrimSpace(u.MatchExportProxy.Peek())
		if proxy == "" {
			proxy = "PROXY"
		}
		text, n := storage.FormatMatchRules(targets, fmtKind, proxy, u.MatchGroupDomain.Peek())
		if n == 0 {
			u.App.NotifyErr(u.T("match.export_empty"))
			u.Invalidate()
			return
		}
		ui.Current().WriteClipboard(text)
		u.App.NotifyOK(u.T("match.copied_rules", "count", fmt.Sprint(n)))
		u.bumpFast()
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. Dimension tabs (All / Domain / Process / IP) + Domain Grouping + Process Filter
		ui.Column().
			Style(
				s.Width(s.Fill),
				s.Padding(2, 20, 8, 20),
				s.Background(func() s.Color { return palMemo.Get().CardBg }),
				s.BorderColor(s.Palette.Border),
				s.BorderWidth(0, 0, 1, 0),
				s.Gap(7),
				s.NoShrink(true),
			).
			Children(func() {
				// Row 1a: Dimension tabs + Domain Grouping switch
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.DynamicOn(u.Locale, func(_ string) {
							u.shTabs(u.MatchDimSig, true, func(idx int) {
								u.MatchPage = 0
								clear(u.MatchSelected)
								if idx == 2 {
									u.MatchProcessFilter = ""
								}
								u.RefreshMatchAuditAsync()
								u.bumpUI()
							},
								TabItem{Label: u.T("match.dim_all")},
								TabItem{Label: u.T("match.dim_domain")},
								TabItem{Label: u.T("match.dim_process")},
								TabItem{Label: u.T("match.dim_ip")},
							)
						})
					})

					ui.Show(func() bool {
						d := u.MatchDimSig.Get()
						return d == 0 || d == 1
					}, func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							ui.Switch(u.MatchGroupDomain, "").
								Label(func() string { u.UIRev.Get(); return u.T("overview.toggle_domain_grouping_short") }).
								OnChange(func() {
									u.MatchPage = 0
									clear(u.MatchSelected)
									u.RefreshMatchAuditAsync()
									u.bumpUI()
								})
							ui.Text(func() string { u.UIRev.Get(); return u.T("overview.toggle_domain_grouping_short") }).
								Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						})
					})
				})

				// Row 1b: Status filter + Process dropdown + Search + Sort
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Dynamic(func() {
						u.DataRev.Get()
						u.UIRev.Get()
						snap := u.MatchAuditSnap
						u.shSegmentedItems(u.MatchStatusSig, func(_ int) {
							u.MatchPage = 0
							clear(u.MatchSelected)
							u.RefreshMatchAuditAsync()
							u.bumpUI()
						},
							TabItem{Label: u.T("match.status_pending"), Badge: format.FormatCount(int64(snap.PendingCount))},
							TabItem{Label: u.T("match.status_resolved"), Badge: format.FormatCount(int64(snap.ResolvedCount))},
							TabItem{Label: u.T("match.status_ignored"), Badge: format.FormatCount(int64(snap.IgnoredCount))},
							TabItem{Label: u.T("rules.filter_all"), Badge: format.FormatCount(int64(snap.TotalCount))},
						)
					})

					// Process filter dropdown (shown in All / Domain / IP views)
					ui.Show(func() bool {
						u.DataRev.Get()
						return u.MatchDimSig.Get() != 2 && len(u.MatchAuditSnap.Processes) > 0
					}, func() {
						procOpts := func() []string {
							u.DataRev.Get()
							u.UIRev.Get()
							allLbl := u.T("match.process_all")
							opts := make([]string, 0, len(u.MatchAuditSnap.Processes)+1)
							opts = append(opts, allLbl)
							opts = append(opts, u.MatchAuditSnap.Processes...)
							return opts
						}
						curProcSig := ui.NewSignal(u.T("match.process_all"))
						ui.Watch(func() uint64 { return u.UIRev.Get() + u.DataRev.Get() }, func(_, _ uint64) {
							if u.MatchProcessFilter == "" {
								curProcSig.Set(u.T("match.process_all"))
							} else {
								curProcSig.Set(u.MatchProcessFilter)
							}
						})
						ui.Select(curProcSig, procOpts).
							Style(s.Width(138)).
							Label(func() string { u.UIRev.Get(); return u.T("match.col_process") }).
							OnChange(func() {
								chosen := curProcSig.Peek()
								if chosen == u.T("match.process_all") {
									u.MatchProcessFilter = ""
								} else {
									u.MatchProcessFilter = chosen
								}
								u.MatchPage = 0
								clear(u.MatchSelected)
								u.RefreshMatchAuditAsync()
								u.bumpUI()
							})
					})

					u.MatchSearchEl = ui.TextInput(u.MatchSearchQuery).
						Placeholder(func() string { u.UIRev.Get(); return u.T("match.search_placeholder") }).
						Style(s.Width(func() s.Length {
							if isCompactMemo.Get() {
								return s.Px(140)
							}
							return s.Px(190)
						})).
						Label(func() string { u.UIRev.Get(); return u.T("match.search_placeholder") })

					ui.Watch(func() string { return u.MatchSearchQuery.Get() }, func(_, _ string) {
						u.MatchPage = 0
						u.RefreshMatchAuditAsync()
					})

					ui.DynamicOn(u.Locale, func(_ string) {
						u.shSegmented(u.MatchSortSig, func(_ int) {
							u.MatchPage = 0
							u.RefreshMatchAuditAsync()
						}, u.T("match.sort_hits"), u.T("match.sort_traffic"), u.T("match.sort_recent"))
					})
				})
			})

		// 2. Batch Triage & Rule Export Bar
		ui.Row().
			Style(
				s.Width(s.Fill),
				s.Padding(7, 20),
				s.Background(func() s.Color { return palMemo.Get().InspectorBg }),
				s.BorderColor(s.Palette.Border),
				s.BorderWidth(0, 0, 1, 0),
				s.Gap(8),
				s.Align(s.Center),
				s.Wrap(true),
				s.NoShrink(true),
			).
			Children(func() {
				// Selection summary & batch triage buttons
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					rows := u.MatchAuditSnap.Rows
					_, _, pStart, pEnd := u.matchPageBounds(len(rows))
					pageRows := rows[pStart:pEnd]

					selected := make([]storage.MatchRecord, 0, len(u.MatchSelected))
					for _, r := range rows {
						if u.MatchSelected[r.Key] {
							selected = append(selected, r)
						}
					}
					selCount := len(selected)
					pageChecked := 0
					for _, r := range pageRows {
						if u.MatchSelected[r.Key] {
							pageChecked++
						}
					}
					allPageChecked := len(pageRows) > 0 && pageChecked == len(pageRows)

					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						selLbl := u.T("match.select_page")
						if allPageChecked || selCount > 0 {
							selLbl = u.T("match.clear_selection")
						}
						u.shBtn(BtnSecondary, nil, selLbl).Disabled(len(rows) == 0).OnClick(func() {
							if allPageChecked || selCount > 0 {
								clear(u.MatchSelected)
							} else {
								for _, r := range pageRows {
									u.MatchSelected[r.Key] = true
								}
							}
							u.bumpUI()
						})

						if selCount > 0 {
							ui.Text(u.T("match.selected_count", "count", fmt.Sprint(selCount))).
								Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Accent), s.NoWrap(true))
							if u.matchStatusFilter() != storage.MatchStatusResolved {
								u.shBtn(BtnSecondary, IconCheck, u.T("match.mark_resolved")).OnClick(func() {
									u.setMatchItemsStatus(selected, storage.MatchStatusResolved)
								})
							}
							if u.matchStatusFilter() != storage.MatchStatusIgnored {
								u.shBtn(BtnSecondary, IconClose, u.T("match.mark_ignored")).OnClick(func() {
									u.setMatchItemsStatus(selected, storage.MatchStatusIgnored)
								})
							}
							if u.matchStatusFilter() != storage.MatchStatusPending {
								u.shBtn(BtnSecondary, IconRotateCw, u.T("match.mark_pending")).OnClick(func() {
									u.setMatchItemsStatus(selected, storage.MatchStatusPending)
								})
							}
						} else {
							ui.Text(u.T("match.total_visible", "count", fmt.Sprint(len(rows)))).
								Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						}
					})
				})

				ui.Spacer()

				// Target proxy group input + one-click rule export buttons
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(func() string { u.UIRev.Get(); return u.T("match.export_proxy") }).
						Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					ui.TextInput(u.MatchExportProxy).
						Placeholder("PROXY").
						Style(s.Width(96), s.Font(theme.MonoFont), s.FontSize(theme.TextXS)).
						Label(func() string { u.UIRev.Get(); return u.T("match.export_proxy") })

					ui.Dynamic(func() {
						u.DataRev.Get()
						u.UIRev.Get()
						disabled := len(u.MatchAuditSnap.Rows) == 0
						isProcDim := u.MatchDimSig.Get() == 2
						isIPDim := u.MatchDimSig.Get() == 3
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							u.shBtn(BtnActive, IconFileCode, u.T("match.copy_yaml")).Disabled(disabled).OnClick(func() {
								copyExport(storage.MatchExportYAML)
							})
							u.shBtn(BtnSecondary, nil, u.T("match.copy_classical")).Disabled(disabled).OnClick(func() {
								copyExport(storage.MatchExportClassical)
							})
							if !isProcDim && !isIPDim {
								u.shBtn(BtnSecondary, nil, u.T("match.copy_domain_set")).Disabled(disabled).OnClick(func() {
									copyExport(storage.MatchExportDomainSet)
								})
							}
						})
					})
				})
			})

		// 3. Paginated Persistent MATCH Audit Table
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					pal := palMemo.Get()
					compact := isCompactMemo.Get()
					allRows := u.MatchAuditSnap.Rows
					grouped := u.MatchGroupDomain.Peek()
					isProcDim := u.MatchDimSig.Get() == 2

					if len(allRows) == 0 {
						emptyTitle := u.T("match.empty_pending")
						if u.matchStatusFilter() != storage.MatchStatusPending {
							emptyTitle = u.T("match.empty_filtered")
						}
						emptyState(IconListChecks, emptyTitle, u.T("match.empty_hint"))
						return
					}

					_, _, start, end := u.matchPageBounds(len(allRows))
					rows := allRows[start:end]

					ui.Column().Style(s.Width(s.Fill), s.Padding(8, 20, 12, 20), s.Gap(2)).Children(func() {
						// Column header
						hostColLabel := u.T("match.col_host")
						if isProcDim {
							hostColLabel = u.T("match.col_process")
						}
						ui.Row().
							Style(s.Width(s.Fill), s.Padding(5, 10), s.Align(s.Center), s.Gap(10), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).
							Children(func() {
								ui.Box().Style(s.Width(18), s.NoShrink(true))
								ui.Text(hostColLabel).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
								if !compact && !isProcDim {
									ui.Text(u.T("match.col_process")).Style(s.Width(120), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
								}
								if !compact {
									ui.Text(u.T("match.col_outbound")).Style(s.Width(130), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
								}
								ui.Text(u.T("match.col_hits_traffic")).Style(s.Width(104), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoShrink(true))
								if !compact {
									ui.Text(u.T("match.col_seen")).Style(s.Width(104), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoShrink(true))
								}
								ui.Text(u.T("match.col_actions")).Style(s.Width(64), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoShrink(true))
							})

						for i, rec := range rows {
							r := rec
							checked := u.MatchSelected[r.Key]

							rowBg := s.Transparent
							if checked {
								rowBg = s.Palette.Accent.Alpha(0.08)
							}

							rowEl := ui.Row().
								Key(r.Key+fmt.Sprintf("_%d_%d", start, i)).
								Style(
									s.Width(s.Fill),
									s.Padding(7, 10),
									s.Radius(pal.Radius),
									s.Align(s.Center),
									s.Gap(10),
									s.Background(rowBg),
									s.Hover(s.Background(s.Palette.SurfaceHover)),
								)

							rowEl.Children(func() {
								// Checkbox button
								cbBg := pal.CardBg
								cbBorder := s.Palette.BorderStrong
								if checked {
									cbBg = s.Palette.Accent
									cbBorder = s.Palette.Accent
								}
								cb := ui.ButtonBase().Style(
									s.Width(16),
									s.Height(16),
									s.Radius(pal.RadiusSM),
									s.Background(cbBg),
									s.BorderWidth(1),
									s.BorderColor(cbBorder),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.NoShrink(true),
									s.Cursor(s.CursorPointer),
								)
								cb.Children(func() {
									if checked {
										ui.Icon(IconCheck).Style(s.Width(10), s.Height(10), s.TextColor(s.Palette.AccentText))
									}
								})
								cb.OnClick(func() {
									if u.MatchSelected[r.Key] {
										delete(u.MatchSelected, r.Key)
									} else {
										u.MatchSelected[r.Key] = true
									}
									u.bumpUI()
								})

								// Primary column: Host (or clickable Process drill-down when on Process tab)
								renderPrimary := func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
											ui.Text(r.Host).
												Tooltip(r.Host).
												Style(s.Font(theme.MonoFont), s.FontSize(theme.TextSM), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
											if r.IsProcessRow {
												inlineTag(u.T("match.hosts_count", "count", fmt.Sprint(r.SubCount)), s.Palette.TextMuted, pal.Muted)
											} else if grouped && r.SubCount > 1 {
												inlineTag(fmt.Sprintf("+%d", r.SubCount-1), s.Palette.TextMuted, pal.Muted)
											}
											if !r.IsProcessRow && r.DNSMode == "fake-ip-unresolved" {
												inlineTag("Fake-IP?", pal.Warning, pal.Warning.Alpha(0.14))
											}
											if u.matchStatusFilter() == "all" {
												switch r.Status {
												case storage.MatchStatusResolved:
													inlineTag(u.T("match.status_resolved"), pal.Success, pal.Success.Alpha(0.14))
												case storage.MatchStatusIgnored:
													inlineTag(u.T("match.status_ignored"), s.Palette.TextMuted, pal.Muted)
												}
											}
										})
										if compact {
											sub := r.Process
											if r.IsProcessRow {
												sub = ""
											}
											if r.LastOutbound != "" {
												if sub != "" {
													sub += " · "
												}
												sub += r.LastOutbound
											}
											if sub != "" {
												ui.Text(sub).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
											}
										}
									})
								}

								if r.IsProcessRow && r.Process != "" && r.Process != "(unknown)" {
									drillBtn := ui.ButtonBase().
										Tooltip(u.T("match.filter_by_process_tip")).
										Style(s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer))
									drillBtn.Children(renderPrimary)
									drillBtn.OnClick(func() {
										u.MatchProcessFilter = r.Process
										u.MatchDimSig.Set(0)
										u.MatchPage = 0
										clear(u.MatchSelected)
										u.RefreshMatchAuditAsync()
										u.bumpUI()
									})
								} else {
									renderPrimary()
								}

								if !compact && !isProcDim {
									proc := r.Process
									if proc == "" {
										proc = "-"
									}
									if r.Process != "" {
										pBtn := ui.ButtonBase().
											Tooltip(u.T("match.filter_by_process_tip")).
											Style(s.Width(120), s.NoShrink(true), s.Cursor(s.CursorPointer))
										pBtn.Children(func() {
											ui.Text(proc).Style(s.Width(s.Fill), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
										})
										pBtn.OnClick(func() {
											if u.MatchProcessFilter == r.Process {
												u.MatchProcessFilter = ""
											} else {
												u.MatchProcessFilter = r.Process
											}
											u.MatchPage = 0
											clear(u.MatchSelected)
											u.RefreshMatchAuditAsync()
											u.bumpUI()
										})
									} else {
										ui.Text("-").Style(s.Width(120), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
									}
								}

								if !compact {
									ob := r.LastOutbound
									if ob == "" {
										ob = "-"
									}
									ui.Text(ob).
										Tooltip(ob).
										Style(s.Width(130), s.FontSize(theme.TextXS), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."), s.NoShrink(true))
								}

								// Hits + Traffic
								ui.Column().Style(s.Width(104), s.Align(s.End), s.Gap(1), s.NoShrink(true)).Children(func() {
									ui.Text(format.FormatCount(r.HitCount)+" "+u.T("match.hits_unit")).
										Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true))
									ui.Text(format.FormatBytes(r.Total)).
										Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
								})

								if !compact {
									seenStr := formatRuleLastHitShort(r.FirstSeen) + " · " + formatRuleLastHitShort(r.LastSeen)
									seenTip := u.T("match.first_seen") + ": " + formatRuleLastHitFull(r.FirstSeen) + "\n" + u.T("match.last_seen") + ": " + formatRuleLastHitFull(r.LastSeen)
									ui.Text(seenStr).
										Tooltip(seenTip).
										Style(s.Width(104), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
								}

								// Inline quick triage actions
								ui.Row().Style(s.Width(64), s.Justify(s.End), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
									if r.Status == storage.MatchStatusPending {
										u.iconBtn(IconCheck, 24, false, pal.Success, u.T("match.mark_resolved")).OnClick(func() {
											u.setMatchItemsStatus([]storage.MatchRecord{r}, storage.MatchStatusResolved)
										})
										u.iconBtn(IconClose, 24, false, s.Palette.TextMuted, u.T("match.mark_ignored")).OnClick(func() {
											u.setMatchItemsStatus([]storage.MatchRecord{r}, storage.MatchStatusIgnored)
										})
									} else {
										u.iconBtn(IconRotateCw, 24, false, s.Palette.Accent, u.T("match.mark_pending")).OnClick(func() {
											u.setMatchItemsStatus([]storage.MatchRecord{r}, storage.MatchStatusPending)
										})
									}
								})
							})

							// Right-click native context menu
							rowEl.ContextMenu(func(m *ui.Menu) {
								proxy := strings.TrimSpace(u.MatchExportProxy.Peek())
								if proxy == "" {
									proxy = "PROXY"
								}
								m.Item(u.T("common.copy") + ": " + r.Host).OnClick(func() { u.copyWithToast(r.Host) })
								if r.IsProcessRow {
									if procLine := storage.FormatSingleRule(r, "process", proxy, grouped); procLine != "" {
										m.Item(u.T("match.copy_process_rule") + " (" + proxy + ")").OnClick(func() { u.copyWithToast(procLine) })
									}
									if r.Process != "" && r.Process != "(unknown)" {
										m.Item(u.T("match.filter_by_process_tip")).OnClick(func() {
											u.MatchProcessFilter = r.Process
											u.MatchDimSig.Set(0)
											u.MatchPage = 0
											clear(u.MatchSelected)
											u.RefreshMatchAuditAsync()
											u.bumpUI()
										})
									}
								} else {
									if yamlLine := storage.FormatSingleRule(r, string(storage.MatchExportYAML), proxy, grouped); yamlLine != "" {
										m.Item(u.T("match.copy_yaml") + " (" + proxy + ")").OnClick(func() { u.copyWithToast(yamlLine) })
									}
									if clsLine := storage.FormatSingleRule(r, string(storage.MatchExportClassical), proxy, grouped); clsLine != "" {
										m.Item(u.T("match.copy_classical")).OnClick(func() { u.copyWithToast(clsLine) })
									}
									if domLine := storage.FormatSingleRule(r, string(storage.MatchExportDomainSet), proxy, grouped); domLine != "" {
										m.Item(u.T("match.copy_domain_set")).OnClick(func() { u.copyWithToast(domLine) })
									}
									if procLine := storage.FormatSingleRule(r, "process", proxy, grouped); procLine != "" {
										m.Item(u.T("match.copy_process_rule")).OnClick(func() { u.copyWithToast(procLine) })
									}
									m.Separator()
									m.Item(u.T("explorer.test_rule")).OnClick(func() { u.openRuleTesterWith(r.Host, r.Process) })
								}
								m.Separator()
								if r.Status != storage.MatchStatusResolved {
									m.Item(u.T("match.mark_resolved")).OnClick(func() { u.setMatchItemsStatus([]storage.MatchRecord{r}, storage.MatchStatusResolved) })
								}
								if r.Status != storage.MatchStatusIgnored {
									m.Item(u.T("match.mark_ignored")).OnClick(func() { u.setMatchItemsStatus([]storage.MatchRecord{r}, storage.MatchStatusIgnored) })
								}
								if r.Status != storage.MatchStatusPending {
									m.Item(u.T("match.mark_pending")).OnClick(func() { u.setMatchItemsStatus([]storage.MatchRecord{r}, storage.MatchStatusPending) })
								}
							})
						}
					})
				})
			})
		})

		// 4. Pagination Footer Bar (pinned at bottom whenever rows > matchPageSize)
		ui.Dynamic(func() {
			u.DataRev.Get()
			u.UIRev.Get()
			total := len(u.MatchAuditSnap.Rows)
			if total == 0 {
				return
			}
			page, totalPages, start, end := u.matchPageBounds(total)
			ui.Row().
				Style(
					s.Width(s.Fill),
					s.Padding(7, 20),
					s.Background(func() s.Color { return palMemo.Get().CardBg }),
					s.BorderColor(s.Palette.Border),
					s.BorderWidth(1, 0, 0, 0),
					s.Align(s.Center),
					s.Gap(8),
					s.NoShrink(true),
				).
				Children(func() {
					ui.Text(u.T("match.page_info",
						"start", fmt.Sprint(start+1),
						"end", fmt.Sprint(end),
						"total", fmt.Sprint(total),
					)).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))

					ui.Spacer()

					if totalPages > 1 {
						u.shBtn(BtnSecondary, IconArrowLeft, u.T("match.prev_page")).Disabled(page <= 0).OnClick(func() {
							if u.MatchPage > 0 {
								u.MatchPage--
								u.bumpUI()
							}
						})
						ui.Text(fmt.Sprintf("%d / %d", page+1, totalPages)).
							Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true))
						u.shBtn(BtnSecondary, IconArrowRight, u.T("match.next_page")).Disabled(page >= totalPages-1).OnClick(func() {
							if u.MatchPage < totalPages-1 {
								u.MatchPage++
								u.bumpUI()
							}
						})
					}
				})
		})
	})
}
