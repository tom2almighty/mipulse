package ui

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/rulematch"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) runRuleMatchTest() {
	if !u.RuleTestRunning.CompareAndSwap(false, true) {
		return
	}
	u.Invalidate()
	target := strings.TrimSpace(u.RuleTestTarget.Peek())
	port := strings.TrimSpace(u.RuleTestPort.Peek())
	proc := strings.TrimSpace(u.RuleTestProcess.Peek())
	netName := "tcp"
	if u.RuleTestNetworkIdx == 1 {
		netName = "udp"
	}

	if u.RuleTestEvalOverride != nil {
		evalFn := u.RuleTestEvalOverride
		go func() {
			defer func() {
				u.RuleTestRunning.Store(false)
				u.Invalidate()
			}()
			res := evalFn(rulematch.EvalRequest{
				Target:  target,
				Port:    port,
				Process: proc,
				Network: netName,
			})
			u.setRuleTestResult(res)
		}()
		return
	}

	yamlPath := u.App.Core.ActiveYAMLFilePath()
	homeDir := u.App.Core.CoreHomeDir()
	ctrl := u.App.Collector.PreferredController(u.SelectedBackendID)

	go func() {
		defer func() {
			u.RuleTestRunning.Store(false)
			u.Invalidate()
		}()

		if yamlPath == "" {
			res := rulematch.EvalResult{Error: u.T("rules.test_no_yaml")}
			u.setRuleTestResult(res)
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		var resolveDNS func(context.Context, string) ([]netip.Addr, error)
		if ctrl != nil {
			cSettings := *ctrl
			resolveDNS = func(dCtx context.Context, host string) ([]netip.Addr, error) {
				var addrs []netip.Addr
				seen := make(map[netip.Addr]struct{})
				for _, qType := range []string{"A", "AAAA"} {
					qCtx, qCancel := context.WithTimeout(dCtx, 3*time.Second)
					resp, err := u.App.Client.QueryDNS(qCtx, cSettings, host, qType)
					qCancel()
					if err != nil {
						continue
					}
					for _, ans := range resp.Answer {
						if addr, pErr := netip.ParseAddr(strings.TrimSpace(ans.Data)); pErr == nil {
							clean := addr.Unmap()
							if _, dup := seen[clean]; !dup {
								seen[clean] = struct{}{}
								addrs = append(addrs, clean)
							}
						}
					}
					if len(addrs) > 0 {
						break
					}
				}
				return addrs, nil
			}
		}

		res := rulematch.Evaluate(ctx, rulematch.EvalRequest{
			YAMLPath:   yamlPath,
			HomeDir:    homeDir,
			Target:     target,
			Port:       port,
			Process:    proc,
			Network:    netName,
			ResolveDNS: resolveDNS,
		})
		u.setRuleTestResult(res)
	}()
}

func (u *AppUI) setRuleTestResult(res rulematch.EvalResult) {
	if w := u.Window(); w != nil && !w.IsDestroyed() {
		w.Update(func() {
			u.RuleTestResult = res
			u.RuleTestHasResult = true
			u.bumpData()
		})
	} else {
		u.RuleTestResult = res
		u.RuleTestHasResult = true
	}
}

func (u *AppUI) renderRuleTesterModal(sizeReader ui.Reader[ui.Size]) {
	submitIfReady := func() {
		if !u.RuleTestRunning.Load() && strings.TrimSpace(u.RuleTestTarget.Peek()) != "" {
			u.runRuleMatchTest()
		}
	}

	u.shDialog(u.RuleTestModalOpen, sizeReader, 600, func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(theme.Space3)).Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2), s.NoShrink(true)).Children(func() {
				ui.Icon(IconSearch).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Text(func() string { u.UIRev.Get(); return u.T("rules.test_title") }).
					Style(s.FontSize(theme.TextMD), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
				u.iconBtn(IconClose, theme.ControlSM, false, s.Palette.TextMuted, u.T("common.cancel")).OnClick(func() {
					u.RuleTestModalOpen.Set(false)
				})
			})

			ui.Text(func() string { u.UIRev.Get(); return u.T("rules.test_desc") }).
				Style(s.Width(s.Fill), s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))

			// Primary input row
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.TextInput(u.RuleTestTarget).
					Placeholder(func() string { u.UIRev.Get(); return u.T("rules.test_target_placeholder") }).
					OnSubmit(submitIfReady).
					Style(s.Grow(1), s.MinWidth(0), s.Font(theme.MonoFont)).
					Label(func() string { u.UIRev.Get(); return u.T("rules.test_target_placeholder") })

				ui.PrimaryButton(func() string {
					u.FastRev.Get()
					u.UIRev.Get()
					if u.RuleTestRunning.Load() {
						return u.T("rules.test_running")
					}
					return u.T("rules.test_run")
				}).Style(s.NoShrink(true), s.Cursor(s.CursorPointer)).OnClick(submitIfReady)
			})

			// Optional parameters row (port, process, network)
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space2), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
				ui.TextInput(u.RuleTestPort).
					Placeholder(func() string { u.UIRev.Get(); return u.T("rules.test_port_placeholder") }).
					OnSubmit(submitIfReady).
					Style(s.Width(104), s.NoShrink(true), s.Font(theme.MonoFont)).
					Label(func() string { u.UIRev.Get(); return u.T("rules.test_port_placeholder") })

				ui.TextInput(u.RuleTestProcess).
					Placeholder(func() string { u.UIRev.Get(); return u.T("rules.test_process_placeholder") }).
					OnSubmit(submitIfReady).
					Style(s.Grow(1), s.MinWidth(140)).
					Label(func() string { u.UIRev.Get(); return u.T("rules.test_process_placeholder") })

				u.shSegmented(u.RuleTestNetworkSig, func(idx int) {
					u.RuleTestNetworkIdx = idx
				}, "TCP", "UDP")
			})

			// Result area (flex-bounded so long outputs scroll cleanly inside the dialog)
			ui.Dynamic(func() {
				u.DataRev.Get()
				u.UIRev.Get()
				if !u.RuleTestHasResult {
					return
				}
				pal := u.pal()
				res := u.RuleTestResult
				ui.Divider()

				if res.Error != "" {
					ui.Row().
						Style(
							s.Width(s.Fill),
							s.MinWidth(0),
							s.Padding(10, 12),
							s.Background(s.Palette.Danger.Alpha(0.10)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Danger.Alpha(0.35)),
							s.Radius(pal.Radius),
							s.Gap(theme.Space2),
							s.Align(s.Start),
							s.NoShrink(true),
						).
						Children(func() {
							ui.Icon(IconAlertTriangle).Style(s.Width(15), s.Height(15), s.Margin(1, 0, 0, 0), s.TextColor(s.Palette.Danger), s.NoShrink(true))
							ui.Text(res.Error).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
						})
					return
				}

				// Summary meta strip (each resolved IP renders as its own wrappable monospace chip)
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
					ui.Text(u.T("rules.test_total_checked", "count", fmt.Sprint(res.TotalRules))).
						Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					if len(res.ResolvedIPs) > 0 {
						ui.Text(u.T("rules.test_resolved_ip")+":").
							Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						for i, ip := range res.ResolvedIPs {
							monoTag(ip, s.Palette.TextMuted, s.Palette.Surface, 200).Key(i)
						}
					}
				})

				ui.ScrollView().
					ScrollbarAxes(false, true).
					Style(
						s.Width(s.Fill),
						s.MinWidth(0),
						s.MinHeight(0),
						s.Dynamic(func() s.Attr {
							maxH := sizeReader.Get().Height - 310
							if maxH < 140 {
								maxH = 140
							} else if maxH > 380 {
								maxH = 380
							}
							return s.MaxHeight(maxH)
						}),
					).
					TrackScroll(u.RuleTestResultScroll).
					Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10), s.Padding(0, 2, 2, 0)).Children(func() {
							// 1. Winner card
							ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6)).Children(func() {
								ui.Text(u.T("rules.test_winner")).Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
								if res.Winner == nil {
									ui.Box().
										Style(
											s.Width(s.Fill),
											s.Padding(10, 12),
											s.Background(s.Palette.Surface),
											s.BorderWidth(1),
											s.BorderColor(s.Palette.Border),
											s.Radius(pal.Radius),
										).
										Children(func() {
											ui.Text(u.T("rules.test_no_match")).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted))
										})
								} else {
									w := res.Winner
									ui.Column().
										Style(
											s.Width(s.Fill),
											s.MinWidth(0),
											s.Padding(10, 12),
											s.Background(s.Palette.Accent.Alpha(0.08)),
											s.BorderWidth(1),
											s.BorderColor(s.Palette.Accent.Alpha(0.45)),
											s.Radius(pal.RadiusLG),
											s.Gap(6),
										).
										Children(func() {
											ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
												monoTag(fmt.Sprintf("#%d", w.RuleIndex), s.Palette.Accent, s.Palette.Accent.Alpha(0.14), 0)
												monoTag(w.RuleType, s.Palette.Text, s.Palette.Surface, 130)
												label := w.Payload
												if label == "" {
													label = w.RuleType
												}
												ui.Text(label).
													Tooltip(label).
													Style(s.Font(theme.MonoFont), s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
												inlineTagMax(w.Proxy, s.Palette.Accent, s.Palette.Accent.Alpha(0.14), 160)
											})
											if w.Detail != "" {
												ui.Text(w.Detail).Style(s.Width(s.Fill), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
											}
										})
								}
							})

							// 2. Other matching rules / rule-sets
							if len(res.OtherMatches) > 0 {
								ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5)).Children(func() {
									ui.Text(u.T("rules.test_other_matches", "count", fmt.Sprint(len(res.OtherMatches)))).
										Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
									ui.Column().
										Style(
											s.Width(s.Fill),
											s.MinWidth(0),
											s.Background(pal.CardBg),
											s.BorderWidth(1),
											s.BorderColor(s.Palette.Border),
											s.Radius(pal.Radius),
											s.Overflow(s.Clip),
										).
										Children(func() {
											for i, m := range res.OtherMatches {
												if i > 0 {
													ui.Divider()
												}
												ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(7, 10), s.Gap(3)).Key(i).Children(func() {
													ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
														ui.Textf("#%d", m.RuleIndex).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(36), s.NoShrink(true))
														monoTag(m.RuleType, s.Palette.TextMuted, s.Palette.Surface, 120)
														lbl := m.Payload
														if lbl == "" {
															lbl = m.RuleType
														}
														ui.Text(lbl).
															Tooltip(lbl).
															Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
														ui.Text(m.Proxy).
															Tooltip(m.Proxy).
															Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.MaxWidth(130), s.SingleLine(true), s.Ellipsis("..."), s.NoShrink(true))
													})
													if m.Detail != "" {
														ui.Text(m.Detail).
															Tooltip(m.Detail).
															Style(s.Width(s.Fill), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Padding(0, 0, 0, 42), s.SingleLine(true), s.Ellipsis("..."))
													}
												})
											}
										})
								})
							}

							// 3. Unverified / skipped prior rules
							if len(res.Unverified) > 0 {
								ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5)).Children(func() {
									ui.Text(u.T("rules.test_unverified", "count", fmt.Sprint(len(res.Unverified)))).
										Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
									ui.Column().
										Style(
											s.Width(s.Fill),
											s.MinWidth(0),
											s.Background(pal.InspectorBg),
											s.BorderWidth(1),
											s.BorderColor(s.Palette.Border),
											s.Radius(pal.Radius),
											s.Overflow(s.Clip),
										).
										Children(func() {
											for i, sk := range res.Unverified {
												if i > 0 {
													ui.Divider()
												}
												ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(6, 10), s.Gap(6), s.Align(s.Center)).Key(i).Children(func() {
													ui.Textf("#%d", sk.RuleIndex).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(36), s.NoShrink(true))
													monoTag(sk.RuleType, s.Palette.TextMuted, s.Palette.Surface, 110)
													ui.Text(sk.Payload).
														Tooltip(sk.Payload).
														Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
													ui.Text(sk.Reason).
														Tooltip(sk.Reason).
														Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.MaxWidth(130), s.SingleLine(true), s.Ellipsis("..."), s.NoShrink(true))
												})
											}
										})
								})
							}
						})
					})
			})
		})
	})
}
