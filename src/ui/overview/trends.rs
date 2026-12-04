use super::OverviewLayout;
use crate::format::{format_bytes, format_percent};
use crate::mihomo::{DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_REDIR_HOST};
use crate::storage::{AggregatedRow, Dimension, OverviewStats};
use crate::ui::charts::ranking_table::render_compact_ranking_list;
use crate::ui::charts::trend::{
    TrendDatum, build_trend_data, render_trend_chart, trend_peak_and_avg,
};
use crate::ui::charts::{categorical_palette, format_mb_tick, format_share};
use crate::ui::components::{
    UiMetrics, card_surface, empty_view, filter_chip, icon_only_tab, icon_tab, section_header,
    segmented_tabs, text_tab,
};
use crate::ui::state::{
    MiPulseApp, OverviewInsightTab, OverviewSubTab, TrendChartKind, TrendMetric,
};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::chart::PieChart;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::{Icon, Sizable, Theme, VirtualListScrollHandle, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;
use std::hash::{DefaultHasher, Hash, Hasher};

#[derive(Clone)]
struct PieDatum {
    label: SharedString,
    value: f32,
    bytes_label: SharedString,
    share_label: SharedString,
    color: Hsla,
}

#[allow(clippy::too_many_arguments)]
pub(super) fn render_trends_body(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    bucket_ms: i64,
    daily_fmt: bool,
    domain_grouping: bool,
    hide_direct: bool,
    overview: &OverviewStats,
    layout: &OverviewLayout,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let active_breakdown_dim = match app.overview_insight_tab {
        OverviewInsightTab::Outbounds => Dimension::Outbound,
        OverviewInsightTab::Processes => Dimension::Process,
        OverviewInsightTab::Hosts => Dimension::Host,
    };

    let trend_data = build_trend_data(&app.overview_trend_cache.trend, bucket_ms, daily_fmt);
    let breakdown_rows = app.overview_trend_cache.breakdown_rows.clone();
    let dns_rows = &app.overview_trend_cache.dns_rows;

    let palette = categorical_palette(theme);
    let dns_total: i64 = dns_rows.iter().map(|r| r.total).sum::<i64>().max(1);
    let pie_data: Vec<PieDatum> = dns_rows
        .iter()
        .filter(|r| r.total > 0)
        .map(|r| {
            let (label, color) = match r.label.as_str() {
                DNS_MODE_FAKE_IP => (t!("dns.fakeip_short").to_string(), palette[0]),
                DNS_MODE_FAKE_IP_UNRESOLVED => (t!("dns.unresolved").to_string(), palette[4]),
                DNS_MODE_REDIR_HOST => (t!("dns.redir_host").to_string(), palette[2]),
                _ => (t!("dns.normal").to_string(), palette[1]),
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

    let trend_card = render_trend_card(app, theme, m, trend_data, hide_direct, layout, cx);
    let breakdown_card = render_breakdown_card(
        app,
        theme,
        m,
        active_breakdown_dim,
        breakdown_rows,
        overview.total_bytes,
        domain_grouping,
        layout,
        cx,
    );
    let attribution_card = render_attribution_card(theme, m, pie_data, overview, layout);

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

    v_flex()
        .w_full()
        .min_w_0()
        .when(layout.fit_viewport, |el| el.flex_1().min_h_0())
        .gap(m.section_gap)
        .child(trend_card)
        .child(insights)
        .into_any_element()
}

#[inline(never)]
fn render_trend_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    trend_data: Vec<TrendDatum>,
    hide_direct: bool,
    layout: &OverviewLayout,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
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
                t!("overview.chart_peak"),
                format_mb_tick(peak_mb),
                t!("overview.chart_avg"),
                format_mb_tick(avg_mb)
            ))
    });

    let view_kind = cx.entity().clone();
    let kind_idx = match app.trend_chart_kind {
        TrendChartKind::Bar => 0,
        TrendChartKind::Area => 1,
    };
    let chart_kind_tabs = segmented_tabs(
        "ov-trend-kind-tabs",
        m,
        kind_idx,
        [
            icon_only_tab(
                IconName::ChartColumn,
                t!("overview.chart_type_bar").to_string(),
                m,
            ),
            icon_only_tab(
                IconName::ChartLine,
                t!("overview.chart_type_area").to_string(),
                m,
            ),
        ],
        move |idx, _, cx| {
            view_kind.update(cx, |this, cx| {
                this.trend_chart_kind = match idx {
                    0 => TrendChartKind::Bar,
                    _ => TrendChartKind::Area,
                };
                cx.notify();
            });
        },
    );

    let view_metric = cx.entity().clone();
    let metric_idx = match app.trend_metric {
        TrendMetric::Both => 0,
        TrendMetric::Download => 1,
        TrendMetric::Upload => 2,
    };
    let metric_tabs = segmented_tabs(
        "ov-trend-metric-tabs",
        m,
        metric_idx,
        [
            text_tab(t!("overview.metric_both").to_string(), m),
            text_tab(t!("overview.metric_download").to_string(), m),
            text_tab(t!("overview.metric_upload").to_string(), m),
        ],
        move |idx, _, cx| {
            view_metric.update(cx, |this, cx| {
                this.trend_metric = match idx {
                    0 => TrendMetric::Both,
                    1 => TrendMetric::Download,
                    _ => TrendMetric::Upload,
                };
                cx.notify();
            });
        },
    );

    let legend_and_controls = h_flex()
        .flex_wrap()
        .items_center()
        .gap_3()
        .text_xs()
        .text_color(theme.colors.muted_foreground)
        .when_some(stats_badge, |el, badge| el.child(badge))
        .when(
            !layout.is_narrow && app.trend_metric != TrendMetric::Upload,
            |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(div().size(px(7.0)).rounded_full().bg(c_down))
                        .child(t!("common.download").to_string()),
                )
            },
        )
        .when(
            !layout.is_narrow && app.trend_metric != TrendMetric::Download,
            |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(div().size(px(7.0)).rounded_full().bg(c_up))
                        .child(t!("common.upload").to_string()),
                )
            },
        )
        .child(chart_kind_tabs)
        .child(metric_tabs)
        .into_any_element();

    let title_row = section_header(
        theme,
        m,
        IconName::ChartArea,
        c_down,
        t!("overview.chart_traffic_trend").to_string(),
        Some(legend_and_controls),
    );

    let mut hasher = DefaultHasher::new();
    (
        app.time_range as u8,
        app.custom_range_ms,
        &app.dns_filter,
        hide_direct,
        app.selected_backend_id,
        app.trend_chart_kind as u8,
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
                t!("common.no_data").to_string(),
                Some(&t!("common.empty_hint")),
            ))
            .into_any_element()
    } else {
        let chart = render_trend_chart(
            theme,
            trend_data,
            app.trend_chart_kind,
            app.trend_metric,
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
        .when(fit_viewport, |el| el.flex_1().min_h(px(180.0)))
        .when(!fit_viewport, |el| el.flex_shrink_0())
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(title_row)
        .child(chart_body)
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_breakdown_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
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
        .child(icon_tab(
            IconName::ArrowUpRight,
            t!("overview.chart_top_outbounds").to_string(),
            m,
        ))
        .child(icon_tab(
            IconName::Layers,
            t!("overview.chart_top_processes").to_string(),
            m,
        ))
        .child(icon_tab(
            IconName::Globe,
            t!("overview.chart_top_hosts").to_string(),
            m,
        ))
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
            .child(empty_view(
                IconName::Compass,
                t!("common.no_data").to_string(),
                None,
            ))
            .into_any_element()
    } else {
        let list = render_compact_ranking_list(
            "ov-bd-row",
            theme,
            m,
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

    let full_ranking_btn = Button::new("ov-view-full-ranking")
        .xsmall()
        .ghost()
        .icon(Icon::new(IconName::ArrowRight))
        .label(t!("overview.view_full_ranking").to_string())
        .on_click(cx.listener(move |this, _, _, cx| {
            this.explorer_dim = dim;
            this.explorer_drill_dim = None;
            this.explorer_selected_label = None;
            this.explorer_scroll_handle = VirtualListScrollHandle::new();
            this.overview_sub_tab = OverviewSubTab::Analytics;
            this.request_overview_refresh(true, this.last_is_compact, cx);
            cx.notify();
        }));

    let header_trailing = h_flex()
        .items_center()
        .gap_1()
        .when(
            app.overview_insight_tab == OverviewInsightTab::Hosts,
            |el| {
                el.child(
                    filter_chip(
                        "ov-bd-domain-group",
                        theme,
                        cx,
                        t!("overview.toggle_domain_grouping_short").to_string(),
                        domain_grouping,
                        None,
                        gpui_kit::component::Size::XSmall,
                        Some(IconName::Combine),
                    )
                    .tooltip(t!("settings.domain_grouping").to_string())
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.toggle_domain_grouping(this.last_is_compact, cx);
                    })),
                )
            },
        )
        .child(full_ranking_btn)
        .into_any_element();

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
            IconName::Layers,
            theme.colors.chart_1,
            t!("overview.traffic_breakdown_title").to_string(),
            Some(header_trailing),
        ))
        .child(div().w_full().min_w_0().flex_shrink_0().child(tabs))
        .child(body)
        .into_any_element()
}

#[inline(never)]
fn render_attribution_card(
    theme: &Theme,
    m: &UiMetrics,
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
            .child(empty_view(
                IconName::ChartPie,
                t!("common.no_data").to_string(),
                None,
            ))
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
                            .child(t!("dns.fakeip_short").to_string()),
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
                            .w_full()
                            .min_w_0()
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
        t!("overview.chart_dns_breakdown").to_string(),
        None,
    ))
    .child(pie_block)
    .into_any_element()
}
