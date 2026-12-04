pub mod composition;
pub mod monotone_area;
pub mod ranking_table;
pub mod sankey;
pub mod trend;

use crate::format::format_bytes;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::{ActiveTheme, Theme, h_flex, v_flex};
use gpui_kit::*;

/// 7 harmonious, non-alarm categorical colors derived around the active theme mode.
/// Download (`chart_1`) and Upload (`chart_2`) remain dedicated directional colors.
pub fn categorical_palette(theme: &Theme) -> [Hsla; 7] {
    if theme.is_dark() {
        [
            theme.colors.chart_1,
            theme.colors.chart_2,
            theme.colors.chart_4,
            hsla(186.0 / 360.0, 0.68, 0.54, 1.0), // cyan-teal
            hsla(34.0 / 360.0, 0.85, 0.60, 1.0),  // warm amber
            hsla(14.0 / 360.0, 0.80, 0.62, 1.0),  // coral
            hsla(328.0 / 360.0, 0.68, 0.64, 1.0), // rose
        ]
    } else {
        [
            theme.colors.chart_1,
            theme.colors.chart_2,
            theme.colors.chart_4,
            hsla(188.0 / 360.0, 0.72, 0.40, 1.0), // deep teal
            hsla(32.0 / 360.0, 0.86, 0.48, 1.0),  // amber
            hsla(14.0 / 360.0, 0.78, 0.52, 1.0),  // coral
            hsla(328.0 / 360.0, 0.66, 0.52, 1.0), // rose
        ]
    }
}

pub fn others_color(theme: &Theme) -> Hsla {
    theme.colors.muted_foreground.opacity(0.50)
}

/// Formats a ratio in `[0.0, 1.0]` into a human-readable percentage (`12.4%`, `<0.1%`, `100%`).
pub fn format_share(ratio: f64) -> String {
    let pct = (ratio * 100.0).clamp(0.0, 100.0);
    if pct <= 0.0 {
        "0%".to_string()
    } else if pct < 0.1 {
        "<0.1%".to_string()
    } else if pct >= 99.95 {
        "100%".to_string()
    } else {
        format!("{pct:.1}%")
    }
}

pub fn format_mb_tick(mb: f64) -> String {
    let bytes = (mb.max(0.0) * 1024.0 * 1024.0).round() as i64;
    format_bytes(bytes)
}

pub fn area_vertical_gradient(color: Hsla, top_alpha: f32, bottom_alpha: f32) -> Background {
    linear_gradient(
        180.0,
        linear_color_stop(color.opacity(top_alpha), 0.0),
        linear_color_stop(color.opacity(bottom_alpha), 1.0),
    )
}

pub fn tooltip_row(
    theme: &Theme,
    dot: Option<Hsla>,
    label: impl Into<SharedString>,
    value: impl Into<SharedString>,
    value_color: Hsla,
) -> Div {
    let mut left = h_flex().items_center().gap_1p5();
    if let Some(col) = dot {
        left = left.child(div().size(px(6.5)).rounded_full().bg(col));
    }
    left = left.child(
        div()
            .text_color(theme.colors.muted_foreground)
            .child(label.into()),
    );

    h_flex()
        .items_center()
        .justify_between()
        .gap_3()
        .child(left)
        .child(
            div()
                .font_weight(FontWeight::MEDIUM)
                .text_color(value_color)
                .child(value.into()),
        )
}

pub fn tooltip_card(
    title: impl Into<SharedString>,
    rows: Vec<Div>,
    footer: Option<Div>,
    cx: &App,
) -> Div {
    let t = cx.theme();
    let mut box_el = v_flex()
        .gap_1()
        .min_w(px(152.0))
        .text_xs()
        .child(
            div()
                .font_weight(FontWeight::SEMIBOLD)
                .text_color(t.colors.popover_foreground)
                .child(title.into()),
        )
        .children(rows);
    if let Some(f) = footer {
        box_el = box_el.child(Separator::horizontal()).child(f);
    }
    box_el
}
