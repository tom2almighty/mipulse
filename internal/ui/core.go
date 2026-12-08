package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/i18n"
	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/platform"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderCorePage(c *ui.Context, pal theme.Palette, isCompact bool) {
	pad := float32(20)
	if isCompact {
		pad = 14
	}

	ui.Scroll(c).Fill().TrackScroll(&u.MainScroll).Padding(pad, 24).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(820).Gap(20).Children(func() {
				u.renderCoreRuntimeSection(c, pal, isCompact)
				u.renderProfilesSection(c, pal, isCompact)
			})
		})
	})
}

func (u *AppUI) renderCoreRuntimeSection(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	cfg := u.App.Core.Config()
	snap := u.CoreSnap
	loc := u.Locale()

	title := u.T("core.status")
	if snap.Running && snap.Version != "" {
		title += " · " + snap.Version
	}

	pidStr := "-"
	if snap.PID > 0 {
		pidStr = fmt.Sprint(snap.PID)
	}
	epStr := "-"
	if snap.Endpoint != "" {
		epStr = snap.Endpoint
	}
	portStr := mihomo.FormatPort(snap.ProxyPort)

	dotCol := pal.TextDim
	statusLabel := u.T("common.stopped")
	if snap.Running {
		dotCol = t.Success
		statusLabel = u.T("common.running")
	}

	flatSection(c, u.T("nav.local_core"), "", func() {
		// 1. Status summary row
		ui.Row(c).FillWidth().Padding(12, 14).Gap(10).AlignItems(ui.Center).Children(func() {
			statusDot(c, dotCol)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("...")
					inlineTag(c, statusLabel, dotCol, t.Surface)
					if cfg.Core.ActiveProfile != "" {
						inlineTag(c, cfg.Core.ActiveProfile, t.Accent, t.Accent.Alpha(0.12))
					}
				})
				ui.Text(c, fmt.Sprintf("PID %s · %s · Port %s", pidStr, epStr, portStr)).
					FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine().Ellipsis("...")
			})
		})

		ui.Divider(c)

		// 2. System Proxy row
		if snap.Capabilities.SupportsSystemProxy {
			sub := u.T("common.disabled")
			icCol := t.TextMuted
			if snap.ProxyEnabled {
				sub = u.T("common.enabled")
				icCol = t.Success
			}
			ui.Row(c).FillWidth().Padding(10, 14).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconGlobe).Size(15, 15).TextColor(icCol).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, u.T("core.system_proxy")).FontSize(13).FontWeight(500).TextColor(t.Text)
						if cfg.SystemProxy.UseCustom {
							inlineTag(c, u.T("core.sys_proxy_mode_custom"), t.Accent, t.Accent.Alpha(0.12))
						}
					})
					ui.Text(c, sub).FontSize(11).TextColor(t.TextMuted)
				})
				if flatBtn(c, nil, u.T("core.sys_proxy_customize"), u.SysProxyDrawerOpen, false).Clicked() {
					u.SysProxyDrawerOpen = !u.SysProxyDrawerOpen
				}
				on := snap.ProxyEnabled
				if ui.Switch(c, &on).Label(u.T("core.system_proxy")).Changed() {
					go func() {
						res, err := u.App.Core.ToggleSystemProxy()
						if err != nil {
							u.App.NotifyErr(err.Error())
						} else if res {
							u.App.NotifyOK(u.T("toast.proxy_enabled"))
						} else {
							u.App.NotifyOK(u.T("toast.proxy_disabled"))
						}
						u.Invalidate()
					}()
				}
			})

			if u.SysProxyDrawerOpen {
				ui.Divider(c)
				ui.Column(c).FillWidth().Background(t.Surface).Padding(12, 14).Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, u.T("core.sys_proxy_config_title")).FontSize(12).FontWeight(600).TextColor(t.Text)
						ui.Spacer(c)
						if flatSegmented(c, pal, &u.SysProxyUseCustom, u.T("core.sys_proxy_mode_default"), u.T("core.sys_proxy_mode_custom")) {
							if u.SysProxyUseCustom == 0 {
								next := cfg
								next.SystemProxy.UseCustom = false
								go func() {
									if err := u.App.Core.ApplySystemProxyConfig(next.SystemProxy); err != nil {
										u.App.NotifyErr(err.Error())
									} else {
										u.App.NotifyOK(u.T("toast.saved_sys_proxy"))
									}
									u.Invalidate()
								}()
							}
						}
					})

					if u.SysProxyUseCustom == 0 {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, u.T("core.sys_proxy_default_desc")).FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
							_, effPort := u.App.Core.EffectiveProxyHostPort()
							inlineTag(c, fmt.Sprintf("127.0.0.1:%d", effPort), t.Accent, t.Accent.Alpha(0.12))
						})
					} else {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							renderHostPort := func() {
								ui.Field(c, u.T("core.sys_proxy_host"), func() {
									ui.TextInput(c, &u.SysProxyHost).Placeholder(config.DefaultProxyHost)
								})
								ui.Field(c, u.T("core.sys_proxy_port"), func() {
									ui.TextInput(c, &u.SysProxyPort).Placeholder("0")
								})
							}
							if isCompact {
								ui.Column(c).FillWidth().Gap(8).Children(renderHostPort)
							} else {
								ui.Row(c).FillWidth().Gap(10).Children(func() {
									ui.Box(c).Grow(1).MinWidth(0).Children(func() {
										ui.Field(c, u.T("core.sys_proxy_host"), func() {
											ui.TextInput(c, &u.SysProxyHost).Placeholder(config.DefaultProxyHost)
										})
									})
									ui.Box(c).Width(160).Shrink(0).Children(func() {
										ui.Field(c, u.T("core.sys_proxy_port"), func() {
											ui.TextInput(c, &u.SysProxyPort).Placeholder("0")
										})
									})
								})
							}

							ui.Field(c, u.T("core.sys_proxy_bypass"), func() {
								ui.TextInput(c, &u.SysProxyBypass).FillWidth()
							})

							ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
								if ui.Button(c, u.T("core.sys_proxy_reset_default")).Cursor(ui.CursorPointer).Clicked() {
									u.SysProxyUseCustom = 0
									u.SysProxyHost = config.DefaultProxyHost
									u.SysProxyPort = "0"
									u.SysProxyBypass = config.DefaultProxyBypass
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
								}
								if ui.PrimaryButton(c, u.T("common.save")).Cursor(ui.CursorPointer).Clicked() {
									portVal, err := strconv.Atoi(strings.TrimSpace(u.SysProxyPort))
									if err != nil || portVal < 0 || portVal > 65535 {
										u.App.NotifyErr(u.T("error.invalid_proxy_port"))
									} else {
										sp := config.SystemProxyConfig{
											UseCustom: true,
											Host:      strings.TrimSpace(u.SysProxyHost),
											Port:      uint16(portVal),
											Bypass:    u.SysProxyBypass,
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
								}
							})
						})
					}
				})
			}

			ui.Divider(c)
		}

		// 3. TUN Mode row
		tunOn := snap.TunEnabled != nil && *snap.TunEnabled
		tunSub := u.T("common.disabled")
		tunIcon := IconShield
		tunCol := t.TextMuted
		if tunOn {
			tunSub = u.T("common.enabled")
			tunIcon = IconShieldCheck
			tunCol = t.Success
		}
		ui.Row(c).FillWidth().Padding(10, 14).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, tunIcon).Size(15, 15).TextColor(tunCol).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, u.T("core.tun_mode")).FontSize(13).FontWeight(500).TextColor(t.Text)
				ui.Text(c, tunSub).FontSize(11).TextColor(t.TextMuted)
			})
			if snap.Capabilities.SupportsElevateRelaunch && !snap.IsElevated {
				elevBtn := ui.Button(c, u.T("core.restart_as_admin")).
					Tooltip(i18n.TunPrivilegeHint(loc, runtime.GOOS)).
					Cursor(ui.CursorPointer)
				if elevBtn.Clicked() {
					go func() {
						if err := u.App.Core.RelaunchElevated(); err != nil {
							u.App.NotifyErr(err.Error())
							u.Invalidate()
						} else {
							mygo.App.Quit()
						}
					}()
				}
			}
			on := tunOn
			if ui.Switch(c, &on).Label(u.T("core.tun_mode")).Changed() {
				go func() {
					res, err := u.App.Core.ToggleTun()
					if err != nil {
						u.App.NotifyErr(err.Error())
					} else if res {
						u.App.NotifyOK(u.T("toast.tun_enabled"))
					} else {
						u.App.NotifyOK(u.T("toast.tun_disabled"))
					}
					u.Invalidate()
				}()
			}
		})

		ui.Divider(c)

		// 4. Quick Actions row
		ui.Row(c).FillWidth().Padding(10, 14).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			if u.HasWebUI() {
				if flatBtn(c, IconExternalLink, u.T("core.open_webui"), false, false).Clicked() {
					u.OpenExternalWebUI()
				}
			}
			if flatBtn(c, IconFileCode, u.T("core.open_yaml"), false, false).Clicked() {
				u.OpenActiveYAML()
			}

			envBtn := flatBtn(c, IconTerminal, u.T("core.copy_proxy_env"), u.ProxyEnvPopoverOpen, false)
			if envBtn.Clicked() {
				u.ProxyEnvPopoverOpen = !u.ProxyEnvPopoverOpen
			}
			ui.Popover(c, envBtn, &u.ProxyEnvPopoverOpen, func() {
				ui.Column(c).Width(164).Padding(6).Gap(4).Children(func() {
					for _, item := range []struct {
						shell string
						key   string
					}{
						{"powershell", "core.copy_proxy_ps"},
						{"cmd", "core.copy_proxy_cmd"},
						{"bash", "core.copy_proxy_bash"},
					} {
						if u.popoverItemRow(c, nil, u.T(item.key), ui.Color{}, false).Clicked() {
							host, port := u.App.Core.EffectiveProxyHostPort()
							snippet := platform.ProxyEnvSnippet(item.shell, host, port)
							c.WriteClipboard(snippet)
							u.ProxyEnvPopoverOpen = false
							u.App.NotifyOK(u.T("toast.copied_proxy_env", "shell", u.T(item.key)))
						}
					}
				})
			})

			ui.Spacer(c)

			if flatBtn(c, IconSettings, u.T("core.settings_toggle"), u.CoreSettingsOpen, false).Clicked() {
				u.CoreSettingsOpen = !u.CoreSettingsOpen
			}
		})

		// 5. Collapsible Core Settings drawer
		if u.CoreSettingsOpen {
			ui.Divider(c)
			ui.Column(c).FillWidth().Background(t.Surface).Padding(12, 14).Gap(10).Children(func() {
				ui.Text(c, u.T("core.binary_path")).FontSize(12).FontWeight(600).TextColor(t.Text)
				renderPathControls := func() {
					ui.TextInput(c, &u.CorePathInput).Grow(1).MinWidth(0).Placeholder(u.T("core.path_placeholder")).Label(u.T("core.binary_path"))
					if flatBtn(c, IconFolderOpen, u.T("core.browse"), false, false).Clicked() {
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
									u.CorePathInput = paths[0]
								})
							}
						}()
					}
					dirty := strings.TrimSpace(u.CorePathInput) != strings.TrimSpace(cfg.Core.Path)
					saveBtn := ui.Button(c, u.T("common.save")).Disabled(!dirty).Cursor(ui.CursorPointer)
					if dirty {
						saveBtn = ui.PrimaryButton(c, u.T("common.save")).Cursor(ui.CursorPointer)
					}
					if saveBtn.Clicked() && dirty {
						next := cfg
						next.Core.Path = strings.TrimSpace(u.CorePathInput)
						_ = u.App.Core.SaveConfig(next)
						u.App.NotifyOK(u.T("toast.saved_core_path"))
					}
				}
				if isCompact {
					ui.Column(c).FillWidth().Gap(6).Children(renderPathControls)
				} else {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(renderPathControls)
				}

				ui.Divider(c)

				autoStart := cfg.Core.AutoStartCore
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, u.T("core.auto_start")).FontSize(12.5).TextColor(t.Text).Grow(1)
					if ui.Switch(c, &autoStart).Label(u.T("core.auto_start")).Changed() {
						next := cfg
						next.Core.AutoStartCore = autoStart
						_ = u.App.Core.SaveConfig(next)
					}
				})
			})
		}

		// 6. Notices footer
		ui.Divider(c)
		ui.Column(c).FillWidth().Padding(10, 14).Gap(6).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconInfo).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
				ui.Text(c, u.T("core.webui_hint")).FontSize(11).TextColor(t.TextMuted).Grow(1).MinWidth(0)
			})
			if snap.Notice != "" {
				ui.Row(c).FillWidth().Padding(8, 10).Background(t.Warning.Alpha(0.10)).Border(1, t.Warning.Alpha(0.35)).Radius(6).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconAlertTriangle).Size(14, 14).TextColor(t.Warning).Shrink(0)
					ui.Text(c, snap.Notice).FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0)
				})
			}
			if note := i18n.SystemProxyNote(loc, runtime.GOOS, snap.Capabilities.SupportsSystemProxy); note != "" {
				ui.Text(c, note).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}

func (u *AppUI) renderProfilesSection(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	cfg := u.App.Core.Config()
	names := cfg.SortedProfileNames()

	flatSection(c, u.T("profile.title"), "", func() {
		ui.Row(c).FillWidth().Padding(10, 14).AlignItems(ui.Center).Children(func() {
			sectionTitleRow(c, u.T("profile.title"), func() {
				lbl := u.T("profile.add_btn")
				icon := IconPlus
				if u.AddProfileOpen {
					lbl = u.T("common.cancel")
					icon = IconClose
				}
				if flatBtn(c, icon, lbl, u.AddProfileOpen, false).Clicked() {
					u.AddProfileOpen = !u.AddProfileOpen
				}
			})
		})

		if u.AddProfileOpen {
			ui.Divider(c)
			ui.Column(c).FillWidth().Background(t.Surface).Padding(12, 14).Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, u.T("profile.type_label")).FontSize(12).TextColor(t.TextMuted)
					flatSegmented(c, pal, &u.AddProfileKind, u.T("profile.local"), u.T("profile.url"))
				})

				renderFields := func() {
					ui.TextInput(c, &u.AddProfileName).Placeholder(u.T("profile.name")).Label(u.T("profile.name"))
					ui.TextInput(c, &u.AddProfileSource).Placeholder(u.T("profile.source")).Label(u.T("profile.source"))
				}
				if isCompact {
					ui.Column(c).FillWidth().Gap(8).Children(renderFields)
				} else {
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.Box(c).Width(200).Shrink(0).Children(func() {
							ui.TextInput(c, &u.AddProfileName).Placeholder(u.T("profile.name")).Label(u.T("profile.name"))
						})
						ui.Box(c).Grow(1).MinWidth(0).Children(func() {
							ui.TextInput(c, &u.AddProfileSource).Placeholder(u.T("profile.source")).Label(u.T("profile.source"))
						})
					})
				}

				ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
					if u.AddProfileKind == 0 {
						if flatBtn(c, IconFolderOpen, u.T("core.browse"), false, false).Clicked() {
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
										u.AddProfileSource = paths[0]
										if strings.TrimSpace(u.AddProfileName) == "" {
											base := filepath.Base(paths[0])
											u.AddProfileName = strings.TrimSuffix(base, filepath.Ext(base))
										}
									})
								}
							}()
						}
					}
					if ui.PrimaryButton(c, u.T("common.add")).Cursor(ui.CursorPointer).Clicked() {
						name := strings.TrimSpace(u.AddProfileName)
						src := strings.TrimSpace(u.AddProfileSource)
						if name == "" || src == "" {
							u.App.NotifyErr(u.T("toast.profile_fields_required"))
						} else if err := config.ValidateProfileName(name); err != nil {
							u.App.NotifyErr(err.Error())
						} else {
							prof := config.ProfileConfig{Type: config.ProfileLocal, Path: src}
							if u.AddProfileKind == 1 {
								prof = config.ProfileConfig{Type: config.ProfileURL, URL: src}
							}
							if err := prof.Validate(u.App.Paths.BaseDir); err != nil {
								u.App.NotifyErr(err.Error())
							} else {
								next := cfg
								next.Profiles[name] = prof
								if next.Core.ActiveProfile == "" {
									next.Core.ActiveProfile = name
								}
								_ = u.App.Core.SaveConfig(next)
								u.App.NotifyOK(u.T("toast.saved_profile", "name", name))
								u.AddProfileName = ""
								u.AddProfileSource = ""
								u.AddProfileOpen = false
							}
						}
					}
				})
			})
		}

		ui.Divider(c)

		if len(names) == 0 {
			emptyState(c, IconFileCode, u.T("profile.title"), u.T("error.profile_yaml_empty"))
			return
		}

		ui.Column(c).FillWidth().Children(func() {
			for i, name := range names {
				if i > 0 {
					ui.Divider(c)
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
				ui.Row(c).FillWidth().Padding(10, 14).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, kindIcon).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, profileName).FontSize(13).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("...")
							if active {
								inlineTag(c, u.T("profile.active_badge"), t.Success, t.Success.Alpha(0.14))
							}
						})
						ui.Text(c, kindLabel+" · "+srcText).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("...")
					})
					if !active {
						if ui.Button(c, u.T("profile.activate")).Cursor(ui.CursorPointer).Clicked() {
							go func() {
								if err := u.App.Core.SwitchProfile(profileName); err != nil {
									u.App.NotifyErr(err.Error())
								} else {
									u.App.NotifyOK(u.T("toast.switched_profile", "name", profileName))
								}
								u.Invalidate()
							}()
						}
					}
					if iconBtn(c, IconTrash, 28, false, t.Danger, u.T("common.delete")).Clicked() {
						next := cfg
						delete(next.Profiles, profileName)
						if next.Core.ActiveProfile == profileName {
							next.Core.ActiveProfile = ""
						}
						_ = u.App.Core.SaveConfig(next)
					}
				}).Key(i)
			}
		})
	})
}

func (u *AppUI) renderBackendsPage(c *ui.Context, pal theme.Palette, isCompact bool) {
	t := c.Theme()
	pad := float32(20)
	if isCompact {
		pad = 14
	}

	statusByID := make(map[int64]int)
	for i, st := range u.BackendStatuses {
		statusByID[st.BackendID] = i
	}

	ui.Scroll(c).Fill().TrackScroll(&u.MainScroll).Padding(pad, 24).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(820).Gap(16).Children(func() {
				flatSection(c, u.T("backend.title"), "", func() {
					ui.Row(c).FillWidth().Padding(10, 14).AlignItems(ui.Center).Children(func() {
						sectionTitleRow(c, u.T("backend.title"), func() {
							lbl := u.T("backend.add_btn")
							icon := IconPlus
							if u.AddBackendOpen {
								lbl = u.T("common.cancel")
								icon = IconClose
							}
							if flatBtn(c, icon, lbl, u.AddBackendOpen, false).Clicked() {
								u.AddBackendOpen = !u.AddBackendOpen
							}
						})
					})

					if u.AddBackendOpen {
						ui.Divider(c)
						ui.Column(c).FillWidth().Background(t.Surface).Padding(12, 14).Gap(8).Children(func() {
							renderInputs := func() {
								ui.TextInput(c, &u.AddBackendName).Placeholder(u.T("backend.name")).Label(u.T("backend.name"))
								ui.TextInput(c, &u.AddBackendURL).Placeholder(u.T("backend.url_placeholder")).Label(u.T("backend.url"))
								ui.TextInput(c, &u.AddBackendSecret).Placeholder(u.T("backend.secret")).Label(u.T("backend.secret"))
							}
							if isCompact {
								ui.Column(c).FillWidth().Gap(8).Children(renderInputs)
							} else {
								ui.Row(c).FillWidth().Gap(8).Children(func() {
									ui.Box(c).Width(160).Shrink(0).Children(func() {
										ui.TextInput(c, &u.AddBackendName).Placeholder(u.T("backend.name")).Label(u.T("backend.name"))
									})
									ui.Box(c).Grow(1).MinWidth(0).Children(func() {
										ui.TextInput(c, &u.AddBackendURL).Placeholder(u.T("backend.url_placeholder")).Label(u.T("backend.url"))
									})
									ui.Box(c).Width(160).Shrink(0).Children(func() {
										ui.TextInput(c, &u.AddBackendSecret).Placeholder(u.T("backend.secret")).Label(u.T("backend.secret"))
									})
								})
							}
							ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
								if ui.PrimaryButton(c, u.T("common.add")).Cursor(ui.CursorPointer).Clicked() {
									name := strings.TrimSpace(u.AddBackendName)
									rawURL := strings.TrimSpace(u.AddBackendURL)
									sec := strings.TrimSpace(u.AddBackendSecret)
									go func() {
										if _, err := u.App.Store.CreateBackend(name, rawURL, sec, true); err != nil {
											u.App.NotifyErr(err.Error())
										} else {
											_ = u.App.Collector.ReloadBackends()
											u.App.NotifyOK(u.T("toast.added_backend"))
											u.RefreshBackendsAsync()
											if win := u.Window(); win != nil && !win.IsDestroyed() {
												win.Update(func() {
													u.AddBackendName = ""
													u.AddBackendURL = ""
													u.AddBackendSecret = ""
													u.AddBackendOpen = false
												})
											}
										}
										u.Invalidate()
									}()
								}
							})
						})
					}

					ui.Divider(c)

					if len(u.BackendsCache) == 0 {
						emptyState(c, IconServer, u.T("backend.title"), u.T("common.empty_hint"))
						return
					}

					ui.Column(c).FillWidth().Children(func() {
						for i, b := range u.BackendsCache {
							if i > 0 {
								ui.Divider(c)
							}
							rec := b
							idx, hasSt := statusByID[rec.ID]
							connected := hasSt && u.BackendStatuses[idx].Connected
							dotCol := pal.TextDim
							if connected {
								dotCol = t.Success
							}
							sub := rec.URL
							if hasSt && u.BackendStatuses[idx].MihomoVersion != "" {
								sub += " · " + u.BackendStatuses[idx].MihomoVersion
							}
							isSelected := u.SelectedBackendID != nil && *u.SelectedBackendID == rec.ID

							ui.Row(c).FillWidth().Padding(10, 14).Gap(10).AlignItems(ui.Center).Children(func() {
								statusDot(c, dotCol)
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
										ui.Text(c, rec.Name).FontSize(13).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("...")
										if rec.IsManaged {
											inlineTag(c, u.T("common.managed_core_badge"), t.Success, t.Success.Alpha(0.14))
										}
										if connected {
											tr := strings.ToUpper(u.BackendStatuses[idx].Transport)
											inlineTag(c, tr, t.TextMuted, t.Surface)
										}
									})
									ui.Text(c, sub).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("...")
								})

								if !isCompact && connected {
									st := u.BackendStatuses[idx]
									ui.Column(c).AlignItems(ui.End).Gap(1).Shrink(0).Children(func() {
										ui.Text(c, "↓ "+format.FormatSpeed(st.DownloadSpeed)+" ↑ "+format.FormatSpeed(st.UploadSpeed)).
											FontSize(11).FontFeatures("tnum").TextColor(t.Text).NoWrap()
										ui.Text(c, fmt.Sprintf("%d %s", st.ActiveConnections, u.T("overview.kpi_active_connections"))).
											FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted).NoWrap()
									})
								}

								chipLbl := u.T("backend.switch_view")
								if isSelected {
									chipLbl = u.T("backend.active_view")
								}
								if flatBtn(c, nil, chipLbl, isSelected, false).Clicked() {
									if isSelected {
										u.SelectedBackendID = nil
									} else {
										cp := rec.ID
										u.SelectedBackendID = &cp
									}
									u.TriggerOverviewQuery(true, isCompact)
								}

								if !rec.IsManaged {
									if iconBtn(c, IconTrash, 28, false, t.Danger, u.T("common.delete")).Clicked() {
										id := rec.ID
										go func() {
											_ = u.App.Store.DeleteBackend(id)
											_ = u.App.Collector.ReloadBackends()
											u.RefreshBackendsAsync()
											u.Invalidate()
										}()
									}
								}
							}).Key(i)
						}
					})
				})
			})
		})
	})
}
