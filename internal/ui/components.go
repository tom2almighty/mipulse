package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/theme"
)

// TabItem defines a single tab entry with an optional tabular count badge.
type TabItem struct {
	Label string
	Badge string
}

// BtnVariant enumerates the unified button styles.
type BtnVariant uint8

const (
	BtnSecondary BtnVariant = iota
	BtnPrimary
	BtnActive
	BtnGhost
	BtnDanger
)

func (u *AppUI) flatSection(title, footer string, fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		if title != "" {
			ui.Text(title).Style(
				s.FontSize(theme.TextSM),
				s.FontWeight(600),
				s.TextColor(s.Palette.TextMuted),
				s.Padding(0, 2),
			)
		}
		ui.Column().
			Style(
				s.Width(s.Fill),
				s.Background(func() s.Color { return u.pal().CardBg }),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Radius(func() float32 { return u.pal().RadiusLG }),
				s.Overflow(s.Clip),
			).
			Children(fn)
		if footer != "" {
			ui.Text(footer).Style(
				s.FontSize(theme.TextXS),
				s.TextColor(s.Palette.TextMuted),
				s.Padding(0, 2),
			)
		}
	})
}

func sectionTitleRow(title string, trailing func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(
			s.FontSize(theme.TextBase),
			s.FontWeight(600),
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

// shTabs renders an accessible, keyboard-navigable underline tab strip.
func (u *AppUI) shTabs(selected *ui.Signal[int], scrollable bool, onSelect func(int), items ...TabItem) {
	if len(items) == 0 {
		return
	}
	barAttrs := []s.Attr{
		s.Width(s.Fill),
		s.Height(theme.ControlLG),
		s.Gap(2),
		s.Align(s.Stretch),
		s.NoShrink(true),
	}
	if scrollable {
		barAttrs = append(barAttrs, s.Overflow(s.ScrollX))
	}

	bar := ui.Row().Role(ui.RoleTabList).Style(barAttrs...)
	if scrollable {
		bar.Scrollbars(false)
	}
	bar.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.Palette.Border, 0)
	})

	selectIdx := func(next int) {
		if next < 0 || next >= len(items) || next == selected.Peek() {
			return
		}
		selected.Set(next)
		if onSelect != nil {
			onSelect(next)
		}
	}

	bar.Children(func() {
		for i, item := range items {
			idx := i
			curItem := item
			isActive := func() bool { return selected.Get() == idx }

			btn := ui.ButtonBase().
				Role(ui.RoleTab).
				Checked(isActive).
				Style(
					s.Height(theme.ControlLG),
					s.Padding(0, 2),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
					s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if isActive() {
							return s.TextColor(s.Palette.Text)
						}
						return s.TextColor(s.Palette.TextMuted)
					}),
				).
				Key(idx)

			btn.Draw(func(painter *ui.Painter, r ui.Rect) {
				if ui.Untrack(isActive) && r.W > 12 {
					painter.Fill(ui.Rect{X: r.X + 8, Y: r.Y + r.H - 2, W: r.W - 16, H: 2}, s.Palette.Accent, 1)
				}
			})
			ui.Effect(func() {
				_ = isActive()
				btn.Repaint()
			})

			btn.Children(func() {
				ui.Row().
					Style(
						s.Height(26),
						s.Padding(0, 10),
						s.Margin(0, 0, 2, 0),
						s.Gap(6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Radius(func() float32 { return u.pal().Radius }),
						s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.75)), s.TextColor(s.Palette.Text)),
						s.Pressed(s.Background(s.Palette.SurfacePressed)),
					).
					Children(func() {
						ui.Text(curItem.Label).Style(
							s.FontSize(theme.TextSM),
							s.NoWrap(true),
							s.Dynamic(func() s.Attr {
								if isActive() {
									return s.Of(s.FontWeight(600), s.TextColor(s.Palette.Text))
								}
								return s.Of(s.FontWeight(500), s.TextColor(s.Palette.TextMuted))
							}),
						)
						if curItem.Badge != "" {
							ui.Row().
								Style(
									s.Height(17),
									s.Padding(0, 5),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Radius(theme.RadiusSM),
									s.NoShrink(true),
									s.Dynamic(func() s.Attr {
										if isActive() {
											return s.Background(s.Palette.Accent.Alpha(0.16))
										}
										return s.Background(s.Palette.Surface)
									}),
								).
								Children(func() {
									ui.Text(curItem.Badge).Style(
										s.FontSize(10.5),
										s.FontWeight(600),
										s.FontFeatures("tnum"),
										s.NoWrap(true),
										s.Dynamic(func() s.Attr {
											if isActive() {
												return s.TextColor(s.Palette.Accent)
											}
											return s.TextColor(s.Palette.TextMuted)
										}),
									)
								})
						}
					})
			})

			btn.OnClick(func() {
				selectIdx(idx)
			})
			btn.OnKey(func(ev ui.KeyEvent) bool {
				switch ev.Key {
				case ui.KeyRight:
					selectIdx((selected.Peek() + 1) % len(items))
					return true
				case ui.KeyLeft:
					selectIdx((selected.Peek() - 1 + len(items)) % len(items))
					return true
				case ui.KeyHome:
					selectIdx(0)
					return true
				case ui.KeyEnd:
					selectIdx(len(items) - 1)
					return true
				}
				return false
			})
		}
	})
}

// shSegmented renders a skin-aware segmented pill control with optional count badges.
func (u *AppUI) shSegmentedItems(selected *ui.Signal[int], onSelect func(int), items ...TabItem) {
	if len(items) == 0 {
		return
	}
	selectIdx := func(next int) {
		if next < 0 || next >= len(items) || next == selected.Peek() {
			return
		}
		selected.Set(next)
		if onSelect != nil {
			onSelect(next)
		}
	}

	ui.Row().
		Role(ui.RoleRadioGroup).
		Style(
			s.Height(func() s.Length { return s.Px(u.pal().ControlH) }),
			s.Background(func() s.Color { return u.pal().SegmentTrack }),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border.Alpha(0.85)),
			s.Radius(func() float32 { return u.pal().Radius + 1 }),
			s.Padding(2),
			s.Gap(2),
			s.Align(s.Center),
			s.NoShrink(true),
		).
		Children(func() {
			for i, it := range items {
				idx := i
				item := it
				isActive := func() bool { return selected.Get() == idx }

				btn := ui.ButtonBase().
					Role(ui.RoleRadio).
					Checked(isActive).
					Style(
						s.Height(func() s.Length { return s.Px(u.pal().ControlH - 6) }),
						s.Padding(0, 9),
						s.Radius(func() float32 {
							r := u.pal().Radius - 1
							if r < 0 {
								return 0
							}
							return r
						}),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(1),
						s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.70)), s.TextColor(s.Palette.Text)),
						s.Dynamic(func() s.Attr {
							if isActive() {
								return s.Of(
									s.Background(u.pal().SegmentThumb),
									s.BorderColor(s.Palette.Border.Alpha(0.85)),
									s.Shadow(theme.ShadowSM),
									s.TextColor(s.Palette.Text),
								)
							}
							return s.Of(
								s.Background(s.Transparent),
								s.BorderColor(s.Transparent),
								s.TextColor(s.Palette.TextMuted),
							)
						}),
					).
					Key(idx)

				btn.Children(func() {
					ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Text(item.Label).Style(
							s.FontSize(theme.TextXS),
							s.NoWrap(true),
							s.Dynamic(func() s.Attr {
								if isActive() {
									return s.FontWeight(600)
								}
								return s.FontWeight(500)
							}),
						)
						if item.Badge != "" {
							ui.Text(item.Badge).Style(
								s.FontSize(10),
								s.FontWeight(600),
								s.FontFeatures("tnum"),
								s.NoWrap(true),
								s.Dynamic(func() s.Attr {
									if isActive() {
										return s.TextColor(s.Palette.Accent)
									}
									return s.TextColor(s.Palette.TextMuted)
								}),
							)
						}
					})
				})

				btn.OnClick(func() {
					selectIdx(idx)
				})
				btn.OnKey(func(ev ui.KeyEvent) bool {
					switch ev.Key {
					case ui.KeyRight:
						selectIdx((selected.Peek() + 1) % len(items))
						return true
					case ui.KeyLeft:
						selectIdx((selected.Peek() - 1 + len(items)) % len(items))
						return true
					}
					return false
				})
			}
		})
}

func (u *AppUI) shSegmented(selected *ui.Signal[int], onSelect func(int), labels ...string) {
	items := make([]TabItem, len(labels))
	for i, lbl := range labels {
		items[i] = TabItem{Label: lbl}
	}
	u.shSegmentedItems(selected, onSelect, items...)
}

func (u *AppUI) flatSegmented(selected int, onSelect func(int), labels ...string) {
	sig := ui.NewSignal(selected)
	u.shSegmented(sig, onSelect, labels...)
}

func (u *AppUI) shBtn(variant BtnVariant, svg *ui.SVG, label string) ui.Element {
	var hover, pressed, border, fg s.Color
	useCardBg := false
	var staticBase s.Color

	switch variant {
	case BtnPrimary:
		staticBase = s.Palette.Accent
		hover = s.Palette.AccentHover
		pressed = s.Palette.AccentPressed
		border = s.Palette.Accent
		fg = s.Palette.AccentText
	case BtnDanger:
		staticBase = s.Palette.Danger.Alpha(0.10)
		hover = s.Palette.Danger.Alpha(0.18)
		pressed = s.Palette.Danger.Alpha(0.24)
		border = s.Palette.Danger.Alpha(0.35)
		fg = s.Palette.Danger
	case BtnActive:
		staticBase = s.Palette.Accent.Alpha(0.12)
		hover = s.Palette.Accent.Alpha(0.18)
		pressed = s.Palette.Accent.Alpha(0.24)
		border = s.Palette.Accent.Alpha(0.45)
		fg = s.Palette.Accent
	case BtnGhost:
		staticBase = s.Transparent
		hover = s.Palette.SurfaceHover
		pressed = s.Palette.SurfacePressed
		border = s.Transparent
		fg = s.Palette.TextMuted
	default: // BtnSecondary
		useCardBg = true
		hover = s.Palette.SurfaceHover
		pressed = s.Palette.SurfacePressed
		border = s.Palette.Border
		fg = s.Palette.Text
	}

	bgAttr := s.Background(staticBase)
	if useCardBg {
		bgAttr = s.Background(func() s.Color { return u.pal().CardBg })
	}

	b := ui.ButtonBase().
		Style(
			s.Height(func() s.Length { return s.Px(u.pal().ControlH) }),
			s.Padding(0, 10),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			bgAttr,
			s.Hover(s.Background(hover)),
			s.Pressed(s.Background(pressed)),
			s.BorderWidth(1),
			s.BorderColor(border),
			s.Radius(func() float32 { return u.pal().Radius }),
		)

	if variant == BtnActive {
		b.Checked(true)
	}

	b.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			if svg != nil {
				ui.Icon(svg).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
			}
			if label != "" {
				ui.Text(label).Style(s.FontSize(theme.TextSM), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
			}
		})
	})
	return b
}

func (u *AppUI) flatBtn(svg *ui.SVG, label string, active, danger bool) ui.Element {
	v := BtnSecondary
	if danger {
		v = BtnDanger
	} else if active {
		v = BtnActive
	}
	return u.shBtn(v, svg, label)
}

func (u *AppUI) iconBtn(svg *ui.SVG, size float32, active bool, activeColor s.Color, tooltip string) ui.Element {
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
			s.HitSlop(4),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Background(base),
			s.Hover(s.Background(hover)),
			s.Pressed(s.Background(pressed)),
			s.BorderWidth(1),
			s.BorderColor(border),
			s.Radius(func() float32 { return u.pal().Radius }),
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

// shDialog renders a responsive, overflow-safe modal dialog styled by the active theme skin.
func (u *AppUI) shDialog(open *ui.Signal[bool], sizeReader ui.Reader[ui.Size], maxW float32, fn func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			s.Background(func() s.Color { return u.pal().PopoverBg }),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.BorderStrong),
			s.Radius(func() float32 { return u.pal().RadiusLG + 2 }),
			s.Padding(theme.Space5),
			s.Shadow(theme.ShadowLG),
			s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				sz := sizeReader.Get()
				availW := sz.Width - 48
				if availW < 280 {
					availW = 280
				}
				w := maxW
				if w > availW {
					w = availW
				}
				maxH := sz.Height - 64
				if maxH < 240 {
					maxH = 240
				}
				return s.Of(s.Width(w), s.MaxWidth(w), s.MaxHeight(maxH))
			}),
		)
		fn()
	})
}

func inlineTag(label string, fg, bg s.Color) ui.Element {
	return ui.Row().
		Style(
			s.Height(20),
			s.Padding(0, 6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Background(bg),
			s.Radius(theme.RadiusSM),
		).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(theme.TextXS),
				s.FontWeight(600),
				s.FontFeatures("tnum"),
				s.TextColor(fg),
				s.NoWrap(true),
			)
		})
}

func monoTag(label string, fg, bg s.Color, maxW float32) ui.Element {
	attrs := []s.Attr{
		s.Height(20),
		s.Padding(0, 6),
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
				s.FontSize(10.5),
				s.FontWeight(600),
				s.FontFeatures("tnum"),
				s.TextColor(fg),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
		})
}

func inlineTagMax(label string, fg, bg s.Color, maxW float32) ui.Element {
	return ui.Row().
		Tooltip(label).
		Style(
			s.Height(20),
			s.MaxWidth(maxW),
			s.Padding(0, 6),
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
				s.FontWeight(600),
				s.FontFeatures("tnum"),
				s.TextColor(fg),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
		})
}

func statusDot(color s.Color) ui.Element {
	return ui.Box().Style(s.Width(6.5), s.Height(6.5), s.Radius(4), s.Background(color), s.NoShrink(true))
}

func settingRow(label, desc string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(11, 14), s.Align(s.Center), s.Gap(theme.Space4)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label).Style(
				s.FontSize(theme.TextBase),
				s.FontWeight(500),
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
		ui.Text(title).Style(s.FontSize(theme.TextBase), s.FontWeight(600), s.TextColor(s.Palette.Text))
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
		s.Radius(theme.RadiusMD),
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
				painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, barColor.Alpha(alpha), theme.RadiusMD)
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
			lblStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.FontSize(theme.TextBase), s.SingleLine(true), s.Ellipsis("...")}
			if active {
				lblStyle = append(lblStyle, s.FontWeight(600), s.TextColor(s.Palette.Accent))
			} else {
				lblStyle = append(lblStyle, s.TextColor(s.Palette.Text))
			}
			ui.Text(label).Style(lblStyle...)
			ui.Text(valueText).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoWrap(true), s.NoShrink(true))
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

// searchInputWithClear renders a mounted TextInput paired with an inline clear (×) button
// that appears only while the query is non-empty, returning the TextInput element for focus shortcuts.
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
			btn := ui.ButtonBase().
				Tooltip(func() string { u.UIRev.Get(); return u.T("match.clear_filter") }).
				Style(
					s.Width(22),
					s.Height(22),
					s.Radius(func() float32 { return u.pal().RadiusSM }),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
					s.Cursor(s.CursorPointer),
					s.Background(s.Transparent),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Pressed(s.Background(s.Palette.SurfacePressed)),
				)
			btn.Children(func() {
				ui.Icon(IconClose).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
			})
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

// activeFilterChip renders a compact removable filter pill (e.g. active process or proxy filter).
func (u *AppUI) activeFilterChip(label string, onClear func()) {
	btn := ui.ButtonBase().
		Tooltip(u.T("match.clear_filter")).
		Style(
			s.Height(22),
			s.Padding(0, 7),
			s.Radius(func() float32 { return u.pal().Radius }),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Background(s.Palette.Accent.Alpha(0.12)),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Accent.Alpha(0.32)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.20))),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		)
	btn.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(label).Style(s.Font(theme.MonoFont), s.FontSize(theme.TextXS), s.FontWeight(500), s.TextColor(s.Palette.Accent), s.NoWrap(true))
			ui.Icon(IconClose).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		})
	})
	btn.OnClick(onClear)
}
