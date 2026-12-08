package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func flatSection(c *ui.Context, title, footer string, fn func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(t.TextMuted).Padding(0, 2)
		}
		ui.Column(c).
			FillWidth().
			Background(t.Background).
			Border(1, t.Border).
			Radius(6).
			Children(fn)
		if footer != "" {
			ui.Text(c, footer).FontSize(11).TextColor(t.TextMuted).Padding(0, 2)
		}
	})
}

func sectionTitleRow(c *ui.Context, title string, trailing func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("...")
		ui.Spacer(c)
		if trailing != nil {
			trailing()
		}
	})
}

func flatTabs(c *ui.Context, selected *int, labels ...string) bool {
	t := c.Theme()
	changed := false
	bar := ui.Row(c).FillWidth().Height(34).Gap(4).AlignItems(ui.Center).Shrink(0)
	bar.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, t.Border, 0)
	})
	bar.Children(func() {
		for i, lbl := range labels {
			active := *selected == i
			btn := ui.ButtonBase(c).
				Height(34).
				Padding(0, 12).
				Center().
				Cursor(ui.CursorPointer).
				Key(i)

			btn.Draw(func(painter *ui.Painter, r ui.Rect) {
				if btn.Hovered() && !active {
					painter.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 4, W: r.W - 4, H: r.H - 9}, t.SurfaceHover.Alpha(0.65), 5)
				}
				if active && r.W > 12 {
					painter.Fill(ui.Rect{X: r.X + 6, Y: r.Y + r.H - 2, W: r.W - 12, H: 2}, t.Accent, 1)
				}
			})

			fg := t.TextMuted
			fw := 500
			if active {
				fg = t.Text
				fw = 600
			} else if btn.Hovered() {
				fg = t.Text
			}
			btn.Children(func() {
				ui.Text(c, lbl).FontSize(12.5).FontWeight(fw).TextColor(fg).NoWrap()
			})
			if btn.Clicked() && !active {
				*selected = i
				changed = true
			}
		}
	})
	return changed
}

func flatSegmented(c *ui.Context, pal theme.Palette, selected *int, labels ...string) bool {
	t := c.Theme()
	changed := false
	ui.Row(c).
		Height(28).
		Background(t.Surface).
		Border(1, t.Border.Alpha(0.75)).
		Radius(7).
		Padding(2.5).
		Gap(2).
		AlignItems(ui.Center).
		Shrink(0).
		Children(func() {
			for i, lbl := range labels {
				active := *selected == i
				btn := ui.ButtonBase(c).
					Height(23).
					Padding(0, 10).
					Radius(5).
					Center().
					Cursor(ui.CursorPointer).
					Key(i)

				if active {
					btn.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12))
				}
				btn.Draw(func(painter *ui.Painter, r ui.Rect) {
					if active {
						painter.Fill(r, pal.SegmentThumb, 5)
					} else if btn.Hovered() {
						painter.Fill(r, t.SurfaceHover.Alpha(0.7), 5)
					}
				})

				fg := t.TextMuted
				fw := 500
				if active {
					fg = t.Text
					fw = 600
				} else if btn.Hovered() {
					fg = t.Text
				}
				btn.Children(func() {
					ui.Text(c, lbl).FontSize(11.5).FontWeight(fw).TextColor(fg).NoWrap()
				})
				if btn.Clicked() && !active {
					*selected = i
					changed = true
				}
			}
		})
	return changed
}

func flatBtn(c *ui.Context, svg *ui.SVG, label string, active, danger bool) ui.Element {
	t := c.Theme()
	base, hover, pressed, border, fg := t.Surface, t.SurfaceHover, t.SurfacePressed, t.Border, t.Text
	if danger {
		base = t.Danger.Alpha(0.10)
		hover = t.Danger.Alpha(0.18)
		pressed = t.Danger.Alpha(0.24)
		border = t.Danger.Alpha(0.35)
		fg = t.Danger
	} else if active {
		base = t.Accent.Alpha(0.12)
		hover = t.Accent.Alpha(0.18)
		pressed = t.Accent.Alpha(0.24)
		border = t.Accent.Alpha(0.45)
		fg = t.Accent
	}

	b := ui.ButtonBase(c).
		Height(28).
		Padding(0, 10).
		Center().
		Shrink(0).
		Cursor(ui.CursorPointer).
		Border(1, border).
		Radius(6)

	b.Draw(func(painter *ui.Painter, r ui.Rect) {
		bg := base
		if b.Pressed() {
			bg = pressed
		} else if b.Hovered() {
			bg = hover
		}
		painter.Fill(r, bg, 6)
	})

	if active {
		b.Checked(true)
	}

	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if svg != nil {
				ui.Icon(c, svg).Size(14, 14).TextColor(fg).Shrink(0)
			}
			if label != "" {
				ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).NoWrap()
			}
		})
	})
	return b
}

func iconBtn(c *ui.Context, svg *ui.SVG, size float32, active bool, activeColor ui.Color, tooltip string) ui.Element {
	t := c.Theme()
	base, hover, pressed, border, fg := ui.Transparent, t.SurfaceHover, t.SurfacePressed, ui.Transparent, t.TextMuted
	if active {
		base = activeColor.Alpha(0.12)
		hover = activeColor.Alpha(0.18)
		pressed = activeColor.Alpha(0.24)
		border = activeColor.Alpha(0.40)
		fg = activeColor
	}

	b := ui.ButtonBase(c).
		Size(size, size).
		Center().
		Shrink(0).
		Cursor(ui.CursorPointer).
		Border(1, border).
		Radius(6)

	b.Draw(func(painter *ui.Painter, r ui.Rect) {
		bg := base
		if b.Pressed() {
			bg = pressed
		} else if b.Hovered() {
			bg = hover
		}
		if bg.A > 0 {
			painter.Fill(r, bg, 6)
		}
	})

	if tooltip != "" {
		b.Tooltip(tooltip)
	}
	if active {
		b.Checked(true)
	}

	b.Children(func() {
		ui.Icon(c, svg).Size(14, 14).TextColor(fg).Shrink(0)
	})
	return b
}

func inlineTag(c *ui.Context, label string, fg, bg ui.Color) ui.Element {
	return ui.Row(c).
		Height(19).
		Padding(0, 6).
		Center().
		Shrink(0).
		Background(bg).
		Radius(4).
		Children(func() {
			ui.Text(c, label).FontSize(10.5).FontWeight(600).FontFeatures("tnum").TextColor(fg).NoWrap()
		})
}

func statusDot(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(6.5, 6.5).Radius(4).Background(color).Shrink(0)
}

func settingRow(c *ui.Context, label, desc string, control func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(10, 14).AlignItems(ui.Center).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(t.Text).SingleLine().Ellipsis("...")
			if desc != "" {
				ui.Text(c, desc).FontSize(11.5).TextColor(t.TextMuted).Wrap()
			}
		})
		if control != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(control)
		}
	})
}

func emptyState(c *ui.Context, icon *ui.SVG, title, subtitle string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(32, 16).Center().Gap(8).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(24, 24).TextColor(t.TextMuted.Alpha(0.50)).Shrink(0)
		}
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(t.Text)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(12).TextColor(t.TextMuted).TextAlign(ui.Center)
		}
	})
}

func proportionalRow(
	c *ui.Context,
	rank int,
	label string,
	valueText string,
	pctText string,
	share float32,
	barColor ui.Color,
	active bool,
) ui.Element {
	t := c.Theme()
	row := ui.ButtonBase(c).
		FillWidth().
		Height(32).
		Radius(6).
		Cursor(ui.CursorPointer)

	row.Draw(func(painter *ui.Painter, r ui.Rect) {
		if active {
			painter.Fill(r, t.Accent.Alpha(0.12), 6)
		} else if row.Pressed() {
			painter.Fill(r, t.SurfacePressed, 6)
		} else if row.Hovered() {
			painter.Fill(r, t.SurfaceHover, 6)
		}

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
			painter.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 6, W: 2.5, H: r.H - 12}, t.Accent, 1)
		}
	})

	row.Children(func() {
		ui.Row(c).FillWidth().FillHeight().Padding(0, 10).AlignItems(ui.Center).Gap(8).Children(func() {
			if rank > 0 {
				ui.Text(c, fmt.Sprintf("%d", rank)).Width(20).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).Shrink(0)
			}
			lbl := ui.Text(c, label).Grow(1).MinWidth(0).FontSize(12.5).SingleLine().Ellipsis("...")
			if active {
				lbl.FontWeight(600).TextColor(t.Accent)
			} else {
				lbl.TextColor(t.Text)
			}
			ui.Text(c, valueText).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(t.Text).NoWrap().Shrink(0)
			if pctText != "" {
				ui.Text(c, pctText).Width(42).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).TextAlign(ui.End).NoWrap().Shrink(0)
			}
		})
	})
	return row
}

func ratioBar(c *ui.Context, pal theme.Palette, down, up int64, height float32) {
	t := c.Theme()
	total := down + up
	var downFrac float32
	if total > 0 {
		downFrac = float32(down) / float32(total)
	}
	ui.Box(c).FillWidth().Height(height).Draw(func(painter *ui.Painter, r ui.Rect) {
		rad := r.H / 2
		painter.Fill(r, t.Border, rad)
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
