use crate::storage::AggregatedRow;
use crate::ui::charts::format_share;
use crate::ui::charts::ranking_table::row_metric_value;
use crate::ui::state::TrendMetric;
use gpui_kit::component::{Theme, h_flex};
use gpui_kit::*;
use rust_i18n::t;

#[derive(Clone)]
pub struct CompositionItem {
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

/// Slim single-row embedded composition strip placed at the top of the main ranking table card.
/// Shows the segmented Top-5 color bar on the left and Top-3 share & active item count on the right.
pub fn render_embedded_composition_bar(
    theme: &Theme,
    items: Vec<CompositionItem>,
    top3_ratio: f64,
    active_count: usize,
    selected_key: Option<&str>,
) -> AnyElement {
    let bar = h_flex()
        .flex_1()
        .min_w_0()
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

    h_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .px_3()
        .py_1p5()
        .gap_3()
        .items_center()
        .border_b_1()
        .border_color(theme.colors.border.opacity(0.65))
        .bg(theme.colors.list_head)
        .child(bar)
        .child(summary_chips)
        .into_any_element()
}
