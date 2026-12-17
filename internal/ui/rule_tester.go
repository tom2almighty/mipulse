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

func (u *AppUI) renderRuleTesterModal(palMemo *ui.Memo[theme.Palette]) {
	submitIfReady := func() {
		if !u.RuleTestRunning.Load() && strings.TrimSpace(u.RuleTestTarget.Peek()) != "" {
			u.runRuleMatchTest()
		}
	}

	ui.Dialog(u.RuleTestModalOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(560), s.Gap(12)).Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(IconSearch).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
				ui.Text(func() string { u.UIRev.Get(); return u.T("rules.test_title") }).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1))
				iconBtn(IconClose, 24, false, s.Palette.TextMuted, u.T("common.cancel")).OnClick(func() {
					u.RuleTestModalOpen.Set(false)
				})
			})

			ui.Text(func() string { u.UIRev.Get(); return u.T("rules.test_desc") }).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))

			// Primary input row
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(u.RuleTestTarget).
					Placeholder(func() string { u.UIRev.Get(); return u.T("rules.test_target_placeholder") }).
					OnSubmit(submitIfReady).
					Style(s.Grow(1)).
					Label(func() string { u.UIRev.Get(); return u.T("rules.test_target_placeholder") })

				ui.PrimaryButton(func() string {
					u.FastRev.Get()
					u.UIRev.Get()
					if u.RuleTestRunning.Load() {
						return u.T("rules.test_running")
					}
					return u.T("rules.test_run")
				}).Style(s.Cursor(s.CursorPointer)).OnClick(submitIfReady)
			})

			// Optional parameters row (port, process, network)
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(u.RuleTestPort).
					Placeholder(func() string { u.UIRev.Get(); return u.T("rules.test_port_placeholder") }).
					OnSubmit(submitIfReady).
					Style(s.Width(110)).
					Label(func() string { u.UIRev.Get(); return u.T("rules.test_port_placeholder") })

				ui.TextInput(u.RuleTestProcess).
					Placeholder(func() string { u.UIRev.Get(); return u.T("rules.test_process_placeholder") }).
					OnSubmit(submitIfReady).
					Style(s.Grow(1)).
					Label(func() string { u.UIRev.Get(); return u.T("rules.test_process_placeholder") })

				ui.Dynamic(func() {
					u.UIRev.Get()
					pal := palMemo.Get()
					flatSegmented(pal, u.RuleTestNetworkIdx, func(idx int) {
						u.RuleTestNetworkIdx = idx
						u.bumpUI()
					}, "TCP", "UDP")
				})
			})

			// Result area
			ui.Dynamic(func() {
				u.DataRev.Get()
				u.UIRev.Get()
				if !u.RuleTestHasResult {
					return
				}
				res := u.RuleTestResult
				ui.Divider()

				if res.Error != "" {
					ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Background(s.Palette.Danger.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), s.Radius(6), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(IconAlertTriangle).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Danger), s.NoShrink(true))
						ui.Text(res.Error).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
					})
					return
				}

				// Summary meta strip
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(u.T("rules.test_total_checked", "count", fmt.Sprint(res.TotalRules))).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
					if len(res.ResolvedIPs) > 0 {
						inlineTag(u.T("rules.test_resolved_ip")+": "+strings.Join(res.ResolvedIPs, ", "), s.Palette.TextMuted, s.Palette.Surface)
					}
				})

				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(340)).TrackScroll(u.RuleTestResultScroll).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						// 1. Winner card
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text(u.T("rules.test_winner")).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
							if res.Winner == nil {
								ui.Box().Style(s.Width(s.Fill), s.Padding(10, 12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).Children(func() {
									ui.Text(u.T("rules.test_no_match")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
								})
							} else {
								w := res.Winner
								ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.45)), s.Radius(6), s.Gap(5)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
										inlineTag(fmt.Sprintf("#%d", w.RuleIndex), s.Palette.Accent, s.Palette.Accent.Alpha(0.14))
										inlineTag(w.RuleType, s.Palette.Text, s.Palette.Surface)
										label := w.Payload
										if label == "" {
											label = w.RuleType
										}
										ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
										inlineTag(w.Proxy, s.Palette.Accent, s.Palette.Accent.Alpha(0.14))
									})
									if w.Detail != "" {
										ui.Text(w.Detail).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
									}
								})
							}
						})

						// 2. Other matching rules / rule-sets
						if len(res.OtherMatches) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
								ui.Text(u.T("rules.test_other_matches", "count", fmt.Sprint(len(res.OtherMatches)))).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
								ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).Children(func() {
									for i, m := range res.OtherMatches {
										if i > 0 {
											ui.Divider()
										}
										ui.Column().Style(s.Width(s.Fill), s.Padding(7, 10), s.Gap(3)).Key(i).Children(func() {
											ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
												ui.Textf("#%d", m.RuleIndex).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(36), s.NoShrink(true))
												inlineTag(m.RuleType, s.Palette.TextMuted, s.Palette.Surface)
												lbl := m.Payload
												if lbl == "" {
													lbl = m.RuleType
												}
												ui.Text(lbl).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
												ui.Text(m.Proxy).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true))
											})
											if m.Detail != "" {
												ui.Text(m.Detail).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Padding(0, 0, 0, 42), s.SingleLine(true), s.Ellipsis("..."))
											}
										})
									}
								})
							})
						}

						// 3. Unverified / skipped prior rules (e.g. GEOIP/GEOSITE or missing cache)
						if len(res.Unverified) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
								ui.Text(u.T("rules.test_unverified", "count", fmt.Sprint(len(res.Unverified)))).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
								ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).Children(func() {
									for i, sk := range res.Unverified {
										if i > 0 {
											ui.Divider()
										}
										ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(6), s.Align(s.Center)).Key(i).Children(func() {
											ui.Textf("#%d", sk.RuleIndex).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.Width(36), s.NoShrink(true))
											inlineTag(sk.RuleType, s.Palette.TextMuted, s.Palette.Background)
											ui.Text(sk.Payload).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."))
											ui.Text(sk.Reason).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true))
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
