package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/theme"
)

// TabItem defines a single tab or segmented entry with an optional tabular count badge.
type TabItem struct {
	Label string
	Badge string
}

// BtnVariant enumerates the unified button styles built on native MyGo buttons.
type BtnVariant uint8

const (
	BtnSecondary BtnVariant = iota
	BtnPrimary
	BtnActive
	BtnGhost
	BtnDanger
)

var (
	btnActiveStyle = s.Of(
		s.Background(s.Palette.Accent.Alpha(0.12)),
		s.BorderColor(s.Palette.Accent.Alpha(0.42)),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		s.Pressed(s.Background(s.Palette.Accent.Alpha(0.24))),
	)
	btnGhostStyle = s.Of(
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	btnDangerStyle = s.Of(
		s.Background(s.Palette.Danger.Alpha(0.10)),
		s.BorderColor(s.Palette.Danger.Alpha(0.30)),
		s.TextColor(s.Palette.Danger),
		s.Hover(s.Background(s.Palette.Danger.Alpha(0.16))),
		s.Pressed(s.Background(s.Palette.Danger.Alpha(0.22))),
	)
	iconBtnBaseStyle = s.Of(
		s.Padding(6),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	iconBtnCompactStyle = s.Of(
		s.Padding(4),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	tabBadgeActiveBg   = s.Background(s.Palette.Accent.Alpha(0.14))
	tabBadgeActiveText = s.TextColor(s.Palette.Accent)
	segBadgeActiveText = s.TextColor(s.Palette.Accent)
	segThumbBg         = s.LightDark(s.Palette.Background, s.Palette.SurfacePressed)
)

// cardBox renders a macOS System Settings style inset-grouped card container.
func (u *AppUI) cardBox(fn func()) {
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Radius(theme.RadiusLG),
			s.Overflow(s.Clip),
		).
		Children(fn)
}

func (u *AppUI) flatSection(title string, fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		if title != "" {
			ui.Text(title).Style(
				s.FontSize(theme.TextSM),
				s.FontWeight(s.Semibold),
				s.TextColor(s.Palette.TextMuted),
				s.Padding(0, 4),
			)
		}
		u.cardBox(fn)
	})
}

func sectionTitleRow(title string, trailing func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(
			s.FontWeight(s.Semibold),
			s.TextColor(s.Palette.Text),
			s.SingleLine(true),
			s.Ellipsis("..."),
		)
		ui.Spacer()
		if trailing != nil {
			trailing()
		}
	})
}

func hasBadges(items []TabItem) bool {
	for _, it := range items {
		if it.Badge != "" {
			return true
		}
	}
	return false
}

// shTabs uses MyGo's native ui.Tabs when badge-free and non-scrolling, or
// ui.TabsBase with matching underline styling when badges or horizontal scroll are needed.
func (u *AppUI) shTabs(selected *ui.Signal[int], scrollable bool, onSelect func(int), items ...TabItem) {
	if len(items) == 0 {
		return
	}
	if !scrollable && !hasBadges(items) {
		labels := make([]string, len(items))
		for i, it := range items {
			labels[i] = it.Label
		}
		ch := ui.Tabs(selected, labels...)
		ch.Style(
			s.Width(s.Fill),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.Palette.Border),
			s.Cursor(s.CursorPointer),
		)
		for i := range items {
			ch.Choice(i).Style(s.Cursor(s.CursorPointer))
		}
		if onSelect != nil {
			ch.OnChange(func() { onSelect(selected.Peek()) })
		}
		return
	}

	tabs := ui.TabsBase(selected)
	barAttrs := []s.Attr{
		s.Width(s.Fill),
		s.Gap(2),
		s.Align(s.Stretch),
		s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	}
	if scrollable {
		barAttrs = append(barAttrs, s.Overflow(s.ScrollX))
	}
	tabs.List.Style(barAttrs...)
	if scrollable {
		tabs.List.Scrollbars(false)
	}
	if onSelect != nil {
		tabs.List.OnChange(func() { onSelect(selected.Peek()) })
	}

	tabs.List.Children(func() {
		for i, item := range items {
			idx := i
			curItem := item
			isActive := func() bool { return selected.Get() == idx }

			btn := tabs.Tab().
				Label(curItem.Label).
				Key(idx).
				Style(
					s.Padding(2, 2, 4, 2),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
					s.Cursor(s.CursorPointer),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.TextColor(s.Palette.Text)),
					s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)),
				)

			btn.Draw(func(painter *ui.Painter, r ui.Rect) {
				if selected.Peek() == idx && r.W > 12 {
					painter.Fill(ui.Rect{X: r.X + 8, Y: r.Y + r.H - 2, W: r.W - 16, H: 2}, s.Palette.Accent, 1)
				}
			})
			ui.Effect(func() {
				_ = selected.Get()
				btn.Repaint()
			})

			btn.Children(func() {
				ui.Row().
					Style(
						s.Padding(4, 10),
						s.Gap(6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Radius(theme.Radius),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						s.Pressed(s.Background(s.Palette.SurfacePressed)),
					).
					Children(func() {
						ui.Text(curItem.Label).Style(
							s.FontSize(theme.TextSM),
							s.FontWeight(s.Medium),
							s.NoWrap(true),
							s.When(isActive, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)),
						)
						if curItem.Badge != "" {
							ui.Row().
								Style(
									s.Padding(1, 5),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Radius(theme.RadiusSM),
									s.NoShrink(true),
									s.Background(s.Palette.Surface),
									s.When(isActive, tabBadgeActiveBg),
								).
								Children(func() {
									ui.Text(curItem.Badge).Style(
										s.FontSize(theme.TextXS),
										s.FontWeight(s.Semibold),
										s.FontFeatures("tnum"),
										s.NoWrap(true),
										s.TextColor(s.Palette.TextMuted),
										s.When(isActive, tabBadgeActiveText),
									)
								})
						}
					})
			})
		}
	})
}

// shSegmented delegates directly to MyGo's native ui.Segmented control.
func (u *AppUI) shSegmented(selected *ui.Signal[int], onSelect func(int), labels ...string) {
	if len(labels) == 0 {
		return
	}
	ch := ui.Segmented(selected, labels...)
	for i := range labels {
		ch.Choice(i).Style(s.Cursor(s.CursorPointer))
	}
	if onSelect != nil {
		ch.OnChange(func() { onSelect(selected.Peek()) })
	}
}

// shSegmentedItems uses native ui.Segmented when no badges are present, or
// ui.SegmentedBase styled identically to native Segmented when count badges are shown.
func (u *AppUI) shSegmentedItems(selected *ui.Signal[int], onSelect func(int), items ...TabItem) {
	if len(items) == 0 {
		return
	}
	if !hasBadges(items) {
		labels := make([]string, len(items))
		for i, it := range items {
			labels[i] = it.Label
		}
		u.shSegmented(selected, onSelect, labels...)
		return
	}

	seg := ui.SegmentedBase(selected)
	seg.Group.Style(
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(theme.Radius),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Center),
		s.NoShrink(true),
	)
	if onSelect != nil {
		seg.Group.OnChange(func() { onSelect(selected.Peek()) })
	}

	seg.Group.Children(func() {
		for i, it := range items {
			idx := i
			item := it
			isActive := func() bool { return selected.Get() == idx }

			btn := seg.Segment().
				Label(item.Label).
				Key(idx).
				Style(
					s.Padding(3, 9),
					s.Radius(theme.RadiusSM),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
					s.Pressed(s.Background(s.Palette.SurfacePressed)),
					s.Checked(
						s.Background(segThumbBg),
						s.Shadow(theme.ShadowSM),
						s.TextColor(s.Palette.Text),
						s.FontWeight(s.Semibold),
					),
				)

			btn.Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Text(item.Label).Style(
						s.FontSize(theme.TextSM),
						s.FontWeight(s.Medium),
						s.NoWrap(true),
						s.When(isActive, s.FontWeight(s.Semibold)),
					)
					if item.Badge != "" {
						ui.Text(item.Badge).Style(
							s.FontSize(theme.TextXS),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.NoWrap(true),
							s.TextColor(s.Palette.TextMuted),
							s.When(isActive, segBadgeActiveText),
						)
					}
				})
			})
		}
	})
}

func (u *AppUI) flatSegmented(selected int, onSelect func(int), labels ...string) {
	sig := ui.NewSignal(selected)
	u.shSegmented(sig, onSelect, labels...)
}

// shBtn creates a unified native MyGo button.
func (u *AppUI) shBtn(variant BtnVariant, svg *ui.SVG, label string) ui.Element {
	return u.buildShBtn(variant, svg, label, nil)
}

// shBtnDyn creates a unified native MyGo button with a reactive label.
func (u *AppUI) shBtnDyn(variant BtnVariant, svg *ui.SVG, label func() string) ui.Element {
	return u.buildShBtn(variant, svg, "", label)
}

func (u *AppUI) buildShBtn(variant BtnVariant, svg *ui.SVG, staticLabel string, dynLabel func() string) ui.Element {
	var b ui.Element
	switch variant {
	case BtnPrimary:
		b = ui.PrimaryButton("").Style(s.Cursor(s.CursorPointer))
	case BtnDanger:
		b = ui.Button("").Style(s.Cursor(s.CursorPointer), btnDangerStyle)
	case BtnActive:
		b = ui.Button("").Style(s.Cursor(s.CursorPointer), btnActiveStyle).Checked(true)
	case BtnGhost:
		b = ui.Button("").Style(s.Cursor(s.CursorPointer), btnGhostStyle)
	default: // BtnSecondary
		b = ui.Button("").Style(s.Cursor(s.CursorPointer))
	}

	b.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			if svg != nil {
				ui.Icon(svg).Style(s.Width(14), s.Height(14), s.NoShrink(true))
			}
			switch {
			case dynLabel != nil:
				ui.Text(dynLabel).Style(s.FontWeight(s.Medium), s.NoWrap(true))
			case staticLabel != "":
				ui.Text(staticLabel).Style(s.FontWeight(s.Medium), s.NoWrap(true))
			}
		})
	})
	return b
}

// iconBtn returns a native-height ghost icon button aligned with standard toolbar buttons.
func (u *AppUI) iconBtn(svg *ui.SVG, tooltip string) ui.Element {
	b := ui.Button("").Style(iconBtnBaseStyle)
	if tooltip != "" {
		b.Tooltip(tooltip)
	}
	b.Children(func() {
		ui.Icon(svg).Style(s.Width(15), s.Height(15), s.NoShrink(true))
	})
	return b
}

// iconBtnCompact returns a tighter ghost icon button for dense table rows and inspector headers.
func (u *AppUI) iconBtnCompact(svg *ui.SVG, tooltip string) ui.Element {
	b := ui.Button("").Style(iconBtnCompactStyle)
	if tooltip != "" {
		b.Tooltip(tooltip)
	}
	b.Children(func() {
		ui.Icon(svg).Style(s.Width(13), s.Height(13), s.NoShrink(true))
	})
	return b
}

// shPopover wraps MyGo's native ui.Popover.
func (u *AppUI) shPopover(trigger ui.Element, open *ui.Signal[bool], fn func()) {
	ui.Popover(trigger, open, func(panel ui.Element) {
		panel.Style(s.Padding(0), s.Overflow(s.Clip))
		fn()
	})
}

// shDialog wraps MyGo's native ui.Dialog with responsive width/height clamping.
func (u *AppUI) shDialog(open *ui.Signal[bool], sizeReader ui.Reader[ui.Size], maxW float32, fn func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				sz := sizeReader.Get()
				availW := sz.Width - 48
				if availW < 280 {
					availW = 280
				}
				w := min(maxW, availW)
				maxH := sz.Height - 64
				if maxH < 240 {
					maxH = 240
				}
				return s.Of(s.Width(w), s.MaxHeight(maxH))
			}),
		)
		fn()
	})
}

func (u *AppUI) inlineTag(label string, fg, bg s.Color) {
	ui.Row().
		Style(
			s.Padding(2, 6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Background(bg),
			s.Radius(theme.RadiusSM),
		).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(theme.TextXS),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(fg),
				s.NoWrap(true),
			)
		})
}

func (u *AppUI) monoTag(label string, fg, bg s.Color, maxW float32) ui.Element {
	attrs := []s.Attr{
		s.Padding(2, 6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Background(bg),
		s.Radius(theme.RadiusSM),
		s.Overflow(s.Clip),
	}
	if maxW > 0 {
		attrs = append(attrs, s.MaxWidth(maxW))
	}
	return ui.Row().
		Tooltip(label).
		Style(attrs...).
		Children(func() {
			ui.Text(label).Style(
				s.Font(theme.MonoFont),
				s.FontSize(theme.TextXS),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(fg),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
		})
}

func (u *AppUI) inlineTagMax(label string, fg, bg s.Color, maxW float32) ui.Element {
	return ui.Row().
		Tooltip(label).
		Style(
			s.MaxWidth(maxW),
			s.Padding(2, 6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Background(bg),
			s.Radius(theme.RadiusSM),
			s.Overflow(s.Clip),
		).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(theme.TextXS),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(fg),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
		})
}

func statusDot(color s.Color) {
	ui.Box().Style(s.Width(6.5), s.Height(6.5), s.Radius(4), s.Background(color), s.NoShrink(true))
}

func settingRow(label, desc string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(theme.Space4)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label).Style(
				s.FontWeight(s.Medium),
				s.TextColor(s.Palette.Text),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(theme.TextXS), s.TextColor(s.Palette.TextMuted))
			}
		})
		if control != nil {
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(theme.Space2)).Children(control)
		}
	})
}

func emptyState(icon *ui.SVG, title, subtitle string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(32, 16), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Space2)).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.TextMuted.Alpha(0.50)), s.NoShrink(true))
		}
		ui.Text(title).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(theme.TextSM), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		}
	})
}

func proportionalRow(
	rank int,
	label string,
	valueText string,
	pctText string,
	share float32,
	barColor s.Color,
	active bool,
) ui.Element {
	attrs := []s.Attr{
		s.Width(s.Fill),
		s.Height(32),
		s.Radius(theme.Radius),
		s.Cursor(s.CursorPointer),
	}
	if active {
		attrs = append(attrs, s.Background(s.Palette.Accent.Alpha(0.12)))
	} else {
		attrs = append(attrs,
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		)
	}
	row := ui.ButtonBase().Style(attrs...)

	row.Draw(func(painter *ui.Painter, r ui.Rect) {
		if share > 0 {
			clamped := min(share, 1)
			fillW := r.W * clamped
			if fillW > 2 {
				alpha := float32(0.09)
				if active {
					alpha = 0.16
				}
				painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, barColor.Alpha(alpha), theme.Radius)
			}
		}
		if active {
			painter.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 6, W: 2.5, H: r.H - 12}, s.Palette.Accent, 1)
		}
	})

	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 10), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
			if rank > 0 {
				ui.Textf("%d", rank).Style(s.Width(20), s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			lblStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("...")}
			if active {
				lblStyle = append(lblStyle, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
			} else {
				lblStyle = append(lblStyle, s.TextColor(s.Palette.Text))
			}
			ui.Text(label).Style(lblStyle...)
			ui.Text(valueText).Style(s.FontSize(theme.TextSM), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true), s.NoShrink(true))
			if pctText != "" {
				ui.Text(pctText).Style(s.Width(42), s.FontSize(theme.TextXS), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
			}
		})
	})
	return row
}

func ratioBar(pal theme.Palette, down, up int64, height float32) {
	total := down + up
	var downFrac float32
	if total > 0 {
		downFrac = float32(down) / float32(total)
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(height)).Draw(func(painter *ui.Painter, r ui.Rect) {
		rad := r.H / 2
		painter.Fill(r, s.Palette.Border, rad)
		if total <= 0 {
			return
		}
		painter.Clip(r, rad, func() {
			dw := r.W * downFrac
			if dw > 0 {
				painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: dw, H: r.H}, pal.Down, 0)
			}
			if dw < r.W {
				painter.Fill(ui.Rect{X: r.X + dw, Y: r.Y, W: r.W - dw, H: r.H}, pal.Up, 0)
			}
		})
	})
}

// searchInputWithClear renders a mounted native TextInput paired with an inline clear button.
func (u *AppUI) searchInputWithClear(sig *ui.Signal[string], placeholder func() string, width func() s.Length, onClear func()) ui.Element {
	var inputEl ui.Element
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		inputEl = ui.TextInput(sig).
			Placeholder(placeholder).
			Style(s.Width(width)).
			Label(placeholder)

		ui.Show(func() bool {
			return strings.TrimSpace(sig.Get()) != ""
		}, func() {
			btn := u.iconBtnCompact(IconClose, u.T("match.clear_filter"))
			btn.OnClick(func() {
				sig.Set("")
				if onClear != nil {
					onClear()
				}
				inputEl.Focus()
			})
		})
	})
	return inputEl
}

// activeFilterChip renders a compact removable filter pill.
func (u *AppUI) activeFilterChip(label string, onClear func()) {
	btn := ui.Button("").
		Tooltip(u.T("match.clear_filter")).
		Style(
			s.Padding(2, 7),
			s.Cursor(s.CursorPointer),
			btnActiveStyle,
		)
	btn.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(label).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontWeight(s.Medium), s.NoWrap(true))
			ui.Icon(IconClose).Style(s.Width(11), s.Height(11), s.NoShrink(true))
		})
	})
	btn.OnClick(onClear)
}
