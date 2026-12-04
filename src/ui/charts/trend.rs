use crate::format::{format_bytes, format_speed, format_timestamp_short, format_timestamp_tooltip};
use crate::storage::TrendPoint;
use crate::ui::charts::monotone_area::MonotoneAreaChart;
use crate::ui::charts::{area_vertical_gradient, format_mb_tick, tooltip_card, tooltip_row};
use crate::ui::state::{TrendChartKind, TrendMetric};
use gpui_kit::component::chart::BarChart;
use gpui_kit::component::{ActiveTheme, Theme};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;
use std::hash::{Hash, Hasher};

#[derive(Debug, Clone)]
pub struct TrendBand {
    pub timestamp: i64,
    pub label: SharedString,
}

impl PartialEq for TrendBand {
    fn eq(&self, other: &Self) -> bool {
        self.timestamp == other.timestamp
    }
}

impl Eq for TrendBand {}

impl Hash for TrendBand {
    fn hash<H: Hasher>(&self, state: &mut H) {
        self.timestamp.hash(state);
    }
}

impl From<TrendBand> for SharedString {
    fn from(band: TrendBand) -> Self {
        band.label
    }
}

#[derive(Clone)]
pub struct TrendDatum {
    pub timestamp: i64,
    pub label: SharedString,
    pub tooltip_label: SharedString,
    pub download_mb: f64,
    pub upload_mb: f64,
    pub total_mb: f64,
    pub bucket_secs: f64,
}

impl TrendDatum {
    pub fn band(&self) -> TrendBand {
        TrendBand {
            timestamp: self.timestamp,
            label: self.label.clone(),
        }
    }
}

pub fn build_trend_data(points: &[TrendPoint], bucket_ms: i64, daily_fmt: bool) -> Vec<TrendDatum> {
    let bucket_secs = ((bucket_ms.max(1000)) as f64) / 1000.0;
    points
        .iter()
        .map(|pt| {
            let down = pt.download.max(0);
            let up = pt.upload.max(0);
            let total = down + up;
            TrendDatum {
                timestamp: pt.timestamp,
                label: format_timestamp_short(pt.timestamp, daily_fmt).into(),
                tooltip_label: format_timestamp_tooltip(pt.timestamp, daily_fmt).into(),
                download_mb: ((down as f64) / (1024.0 * 1024.0)).max(0.0),
                upload_mb: ((up as f64) / (1024.0 * 1024.0)).max(0.0),
                total_mb: ((total as f64) / (1024.0 * 1024.0)).max(0.0),
                bucket_secs,
            }
        })
        .collect()
}

pub fn trend_peak_and_avg(data: &[TrendDatum], metric: TrendMetric) -> (f64, f64) {
    if data.is_empty() {
        return (0.0, 0.0);
    }
    let mut sum = 0.0;
    let mut peak = 0.0f64;
    for d in data {
        let v = match metric {
            TrendMetric::Both => d.total_mb,
            TrendMetric::Download => d.download_mb,
            TrendMetric::Upload => d.upload_mb,
        };
        sum += v;
        if v > peak {
            peak = v;
        }
    }
    (peak, sum / data.len() as f64)
}

fn mb_to_rate_str(mb: f64, bucket_secs: f64) -> String {
    let bytes_per_sec = ((mb * 1024.0 * 1024.0) / bucket_secs.max(1.0)).round() as i64;
    format_speed(bytes_per_sec)
}

#[allow(clippy::too_many_arguments)]
fn build_single_series_area(
    id: &'static str,
    data: Vec<TrendDatum>,
    is_upload: bool,
    name: SharedString,
    color: Hsla,
    y_ticks: usize,
    x_ticks: usize,
    avg_mb: f64,
    appear_key: u64,
) -> AnyElement {
    let len = data.len();
    let lbl_rate: SharedString = t!("overview.chart_bucket_rate").into_owned().into();
    let series_name = name.clone();
    MonotoneAreaChart::new(id, data)
        .appear_key(appear_key)
        .x(|d| d.label.clone())
        .add_series(
            name,
            color,
            area_vertical_gradient(color, 0.34, 0.03),
            move |d| {
                if is_upload {
                    d.upload_mb
                } else {
                    d.download_mb
                }
            },
        )
        .x_axis(true)
        .grid(true)
        .grid_dashed(true)
        .y_axis(true)
        .y_tick_count(y_ticks)
        .y_tick_format(format_mb_tick)
        .when(avg_mb > 0.0, |c| c.reference_line(avg_mb))
        .tooltip_content(move |d, _, cx| {
            let t = cx.theme();
            let val = if is_upload {
                d.upload_mb
            } else {
                d.download_mb
            };
            tooltip_card(
                d.tooltip_label.clone(),
                vec![
                    tooltip_row(
                        t,
                        Some(color),
                        series_name.clone(),
                        format_mb_tick(val),
                        color,
                    ),
                    tooltip_row(
                        t,
                        None,
                        lbl_rate.clone(),
                        mb_to_rate_str(val, d.bucket_secs),
                        t.colors.muted_foreground,
                    ),
                ],
                None,
                cx,
            )
        })
        .when(len >= 2, |c| c.x_tick_count(x_ticks))
        .into_any_element()
}

#[allow(clippy::too_many_arguments)]
fn build_single_series_bar(
    id: &'static str,
    data: Vec<TrendDatum>,
    is_upload: bool,
    name: SharedString,
    color: Hsla,
    y_ticks: usize,
    x_ticks: usize,
    appear_key: u64,
) -> AnyElement {
    let len = data.len();
    BarChart::new(data)
        .id(id)
        .appear_key(appear_key)
        .band(TrendDatum::band)
        .value(move |d| {
            if is_upload {
                d.upload_mb
            } else {
                d.download_mb
            }
        })
        .fill(move |_, _, _, _| color)
        .corner_radii(Corners::all(px(3.0)))
        .name(name)
        .label_axis(true)
        .grid(true)
        .grid_dashed(true)
        .value_axis(true)
        .value_tick_count(y_ticks)
        .value_tick_format(format_mb_tick)
        .tooltip_title(|d| d.tooltip_label.clone())
        .tooltip_value(|_, v| format_mb_tick(v).into())
        .tooltip_value_color(move |_, _| color)
        .when(len >= 2, |c| c.band_tick_count(x_ticks))
        .into_any_element()
}

#[allow(clippy::too_many_arguments)]
pub fn render_trend_chart(
    theme: &Theme,
    trend_data: Vec<TrendDatum>,
    kind: TrendChartKind,
    metric: TrendMetric,
    y_ticks: usize,
    x_ticks: usize,
    appear_key: u64,
) -> AnyElement {
    let c_down = theme.colors.chart_1;
    let c_up = theme.colors.chart_2;
    let data_len = trend_data.len();
    let ticks = x_ticks.min(data_len).max(2);

    let (_, avg_val) = trend_peak_and_avg(&trend_data, metric);
    let lbl_down: SharedString = t!("common.download").into_owned().into();
    let lbl_up: SharedString = t!("common.upload").into_owned().into();
    let lbl_total: SharedString = t!("common.total").into_owned().into();
    let lbl_rate: SharedString = t!("overview.chart_bucket_rate").into_owned().into();

    match (kind, metric) {
        (TrendChartKind::Area, TrendMetric::Both) => {
            let td_down = lbl_down.clone();
            let td_up = lbl_up.clone();
            let td_total = lbl_total.clone();
            let td_rate = lbl_rate.clone();
            MonotoneAreaChart::new("ov-area-both", trend_data)
                .appear_key(appear_key)
                .x(|d| d.label.clone())
                .add_series(
                    lbl_down,
                    c_down,
                    area_vertical_gradient(c_down, 0.30, 0.02),
                    |d| d.download_mb,
                )
                .add_series(
                    lbl_up,
                    c_up,
                    area_vertical_gradient(c_up, 0.36, 0.04),
                    |d| d.upload_mb,
                )
                .grid(true)
                .grid_dashed(true)
                .y_axis(true)
                .y_tick_count(y_ticks)
                .y_tick_format(format_mb_tick)
                .when(avg_val > 0.0, |c| c.reference_line(avg_val))
                .tooltip_content(move |d, _, cx| {
                    let t = cx.theme();
                    tooltip_card(
                        d.tooltip_label.clone(),
                        vec![
                            tooltip_row(
                                t,
                                Some(c_down),
                                td_down.clone(),
                                format_mb_tick(d.download_mb),
                                c_down,
                            ),
                            tooltip_row(
                                t,
                                Some(c_up),
                                td_up.clone(),
                                format_mb_tick(d.upload_mb),
                                c_up,
                            ),
                            tooltip_row(
                                t,
                                None,
                                td_rate.clone(),
                                mb_to_rate_str(d.total_mb, d.bucket_secs),
                                t.colors.muted_foreground,
                            ),
                        ],
                        Some(tooltip_row(
                            t,
                            None,
                            td_total.clone(),
                            format_mb_tick(d.total_mb),
                            t.colors.popover_foreground,
                        )),
                        cx,
                    )
                })
                .when(data_len >= 2, |c| c.x_tick_count(ticks))
                .into_any_element()
        }
        (TrendChartKind::Area, TrendMetric::Download) => build_single_series_area(
            "ov-area-down",
            trend_data,
            false,
            lbl_down,
            c_down,
            y_ticks,
            ticks,
            avg_val,
            appear_key,
        ),
        (TrendChartKind::Area, TrendMetric::Upload) => build_single_series_area(
            "ov-area-up",
            trend_data,
            true,
            lbl_up,
            c_up,
            y_ticks,
            ticks,
            avg_val,
            appear_key,
        ),
        (TrendChartKind::Bar, TrendMetric::Both) => {
            let primary_col = theme.colors.chart_1;
            let td_down = lbl_down.clone();
            let td_up = lbl_up.clone();
            let td_total = lbl_total.clone();
            let td_rate = lbl_rate.clone();
            BarChart::new(trend_data)
                .id("ov-bar-both")
                .appear_key(appear_key)
                .band(TrendDatum::band)
                .value(|d| d.total_mb)
                .fill(move |_, _, _, _| primary_col)
                .corner_radii(Corners::all(px(3.0)))
                .grid(true)
                .grid_dashed(true)
                .label_axis(true)
                .value_axis(true)
                .value_tick_count(y_ticks)
                .value_tick_format(format_mb_tick)
                .tooltip_content(move |d, _, cx| {
                    let t = cx.theme();
                    tooltip_card(
                        d.tooltip_label.clone(),
                        vec![
                            tooltip_row(
                                t,
                                Some(c_down),
                                td_down.clone(),
                                format_mb_tick(d.download_mb),
                                c_down,
                            ),
                            tooltip_row(
                                t,
                                Some(c_up),
                                td_up.clone(),
                                format_mb_tick(d.upload_mb),
                                c_up,
                            ),
                            tooltip_row(
                                t,
                                None,
                                td_rate.clone(),
                                mb_to_rate_str(d.total_mb, d.bucket_secs),
                                t.colors.muted_foreground,
                            ),
                        ],
                        Some(tooltip_row(
                            t,
                            None,
                            td_total.clone(),
                            format_mb_tick(d.total_mb),
                            t.colors.popover_foreground,
                        )),
                        cx,
                    )
                })
                .when(data_len >= 2, |c| c.band_tick_count(ticks))
                .into_any_element()
        }
        (TrendChartKind::Bar, TrendMetric::Download) => build_single_series_bar(
            "ov-bar-down",
            trend_data,
            false,
            lbl_down,
            c_down,
            y_ticks,
            ticks,
            appear_key,
        ),
        (TrendChartKind::Bar, TrendMetric::Upload) => build_single_series_bar(
            "ov-bar-up",
            trend_data,
            true,
            lbl_up,
            c_up,
            y_ticks,
            ticks,
            appear_key,
        ),
    }
}

#[derive(Clone)]
struct SparkDatum {
    idx: SharedString,
    tooltip_title: SharedString,
    primary: f64,
    secondary: f64,
    is_speed: bool,
}

/// Renders a compact axis-free monotone cubic sparkline.
/// When `is_speed` is true, renders non-interactively for live speed telemetry.
/// When `is_speed` is false, renders interactive entity traffic trend with tooltips.
pub fn render_sparkline(
    id: &'static str,
    theme: &Theme,
    samples: &[(i64, i64, i64)],
    is_speed: bool,
    daily_fmt: bool,
) -> AnyElement {
    let c_down = theme.colors.chart_1;
    let c_up = theme.colors.chart_2;
    let scale = if is_speed { 1.0 } else { 1024.0 * 1024.0 };

    let data: Vec<SparkDatum> = samples
        .iter()
        .enumerate()
        .map(|(idx, &(ts, down, up))| SparkDatum {
            idx: idx.to_string().into(),
            tooltip_title: format_timestamp_tooltip(ts, daily_fmt).into(),
            primary: (down.max(0) as f64) / scale,
            secondary: (up.max(0) as f64) / scale,
            is_speed,
        })
        .collect();

    if data.len() < 2 {
        return div().size_full().into_any_element();
    }

    let lbl_down: SharedString = t!("common.download").into_owned().into();
    let lbl_up: SharedString = t!("common.upload").into_owned().into();
    let tip_down = lbl_down.clone();
    let tip_up = lbl_up.clone();

    let chart = MonotoneAreaChart::new(id, data)
        .appear(false)
        .interactive(!is_speed)
        .x(|d| d.idx.clone())
        .add_series(
            lbl_down,
            c_down,
            area_vertical_gradient(c_down, 0.30, 0.02),
            |d| d.primary,
        )
        .add_series(
            lbl_up,
            c_up,
            area_vertical_gradient(c_up, 0.28, 0.02),
            |d| d.secondary,
        )
        .x_axis(false)
        .y_axis(false)
        .grid(false)
        .y_padding(2.0, 0.0);

    if is_speed {
        chart.into_any_element()
    } else {
        chart
            .tooltip_content(move |d, _, cx| {
                let t = cx.theme();
                let fmt_val = |v: f64| {
                    if d.is_speed {
                        format_speed(v.round() as i64)
                    } else {
                        format_bytes((v * 1024.0 * 1024.0).round() as i64)
                    }
                };
                tooltip_card(
                    d.tooltip_title.clone(),
                    vec![
                        tooltip_row(
                            t,
                            Some(c_down),
                            tip_down.clone(),
                            fmt_val(d.primary),
                            c_down,
                        ),
                        tooltip_row(t, Some(c_up), tip_up.clone(), fmt_val(d.secondary), c_up),
                    ],
                    None,
                    cx,
                )
            })
            .into_any_element()
    }
}

#[cfg(test)]
mod tests {
    use super::TrendBand;
    use gpui_kit::SharedString;
    use std::collections::HashSet;

    #[test]
    fn trend_band_deduplicates_by_timestamp_not_display_label() {
        let b1 = TrendBand {
            timestamp: 1_700_000_000_000,
            label: SharedString::from("11-15"),
        };
        let b2 = TrendBand {
            timestamp: 1_700_021_600_000,
            label: SharedString::from("11-15"),
        };
        let b1_dup = TrendBand {
            timestamp: 1_700_000_000_000,
            label: SharedString::from("other"),
        };

        assert_ne!(b1, b2);
        assert_eq!(b1, b1_dup);

        let mut set = HashSet::new();
        assert!(set.insert(b1.clone()));
        assert!(set.insert(b2.clone()));
        assert!(!set.insert(b1_dup));
        assert_eq!(set.len(), 2);

        let s1: SharedString = b1.into();
        let s2: SharedString = b2.into();
        assert_eq!(s1.as_ref(), "11-15");
        assert_eq!(s2.as_ref(), "11-15");
    }
}
