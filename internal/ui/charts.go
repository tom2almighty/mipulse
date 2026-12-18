package ui

import (
	"fmt"
	"math"
	"sort"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/storage"
	"github.com/tom2almighty/mipulse/internal/theme"
)

func adaptiveTickIndices(n, maxTicks int) map[int]bool {
	m := make(map[int]bool)
	if n <= 0 {
		return m
	}
	if n <= maxTicks {
		for i := range n {
			m[i] = true
		}
		return m
	}
	step := float64(n-1) / float64(maxTicks-1)
	for k := range maxTicks {
		idx := min(int(math.Round(float64(k)*step)), n-1)
		m[idx] = true
	}
	return m
}

func renderTrendChart(
	p theme.Palette,
	u *AppUI,
	points []storage.TrendPoint,
	daily bool,
	bucketMs int64,
	chartType int, // 0: Bar, 1: Curve
	metric int, // 0: Total, 1: Down, 2: Up
	height float32,
	contentW float32,
) {
	if len(points) == 0 {
		emptyState(IconChartArea, u.T("common.no_data"), u.T("common.empty_hint"))
		return
	}

	n := len(points)
	labels := make([]string, n)
	vals := make([]float64, n)
	downVals := make([]float64, n)
	upVals := make([]float64, n)
	maxVal := 0.0
	sumVal := 0.0

	for i, pt := range points {
		labels[i] = format.FormatTimestampShort(pt.Timestamp, daily)
		dMB := float64(pt.Download) / (1024 * 1024)
		uMB := float64(pt.Upload) / (1024 * 1024)
		downVals[i] = dMB
		upVals[i] = uMB
		var v float64
		switch metric {
		case 1:
			v = dMB
		case 2:
			v = uMB
		default:
			v = dMB + uMB
		}
		vals[i] = v
		sumVal += v
		if metric == 0 && chartType == 1 {
			if dMB > maxVal {
				maxVal = dMB
			}
			if uMB > maxVal {
				maxVal = uMB
			}
		} else if v > maxVal {
			maxVal = v
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	avgVal := sumVal / float64(n)
	if metric == 0 && chartType == 1 {
		avgVal /= 2
	}

	y := chart.NewLinear(0, maxVal*1.12).Nice(4)
	y.Format = func(v float64) string { return format.FormatMBTick(v) }
	yTickCount := 4
	if height < 190 {
		yTickCount = 3
	} else if height > 260 {
		yTickCount = 5
	}
	yTicks := y.Ticks(yTickCount)

	maxXTicks := int(math.Floor(float64(contentW) / 115.0))
	if maxXTicks < 3 {
		maxXTicks = 3
	} else if maxXTicks > 9 {
		maxXTicks = 9
	}

	xBand := chart.NewBand(labels...).Padding(0.25, 0.05)
	xs := make([]float32, n)
	ysMain := make([]float32, n)
	ysDown := make([]float32, n)
	ysUp := make([]float32, n)
	for i := range n {
		if chartType == 0 || n == 1 {
			xs[i] = xBand.At(i)
		} else {
			xs[i] = float32(i) / float32(n-1)
		}
		ysMain[i] = y.At(vals[i])
		ysDown[i] = y.At(downVals[i])
		ysUp[i] = y.At(upVals[i])
	}

	keepIdx := adaptiveTickIndices(n, maxXTicks)
	var bottomTicks []chart.Tick
	for i, lbl := range labels {
		if keepIdx[i] {
			bottomTicks = append(bottomTicks, chart.Tick{At: xs[i], Label: lbl})
		}
	}

	chart.Plot(chart.Axes{Left: yTicks, Bottom: bottomTicks, Gap: 6}, func(area ui.Element) {
		area.Draw(func(painter *ui.Painter, r ui.Rect) {
			hoverIdx := u.TrendHoverIdx.Peek()
			for _, tk := range yTicks {
				yy := chart.Y(r, tk.At)
				painter.Line(r.X, yy, r.X+r.W, yy, 1, p.ChartGrid)
			}
			if avgVal > 0 {
				ay := chart.Y(r, y.At(avgVal))
				var avgPath ui.Path
				avgPath.MoveTo(r.X, ay)
				avgPath.LineTo(r.X+r.W, ay)
				avgPath.Dash(0, 4, 4)
				painter.StrokePath(&avgPath, 1, p.UI.TextMuted.Alpha(0.5))
			}

			if chartType == 0 || n < 2 {
				const maxBarW = float32(36)
				const minSeg = float32(2.5)
				baseY := chart.Y(r, y.At(0))
				for i := range n {
					if vals[i] <= 0 {
						continue
					}
					span := xBand.Band(i)
					x0 := r.X + span.Lo*r.W
					bw := (span.Hi - span.Lo) * r.W
					if bw > maxBarW {
						x0 += (bw - maxBarW) / 2
						bw = maxBarW
					}
					if bw < 1.5 {
						bw = 1.5
					}
					rad := minFloat32(3, bw/2)
					topY := chart.Y(r, y.At(vals[i]))
					totalH := baseY - topY

					alpha := float32(1.0)
					if hoverIdx >= 0 && hoverIdx != i {
						alpha = 0.38
					}
					downCol := p.Down.Alpha(alpha)
					upCol := p.Up.Alpha(alpha)

					switch metric {
					case 1:
						if totalH < 2 {
							totalH = 2
							topY = baseY - totalH
						}
						painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: totalH}, downCol, rad)
					case 2:
						if totalH < 2 {
							totalH = 2
							topY = baseY - totalH
						}
						painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: totalH}, upCol, rad)
					default:
						d, uVal := downVals[i], upVals[i]
						if d > 0 && uVal > 0 {
							if totalH < 5.0 {
								totalH = 5.0
								topY = baseY - totalH
							}
							gap := float32(1.0)
							if totalH < minSeg*2+gap {
								gap = 0.5
							}
							avail := totalH - gap
							upH := avail * float32(uVal/(d+uVal))
							segMin := minFloat32(minSeg, avail*0.45)
							if upH < segMin {
								upH = segMin
							} else if upH > avail-segMin {
								upH = avail - segMin
							}
							downH := avail - upH
							painter.Clip(ui.Rect{X: x0, Y: topY, W: bw, H: totalH}, rad, func() {
								painter.Fill(ui.Rect{X: x0, Y: baseY - downH, W: bw, H: downH}, downCol, 0)
								painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: upH}, upCol, 0)
							})
						} else if uVal > 0 {
							if totalH < 2 {
								totalH = 2
								topY = baseY - totalH
							}
							painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: totalH}, upCol, rad)
						} else if d > 0 {
							if totalH < 2 {
								totalH = 2
								topY = baseY - totalH
							}
							painter.Fill(ui.Rect{X: x0, Y: topY, W: bw, H: totalH}, downCol, rad)
						}
					}
				}
			} else {
				if metric == 0 || metric == 1 {
					painter.FillPathGradient(
						chart.Area(r, xs, nil, ysDown, chart.CurveMonotone),
						ui.LinearGradient{From: p.Down.Alpha(0.20), To: p.Down.Alpha(0.01), Angle: 180},
					)
					painter.StrokePath(chart.Line(r, xs, ysDown, chart.CurveMonotone), 1.6, p.Down)
				}
				if metric == 0 || metric == 2 {
					painter.FillPathGradient(
						chart.Area(r, xs, nil, ysUp, chart.CurveMonotone),
						ui.LinearGradient{From: p.Up.Alpha(0.20), To: p.Up.Alpha(0.01), Angle: 180},
					)
					painter.StrokePath(chart.Line(r, xs, ysUp, chart.CurveMonotone), 1.6, p.Up)
				}
			}
		})

		ui.Effect(func() {
			u.TrendHoverIdx.Get()
			area.Repaint()
		})

		describe := func(i int) string {
			if i < 0 || i >= n {
				return ""
			}
			pt := points[i]
			return fmt.Sprintf("%s: ↓ %s ↑ %s", format.FormatTimestampTooltip(pt.Timestamp, daily), format.FormatBytes(pt.Download), format.FormatBytes(pt.Upload))
		}
		chart.Select(area, chart.Selection{
			Index:    u.TrendHoverIdx,
			Xs:       func() []float32 { return xs },
			Describe: describe,
		})

		ui.Dynamic(func() {
			idx := u.TrendHoverIdx.Get()
			if idx < 0 || idx >= n {
				return
			}
			pt := points[idx]
			chart.RuleX(xs[idx], 1).Style(style.Background(style.Palette.TextMuted.Alpha(0.55)))
			if chartType == 1 && n >= 2 {
				if metric == 0 || metric == 1 {
					chart.Point(xs[idx], ysDown[idx], 7, 7).Style(style.Radius(3.5), style.Background(p.Down))
				}
				if metric == 0 || metric == 2 {
					chart.Point(xs[idx], ysUp[idx], 7, 7).Style(style.Radius(3.5), style.Background(p.Up))
				}
			}
			hAlign := style.Center
			if xs[idx] < 0.22 {
				hAlign = style.Start
			} else if xs[idx] > 0.78 {
				hAlign = style.End
			}
			sec := max(bucketMs/1000, 1)
			bucketRate := (pt.Download + pt.Upload) / sec
			chart.Anchor(xs[idx], 1, hAlign, style.Start, func() {
				ui.Column().
					Style(
						style.Background(p.PopoverBg),
						style.BorderWidth(1),
						style.BorderColor(style.Palette.BorderStrong),
						style.Radius(p.Radius),
						style.Padding(6, 10),
						style.Gap(3),
						style.Shadow(theme.ShadowMD),
					).
					Children(func() {
						ui.Text(format.FormatTimestampTooltip(pt.Timestamp, daily)).Style(style.FontSize(11), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true))
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(p.Down))
							ui.Text(u.T("common.download")+": "+format.FormatBytes(pt.Download)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true))
						})
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(p.Up))
							ui.Text(u.T("common.upload")+": "+format.FormatBytes(pt.Upload)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true))
						})
						ui.Text(u.T("overview.chart_bucket_rate")+": "+format.FormatSpeed(bucketRate)).Style(style.FontSize(10), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
						ui.Divider()
						ui.Text(u.T("common.total")+": "+format.FormatBytes(pt.Download+pt.Upload)).Style(style.FontSize(11), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true))
					})
			})
		})
	}).Style(style.Height(height)).Label(u.T("overview.chart_traffic_trend"))
}

func (u *AppUI) renderInlineSparkline(palMemo *ui.Memo[theme.Palette], height float32) {
	box := ui.Box().Style(style.Width(style.Fill), style.Height(height))
	box.Draw(func(painter *ui.Painter, r ui.Rect) {
		p := palMemo.Peek()
		hist := u.SpeedHistory
		n := len(hist)
		if n < 2 {
			painter.Line(r.X, r.Y+r.H-1, r.X+r.W, r.Y+r.H-1, 1, style.Palette.Border.Alpha(0.6))
			return
		}
		xs := make([]float32, n)
		ysDown := make([]float32, n)
		ysUp := make([]float32, n)
		maxVal := 1.0
		for _, sp := range hist {
			if float64(sp.DownloadSpeed) > maxVal {
				maxVal = float64(sp.DownloadSpeed)
			}
			if float64(sp.UploadSpeed) > maxVal {
				maxVal = float64(sp.UploadSpeed)
			}
		}
		y := chart.NewLinear(0, maxVal*1.1)
		for i, sp := range hist {
			xs[i] = float32(i) / float32(n-1)
			ysDown[i] = y.At(float64(sp.DownloadSpeed))
			ysUp[i] = y.At(float64(sp.UploadSpeed))
		}
		painter.FillPathGradient(
			chart.Area(r, xs, nil, ysDown, chart.CurveMonotone),
			ui.LinearGradient{From: p.Down.Alpha(0.18), To: p.Down.Alpha(0), Angle: 180},
		)
		painter.StrokePath(chart.Line(r, xs, ysDown, chart.CurveMonotone), 1.3, p.Down)
		painter.FillPathGradient(
			chart.Area(r, xs, nil, ysUp, chart.CurveMonotone),
			ui.LinearGradient{From: p.Up.Alpha(0.16), To: p.Up.Alpha(0), Angle: 180},
		)
		painter.StrokePath(chart.Line(r, xs, ysUp, chart.CurveMonotone), 1.2, p.Up)
	})
	ui.Effect(func() {
		u.FastRev.Get()
		palMemo.Get()
		box.Repaint()
	})
}

func renderSparklineSeries(
	p theme.Palette,
	xs []float32,
	downVals, upVals []int64,
	timestamps []int64,
	daily bool,
	height float32,
	interactive bool,
	hoverIdx *ui.Signal[int],
) {
	n := len(xs)
	if n < 2 {
		ui.Box().Style(style.Width(style.Fill), style.Height(height))
		return
	}
	maxVal := 1.0
	for i := range n {
		if float64(downVals[i]) > maxVal {
			maxVal = float64(downVals[i])
		}
		if float64(upVals[i]) > maxVal {
			maxVal = float64(upVals[i])
		}
	}
	y := chart.NewLinear(0, maxVal*1.1)
	ysDown := make([]float32, n)
	ysUp := make([]float32, n)
	for i := range n {
		ysDown[i] = y.At(float64(downVals[i]))
		ysUp[i] = y.At(float64(upVals[i]))
	}

	chart.Plot(chart.Axes{}, func(area ui.Element) {
		area.Draw(func(painter *ui.Painter, r ui.Rect) {
			painter.FillPathGradient(
				chart.Area(r, xs, nil, ysDown, chart.CurveMonotone),
				ui.LinearGradient{From: p.Down.Alpha(0.28), To: p.Down.Alpha(0.02), Angle: 180},
			)
			painter.StrokePath(chart.Line(r, xs, ysDown, chart.CurveMonotone), 1.4, p.Down)
			painter.FillPathGradient(
				chart.Area(r, xs, nil, ysUp, chart.CurveMonotone),
				ui.LinearGradient{From: p.Up.Alpha(0.32), To: p.Up.Alpha(0.02), Angle: 180},
			)
			painter.StrokePath(chart.Line(r, xs, ysUp, chart.CurveMonotone), 1.4, p.Up)
		})

		if interactive && hoverIdx != nil {
			describe := func(i int) string {
				if i < 0 || i >= n {
					return ""
				}
				return format.FormatTimestampTooltip(timestamps[i], daily) + " ↓ " + format.FormatBytes(downVals[i]) + " ↑ " + format.FormatBytes(upVals[i])
			}
			chart.Select(area, chart.Selection{
				Index:    hoverIdx,
				Xs:       func() []float32 { return xs },
				Describe: describe,
			})
			ui.Dynamic(func() {
				idx := hoverIdx.Get()
				if idx < 0 || idx >= n {
					return
				}
				chart.RuleX(xs[idx], 1).Style(style.Background(style.Palette.TextMuted.Alpha(0.5)))
				chart.Point(xs[idx], ysDown[idx], 6, 6).Style(style.Radius(3), style.Background(p.Down))
				chart.Point(xs[idx], ysUp[idx], 6, 6).Style(style.Radius(3), style.Background(p.Up))
				hAlign := style.Center
				if xs[idx] < 0.25 {
					hAlign = style.Start
				} else if xs[idx] > 0.75 {
					hAlign = style.End
				}
				chart.Anchor(xs[idx], 1, hAlign, style.Start, func() {
					ui.Column().
						Style(
							style.Background(style.Palette.Surface),
							style.BorderWidth(1),
							style.BorderColor(style.Palette.Border),
							style.Radius(p.UI.Radius),
							style.Padding(4, 8),
							style.Gap(2),
						).
						Children(func() {
							ui.Text(format.FormatTimestampTooltip(timestamps[idx], daily)).Style(style.FontSize(10), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true))
							ui.Text("↓ "+format.FormatBytes(downVals[idx])+" · ↑ "+format.FormatBytes(upVals[idx])).Style(style.FontSize(10), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
						})
				})
			})
		}
	}).Style(style.Width(style.Fill), style.Height(height))
}

func renderDNSDonut(p theme.Palette, u *AppUI, dnsRows []storage.AggregatedRow, fakeRatio float64, size float32) {
	if len(dnsRows) == 0 {
		emptyState(IconChartPie, u.T("common.no_data"), "")
		return
	}

	type seg struct {
		label string
		bytes int64
		color style.Color
	}
	labelFor := func(mode string) (string, style.Color) {
		switch mode {
		case "fake-ip":
			return u.T("dns.fakeip_short"), p.Chart[2]
		case "fake-ip-unresolved":
			return u.T("dns.unresolved"), p.Chart[4]
		case "redir-host":
			return u.T("dns.redir_host"), p.Chart[3]
		default:
			return u.T("dns.normal"), p.Chart[0]
		}
	}

	segs := make([]seg, 0, len(dnsRows))
	vals := make([]float64, 0, len(dnsRows))
	var totalBytes int64
	for _, r := range dnsRows {
		if r.Total <= 0 {
			continue
		}
		lbl, col := labelFor(r.Label)
		segs = append(segs, seg{label: lbl, bytes: r.Total, color: col})
		vals = append(vals, float64(r.Total))
		totalBytes += r.Total
	}
	if len(segs) == 0 || totalBytes <= 0 {
		emptyState(IconChartPie, u.T("common.no_data"), "")
		return
	}

	slices := chart.Pie(vals, 0.03)
	outerR := size / 2
	innerR := outerR * 0.62

	ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Center)).Children(func() {
		ring := ui.Box().Style(style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
		ring.OnPointerMove(func(px, py float32) {
			if idx, ok := chart.SliceAt(slices, px-outerR, py-outerR, innerR, outerR); ok {
				u.DonutHoverIdx.Set(idx)
			} else {
				u.DonutHoverIdx.Set(-1)
			}
		})
		ring.OnHover(func(in bool) {
			if !in {
				u.DonutHoverIdx.Set(-1)
			}
		})
		ring.Draw(func(painter *ui.Painter, r ui.Rect) {
			hoverIdx := u.DonutHoverIdx.Peek()
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			for i, sl := range slices {
				col := segs[i].color
				if hoverIdx >= 0 && hoverIdx != i {
					col = col.Alpha(0.40)
				}
				painter.FillPath(chart.Sector(cx, cy, innerR, outerR, sl), col)
			}
		}).Children(func() {
			ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(1)).Children(func() {
				ui.Text(format.FormatPercent(fakeRatio)).Style(style.FontSize(14), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true))
				ui.Text(u.T("dns.fakeip_short")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
			})
		})
		ui.Effect(func() {
			u.DonutHoverIdx.Get()
			ring.Repaint()
		})
		ring.Tooltip(func() string {
			idx := u.DonutHoverIdx.Get()
			if idx >= 0 && idx < len(segs) {
				sg := segs[idx]
				pct := float64(sg.bytes) * 100 / float64(totalBytes)
				return fmt.Sprintf("%s: %s (%s)", sg.label, format.FormatBytes(sg.bytes), format.FormatShare(pct))
			}
			return ""
		})

		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			for i, sg := range segs {
				pct := float64(sg.bytes) * 100 / float64(totalBytes)
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(sg.color), style.NoShrink(true))
					ui.Text(sg.label).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("..."))
					ui.Text(format.FormatShare(pct)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted), style.NoWrap(true), style.NoShrink(true))
					ui.Text(format.FormatBytes(sg.bytes)).Style(style.FontSize(11), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(style.Palette.Text), style.NoWrap(true), style.NoShrink(true))
				}).Key(i)
			}
		})
	})
}

func renderCompositionBar(p theme.Palette, u *AppUI, rows []storage.AggregatedRow, selectedLabel string, height float32) {
	var grand int64
	for _, r := range rows {
		grand += r.Total
	}
	if grand <= 0 {
		return
	}

	type seg struct {
		label string
		total int64
		color style.Color
	}
	limit := min(len(rows), 5)
	var segs []seg
	var topSum int64
	for i := range limit {
		segs = append(segs, seg{label: rows[i].Label, total: rows[i].Total, color: p.ChartColor(i)})
		topSum += rows[i].Total
	}
	if grand > topSum {
		segs = append(segs, seg{label: u.T("common.others"), total: grand - topSum, color: p.Others})
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(height), style.Radius(height/2), style.Overflow(style.Clip), style.Gap(1)).Children(func() {
		for i, sg := range segs {
			if sg.total <= 0 {
				continue
			}
			pct := float32(sg.total) * 100 / float32(grand)
			col := sg.color
			if selectedLabel != "" && sg.label != selectedLabel {
				col = col.Alpha(0.38)
			}
			share := format.FormatShare(float64(sg.total) * 100 / float64(grand))
			ui.Box().
				Style(style.Width(style.Percent(pct)), style.Height(style.Fill), style.Background(col)).
				Tooltip(fmt.Sprintf("%s · %s (%s)", sg.label, format.FormatBytes(sg.total), share)).
				Key(i)
		}
	})
}

func renderFlowSankey(p theme.Palette, u *AppUI, edges []storage.FlowEdge, height float32) {
	if len(edges) == 0 {
		emptyState(IconGitFork, u.T("common.no_data"), u.T("common.empty_hint"))
		return
	}

	srcTotals := make(map[string]int64)
	dstTotals := make(map[string]int64)
	for _, e := range edges {
		if e.Total <= 0 {
			continue
		}
		srcTotals[e.Source] += e.Total
		dstTotals[e.Target] += e.Total
	}

	topKeys := func(m map[string]int64, limit int) (map[string]string, []string) {
		type kv struct {
			k string
			v int64
		}
		list := make([]kv, 0, len(m))
		for k, v := range m {
			list = append(list, kv{k, v})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].v != list[j].v {
				return list[i].v > list[j].v
			}
			return list[i].k < list[j].k
		})
		remap := make(map[string]string, len(list))
		var names []string
		others := u.T("common.others")
		hasOthers := false
		for i, item := range list {
			if i < limit {
				remap[item.k] = item.k
				names = append(names, item.k)
			} else {
				remap[item.k] = others
				hasOthers = true
			}
		}
		if hasOthers {
			names = append(names, others)
		}
		return remap, names
	}

	srcMap, srcNames := topKeys(srcTotals, 7)
	dstMap, dstNames := topKeys(dstTotals, 7)

	type aggEdge struct {
		src, dst int
		total    int64
		scaled   float64
	}
	srcIdx := make(map[string]int, len(srcNames))
	for i, name := range srcNames {
		srcIdx[name] = i
	}
	dstIdx := make(map[string]int, len(dstNames))
	for i, name := range dstNames {
		dstIdx[name] = i
	}

	pairMap := make(map[[2]int]int64)
	srcSum := make([]int64, len(srcNames))
	dstSum := make([]int64, len(dstNames))
	for _, e := range edges {
		if e.Total <= 0 {
			continue
		}
		si := srcIdx[srcMap[e.Source]]
		di := dstIdx[dstMap[e.Target]]
		pairMap[[2]int{si, di}] += e.Total
		srcSum[si] += e.Total
		dstSum[di] += e.Total
	}

	var flowEdges []aggEdge
	for k, v := range pairMap {
		flowEdges = append(flowEdges, aggEdge{
			src:    k[0],
			dst:    k[1],
			total:  v,
			scaled: math.Sqrt(float64(v)),
		})
	}
	sort.Slice(flowEdges, func(i, j int) bool {
		if flowEdges[i].src != flowEdges[j].src {
			return flowEdges[i].src < flowEdges[j].src
		}
		if flowEdges[i].total != flowEdges[j].total {
			return flowEdges[i].total > flowEdges[j].total
		}
		return flowEdges[i].dst < flowEdges[j].dst
	})

	const nodeW float32 = 12
	const nodePad float32 = 12
	const minLinkW float32 = 1.5

	type nodeBox struct {
		y, h   float32
		color  style.Color
		name   string
		bytes  int64
		cursor float32
	}

	othersName := u.T("common.others")
	computeLayout := func(r ui.Rect) (leftX, rightX, labelMargin float32, srcBoxes, dstBoxes []nodeBox) {
		labelMargin = r.W * 0.22
		if labelMargin < 105 {
			labelMargin = 105
		} else if labelMargin > 195 {
			labelMargin = 195
		}
		leftX = r.X + labelMargin
		rightX = r.X + r.W - labelMargin - nodeW
		if rightX-leftX < 80 {
			leftX = r.X + 80
			rightX = r.X + r.W - 80 - nodeW
		}

		layoutCol := func(names []string, sums []int64, paletteOffset int) []nodeBox {
			n := len(names)
			if n == 0 {
				return nil
			}
			scaled := make([]float64, n)
			var totalScaled float64
			for i, s := range sums {
				v := math.Sqrt(float64(s))
				scaled[i] = v
				totalScaled += v
			}
			availH := r.H - 16 - float32(n-1)*nodePad
			if availH < float32(n)*10 {
				availH = float32(n) * 10
			}
			boxes := make([]nodeBox, n)
			yCur := r.Y + 8
			for i, name := range names {
				h := float32(10)
				if totalScaled > 0 {
					h = float32(scaled[i]/totalScaled) * availH
					if h < 10 {
						h = 10
					}
				}
				col := p.ChartColor(i + paletteOffset)
				if name == othersName {
					col = p.Others
				}
				boxes[i] = nodeBox{y: yCur, h: h, color: col, name: name, bytes: sums[i], cursor: yCur}
				yCur += h + nodePad
			}
			return boxes
		}
		srcBoxes = layoutCol(srcNames, srcSum, 0)
		dstBoxes = layoutCol(dstNames, dstSum, 2)
		return
	}

	canvas := ui.Box().Style(style.Width(style.Fill), style.Height(height))
	canvas.OnPointerMove(func(px, py float32) {
		b := canvas.Bounds()
		if b.W < 180 || b.H < 80 {
			return
		}
		localRect := ui.Rect{X: 0, Y: 0, W: b.W, H: b.H}
		leftX, rightX, _, srcBoxes, dstBoxes := computeLayout(localRect)
		hoverSide, hoverIdx := -1, -1
		for i, nb := range srcBoxes {
			if px >= 0 && px <= leftX+nodeW && py >= nb.y-3 && py <= nb.y+nb.h+3 {
				hoverSide, hoverIdx = 0, i
				break
			}
		}
		if hoverSide < 0 {
			for i, nb := range dstBoxes {
				if px >= rightX && px <= b.W && py >= nb.y-3 && py <= nb.y+nb.h+3 {
					hoverSide, hoverIdx = 1, i
					break
				}
			}
		}
		u.SankeyHoverSide.Set(hoverSide)
		u.SankeyHoverIdx.Set(hoverIdx)
	})
	canvas.OnHover(func(in bool) {
		if !in {
			u.SankeyHoverSide.Set(-1)
			u.SankeyHoverIdx.Set(-1)
		}
	})

	canvas.Draw(func(painter *ui.Painter, r ui.Rect) {
		if r.W < 180 || r.H < 80 {
			return
		}
		leftX, rightX, labelMargin, srcBoxes, dstBoxes := computeLayout(r)
		hoverSide := u.SankeyHoverSide.Peek()
		hoverIdx := u.SankeyHoverIdx.Peek()

		// Compute edge vertical spans.
		srcScaledSum := make([]float64, len(srcNames))
		dstScaledSum := make([]float64, len(dstNames))
		for _, e := range flowEdges {
			srcScaledSum[e.src] += e.scaled
			dstScaledSum[e.dst] += e.scaled
		}

		srcStartY := make([]float32, len(flowEdges))
		srcEndY := make([]float32, len(flowEdges))
		dstStartY := make([]float32, len(flowEdges))
		dstEndY := make([]float32, len(flowEdges))

		for i, e := range flowEdges {
			sh := minLinkW
			if srcScaledSum[e.src] > 0 {
				sh = float32(e.scaled/srcScaledSum[e.src]) * srcBoxes[e.src].h
				if sh < minLinkW {
					sh = minLinkW
				}
			}
			srcStartY[i] = srcBoxes[e.src].cursor
			srcEndY[i] = srcStartY[i] + sh
			srcBoxes[e.src].cursor += sh
		}
		dstOrder := make([]int, len(flowEdges))
		for i := range dstOrder {
			dstOrder[i] = i
		}
		sort.Slice(dstOrder, func(a, b int) bool {
			ea, eb := flowEdges[dstOrder[a]], flowEdges[dstOrder[b]]
			if ea.dst != eb.dst {
				return ea.dst < eb.dst
			}
			return ea.src < eb.src
		})
		for _, i := range dstOrder {
			e := flowEdges[i]
			dh := minLinkW
			if dstScaledSum[e.dst] > 0 {
				dh = float32(e.scaled/dstScaledSum[e.dst]) * dstBoxes[e.dst].h
				if dh < minLinkW {
					dh = minLinkW
				}
			}
			dstStartY[i] = dstBoxes[e.dst].cursor
			dstEndY[i] = dstStartY[i] + dh
			dstBoxes[e.dst].cursor += dh
		}

		// Paint ribbons.
		x0 := leftX + nodeW
		x1 := rightX
		cx := (x0 + x1) / 2
		for i, e := range flowEdges {
			alpha := float32(0.34)
			if hoverSide >= 0 {
				connected := (hoverSide == 0 && e.src == hoverIdx) || (hoverSide == 1 && e.dst == hoverIdx)
				if connected {
					alpha = 0.56
				} else {
					alpha = 0.09
				}
			}
			var ribbon ui.Path
			ribbon.MoveTo(x0, srcStartY[i])
			ribbon.CubeTo(cx, srcStartY[i], cx, dstStartY[i], x1, dstStartY[i])
			ribbon.LineTo(x1, dstEndY[i])
			ribbon.CubeTo(cx, dstEndY[i], cx, srcEndY[i], x0, srcEndY[i])
			ribbon.Close()

			painter.FillPathGradient(&ribbon, ui.LinearGradient{
				From:  srcBoxes[e.src].color.Alpha(alpha),
				To:    dstBoxes[e.dst].color.Alpha(alpha),
				Angle: 90,
			})
		}

		// Paint node bars and outer labels.
		fontAttr := style.Font(p.UI.Font)
		drawSide := func(boxes []nodeBox, x float32, isLeft bool, sideID int) {
			for i, nb := range boxes {
				col := nb.color
				if hoverSide >= 0 && !(hoverSide == sideID && hoverIdx == i) {
					col = col.Alpha(0.55)
				}
				painter.Fill(ui.Rect{X: x, Y: nb.y, W: nodeW, H: nb.h}, col, 3)

				labelW := labelMargin - 12
				if labelW < 40 {
					labelW = 40
				}
				twoLine := nb.h >= 24
				lblText := nb.name
				subText := format.FormatBytes(nb.bytes)
				if isLeft {
					if twoLine {
						nameTxt := truncateTextToWidth(painter, lblText, p.UI.Font, labelW, 11, 600)
						tw := painter.ShapeText(nameTxt, style.Of(fontAttr, style.FontSize(11), style.FontWeight(600)), 0).Width
						tx := leftX - 8 - tw
						painter.RichText(tx, nb.y+nb.h/2-12, 0, ui.Span{Text: nameTxt, Style: style.Of(fontAttr, style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.Text))})
						sw := painter.ShapeText(subText, style.Of(fontAttr, style.FontSize(10)), 0).Width
						painter.RichText(leftX-8-sw, nb.y+nb.h/2+1, 0, ui.Span{Text: subText, Style: style.Of(fontAttr, style.FontSize(10), style.TextColor(style.Palette.TextMuted))})
					} else {
						subSpan := ui.Span{Text: " " + subText, Style: style.Of(fontAttr, style.FontSize(10), style.TextColor(style.Palette.TextMuted))}
						subW := painter.ShapeText(" "+subText, style.Of(fontAttr, style.FontSize(10)), 0).Width
						nameMaxW := labelW - subW
						if nameMaxW < 24 {
							nameMaxW = 24
						}
						nameTxt := truncateTextToWidth(painter, lblText, p.UI.Font, nameMaxW, 10, 0)
						nameSpan := ui.Span{Text: nameTxt, Style: style.Of(fontAttr, style.FontSize(10), style.TextColor(style.Palette.Text))}
						tw := painter.ShapeText(nameTxt, style.Of(fontAttr, style.FontSize(10)), 0).Width + subW
						painter.RichText(leftX-8-tw, nb.y+nb.h/2-6, 0, nameSpan, subSpan)
					}
				} else {
					tx := rightX + nodeW + 8
					if twoLine {
						nameTxt := truncateTextToWidth(painter, lblText, p.UI.Font, labelW, 11, 600)
						painter.RichText(tx, nb.y+nb.h/2-12, 0, ui.Span{Text: nameTxt, Style: style.Of(fontAttr, style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.Text))})
						painter.RichText(tx, nb.y+nb.h/2+1, 0, ui.Span{Text: subText, Style: style.Of(fontAttr, style.FontSize(10), style.TextColor(style.Palette.TextMuted))})
					} else {
						subSpan := ui.Span{Text: " " + subText, Style: style.Of(fontAttr, style.FontSize(10), style.TextColor(style.Palette.TextMuted))}
						subW := painter.ShapeText(" "+subText, style.Of(fontAttr, style.FontSize(10)), 0).Width
						nameMaxW := labelW - subW
						if nameMaxW < 24 {
							nameMaxW = 24
						}
						nameTxt := truncateTextToWidth(painter, lblText, p.UI.Font, nameMaxW, 10, 0)
						nameSpan := ui.Span{Text: nameTxt, Style: style.Of(fontAttr, style.FontSize(10), style.TextColor(style.Palette.Text))}
						painter.RichText(tx, nb.y+nb.h/2-6, 0, nameSpan, subSpan)
					}
				}
			}
		}

		drawSide(srcBoxes, leftX, true, 0)
		drawSide(dstBoxes, rightX, false, 1)
	})

	ui.Effect(func() {
		u.SankeyHoverSide.Get()
		u.SankeyHoverIdx.Get()
		canvas.Repaint()
	})

	canvas.Tooltip(func() string {
		side := u.SankeyHoverSide.Get()
		idx := u.SankeyHoverIdx.Get()
		if side == 0 && idx >= 0 && idx < len(srcNames) {
			return srcNames[idx] + " · " + format.FormatBytes(srcSum[idx])
		}
		if side == 1 && idx >= 0 && idx < len(dstNames) {
			return dstNames[idx] + " · " + format.FormatBytes(dstSum[idx])
		}
		return ""
	})
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

// safeClusterEnds returns valid rune-slice end indices that never bisect
// regional-indicator flag pairs, variation selectors, ZWJ sequences, or tag flags.
func safeClusterEnds(runes []rune) []int {
	var ends []int
	n := len(runes)
	i := 0
	for i < n {
		r := runes[i]
		if isRegionalIndicator(r) && i+1 < n && isRegionalIndicator(runes[i+1]) {
			i += 2
		} else {
			i++
		}
		for i < n {
			next := runes[i]
			if next == 0xFE0F || next == 0xFE0E || (next >= 0xE0020 && next <= 0xE007F) {
				i++
				continue
			}
			if next == 0x200D && i+1 < n {
				i += 2
				continue
			}
			break
		}
		ends = append(ends, i)
	}
	return ends
}

func truncateTextToWidth(painter *ui.Painter, text, fontFamily string, maxW, size float32, weight int) string {
	if maxW <= 0 || text == "" {
		return text
	}
	st := style.Of(style.Font(fontFamily), style.FontSize(size), style.FontWeight(style.Weight(weight)))
	if painter.ShapeText(text, st, 0).Width <= maxW {
		return text
	}
	runes := []rune(text)
	ends := safeClusterEnds(runes)
	lo, hi := 0, len(ends)-1
	best := "..."
	for lo <= hi {
		mid := (lo + hi) / 2
		cand := string(runes[:ends[mid]]) + "..."
		if painter.ShapeText(cand, st, 0).Width <= maxW {
			best = cand
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return best
}

func minFloat32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
