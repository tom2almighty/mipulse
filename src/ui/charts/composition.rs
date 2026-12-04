use crate::storage::AggregatedRow;
use crate::ui::charts::format_share;
use crate::ui::charts::ranking_table::row_metric_value;
use crate::ui::components::emoji_text;
use crate::ui::state::TrendMetric;
use gpui_kit::component::{Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

#[derive(Clone)]
pub struct CompositionItem {
    pub label: SharedString,
    pub raw_key: Option<String>,
    pub share_ratio: f64,
    pub color: Hsla,
}

pub fn build_top_composition(
    rows: &[AggregatedRow],
    metric: TrendMetric,
    total_sum: i64,
    palette: &[Hsla; 7],
    others_col: Hsla,
    others_label: &str,
    top_n: usize,
) -> (Vec<CompositionItem>, f64) {
    let denom = total_sum.max(1) as f64;
    let mut items = Vec::new();
    let mut others_bytes: i64 = 0;
    let mut top3_bytes: i64 = 0;

    for (idx, row) in rows.iter().enumerate() {
        let v = row_metric_value(row, metric);
        if v <= 0 {
            continue;
        }
        if idx < 3 {
            top3_bytes += v;
        }
        if items.len() < top_n {
            items.push(CompositionItem {
                label: row.label.clone().into(),
                raw_key: Some(row.label.clone()),
                share_ratio: v as f64 / denom,
                color: palette[items.len() % palette.len()],
            });
        } else {
            others_bytes += v;
        }
    }

    if others_bytes > 0 {
        items.push(CompositionItem {
            label: others_label.to_string().into(),
            raw_key: None,
            share_ratio: others_bytes as f64 / denom,
            color: others_col,
        });
    }

    (items, (top3_bytes as f64 / denom).clamp(0.0, 1.0))
}

pub fn render_mini_composition_bar(
    theme: &Theme,
    items: &[CompositionItem],
    height_px: f32,
) -> Div {
    let len = items.len();
    h_flex()
        .w_full()
        .h(px(height_px))
        .rounded_full()
        .bg(theme.colors.muted)
        .overflow_hidden()
        .gap(px(1.5))
        .children(items.iter().enumerate().map(|(idx, item)| {
            let ratio = (item.share_ratio as f32).clamp(0.01, 1.0);
            let seg = div().h_full().bg(item.color);
            if idx + 1 == len {
                seg.flex_1()
            } else {
                seg.w(relative(ratio))
            }
        }))
}

/// Slim (~34px) embedded composition strip placed at the top of the main ranking table card.
/// Shows the segmented Top-5 color bar plus single-line Top-3 share & active item count;
/// on wide viewports also displays clickable inline Top-3 pills.
#[allow(clippy::too_many_arguments)]
pub fn render_embedded_composition_bar(
    theme: &Theme,
    items: Vec<CompositionItem>,
    top3_ratio: f64,
    active_count: usize,
    selected_key: Option<&str>,
    is_compact: bool,
    on_select: impl Fn(String, &mut Window, &mut App) + Clone + 'static,
) -> AnyElement {
    let hover_bg = theme.colors.list_hover;
    let active_bg = theme.colors.list_active;

    let bar = h_flex()
        .w_full()
        .h(px(6.0))
        .rounded_full()
        .bg(theme.colors.muted)
        .overflow_hidden()
        .gap(px(1.5))
        .children(items.iter().enumerate().map(|(idx, item)| {
            let ratio = (item.share_ratio as f32).clamp(0.012, 1.0);
            let is_dimmed = selected_key.is_some_and(|sel| item.raw_key.as_deref() != Some(sel));
            let col = if is_dimmed {
                item.color.opacity(0.38)
            } else {
                item.color
            };
            let seg = div().h_full().bg(col);
            if idx + 1 == items.len() {
                seg.flex_1()
            } else {
                seg.w(relative(ratio))
            }
        }));

    let chips = (!is_compact).then(|| {
        h_flex()
            .flex_1()
            .min_w_0()
            .items_center()
            .gap_1()
            .overflow_hidden()
            .children(items.into_iter().take(4).enumerate().map(|(idx, item)| {
                let is_selected =
                    selected_key.is_some_and(|sel| item.raw_key.as_deref() == Some(sel));
                h_flex()
                    .id(("comp-chip", idx))
                    .items_center()
                    .gap_1()
                    .px_1p5()
                    .py(px(1.0))
                    .rounded(theme.radius)
                    .text_xs()
                    .bg(if is_selected {
                        active_bg
                    } else {
                        hsla(0.0, 0.0, 0.0, 0.0)
                    })
                    .when_some(item.raw_key, |el, raw_key| {
                        let cb = on_select.clone();
                        el.cursor_pointer()
                            .hover(move |st| st.bg(if is_selected { active_bg } else { hover_bg }))
                            .on_click(move |_, window, cx| cb(raw_key.clone(), window, cx))
                    })
                    .child(
                        div()
                            .size(px(6.5))
                            .rounded_full()
                            .bg(item.color)
                            .flex_shrink_0(),
                    )
                    .child(
                        div()
                            .max_w(px(108.0))
                            .min_w_0()
                            .font_weight(if is_selected {
                                FontWeight::SEMIBOLD
                            } else {
                                FontWeight::MEDIUM
                            })
                            .text_color(if is_selected {
                                theme.colors.primary
                            } else {
                                theme.colors.foreground
                            })
                            .child(emoji_text(item.label.as_ref())),
                    )
                    .child(
                        div()
                            .font_weight(FontWeight::SEMIBOLD)
                            .text_color(theme.colors.muted_foreground)
                            .child(format_share(item.share_ratio)),
                    )
            }))
    });

    let summary_chips = h_flex()
        .flex_shrink_0()
        .items_center()
        .gap_3()
        .text_xs()
        .child(
            h_flex()
                .items_center()
                .gap_1()
                .child(
                    div()
                        .text_color(theme.colors.muted_foreground)
                        .child(t!("explorer.top3_concentration").into_owned()),
                )
                .child(
                    div()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(theme.colors.foreground)
                        .child(format_share(top3_ratio)),
                ),
        )
        .child(
            h_flex()
                .items_center()
                .gap_1()
                .child(
                    div()
                        .text_color(theme.colors.muted_foreground)
                        .child(t!("explorer.active_items").into_owned()),
                )
                .child(
                    div()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(theme.colors.foreground)
                        .child(active_count.to_string()),
                ),
        );

    v_flex()
        .flex_shrink_0()
        .w_full()
        .px_3()
        .py_1p5()
        .gap_1()
        .border_b_1()
        .border_color(theme.colors.border.opacity(0.65))
        .bg(theme.colors.list_head)
        .child(bar)
        .child(
            h_flex()
                .w_full()
                .min_w_0()
                .items_center()
                .justify_between()
                .gap_2()
                .when_some(chips, |el, c| el.child(c))
                .child(summary_chips),
        )
        .into_any_element()
}
