package ui

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/rulematch"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) runRuleMatchTest() {
	if !u.RuleTestRunning.CompareAndSwap(false, true) {
		return
	}
	target := strings.TrimSpace(u.RuleTestTarget)
	port := strings.TrimSpace(u.RuleTestPort)
	proc := strings.TrimSpace(u.RuleTestProcess)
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
		})
	} else {
		u.RuleTestResult = res
		u.RuleTestHasResult = true
	}
}

func (u *AppUI) renderRuleTesterModal(c *ui.Context, pal theme.Palette) {
	t := c.Theme()
	ui.Modal(c, &u.RuleTestModalOpen, func() {
		running := u.RuleTestRunning.Load()

		ui.Column(c).Width(560).Gap(12).Children(func() {
			// Header
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, IconSearch).Size(16, 16).TextColor(t.Accent)
				ui.Text(c, u.T("rules.test_title")).FontSize(14).Bold().TextColor(t.Text).Grow(1)
				if iconBtn(c, IconClose, 24, false, t.TextMuted, u.T("common.cancel")).Clicked() {
					u.RuleTestModalOpen = false
				}
			})

			ui.Text(c, u.T("rules.test_desc")).FontSize(11.5).TextColor(t.TextMuted).Wrap()

			// Primary input row
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				inp := ui.TextInput(c, &u.RuleTestTarget).
					Grow(1).
					Placeholder(u.T("rules.test_target_placeholder")).
					Label(u.T("rules.test_target_placeholder"))
				if inp.Submitted() && !running && strings.TrimSpace(u.RuleTestTarget) != "" {
					u.runRuleMatchTest()
				}

				btnLbl := u.T("rules.test_run")
				if running {
					btnLbl = u.T("rules.test_running")
				}
				if ui.PrimaryButton(c, btnLbl).Cursor(ui.CursorPointer).Clicked() && !running && strings.TrimSpace(u.RuleTestTarget) != "" {
					u.runRuleMatchTest()
				}
			})

			// Optional parameters row (port, process, network)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.TextInput(c, &u.RuleTestPort).Width(110).Placeholder(u.T("rules.test_port_placeholder")).Label(u.T("rules.test_port_placeholder")).Submitted() && !running && strings.TrimSpace(u.RuleTestTarget) != "" {
					u.runRuleMatchTest()
				}
				if ui.TextInput(c, &u.RuleTestProcess).Grow(1).Placeholder(u.T("rules.test_process_placeholder")).Label(u.T("rules.test_process_placeholder")).Submitted() && !running && strings.TrimSpace(u.RuleTestTarget) != "" {
					u.runRuleMatchTest()
				}
				flatSegmented(c, pal, &u.RuleTestNetworkIdx, "TCP", "UDP")
			})

			if u.RuleTestHasResult {
				res := u.RuleTestResult
				ui.Divider(c)

				if res.Error != "" {
					ui.Row(c).FillWidth().Padding(10, 12).Background(t.Danger.Alpha(0.10)).Border(1, t.Danger.Alpha(0.35)).Radius(6).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, IconAlertTriangle).Size(15, 15).TextColor(t.Danger).Shrink(0)
						ui.Text(c, res.Error).FontSize(12).TextColor(t.Danger).Wrap()
					})
					return
				}

				// Summary meta strip
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, u.T("rules.test_total_checked", "count", fmt.Sprint(res.TotalRules))).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
					if len(res.ResolvedIPs) > 0 {
						inlineTag(c, u.T("rules.test_resolved_ip")+": "+strings.Join(res.ResolvedIPs, ", "), t.TextMuted, t.Surface)
					}
				})

				ui.Scroll(c).FillWidth().MaxHeight(340).TrackScroll(&u.RuleTestResultScroll).Children(func() {
					ui.Column(c).FillWidth().Gap(10).Children(func() {
						// 1. Winner card
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Text(c, u.T("rules.test_winner")).FontSize(11.5).FontWeight(600).TextColor(t.TextMuted)
							if res.Winner == nil {
								ui.Box(c).FillWidth().Padding(10, 12).Background(t.Surface).Border(1, t.Border).Radius(6).Children(func() {
									ui.Text(c, u.T("rules.test_no_match")).FontSize(12).TextColor(t.TextMuted)
								})
							} else {
								w := res.Winner
								ui.Column(c).FillWidth().Padding(10, 12).Background(t.Accent.Alpha(0.08)).Border(1, t.Accent.Alpha(0.45)).Radius(6).Gap(5).Children(func() {
									ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
										inlineTag(c, fmt.Sprintf("#%d", w.RuleIndex), t.Accent, t.Accent.Alpha(0.14))
										inlineTag(c, w.RuleType, t.Text, t.Surface)
										label := w.Payload
										if label == "" {
											label = w.RuleType
										}
										ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
										inlineTag(c, w.Proxy, t.Accent, t.Accent.Alpha(0.14))
									})
									if w.Detail != "" {
										ui.Text(c, w.Detail).FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).Wrap()
									}
								})
							}
						})

						// 2. Other matching rules / rule-sets
						if len(res.OtherMatches) > 0 {
							ui.Column(c).FillWidth().Gap(5).Children(func() {
								ui.Text(c, u.T("rules.test_other_matches", "count", fmt.Sprint(len(res.OtherMatches)))).FontSize(11.5).FontWeight(600).TextColor(t.TextMuted)
								ui.Column(c).FillWidth().Background(t.Background).Border(1, t.Border).Radius(6).Children(func() {
									for i, m := range res.OtherMatches {
										if i > 0 {
											ui.Divider(c)
										}
										ui.Column(c).FillWidth().Padding(7, 10).Gap(3).Key(i).Children(func() {
											ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
												ui.Text(c, fmt.Sprintf("#%d", m.RuleIndex)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(36).Shrink(0)
												inlineTag(c, m.RuleType, t.TextMuted, t.Surface)
												lbl := m.Payload
												if lbl == "" {
													lbl = m.RuleType
												}
												ui.Text(c, lbl).FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
												ui.Text(c, m.Proxy).FontSize(11.5).TextColor(t.TextMuted).NoWrap().Shrink(0)
											})
											if m.Detail != "" {
												ui.Text(c, m.Detail).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Padding(0, 0, 0, 42).SingleLine().Ellipsis("...")
											}
										})
									}
								})
							})
						}

						// 3. Unverified / skipped prior rules (e.g. GEOIP/GEOSITE or missing cache)
						if len(res.Unverified) > 0 {
							ui.Column(c).FillWidth().Gap(5).Children(func() {
								ui.Text(c, u.T("rules.test_unverified", "count", fmt.Sprint(len(res.Unverified)))).FontSize(11.5).FontWeight(600).TextColor(t.TextMuted)
								ui.Column(c).FillWidth().Background(t.Surface).Border(1, t.Border).Radius(6).Children(func() {
									for i, sk := range res.Unverified {
										if i > 0 {
											ui.Divider(c)
										}
										ui.Row(c).FillWidth().Padding(6, 10).Gap(6).AlignItems(ui.Center).Key(i).Children(func() {
											ui.Text(c, fmt.Sprintf("#%d", sk.RuleIndex)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Width(36).Shrink(0)
											inlineTag(c, sk.RuleType, t.TextMuted, t.Background)
											ui.Text(c, sk.Payload).FontSize(11.5).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("...")
											ui.Text(c, sk.Reason).FontSize(10.5).TextColor(t.TextMuted).NoWrap().Shrink(0)
										})
									}
								})
							})
						}
					})
				})
			}
		})
	})
}
