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
		// 1. Filter, Search, Sort & Domain Grouping toolbar
		ui.Row().
			Style(
				s.Width(s.Fill),
				s.Padding(8, 20),
				s.Background(func() s.Color { return palMemo.Get().CardBg }),
				s.BorderColor(s.Palette.Border),
				s.BorderWidth(0, 0, 1, 0),
				s.Gap(8),
				s.Align(s.Center),
				s.Wrap(true),
				s.NoShrink(true),
			).
			Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					snap := u.MatchAuditSnap
					u.shSegmentedItems(u.MatchStatusSig, func(_ int) {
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

				u.MatchSearchEl = ui.TextInput(u.MatchSearchQuery).
					Placeholder(func() string { u.UIRev.Get(); return u.T("match.search_placeholder") }).
					Style(s.Width(func() s.Length {
						if isCompactMemo.Get() {
							return s.Px(140)
						}
						return s.Px(200)
					})).
					Label(func() string { u.UIRev.Get(); return u.T("match.search_placeholder") })

				ui.Watch(func() string { return u.MatchSearchQuery.Get() }, func(_, _ string) {
					u.RefreshMatchAuditAsync()
				})

				ui.DynamicOn(u.Locale, func(_ string) {
					u.shSegmented(u.MatchSortSig, func(_ int) {
						u.RefreshMatchAuditAsync()
					}, u.T("match.sort_hits"), u.T("match.sort_traffic"), u.T("match.sort_recent"))
				})

				ui.Spacer()

				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Switch(u.MatchGroupDomain, "").
						Label(func() string { u.UIRev.Get(); return u.T("overview.toggle_domain_grouping_short") }).
						OnChange(func() {
							clear(u.MatchSelected)
							u.RefreshMatchAuditAsync()
							u.bumpUI()
						})
					ui.Text(func() string { u.UIRev.Get(); return u.T("overview.toggle_domain_grouping_short") }).
						Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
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
					selected := make([]storage.MatchRecord, 0, len(u.MatchSelected))
					for _, r := range rows {
						if u.MatchSelected[r.Key] {
							selected = append(selected, r)
						}
					}
					selCount := len(selected)
					allChecked := len(rows) > 0 && selCount == len(rows)

					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						selLbl := u.T("match.select_all")
						if allChecked {
							selLbl = u.T("match.clear_selection")
						}
						u.shBtn(BtnSecondary, nil, selLbl).Disabled(len(rows) == 0).OnClick(func() {
							if allChecked {
								clear(u.MatchSelected)
							} else {
								for _, r := range rows {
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

				// Target proxy group input + 3 one-click rule export buttons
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
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							u.shBtn(BtnActive, IconFileCode, u.T("match.copy_yaml")).Disabled(disabled).OnClick(func() {
								copyExport(storage.MatchExportYAML)
							})
							u.shBtn(BtnSecondary, nil, u.T("match.copy_classical")).Disabled(disabled).OnClick(func() {
								copyExport(storage.MatchExportClassical)
							})
							u.shBtn(BtnSecondary, nil, u.T("match.copy_domain_set")).Disabled(disabled).OnClick(func() {
								copyExport(storage.MatchExportDomainSet)
							})
						})
					})
				})
			})

		// 3. Persistent MATCH Audit Table
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					u.DataRev.Get()
					u.UIRev.Get()
					pal := palMemo.Get()
					compact := isCompactMemo.Get()
					rows := u.MatchAuditSnap.Rows
					grouped := u.MatchGroupDomain.Peek()

					if len(rows) == 0 {
						emptyTitle := u.T("match.empty_pending")
						if u.matchStatusFilter() != storage.MatchStatusPending {
							emptyTitle = u.T("match.empty_filtered")
						}
						emptyState(IconListChecks, emptyTitle, u.T("match.empty_hint"))
						return
					}

					ui.Column().Style(s.Width(s.Fill), s.Padding(8, 20, 16, 20), s.Gap(2)).Children(func() {
						// Column header
						ui.Row().
							Style(s.Width(s.Fill), s.Padding(5, 10), s.Align(s.Center), s.Gap(10), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).
							Children(func() {
								ui.Box().Style(s.Width(18), s.NoShrink(true))
								ui.Text(u.T("match.col_host")).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
								if !compact {
									ui.Text(u.T("match.col_process")).Style(s.Width(120), s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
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
								Key(r.Key+fmt.Sprintf("_%d", i)).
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

								// Host + badges (subdomain count, unresolved DNS, status)
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
										ui.Text(r.Host).
											Tooltip(r.Host).
											Style(s.Font(theme.MonoFont), s.FontSize(theme.TextSM), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
										if grouped && r.SubCount > 1 {
											inlineTag(fmt.Sprintf("+%d", r.SubCount-1), s.Palette.TextMuted, pal.Muted)
										}
										if r.DNSMode == "fake-ip-unresolved" {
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

								if !compact {
									proc := r.Process
									if proc == "" {
										proc = "-"
									}
									ui.Text(proc).
										Tooltip(proc).
										Style(s.Width(120), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."), s.NoShrink(true))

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
	})
}
