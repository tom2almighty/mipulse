use crate::format::{format_bytes, format_percent, format_speed, format_timestamp_short};
use crate::i18n;
use crate::mihomo::{
    DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL, DNS_MODE_REDIR_HOST,
};
use crate::storage::{AggregatedRow, Dimension, OverviewStats, TrendPoint};
use crate::ui::components::{
    Palette, card_surface, emoji_text, empty_state, icon_tab, lucide, progress_bar, section_header,
    status_pill,
};
use crate::ui::{MiPulseApp, OverviewInsightTab, TimeRange, TrendChartKind, TrendMetric};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::chart::{AreaChart, BarChart, PieChart};
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::tab::{Tab, TabBar};
use gpui_kit::component::{ActiveTheme, Icon, Sizable, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

#[derive(Clone)]
struct TrendDatum {
    label: SharedString,
    download_mb: f64,
    upload_mb: f64,
    total_mb: f64,
}

#[derive(Clone)]
struct PieDatum {
    label: SharedString,
    value: f32,
    bytes_label: SharedString,
    share_label: SharedString,
    color: Hsla,
}

fn format_mb_tick(mb: f64) -> String {
    let bytes = (mb.max(0.0) * 1024.0 * 1024.0).round() as i64;
    format_bytes(bytes)
}

#[inline(never)]
pub fn render_overview(
    app: &mut MiPulseApp,
    is_compact: bool,
    viewport_width: Pixels,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let ui_cfg = app.state.core.config().ui;
    let p = Palette::from_theme(&theme, &ui_cfg);
    let live = app
        .state
        .collector
        .aggregated_status(app.selected_backend_id);
    let now_ms = chrono::Utc::now().timestamp_millis();
    let (start_ms, end_ms, bucket_ms, use_summary, daily_fmt) =
        app.time_range.query_params(now_ms, app.custom_range_ms);
    let buf = app.state.collector.snapshot_buffer();
    let domain_grouping = app.state.config.read().monitor.domain_grouping_enabled;

    let overview: OverviewStats = app
        .state
        .storage
        .query_overview(
            app.selected_backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            &buf,
        )
        .unwrap_or_default();

    let trend: Vec<TrendPoint> = app
        .state
        .storage
        .query_trend(
            app.selected_backend_id,
            start_ms,
            end_ms,
            bucket_ms,
            use_summary,
            &app.overview_dns_filter,
            &buf,
        )
        .unwrap_or_default();

    let active_breakdown_dim = match app.overview_insight_tab {
        OverviewInsightTab::Outbounds => Dimension::Outbound,
        OverviewInsightTab::Processes => Dimension::Process,
        OverviewInsightTab::Hosts => Dimension::Host,
    };

    let breakdown_rows: Vec<AggregatedRow> = app
        .state
        .storage
        .query_aggregate(
            app.selected_backend_id,
            active_breakdown_dim,
            start_ms,
            end_ms,
            use_summary,
            &app.overview_dns_filter,
            domain_grouping && active_breakdown_dim == Dimension::Host,
            &buf,
        )
        .unwrap_or_default()
        .into_iter()
        .take(12)
        .collect();

    let dns_rows: Vec<AggregatedRow> = app
        .state
        .storage
        .query_aggregate(
            app.selected_backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            &buf,
        )
        .unwrap_or_default();

    let trend_data: Vec<TrendDatum> = trend
        .iter()
        .map(|pt| {
            let total = pt.download + pt.upload;
            TrendDatum {
                label: format_timestamp_short(pt.timestamp, daily_fmt).into(),
                download_mb: (pt.download as f64) / (1024.0 * 1024.0),
                upload_mb: (pt.upload as f64) / (1024.0 * 1024.0),
                total_mb: (total as f64) / (1024.0 * 1024.0),
            }
        })
        .collect();

    let dns_total: i64 = dns_rows.iter().map(|r| r.total).sum::<i64>().max(1);
    let pie_data: Vec<PieDatum> = dns_rows
        .iter()
        .filter(|r| r.total > 0)
        .map(|r| {
            let (label, color) = match r.label.as_str() {
                DNS_MODE_FAKE_IP => (s.dns_fakeip, p.info),
                DNS_MODE_FAKE_IP_UNRESOLVED => (s.dns_unresolved, p.warning),
                DNS_MODE_REDIR_HOST => ("Redir-Host", p.violet),
                _ => (s.dns_normal, p.success),
            };
            let share = (r.total as f64 / dns_total as f64) * 100.0;
            PieDatum {
                label: label.into(),
                value: (r.total as f64 / (1024.0 * 1024.0)).max(0.01) as f32,
                bytes_label: format_bytes(r.total).into(),
                share_label: format!("{share:.0}%").into(),
                color,
            }
        })
        .collect();

    let range_bar = TabBar::new("ov-range-tabs")
        .segmented()
        .last_empty_space(div())
        .when_some(app.time_range.preset_index(), |bar, ix| {
            bar.selected_index(ix)
        })
        .child(Tab::new().label(s.range_1h))
        .child(Tab::new().label(s.range_24h))
        .child(Tab::new().label(s.range_7d))
        .child(Tab::new().label(s.range_30d))
        .child(Tab::new().label(s.range_all))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            if let Some(&tr) = TimeRange::PRESETS.get(*idx) {
                this.time_range = tr;
                cx.notify();
            }
        }));

    let date_picker = div().w(px(if is_compact { 196.0 } else { 216.0 })).child(
        DatePicker::new(&app.data_date_picker)
            .small()
            .cleanable(true)
            .placeholder(s.range_custom_placeholder),
    );

    let time_controls = h_flex()
        .flex_wrap()
        .items_center()
        .gap_2()
        .child(range_bar)
        .child(date_picker);

    let header_title = h_flex()
        .items_center()
        .gap_2p5()
        .flex_shrink_0()
        .child(
            div()
                .text_lg()
                .font_weight(FontWeight::BOLD)
                .child(s.nav_overview),
        )
        .child(status_pill(
            &p,
            if live.connected {
                if live.mihomo_version.is_empty() {
                    s.connected.to_string()
                } else {
                    live.mihomo_version.clone()
                }
            } else {
                s.disconnected.to_string()
            },
            if live.connected { p.success } else { p.muted },
        ));

    let header: AnyElement = if is_compact || viewport_width < px(1060.0) {
        v_flex()
            .gap_2()
            .flex_shrink_0()
            .child(header_title)
            .child(time_controls)
            .into_any_element()
    } else {
        h_flex()
            .flex_shrink_0()
            .items_center()
            .justify_between()
            .gap_3()
            .child(header_title)
            .child(time_controls)
            .into_any_element()
    };

    let summary_strip = render_summary_strip(
        &p,
        s,
        live.download_speed,
        live.upload_speed,
        live.active_connections,
        &overview,
        is_compact,
    );

    let sidebar_w = if is_compact {
        0.0
    } else if app.sidebar_collapsed {
        66.0
    } else {
        228.0
    };
    let content_w =
        (viewport_width.as_f32() - sidebar_w - if is_compact { 24.0 } else { 40.0 }).max(300.0);

    let single_screen_desktop = !is_compact && content_w >= 760.0;
    let trend_card = render_trend_card(
        app,
        &p,
        s,
        trend_data,
        is_compact,
        single_screen_desktop,
        content_w,
        cx,
    );

    let breakdown_card = render_breakdown_card(
        app,
        &p,
        s,
        active_breakdown_dim,
        breakdown_rows,
        overview.total_bytes,
        is_compact,
        single_screen_desktop,
        cx,
    );
    let attribution_card =
        render_attribution_card(&p, s, pie_data, &overview, !single_screen_desktop);

    if single_screen_desktop {
        // Single-screen desktop dashboard: zero outer scrollbar, internal scroll inside breakdown card!
        let insights_row = h_flex()
            .h(px(244.0))
            .flex_shrink_0()
            .gap_3p5()
            .items_stretch()
            .child(breakdown_card)
            .child(attribution_card);

        v_flex()
            .size_full()
            .p_5()
            .gap_3()
            .overflow_hidden()
            .child(header)
            .child(summary_strip)
            .child(trend_card)
            .child(insights_row)
            .into_any_element()
    } else {
        let insights_stack = v_flex()
            .flex_shrink_0()
            .gap_3()
            .child(breakdown_card)
            .child(attribution_card);

        v_flex()
            .size_full()
            .overflow_y_scrollbar()
            .px_3()
            .pt_3()
            .pb(px(if is_compact { 94.0 } else { 20.0 }))
            .gap_3()
            .child(header)
            .child(summary_strip)
            .child(trend_card)
            .child(insights_stack)
            .into_any_element()
    }
}

/// Sleek unified summary ribbon on desktop (saves vertical space and lowers visual clutter)
/// and crisp 2x2 grid on narrow mobile viewports.
#[inline(never)]
fn render_summary_strip(
    p: &Palette,
    s: &'static i18n::Strings,
    down_speed: i64,
    up_speed: i64,
    active_conns: usize,
    overview: &OverviewStats,
    is_compact: bool,
) -> AnyElement {
    let fake_sub = if overview.unresolved_fake_ip_bytes > 0 {
        format!(
            "{} · {} {}",
            format_bytes(overview.fake_ip_bytes),
            s.dns_unresolved,
            format_bytes(overview.unresolved_fake_ip_bytes)
        )
    } else {
        format_bytes(overview.fake_ip_bytes)
    };

    let conn_sub = format!(
        "{} {} · {} {}",
        overview.process_count, s.dim_process, overview.host_count, s.dim_host
    );

    if is_compact {
        let cell = |icon: IconName, accent: Hsla, title: &str, primary: String, sub: String| {
            card_surface(p)
                .flex_1()
                .min_w_0()
                .p_3()
                .gap_1()
                .child(
                    h_flex()
                        .items_center()
                        .justify_between()
                        .gap_1p5()
                        .child(
                            div()
                                .text_xs()
                                .text_color(p.muted)
                                .truncate()
                                .child(title.to_string()),
                        )
                        .child(lucide(icon, 13.0, accent)),
                )
                .child(
                    div()
                        .text_base()
                        .font_weight(FontWeight::BOLD)
                        .text_color(p.foreground)
                        .truncate()
                        .child(primary),
                )
                .child(div().text_xs().text_color(p.muted).truncate().child(sub))
        };

        return v_flex()
            .flex_shrink_0()
            .gap_2()
            .child(
                h_flex()
                    .gap_2()
                    .child(cell(
                        IconName::Gauge,
                        p.info,
                        s.kpi_realtime_speed,
                        format!("↓ {}", format_speed(down_speed)),
                        format!("↑ {}", format_speed(up_speed)),
                    ))
                    .child(cell(
                        IconName::Zap,
                        p.success,
                        s.kpi_total_traffic,
                        format_bytes(overview.total_bytes),
                        format!(
                            "↓{} ↑{}",
                            format_bytes(overview.total_download),
                            format_bytes(overview.total_upload)
                        ),
                    )),
            )
            .child(
                h_flex()
                    .gap_2()
                    .child(cell(
                        IconName::Radio,
                        p.warning,
                        s.kpi_fakeip_ratio,
                        format_percent(overview.fake_ip_ratio),
                        fake_sub,
                    ))
                    .child(cell(
                        IconName::Network,
                        p.info,
                        s.kpi_active_connections,
                        active_conns.to_string(),
                        conn_sub,
                    )),
            )
            .into_any_element();
    }

    let segment = |icon: IconName,
                   accent: Hsla,
                   title: &str,
                   primary: String,
                   sub: String,
                   with_divider: bool| {
        v_flex()
            .flex_1()
            .min_w_0()
            .px_4()
            .py_2()
            .gap_0p5()
            .when(with_divider, |el| {
                el.border_r_1().border_color(p.border_subtle)
            })
            .child(
                h_flex()
                    .items_center()
                    .gap_1p5()
                    .child(lucide(icon, 13.0, accent))
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(p.muted)
                            .truncate()
                            .child(title.to_string()),
                    ),
            )
            .child(
                div()
                    .text_base()
                    .font_weight(FontWeight::BOLD)
                    .text_color(p.foreground)
                    .truncate()
                    .child(primary),
            )
            .child(div().text_xs().text_color(p.muted).truncate().child(sub))
    };

    card_surface(p)
        .flex_shrink_0()
        .py_1()
        .child(
            h_flex()
                .w_full()
                .items_stretch()
                .child(segment(
                    IconName::Gauge,
                    p.info,
                    s.kpi_realtime_speed,
                    format!("↓ {}", format_speed(down_speed)),
                    format!("↑ {}", format_speed(up_speed)),
                    true,
                ))
                .child(segment(
                    IconName::Zap,
                    p.success,
                    s.kpi_total_traffic,
                    format_bytes(overview.total_bytes),
                    format!(
                        "↓ {} · ↑ {}",
                        format_bytes(overview.total_download),
                        format_bytes(overview.total_upload)
                    ),
                    true,
                ))
                .child(segment(
                    IconName::Radio,
                    p.warning,
                    s.kpi_fakeip_ratio,
                    format_percent(overview.fake_ip_ratio),
                    fake_sub,
                    true,
                ))
                .child(segment(
                    IconName::Network,
                    p.info,
                    s.kpi_active_connections,
                    active_conns.to_string(),
                    conn_sub,
                    false,
                )),
        )
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_trend_card(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    trend_data: Vec<TrendDatum>,
    is_compact: bool,
    single_screen_desktop: bool,
    content_w: f32,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let narrow_controls = is_compact || content_w < 860.0;
    let kind_idx = match app.trend_chart_kind {
        TrendChartKind::Area => 0,
        TrendChartKind::Bar => 1,
    };

    let chart_type_tabs = TabBar::new("ov-chart-type-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(kind_idx)
        .child(if narrow_controls {
            Tab::new()
                .icon(Icon::new(IconName::ChartLine))
                .aria_label(s.chart_type_area)
        } else {
            icon_tab(IconName::ChartLine, s.chart_type_area)
        })
        .child(if narrow_controls {
            Tab::new()
                .icon(Icon::new(IconName::ChartColumn))
                .aria_label(s.chart_type_bar)
        } else {
            icon_tab(IconName::ChartColumn, s.chart_type_bar)
        })
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.trend_chart_kind = if *idx == 0 {
                TrendChartKind::Area
            } else {
                TrendChartKind::Bar
            };
            cx.notify();
        }));

    // Independent Split toggle — works seamlessly with BOTH Area (Curve) and Bar charts!
    let split_btn = {
        let mut btn = Button::new("ov-trend-split")
            .xsmall()
            .icon(Icon::new(IconName::Layers))
            .tooltip(s.chart_type_split)
            .on_click(cx.listener(|this, _, _, cx| {
                this.trend_split = !this.trend_split;
                cx.notify();
            }));
        if !narrow_controls {
            btn = btn.label(s.chart_type_split);
        }
        if app.trend_split {
            btn.primary()
        } else {
            btn.outline()
        }
    };

    let metric_idx = match app.trend_metric {
        TrendMetric::Both => 0,
        TrendMetric::Download => 1,
        TrendMetric::Upload => 2,
    };
    let metric_tabs = TabBar::new("ov-metric-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(metric_idx)
        .child(if narrow_controls {
            Tab::new()
                .icon(Icon::new(IconName::Activity))
                .aria_label(s.metric_both)
        } else {
            Tab::new().label(s.metric_both)
        })
        .child(if narrow_controls {
            Tab::new()
                .icon(Icon::new(IconName::ArrowDown))
                .aria_label(s.metric_download)
        } else {
            Tab::new().label(s.metric_download)
        })
        .child(if narrow_controls {
            Tab::new()
                .icon(Icon::new(IconName::ArrowUp))
                .aria_label(s.metric_upload)
        } else {
            Tab::new().label(s.metric_upload)
        })
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.trend_metric = match *idx {
                0 => TrendMetric::Both,
                1 => TrendMetric::Download,
                _ => TrendMetric::Upload,
            };
            cx.notify();
        }));

    let dns_idx = match app.overview_dns_filter.as_str() {
        DNS_MODE_FAKE_IP => 1,
        DNS_MODE_NORMAL => 2,
        _ => 0,
    };
    let dns_tabs = TabBar::new("ov-dns-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(dns_idx)
        .child(Tab::new().label(s.dns_all))
        .child(Tab::new().label(s.dns_fakeip))
        .child(Tab::new().label(s.dns_normal))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.overview_dns_filter = match *idx {
                1 => DNS_MODE_FAKE_IP.to_string(),
                2 => DNS_MODE_NORMAL.to_string(),
                _ => String::new(),
            };
            cx.notify();
        }));

    let controls = h_flex()
        .items_center()
        .flex_shrink_0()
        .gap_1p5()
        .when(is_compact, |el| el.flex_wrap())
        .child(chart_type_tabs)
        .child(split_btn)
        .when(!app.trend_split, |el| el.child(metric_tabs))
        .child(dns_tabs);

    let data_len = trend_data.len();
    let single_x_ticks = ((content_w / 120.0).floor() as usize).clamp(3, 7);
    let split_side_by_side = !is_compact && content_w >= 760.0;
    let split_pane_w = if split_side_by_side {
        content_w * 0.48
    } else {
        content_w
    };
    let split_x_ticks = ((split_pane_w / 125.0).floor() as usize).clamp(3, 5);

    let chart_body: AnyElement = if trend_data.is_empty() {
        div()
            .flex_1()
            .min_h(px(160.0))
            .flex()
            .items_center()
            .justify_center()
            .child(empty_state(
                p,
                IconName::ChartArea,
                s.no_data,
                Some(s.empty_hint),
            ))
            .into_any_element()
    } else if app.trend_split {
        let down_data = trend_data.clone();
        let up_data = trend_data;
        let ticks = split_x_ticks.min(data_len).max(2);

        let down_chart: AnyElement = match app.trend_chart_kind {
            TrendChartKind::Area => AreaChart::new(down_data)
                .id("overview-trend-split-area-down")
                .x(|d| d.label.clone())
                .y(|d| d.download_mb)
                .stroke(p.info)
                .fill(p.info.opacity(0.22))
                .name(s.download)
                .natural()
                .grid(true)
                .y_axis(true)
                .y_tick_count(4)
                .y_tick_format(format_mb_tick)
                .tooltip_value(|_, _, v| format_mb_tick(v).into())
                .when(data_len >= 2, |c| c.x_tick_count(ticks))
                .into_any_element(),
            TrendChartKind::Bar => {
                let col = p.info;
                BarChart::new(down_data)
                    .id("overview-trend-split-bar-down")
                    .band(|d| d.label.clone())
                    .value(|d| d.download_mb)
                    .fill(move |_, _, _, _| col)
                    .name(s.download)
                    .label_axis(true)
                    .value_axis(true)
                    .value_tick_count(4)
                    .value_tick_format(format_mb_tick)
                    .tooltip_value(|_, v| format_mb_tick(v).into())
                    .when(data_len >= 2, |c| c.band_tick_count(ticks))
                    .into_any_element()
            }
        };

        let up_chart: AnyElement = match app.trend_chart_kind {
            TrendChartKind::Area => AreaChart::new(up_data)
                .id("overview-trend-split-area-up")
                .x(|d| d.label.clone())
                .y(|d| d.upload_mb)
                .stroke(p.success)
                .fill(p.success.opacity(0.22))
                .name(s.upload)
                .natural()
                .grid(true)
                .y_axis(true)
                .y_tick_count(4)
                .y_tick_format(format_mb_tick)
                .tooltip_value(|_, _, v| format_mb_tick(v).into())
                .when(data_len >= 2, |c| c.x_tick_count(ticks))
                .into_any_element(),
            TrendChartKind::Bar => {
                let col = p.success;
                BarChart::new(up_data)
                    .id("overview-trend-split-bar-up")
                    .band(|d| d.label.clone())
                    .value(|d| d.upload_mb)
                    .fill(move |_, _, _, _| col)
                    .name(s.upload)
                    .label_axis(true)
                    .value_axis(true)
                    .value_tick_count(4)
                    .value_tick_format(format_mb_tick)
                    .tooltip_value(|_, v| format_mb_tick(v).into())
                    .when(data_len >= 2, |c| c.band_tick_count(ticks))
                    .into_any_element()
            }
        };

        let make_pane = |icon: IconName, color: Hsla, label: &str, chart: AnyElement| {
            let mut chart_box = div().w_full();
            chart_box = if single_screen_desktop {
                chart_box.flex_1().min_h(px(120.0))
            } else {
                chart_box.h(px(160.0))
            };
            v_flex()
                .flex_1()
                .min_w_0()
                .min_h_0()
                .gap_1()
                .p_2()
                .rounded(p.radius.md)
                .border_1()
                .border_color(p.border_subtle)
                .bg(p.card_elevated)
                .child(
                    h_flex()
                        .items_center()
                        .gap_1()
                        .flex_shrink_0()
                        .child(lucide(icon, 13.0, color))
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::SEMIBOLD)
                                .text_color(color)
                                .child(label.to_string()),
                        ),
                )
                .child(chart_box.child(chart))
        };

        let down_pane = make_pane(IconName::ArrowDown, p.info, s.download, down_chart);
        let up_pane = make_pane(IconName::ArrowUp, p.success, s.upload, up_chart);

        if split_side_by_side {
            h_flex()
                .flex_1()
                .min_h_0()
                .w_full()
                .gap_3()
                .items_stretch()
                .child(down_pane)
                .child(up_pane)
                .into_any_element()
        } else {
            v_flex()
                .w_full()
                .gap_2p5()
                .child(down_pane)
                .child(up_pane)
                .into_any_element()
        }
    } else {
        let ticks = single_x_ticks.min(data_len).max(2);
        let chart_el: AnyElement = match app.trend_chart_kind {
            TrendChartKind::Area => match app.trend_metric {
                TrendMetric::Both => AreaChart::new(trend_data)
                    .id("overview-trend-area-both")
                    .x(|d| d.label.clone())
                    .y(|d| d.download_mb)
                    .stroke(p.info)
                    .fill(p.info.opacity(0.20))
                    .name(s.download)
                    .y(|d| d.upload_mb)
                    .stroke(p.success)
                    .fill(p.success.opacity(0.16))
                    .name(s.upload)
                    .natural()
                    .grid(true)
                    .y_axis(true)
                    .y_tick_count(4)
                    .y_tick_format(format_mb_tick)
                    .tooltip_value(|_, _, v| format_mb_tick(v).into())
                    .when(data_len >= 2, |c| c.x_tick_count(ticks))
                    .into_any_element(),
                TrendMetric::Download => AreaChart::new(trend_data)
                    .id("overview-trend-area-down")
                    .x(|d| d.label.clone())
                    .y(|d| d.download_mb)
                    .stroke(p.info)
                    .fill(p.info.opacity(0.24))
                    .name(s.download)
                    .natural()
                    .grid(true)
                    .y_axis(true)
                    .y_tick_count(4)
                    .y_tick_format(format_mb_tick)
                    .tooltip_value(|_, _, v| format_mb_tick(v).into())
                    .when(data_len >= 2, |c| c.x_tick_count(ticks))
                    .into_any_element(),
                TrendMetric::Upload => AreaChart::new(trend_data)
                    .id("overview-trend-area-up")
                    .x(|d| d.label.clone())
                    .y(|d| d.upload_mb)
                    .stroke(p.success)
                    .fill(p.success.opacity(0.24))
                    .name(s.upload)
                    .natural()
                    .grid(true)
                    .y_axis(true)
                    .y_tick_count(4)
                    .y_tick_format(format_mb_tick)
                    .tooltip_value(|_, _, v| format_mb_tick(v).into())
                    .when(data_len >= 2, |c| c.x_tick_count(ticks))
                    .into_any_element(),
            },
            TrendChartKind::Bar => {
                let metric = app.trend_metric;
                let bar_color = match metric {
                    TrendMetric::Upload => p.success,
                    _ => p.info,
                };
                let bar_name = match metric {
                    TrendMetric::Both => s.total,
                    TrendMetric::Download => s.download,
                    TrendMetric::Upload => s.upload,
                };
                BarChart::new(trend_data)
                    .id("overview-trend-bar")
                    .band(|d| d.label.clone())
                    .value(move |d| match metric {
                        TrendMetric::Both => d.total_mb,
                        TrendMetric::Download => d.download_mb,
                        TrendMetric::Upload => d.upload_mb,
                    })
                    .fill(move |_, _, _, _| bar_color)
                    .name(bar_name)
                    .label_axis(true)
                    .value_axis(true)
                    .value_tick_count(4)
                    .value_tick_format(format_mb_tick)
                    .tooltip_value(|_, v| format_mb_tick(v).into())
                    .when(data_len >= 2, |c| c.band_tick_count(ticks))
                    .into_any_element()
            }
        };

        let mut wrap = div().w_full();
        wrap = if single_screen_desktop {
            wrap.flex_1().min_h(px(140.0))
        } else {
            wrap.h(px(205.0))
        };
        wrap.child(chart_el).into_any_element()
    };

    let top_bar: AnyElement = if is_compact {
        v_flex()
            .flex_shrink_0()
            .gap_2()
            .child(section_header(
                p,
                IconName::ChartArea,
                p.info,
                s.chart_traffic_trend,
                None,
            ))
            .child(controls)
            .into_any_element()
    } else {
        section_header(
            p,
            IconName::ChartArea,
            p.info,
            s.chart_traffic_trend,
            Some(controls.into_any_element()),
        )
        .into_any_element()
    };

    let mut card = card_surface(p).p_3p5().gap_2p5();
    card = if single_screen_desktop {
        card.flex_1().min_h(px(200.0)).overflow_hidden()
    } else {
        card.flex_shrink_0()
    };

    card.child(top_bar).child(chart_body).into_any_element()
}

/// Interactive breakdown card with internal scrolling so desktop fits cleanly in 1 screen!
#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_breakdown_card(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    active_dim: Dimension,
    rows: Vec<AggregatedRow>,
    total_period_bytes: i64,
    is_compact: bool,
    single_screen_desktop: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let tab_idx = match app.overview_insight_tab {
        OverviewInsightTab::Outbounds => 0,
        OverviewInsightTab::Processes => 1,
        OverviewInsightTab::Hosts => 2,
    };

    let dim_tabs = TabBar::new("ov-breakdown-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(Tab::new().label(s.chart_top_outbounds))
        .child(Tab::new().label(s.chart_top_processes))
        .child(Tab::new().label(s.chart_top_hosts))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.overview_insight_tab = match *idx {
                0 => OverviewInsightTab::Outbounds,
                1 => OverviewInsightTab::Processes,
                _ => OverviewInsightTab::Hosts,
            };
            cx.notify();
        }));

    let header: AnyElement = if is_compact {
        v_flex()
            .flex_shrink_0()
            .gap_2()
            .child(section_header(
                p,
                IconName::ChartBar,
                p.info,
                s.traffic_breakdown_title,
                None,
            ))
            .child(h_flex().justify_start().child(dim_tabs))
            .into_any_element()
    } else {
        section_header(
            p,
            IconName::ChartBar,
            p.info,
            s.traffic_breakdown_title,
            Some(dim_tabs.into_any_element()),
        )
        .into_any_element()
    };

    let max_total = rows.first().map(|r| r.total.max(1)).unwrap_or(1);
    let denom = total_period_bytes.max(max_total).max(1);
    let use_emoji = active_dim == Dimension::Outbound;
    let has_rows = !rows.is_empty();

    let list_el: AnyElement = if !has_rows {
        div()
            .flex_1()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_state(p, IconName::ChartBar, s.no_data, None))
            .into_any_element()
    } else {
        let rows_list = v_flex()
            .gap_1()
            .pr_1()
            .children(rows.into_iter().enumerate().map(|(idx, row)| {
                let ratio = row.total as f32 / max_total as f32;
                let share_pct = (row.total as f64 / denom as f64) * 100.0;
                let click_label = row.label.clone();
                let label_el = if use_emoji {
                    emoji_text(&row.label)
                } else {
                    div()
                        .min_w_0()
                        .truncate()
                        .child(row.label)
                        .into_any_element()
                };

                v_flex()
                    .id(("ov-brk-row", idx))
                    .flex_shrink_0()
                    .px_2p5()
                    .py_1()
                    .gap_1()
                    .rounded(p.radius.md)
                    .cursor_pointer()
                    .hover(|st| st.bg(p.hover))
                    .on_click(cx.listener(move |this, _, _, cx| {
                        this.inspect_in_explorer(active_dim, click_label.clone(), cx);
                    }))
                    .child(
                        h_flex()
                            .items_center()
                            .justify_between()
                            .gap_2()
                            .text_xs()
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2()
                                    .flex_1()
                                    .min_w_0()
                                    .child(
                                        div()
                                            .w(px(16.0))
                                            .flex_shrink_0()
                                            .text_color(p.muted)
                                            .font_weight(FontWeight::SEMIBOLD)
                                            .child(format!("{}", idx + 1)),
                                    )
                                    .child(
                                        div()
                                            .flex_1()
                                            .min_w_0()
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(p.foreground)
                                            .child(label_el),
                                    ),
                            )
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2()
                                    .flex_shrink_0()
                                    .when(!is_compact, |el| {
                                        el.child(div().text_color(p.muted).child(format!(
                                            "↓{} ↑{}",
                                            format_bytes(row.download),
                                            format_bytes(row.upload)
                                        )))
                                    })
                                    .child(
                                        div()
                                            .font_weight(FontWeight::SEMIBOLD)
                                            .text_color(p.foreground)
                                            .child(format_bytes(row.total)),
                                    )
                                    .child(
                                        div()
                                            .w(px(34.0))
                                            .text_right()
                                            .text_color(p.muted)
                                            .child(format!("{share_pct:.0}%")),
                                    )
                                    .child(lucide(IconName::ChevronRight, 12.0, p.muted)),
                            ),
                    )
                    .child(progress_bar(p, ratio, p.info, 4.0))
            }));
        if single_screen_desktop {
            rows_list
                .flex_1()
                .min_h_0()
                .overflow_y_scrollbar()
                .into_any_element()
        } else {
            rows_list.into_any_element()
        }
    };

    let mut card = card_surface(p).flex_1().min_w_0().p_3p5().gap_2();
    if single_screen_desktop {
        card = card.h_full().min_h_0().overflow_hidden();
    }

    card.child(header)
        .child(list_el)
        .when(has_rows, |el| {
            el.child(
                div()
                    .flex_shrink_0()
                    .text_xs()
                    .text_color(p.muted)
                    .child(s.click_to_explore_hint),
            )
        })
        .into_any_element()
}

/// Companion right-hand card combining DNS Attribution Donut chart + Download/Upload balance bar.
#[inline(never)]
fn render_attribution_card(
    p: &Palette,
    s: &'static i18n::Strings,
    pie_data: Vec<PieDatum>,
    overview: &OverviewStats,
    full_width: bool,
) -> AnyElement {
    let total = (overview.total_download + overview.total_upload).max(1);
    let down_pct = (overview.total_download as f64 / total as f64 * 100.0).clamp(0.0, 100.0);
    let up_pct = (100.0 - down_pct).clamp(0.0, 100.0);
    let down_ratio = (overview.total_download as f32 / total as f32).clamp(0.02, 0.98);

    let mut card = card_surface(p).p_3p5().gap_2p5().overflow_hidden();
    card = if full_width {
        card.w_full()
    } else {
        card.w(px(312.0)).h_full().flex_shrink_0()
    };

    card.child(section_header(
        p,
        IconName::ChartPie,
        p.warning,
        s.chart_dns_breakdown,
        None,
    ))
    .child(if pie_data.is_empty() {
        div()
            .flex_1()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_state(p, IconName::ChartPie, s.no_data, None))
            .into_any_element()
    } else {
        let legend: Vec<(SharedString, SharedString, SharedString, Hsla)> = pie_data
            .iter()
            .map(|d| {
                (
                    d.label.clone(),
                    d.bytes_label.clone(),
                    d.share_label.clone(),
                    d.color,
                )
            })
            .collect();
        h_flex()
            .flex_1()
            .min_h_0()
            .items_center()
            .gap_3()
            .child(
                div().size(px(110.0)).flex_shrink_0().child(
                    PieChart::new(pie_data)
                        .id("overview-dns-pie")
                        .value(|d| d.value)
                        .color(|d| d.color)
                        .inner_radius(30.0)
                        .outer_radius(50.0)
                        .pad_angle(0.035),
                ),
            )
            .child(
                v_flex()
                    .flex_1()
                    .min_w_0()
                    .gap_1p5()
                    .children(legend.into_iter().map(|(name, bytes, share, col)| {
                        v_flex()
                            .gap_0p5()
                            .child(
                                h_flex()
                                    .items_center()
                                    .justify_between()
                                    .gap_1p5()
                                    .text_xs()
                                    .child(
                                        h_flex()
                                            .items_center()
                                            .gap_1p5()
                                            .min_w_0()
                                            .child(
                                                div()
                                                    .size(px(7.0))
                                                    .rounded(p.radius.dot)
                                                    .bg(col)
                                                    .flex_shrink_0(),
                                            )
                                            .child(
                                                div()
                                                    .text_color(p.foreground)
                                                    .font_weight(FontWeight::MEDIUM)
                                                    .truncate()
                                                    .child(name),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .flex_shrink_0()
                                            .font_weight(FontWeight::SEMIBOLD)
                                            .text_color(p.foreground)
                                            .child(share),
                                    ),
                            )
                            .child(div().pl_3().text_xs().text_color(p.muted).child(bytes))
                    })),
            )
            .into_any_element()
    })
    .child(
        v_flex()
            .flex_shrink_0()
            .pt_2p5()
            .border_t_1()
            .border_color(p.border_subtle)
            .gap_1p5()
            .child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .text_xs()
                    .child(
                        div()
                            .font_weight(FontWeight::SEMIBOLD)
                            .text_color(p.foreground)
                            .child(s.traffic_direction_title),
                    )
                    .child(
                        div()
                            .text_color(p.muted)
                            .child(format_bytes(overview.total_bytes)),
                    ),
            )
            .child(
                h_flex()
                    .w_full()
                    .h(px(6.5))
                    .rounded(p.radius.dot)
                    .bg(p.track)
                    .overflow_hidden()
                    .gap(px(2.0))
                    .when(overview.total_bytes > 0, |el| {
                        el.child(div().h_full().w(relative(down_ratio)).bg(p.info))
                            .child(div().h_full().flex_1().bg(p.success))
                    }),
            )
            .child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .text_xs()
                    .child(
                        h_flex()
                            .items_center()
                            .gap_1()
                            .child(lucide(IconName::ArrowDown, 12.0, p.info))
                            .child(div().text_color(p.foreground).child(format!(
                                "{} ({down_pct:.0}%)",
                                format_bytes(overview.total_download)
                            ))),
                    )
                    .child(
                        h_flex()
                            .items_center()
                            .gap_1()
                            .child(lucide(IconName::ArrowUp, 12.0, p.success))
                            .child(div().text_color(p.foreground).child(format!(
                                "{} ({up_pct:.0}%)",
                                format_bytes(overview.total_upload)
                            ))),
                    ),
            ),
    )
    .into_any_element()
}
