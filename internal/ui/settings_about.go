package ui

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/theme"
	"github.com/tom2almighty/mipulse/internal/updater"
)

func (u *AppUI) renderSettingsAbout(isCompactMemo *ui.Memo[bool]) {
	ui.Dynamic(func() {
		u.UIRev.Get()
		isCompact := isCompactMemo.Get()
		u.flatSection("", "", func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(44), s.Height(44), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
						ui.Image(IconLogo).Style(s.Width(28), s.Height(28))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text("mipulse").Style(s.FontSize(15), s.FontWeight(600), s.TextColor(s.Palette.Text))
							monoTag("v"+config.AppVersion, s.Palette.Accent, s.Palette.Accent.Alpha(0.12), 0)
						})
						ui.Text(u.T("app.subtitle")).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("..."))
					})
					u.flatBtn(IconExternalLink, u.T("about.open_github"), false, false).OnClick(func() {
						_ = mygo.Shell.OpenExternal("https://github.com/" + updater.RepoSlug)
					})
				})

				ui.Text(u.T("about.description")).Style(s.FontSize(12), s.TextColor(s.Palette.Text))

				renderKV := func(k, v string) {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(k).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						ui.Text(v).Style(s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text))
					})
				}
				if isCompact {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						renderKV(u.T("about.version"), "v"+config.AppVersion)
						renderKV(u.T("about.license"), "AGPL-3.0-only")
						renderKV(u.T("about.tech_stack"), "Go · MyGo · SQLite")
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Gap(24)).Children(func() {
						renderKV(u.T("about.version"), "v"+config.AppVersion)
						renderKV(u.T("about.license"), "AGPL-3.0-only")
						renderKV(u.T("about.tech_stack"), "Go · MyGo · SQLite")
					})
				}
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(func() string { u.UIRev.Get(); return u.T("update.section_title") }).
			Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))

		ui.Column().
			Style(s.Width(s.Fill), s.Background(func() s.Color { return u.pal().CardBg }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(func() float32 { return u.pal().RadiusLG }), s.Overflow(s.Clip)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { u.UIRev.Get(); return u.T("update.auto_check") }).
							Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
						ui.Text(func() string { u.UIRev.Get(); return u.T("update.auto_check_desc") }).
							Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
					ui.Switch(u.AutoCheckUpdatesSwitch, "").
						Label(func() string { u.UIRev.Get(); return u.T("update.auto_check") }).
						OnChange(func() {
							next := u.App.Core.Config()
							next.Ui.AutoCheckUpdates = u.AutoCheckUpdatesSwitch.Peek()
							_ = u.App.Core.SaveConfig(next)
							u.bumpUI()
						})
				})

				ui.Divider()

				ui.Dynamic(func() {
					u.FastRev.Get()
					u.UIRev.Get()
					upd := u.UpdateState
					busy := upd.Phase == updater.PhaseChecking || upd.Phase == updater.PhaseDownloading || upd.Phase == updater.PhaseInstalling

					ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						switch upd.Phase {
						case updater.PhaseChecking:
							ui.Text(u.T("update.checking")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						case updater.PhaseUpToDate:
							inlineTag(u.T("update.up_to_date"), s.Palette.Success, s.Palette.Success.Alpha(0.14))
						case updater.PhaseAvailable:
							ver := ""
							if upd.Release != nil {
								ver = upd.Release.Version
							}
							inlineTag(u.T("update.available_title")+" · v"+ver, s.Palette.Accent, s.Palette.Accent.Alpha(0.14))
						case updater.PhaseDownloading:
							ui.Text(u.T("update.downloading")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
						case updater.PhaseInstalling:
							ui.Text(u.T("update.installing")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
						case updater.PhaseError:
							inlineTag(u.T("update.failed_prefix")+upd.ErrorMessage, s.Palette.Danger, s.Palette.Danger.Alpha(0.14))
						default:
							ui.Text("v"+config.AppVersion).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
						}

						ui.Spacer()

						u.flatBtn(IconRotateCw, u.T("update.check_btn"), false, false).Disabled(busy).OnClick(func() {
							if busy {
								return
							}
							go func() {
								rel, avail, err := u.App.Updater.CheckForUpdates(false)
								switch {
								case err != nil:
									u.App.NotifyErr(err.Error())
								case avail && rel != nil:
									u.App.NotifyOK(u.T("toast.update_available", "version", rel.Version))
								default:
									u.App.NotifyOK(u.T("toast.update_up_to_date", "version", config.AppVersion))
								}
								u.Invalidate()
							}()
						})

						if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
							rel := upd.Release
							if rel.CanSelfUpdate {
								ui.PrimaryButton(u.T("update.install_btn")).Style(s.Cursor(s.CursorPointer)).OnClick(func() {
									go func() {
										if err := u.App.Updater.DownloadAndInstall(); err != nil {
											u.App.NotifyErr(err.Error())
											u.Invalidate()
										}
									}()
								})
							}
							u.flatBtn(IconExternalLink, u.T("update.open_release_btn"), false, false).OnClick(func() {
								target := rel.HTMLURL
								if target == "" {
									target = updater.ReleasesPageURL
								}
								_ = mygo.Shell.OpenExternal(target)
							})
						}
					})

					if upd.Phase == updater.PhaseDownloading {
						frac := -1.0
						progText := format.FormatBytes(upd.Downloaded)
						if upd.Total > 0 {
							frac = float64(upd.Downloaded) / float64(upd.Total)
							progText += " / " + format.FormatBytes(upd.Total)
						}
						ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 14), s.Gap(4)).Children(func() {
							ui.Text(progText).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted))
							ui.ProgressBar(frac).Style(s.Width(s.Fill), s.Height(6))
						})
					}

					if upd.Phase == updater.PhaseAvailable && upd.Release != nil {
						if !upd.Release.CanSelfUpdate {
							ui.Text(u.T("update.manual_hint")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning), s.Padding(0, 14, 10, 14))
						}
						if body := truncateReleaseNotes(upd.Release.Body); body != "" {
							ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 14, 14)).Children(func() {
								ui.Box().Style(s.Width(s.Fill), s.Padding(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).Children(func() {
									ui.Text(body).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
							})
						}
					}
				})
			})
	})
}

func truncateReleaseNotes(raw string) string {
	var lines []string
	for ln := range strings.SplitSeq(raw, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			lines = append(lines, t)
			if len(lines) >= 10 {
				break
			}
		}
	}
	joined := strings.Join(lines, "\n")
	if len(joined) > 600 {
		return joined[:600] + "..."
	}
	return joined
}
