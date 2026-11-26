use crate::format::format_bytes;
use crate::i18n;
use crate::mihomo::{DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL};
use crate::storage::{AggregatedRow, Dimension};
use crate::ui::components::{
    Palette, card_surface, emoji_text, empty_state, icon_tab, lucide, progress_bar,
};
use crate::ui::{MiPulseApp, TimeRange, TrendMetric};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::tab::{Tab, TabBar};
use gpui_kit::component::{ActiveTheme, Icon, Sizable, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

fn metric_value(row: &AggregatedRow, metric: TrendMetric) -> i64 {
    match metric {
        TrendMetric::Both => row.total,
        TrendMetric::Download => row.download,
        TrendMetric::Upload => row.upload,
    }
}

fn sort_rows_by_metric(rows: &mut [AggregatedRow], metric: TrendMetric) {
    rows.sort_by(|a, b| {
        metric_value(b, metric)
            .cmp(&metric_value(a, metric))
            .then_with(|| b.total.cmp(&a.total))
    });
}

#[inline(never)]
pub fn render_explorer(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let ui_cfg = app.state.core.config().ui;
    let p = Palette::from_theme(&theme, &ui_cfg);
    let now_ms = chrono::Utc::now().timestamp_millis();
    let (start_ms, end_ms, _bucket, use_summary, _) =
        app.time_range.query_params(now_ms, app.custom_range_ms);
    let buf = app.state.collector.snapshot_buffer();
    let domain_grouping = app.state.config.read().monitor.domain_grouping_enabled;
    let metric = app.explorer_metric;

    let mut rows: Vec<AggregatedRow> = app
        .state
        .storage
        .query_aggregate(
            app.selected_backend_id,
            app.explorer_dim,
            start_ms,
            end_ms,
            use_summary,
            &app.dns_filter,
            domain_grouping,
            &buf,
        )
        .unwrap_or_default();
    sort_rows_by_metric(&mut rows, metric);

    let mut substats: Vec<AggregatedRow> = app
        .explorer_selected_label
        .as_deref()
        .map(|lbl| {
            app.state
                .storage
                .query_substats(
                    app.selected_backend_id,
                    app.explorer_dim,
                    lbl,
                    start_ms,
                    end_ms,
                    use_summary,
                    &app.dns_filter,
                    domain_grouping,
                    &buf,
                )
                .unwrap_or_default()
        })
        .unwrap_or_default();
    sort_rows_by_metric(&mut substats, metric);

    let dims = [
        (Dimension::Process, IconName::Layers, s.dim_process),
        (Dimension::Host, IconName::Globe, s.dim_host),
        (Dimension::Outbound, IconName::ArrowUpRight, s.dim_outbound),
        (Dimension::Rule, IconName::Funnel, s.dim_rule),
        (Dimension::SourceIp, IconName::Monitor, s.dim_source_ip),
        (Dimension::DnsMode, IconName::Radio, s.dim_dns_mode),
    ];

    let range_pills = TabBar::new("exp-range-tabs")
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
        .child(range_pills)
        .child(date_picker);

    let dim_idx = dims
        .iter()
        .position(|(d, _, _)| *d == app.explorer_dim)
        .unwrap_or(0);
    let dim_tabs = TabBar::new("exp-dim-tabs")
        .segmented()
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
            cx.notify();
        }));

    let metric_idx = match metric {
        TrendMetric::Both => 0,
        TrendMetric::Download => 1,
        TrendMetric::Upload => 2,
    };
    let metric_tabs = TabBar::new("exp-metric-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(metric_idx)
        .child(Tab::new().label(s.metric_both))
        .child(icon_tab(IconName::ArrowDown, s.metric_download))
        .child(icon_tab(IconName::ArrowUp, s.metric_upload))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.explorer_metric = match *idx {
                1 => TrendMetric::Download,
                2 => TrendMetric::Upload,
                _ => TrendMetric::Both,
            };
            cx.notify();
        }));

    let dns_idx = match app.dns_filter.as_str() {
        DNS_MODE_FAKE_IP => 1,
        DNS_MODE_FAKE_IP_UNRESOLVED => 2,
        DNS_MODE_NORMAL => 3,
        _ => 0,
    };
    let dns_tabs = TabBar::new("exp-dns-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(dns_idx)
        .child(Tab::new().label(s.dns_all))
        .child(Tab::new().label(s.dns_fakeip))
        .child(Tab::new().label(s.dns_unresolved))
        .child(Tab::new().label(s.dns_normal))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.dns_filter = match *idx {
                1 => DNS_MODE_FAKE_IP.to_string(),
                2 => DNS_MODE_FAKE_IP_UNRESOLVED.to_string(),
                3 => DNS_MODE_NORMAL.to_string(),
                _ => String::new(),
            };
            cx.notify();
        }));

    let primary_list = render_primary_list(app, &p, s, rows, metric, is_compact, cx);

    let body: AnyElement = if is_compact {
        match app.explorer_selected_label.clone() {
            Some(sel) => render_drilldown(&p, s, sel, substats, metric, true, cx),
            None => primary_list,
        }
    } else {
        let right_pane: AnyElement = match app.explorer_selected_label.clone() {
            Some(sel) => render_drilldown(&p, s, sel, substats, metric, false, cx),
            None => card_surface(&p)
                .w(px(330.0))
                .flex_shrink_0()
                .h_full()
                .items_center()
                .justify_center()
                .child(empty_state(
                    &p,
                    IconName::Compass,
                    s.substats_title,
                    Some(s.select_item_hint),
                ))
                .into_any_element(),
        };
        h_flex()
            .flex_1()
            .min_h_0()
            .gap_4()
            .child(primary_list)
            .child(right_pane)
            .into_any_element()
    };

    let mut root = v_flex().size_full();
    root = if is_compact {
        root.px_3().pt_3().pb(px(86.0)).gap_3()
    } else {
        root.p_6().gap_4()
    };

    let header: AnyElement = if is_compact {
        v_flex()
            .gap_2p5()
            .child(
                div()
                    .text_xl()
                    .font_weight(FontWeight::BOLD)
                    .child(s.explorer_title),
            )
            .child(time_controls)
            .into_any_element()
    } else {
        h_flex()
            .flex_wrap()
            .items_center()
            .justify_between()
            .gap_3()
            .child(
                div()
                    .text_xl()
                    .font_weight(FontWeight::BOLD)
                    .child(s.explorer_title),
            )
            .child(time_controls)
            .into_any_element()
    };

    root.child(header)
        .child(
            h_flex()
                .items_center()
                .justify_between()
                .flex_wrap()
                .gap_2()
                .child(dim_tabs)
                .child(
                    h_flex()
                        .flex_wrap()
                        .items_center()
                        .gap_2()
                        .child(metric_tabs)
                        .child(dns_tabs),
                ),
        )
        .child(body)
}

#[inline(never)]
fn render_primary_list(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    rows: Vec<AggregatedRow>,
    metric: TrendMetric,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let max_val = rows
        .first()
        .map(|r| metric_value(r, metric).max(1))
        .unwrap_or(1);
    let bar_color = match metric {
        TrendMetric::Upload => p.success,
        _ => p.info,
    };

    card_surface(p)
        .flex_1()
        .h_full()
        .min_w_0()
        .overflow_y_scrollbar()
        .p_3()
        .gap_1()
        .child(if rows.is_empty() {
            empty_state(p, IconName::Compass, s.no_data, Some(s.empty_hint)).into_any_element()
        } else {
            v_flex()
                .gap_1()
                .children(rows.into_iter().enumerate().map(|(idx, row)| {
                    let selected =
                        app.explorer_selected_label.as_deref() == Some(row.label.as_str());
                    let val = metric_value(&row, metric);
                    let ratio = val as f32 / max_val as f32;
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
                        TrendMetric::Download => p.info,
                        TrendMetric::Upload => p.success,
                        TrendMetric::Both => p.muted,
                    };

                    v_flex()
                        .id(("exp-row", idx))
                        .px_3()
                        .py_2p5()
                        .gap_1p5()
                        .rounded(p.radius.md)
                        .cursor_pointer()
                        .bg(if selected {
                            p.brand_soft
                        } else {
                            hsla(0.0, 0.0, 0.0, 0.0)
                        })
                        .hover(|st| st.bg(if selected { p.brand_soft } else { p.hover }))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.explorer_selected_label = Some(label_click.clone());
                            cx.notify();
                        }))
                        .child(
                            h_flex()
                                .items_center()
                                .justify_between()
                                .gap_2()
                                .child(
                                    div()
                                        .flex_1()
                                        .min_w_0()
                                        .text_xs()
                                        .font_weight(FontWeight::MEDIUM)
                                        .text_color(if selected { p.brand } else { p.foreground })
                                        .child(emoji_text(&row.label)),
                                )
                                .child(
                                    h_flex()
                                        .items_center()
                                        .gap_1()
                                        .flex_shrink_0()
                                        .child(
                                            div()
                                                .text_xs()
                                                .font_weight(FontWeight::MEDIUM)
                                                .text_color(val_color)
                                                .child(value_text),
                                        )
                                        .child(lucide(IconName::ChevronRight, 13.0, p.muted)),
                                ),
                        )
                        .child(progress_bar(p, ratio, bar_color, 4.0))
                }))
                .into_any_element()
        })
        .into_any_element()
}

#[inline(never)]
fn render_drilldown(
    p: &Palette,
    s: &'static i18n::Strings,
    selected_lbl: String,
    substats: Vec<AggregatedRow>,
    metric: TrendMetric,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let max_sub = substats
        .first()
        .map(|r| metric_value(r, metric).max(1))
        .unwrap_or(1);
    let bar_color = match metric {
        TrendMetric::Upload => p.success,
        _ => p.info,
    };

    let mut panel = card_surface(p).h_full().p_4().gap_3();
    panel = if is_compact {
        panel.flex_1().min_w_0()
    } else {
        panel.w(px(360.0)).flex_shrink_0()
    };
    panel
        .child(
            h_flex()
                .items_center()
                .justify_between()
                .gap_2()
                .pb_2()
                .border_b_1()
                .border_color(p.border_subtle)
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .flex_1()
                        .min_w_0()
                        .child(if is_compact {
                            Button::new("exp-back")
                                .small()
                                .ghost()
                                .icon(Icon::new(IconName::ChevronLeft))
                                .label(s.back_to_list)
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.explorer_selected_label = None;
                                    cx.notify();
                                }))
                                .into_any_element()
                        } else {
                            div().into_any_element()
                        })
                        .child(
                            v_flex()
                                .flex_1()
                                .min_w_0()
                                .child(div().text_xs().text_color(p.muted).child(s.substats_title))
                                .child(
                                    div()
                                        .text_sm()
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .text_color(p.foreground)
                                        .child(emoji_text(&selected_lbl)),
                                ),
                        ),
                )
                .child(if !is_compact {
                    Button::new("close-substats")
                        .small()
                        .ghost()
                        .icon(Icon::new(IconName::X))
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.explorer_selected_label = None;
                            cx.notify();
                        }))
                        .into_any_element()
                } else {
                    div().into_any_element()
                }),
        )
        .child(
            v_flex()
                .flex_1()
                .overflow_y_scrollbar()
                .gap_2p5()
                .child(if substats.is_empty() {
                    empty_state(p, IconName::Compass, s.no_data, None).into_any_element()
                } else {
                    v_flex()
                        .gap_2p5()
                        .children(substats.into_iter().map(|sr| {
                            let val = metric_value(&sr, metric);
                            let ratio = val as f32 / max_sub as f32;
                            v_flex()
                                .gap_1()
                                .child(
                                    h_flex()
                                        .items_center()
                                        .justify_between()
                                        .gap_2()
                                        .text_xs()
                                        .child(
                                            div()
                                                .flex_1()
                                                .min_w_0()
                                                .text_color(p.foreground)
                                                .child(emoji_text(&sr.label)),
                                        )
                                        .child(
                                            div()
                                                .flex_shrink_0()
                                                .text_color(p.muted)
                                                .child(format_bytes(val)),
                                        ),
                                )
                                .child(progress_bar(p, ratio, bar_color, 4.0))
                        }))
                        .into_any_element()
                }),
        )
        .into_any_element()
}
