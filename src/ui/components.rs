use crate::config::UiConfig;
use crate::icons::{self, TWEMOJI_FONT_FAMILY};
use crate::theme::resolve_semantic_colors;
use gpui_kit::assets::IconName;
use gpui_kit::component::tab::Tab;
use gpui_kit::component::{Icon, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

pub const COMPACT_BREAKPOINT_PX: f32 = 820.0;

/// Unified radius scale derived strictly from `Theme::radius` and `Theme::radius_lg`.
/// Keeps every card, button, badge, and the floating iOS capsule geometrically coherent.
#[derive(Clone, Copy)]
pub struct Radii {
    pub sm: Pixels,
    pub md: Pixels,
    pub lg: Pixels,
    pub capsule: Pixels,
    pub capsule_inner: Pixels,
    pub dot: Pixels,
}

impl Radii {
    pub fn from_theme(theme: &Theme) -> Self {
        let base = theme.radius.as_f32().max(0.0);
        let lg = theme.radius_lg.as_f32().max(base);
        let sm = if base == 0.0 {
            0.0
        } else {
            (base * 0.6).round().max(2.0)
        };
        // Scale capsule radius smoothly with the global radius token
        let capsule = if base == 0.0 {
            6.0
        } else {
            (base * 2.5).clamp(12.0, 32.0)
        };
        let capsule_pad = 5.0;
        Self {
            sm: px(sm),
            md: px(base),
            lg: px(lg),
            capsule: px(capsule),
            capsule_inner: px((capsule - capsule_pad).max(sm)),
            dot: px((base * 10.0).max(99.0)),
        }
    }
}

#[derive(Clone, Copy)]
pub struct Palette {
    pub is_dark: bool,
    pub shadow: bool,
    pub radius: Radii,
    pub canvas: Hsla,
    pub titlebar: Hsla,
    pub sidebar: Hsla,
    pub card: Hsla,
    pub card_elevated: Hsla,
    pub capsule_bg: Hsla,
    pub capsule_border: Hsla,
    pub capsule_active_bg: Hsla,
    pub capsule_active_border: Hsla,
    pub capsule_hover_bg: Hsla,
    pub border_subtle: Hsla,
    pub foreground: Hsla,
    pub muted: Hsla,
    pub track: Hsla,
    pub hover: Hsla,
    pub brand: Hsla,
    pub brand_soft: Hsla,
    // Unified semantic status tokens
    pub info: Hsla,
    pub success: Hsla,
    pub warning: Hsla,
    pub danger: Hsla,
    pub violet: Hsla,
}

impl Palette {
    pub fn from_theme(theme: &Theme, ui: &UiConfig) -> Self {
        let is_dark = theme.is_dark();
        let radius = Radii::from_theme(theme);
        let sem = resolve_semantic_colors(ui, is_dark);
        Self {
            is_dark,
            shadow: theme.shadow,
            radius,
            canvas: sem.background,
            titlebar: sem.sidebar,
            sidebar: sem.sidebar,
            card: sem.card,
            card_elevated: sem.card_elevated,
            capsule_bg: sem.card.opacity(if is_dark { 0.97 } else { 0.98 }),
            capsule_border: sem.border.opacity(if is_dark { 0.95 } else { 0.98 }),
            capsule_active_bg: sem.primary.opacity(if is_dark { 0.22 } else { 0.13 }),
            capsule_active_border: sem.primary.opacity(if is_dark { 0.42 } else { 0.28 }),
            capsule_hover_bg: sem.secondary.opacity(if is_dark { 0.72 } else { 0.85 }),
            border_subtle: sem.border.opacity(if is_dark { 0.68 } else { 0.82 }),
            foreground: sem.foreground,
            muted: sem.muted_foreground,
            track: sem.track,
            hover: sem.secondary.opacity(if is_dark { 0.60 } else { 0.72 }),
            brand: sem.primary,
            brand_soft: sem.primary.opacity(if is_dark { 0.18 } else { 0.12 }),
            info: sem.info,
            success: sem.success,
            warning: sem.warning,
            danger: sem.danger,
            violet: sem.violet,
        }
    }
}

pub fn lucide(name: IconName, size_px: f32, color: Hsla) -> Icon {
    Icon::new(name).size(px(size_px)).text_color(color)
}

/// Renders a GPUI Kit `Tab` with icon + label inside the inner padded content box
/// (avoiding `Tab::prefix` which sits outside the padded pill and misaligns segmented indicators).
pub fn icon_tab(icon: IconName, label: &'static str) -> Tab {
    Tab::new().aria_label(label).child(
        h_flex()
            .items_center()
            .gap_1()
            .child(Icon::new(icon).size(px(13.0)))
            .child(label),
    )
}

pub fn card_surface(p: &Palette) -> Div {
    let elevation = if p.is_dark {
        vec![
            BoxShadow {
                color: hsla(0.0, 0.0, 0.0, 0.36),
                offset: point(px(0.0), px(4.0)),
                blur_radius: px(10.0),
                spread_radius: px(-2.0),
                inset: false,
            },
            BoxShadow {
                color: hsla(0.0, 0.0, 0.0, 0.24),
                offset: point(px(0.0), px(1.0)),
                blur_radius: px(3.0),
                spread_radius: px(0.0),
                inset: false,
            },
        ]
    } else {
        vec![
            BoxShadow {
                color: hsla(220.0 / 360.0, 0.25, 0.12, 0.08),
                offset: point(px(0.0), px(4.0)),
                blur_radius: px(10.0),
                spread_radius: px(-2.0),
                inset: false,
            },
            BoxShadow {
                color: hsla(220.0 / 360.0, 0.25, 0.12, 0.05),
                offset: point(px(0.0), px(1.0)),
                blur_radius: px(2.5),
                spread_radius: px(0.0),
                inset: false,
            },
        ]
    };

    v_flex()
        .rounded(p.radius.lg)
        .border_1()
        .border_color(p.border_subtle)
        .bg(p.card)
        .when(p.shadow, move |el| el.shadow(elevation))
}

pub fn section_header(
    p: &Palette,
    icon: IconName,
    accent: Hsla,
    title: impl Into<SharedString>,
    trailing: Option<AnyElement>,
) -> Div {
    let mut row = h_flex().items_center().justify_between().gap_2().child(
        h_flex()
            .items_center()
            .gap_2()
            .min_w_0()
            .child(
                div()
                    .size(px(26.0))
                    .rounded(p.radius.sm)
                    .bg(accent.opacity(if p.is_dark { 0.18 } else { 0.11 }))
                    .flex()
                    .items_center()
                    .justify_center()
                    .flex_shrink_0()
                    .child(lucide(icon, 14.0, accent)),
            )
            .child(
                div()
                    .text_sm()
                    .font_weight(FontWeight::SEMIBOLD)
                    .text_color(p.foreground)
                    .truncate()
                    .child(title.into()),
            ),
    );
    if let Some(el) = trailing {
        row = row.child(el);
    }
    row
}

pub fn status_pill(p: &Palette, text: impl Into<SharedString>, color: Hsla) -> Div {
    h_flex()
        .items_center()
        .gap_1p5()
        .px_2p5()
        .py_0p5()
        .rounded(p.radius.capsule)
        .bg(color.opacity(if p.is_dark { 0.18 } else { 0.12 }))
        .border_1()
        .border_color(color.opacity(if p.is_dark { 0.35 } else { 0.24 }))
        .child(div().size(px(6.0)).rounded(p.radius.dot).bg(color))
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(color)
                .child(text.into()),
        )
}

/// Semantic progress bar using unified semantic tokens (`info`, `success`, `warning`, `danger`).
pub fn progress_bar(p: &Palette, ratio: f32, fill: Hsla, height_px: f32) -> Div {
    div()
        .h(px(height_px))
        .w_full()
        .rounded(p.radius.dot)
        .bg(p.track)
        .overflow_hidden()
        .child(
            div()
                .h_full()
                .w(relative(ratio.clamp(0.015, 1.0)))
                .rounded(p.radius.dot)
                .bg(fill),
        )
}

pub fn empty_state(
    p: &Palette,
    icon: IconName,
    title: impl Into<SharedString>,
    hint: Option<&str>,
) -> Div {
    let mut box_el = v_flex()
        .w_full()
        .py_6()
        .px_4()
        .items_center()
        .justify_center()
        .gap_1p5()
        .child(
            div()
                .size(px(36.0))
                .rounded(p.radius.capsule)
                .bg(p.track)
                .flex()
                .items_center()
                .justify_center()
                .child(lucide(icon, 16.0, p.muted)),
        )
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(p.foreground)
                .child(title.into()),
        );
    if let Some(h) = hint {
        box_el = box_el.child(
            div()
                .text_xs()
                .text_color(p.muted)
                .text_center()
                .max_w(px(340.0))
                .child(h.to_string()),
        );
    }
    box_el
}

/// Renders text verbatim without ever injecting or prepending synthetic flags.
/// When the string already contains Unicode flag or color emoji codepoints (e.g. "🇭🇰 香港 01"),
/// only those emoji spans are styled with `"Twemoji Mozilla"` so Windows DirectWrite renders
/// full-color Twemoji glyphs inline while keeping Latin/CJK/digits on the crisp native UI font.
pub fn emoji_text(text: &str) -> AnyElement {
    if !icons::has_emoji(text) {
        return div()
            .min_w_0()
            .truncate()
            .child(text.to_string())
            .into_any_element();
    }
    let runs = icons::split_emoji_runs(text);
    h_flex()
        .items_center()
        .min_w_0()
        .overflow_hidden()
        .children(runs.into_iter().map(|(slice, is_emoji)| {
            if is_emoji {
                div()
                    .flex_shrink_0()
                    .font_family(TWEMOJI_FONT_FAMILY)
                    .child(slice.to_string())
            } else {
                div().min_w_0().truncate().child(slice.to_string())
            }
        }))
        .into_any_element()
}
