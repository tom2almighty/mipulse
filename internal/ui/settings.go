package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func (u *AppUI) renderSettingsPage(palMemo *ui.Memo[theme.Palette], sizeReader ui.Reader[ui.Size], isCompactMemo *ui.Memo[bool]) {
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
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(18)).Children(func() {
					ui.DynamicOn(u.Locale, func(_ string) {
						u.shTabs(u.SettingsSubTabSig, false, func(idx int) {
							u.SettingsSubTab = idx
							if idx == 2 {
								u.RefreshStorageStatsAsync()
								u.RefreshBackendsAsync()
							}
						},
							TabItem{Label: u.T("settings.tab_general")},
							TabItem{Label: u.T("settings.tab_appearance")},
							TabItem{Label: u.T("settings.tab_storage")},
							TabItem{Label: u.T("settings.tab_about")},
						)
					})

					ui.DynamicOn(u.SettingsSubTabSig.Get, func(subTab int) {
						switch subTab {
						case 0:
							u.renderSettingsGeneral()
						case 1:
							u.renderSettingsAppearance(palMemo, sizeReader, isCompactMemo)
						case 2:
							u.renderSettingsStorage(sizeReader, isCompactMemo)
						default:
							u.renderSettingsAbout(isCompactMemo)
						}
					})
				})
			})
		})
}
