package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func cardBox(c *ui.Context, p theme.Palette, pad float32) ui.Element {
	return ui.Column(c).
		Background(p.CardBg).
		Border(1, p.UI.Border).
		Radius(p.RadiusLarge).
		Padding(pad)
}

func groupBox(c *ui.Context, p theme.Palette, title string, footer string, fn func()) ui.Element {
	return ui.Column(c).Gap(6).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(12).Bold().TextColor(p.UI.TextMuted)
		}
		cardBox(c, p, p.Metrics.CardPad).Gap(p.Metrics.GroupGap).Children(fn)
		if footer != "" {
			ui.Text(c, footer).FontSize(11).TextColor(p.UI.TextMuted)
		}
	})
}

func statusTag(c *ui.Context, label string, fg, bg ui.Color) ui.Element {
	return ui.Box(c).
		Background(bg).
		Radius(4).
		Padding(2, 7).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(fg).NoWrap()
		})
}

func filterChip(c *ui.Context, p theme.Palette, label string, active bool) ui.Element {
	bg := p.UI.Surface
	border := p.UI.Border
	fg := p.UI.TextMuted
	if active {
		bg = p.UI.Accent.Alpha(0.14)
		border = p.UI.Accent.Alpha(0.50)
		fg = p.UI.Accent
	}
	el := ui.ButtonBase(c).
		Background(bg).
		Border(1, border).
		Radius(p.RadiusBase).
		Padding(4, 10).
		Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(fg).NoWrap()
		})
	if active {
		el.Checked(true)
	}
	return el
}

func iconToggleButton(c *ui.Context, p theme.Palette, svg *ui.SVG, active bool, activeColor ui.Color, tooltip string) ui.Element {
	bg := ui.Transparent
	border := ui.Transparent
	fg := p.UI.TextMuted
	if active {
		bg = activeColor.Alpha(0.14)
		border = activeColor.Alpha(0.45)
		fg = activeColor
	}
	btn := ui.ButtonBase(c).
		Background(bg).
		Border(1, border).
		Radius(p.RadiusBase).
		Padding(5, 7).
		Children(func() {
			ui.Icon(c, svg).Size(p.Metrics.IconMD, p.Metrics.IconMD).TextColor(fg)
		})
	if tooltip != "" {
		btn.Tooltip(tooltip)
	}
	if active {
		btn.Checked(true)
	}
	return btn
}

func ghostIconButton(c *ui.Context, p theme.Palette, svg *ui.SVG, label string, danger bool) ui.Element {
	fg := p.UI.Text
	bg := p.UI.Surface
	border := p.UI.Border
	if danger {
		fg = p.Danger
		bg = p.Danger.Alpha(0.10)
		border = p.Danger.Alpha(0.35)
	}
	return ui.ButtonBase(c).
		Background(bg).
		Border(1, border).
		Radius(p.RadiusBase).
		Padding(5, 10).
		Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if svg != nil {
					ui.Icon(c, svg).Size(14, 14).TextColor(fg)
				}
				if label != "" {
					ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).NoWrap()
				}
			})
		})
}

func sectionHeader(c *ui.Context, p theme.Palette, icon *ui.SVG, title string, trailing func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(p.UI.Accent)
		}
		ui.Text(c, title).FontSize(14).Bold().TextColor(p.UI.Text)
		ui.Spacer(c)
		if trailing != nil {
			trailing()
		}
	})
}

func emptyState(c *ui.Context, p theme.Palette, icon *ui.SVG, title, subtitle string) {
	ui.Column(c).FillWidth().Padding(28, 16).Center().Gap(8).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(28, 28).TextColor(p.UI.TextMuted.Alpha(0.65))
		}
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.UI.Text)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(12).TextColor(p.UI.TextMuted).TextAlign(ui.Center)
		}
	})
}

func ratioBar(c *ui.Context, p theme.Palette, down, up int64, height float32) {
	total := down + up
	var downPct float32 = 50
	if total > 0 {
		downPct = float32(down) * 100 / float32(total)
	}
	ui.Row(c).FillWidth().Height(height).Background(p.UI.Border.Alpha(0.4)).Radius(height / 2).Clip().Children(func() {
		if total == 0 {
			return
		}
		if downPct > 0 {
			ui.Box(c).WidthPercent(downPct).FillHeight().Background(p.Chart[0])
		}
		if downPct < 100 {
			ui.Box(c).Grow(1).FillHeight().Background(p.Chart[1])
		}
	})
}
