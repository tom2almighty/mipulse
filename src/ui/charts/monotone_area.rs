use gpui_kit::component::ActiveTheme;
use gpui_kit::component::plot::label::{TEXT_GAP, TEXT_SIZE, Text, measure_text_width};
use gpui_kit::component::plot::scale::{Scale, ScaleLinear, ScalePoint};
use gpui_kit::component::plot::tooltip::{CrossLine, Dot, Tooltip, TooltipState};
use gpui_kit::component::plot::{
    AxisText, Grid, PathCache, PathCaches, Plot, PlotAppear, PlotAxis, PlotElement, PlotLabel,
    ShapeKey, origin_point,
};
use gpui_kit::*;
use std::hash::{DefaultHasher, Hash, Hasher};
use std::rc::Rc;

const HOVER_DOT_SIZE: Pixels = px(8.0);
const HOVER_HALO_SIZE: Pixels = px(20.0);
const AXIS_GAP: f32 = TEXT_SIZE + TEXT_GAP * 4.0;
const MIN_VALUE_AXIS_GAP: f32 = 32.0;

struct AreaSeries<T> {
    y: Rc<dyn Fn(&T) -> f64>,
    stroke: Hsla,
    fill: Background,
    name: SharedString,
}

type LabelFn<T> = Rc<dyn Fn(&T) -> SharedString>;
type TooltipContentFn<T> = Rc<dyn Fn(&T, &mut Window, &mut App) -> AnyElement>;
pub(crate) type CubicSegment = ((f32, f32), (f32, f32), (f32, f32));

/// Monotone cubic Hermite (Fritsch-Carlson) area chart built directly on `gpui_kit::component::plot::Plot`.
///
/// Guarantees C¹ smooth curves without cubic spline overshoot, so values dropping sharply to `0`
/// never dip below the `0B` baseline.
pub struct MonotoneAreaChart<T: 'static> {
    data: Vec<T>,
    x: Option<LabelFn<T>>,
    series: Vec<AreaSeries<T>>,
    x_axis: bool,
    y_axis: bool,
    grid: bool,
    grid_dashed: bool,
    y_tick_count: usize,
    x_tick_count: Option<usize>,
    y_tick_format: Option<Rc<dyn Fn(f64) -> SharedString>>,
    reference_lines: Vec<f64>,
    y_padding: (f32, f32),
    y_label_gap: f32,
    id: ElementId,
    interactive: bool,
    appear_enabled: bool,
    appear_gen: u64,
    appear_cur: PlotAppear,
    tooltip_title: Option<LabelFn<T>>,
    tooltip_content: Option<TooltipContentFn<T>>,
}

impl<T: 'static> MonotoneAreaChart<T> {
    pub fn new<I>(id: impl Into<ElementId>, data: I) -> Self
    where
        I: IntoIterator<Item = T>,
    {
        Self {
            data: data.into_iter().collect(),
            x: None,
            series: Vec::new(),
            x_axis: true,
            y_axis: true,
            grid: true,
            grid_dashed: true,
            y_tick_count: 5,
            x_tick_count: None,
            y_tick_format: None,
            reference_lines: Vec::new(),
            y_padding: (10.0, 0.0),
            y_label_gap: MIN_VALUE_AXIS_GAP,
            id: id.into(),
            interactive: true,
            appear_enabled: true,
            appear_gen: 0,
            appear_cur: PlotAppear::complete(),
            tooltip_title: None,
            tooltip_content: None,
        }
    }

    pub fn interactive(mut self, interactive: bool) -> Self {
        self.interactive = interactive;
        self
    }

    pub fn appear(mut self, enabled: bool) -> Self {
        self.appear_enabled = enabled;
        self
    }

    pub fn appear_key(mut self, key: impl Hash) -> Self {
        let mut h = DefaultHasher::new();
        key.hash(&mut h);
        self.appear_gen = h.finish();
        self
    }

    pub fn x(mut self, x: impl Fn(&T) -> SharedString + 'static) -> Self {
        self.x = Some(Rc::new(x));
        self
    }

    pub fn add_series(
        mut self,
        name: impl Into<SharedString>,
        stroke: Hsla,
        fill: impl Into<Background>,
        y: impl Fn(&T) -> f64 + 'static,
    ) -> Self {
        self.series.push(AreaSeries {
            y: Rc::new(y),
            stroke,
            fill: fill.into(),
            name: name.into(),
        });
        self
    }

    pub fn x_axis(mut self, show: bool) -> Self {
        self.x_axis = show;
        self
    }

    pub fn y_axis(mut self, show: bool) -> Self {
        self.y_axis = show;
        self
    }

    pub fn grid(mut self, show: bool) -> Self {
        self.grid = show;
        self
    }

    pub fn grid_dashed(mut self, dashed: bool) -> Self {
        self.grid_dashed = dashed;
        self
    }

    pub fn y_tick_count(mut self, count: usize) -> Self {
        self.y_tick_count = count.max(2);
        self
    }

    pub fn x_tick_count(mut self, count: usize) -> Self {
        self.x_tick_count = Some(count);
        self
    }

    pub fn y_tick_format<S: Into<SharedString> + 'static>(
        mut self,
        f: impl Fn(f64) -> S + 'static,
    ) -> Self {
        self.y_tick_format = Some(Rc::new(move |v| f(v).into()));
        self
    }

    pub fn reference_line(mut self, value: f64) -> Self {
        self.reference_lines.push(value);
        self
    }

    pub fn y_padding(mut self, top: f32, bottom: f32) -> Self {
        self.y_padding = (top, bottom);
        self
    }

    pub fn tooltip_content<E: IntoElement>(
        mut self,
        content: impl Fn(&T, &mut Window, &mut App) -> E + 'static,
    ) -> Self {
        self.tooltip_content = Some(Rc::new(move |d, w, cx| {
            content(d, w, cx).into_any_element()
        }));
        self
    }

    fn plot_left(&self) -> f32 {
        if self.y_axis { self.y_label_gap } else { 0.0 }
    }

    fn scales(
        &self,
        bounds: Bounds<Pixels>,
    ) -> Option<(ScalePoint<SharedString>, ScaleLinear<f64>, f64)> {
        let x_fn = self.x.as_ref()?;
        if self.series.is_empty() || self.data.is_empty() {
            return None;
        }
        let width = bounds.size.width.as_f32();
        let axis_gap = if self.x_axis { AXIS_GAP } else { 0.0 };
        let height = (bounds.size.height.as_f32() - axis_gap).max(1.0);
        let left = self.plot_left();
        let len = self.data.len();

        let x = ScalePoint::new(self.data.iter().map(|d| x_fn(d)), [left, width.max(left)]);
        let mut max_v = 0.0f64;
        for d in &self.data {
            for s in &self.series {
                let v = (s.y)(d);
                if v.is_finite() && v > max_v {
                    max_v = v;
                }
            }
        }
        let domain_hi = if max_v <= 0.0 { 1.0 } else { max_v };
        let y = ScaleLinear::new(
            vec![0.0, domain_hi],
            [height - self.y_padding.1, self.y_padding.0],
        );
        let _ = len;
        Some((x, y, domain_hi))
    }

    fn tick_positions(&self, height: f32) -> Vec<f32> {
        let count = self.y_tick_count.max(2);
        (0..count)
            .map(|i| height * i as f32 / (count - 1) as f32)
            .collect()
    }

    fn value_at(&self, y: f32, height: f32, domain_hi: f64) -> f64 {
        let bottom = height - self.y_padding.1;
        let top = self.y_padding.0;
        if (bottom - top).abs() < 1e-6 {
            return 0.0;
        }
        (domain_hi * ((bottom - y) / (bottom - top)) as f64).max(0.0)
    }

    fn position_of(&self, value: f64, height: f32, domain_hi: f64) -> f32 {
        let bottom = height - self.y_padding.1;
        let top = self.y_padding.0;
        if domain_hi <= 0.0 {
            return bottom;
        }
        bottom - (value / domain_hi) as f32 * (bottom - top)
    }

    fn y_tick_labels(&self, height: f32, domain_hi: f64) -> Vec<(f32, SharedString)> {
        self.tick_positions(height)
            .into_iter()
            .map(|y| {
                let val = self.value_at(y, height, domain_hi);
                let text = match &self.y_tick_format {
                    Some(fmt) => fmt(val),
                    None => format!("{val:.1}").into(),
                };
                (y, text)
            })
            .collect()
    }
}

/// Computes Fritsch-Carlson monotone cubic Bezier segments `(c1, c2, p2)` for `(x_i, y_i)`
/// pairs (in pixel coordinates where `y0_baseline` is the bottom `0B` axis).
///
/// Any sharp drop to the baseline has clamped zero tangents and clamped control points,
/// preventing spline overshoot below `y0_baseline`.
pub(crate) fn monotone_cubic_segments(pts: &[(f32, f32)], y0_baseline: f32) -> Vec<CubicSegment> {
    let n = pts.len();
    if n < 2 {
        return Vec::new();
    }

    let mut dx = Vec::with_capacity(n - 1);
    let mut delta = Vec::with_capacity(n - 1);
    for i in 0..n - 1 {
        let d_x = (pts[i + 1].0 - pts[i].0).max(1e-4);
        let d_y = pts[i + 1].1 - pts[i].1;
        dx.push(d_x);
        delta.push(d_y / d_x);
    }

    let mut m = vec![0.0f32; n];
    m[0] = delta[0];
    m[n - 1] = delta[n - 2];

    for i in 1..n - 1 {
        let d0 = delta[i - 1];
        let d1 = delta[i];
        if d0 * d1 <= 0.0 || d0.abs() < 1e-9 || d1.abs() < 1e-9 {
            m[i] = 0.0;
        } else {
            let w1 = 2.0 * dx[i] + dx[i - 1];
            let w2 = dx[i] + 2.0 * dx[i - 1];
            m[i] = (w1 + w2) / (w1 / d0 + w2 / d1);
        }
    }

    let mut segs = Vec::with_capacity(n - 1);
    for i in 0..n - 1 {
        let p1 = pts[i];
        let p2 = pts[i + 1];
        let h = dx[i];
        let d = delta[i];

        if d.abs() < 1e-9 {
            let y_lo = p1.1.min(y0_baseline);
            let y_hi = p2.1.min(y0_baseline);
            segs.push(((p1.0 + h / 3.0, y_lo), (p2.0 - h / 3.0, y_hi), (p2.0, y_hi)));
            continue;
        }

        let mut alpha = m[i] / d;
        let mut beta = m[i + 1] / d;
        if alpha < 0.0 {
            alpha = 0.0;
        }
        if beta < 0.0 {
            beta = 0.0;
        }
        let r2 = alpha * alpha + beta * beta;
        if r2 > 9.0 {
            let tau = 3.0 / r2.sqrt();
            alpha *= tau;
            beta *= tau;
        }
        let m1 = alpha * d;
        let m2 = beta * d;

        let y_min = p1.1.min(p2.1);
        let y_max = p1.1.max(p2.1).min(y0_baseline);

        let c1x = p1.0 + h / 3.0;
        let c1y = (p1.1 + m1 * h / 3.0).clamp(y_min, y_max);
        let c2x = p2.0 - h / 3.0;
        let c2y = (p2.1 - m2 * h / 3.0).clamp(y_min, y_max);
        segs.push(((c1x, c1y), (c2x, c2y), (p2.0, p2.1.min(y0_baseline))));
    }
    segs
}

fn build_monotone_paths(
    pts: &[(f32, f32)],
    y0_baseline: f32,
    bounds: &Bounds<Pixels>,
) -> (Option<Path>, Option<Path>) {
    if pts.is_empty() {
        return (None, None);
    }
    let origin = bounds.origin;
    let mut area_builder = PathBuilder::fill();
    let mut line_builder = PathBuilder::stroke(px(1.5));

    let first = origin_point(px(pts[0].0), px(pts[0].1.min(y0_baseline)), origin);
    area_builder.move_to(first);
    line_builder.move_to(first);

    if pts.len() == 1 {
        return (area_builder.build().ok(), line_builder.build().ok());
    }

    let segs = monotone_cubic_segments(pts, y0_baseline);
    for (c1, c2, p2) in segs {
        let gp_c1 = origin_point(px(c1.0), px(c1.1), origin);
        let gp_c2 = origin_point(px(c2.0), px(c2.1), origin);
        let gp_p2 = origin_point(px(p2.0), px(p2.1), origin);
        area_builder.cubic_bezier_to(gp_p2, gp_c1, gp_c2);
        line_builder.cubic_bezier_to(gp_p2, gp_c1, gp_c2);
    }

    let last_x = pts.last().map(|p| p.0).unwrap_or(pts[0].0);
    area_builder.line_to(origin_point(px(last_x), px(y0_baseline), origin));
    area_builder.line_to(origin_point(px(pts[0].0), px(y0_baseline), origin));
    area_builder.close();

    (area_builder.build().ok(), line_builder.build().ok())
}

fn paint_cached_series(
    pts: &[(f32, f32)],
    y0_baseline: f32,
    bounds: &Bounds<Pixels>,
    style: (Background, Hsla),
    fill_cache: &mut PathCache,
    line_cache: &mut PathCache,
    window: &mut Window,
) {
    let (fill, stroke) = style;
    let mut key = ShapeKey::new(("monotone_area", y0_baseline.to_bits()));
    for &(x, y) in pts {
        key.f32(x).f32(y);
    }
    let key = key.finish();

    let mut stashed_line: Option<Option<Path>> = None;
    let fill_path = fill_cache.get(key, bounds.origin, || {
        let (area, line) = build_monotone_paths(pts, y0_baseline, bounds);
        stashed_line = Some(line);
        area
    });
    let line_path = line_cache.get(key, bounds.origin, || {
        stashed_line
            .take()
            .unwrap_or_else(|| build_monotone_paths(pts, y0_baseline, bounds).1)
    });

    if let Some(area) = fill_path {
        window.paint_path(area, fill);
    }
    if let Some(line) = line_path {
        window.paint_path(line, stroke);
    }
}

fn labeled_indices(len: usize, label_count: Option<usize>) -> Vec<bool> {
    match label_count {
        Some(count) => {
            let mut labeled = vec![false; len];
            match count {
                0 => {}
                1 if len > 0 => labeled[0] = true,
                c if c >= len => labeled.fill(true),
                c => {
                    for k in 0..c {
                        let ix = (k as f32 * (len - 1) as f32 / (c - 1) as f32).round() as usize;
                        labeled[ix] = true;
                    }
                }
            }
            labeled
        }
        None => vec![true; len],
    }
}

fn reveal_mask(bounds: Bounds<Pixels>, left: f32, progress: f32) -> Option<ContentMask<Pixels>> {
    if progress >= 1.0 {
        return None;
    }
    let bleed = HOVER_DOT_SIZE / 2.0;
    let start = bounds.left() + px(left) - bleed;
    let end = start + (bounds.right() + bleed - start) * progress.max(0.0);
    Some(ContentMask {
        bounds: Bounds::from_corners(
            point(bounds.left() - bleed, bounds.top() - bleed),
            point(end, bounds.bottom() + bleed),
        ),
    })
}

impl<T: 'static> IntoElement for MonotoneAreaChart<T> {
    type Element = PlotElement<Self>;

    fn into_element(self) -> Self::Element {
        PlotElement::new(self)
    }
}

impl<T: 'static> Plot for MonotoneAreaChart<T> {
    fn prepaint(
        &mut self,
        bounds: Bounds<Pixels>,
        window: &mut Window,
        _cx: &mut App,
    ) -> Vec<AnyElement> {
        if self.y_axis
            && let Some((_, _, domain_hi)) = self.scales(bounds)
        {
            let axis_gap = if self.x_axis { AXIS_GAP } else { 0.0 };
            let height = (bounds.size.height.as_f32() - axis_gap).max(1.0);
            let gap = self
                .y_tick_labels(height, domain_hi)
                .into_iter()
                .map(|(_, txt)| measure_text_width(&txt, px(TEXT_SIZE), window) + TEXT_GAP * 2.0)
                .fold(MIN_VALUE_AXIS_GAP, f32::max);
            self.y_label_gap = gap;
        }
        vec![]
    }

    fn paint(&mut self, bounds: Bounds<Pixels>, window: &mut Window, cx: &mut App) {
        let Some(x_fn) = self.x.as_ref() else {
            return;
        };
        let Some((x_scale, y_scale, domain_hi)) = self.scales(bounds) else {
            return;
        };

        let axis_gap = if self.x_axis { AXIS_GAP } else { 0.0 };
        let height = (bounds.size.height.as_f32() - axis_gap).max(1.0);
        let left = self.plot_left();
        let plot_bounds = Bounds {
            origin: bounds.origin + point(px(left), px(0.0)),
            size: Size::new((bounds.size.width - px(left)).max(px(0.0)), px(height)),
        };

        let mut axis = PlotAxis::new().stroke(cx.theme().border);
        if self.x_axis {
            let len = self.data.len();
            let labeled = labeled_indices(len, self.x_tick_count);
            let color = cx.theme().muted_foreground;
            let labels = self.data.iter().enumerate().filter_map(|(i, d)| {
                if !labeled.get(i).copied().unwrap_or(false) {
                    return None;
                }
                let tick = x_scale.tick_at(i)? - left;
                let align = match i {
                    0 if len == 1 => TextAlign::Center,
                    0 => TextAlign::Left,
                    i if i + 1 == len => TextAlign::Right,
                    _ => TextAlign::Center,
                };
                Some(AxisText::new(x_fn(d), tick, color).align(align))
            });
            axis = axis.x(height).x_label(labels);
        }
        let axis_bounds = Bounds {
            origin: bounds.origin + point(px(left), px(0.0)),
            size: Size::new(
                (bounds.size.width - px(left)).max(px(0.0)),
                bounds.size.height,
            ),
        };
        axis.paint(&axis_bounds, window, cx);

        if self.grid {
            let mut rows = self.tick_positions(height);
            rows.pop();
            let grid = Grid::new().y(rows).stroke(cx.theme().chart_grid);
            let grid = if self.grid_dashed {
                grid.dash_array(&[px(4.0), px(2.0)])
            } else {
                grid
            };
            grid.paint(&plot_bounds, window);
        }

        let series_pts: Vec<Vec<(f32, f32)>> = self
            .series
            .iter()
            .map(|s| {
                self.data
                    .iter()
                    .enumerate()
                    .filter_map(|(i, d)| {
                        let px_x = x_scale.tick_at(i)?;
                        let val = (s.y)(d).max(0.0);
                        let px_y = y_scale.tick(&val)?;
                        Some((px_x, px_y))
                    })
                    .collect()
            })
            .collect();

        let y0 = height - self.y_padding.1;
        let reveal = reveal_mask(bounds, left, self.appear_cur.progress());
        let caches = PathCaches::for_paint("monotone-areas", window, cx);
        let fills_strokes: Vec<(Background, Hsla)> =
            self.series.iter().map(|s| (s.fill, s.stroke)).collect();

        window.with_content_mask(reveal, |window| {
            caches.update(cx, |caches, _| {
                for (i, pts) in series_pts.iter().enumerate() {
                    let (fill_cache, line_cache) = caches.slot_pair(i);
                    paint_cached_series(
                        pts,
                        y0,
                        &bounds,
                        fills_strokes[i],
                        fill_cache,
                        line_cache,
                        window,
                    );
                }
            });
        });

        let ref_rows: Vec<f32> = self
            .reference_lines
            .iter()
            .filter_map(|v| {
                let y = self.position_of(*v, height, domain_hi);
                (0.0..=height).contains(&y).then_some(y)
            })
            .collect();
        if !ref_rows.is_empty() {
            Grid::new()
                .y(ref_rows)
                .stroke(cx.theme().muted_foreground)
                .dash_array(&[px(4.0), px(2.0)])
                .paint(&plot_bounds, window);
        }

        if self.y_axis {
            let color = cx.theme().muted_foreground;
            let labels: Vec<Text> = self
                .y_tick_labels(height, domain_hi)
                .into_iter()
                .map(|(y, text)| {
                    let top = (y - TEXT_SIZE / 2.0).clamp(0.0, (height - TEXT_SIZE).max(0.0));
                    Text::new(text, point(self.y_label_gap - TEXT_GAP * 2.0, top), color)
                        .align(TextAlign::Right)
                })
                .collect();
            PlotLabel::new(labels).paint(&bounds, window, cx);
        }
    }

    fn id(&self) -> Option<ElementId> {
        Some(self.id.clone())
    }

    fn interactive(&self) -> bool {
        self.interactive
    }

    fn appear(&mut self, appear: PlotAppear, _window: &mut Window, _cx: &mut App) {
        self.appear_cur = appear;
    }

    fn appear_generation(&self) -> Option<u64> {
        self.appear_enabled.then_some(self.appear_gen)
    }

    fn tooltip_state(
        &self,
        position: Point<Pixels>,
        bounds: Bounds<Pixels>,
        _cx: &App,
    ) -> Option<TooltipState> {
        let (x_scale, y_scale, _) = self.scales(bounds)?;
        let axis_gap = if self.x_axis { AXIS_GAP } else { 0.0 };
        if position.y.as_f32() > bounds.size.height.as_f32() - axis_gap
            || position.x.as_f32() < self.plot_left()
        {
            return None;
        }
        let index = x_scale.nearest_index(position.x.as_f32());
        let d = self.data.get(index)?;
        let x_tick = x_scale.tick_at(index)?;
        let dots = self
            .series
            .iter()
            .filter_map(|s| Some(point(px(x_tick), px(y_scale.tick(&(s.y)(d).max(0.0))?))))
            .collect();
        Some(TooltipState::new(
            index,
            point(px(x_tick), position.y),
            dots,
        ))
    }

    fn tooltip(
        &self,
        state: &TooltipState,
        cursor: Point<Pixels>,
        bounds: Bounds<Pixels>,
        window: &mut Window,
        cx: &mut App,
    ) -> Option<AnyElement> {
        let x_fn = self.x.as_ref()?;
        let d = self.data.get(state.index)?;
        let dot_stroke = cx.theme().background;
        let axis_gap = if self.x_axis { AXIS_GAP } else { 0.0 };

        let mut tooltip = Tooltip::new(cursor, bounds.size)
            .gap(px(8.0))
            .cross_line(
                CrossLine::new(state.cross_line).height(bounds.size.height.as_f32() - axis_gap),
            )
            .dots(state.dots.iter().enumerate().map(|(i, p)| {
                let col = self
                    .series
                    .get(i)
                    .map(|s| s.stroke)
                    .unwrap_or_else(|| cx.theme().chart_1);
                Dot::new(*p)
                    .size(HOVER_DOT_SIZE)
                    .halo(HOVER_HALO_SIZE)
                    .stroke(dot_stroke)
                    .fill(col)
            }));

        if let Some(content_fn) = &self.tooltip_content {
            tooltip = tooltip.child(content_fn(d, window, cx));
        } else {
            let title = self
                .tooltip_title
                .as_ref()
                .map(|f| f(d))
                .unwrap_or_else(|| x_fn(d));
            tooltip = tooltip.title(title);
            for s in &self.series {
                let v = (s.y)(d).max(0.0);
                let val_txt = match &self.y_tick_format {
                    Some(fmt) => fmt(v),
                    None => format!("{v:.1}").into(),
                };
                tooltip = tooltip.row(s.stroke, s.name.clone(), val_txt);
            }
        }
        Some(tooltip.into_any_element())
    }
}

#[cfg(test)]
mod tests {
    use super::monotone_cubic_segments;

    fn eval_cubic_y(p1y: f32, c1y: f32, c2y: f32, p2y: f32, t: f32) -> f32 {
        let u = 1.0 - t;
        u * u * u * p1y + 3.0 * u * u * t * c1y + 3.0 * u * t * t * c2y + t * t * t * p2y
    }

    #[test]
    fn monotone_spline_never_overshoots_baseline_or_peaks() {
        // Simulate pixel Y where 200.0 is baseline (0B) and 20.0 is peak.
        let baseline = 200.0f32;
        let pts = vec![
            (0.0, 200.0),
            (50.0, 20.0),
            (100.0, 200.0),
            (150.0, 200.0),
            (200.0, 100.0),
            (250.0, 200.0),
        ];
        let segs = monotone_cubic_segments(&pts, baseline);
        assert_eq!(segs.len(), pts.len() - 1);

        let mut has_curved_interior = false;
        for (i, (c1, c2, p2)) in segs.iter().enumerate() {
            let p1 = pts[i];
            let seg_lo = p1.1.min(p2.1) - 1e-4;
            let seg_hi = p1.1.max(p2.1).min(baseline) + 1e-4;
            for step in 0..=20 {
                let t = step as f32 / 20.0;
                let y = eval_cubic_y(p1.1, c1.1, c2.1, p2.1, t);
                assert!(
                    y <= baseline + 1e-4,
                    "curve dipped below 0B baseline at seg {i} t={t}: y={y} > {baseline}"
                );
                assert!(
                    (seg_lo..=seg_hi).contains(&y),
                    "curve escaped monotone bounds [{seg_lo}, {seg_hi}] at seg {i} t={t}: y={y}"
                );
            }
            let mid_linear = 0.5 * (p1.1 + p2.1);
            let mid_cubic = eval_cubic_y(p1.1, c1.1, c2.1, p2.1, 0.5);
            if (mid_cubic - mid_linear).abs() > 1.0 {
                has_curved_interior = true;
            }
        }
        assert!(
            has_curved_interior,
            "expected smooth non-linear curvature on transitions"
        );
    }
}
