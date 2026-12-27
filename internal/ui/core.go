package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderCorePage(isCompactMemo *ui.Memo[bool]) {
	ui.ScrollView().
		ScrollbarAxes(false, true).
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(func() s.Color { return u.pal().CanvasBg }),
			s.Dynamic(func() s.Attr {
				if isCompactMemo.Get() {
					return s.Padding(14, 24)
				}
				return s.Padding(20, 24)
			}),
		).
		TrackScroll(u.MainScroll).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Gap(20)).Children(func() {
					u.renderCoreRuntimeSection(isCompactMemo)
					u.renderProfilesSection(isCompactMemo)
				})
			})
		})
}

func (u *AppUI) renderCoreRuntimeSection(isCompactMemo *ui.Memo[bool]) {
	c := ui.Current()

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("nav.local_core") }).
			Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		u.cardBox(func() {
			// 1. Status summary row (subscribes to FastRev + UIRev)
			ui.Dynamic(func() {
				u.FastRev.Get()
				u.UIRev.Get()
				cfg := u.App.Core.Config()
				snap := u.CoreSnap

				title := u.T("core.status")
				if snap.Running && snap.Version != "" {
					title += " · " + snap.Version
				}
				pidStr := "-"
				if snap.PID > 0 {
					pidStr = strconv.FormatUint(uint64(snap.PID), 10)
				}
				epStr := "-"
				if snap.Endpoint != "" {
					epStr = snap.Endpoint
				}
				portStr := mihomo.FormatPort(snap.ProxyPort)

				dotCol := u.pal().TextDim
				statusLabel := u.T("common.stopped")
				if snap.Running {
					dotCol = s.Palette.Success
					statusLabel = u.T("common.running")
				}

				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
					statusDot(dotCol)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(title).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
							u.inlineTag(statusLabel, dotCol, s.Palette.Surface)
							if cfg.Core.ActiveProfile != "" {
								u.inlineTag(cfg.Core.ActiveProfile, s.Palette.Accent, s.Palette.Accent.Alpha(0.12))
							}
						})
						ui.Textf("PID %s · %s · Port %s", pidStr, epStr, portStr).
							Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
					})
				})
			})

			ui.Divider()

			// 2. System Proxy row + collapsible custom proxy drawer (TextInputs kept mounted!)
			ui.Show(func() bool {
				u.FastRev.Get()
				return u.CoreSnap.Capabilities.SupportsSystemProxy
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Icon(IconGlobe).Style(
						s.Width(15),
						s.Height(15),
						s.NoShrink(true),
						s.TextColor(s.Palette.TextMuted),
						s.When(u.SysProxySwitch, s.TextColor(s.Palette.Success)),
					)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text(func() string { u.UIRev.Get(); return u.T("core.system_proxy") }).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
							ui.Show(func() bool {
								u.UIRev.Get()
								u.FastRev.Get()
								return u.App.Core.Config().SystemProxy.UseCustom
							}, func() {
								u.inlineTag(u.T("core.sys_proxy_mode_custom"), s.Palette.Accent, s.Palette.Accent.Alpha(0.12))
							})
						})
						ui.Text(func() string {
							u.UIRev.Get()
							if u.SysProxySwitch.Get() {
								return u.T("common.enabled")
							}
							return u.T("common.disabled")
						}).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
					})
					ui.Dynamic(func() {
						u.UIRev.Get()
						open := u.SysProxyDrawerOpen.Get()
						v := BtnSecondary
						if open {
							v = BtnActive
						}
						u.shBtn(v, nil, u.T("core.sys_proxy_customize")).OnClick(func() {
							u.SysProxyDrawerOpen.Set(!u.SysProxyDrawerOpen.Peek())
						})
					})
					ui.Switch(u.SysProxySwitch, "").
						Label(func() string { u.UIRev.Get(); return u.T("core.system_proxy") }).
						OnChange(func() {
							u.toggleSystemProxyAction()
						})
				})

				ui.Show(u.SysProxyDrawerOpen, func() {
					ui.Divider()
					ui.Column().Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().InspectorBg }), s.Padding(12, 14), s.Gap(8)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(func() string { u.UIRev.Get(); return u.T("core.sys_proxy_config_title") }).Style(s.FontSize(theme.TextSM), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
							ui.Spacer()
							ui.Dynamic(func() {
								u.UIRev.Get()
								u.flatSegmented(u.SysProxyUseCustom, func(idx int) {
									u.SysProxyUseCustom = idx
									u.bumpUI()
									if idx == 0 {
										next := u.App.Core.Config()
										next.SystemProxy.UseCustom = false
										if u.PreviewMode {
											_ = u.App.Core.SaveConfig(next)
											u.App.NotifyOK(u.T("toast.saved_sys_proxy"))
											return
										}
										go func() {
											if err := u.App.Core.ApplySystemProxyConfig(next.SystemProxy); err != nil {
												u.App.NotifyErr(err.Error())
											} else {
												u.App.NotifyOK(u.T("toast.saved_sys_proxy"))
											}
											u.Invalidate()
										}()
									}
								}, u.T("core.sys_proxy_mode_default"), u.T("core.sys_proxy_mode_custom"))
							})
						})

						ui.Show(func() bool {
							u.UIRev.Get()
							return u.SysProxyUseCustom == 0
						}, func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Text(func() string { u.UIRev.Get(); return u.T("core.sys_proxy_default_desc") }).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
								ui.Dynamic(func() {
									u.FastRev.Get()
									u.UIRev.Get()
									_, effPort := u.App.Core.EffectiveProxyHostPort()
									u.inlineTag(fmt.Sprintf("127.0.0.1:%d", effPort), s.Palette.Accent, s.Palette.Accent.Alpha(0.12))
								})
							})
						}, func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Show(isCompactMemo, func() {
									ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
										ui.Field(u.T("core.sys_proxy_host"), func() {
											ui.TextInput(u.SysProxyHost).Style(s.Background(s.Palette.Background)).Placeholder(config.DefaultProxyHost)
										})
										ui.Field(u.T("core.sys_proxy_port"), func() {
											ui.TextInput(u.SysProxyPort).Style(s.Background(s.Palette.Background)).Placeholder("0")
										})
									})
								}, func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
										ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
											ui.Field(u.T("core.sys_proxy_host"), func() {
												ui.TextInput(u.SysProxyHost).Style(s.Background(s.Palette.Background)).Placeholder(config.DefaultProxyHost)
											})
										})
										ui.Box().Style(s.Width(160), s.NoShrink(true)).Children(func() {
											ui.Field(u.T("core.sys_proxy_port"), func() {
												ui.TextInput(u.SysProxyPort).Style(s.Background(s.Palette.Background)).Placeholder("0")
											})
										})
									})
								})

								ui.Field(u.T("core.sys_proxy_bypass"), func() {
									ui.TextInput(u.SysProxyBypass).Style(s.Background(s.Palette.Background), s.Width(s.Fill))
								})

								ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
									u.shBtnDyn(BtnSecondary, nil, func() string { u.UIRev.Get(); return u.T("core.sys_proxy_reset_default") }).OnClick(func() {
										u.SysProxyUseCustom = 0
										u.SysProxyHost.Set(config.DefaultProxyHost)
										u.SysProxyPort.Set("0")
										u.SysProxyBypass.Set(config.DefaultProxyBypass)
										u.bumpUI()
										sp := config.SystemProxyConfig{
											UseCustom: false,
											Host:      config.DefaultProxyHost,
											Port:      0,
											Bypass:    config.DefaultProxyBypass,
										}
										go func() {
											if err := u.App.Core.ApplySystemProxyConfig(sp); err != nil {
												u.App.NotifyErr(err.Error())
											} else {
												u.App.NotifyOK(u.T("toast.saved_sys_proxy"))
											}
											u.Invalidate()
										}()
									})
									u.shBtnDyn(BtnPrimary, nil, func() string { u.UIRev.Get(); return u.T("common.save") }).OnClick(func() {
										portVal, err := strconv.Atoi(strings.TrimSpace(u.SysProxyPort.Peek()))
										if err != nil || portVal < 0 || portVal > 65535 {
											u.App.NotifyErr(u.T("error.invalid_proxy_port"))
											u.bumpFast()
										} else {
											sp := config.SystemProxyConfig{
												UseCustom: true,
												Host:      strings.TrimSpace(u.SysProxyHost.Peek()),
												Port:      uint16(portVal),
												Bypass:    u.SysProxyBypass.Peek(),
											}
											go func() {
												if err := u.App.Core.ApplySystemProxyConfig(sp); err != nil {
													u.App.NotifyErr(err.Error())
												} else {
													u.App.NotifyOK(u.T("toast.saved_sys_proxy"))
												}
												u.Invalidate()
											}()
										}
									})
								})
							})
						})
					})
				})

				ui.Divider()
			})

			// 3. TUN Mode row
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(func() *ui.SVG {
					if u.TunSwitch.Get() {
						return IconShieldCheck
					}
					return IconShield
				}).Style(
					s.Width(15),
					s.Height(15),
					s.NoShrink(true),
					s.TextColor(s.Palette.TextMuted),
					s.When(u.TunSwitch, s.TextColor(s.Palette.Success)),
				)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(func() string { u.UIRev.Get(); return u.T("core.tun_mode") }).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
					ui.Text(func() string {
						u.UIRev.Get()
						if u.TunSwitch.Get() {
							return u.T("common.enabled")
						}
						return u.T("common.disabled")
					}).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
				})
				ui.Show(func() bool {
					u.FastRev.Get()
					return u.CoreSnap.Capabilities.SupportsElevateRelaunch && !u.CoreSnap.IsElevated
				}, func() {
					u.shBtnDyn(BtnSecondary, nil, func() string { u.UIRev.Get(); return u.T("core.restart_as_admin") }).
						Tooltip(func() string { u.UIRev.Get(); return i18n.TunPrivilegeHint(u.Locale(), runtime.GOOS) }).
						OnClick(func() {
							go func() {
								if err := u.App.Core.RelaunchElevated(); err != nil {
									u.App.NotifyErr(err.Error())
									u.Invalidate()
								} else {
									mygo.App.Quit()
								}
							}()
						})
				})
				ui.Switch(u.TunSwitch, "").
					Label(func() string { u.UIRev.Get(); return u.T("core.tun_mode") }).
					OnChange(func() {
						u.toggleTunAction()
					})
			})

			ui.Divider()

			// 4. Quick Actions row (keeps Popover anchor stable)
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.Show(func() bool {
					u.FastRev.Get()
					u.UIRev.Get()
					return u.HasWebUI()
				}, func() {
					u.shBtn(BtnSecondary, IconExternalLink, u.T("core.open_webui")).OnClick(func() {
						u.OpenExternalWebUI()
					})
				})
				ui.Dynamic(func() {
					u.UIRev.Get()
					u.shBtn(BtnSecondary, IconFileCode, u.T("core.open_yaml")).OnClick(func() {
						u.OpenActiveYAML()
					})
				})

				envBtn := u.shBtnDyn(BtnSecondary, IconTerminal, func() string { u.UIRev.Get(); return u.T("core.copy_proxy_env") }).
					Style(s.When(u.ProxyEnvPopoverOpen, btnActiveStyle))
				envBtn.OnClick(func() {
					u.ProxyEnvPopoverOpen.Set(!u.ProxyEnvPopoverOpen.Peek())
				})
				u.shPopover(envBtn, u.ProxyEnvPopoverOpen, func() {
					ui.Column().Style(s.Width(164), s.Padding(6), s.Gap(4)).Children(func() {
						for _, item := range []struct {
							shell string
							key   string
						}{
							{"powershell", "core.copy_proxy_ps"},
							{"cmd", "core.copy_proxy_cmd"},
							{"bash", "core.copy_proxy_bash"},
						} {
							sh, k := item.shell, item.key
							u.popoverItemRow(nil, u.T(k), s.Color{}, false).OnClick(func() {
								host, port := u.App.Core.EffectiveProxyHostPort()
								snippet := platform.ProxyEnvSnippet(sh, host, port)
								c.WriteClipboard(snippet)
								u.ProxyEnvPopoverOpen.Set(false)
								u.App.NotifyOK(u.T("toast.copied_proxy_env", "shell", u.T(k)))
								u.bumpFast()
							})
						}
					})
				})

				ui.Spacer()

				ui.Dynamic(func() {
					u.UIRev.Get()
					open := u.CoreSettingsOpen.Get()
					v := BtnSecondary
					if open {
						v = BtnActive
					}
					u.shBtn(v, IconSettings, u.T("core.settings_toggle")).OnClick(func() {
						u.CoreSettingsOpen.Set(!u.CoreSettingsOpen.Peek())
					})
				})
			})

			// 5. Collapsible Core Settings drawer (keeps TextInput mounted!)
			ui.Show(u.CoreSettingsOpen, func() {
				ui.Divider()
				ui.Column().Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().InspectorBg }), s.Padding(12, 14), s.Gap(10)).Children(func() {
					ui.Text(func() string { u.UIRev.Get(); return u.T("core.binary_path") }).Style(s.FontSize(theme.TextSM), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))

					renderPathControls := func() {
						ui.TextInput(u.CorePathInput).
							Placeholder(func() string { u.UIRev.Get(); return u.T("core.path_placeholder") }).
							Style(s.Background(s.Palette.Background), s.Grow(1), s.MinWidth(0)).
							Label(func() string { u.UIRev.Get(); return u.T("core.binary_path") })

						u.shBtnDyn(BtnSecondary, IconFolderOpen, func() string { u.UIRev.Get(); return u.T("core.browse") }).OnClick(func() {
							win := u.Window()
							title := u.T("pick.core_binary_prompt")
							go func() {
								var filters []mygo.FileFilter
								if runtime.GOOS == "windows" {
									filters = []mygo.FileFilter{{Name: "Executable", Extensions: []string{"exe"}}}
								}
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Parent:  win,
									Title:   title,
									Filters: filters,
								})
								if err == nil && len(paths) > 0 && win != nil && !win.IsDestroyed() {
									win.Update(func() {
										u.CorePathInput.Set(paths[0])
									})
								}
							}()
						})

						isDirty := func() bool {
							u.UIRev.Get()
							return strings.TrimSpace(u.CorePathInput.Get()) != strings.TrimSpace(u.App.Core.Config().Core.Path)
						}
						ui.Show(isDirty, func() {
							u.shBtnDyn(BtnPrimary, nil, func() string { u.UIRev.Get(); return u.T("common.save") }).OnClick(func() {
								next := u.App.Core.Config()
								next.Core.Path = strings.TrimSpace(u.CorePathInput.Peek())
								_ = u.App.Core.SaveConfig(next)
								u.App.NotifyOK(u.T("toast.saved_core_path"))
								u.bumpUI()
								u.bumpFast()
							})
						}, func() {
							u.shBtnDyn(BtnSecondary, nil, func() string { u.UIRev.Get(); return u.T("common.save") }).Disabled(true)
						})
					}

					ui.Show(isCompactMemo, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(renderPathControls)
					}, func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(renderPathControls)
					})

					ui.Divider()

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("core.auto_start") }).Style(s.TextColor(s.Palette.Text), s.Grow(1))
						ui.Switch(u.AutoStartCoreSwitch, "").
							Label(func() string { u.UIRev.Get(); return u.T("core.auto_start") }).
							OnChange(func() {
								next := u.App.Core.Config()
								next.Core.AutoStartCore = u.AutoStartCoreSwitch.Peek()
								_ = u.App.Core.SaveConfig(next)
								u.bumpUI()
							})
					})
				})
			})

			// 6. Notices footer
			ui.Divider()
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(IconInfo).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text(func() string { u.UIRev.Get(); return u.T("core.webui_hint") }).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
				})
				ui.Dynamic(func() {
					u.FastRev.Get()
					u.UIRev.Get()
					snap := u.CoreSnap
					if snap.Notice != "" {
						ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Background(s.Palette.Warning.Alpha(0.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.35)), s.Radius(theme.Radius), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(IconAlertTriangle).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Warning), s.NoShrink(true))
							ui.Text(snap.Notice).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0))
						})
					}
					if note := i18n.SystemProxyNote(u.Locale(), runtime.GOOS, snap.Capabilities.SupportsSystemProxy); note != "" {
						ui.Text(note).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		})
	})
}

func (u *AppUI) renderProfilesSection(isCompactMemo *ui.Memo[bool]) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("profile.title") }).
			Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		u.cardBox(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center)).Children(func() {
				ui.Dynamic(func() {
					u.UIRev.Get()
					open := u.AddProfileOpen.Get()
					sectionTitleRow(u.T("profile.title"), func() {
						lbl := u.T("profile.add_btn")
						icon := IconPlus
						v := BtnSecondary
						if open {
							lbl = u.T("common.cancel")
							icon = IconClose
							v = BtnActive
						}
						u.shBtn(v, icon, lbl).OnClick(func() {
							u.AddProfileOpen.Set(!u.AddProfileOpen.Peek())
						})
					})
				})
			})

			// Add Profile drawer (keeps TextInputs mounted!)
			ui.Show(u.AddProfileOpen, func() {
				ui.Divider()
				ui.Column().Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().InspectorBg }), s.Padding(12, 14), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("profile.type_label") }).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted))
						ui.Dynamic(func() {
							u.UIRev.Get()
							u.flatSegmented(u.AddProfileKind, func(idx int) {
								u.AddProfileKind = idx
								u.bumpUI()
							}, u.T("profile.local"), u.T("profile.url"))
						})
					})

					ui.Show(isCompactMemo, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.TextInput(u.AddProfileName).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("profile.name") }).Label(func() string { u.UIRev.Get(); return u.T("profile.name") })
							ui.TextInput(u.AddProfileSource).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("profile.source") }).Label(func() string { u.UIRev.Get(); return u.T("profile.source") })
						})
					}, func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Box().Style(s.Width(200), s.NoShrink(true)).Children(func() {
								ui.TextInput(u.AddProfileName).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("profile.name") }).Label(func() string { u.UIRev.Get(); return u.T("profile.name") })
							})
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.TextInput(u.AddProfileSource).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("profile.source") }).Label(func() string { u.UIRev.Get(); return u.T("profile.source") })
							})
						})
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
						ui.Show(func() bool {
							u.UIRev.Get()
							return u.AddProfileKind == 0
						}, func() {
							u.shBtnDyn(BtnSecondary, IconFolderOpen, func() string { u.UIRev.Get(); return u.T("core.browse") }).OnClick(func() {
								win := u.Window()
								title := u.T("pick.yaml_prompt")
								go func() {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
										Parent:  win,
										Title:   title,
										Filters: []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yaml", "yml"}}},
									})
									if err == nil && len(paths) > 0 && win != nil && !win.IsDestroyed() {
										win.Update(func() {
											u.AddProfileSource.Set(paths[0])
											if strings.TrimSpace(u.AddProfileName.Peek()) == "" {
												base := filepath.Base(paths[0])
												u.AddProfileName.Set(strings.TrimSuffix(base, filepath.Ext(base)))
											}
										})
									}
								}()
							})
						})
						u.shBtnDyn(BtnPrimary, nil, func() string { u.UIRev.Get(); return u.T("common.add") }).OnClick(func() {
							name := strings.TrimSpace(u.AddProfileName.Peek())
							src := strings.TrimSpace(u.AddProfileSource.Peek())
							if name == "" || src == "" {
								u.App.NotifyErr(u.T("toast.profile_fields_required"))
								u.bumpFast()
							} else if err := config.ValidateProfileName(name); err != nil {
								u.App.NotifyErr(err.Error())
								u.bumpFast()
							} else {
								prof := config.ProfileConfig{Type: config.ProfileLocal, Path: src}
								if u.AddProfileKind == 1 {
									prof = config.ProfileConfig{Type: config.ProfileURL, URL: src}
								}
								if err := prof.Validate(u.App.Paths.BaseDir); err != nil {
									u.App.NotifyErr(err.Error())
									u.bumpFast()
								} else {
									next := u.App.Core.Config()
									next.Profiles[name] = prof
									if next.Core.ActiveProfile == "" {
										next.Core.ActiveProfile = name
									}
									_ = u.App.Core.SaveConfig(next)
									u.App.NotifyOK(u.T("toast.saved_profile", "name", name))
									u.AddProfileName.Set("")
									u.AddProfileSource.Set("")
									u.AddProfileOpen.Set(false)
									u.bumpUI()
									u.bumpFast()
								}
							}
						})
					})
				})
			})

			ui.Divider()

			// Profiles list (subscribes to UIRev only, not FastRev)
			ui.Dynamic(func() {
				u.UIRev.Get()
				cfg := u.App.Core.Config()
				names := cfg.SortedProfileNames()

				if len(names) == 0 {
					emptyState(IconFileCode, u.T("profile.title"), u.T("error.profile_yaml_empty"))
					return
				}

				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					for i, name := range names {
						if i > 0 {
							ui.Divider()
						}
						p := cfg.Profiles[name]
						active := name == cfg.Core.ActiveProfile
						kindIcon := IconFileCode
						kindLabel := u.T("profile.local")
						srcText := p.Path
						if p.Type == config.ProfileURL {
							kindIcon = IconLink
							kindLabel = u.T("profile.url")
							srcText = p.URL
						}
						profileName := name
						ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Icon(kindIcon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Text(profileName).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
									if active {
										u.inlineTag(u.T("profile.active_badge"), s.Palette.Success, s.Palette.Success.Alpha(0.14))
									}
								})
								ui.Text(kindLabel+" · "+srcText).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
							})
							if !active {
								u.shBtn(BtnSecondary, nil, u.T("profile.activate")).OnClick(func() {
									go func() {
										if err := u.App.Core.SwitchProfile(profileName); err != nil {
											u.App.NotifyErr(err.Error())
										} else {
											u.App.NotifyOK(u.T("toast.switched_profile", "name", profileName))
										}
										u.Invalidate()
									}()
								})
							}
							u.iconBtn(IconTrash, u.T("common.delete")).OnClick(func() {
								next := u.App.Core.Config()
								delete(next.Profiles, profileName)
								if next.Core.ActiveProfile == profileName {
									next.Core.ActiveProfile = ""
								}
								_ = u.App.Core.SaveConfig(next)
								u.bumpUI()
							})
						}).Key(i)
					}
				})
			})
		})
	})
}

func (u *AppUI) renderBackendsPage(isCompactMemo *ui.Memo[bool]) {
	ui.ScrollView().
		ScrollbarAxes(false, true).
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(func() s.Color { return u.pal().CanvasBg }),
			s.Dynamic(func() s.Attr {
				if isCompactMemo.Get() {
					return s.Padding(14, 24)
				}
				return s.Padding(20, 24)
			}),
		).
		TrackScroll(u.MainScroll).
		Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("backend.title") }).
							Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

						u.cardBox(func() {
							ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center)).Children(func() {
								ui.Dynamic(func() {
									u.UIRev.Get()
									open := u.AddBackendOpen.Get()
									sectionTitleRow(u.T("backend.title"), func() {
										lbl := u.T("backend.add_btn")
										icon := IconPlus
										v := BtnSecondary
										if open {
											lbl = u.T("common.cancel")
											icon = IconClose
											v = BtnActive
										}
										u.shBtn(v, icon, lbl).OnClick(func() {
											u.AddBackendOpen.Set(!u.AddBackendOpen.Peek())
										})
									})
								})
							})

							// Add Backend drawer (keeps TextInputs mounted!)
							ui.Show(u.AddBackendOpen, func() {
								ui.Divider()
								ui.Column().Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().InspectorBg }), s.Padding(12, 14), s.Gap(8)).Children(func() {
									ui.Show(isCompactMemo, func() {
										ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
											ui.TextInput(u.AddBackendName).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("backend.name") }).Label(func() string { u.UIRev.Get(); return u.T("backend.name") })
											ui.TextInput(u.AddBackendURL).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("backend.url_placeholder") }).Label(func() string { u.UIRev.Get(); return u.T("backend.url") })
											ui.TextInput(u.AddBackendSecret).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("backend.secret") }).Label(func() string { u.UIRev.Get(); return u.T("backend.secret") })
										})
									}, func() {
										ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
											ui.Box().Style(s.Width(160), s.NoShrink(true)).Children(func() {
												ui.TextInput(u.AddBackendName).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("backend.name") }).Label(func() string { u.UIRev.Get(); return u.T("backend.name") })
											})
											ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
												ui.TextInput(u.AddBackendURL).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("backend.url_placeholder") }).Label(func() string { u.UIRev.Get(); return u.T("backend.url") })
											})
											ui.Box().Style(s.Width(160), s.NoShrink(true)).Children(func() {
												ui.TextInput(u.AddBackendSecret).Style(s.Background(s.Palette.Background)).Placeholder(func() string { u.UIRev.Get(); return u.T("backend.secret") }).Label(func() string { u.UIRev.Get(); return u.T("backend.secret") })
											})
										})
									})
									ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
										u.shBtnDyn(BtnPrimary, nil, func() string { u.UIRev.Get(); return u.T("common.add") }).OnClick(func() {
											name := strings.TrimSpace(u.AddBackendName.Peek())
											rawURL := strings.TrimSpace(u.AddBackendURL.Peek())
											sec := strings.TrimSpace(u.AddBackendSecret.Peek())
											go func() {
												if _, err := u.App.Store.CreateBackend(name, rawURL, sec, true); err != nil {
													u.App.NotifyErr(err.Error())
												} else {
													_ = u.App.Collector.ReloadBackends()
													u.App.NotifyOK(u.T("toast.added_backend"))
													u.RefreshBackendsAsync()
													if win := u.Window(); win != nil && !win.IsDestroyed() {
														win.Update(func() {
															u.AddBackendName.Set("")
															u.AddBackendURL.Set("")
															u.AddBackendSecret.Set("")
															u.AddBackendOpen.Set(false)
														})
													}
												}
												u.Invalidate()
											}()
										})
									})
								})
							})

							ui.Divider()

							// Backend list (rebuilds on DataRev/UIRev only; live speed/status subscribe locally to FastRev)
							ui.Dynamic(func() {
								u.DataRev.Get()
								u.UIRev.Get()
								isCompact := isCompactMemo.Get()

								if len(u.backendsCache()) == 0 {
									emptyState(IconServer, u.T("backend.title"), u.T("common.empty_hint"))
									return
								}

								findStatus := func(id int64) (int, bool) {
									for i, st := range u.BackendStatuses {
										if st.BackendID == id {
											return i, true
										}
									}
									return -1, false
								}

								ui.Column().Style(s.Width(s.Fill)).Children(func() {
									for i, b := range u.backendsCache() {
										if i > 0 {
											ui.Divider()
										}
										rec := b
										isSelected := u.SelectedBackendID != nil && *u.SelectedBackendID == rec.ID

										ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
											ui.Box().Style(
												s.Width(6.5),
												s.Height(6.5),
												s.Radius(4),
												s.NoShrink(true),
												s.Background(func() s.Color {
													u.FastRev.Get()
													if idx, ok := findStatus(rec.ID); ok && u.BackendStatuses[idx].Connected {
														return s.Palette.Success
													}
													return u.pal().TextDim
												}),
											)
											ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
												ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
													ui.Text(rec.Name).Style(s.FontSize(theme.TextBase), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
													if rec.IsManaged {
														u.inlineTag(u.T("common.managed_core_badge"), s.Palette.Success, s.Palette.Success.Alpha(0.14))
													}
													ui.Show(func() bool {
														u.FastRev.Get()
														idx, ok := findStatus(rec.ID)
														return ok && u.BackendStatuses[idx].Connected && u.BackendStatuses[idx].Transport != ""
													}, func() {
														ui.Row().
															Style(s.Padding(2, 6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(s.Palette.Surface), s.Radius(theme.RadiusSM)).
															Children(func() {
																ui.Text(func() string {
																	u.FastRev.Get()
																	if idx, ok := findStatus(rec.ID); ok {
																		return strings.ToUpper(u.BackendStatuses[idx].Transport)
																	}
																	return ""
																}).Style(s.FontSize(theme.TextXS), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
															})
													})
												})
												ui.Text(func() string {
													u.FastRev.Get()
													sub := rec.URL
													if idx, ok := findStatus(rec.ID); ok && u.BackendStatuses[idx].MihomoVersion != "" {
														sub += " · " + u.BackendStatuses[idx].MihomoVersion
													}
													return sub
												}).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
											})

											if !isCompact {
												ui.Show(func() bool {
													u.FastRev.Get()
													idx, ok := findStatus(rec.ID)
													return ok && u.BackendStatuses[idx].Connected
												}, func() {
													ui.Column().Style(s.Align(s.End), s.Gap(1), s.NoShrink(true)).Children(func() {
														ui.Text(func() string {
															u.FastRev.Get()
															if idx, ok := findStatus(rec.ID); ok {
																st := u.BackendStatuses[idx]
																return "↓ " + format.FormatSpeed(st.DownloadSpeed) + " ↑ " + format.FormatSpeed(st.UploadSpeed)
															}
															return ""
														}).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true))
														ui.Text(func() string {
															u.FastRev.Get()
															u.UIRev.Get()
															if idx, ok := findStatus(rec.ID); ok {
																return fmt.Sprintf("%d %s", u.BackendStatuses[idx].ActiveConnections, u.T("overview.kpi_active_connections"))
															}
															return ""
														}).Style(s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
													})
												})
											}

											chipLbl := u.T("backend.switch_view")
											chipV := BtnSecondary
											if isSelected {
												chipLbl = u.T("backend.active_view")
												chipV = BtnActive
											}
											u.shBtn(chipV, nil, chipLbl).OnClick(func() {
												if isSelected {
													u.SelectedBackendID = nil
												} else {
													cp := rec.ID
													u.SelectedBackendID = &cp
												}
												u.bumpUI()
												u.TriggerOverviewQuery(true, isCompact)
											})

											if !rec.IsManaged {
												u.iconBtn(IconTrash, u.T("common.delete")).OnClick(func() {
													id := rec.ID
													go func() {
														_ = u.App.Store.DeleteBackend(id)
														_ = u.App.Collector.ReloadBackends()
														u.RefreshBackendsAsync()
														u.Invalidate()
													}()
												})
											}
										}).Key(i)
									}
								})
							})
						})
					})
				})
			})
		})
}
