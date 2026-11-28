use crate::format::format_bytes;
use crate::i18n;
use crate::mihomo::{DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL};
use crate::storage::{AggregatedRow, Dimension};
use crate::ui::components::{
    UiMetrics, card_surface, emoji_text, empty_view, icon_tab, lucide, option_button, progress_bar,
    stacked_traffic_bar, status_tag, subtle_surface,
};
use crate::ui::{MiPulseApp, TrendMetric};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::chart::PieChart;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

#[derive(Clone)]
struct SubPieSlice {
    label: SharedString,
    value: f32,
    bytes_label: SharedString,
    share_label: SharedString,
    color: Hsla,
}

fn metric_value(row: &AggregatedRow, metric: TrendMetric) -> i64 {
    match metric {
        TrendMetric::Both => row.total,
        TrendMetric::Download => row.download,
        TrendMetric::Upload => row.upload,
    }
}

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

/// Resolves the contextual relation subtitle and optional cross-dimension pivot target for
/// `storage::query_substats`.
fn substats_relation(
    s: &'static i18n::Strings,
    dim: Dimension,
    primary_label: &str,
    domain_grouping: bool,
) -> (String, Option<Dimension>) {
    let parent = dim_label(s, dim);
    let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
    if dim == Dimension::Host {
        if domain_grouping && !is_ip {
            (format!("{parent} → {}", s.explorer_subdomains), None)
        } else {
            (
                format!("{parent} → {}", s.dim_process),
                Some(Dimension::Process),
            )
        }
    } else {
        (format!("{parent} → {}", s.dim_host), Some(Dimension::Host))
    }
}

/// Multi-dimension traffic breakdown inspector embedded inside the unified Overview workspace.
#[inline(never)]
#[allow(clippy::too_many_arguments)]
pub fn render_analytics_body(
    app: &mut MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    domain_grouping: bool,
    hide_direct: bool,
    is_compact: bool,
    fit_viewport: bool,
    inspector_width: f32,
    pie_px: f32,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let metric = app.explorer_metric;

    let rows = app.overview_analytics_cache.rows.clone();
    let effective_sel = app.overview_analytics_cache.effective_sel.clone();
    let substats = app.overview_analytics_cache.substats.clone();

    let total_sum: i64 = rows
        .iter()
        .map(|r| metric_value(r, metric))
        .sum::<i64>()
        .max(1);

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
        .children(dims.into_iter().map(|(_, icon, lbl)| icon_tab(icon, lbl)))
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
            this.explorer_selected_label = None;
            this.request_overview_refresh(true, this.last_is_compact, cx);
            cx.notify();
        }));

    let metric_group = h_flex().flex_wrap().items_center().gap_1().children(
        [
            (TrendMetric::Both, s.metric_both, None),
            (
                TrendMetric::Download,
                s.metric_download,
                Some(IconName::ArrowDown),
            ),
            (
                TrendMetric::Upload,
                s.metric_upload,
                Some(IconName::ArrowUp),
            ),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (tm, lbl, ic))| {
            option_button(("exp-metric-btn", idx), lbl, metric == tm, sz, ic).on_click(cx.listener(
                move |this, _, _, cx| {
                    this.explorer_metric = tm;
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    cx.notify();
                },
            ))
        }),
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

    let primary_list = render_primary_list(
        effective_sel.as_deref(),
        theme,
        m,
        s,
        rows,
        total_sum,
        metric,
        is_compact,
        fit_viewport,
        cx,
    );

    let split_body: AnyElement = if is_compact {
        match effective_sel {
            Some(sel) => {
                let (relation_title, pivot_dim) =
                    substats_relation(s, app.explorer_dim, &sel, domain_grouping);
                render_drilldown(
                    theme,
                    m,
                    s,
                    sel,
                    relation_title,
                    pivot_dim,
                    selected_row_summary.as_ref(),
                    total_sum,
                    substats,
                    metric,
                    true,
                    fit_viewport,
                    inspector_width,
                    pie_px,
                    cx,
                )
            }
            None => primary_list,
        }
    } else {
        let right_pane: AnyElement = match effective_sel {
            Some(sel) => {
                let (relation_title, pivot_dim) =
                    substats_relation(s, app.explorer_dim, &sel, domain_grouping);
                render_drilldown(
                    theme,
                    m,
                    s,
                    sel,
                    relation_title,
                    pivot_dim,
                    selected_row_summary.as_ref(),
                    total_sum,
                    substats,
                    metric,
                    false,
                    fit_viewport,
                    inspector_width,
                    pie_px,
                    cx,
                )
            }
            None => card_surface(theme)
                .w(px(inspector_width))
                .flex_shrink_0()
                .when(fit_viewport, |el| el.h_full())
                .when(!fit_viewport, |el| el.h(px(360.0)))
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
            .when(!fit_viewport, |el| el.h(px(360.0)).flex_shrink_0())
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
                .child(div().w_full().min_w_0().child(dim_tabs))
                .child(
                    h_flex()
                        .w_full()
                        .min_w_0()
                        .flex_wrap()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .child(metric_group)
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
        .child(split_body)
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_primary_list(
    effective_selected: Option<&str>,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    rows: Vec<AggregatedRow>,
    sum_val: i64,
    metric: TrendMetric,
    is_compact: bool,
    fit_viewport: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let max_val = rows
        .first()
        .map(|r| metric_value(r, metric).max(1))
        .unwrap_or(1);
    let bar_color = match metric {
        TrendMetric::Upload => theme.colors.chart_2,
        _ => theme.colors.chart_1,
    };
    let list_active = theme.colors.list_active;
    let list_hover = theme.colors.list_hover;

    card_surface(theme)
        .flex_1()
        .when(fit_viewport, |el| el.h_full().min_h_0())
        .when(!fit_viewport, |el| el.h(px(360.0)))
        .overflow_y_scrollbar()
        .p(m.card_pad)
        .gap_1()
        .child(if rows.is_empty() {
            empty_view(IconName::Compass, s.no_data, Some(s.empty_hint)).into_any_element()
        } else {
            v_flex()
                .gap_1()
                .children(rows.into_iter().enumerate().map(|(idx, row)| {
                    let selected = effective_selected == Some(row.label.as_str());
                    let val = metric_value(&row, metric);
                    let ratio = val as f32 / max_val as f32;
                    let share_pct = (val as f64 / sum_val as f64) * 100.0;
                    let label_click = row.label.clone();

                    let value_text = match metric {
                        TrendMetric::Both => {
                            if is_compact {
                                format_bytes(row.total)
                            } else {
                                format!(
                                    "{}  (↓{} ↑{})",
                                    format_bytes(row.total),
                                    format_bytes(row.download),
                                    format_bytes(row.upload)
                                )
                            }
                        }
                        TrendMetric::Download => format!("↓ {}", format_bytes(row.download)),
                        TrendMetric::Upload => format!("↑ {}", format_bytes(row.upload)),
                    };
                    let val_color = match metric {
                        TrendMetric::Download => theme.colors.chart_1,
                        TrendMetric::Upload => theme.colors.chart_2,
                        TrendMetric::Both => theme.colors.muted_foreground,
                    };

                    let bar = match metric {
                        TrendMetric::Both => {
                            stacked_traffic_bar(theme, ratio, row.download, row.upload, 4.5)
                        }
                        _ => progress_bar(theme, ratio, bar_color, 4.5),
                    };

                    v_flex()
                        .id(("exp-row", idx))
                        .px_2p5()
                        .py_2()
                        .gap_1p5()
                        .rounded(theme.radius)
                        .cursor_pointer()
                        .bg(if selected {
                            list_active
                        } else {
                            hsla(0.0, 0.0, 0.0, 0.0)
                        })
                        .hover(move |st| st.bg(if selected { list_active } else { list_hover }))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.explorer_selected_label = Some(label_click.clone());
                            this.request_overview_refresh(true, this.last_is_compact, cx);
                            cx.notify();
                        }))
                        .child(
                            h_flex()
                                .items_center()
                                .justify_between()
                                .gap_2()
                                .child(
                                    h_flex()
                                        .items_center()
                                        .gap_2()
                                        .flex_1()
                                        .min_w_0()
                                        .child(
                                            div()
                                                .w(px(18.0))
                                                .flex_shrink_0()
                                                .text_xs()
                                                .font_weight(FontWeight::SEMIBOLD)
                                                .text_color(if selected {
                                                    theme.colors.primary
                                                } else {
                                                    theme.colors.muted_foreground
                                                })
                                                .child(format!("{}", idx + 1)),
                                        )
                                        .child(
                                            div()
                                                .flex_1()
                                                .min_w_0()
                                                .text_xs()
                                                .font_weight(FontWeight::MEDIUM)
                                                .text_color(if selected {
                                                    theme.colors.primary
                                                } else {
                                                    theme.colors.foreground
                                                })
                                                .child(emoji_text(&row.label)),
                                        ),
                                )
                                .child(
                                    h_flex()
                                        .items_center()
                                        .gap_2()
                                        .flex_shrink_0()
                                        .child(
                                            div()
                                                .text_xs()
                                                .font_weight(FontWeight::MEDIUM)
                                                .text_color(val_color)
                                                .child(value_text),
                                        )
                                        .child(
                                            div()
                                                .w(px(34.0))
                                                .text_right()
                                                .text_xs()
                                                .text_color(theme.colors.muted_foreground)
                                                .child(format!("{share_pct:.0}%")),
                                        )
                                        .child(lucide(
                                            IconName::ChevronRight,
                                            13.0,
                                            if selected {
                                                theme.colors.primary
                                            } else {
                                                theme.colors.muted_foreground
                                            },
                                        )),
                                ),
                        )
                        .child(bar)
                }))
                .into_any_element()
        })
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_drilldown(
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    selected_lbl: String,
    relation_title: String,
    pivot_dim: Option<Dimension>,
    summary: Option<&AggregatedRow>,
    parent_total: i64,
    substats: Vec<AggregatedRow>,
    metric: TrendMetric,
    is_compact: bool,
    fit_viewport: bool,
    inspector_width: f32,
    pie_px: f32,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let sub_count = substats.len();
    let max_sub = substats
        .first()
        .map(|r| metric_value(r, metric).max(1))
        .unwrap_or(1);
    let sub_sum: i64 = substats
        .iter()
        .map(|r| metric_value(r, metric))
        .sum::<i64>()
        .max(1);
    let bar_color = match metric {
        TrendMetric::Upload => theme.colors.chart_2,
        _ => theme.colors.chart_1,
    };

    let entity_share = summary
        .map(|r| (metric_value(r, metric) as f64 / parent_total.max(1) as f64) * 100.0)
        .unwrap_or(0.0);

    let slice_colors = [
        theme.colors.chart_1,
        theme.colors.chart_2,
        theme.colors.chart_3,
        theme.colors.chart_4,
        theme.colors.chart_5,
        theme.colors.muted_foreground,
    ];
    let mut pie_slices: Vec<SubPieSlice> = Vec::new();
    let mut others_bytes: i64 = 0;
    for (idx, sr) in substats.iter().enumerate() {
        let v = metric_value(sr, metric);
        if v <= 0 {
            continue;
        }
        if idx < 5 {
            let pct = (v as f64 / sub_sum as f64) * 100.0;
            pie_slices.push(SubPieSlice {
                label: sr.label.clone().into(),
                value: (v as f64 / (1024.0 * 1024.0)).max(0.01) as f32,
                bytes_label: format_bytes(v).into(),
                share_label: format!("{pct:.0}%").into(),
                color: slice_colors[idx % slice_colors.len()],
            });
        } else {
            others_bytes += v;
        }
    }
    if others_bytes > 0 {
        let pct = (others_bytes as f64 / sub_sum as f64) * 100.0;
        pie_slices.push(SubPieSlice {
            label: s.other_items.into(),
            value: (others_bytes as f64 / (1024.0 * 1024.0)).max(0.01) as f32,
            bytes_label: format_bytes(others_bytes).into(),
            share_label: format!("{pct:.0}%").into(),
            color: theme.colors.muted_foreground,
        });
    }

    let pie_outer_r = (pie_px * 0.5 - 8.0).max(24.0);
    let hover_bg = theme.colors.list_hover;
    let mut panel = card_surface(theme)
        .when(fit_viewport, |el| el.h_full().min_h_0())
        .when(!fit_viewport, |el| el.h(px(360.0)))
        .overflow_hidden()
        .p(m.card_pad)
        .gap_2p5();
    panel = if is_compact {
        panel.flex_1()
    } else {
        panel.w(px(inspector_width)).flex_shrink_0()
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
                                                .truncate()
                                                .child(relation_title),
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
                .child(status_tag(format!("{entity_share:.0}%"), TagVariant::Info)),
        )
        .child(Separator::horizontal())
        .when_some(summary, |el, row| {
            let total = (row.download + row.upload).max(1);
            let down_ratio = (row.download as f32 / total as f32).clamp(0.02, 0.98);
            el.child(
                subtle_surface(theme)
                    .flex_shrink_0()
                    .p_2p5()
                    .gap_1p5()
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
                            .h(px(5.0))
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
        .when(!pie_slices.is_empty(), |el| {
            let legend: Vec<(SharedString, SharedString, Hsla)> = pie_slices
                .iter()
                .take(4)
                .map(|sl| (sl.label.clone(), sl.share_label.clone(), sl.color))
                .collect();
            el.child(
                h_flex()
                    .flex_shrink_0()
                    .items_center()
                    .gap_3()
                    .child(
                        div()
                            .size(px(pie_px))
                            .flex_shrink_0()
                            .overflow_hidden()
                            .child(
                                PieChart::new(pie_slices)
                                    .id("explorer-substats-pie")
                                    .interactive(true)
                                    .value(|d| d.value)
                                    .color(|d| d.color)
                                    .tooltip_name(|d| d.label.clone())
                                    .tooltip_value(|d, _, _| {
                                        format!("{} ({})", d.bytes_label, d.share_label).into()
                                    })
                                    .outer_radius(pie_outer_r)
                                    .inner_radius_ratio(0.60)
                                    .pad_angle(0.03),
                            ),
                    )
                    .child(
                        v_flex()
                            .flex_1()
                            .min_w_0()
                            .gap_1()
                            .child(
                                div()
                                    .text_xs()
                                    .font_weight(FontWeight::SEMIBOLD)
                                    .text_color(theme.colors.muted_foreground)
                                    .child(s.explorer_share_chart),
                            )
                            .children(legend.into_iter().map(|(lbl, share, col)| {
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
                                                    .size(px(6.5))
                                                    .rounded_full()
                                                    .bg(col)
                                                    .flex_shrink_0(),
                                            )
                                            .child(
                                                div()
                                                    .min_w_0()
                                                    .text_color(theme.colors.foreground)
                                                    .truncate()
                                                    .child(lbl),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .flex_shrink_0()
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(theme.colors.muted_foreground)
                                            .child(share),
                                    )
                            })),
                    ),
            )
            .child(Separator::horizontal())
        })
        .child(
            v_flex()
                .flex_1()
                .min_h_0()
                .overflow_y_scrollbar()
                .gap_1()
                .child(if substats.is_empty() {
                    empty_view(IconName::Compass, s.no_data, None).into_any_element()
                } else {
                    v_flex()
                        .gap_1()
                        .children(substats.into_iter().enumerate().map(|(idx, sr)| {
                            let val = metric_value(&sr, metric);
                            let ratio = val as f32 / max_sub as f32;
                            let share_pct = (val as f64 / sub_sum as f64) * 100.0;
                            let bar = match metric {
                                TrendMetric::Both => {
                                    stacked_traffic_bar(theme, ratio, sr.download, sr.upload, 4.0)
                                }
                                _ => progress_bar(theme, ratio, bar_color, 4.0),
                            };
                            let pivot_label = sr.label.clone();

                            v_flex()
                                .id(("exp-sub-row", idx))
                                .px_2()
                                .py_1p5()
                                .gap_1()
                                .rounded(theme.radius)
                                .when_some(pivot_dim, |el, target_dim| {
                                    el.cursor_pointer()
                                        .hover(move |st| st.bg(hover_bg))
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            this.explorer_dim = target_dim;
                                            this.explorer_selected_label =
                                                Some(pivot_label.clone());
                                            this.request_overview_refresh(
                                                true,
                                                this.last_is_compact,
                                                cx,
                                            );
                                            cx.notify();
                                        }))
                                })
                                .child(
                                    h_flex()
                                        .items_center()
                                        .justify_between()
                                        .gap_2()
                                        .text_xs()
                                        .child(
                                            h_flex()
                                                .items_center()
                                                .gap_1p5()
                                                .flex_1()
                                                .min_w_0()
                                                .child(
                                                    div()
                                                        .w(px(16.0))
                                                        .flex_shrink_0()
                                                        .text_color(theme.colors.muted_foreground)
                                                        .child(format!("{}", idx + 1)),
                                                )
                                                .child(
                                                    div()
                                                        .flex_1()
                                                        .min_w_0()
                                                        .font_weight(FontWeight::MEDIUM)
                                                        .text_color(theme.colors.foreground)
                                                        .child(emoji_text(&sr.label)),
                                                ),
                                        )
                                        .child(
                                            h_flex()
                                                .items_center()
                                                .gap_1p5()
                                                .flex_shrink_0()
                                                .child(
                                                    div()
                                                        .font_weight(FontWeight::MEDIUM)
                                                        .text_color(theme.colors.foreground)
                                                        .child(format_bytes(val)),
                                                )
                                                .child(
                                                    div()
                                                        .w(px(30.0))
                                                        .text_right()
                                                        .text_color(theme.colors.muted_foreground)
                                                        .child(format!("{share_pct:.0}%")),
                                                )
                                                .when(pivot_dim.is_some(), |el| {
                                                    el.child(lucide(
                                                        IconName::ArrowUpRight,
                                                        11.0,
                                                        theme.colors.muted_foreground,
                                                    ))
                                                }),
                                        ),
                                )
                                .child(bar)
                        }))
                        .into_any_element()
                }),
        )
        .into_any_element()
}
