package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func flatSection(title, footer string, fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))
		}
		ui.Column().
			Style(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6)).
			Children(fn)
		if footer != "" {
			ui.Text(footer).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2))
		}
	})
}

func sectionTitleRow(title string, trailing func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
		ui.Spacer()
		if trailing != nil {
			trailing()
		}
	})
}

func flatTabs(selected int, onSelect func(int), labels ...string) {
	bar := ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Gap(4), s.Align(s.Center), s.NoShrink(true))
	bar.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.Palette.Border, 0)
	})
	bar.Children(func() {
		for i, lbl := range labels {
			idx := i
			active := selected == idx
			fg := s.Palette.TextMuted
			fw := s.Weight(500)
			if active {
				fg = s.Palette.Text
				fw = s.Weight(600)
			}
			attrs := []s.Attr{
				s.Height(34),
				s.Padding(0, 12),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Radius(5),
				s.Cursor(s.CursorPointer),
				s.TextColor(fg),
			}
			if !active {
				attrs = append(attrs, s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.65)), s.TextColor(s.Palette.Text)))
			}
			btn := ui.ButtonBase().Style(attrs...).Key(idx)
			if active {
				btn.Draw(func(painter *ui.Painter, r ui.Rect) {
					if r.W > 12 {
						painter.Fill(ui.Rect{X: r.X + 6, Y: r.Y + r.H - 2, W: r.W - 12, H: 2}, s.Palette.Accent, 1)
					}
				})
			}
			btn.Children(func() {
				ui.Text(lbl).Style(s.FontSize(12.5), s.FontWeight(fw), s.NoWrap(true))
			})
			btn.OnClick(func() {
				if !active && onSelect != nil {
					onSelect(idx)
				}
			})
		}
	})
}

func flatSegmented(pal theme.Palette, selected int, onSelect func(int), labels ...string) {
	ui.Row().
		Style(
			s.Height(28),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border.Alpha(0.75)),
			s.Radius(7),
			s.Padding(2.5),
			s.Gap(2),
			s.Align(s.Center),
			s.NoShrink(true),
		).
		Children(func() {
			for i, lbl := range labels {
				idx := i
				active := selected == idx
				fg := s.Palette.TextMuted
				fw := s.Weight(500)
				attrs := []s.Attr{
					s.Height(23),
					s.Padding(0, 10),
					s.Radius(5),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				}
				if active {
					fg = s.Palette.Text
					fw = s.Weight(600)
					attrs = append(attrs,
						s.Background(pal.SegmentThumb),
						s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.12)}),
					)
				} else {
					attrs = append(attrs,
						s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.7)), s.TextColor(s.Palette.Text)),
					)
				}
				attrs = append(attrs, s.TextColor(fg))

				btn := ui.ButtonBase().Style(attrs...).Key(idx)
				btn.Children(func() {
					ui.Text(lbl).Style(s.FontSize(11.5), s.FontWeight(fw), s.NoWrap(true))
				})
				btn.OnClick(func() {
					if !active && onSelect != nil {
						onSelect(idx)
					}
				})
			}
		})
}

func flatBtn(svg *ui.SVG, label string, active, danger bool) ui.Element {
	base, hover, pressed, border, fg := s.Palette.Surface, s.Palette.SurfaceHover, s.Palette.SurfacePressed, s.Palette.Border, s.Palette.Text
	if danger {
		base = s.Palette.Danger.Alpha(0.10)
		hover = s.Palette.Danger.Alpha(0.18)
		pressed = s.Palette.Danger.Alpha(0.24)
		border = s.Palette.Danger.Alpha(0.35)
		fg = s.Palette.Danger
	} else if active {
		base = s.Palette.Accent.Alpha(0.12)
		hover = s.Palette.Accent.Alpha(0.18)
		pressed = s.Palette.Accent.Alpha(0.24)
		border = s.Palette.Accent.Alpha(0.45)
		fg = s.Palette.Accent
	}

	b := ui.ButtonBase().
		Style(
			s.Height(28),
			s.Padding(0, 10),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Background(base),
			s.Hover(s.Background(hover)),
			s.Pressed(s.Background(pressed)),
			s.BorderWidth(1),
			s.BorderColor(border),
			s.Radius(6),
		)

	if active {
		b.Checked(true)
	}

	b.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			if svg != nil {
				ui.Icon(svg).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
			}
			if label != "" {
				ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
			}
		})
	})
	return b
}

func iconBtn(svg *ui.SVG, size float32, active bool, activeColor s.Color, tooltip string) ui.Element {
	base, hover, pressed, border, fg := s.Transparent, s.Palette.SurfaceHover, s.Palette.SurfacePressed, s.Transparent, s.Palette.TextMuted
	if active {
		base = activeColor.Alpha(0.12)
		hover = activeColor.Alpha(0.18)
		pressed = activeColor.Alpha(0.24)
		border = activeColor.Alpha(0.40)
		fg = activeColor
	}

	b := ui.ButtonBase().
		Style(
			s.Width(size),
			s.Height(size),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Background(base),
			s.Hover(s.Background(hover)),
			s.Pressed(s.Background(pressed)),
			s.BorderWidth(1),
			s.BorderColor(border),
			s.Radius(6),
		)

	if tooltip != "" {
		b.Tooltip(tooltip)
	}
	if active {
		b.Checked(true)
	}

	b.Children(func() {
		ui.Icon(svg).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
	})
	return b
}

func inlineTag(label string, fg, bg s.Color) ui.Element {
	return ui.Row().
		Style(s.Height(19), s.Padding(0, 6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(bg), s.Radius(4)).
		Children(func() {
			ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(fg), s.NoWrap(true))
		})
}

func statusDot(color s.Color) ui.Element {
	return ui.Box().Style(s.Width(6.5), s.Height(6.5), s.Radius(4), s.Background(color), s.NoShrink(true))
}

func settingRow(label, desc string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("..."))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
		})
		if control != nil {
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(control)
		}
	})
}

func emptyState(icon *ui.SVG, title, subtitle string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(32, 16), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.TextMuted.Alpha(0.50)), s.NoShrink(true))
		}
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(s.Palette.Text))
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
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
		s.Radius(6),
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
			clamped := share
			if clamped > 1 {
				clamped = 1
			}
			fillW := r.W * clamped
			if fillW > 2 {
				alpha := float32(0.09)
				if active {
					alpha = 0.16
				}
				painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, barColor.Alpha(alpha), 6)
			}
		}
		if active {
			painter.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 6, W: 2.5, H: r.H - 12}, s.Palette.Accent, 1)
		}
	})

	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
			if rank > 0 {
				ui.Textf("%d", rank).Style(s.Width(20), s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			lblStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.SingleLine(true), s.Ellipsis("...")}
			if active {
				lblStyle = append(lblStyle, s.FontWeight(600), s.TextColor(s.Palette.Accent))
			} else {
				lblStyle = append(lblStyle, s.TextColor(s.Palette.Text))
			}
			ui.Text(label).Style(lblStyle...)
			ui.Text(valueText).Style(s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true), s.NoShrink(true))
			if pctText != "" {
				ui.Text(pctText).Style(s.Width(42), s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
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
