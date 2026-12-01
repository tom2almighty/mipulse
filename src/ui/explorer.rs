use crate::format::format_bytes;
use crate::i18n;
use crate::mihomo::{DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL};
use crate::storage::{AggregatedRow, Dimension, FlowKind, SortBy, TrendPoint};
use crate::ui::charts::composition::{
    build_top_composition, render_composition_strip, render_mini_composition_bar,
};
use crate::ui::charts::ranking_table::{
    render_compact_ranking_list, render_ranking_virtual_table, row_metric_value,
};
use crate::ui::charts::sankey::render_flow_sankey;
use crate::ui::charts::trend::render_sparkline;
use crate::ui::charts::{categorical_palette, format_share, others_color};
use crate::ui::components::{
    UiMetrics, card_surface, emoji_text, empty_view, icon_tab, option_button, status_tag,
    subtle_surface,
};
use crate::ui::{ExplorerViewMode, MiPulseApp, TrendMetric};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{Icon, Sizable, Theme, VirtualListScrollHandle, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

fn dim_label(s: &'static i18n::Strings, dim: Dimension) -> &'static str {
    match dim {
        Dimension::Process => s.dim_process,
        Dimension::Host => s.dim_host,
        Dimension::Outbound => s.dim_outbound,
        Dimension::Rule => s.dim_rule,
        Dimension::SourceIp => s.dim_source_ip,
        Dimension::DnsMode => s.dim_dns_mode,
    }
}

/// Multi-dimension traffic ranking, entity trend, cross-dimension drilldown, and Sankey flow.
#[inline(never)]
#[allow(clippy::too_many_arguments)]
pub fn render_analytics_body(
    app: &mut MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    domain_grouping: bool,
    hide_direct: bool,
    daily_fmt: bool,
    is_compact: bool,
    fit_viewport: bool,
    inspector_width: f32,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let metric = app.explorer_metric;
    let palette = categorical_palette(theme);
    let others_col = others_color(theme);

    let view_switch = h_flex()
        .items_center()
        .gap_1()
        .flex_shrink_0()
        .child(
            option_button(
                "exp-view-ranking",
                s.explorer_view_ranking,
                app.explorer_view_mode == ExplorerViewMode::Ranking,
                sz,
                Some(IconName::Trophy),
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.explorer_view_mode = ExplorerViewMode::Ranking;
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            })),
        )
        .child(
            option_button(
                "exp-view-flow",
                s.explorer_view_flow,
                app.explorer_view_mode == ExplorerViewMode::Flow,
                sz,
                Some(IconName::GitFork),
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.explorer_view_mode = ExplorerViewMode::Flow;
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            })),
        );

    let dns_group = h_flex().flex_wrap().items_center().gap_1().children(
        [
            ("", s.dns_all),
            (DNS_MODE_FAKE_IP, s.dns_fakeip),
            (DNS_MODE_FAKE_IP_UNRESOLVED, s.dns_unresolved),
            (DNS_MODE_NORMAL, s.dns_normal),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (code, lbl))| {
            let active = app.dns_filter == code;
            option_button(("exp-dns-btn", idx), lbl, active, sz, None).on_click(cx.listener(
                move |this, _, _, cx| {
                    this.dns_filter = code.to_string();
                    this.conn_page = 1;
                    this.explorer_scroll_handle = VirtualListScrollHandle::new();
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    cx.notify();
                },
            ))
        }),
    );

    let hide_direct_btn = option_button(
        "exp-hide-direct-btn",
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

    let domain_group_btn = option_button(
        "exp-domain-group-btn",
        s.toggle_domain_grouping_short,
        domain_grouping,
        sz,
        Some(IconName::Combine),
    )
    .tooltip(s.pref_domain_grouping)
    .on_click(cx.listener(|this, _, _, cx| {
        this.toggle_domain_grouping(this.last_is_compact, cx);
    }));

    if app.explorer_view_mode == ExplorerViewMode::Flow {
        let flow_presets = [
            (FlowKind::ProcessToOutbound, s.flow_proc_outbound),
            (FlowKind::RuleToOutbound, s.flow_rule_outbound),
            (FlowKind::ProcessToHost, s.flow_proc_host),
            (FlowKind::OutboundToHost, s.flow_outbound_host),
        ];
        let flow_buttons = h_flex().flex_wrap().items_center().gap_1().children(
            flow_presets
                .into_iter()
                .enumerate()
                .map(|(idx, (fk, lbl))| {
                    option_button(
                        ("exp-flow-kind", idx),
                        lbl,
                        app.explorer_flow_kind == fk,
                        sz,
                        None,
                    )
                    .on_click(cx.listener(move |this, _, _, cx| {
                        this.explorer_flow_kind = fk;
                        this.request_overview_refresh(true, this.last_is_compact, cx);
                        cx.notify();
                    }))
                }),
        );
        let targets_host = matches!(
            app.explorer_flow_kind,
            FlowKind::ProcessToHost | FlowKind::OutboundToHost
        );

        let flow_canvas = card_surface(theme)
            .w_full()
            .p(m.card_pad)
            .when(fit_viewport, |el| el.flex_1().min_h_0())
            .when(!fit_viewport, |el| el.h(px(440.0)).flex_shrink_0())
            .overflow_hidden()
            .child(render_flow_sankey(
                theme,
                s,
                &app.overview_analytics_cache.flow_edges,
                &palette,
                others_col,
            ));

        return v_flex()
            .w_full()
            .min_w_0()
            .when(fit_viewport, |el| el.flex_1().min_h_0())
            .gap(m.section_gap)
            .child(
                h_flex()
                    .flex_shrink_0()
                    .w_full()
                    .min_w_0()
                    .flex_wrap()
                    .items_center()
                    .justify_between()
                    .gap_2()
                    .child(flow_buttons)
                    .child(
                        h_flex()
                            .flex_wrap()
                            .items_center()
                            .gap_1p5()
                            .child(dns_group)
                            .child(hide_direct_btn)
                            .when(targets_host, |el| el.child(domain_group_btn))
                            .child(view_switch),
                    ),
            )
            .child(flow_canvas)
            .into_any_element();
    }

    let rows = app.overview_analytics_cache.rows.clone();
    let effective_sel = app.overview_analytics_cache.effective_sel.clone();
    let substats = app.overview_analytics_cache.substats.clone();
    let entity_trend = app.overview_analytics_cache.entity_trend.clone();
    let available_drill_dims = app.overview_analytics_cache.available_drill_dims.clone();
    let active_drill_dim = app.overview_analytics_cache.active_drill_dim;

    let total_sum: i64 = rows
        .iter()
        .map(|r| row_metric_value(r, metric))
        .sum::<i64>()
        .max(1);

    let search_q = app
        .explorer_search_input
        .read(cx)
        .value()
        .trim()
        .to_ascii_lowercase();
    let filtered_rows: Vec<AggregatedRow> = if search_q.is_empty() {
        rows.clone()
    } else {
        rows.iter()
            .filter(|r| r.label.to_ascii_lowercase().contains(&search_q))
            .cloned()
            .collect()
    };

    let selected_row_summary: Option<AggregatedRow> = effective_sel
        .as_deref()
        .and_then(|lbl| rows.iter().find(|r| r.label == lbl).cloned());

    let dims = [
        (Dimension::Process, IconName::Layers, s.dim_process),
        (Dimension::Host, IconName::Globe, s.dim_host),
        (Dimension::Outbound, IconName::ArrowUpRight, s.dim_outbound),
        (Dimension::Rule, IconName::Funnel, s.dim_rule),
        (Dimension::SourceIp, IconName::Monitor, s.dim_source_ip),
        (Dimension::DnsMode, IconName::Radio, s.dim_dns_mode),
    ];

    let dim_idx = dims
        .iter()
        .position(|(d, _, _)| *d == app.explorer_dim)
        .unwrap_or(0);
    let dim_tabs = TabBar::new("exp-dim-tabs")
        .underline()
        .with_size(sz)
        .max_w_full()
        .min_w_0()
        .last_empty_space(div())
        .selected_index(dim_idx)
        .children(
            dims.into_iter()
                .map(|(_, icon, lbl)| icon_tab(icon, lbl, m)),
        )
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            let next_dim = match *idx {
                0 => Dimension::Process,
                1 => Dimension::Host,
                2 => Dimension::Outbound,
                3 => Dimension::Rule,
                4 => Dimension::SourceIp,
                _ => Dimension::DnsMode,
            };
            this.explorer_dim = next_dim;
            this.explorer_drill_dim = None;
            this.explorer_selected_label = None;
            this.explorer_scroll_handle = VirtualListScrollHandle::new();
            this.request_overview_refresh(true, this.last_is_compact, cx);
            cx.notify();
        }));

    let metric_group = h_flex().flex_wrap().items_center().gap_1().children(
        [
            (TrendMetric::Both, SortBy::Total, s.metric_both, None),
            (
                TrendMetric::Download,
                SortBy::Download,
                s.metric_download,
                Some(IconName::ArrowDown),
            ),
            (
                TrendMetric::Upload,
                SortBy::Upload,
                s.metric_upload,
                Some(IconName::ArrowUp),
            ),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (tm, sb, lbl, ic))| {
            option_button(("exp-metric-btn", idx), lbl, metric == tm, sz, ic).on_click(cx.listener(
                move |this, _, _, cx| {
                    this.explorer_metric = tm;
                    this.explorer_sort = sb;
                    this.explorer_scroll_handle = VirtualListScrollHandle::new();
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    cx.notify();
                },
            ))
        }),
    );

    let scale_toggle = option_button(
        "exp-scale-toggle",
        if app.explorer_sqrt_scale {
            s.explorer_scale_sqrt
        } else {
            s.explorer_scale_linear
        },
        app.explorer_sqrt_scale,
        sz,
        Some(IconName::SlidersHorizontal),
    )
    .tooltip(s.explorer_scale_tooltip)
    .on_click(cx.listener(|this, _, _, cx| {
        this.explorer_sqrt_scale = !this.explorer_sqrt_scale;
        cx.notify();
    }));

    let search_box = div().w(px(if is_compact { 145.0 } else { 196.0 })).child(
        Input::new(&app.explorer_search_input)
            .prefix(IconName::Search)
            .cleanable(true)
            .with_size(sz),
    );

    let (comp_items, top3_ratio) = build_top_composition(
        &rows,
        metric,
        total_sum,
        &palette,
        others_col,
        s.other_items,
        5,
    );
    let comp_strip = (!rows.is_empty()).then(|| {
        let app_entity = cx.entity().clone();
        render_composition_strip(
            theme,
            m,
            s,
            comp_items,
            top3_ratio,
            rows.len(),
            effective_sel.as_deref(),
            move |lbl, _, cx| {
                app_entity.update(cx, |this, cx| {
                    this.explorer_selected_label = Some(lbl);
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    cx.notify();
                });
            },
        )
    });

    let app_for_sort = cx.entity().clone();
    let app_for_sel = cx.entity().clone();
    let primary_list = render_ranking_virtual_table(
        cx.entity(),
        &app.explorer_scroll_handle,
        effective_sel.as_deref(),
        theme,
        m,
        s,
        filtered_rows,
        metric,
        app.explorer_sort,
        total_sum,
        app.explorer_sqrt_scale,
        is_compact,
        fit_viewport,
        move |next_sort, _, cx| {
            app_for_sort.update(cx, |this, cx| {
                this.explorer_sort = next_sort;
                if matches!(next_sort, SortBy::Download) {
                    this.explorer_metric = TrendMetric::Download;
                } else if matches!(next_sort, SortBy::Upload) {
                    this.explorer_metric = TrendMetric::Upload;
                } else if matches!(next_sort, SortBy::Total) {
                    this.explorer_metric = TrendMetric::Both;
                }
                this.explorer_scroll_handle = VirtualListScrollHandle::new();
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            });
        },
        move |lbl, _, cx| {
            app_for_sel.update(cx, |this, cx| {
                this.explorer_selected_label = Some(lbl);
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            });
        },
    );

    let split_body: AnyElement = if is_compact {
        match effective_sel {
            Some(sel) => render_drilldown(
                theme,
                m,
                s,
                app.explorer_dim,
                sel,
                available_drill_dims,
                active_drill_dim,
                domain_grouping,
                daily_fmt,
                selected_row_summary.as_ref(),
                total_sum,
                &entity_trend,
                substats,
                metric,
                true,
                fit_viewport,
                inspector_width,
                cx,
            ),
            None => primary_list,
        }
    } else {
        let right_pane: AnyElement = match effective_sel {
            Some(sel) => render_drilldown(
                theme,
                m,
                s,
                app.explorer_dim,
                sel,
                available_drill_dims,
                active_drill_dim,
                domain_grouping,
                daily_fmt,
                selected_row_summary.as_ref(),
                total_sum,
                &entity_trend,
                substats,
                metric,
                false,
                fit_viewport,
                inspector_width,
                cx,
            ),
            None => card_surface(theme)
                .w(px(inspector_width))
                .flex_shrink_0()
                .when(fit_viewport, |el| el.h_full())
                .when(!fit_viewport, |el| el.h(px(400.0)))
                .items_center()
                .justify_center()
                .child(empty_view(
                    IconName::Compass,
                    s.substats_title,
                    Some(s.select_item_hint),
                ))
                .into_any_element(),
        };
        h_flex()
            .w_full()
            .min_w_0()
            .when(fit_viewport, |el| el.flex_1().min_h_0())
            .when(!fit_viewport, |el| el.h(px(400.0)).flex_shrink_0())
            .gap(m.section_gap)
            .child(primary_list)
            .child(right_pane)
            .into_any_element()
    };

    v_flex()
        .w_full()
        .min_w_0()
        .when(fit_viewport, |el| el.flex_1().min_h_0())
        .gap(m.section_gap)
        .child(
            v_flex()
                .flex_shrink_0()
                .w_full()
                .min_w_0()
                .gap_2()
                .child(
                    h_flex()
                        .w_full()
                        .min_w_0()
                        .flex_wrap()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .child(div().flex_1().min_w_0().child(dim_tabs))
                        .child(view_switch),
                )
                .child(
                    h_flex()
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
                                .child(metric_group)
                                .child(scale_toggle)
                                .child(search_box),
                        )
                        .child(
                            h_flex()
                                .flex_wrap()
                                .items_center()
                                .gap_1p5()
                                .child(dns_group)
                                .child(hide_direct_btn)
                                .when(app.explorer_dim == Dimension::Host, |el| {
                                    el.child(domain_group_btn)
                                }),
                        ),
                ),
        )
        .when_some(comp_strip, |el, strip| el.child(strip))
        .child(split_body)
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_drilldown(
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    parent_dim: Dimension,
    selected_lbl: String,
    available_drill_dims: Vec<Dimension>,
    active_drill_dim: Option<Dimension>,
    domain_grouping: bool,
    daily_fmt: bool,
    summary: Option<&AggregatedRow>,
    parent_total: i64,
    entity_trend: &[TrendPoint],
    substats: Vec<AggregatedRow>,
    metric: TrendMetric,
    is_compact: bool,
    fit_viewport: bool,
    inspector_width: f32,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let sub_count = substats.len();
    let sub_sum: i64 = substats
        .iter()
        .map(|r| row_metric_value(r, metric))
        .sum::<i64>()
        .max(1);

    let entity_share = summary
        .map(|r| row_metric_value(r, metric) as f64 / parent_total.max(1) as f64)
        .unwrap_or(0.0);

    let palette = categorical_palette(theme);
    let others_col = others_color(theme);
    let (mini_items, _) = build_top_composition(
        &substats,
        metric,
        sub_sum,
        &palette,
        others_col,
        s.other_items,
        5,
    );

    let trend_samples: Vec<(i64, i64, i64)> = entity_trend
        .iter()
        .map(|p| (p.timestamp, p.download, p.upload))
        .collect();

    let pivot_target = active_drill_dim
        .filter(|&d| d != parent_dim || (parent_dim == Dimension::Host && domain_grouping));
    let can_pivot = active_drill_dim.is_some_and(|d| d != parent_dim);

    let drill_dim_tabs = h_flex().flex_wrap().items_center().gap_1().children(
        available_drill_dims
            .into_iter()
            .enumerate()
            .map(|(idx, d)| {
                let active = active_drill_dim == Some(d);
                let is_subdomains = parent_dim == Dimension::Host && d == Dimension::Host;
                let lbl = if is_subdomains {
                    s.explorer_subdomains
                } else {
                    dim_label(s, d)
                };
                option_button(
                    ("exp-drill-dim", idx),
                    lbl,
                    active,
                    gpui_kit::component::Size::XSmall,
                    None,
                )
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.explorer_drill_dim = Some(d);
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    cx.notify();
                }))
            }),
    );

    let mut panel = card_surface(theme)
        .when(fit_viewport, |el| el.h_full().min_h_0())
        .when(!fit_viewport, |el| el.h(px(400.0)))
        .overflow_hidden()
        .p(m.card_pad)
        .gap_2();
    panel = if is_compact {
        panel.flex_1()
    } else {
        panel.w(px(inspector_width)).flex_shrink_0()
    };

    let app_entity = cx.entity().clone();
    let trailing_icon = if can_pivot {
        Some(IconName::ArrowUpRight)
    } else {
        None
    };

    panel
        .child(
            h_flex()
                .flex_shrink_0()
                .items_center()
                .justify_between()
                .gap_2()
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .flex_1()
                        .min_w_0()
                        .when(is_compact, |el| {
                            el.child(
                                Button::new("exp-back")
                                    .with_size(sz)
                                    .ghost()
                                    .icon(Icon::new(IconName::ChevronLeft))
                                    .label(s.back_to_list)
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.explorer_selected_label = None;
                                        this.explorer_drill_dim = None;
                                        this.request_overview_refresh(
                                            true,
                                            this.last_is_compact,
                                            cx,
                                        );
                                        cx.notify();
                                    })),
                            )
                        })
                        .child(
                            v_flex()
                                .flex_1()
                                .min_w_0()
                                .gap_0p5()
                                .child(
                                    h_flex()
                                        .items_center()
                                        .gap_1p5()
                                        .child(
                                            div()
                                                .text_xs()
                                                .font_weight(FontWeight::MEDIUM)
                                                .text_color(theme.colors.muted_foreground)
                                                .child(dim_label(s, parent_dim)),
                                        )
                                        .child(status_tag(
                                            format!("{sub_count} {}", s.explorer_items_suffix),
                                            TagVariant::Secondary,
                                        )),
                                )
                                .child(
                                    div()
                                        .text_sm()
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .text_color(theme.colors.foreground)
                                        .child(emoji_text(&selected_lbl)),
                                ),
                        ),
                )
                .child(status_tag(format_share(entity_share), TagVariant::Info)),
        )
        .when_some(summary, |el, row| {
            let total = (row.download + row.upload).max(1);
            let down_ratio = (row.download as f32 / total as f32).clamp(0.02, 0.98);
            el.child(
                subtle_surface(theme)
                    .flex_shrink_0()
                    .p_2()
                    .gap_1()
                    .child(
                        h_flex()
                            .items_center()
                            .justify_between()
                            .text_xs()
                            .child(
                                div()
                                    .font_weight(FontWeight::SEMIBOLD)
                                    .text_color(theme.colors.foreground)
                                    .child(format_bytes(row.total)),
                            )
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2p5()
                                    .child(
                                        div()
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(theme.colors.chart_1)
                                            .child(format!("↓ {}", format_bytes(row.download))),
                                    )
                                    .child(
                                        div()
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(theme.colors.chart_2)
                                            .child(format!("↑ {}", format_bytes(row.upload))),
                                    ),
                            ),
                    )
                    .child(
                        h_flex()
                            .w_full()
                            .h(px(4.5))
                            .rounded_full()
                            .bg(theme.colors.muted)
                            .overflow_hidden()
                            .gap(px(1.5))
                            .when(row.total > 0, |bar| {
                                bar.child(
                                    div()
                                        .h_full()
                                        .w(relative(down_ratio))
                                        .bg(theme.colors.chart_1),
                                )
                                .child(div().h_full().flex_1().bg(theme.colors.chart_2))
                            }),
                    ),
            )
        })
        .when(trend_samples.len() >= 2, |el| {
            el.child(
                subtle_surface(theme)
                    .flex_shrink_0()
                    .p_2()
                    .gap_1()
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(theme.colors.muted_foreground)
                            .child(s.explorer_entity_trend),
                    )
                    .child(
                        div()
                            .w_full()
                            .h(px(92.0))
                            .overflow_hidden()
                            .child(render_sparkline(
                                "exp-entity-trend",
                                theme,
                                s,
                                &trend_samples,
                                false,
                                daily_fmt,
                            )),
                    ),
            )
        })
        .child(Separator::horizontal())
        .child(
            h_flex()
                .flex_shrink_0()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_1p5()
                .child(
                    div()
                        .text_xs()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(theme.colors.muted_foreground)
                        .child(s.substats_title),
                )
                .child(drill_dim_tabs),
        )
        .when(!mini_items.is_empty(), |el| {
            el.child(div().flex_shrink_0().child(render_mini_composition_bar(
                theme,
                &mini_items,
                5.5,
            )))
        })
        .child(
            v_flex()
                .flex_1()
                .min_h_0()
                .overflow_y_scrollbar()
                .child(if substats.is_empty() {
                    empty_view(IconName::Compass, s.no_data, None).into_any_element()
                } else {
                    render_compact_ranking_list(
                        "exp-sub-row",
                        theme,
                        m,
                        substats,
                        metric,
                        sub_sum,
                        trailing_icon,
                        move |lbl, _, cx| {
                            if let Some(target_dim) = pivot_target
                                && target_dim != parent_dim
                            {
                                app_entity.update(cx, |this, cx| {
                                    this.explorer_dim = target_dim;
                                    this.explorer_drill_dim = None;
                                    this.explorer_selected_label = Some(lbl);
                                    this.explorer_scroll_handle = VirtualListScrollHandle::new();
                                    this.request_overview_refresh(true, this.last_is_compact, cx);
                                    cx.notify();
                                });
                            }
                        },
                    )
                    .into_any_element()
                }),
        )
        .into_any_element()
}
