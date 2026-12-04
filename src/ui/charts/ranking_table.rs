use crate::format::format_bytes;
use crate::storage::{AggregatedRow, SortBy};
use crate::ui::charts::format_share;
use crate::ui::components::{UiMetrics, card_surface, emoji_text, empty_view, lucide};
use crate::ui::state::TrendMetric;
use gpui_kit::assets::IconName;
use gpui_kit::component::scroll::Scrollbar;
use gpui_kit::component::{
    ActiveTheme, Theme, VirtualListScrollHandle, h_flex, v_flex, v_virtual_list,
};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;
use std::rc::Rc;

pub type RowClickCallback = Rc<dyn Fn(&mut Window, &mut App)>;
pub type SelectItemCallback = Rc<dyn Fn(String, &mut Window, &mut App)>;

pub fn row_metric_value(row: &AggregatedRow, metric: TrendMetric) -> i64 {
    match metric {
        TrendMetric::Both => row.total,
        TrendMetric::Download => row.download,
        TrendMetric::Upload => row.upload,
    }
}

#[derive(Clone, Copy)]
pub struct RowColumns {
    pub show_down_up: bool,
    pub show_hits: bool,
    pub show_share: bool,
    pub show_chevron: bool,
}

#[allow(clippy::too_many_arguments)]
pub fn render_inline_bar_row(
    id: ElementId,
    rank: usize,
    row: &AggregatedRow,
    metric: TrendMetric,
    max_val: i64,
    sum_val: i64,
    sqrt_scale: bool,
    selected: bool,
    cols: RowColumns,
    row_height_px: f32,
    theme: &Theme,
    trailing_icon: Option<IconName>,
    on_click: Option<RowClickCallback>,
) -> Stateful<Div> {
    let val = row_metric_value(row, metric);
    let raw_ratio = (val.max(0) as f32 / max_val.max(1) as f32).clamp(0.0, 1.0);
    let scaled_ratio = if sqrt_scale {
        raw_ratio.sqrt()
    } else {
        raw_ratio
    }
    .clamp(0.015, 1.0);
    let share = val.max(0) as f64 / sum_val.max(1) as f64;

    let down_share = if row.total > 0 {
        (row.download.max(0) as f32 / row.total.max(1) as f32).clamp(0.0, 1.0)
    } else {
        1.0
    };

    let fill_alpha = if selected { 0.22 } else { 0.13 };
    let bar_layer = h_flex()
        .absolute()
        .top_0()
        .left_0()
        .bottom_0()
        .w(relative(scaled_ratio))
        .rounded(theme.radius)
        .overflow_hidden()
        .map(|el| match metric {
            TrendMetric::Both => el
                .when(row.download > 0, |b| {
                    b.child(
                        div()
                            .h_full()
                            .w(relative(down_share))
                            .bg(theme.colors.chart_1.opacity(fill_alpha)),
                    )
                })
                .when(row.upload > 0, |b| {
                    b.child(
                        div()
                            .h_full()
                            .flex_1()
                            .bg(theme.colors.chart_2.opacity(fill_alpha)),
                    )
                }),
            TrendMetric::Download => el.child(
                div()
                    .h_full()
                    .flex_1()
                    .bg(theme.colors.chart_1.opacity(fill_alpha)),
            ),
            TrendMetric::Upload => el.child(
                div()
                    .h_full()
                    .flex_1()
                    .bg(theme.colors.chart_2.opacity(fill_alpha)),
            ),
        });

    let rank_color = if selected {
        theme.colors.primary
    } else if rank < 3 {
        theme.colors.chart_3
    } else {
        theme.colors.muted_foreground
    };

    let mut content = h_flex()
        .relative()
        .size_full()
        .items_center()
        .justify_between()
        .gap_2()
        .px_2p5()
        .text_xs()
        .child(
            h_flex()
                .items_center()
                .gap_2()
                .flex_1()
                .min_w_0()
                .child(
                    div()
                        .w(px(22.0))
                        .flex_shrink_0()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(rank_color)
                        .child(format!("{}", rank + 1)),
                )
                .child(
                    div()
                        .flex_1()
                        .min_w_0()
                        .font_weight(FontWeight::MEDIUM)
                        .text_color(if selected {
                            theme.colors.primary
                        } else {
                            theme.colors.foreground
                        })
                        .child(emoji_text(&row.label)),
                ),
        );

    let mut metrics_right = h_flex().items_center().gap_2().flex_shrink_0();
    if cols.show_down_up {
        metrics_right = metrics_right
            .child(
                div()
                    .w(px(68.0))
                    .text_right()
                    .text_color(theme.colors.chart_1)
                    .child(format_bytes(row.download)),
            )
            .child(
                div()
                    .w(px(68.0))
                    .text_right()
                    .text_color(theme.colors.chart_2)
                    .child(format_bytes(row.upload)),
            );
    }
    let primary_val_col = match metric {
        TrendMetric::Download => theme.colors.chart_1,
        TrendMetric::Upload => theme.colors.chart_2,
        TrendMetric::Both => theme.colors.foreground,
    };
    metrics_right = metrics_right.child(
        div()
            .w(px(72.0))
            .text_right()
            .font_weight(FontWeight::SEMIBOLD)
            .text_color(primary_val_col)
            .child(format_bytes(val)),
    );
    if cols.show_hits {
        metrics_right = metrics_right.child(
            div()
                .w(px(48.0))
                .text_right()
                .text_color(theme.colors.muted_foreground)
                .child(row.count.to_string()),
        );
    }
    if cols.show_share {
        metrics_right = metrics_right.child(
            div()
                .w(px(46.0))
                .text_right()
                .text_color(theme.colors.muted_foreground)
                .child(format_share(share)),
        );
    }
    if cols.show_chevron {
        let icon = trailing_icon.unwrap_or(IconName::ChevronRight);
        metrics_right = metrics_right.child(lucide(
            icon,
            12.0,
            if selected {
                theme.colors.primary
            } else {
                theme.colors.muted_foreground
            },
        ));
    }

    content = content.child(metrics_right);

    let list_active = theme.colors.list_active;
    let list_hover = theme.colors.list_hover;
    let mut container = div()
        .id(id)
        .relative()
        .w_full()
        .h(px(row_height_px))
        .rounded(theme.radius)
        .overflow_hidden()
        .bg(if selected {
            list_active
        } else {
            hsla(0.0, 0.0, 0.0, 0.0)
        })
        .child(bar_layer)
        .child(content);

    if let Some(cb) = on_click {
        container = container
            .cursor_pointer()
            .hover(move |st| st.bg(if selected { list_active } else { list_hover }))
            .on_click(move |_, window, cx| cb(window, cx));
    }
    container
}

#[allow(clippy::too_many_arguments)]
pub fn render_ranking_virtual_table<V: 'static + gpui_kit::Render>(
    entity: Entity<V>,
    scroll_handle: &VirtualListScrollHandle,
    effective_selected: Option<&str>,
    theme: &Theme,
    m: &UiMetrics,
    rows: Vec<AggregatedRow>,
    metric: TrendMetric,
    sort_by: SortBy,
    sum_val: i64,
    sqrt_scale: bool,
    is_compact: bool,
    fit_viewport: bool,
    top_strip: Option<AnyElement>,
    on_sort: impl Fn(SortBy, &mut Window, &mut App) + Clone + 'static,
    on_select: impl Fn(String, &mut Window, &mut App) + Clone + 'static,
) -> AnyElement {
    let cols = RowColumns {
        show_down_up: !is_compact,
        show_hits: !is_compact,
        show_share: true,
        show_chevron: true,
    };

    let sort_header = |id: &'static str, label: SharedString, target: SortBy, width_px: f32| {
        let active = sort_by == target;
        let cb = on_sort.clone();
        h_flex()
            .id(id)
            .w(px(width_px))
            .justify_end()
            .items_center()
            .gap_0p5()
            .cursor_pointer()
            .text_color(if active {
                theme.colors.primary
            } else {
                theme.colors.muted_foreground
            })
            .font_weight(if active {
                FontWeight::SEMIBOLD
            } else {
                FontWeight::MEDIUM
            })
            .on_click(move |_, window, cx| cb(target, window, cx))
            .child(label)
            .when(active, |el| {
                el.child(lucide(IconName::ArrowDown, 10.0, theme.colors.primary))
            })
    };

    let mut head_right = h_flex().items_center().gap_2().flex_shrink_0();
    if cols.show_down_up {
        head_right = head_right
            .child(sort_header(
                "exp-hd-down",
                t!("common.download").into_owned().into(),
                SortBy::Download,
                68.0,
            ))
            .child(sort_header(
                "exp-hd-up",
                t!("common.upload").into_owned().into(),
                SortBy::Upload,
                68.0,
            ));
    }
    head_right = head_right.child(sort_header(
        "exp-hd-total",
        t!("common.total").into_owned().into(),
        SortBy::Total,
        72.0,
    ));
    if cols.show_hits {
        head_right = head_right.child(sort_header(
            "exp-hd-hits",
            t!("explorer.col_hits").into_owned().into(),
            SortBy::Hits,
            48.0,
        ));
    }
    head_right = head_right
        .child(
            div()
                .w(px(46.0))
                .text_right()
                .text_color(theme.colors.muted_foreground)
                .child(t!("explorer.col_share").into_owned()),
        )
        .child(div().w(px(12.0)));

    let header_bar = h_flex()
        .flex_shrink_0()
        .w_full()
        .items_center()
        .justify_between()
        .gap_2()
        .px_3()
        .py_2()
        .border_b_1()
        .border_color(theme.colors.border)
        .bg(theme.colors.list_head)
        .text_xs()
        .child(
            h_flex()
                .items_center()
                .gap_2()
                .flex_1()
                .min_w_0()
                .text_color(theme.colors.muted_foreground)
                .font_weight(FontWeight::SEMIBOLD)
                .child(div().w(px(22.0)).child("#"))
                .child(
                    div()
                        .flex_1()
                        .min_w_0()
                        .child(t!("explorer.col_name").into_owned()),
                ),
        )
        .child(head_right);

    let max_val = rows
        .iter()
        .map(|r| row_metric_value(r, metric))
        .max()
        .unwrap_or(1)
        .max(1);

    let body: AnyElement = if rows.is_empty() {
        div()
            .flex_1()
            .min_h(px(180.0))
            .w_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(
                IconName::Compass,
                t!("common.no_data").into_owned(),
                Some(t!("common.empty_hint").as_ref()),
            ))
            .into_any_element()
    } else {
        let count = rows.len();
        let row_height_px = m.rank_row_h;
        let row_h = row_height_px + 4.0;
        let item_sizes = Rc::new(vec![size(px(0.0), px(row_h)); count]);
        let rows_rc = Rc::new(rows);
        let sel_owned = effective_selected.map(str::to_string);
        let on_sel_rc: SelectItemCallback = Rc::new(on_select);
        let scroll = scroll_handle.clone();

        let vlist = v_virtual_list(
            entity,
            "explorer-ranking-vlist",
            item_sizes,
            move |_, range, _, cx| {
                let theme = cx.theme().clone();
                range
                    .filter_map(|idx| rows_rc.get(idx).map(|r| (idx, r)))
                    .map(|(idx, row)| {
                        let selected = sel_owned.as_deref() == Some(row.label.as_str());
                        let lbl = row.label.clone();
                        let cb = on_sel_rc.clone();
                        let click: RowClickCallback =
                            Rc::new(move |window, cx| cb(lbl.clone(), window, cx));
                        div().px_2().py(px(2.0)).child(render_inline_bar_row(
                            ("exp-vrow", idx).into(),
                            idx,
                            row,
                            metric,
                            max_val,
                            sum_val,
                            sqrt_scale,
                            selected,
                            cols,
                            row_height_px,
                            &theme,
                            Some(IconName::ChevronRight),
                            Some(click),
                        ))
                    })
                    .collect::<Vec<_>>()
            },
        )
        .track_scroll(&scroll);

        div()
            .relative()
            .flex_1()
            .min_h_0()
            .w_full()
            .child(vlist)
            .child(Scrollbar::vertical(&scroll))
            .into_any_element()
    };

    card_surface(theme)
        .flex_1()
        .min_w_0()
        .when(fit_viewport, |el| el.h_full().min_h_0())
        .when(!fit_viewport, |el| el.h(px(400.0)))
        .overflow_hidden()
        .when_some(top_strip, |el, strip| el.child(strip))
        .child(header_bar)
        .child(body)
        .into_any_element()
}

#[allow(clippy::too_many_arguments)]
pub fn render_compact_ranking_list(
    id_prefix: &'static str,
    theme: &Theme,
    m: &UiMetrics,
    rows: Vec<AggregatedRow>,
    metric: TrendMetric,
    sum_val: i64,
    trailing_icon: Option<IconName>,
    on_click: impl Fn(String, &mut Window, &mut App) + Clone + 'static,
) -> Div {
    let max_val = rows
        .iter()
        .map(|r| row_metric_value(r, metric))
        .max()
        .unwrap_or(1)
        .max(1);
    let cols = RowColumns {
        show_down_up: false,
        show_hits: false,
        show_share: true,
        show_chevron: true,
    };

    v_flex()
        .gap_1()
        .children(rows.into_iter().enumerate().map(|(idx, row)| {
            let lbl = row.label.clone();
            let cb = on_click.clone();
            let click: RowClickCallback = Rc::new(move |window, cx| cb(lbl.clone(), window, cx));
            render_inline_bar_row(
                (id_prefix, idx).into(),
                idx,
                &row,
                metric,
                max_val,
                sum_val,
                false,
                false,
                cols,
                m.rank_row_h,
                theme,
                trailing_icon,
                Some(click),
            )
        }))
}
