mod flow;
mod ranking;
mod trends;

use crate::format::{format_bytes, format_percent, format_speed};
use crate::storage::OverviewStats;
use crate::ui::charts::trend::render_sparkline;
use crate::ui::components::{
    UiMetrics, card_surface, filter_chip, icon_tab, lucide, page_title, segmented_tabs,
    segmented_tabs_opt, status_tag, text_tab,
};
use crate::ui::state::{MiPulseApp, OverviewSubTab, TimeRange};
use gpui_kit::assets::IconName;
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::select::Select;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{ActiveTheme, Sizable, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

#[derive(Clone, Copy)]
pub(super) struct OverviewLayout {
    pub is_narrow: bool,
    pub insights_side_by_side: bool,
    pub fit_viewport: bool,
    pub trend_plot_h: f32,
    pub insights_h: f32,
    pub attribution_w: f32,
    pub y_ticks: usize,
    pub x_ticks: usize,
    pub analytics_fit_viewport: bool,
    pub analytics_inspector_w: f32,
}

impl OverviewLayout {
    fn compute(viewport: Size<Pixels>, m: &UiMetrics, is_compact: bool) -> Self {
        let pad = if is_compact {
            12.0
        } else {
            m.page_pad.as_f32()
        };
        let gap = if is_compact {
            10.0
        } else {
            m.section_gap.as_f32()
        };
        let content_w = (viewport.width.as_f32() - pad * 2.0).max(280.0);
        let compact_nav_h = if is_compact { 44.0 } else { 0.0 };
        let chrome_h = m.titlebar_height.as_f32() + compact_nav_h + 30.0;
        let body_h = (viewport.height.as_f32() - chrome_h - pad * 2.0).max(220.0);

        let is_narrow = is_compact || content_w < 740.0;
        let insights_side_by_side = !is_narrow && content_w >= 760.0;

        let control_h = match m.control_size {
            gpui_kit::component::Size::Small => 26.0,
            gpui_kit::component::Size::Medium => 32.0,
            _ => 34.0,
        };
        let filter_rows = if content_w < 860.0 { 2.0 } else { 1.0 };
        let header_h = control_h + 8.0 + filter_rows * control_h + (filter_rows - 1.0) * 6.0;
        let hero_h = if is_narrow {
            172.0
        } else {
            match m.density {
                crate::config::UiDensity::Compact => 98.0,
                crate::config::UiDensity::Standard => 110.0,
                crate::config::UiDensity::Comfortable => 122.0,
            }
        };
        let avail_h = (body_h - header_h - hero_h - gap * 3.0).max(0.0);

        let card_pad_v = m.card_pad.as_f32() * 2.0;
        let trend_chrome_h = card_pad_v + control_h + 18.0;
        let min_plot_h = 150.0;
        let min_trend_card_h = trend_chrome_h + min_plot_h;
        let min_insights_h = 216.0;

        let fit_viewport =
            !is_narrow && insights_side_by_side && avail_h >= (min_trend_card_h + min_insights_h);

        let attribution_w = (content_w * 0.30).clamp(285.0, 380.0);
        let (trend_plot_h, insights_h) = if fit_viewport {
            let ins_h = (avail_h * 0.42).clamp(min_insights_h, 300.0);
            let tr_h = (avail_h - ins_h).max(min_trend_card_h);
            let plot_h = (tr_h - trend_chrome_h).max(min_plot_h);
            (plot_h, ins_h)
        } else {
            let plot_h = if is_narrow { 205.0 } else { 235.0 };
            let ins_h = if insights_side_by_side { 268.0 } else { 0.0 };
            (plot_h, ins_h)
        };

        let y_ticks = if trend_plot_h < 155.0 {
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
            + 54.0;
        let analytics_avail_h = (avail_h - analytics_toolbar_h).max(0.0);
        let analytics_fit_viewport = !is_narrow && analytics_avail_h >= 270.0;
        let analytics_inspector_w = (content_w * 0.38).clamp(330.0, 460.0);

        Self {
            is_narrow,
            insights_side_by_side,
            fit_viewport,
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

    let backend_label = app
        .selected_backend_id
        .and_then(|id| {
            app.state
                .collector
                .all_statuses()
                .into_iter()
                .find(|b| b.backend_id == id)
                .map(|b| b.backend_name)
        })
        .unwrap_or_else(|| t!("common.all_backends").to_string());

    let view = cx.entity().clone();
    let sub_idx = match app.overview_sub_tab {
        OverviewSubTab::Trend => 0,
        OverviewSubTab::Analytics => 1,
    };
    let sub_switch = segmented_tabs(
        "ov-sub-tabs",
        &m,
        sub_idx,
        [
            icon_tab(
                IconName::ChartArea,
                t!("overview.tab_trend").to_string(),
                &m,
            ),
            icon_tab(
                IconName::Compass,
                t!("overview.tab_analytics").to_string(),
                &m,
            ),
        ],
        move |idx, _, cx| {
            view.update(cx, |this, cx| {
                this.overview_sub_tab = match idx {
                    0 => OverviewSubTab::Trend,
                    _ => OverviewSubTab::Analytics,
                };
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            });
        },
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
                .items_center()
                .gap_2()
                .child(page_title(&theme, &m, t!("nav.overview").to_string()))
                .child(status_tag(backend_label, TagVariant::Secondary)),
        )
        .child(sub_switch);

    let range_selected = match app.time_range {
        TimeRange::Hour1 => Some(0),
        TimeRange::Hour24 => Some(1),
        TimeRange::Day7 => Some(2),
        TimeRange::Day30 => Some(3),
        TimeRange::All => Some(4),
        TimeRange::Custom => None,
    };
    let view_range = cx.entity().clone();
    let range_tabs = segmented_tabs_opt(
        "ov-range-tabs",
        &m,
        range_selected,
        [
            text_tab(t!("range.h1").to_string(), &m),
            text_tab(t!("range.h24").to_string(), &m),
            text_tab(t!("range.d7").to_string(), &m),
            text_tab(t!("range.d30").to_string(), &m),
            text_tab(t!("range.all").to_string(), &m),
        ],
        move |idx, _, cx| {
            let tr = match idx {
                0 => TimeRange::Hour1,
                1 => TimeRange::Hour24,
                2 => TimeRange::Day7,
                3 => TimeRange::Day30,
                _ => TimeRange::All,
            };
            view_range.update(cx, |this, cx| {
                this.time_range = tr;
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            });
        },
    );

    let date_picker = div().w(px(if is_compact { 164.0 } else { 184.0 })).child(
        DatePicker::new(&app.data_date_picker)
            .with_size(sz)
            .cleanable(true)
            .placeholder(t!("range.custom_placeholder").to_string()),
    );

    let dns_select = div()
        .w(px(if is_compact { 112.0 } else { 126.0 }))
        .child(Select::new(&app.dns_filter_select).with_size(sz));

    let hide_direct_btn = filter_chip(
        "ov-hide-direct",
        &theme,
        cx,
        t!("overview.filter_hide_direct").to_string(),
        hide_direct,
        None,
        sz,
        Some(if hide_direct {
            IconName::EyeOff
        } else {
            IconName::Funnel
        }),
    )
    .tooltip(t!("settings.filter_direct").to_string())
    .on_click(cx.listener(|this, _, _, cx| {
        this.toggle_filter_direct(this.last_is_compact, cx);
    }));

    let filter_bar = h_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .flex_wrap()
        .items_center()
        .justify_between()
        .gap_2()
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_1p5()
                .child(range_tabs)
                .child(date_picker),
        )
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_1p5()
                .child(dns_select)
                .child(hide_direct_btn),
        );

    let layout = OverviewLayout::compute(viewport, &m, is_compact);

    let summary_strip = render_hero_telemetry_strip(
        &theme,
        &m,
        live.download_speed,
        live.upload_speed,
        &speed_history,
        live.active_connections,
        &overview,
        layout.is_narrow,
        cx,
    );

    match app.overview_sub_tab {
        OverviewSubTab::Analytics => {
            let analytics_body = ranking::render_analytics_body(
                app,
                &theme,
                &m,
                domain_grouping,
                daily_fmt,
                is_compact,
                layout.analytics_fit_viewport,
                layout.analytics_inspector_w,
                cx,
            );
            let inner = if layout.is_narrow {
                v_flex().w_full().min_w_0().p_3().gap_2p5()
            } else {
                v_flex().w_full().min_w_0().p(m.page_pad).gap(m.section_gap)
            }
            .when(layout.analytics_fit_viewport, |el| el.size_full())
            .child(header)
            .child(filter_bar)
            .child(summary_strip)
            .child(analytics_body);

            if layout.analytics_fit_viewport {
                inner.into_any_element()
            } else {
                v_flex()
                    .size_full()
                    .min_w_0()
                    .overflow_y_scrollbar()
                    .child(inner)
                    .into_any_element()
            }
        }
        OverviewSubTab::Trend => {
            let trends_body = trends::render_trends_body(
                app,
                &theme,
                &m,
                bucket_ms,
                daily_fmt,
                domain_grouping,
                hide_direct,
                &overview,
                &layout,
                cx,
            );

            let inner = if layout.is_narrow {
                v_flex().w_full().min_w_0().p_3().gap_2p5()
            } else {
                v_flex().w_full().min_w_0().p(m.page_pad).gap(m.section_gap)
            }
            .when(layout.fit_viewport, |el| el.size_full())
            .child(header)
            .child(filter_bar)
            .child(summary_strip)
            .child(trends_body);

            if layout.fit_viewport {
                inner.into_any_element()
            } else {
                v_flex()
                    .size_full()
                    .min_w_0()
                    .overflow_y_scrollbar()
                    .child(inner)
                    .into_any_element()
            }
        }
    }
}

/// Hero telemetry strip with 60s speed sparkline, download/upload bar, Fake-IP attribution,
/// and clickable Active Connections cell opening the external WebUI.
#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_hero_telemetry_strip(
    theme: &Theme,
    m: &UiMetrics,
    down_speed: i64,
    up_speed: i64,
    speed_history: &[(i64, i64, i64)],
    active_conns: usize,
    overview: &OverviewStats,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let fake_sub = if overview.unresolved_fake_ip_bytes > 0 {
        format!(
            "{} · {} {}",
            format_bytes(overview.fake_ip_bytes),
            t!("dns.unresolved"),
            format_bytes(overview.unresolved_fake_ip_bytes)
        )
    } else {
        format_bytes(overview.fake_ip_bytes)
    };

    let conn_sub = format!(
        "{} {} · {} {} · WebUI ↗",
        overview.process_count,
        t!("explorer.dim_process"),
        overview.host_count,
        t!("explorer.dim_host"),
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
                speed_history,
                true,
                false,
            ))
    });

    if is_compact {
        let cell = |icon: IconName, accent: Hsla, title: String, primary: String, sub: String| {
            card_surface(theme)
                .flex_1()
                .p(m.card_pad)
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
                                .child(title),
                        )
                        .child(lucide(icon, 13.0, accent)),
                )
                .child(
                    div()
                        .text_size(m.hero_value_px)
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

        let hover_bg = theme.colors.list_hover;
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
                            t!("overview.kpi_realtime_speed").to_string(),
                            format!("↓ {}", format_speed(down_speed)),
                            format!("↑ {}", format_speed(up_speed)),
                        )
                        .when_some(speed_spark, |el, sp| el.child(sp)),
                    )
                    .child(
                        cell(
                            IconName::Zap,
                            theme.colors.chart_2,
                            t!("overview.kpi_total_traffic").to_string(),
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
                        t!("overview.kpi_fakeip_ratio").to_string(),
                        format_percent(overview.fake_ip_ratio),
                        fake_sub,
                    ))
                    .child(
                        cell(
                            IconName::Network,
                            theme.colors.primary,
                            t!("overview.kpi_active_connections").to_string(),
                            active_conns.to_string(),
                            conn_sub,
                        )
                        .id("ov-hero-conns-compact")
                        .cursor_pointer()
                        .hover(move |st| st.bg(hover_bg))
                        .on_click(cx.listener(|this, _, _, _| {
                            this.open_external_webui();
                        })),
                    ),
            )
            .into_any_element();
    }

    let segment = |icon: IconName, accent: Hsla, title: String, primary: String, sub: String| {
        v_flex()
            .flex_1()
            .min_w_0()
            .px(m.card_pad)
            .py(m.hero_pad_y)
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
                            .child(title),
                    ),
            )
            .child(
                div()
                    .text_size(m.hero_value_px)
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

    let hover_bg = theme.colors.list_hover;
    card_surface(theme)
        .flex_shrink_0()
        .w_full()
        .py_0p5()
        .overflow_hidden()
        .child(
            h_flex()
                .w_full()
                .items_stretch()
                .child(
                    segment(
                        IconName::Gauge,
                        theme.colors.chart_1,
                        t!("overview.kpi_realtime_speed").to_string(),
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
                        t!("overview.kpi_total_traffic").to_string(),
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
                    t!("overview.kpi_fakeip_ratio").to_string(),
                    format_percent(overview.fake_ip_ratio),
                    fake_sub,
                ))
                .child(div().py_2().child(Separator::vertical()))
                .child(
                    segment(
                        IconName::Network,
                        theme.colors.primary,
                        t!("overview.kpi_active_connections").to_string(),
                        active_conns.to_string(),
                        conn_sub,
                    )
                    .id("ov-hero-conns")
                    .cursor_pointer()
                    .rounded_r(theme.radius_lg)
                    .hover(move |st| st.bg(hover_bg))
                    .on_click(cx.listener(|this, _, _, _| {
                        this.open_external_webui();
                    })),
                ),
        )
        .into_any_element()
}
