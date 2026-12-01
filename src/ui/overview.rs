use crate::format::{format_bytes, format_percent, format_speed};
use crate::i18n;
use crate::mihomo::{
    DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL, DNS_MODE_REDIR_HOST,
};
use crate::storage::{AggregatedRow, Dimension, OverviewStats};
use crate::ui::charts::ranking_table::render_compact_ranking_list;
use crate::ui::charts::trend::{
    build_trend_data, render_sparkline, render_trend_chart, trend_peak_and_avg,
};
use crate::ui::charts::{categorical_palette, format_mb_tick, format_share};
use crate::ui::components::{
    UiMetrics, card_surface, empty_view, icon_tab, lucide, option_button, page_title,
    section_header, status_tag,
};
use crate::ui::explorer;
use crate::ui::{
    MiPulseApp, OverviewInsightTab, OverviewSubTab, TimeRange, TrendChartKind, TrendMetric,
};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::chart::PieChart;
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{ActiveTheme, Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use std::hash::{DefaultHasher, Hash, Hasher};

#[derive(Clone)]
struct PieDatum {
    label: SharedString,
    value: f32,
    bytes_label: SharedString,
    share_label: SharedString,
    color: Hsla,
}

#[derive(Clone, Copy)]
struct OverviewLayout {
    is_narrow: bool,
    insights_side_by_side: bool,
    fit_viewport: bool,
    trend_card_h: f32,
    trend_plot_h: f32,
    insights_h: f32,
    attribution_w: f32,
    y_ticks: usize,
    x_ticks: usize,
    analytics_fit_viewport: bool,
    analytics_inspector_w: f32,
}

impl OverviewLayout {
    fn compute(viewport: Size<Pixels>, m: &UiMetrics, is_compact: bool, trend_split: bool) -> Self {
        let pad = if is_compact {
            12.0
        } else {
            m.page_pad.as_f32()
        };
        let gap = if is_compact {
            12.0
        } else {
            m.section_gap.as_f32()
        };
        let content_w = (viewport.width.as_f32() - pad * 2.0).max(280.0);
        let compact_nav_h = if is_compact { 44.0 } else { 0.0 };
        let chrome_h = m.titlebar_height.as_f32() + compact_nav_h + 28.0;
        let body_h = (viewport.height.as_f32() - chrome_h - pad * 2.0).max(220.0);

        let is_narrow = is_compact || content_w < 740.0;
        let insights_side_by_side = !is_narrow && content_w >= 760.0;

        let control_h = match m.control_size {
            gpui_kit::component::Size::XSmall => 24.0,
            gpui_kit::component::Size::Small => 28.0,
            gpui_kit::component::Size::Medium => 34.0,
            _ => 38.0,
        };
        let header_rows = if content_w < 980.0 { 2.0 } else { 1.0 };
        let header_h = header_rows * control_h + (header_rows - 1.0) * 8.0 + 4.0;
        let hero_h = if is_narrow { 164.0 } else { 92.0 };
        let avail_h = (body_h - header_h - hero_h - gap * 3.0).max(0.0);

        let card_pad_v = m.card_pad.as_f32() * 2.0;
        let toolbar_rows = if content_w < 680.0 { 2.0 } else { 1.0 };
        let toolbar_h = toolbar_rows * control_h + (toolbar_rows - 1.0) * 8.0;
        let trend_chrome_h = card_pad_v + 24.0 + toolbar_h + 22.0;
        let min_plot_h = if trend_split { 210.0 } else { 150.0 };
        let min_trend_card_h = trend_chrome_h + min_plot_h;
        let min_insights_h = 228.0;

        let fit_viewport =
            !is_narrow && insights_side_by_side && avail_h >= (min_trend_card_h + min_insights_h);

        let attribution_w = (content_w * 0.30).clamp(285.0, 380.0);
        let (trend_card_h, trend_plot_h, insights_h) = if fit_viewport {
            let ins_h = (avail_h * 0.42).clamp(min_insights_h, 310.0);
            let tr_h = (avail_h - ins_h).max(min_trend_card_h);
            let plot_h = (tr_h - trend_chrome_h).max(min_plot_h);
            (tr_h, plot_h, ins_h)
        } else {
            let plot_h = if trend_split {
                260.0
            } else if is_narrow {
                205.0
            } else {
                235.0
            };
            let ins_h = if insights_side_by_side { 268.0 } else { 0.0 };
            (0.0, plot_h, ins_h)
        };

        let y_ticks = if trend_split || trend_plot_h < 155.0 {
            3
        } else if trend_plot_h < 250.0 {
            4
        } else {
            5
        };
        let x_ticks = ((content_w / 115.0).floor() as usize).clamp(3, 9);

        let analytics_toolbar_h = control_h
            + 12.0
            + if content_w < 780.0 {
                control_h * 2.0 + 8.0
            } else {
                control_h
            }
            + 72.0;
        let analytics_avail_h = (avail_h - analytics_toolbar_h).max(0.0);
        let analytics_fit_viewport = !is_narrow && analytics_avail_h >= 270.0;
        let analytics_inspector_w = (content_w * 0.40).clamp(350.0, 480.0);

        Self {
            is_narrow,
            insights_side_by_side,
            fit_viewport,
            trend_card_h,
            trend_plot_h,
            insights_h,
            attribution_w,
            y_ticks,
            x_ticks,
            analytics_fit_viewport,
            analytics_inspector_w,
        }
    }
}

#[inline(never)]
pub fn render_overview(
    app: &mut MiPulseApp,
    is_compact: bool,
    viewport: Size<Pixels>,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    app.request_overview_refresh(false, is_compact, cx);

    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let m = UiMetrics::from_density(cfg.ui.ui_density);
    let sz = m.control_size;

    let live = app
        .state
        .collector
        .aggregated_status(app.selected_backend_id);
    let speed_history = app.state.collector.speed_history(app.selected_backend_id);
    let now_ms = chrono::Utc::now().timestamp_millis();
    let (_, _, bucket_ms, _, daily_fmt) = app.time_range.query_params(now_ms, app.custom_range_ms);
    let domain_grouping = cfg.monitor.domain_grouping_enabled;
    let hide_direct = cfg.monitor.filter_direct_traffic;

    let overview: OverviewStats = match app.overview_sub_tab {
        OverviewSubTab::Trend => app.overview_trend_cache.overview.clone(),
        OverviewSubTab::Analytics => app.overview_analytics_cache.overview.clone(),
    };

    let sub_switch = h_flex()
        .items_center()
        .gap_1()
        .child(
            option_button(
                "ov-sub-trend",
                s.overview_tab_trend,
                app.overview_sub_tab == OverviewSubTab::Trend,
                sz,
                Some(IconName::ChartArea),
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.overview_sub_tab = OverviewSubTab::Trend;
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            })),
        )
        .child(
            option_button(
                "ov-sub-analytics",
                s.overview_tab_analytics,
                app.overview_sub_tab == OverviewSubTab::Analytics,
                sz,
                Some(IconName::Compass),
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.overview_sub_tab = OverviewSubTab::Analytics;
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            })),
        );

    let range_presets = [
        (TimeRange::Hour1, s.range_1h),
        (TimeRange::Hour24, s.range_24h),
        (TimeRange::Day7, s.range_7d),
        (TimeRange::Day30, s.range_30d),
        (TimeRange::All, s.range_all),
    ];
    let range_buttons = h_flex().flex_wrap().items_center().gap_1().children(
        range_presets
            .into_iter()
            .enumerate()
            .map(|(idx, (tr, lbl))| {
                let active = app.time_range == tr;
                option_button(("ov-range-btn", idx), lbl, active, sz, None).on_click(cx.listener(
                    move |this, _, _, cx| {
                        this.time_range = tr;
                        this.request_overview_refresh(true, this.last_is_compact, cx);
                        cx.notify();
                    },
                ))
            }),
    );

    let date_picker = div().w(px(if is_compact { 172.0 } else { 192.0 })).child(
        DatePicker::new(&app.data_date_picker)
            .with_size(sz)
            .cleanable(true)
            .placeholder(s.range_custom_placeholder),
    );

    let header = h_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .flex_wrap()
        .items_center()
        .justify_between()
        .gap_x_3()
        .gap_y_2()
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_2p5()
                .min_w_0()
                .child(page_title(&theme, &m, s.nav_overview))
                .child(status_tag(
                    if live.connected {
                        if live.mihomo_version.is_empty() {
                            s.connected.to_string()
                        } else {
                            live.mihomo_version.clone()
                        }
                    } else {
                        s.disconnected.to_string()
                    },
                    if live.connected {
                        TagVariant::Success
                    } else {
                        TagVariant::Secondary
                    },
                ))
                .child(sub_switch),
        )
        .child(
            h_flex()
                .min_w_0()
                .flex_wrap()
                .items_center()
                .gap_2()
                .child(range_buttons)
                .child(date_picker),
        );

    let layout = OverviewLayout::compute(viewport, &m, is_compact, app.trend_split);

    let summary_strip = render_hero_telemetry_strip(
        &theme,
        s,
        live.download_speed,
        live.upload_speed,
        &speed_history,
        live.active_connections,
        &overview,
        layout.is_narrow,
    );

    match app.overview_sub_tab {
        OverviewSubTab::Analytics => {
            let analytics_body = explorer::render_analytics_body(
                app,
                &theme,
                &m,
                s,
                domain_grouping,
                hide_direct,
                daily_fmt,
                layout.is_narrow,
                layout.analytics_fit_viewport,
                layout.analytics_inspector_w,
                cx,
            );
            let mut root = v_flex().size_full().min_w_0();
            root = if layout.is_narrow {
                root.p_3().gap_3()
            } else {
                root.p(m.page_pad).gap(m.section_gap)
            };
            let populated = root
                .child(header)
                .child(summary_strip)
                .child(analytics_body);
            if layout.analytics_fit_viewport {
                populated.into_any_element()
            } else {
                populated.overflow_y_scrollbar().into_any_element()
            }
        }
        OverviewSubTab::Trend => {
            let active_breakdown_dim = match app.overview_insight_tab {
                OverviewInsightTab::Outbounds => Dimension::Outbound,
                OverviewInsightTab::Processes => Dimension::Process,
                OverviewInsightTab::Hosts => Dimension::Host,
            };

            let trend_data =
                build_trend_data(&app.overview_trend_cache.trend, bucket_ms, daily_fmt);
            let breakdown_rows = app.overview_trend_cache.breakdown_rows.clone();
            let dns_rows = &app.overview_trend_cache.dns_rows;

            let palette = categorical_palette(&theme);
            let dns_total: i64 = dns_rows.iter().map(|r| r.total).sum::<i64>().max(1);
            let pie_data: Vec<PieDatum> = dns_rows
                .iter()
                .filter(|r| r.total > 0)
                .map(|r| {
                    let (label, color) = match r.label.as_str() {
                        DNS_MODE_FAKE_IP => (s.dns_fakeip, palette[0]),
                        DNS_MODE_FAKE_IP_UNRESOLVED => (s.dns_unresolved, palette[4]),
                        DNS_MODE_REDIR_HOST => ("Redir-Host", palette[2]),
                        _ => (s.dns_normal, palette[1]),
                    };
                    let share = r.total as f64 / dns_total as f64;
                    PieDatum {
                        label: label.into(),
                        value: r.total as f32,
                        bytes_label: format_bytes(r.total).into(),
                        share_label: format_share(share).into(),
                        color,
                    }
                })
                .collect();

            let trend_card =
                render_trend_card(app, &theme, &m, s, trend_data, hide_direct, &layout, cx);
            let breakdown_card = render_breakdown_card(
                app,
                &theme,
                &m,
                s,
                active_breakdown_dim,
                breakdown_rows,
                overview.total_bytes,
                domain_grouping,
                &layout,
                cx,
            );
            let attribution_card =
                render_attribution_card(&theme, &m, s, pie_data, &overview, &layout);

            let insights: AnyElement = if layout.insights_side_by_side {
                h_flex()
                    .w_full()
                    .min_w_0()
                    .flex_shrink_0()
                    .h(px(layout.insights_h))
                    .gap(m.section_gap)
                    .items_stretch()
                    .child(breakdown_card)
                    .child(attribution_card)
                    .into_any_element()
            } else {
                v_flex()
                    .w_full()
                    .min_w_0()
                    .flex_shrink_0()
                    .gap(m.section_gap)
                    .child(breakdown_card)
                    .child(attribution_card)
                    .into_any_element()
            };

            let base = if layout.is_narrow {
                v_flex().size_full().min_w_0().p_3().gap_3()
            } else {
                v_flex()
                    .size_full()
                    .min_w_0()
                    .p(m.page_pad)
                    .gap(m.section_gap)
            };
            let populated = base
                .child(header)
                .child(summary_strip)
                .child(trend_card)
                .child(insights);
            if layout.fit_viewport {
                populated.into_any_element()
            } else {
                populated.overflow_y_scrollbar().into_any_element()
            }
        }
    }
}

/// Hero telemetry instrument band with 60s speed sparkline and download/upload micro-ratio bar.
#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_hero_telemetry_strip(
    theme: &Theme,
    s: &'static i18n::Strings,
    down_speed: i64,
    up_speed: i64,
    speed_history: &[(i64, i64, i64)],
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

    let total_sum = (overview.total_download + overview.total_upload).max(1);
    let down_ratio = (overview.total_download as f32 / total_sum as f32).clamp(0.02, 0.98);
    let has_vol = overview.total_bytes > 0;

    let micro_ratio_bar = h_flex()
        .w_full()
        .h(px(3.5))
        .mt_1()
        .rounded_full()
        .bg(theme.colors.muted)
        .overflow_hidden()
        .gap(px(1.5))
        .when(has_vol, |el| {
            el.child(
                div()
                    .h_full()
                    .w(relative(down_ratio))
                    .bg(theme.colors.chart_1),
            )
            .child(div().h_full().flex_1().bg(theme.colors.chart_2))
        });

    let speed_spark = (speed_history.len() >= 2).then(|| {
        div()
            .w_full()
            .h(px(20.0))
            .mt_0p5()
            .overflow_hidden()
            .child(render_sparkline(
                "hero-speed-spark",
                theme,
                s,
                speed_history,
                true,
                false,
            ))
    });

    if is_compact {
        let cell = |icon: IconName, accent: Hsla, title: &str, primary: String, sub: String| {
            card_surface(theme)
                .flex_1()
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
                                .text_color(theme.colors.muted_foreground)
                                .truncate()
                                .child(title.to_string()),
                        )
                        .child(lucide(icon, 13.0, accent)),
                )
                .child(
                    div()
                        .text_base()
                        .font_weight(FontWeight::BOLD)
                        .text_color(theme.colors.foreground)
                        .truncate()
                        .child(primary),
                )
                .child(
                    div()
                        .text_xs()
                        .text_color(theme.colors.muted_foreground)
                        .truncate()
                        .child(sub),
                )
        };

        return v_flex()
            .flex_shrink_0()
            .w_full()
            .gap_2()
            .child(
                h_flex()
                    .w_full()
                    .gap_2()
                    .child(
                        cell(
                            IconName::Gauge,
                            theme.colors.chart_1,
                            s.kpi_realtime_speed,
                            format!("↓ {}", format_speed(down_speed)),
                            format!("↑ {}", format_speed(up_speed)),
                        )
                        .when_some(speed_spark, |el, sp| el.child(sp)),
                    )
                    .child(
                        cell(
                            IconName::Zap,
                            theme.colors.chart_2,
                            s.kpi_total_traffic,
                            format_bytes(overview.total_bytes),
                            format!(
                                "↓{} ↑{}",
                                format_bytes(overview.total_download),
                                format_bytes(overview.total_upload)
                            ),
                        )
                        .child(micro_ratio_bar),
                    ),
            )
            .child(
                h_flex()
                    .w_full()
                    .gap_2()
                    .child(cell(
                        IconName::Radio,
                        theme.colors.chart_3,
                        s.kpi_fakeip_ratio,
                        format_percent(overview.fake_ip_ratio),
                        fake_sub,
                    ))
                    .child(cell(
                        IconName::Network,
                        theme.colors.primary,
                        s.kpi_active_connections,
                        active_conns.to_string(),
                        conn_sub,
                    )),
            )
            .into_any_element();
    }

    let segment = |icon: IconName, accent: Hsla, title: &str, primary: String, sub: String| {
        v_flex()
            .flex_1()
            .min_w_0()
            .px_4()
            .py_2()
            .gap_0p5()
            .child(
                h_flex()
                    .items_center()
                    .gap_1p5()
                    .child(lucide(icon, 13.0, accent))
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(theme.colors.muted_foreground)
                            .truncate()
                            .child(title.to_string()),
                    ),
            )
            .child(
                div()
                    .text_size(px(18.0))
                    .font_weight(FontWeight::BOLD)
                    .text_color(theme.colors.foreground)
                    .truncate()
                    .child(primary),
            )
            .child(
                div()
                    .text_xs()
                    .text_color(theme.colors.muted_foreground)
                    .truncate()
                    .child(sub),
            )
    };

    card_surface(theme)
        .flex_shrink_0()
        .w_full()
        .py_0p5()
        .child(
            h_flex()
                .w_full()
                .items_stretch()
                .child(
                    segment(
                        IconName::Gauge,
                        theme.colors.chart_1,
                        s.kpi_realtime_speed,
                        format!("↓ {}", format_speed(down_speed)),
                        format!("↑ {}", format_speed(up_speed)),
                    )
                    .when_some(speed_spark, |el, sp| el.child(sp)),
                )
                .child(div().py_2().child(Separator::vertical()))
                .child(
                    segment(
                        IconName::Zap,
                        theme.colors.chart_2,
                        s.kpi_total_traffic,
                        format_bytes(overview.total_bytes),
                        format!(
                            "↓ {} · ↑ {}",
                            format_bytes(overview.total_download),
                            format_bytes(overview.total_upload)
                        ),
                    )
                    .child(micro_ratio_bar),
                )
                .child(div().py_2().child(Separator::vertical()))
                .child(segment(
                    IconName::Radio,
                    theme.colors.chart_3,
                    s.kpi_fakeip_ratio,
                    format_percent(overview.fake_ip_ratio),
                    fake_sub,
                ))
                .child(div().py_2().child(Separator::vertical()))
                .child(segment(
                    IconName::Network,
                    theme.colors.primary,
                    s.kpi_active_connections,
                    active_conns.to_string(),
                    conn_sub,
                )),
        )
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_trend_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    trend_data: Vec<crate::ui::charts::trend::TrendDatum>,
    hide_direct: bool,
    layout: &OverviewLayout,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let c_down = theme.colors.chart_1;
    let c_up = theme.colors.chart_2;
    let fit_viewport = layout.fit_viewport;

    let (peak_mb, avg_mb) = trend_peak_and_avg(&trend_data, app.trend_metric);
    let stats_badge = (!trend_data.is_empty()).then(|| {
        div()
            .text_xs()
            .text_color(theme.colors.muted_foreground)
            .child(format!(
                "{} {} · {} {}",
                s.chart_peak,
                format_mb_tick(peak_mb),
                s.chart_avg,
                format_mb_tick(avg_mb)
            ))
    });

    let legend = h_flex()
        .items_center()
        .gap_3()
        .flex_shrink_0()
        .text_xs()
        .text_color(theme.colors.muted_foreground)
        .when_some(stats_badge, |el, badge| el.child(badge))
        .when(
            !app.trend_split && app.trend_metric != TrendMetric::Upload,
            |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(div().size(px(7.0)).rounded_full().bg(c_down))
                        .child(s.download),
                )
            },
        )
        .when(
            !app.trend_split && app.trend_metric != TrendMetric::Download,
            |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(div().size(px(7.0)).rounded_full().bg(c_up))
                        .child(s.upload),
                )
            },
        )
        .into_any_element();

    let title_row = section_header(
        theme,
        m,
        IconName::ChartArea,
        c_down,
        s.chart_traffic_trend,
        Some(legend),
    );

    let chart_mode_group = h_flex()
        .items_center()
        .gap_1()
        .child({
            let btn = Button::new("ov-mode-area")
                .with_size(sz)
                .icon(Icon::new(IconName::ChartLine))
                .tooltip(s.chart_type_area)
                .on_click(cx.listener(|this, _, _, cx| {
                    this.trend_chart_kind = TrendChartKind::Area;
                    cx.notify();
                }));
            if app.trend_chart_kind == TrendChartKind::Area {
                btn.primary()
            } else {
                btn.outline()
            }
        })
        .child({
            let btn = Button::new("ov-mode-bar")
                .with_size(sz)
                .icon(Icon::new(IconName::ChartColumn))
                .tooltip(s.chart_type_bar)
                .on_click(cx.listener(|this, _, _, cx| {
                    this.trend_chart_kind = TrendChartKind::Bar;
                    cx.notify();
                }));
            if app.trend_chart_kind == TrendChartKind::Bar {
                btn.primary()
            } else {
                btn.outline()
            }
        })
        .child({
            let btn = Button::new("ov-trend-split")
                .with_size(sz)
                .icon(Icon::new(IconName::Layers))
                .tooltip(s.chart_type_split)
                .when(!layout.is_narrow, |b| b.label(s.chart_type_split))
                .on_click(cx.listener(|this, _, _, cx| {
                    this.trend_split = !this.trend_split;
                    cx.notify();
                }));
            if app.trend_split {
                btn.primary()
            } else {
                btn.outline()
            }
        });

    let metric_group = h_flex().flex_wrap().items_center().gap_1().children(
        [
            (TrendMetric::Both, s.metric_both),
            (TrendMetric::Download, s.metric_download),
            (TrendMetric::Upload, s.metric_upload),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (tm, lbl))| {
            option_button(
                ("ov-metric-btn", idx),
                lbl,
                app.trend_metric == tm,
                sz,
                None,
            )
            .on_click(cx.listener(move |this, _, _, cx| {
                this.trend_metric = tm;
                cx.notify();
            }))
        }),
    );

    let dns_group = h_flex().flex_wrap().items_center().gap_1().children(
        [
            ("", s.dns_all),
            (DNS_MODE_FAKE_IP, s.dns_fakeip),
            (DNS_MODE_NORMAL, s.dns_normal),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (code, lbl))| {
            let active = app.dns_filter == code;
            option_button(("ov-dns-btn", idx), lbl, active, sz, None).on_click(cx.listener(
                move |this, _, _, cx| {
                    this.dns_filter = code.to_string();
                    this.conn_page = 1;
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    cx.notify();
                },
            ))
        }),
    );

    let hide_direct_btn = option_button(
        "ov-hide-direct-btn",
        s.filter_hide_direct,
        hide_direct,
        sz,
        Some(if hide_direct {
            IconName::EyeOff
        } else {
            IconName::Funnel
        }),
    )
    .tooltip(s.pref_filter_direct)
    .on_click(cx.listener(|this, _, _, cx| {
        this.toggle_filter_direct(this.last_is_compact, cx);
    }));

    let toolbar_row = h_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .flex_wrap()
        .items_center()
        .justify_between()
        .gap_2()
        .child(chart_mode_group)
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_2()
                .when(!app.trend_split, |el| el.child(metric_group))
                .child(dns_group)
                .child(hide_direct_btn),
        );

    let mut hasher = DefaultHasher::new();
    (
        app.time_range as u8,
        app.custom_range_ms,
        &app.dns_filter,
        hide_direct,
        app.selected_backend_id,
        app.trend_chart_kind as u8,
        app.trend_split,
        app.trend_metric as u8,
    )
        .hash(&mut hasher);
    let appear_key = hasher.finish();

    let chart_body: AnyElement = if trend_data.is_empty() {
        div()
            .when(fit_viewport, |el| el.flex_1().min_h_0())
            .when(!fit_viewport, |el| el.h(px(layout.trend_plot_h)))
            .w_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(
                IconName::ChartArea,
                s.no_data,
                Some(s.empty_hint),
            ))
            .into_any_element()
    } else {
        let chart = render_trend_chart(
            theme,
            s,
            trend_data,
            app.trend_chart_kind,
            app.trend_metric,
            app.trend_split,
            layout.y_ticks,
            layout.x_ticks,
            appear_key,
        );
        div()
            .w_full()
            .overflow_hidden()
            .when(fit_viewport, |el| el.flex_1().min_h_0())
            .when(!fit_viewport, |el| el.h(px(layout.trend_plot_h)))
            .child(chart)
            .into_any_element()
    };

    card_surface(theme)
        .w_full()
        .overflow_hidden()
        .when(fit_viewport, |el| {
            el.flex_1().min_h(px(layout.trend_card_h))
        })
        .when(!fit_viewport, |el| el.flex_shrink_0())
        .p(m.card_pad)
        .gap_2p5()
        .child(title_row)
        .child(toolbar_row)
        .child(chart_body)
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_breakdown_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    dim: Dimension,
    rows: Vec<AggregatedRow>,
    total_bytes: i64,
    domain_grouping: bool,
    layout: &OverviewLayout,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let bounded_height = layout.insights_side_by_side;
    let tab_idx = match app.overview_insight_tab {
        OverviewInsightTab::Outbounds => 0,
        OverviewInsightTab::Processes => 1,
        OverviewInsightTab::Hosts => 2,
    };

    let tabs = TabBar::new("ov-breakdown-tabs")
        .underline()
        .with_size(sz)
        .max_w_full()
        .min_w_0()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(icon_tab(IconName::ArrowUpRight, s.chart_top_outbounds))
        .child(icon_tab(IconName::Layers, s.chart_top_processes))
        .child(icon_tab(IconName::Globe, s.chart_top_hosts))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.overview_insight_tab = match *idx {
                0 => OverviewInsightTab::Outbounds,
                1 => OverviewInsightTab::Processes,
                _ => OverviewInsightTab::Hosts,
            };
            this.request_overview_refresh(true, this.last_is_compact, cx);
            cx.notify();
        }));

    let app_entity = cx.entity().clone();
    let body: AnyElement = if rows.is_empty() {
        div()
            .when(bounded_height, |el| el.flex_1().min_h_0())
            .py_4()
            .w_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(IconName::Compass, s.no_data, None))
            .into_any_element()
    } else {
        let list = render_compact_ranking_list(
            "ov-bd-row",
            theme,
            rows,
            TrendMetric::Both,
            total_bytes.max(1),
            Some(IconName::ChevronRight),
            move |click_label, _, cx| {
                app_entity.update(cx, |this, cx| {
                    this.inspect_in_analytics(dim, click_label, cx);
                });
            },
        );
        if bounded_height {
            list.flex_1()
                .min_h_0()
                .overflow_y_scrollbar()
                .into_any_element()
        } else {
            list.into_any_element()
        }
    };

    let header_trailing = (app.overview_insight_tab == OverviewInsightTab::Hosts).then(|| {
        option_button(
            "ov-bd-domain-group",
            s.toggle_domain_grouping_short,
            domain_grouping,
            gpui_kit::component::Size::XSmall,
            Some(IconName::Combine),
        )
        .tooltip(s.pref_domain_grouping)
        .on_click(cx.listener(|this, _, _, cx| {
            this.toggle_domain_grouping(this.last_is_compact, cx);
        }))
        .into_any_element()
    });

    card_surface(theme)
        .flex_1()
        .min_w_0()
        .overflow_hidden()
        .when(bounded_height, |el| el.h_full().min_h_0())
        .p(m.card_pad)
        .gap_2p5()
        .child(section_header(
            theme,
            m,
            IconName::Trophy,
            theme.colors.chart_3,
            s.traffic_breakdown_title,
            header_trailing,
        ))
        .child(div().flex_shrink_0().w_full().min_w_0().child(tabs))
        .child(body)
        .into_any_element()
}

#[inline(never)]
fn render_attribution_card(
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    pie_data: Vec<PieDatum>,
    overview: &OverviewStats,
    layout: &OverviewLayout,
) -> AnyElement {
    let bounded_height = layout.insights_side_by_side;
    let pie_px = if layout.is_narrow { 112.0 } else { 132.0 };
    let pie_outer_r = pie_px * 0.5 - 8.0;

    let pie_block: AnyElement = if pie_data.is_empty() {
        div()
            .when(bounded_height, |el| el.flex_1().min_h_0())
            .py_4()
            .w_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(IconName::ChartPie, s.no_data, None))
            .into_any_element()
    } else {
        let legend_items: Vec<(SharedString, SharedString, SharedString, Hsla)> = pie_data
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

        let donut = div()
            .relative()
            .size(px(pie_px))
            .flex_shrink_0()
            .child(
                PieChart::new(pie_data)
                    .id("overview-dns-pie")
                    .interactive(true)
                    .value(|d| d.value)
                    .color(|d| d.color)
                    .tooltip_name(|d| d.label.clone())
                    .tooltip_value(|d, _, _| {
                        format!("{} ({})", d.bytes_label, d.share_label).into()
                    })
                    .outer_radius(pie_outer_r)
                    .inner_radius_ratio(0.62)
                    .pad_angle(0.03),
            )
            .child(
                v_flex()
                    .absolute()
                    .inset_0()
                    .items_center()
                    .justify_center()
                    .child(
                        div()
                            .text_sm()
                            .font_weight(FontWeight::BOLD)
                            .text_color(theme.colors.foreground)
                            .child(format_percent(overview.fake_ip_ratio)),
                    )
                    .child(
                        div()
                            .text_size(px(10.0))
                            .text_color(theme.colors.muted_foreground)
                            .child("Fake-IP"),
                    ),
            );

        h_flex()
            .w_full()
            .min_w_0()
            .when(bounded_height, |el| el.flex_1().min_h_0())
            .items_center()
            .gap_3()
            .child(donut)
            .child(
                v_flex()
                    .flex_1()
                    .min_w_0()
                    .gap_2()
                    .children(legend_items.into_iter().map(|(lbl, bytes, share, col)| {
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
                                                    .size(px(8.0))
                                                    .rounded_full()
                                                    .bg(col)
                                                    .flex_shrink_0(),
                                            )
                                            .child(
                                                div()
                                                    .font_weight(FontWeight::MEDIUM)
                                                    .text_color(theme.colors.foreground)
                                                    .truncate()
                                                    .child(lbl),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .flex_shrink_0()
                                            .font_weight(FontWeight::SEMIBOLD)
                                            .text_color(theme.colors.foreground)
                                            .child(share),
                                    ),
                            )
                            .child(
                                div()
                                    .pl(px(14.0))
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .truncate()
                                    .child(bytes),
                            )
                    })),
            )
            .into_any_element()
    };

    let mut card = card_surface(theme)
        .p(m.card_pad)
        .gap_2p5()
        .overflow_hidden()
        .when(bounded_height, |el| el.h_full().min_h_0());
    card = if layout.insights_side_by_side {
        card.w(px(layout.attribution_w)).flex_shrink_0()
    } else {
        card.w_full()
    };

    card.child(section_header(
        theme,
        m,
        IconName::ChartPie,
        theme.colors.chart_4,
        s.chart_dns_breakdown,
        None,
    ))
    .child(pie_block)
    .into_any_element()
}

#[cfg(test)]
mod tests {
    use crate::ui::charts::trend::TrendBand;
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
