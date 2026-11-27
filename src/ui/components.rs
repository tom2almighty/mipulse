use crate::config::UiDensity;
use crate::icons::{self, TWEMOJI_FONT_FAMILY};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::empty::{
    Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyMediaVariant, EmptyTitle,
};
use gpui_kit::component::group_box::{GroupBox, GroupBoxVariants};
use gpui_kit::component::tab::Tab;
use gpui_kit::component::tag::{Tag, TagVariant};
use gpui_kit::component::{Icon, Sizable, Size, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

pub const COMPACT_BREAKPOINT_PX: f32 = 760.0;

/// Unified spacing, typography, and control-size scale driven by `UiDensity`.
/// All colors come directly from `cx.theme()` — zero custom color palettes.
#[derive(Clone, Copy)]
pub struct UiMetrics {
    pub control_size: Size,
    pub titlebar_height: Pixels,
    pub logo_px: Pixels,
    pub page_pad: Pixels,
    pub card_pad: Pixels,
    pub section_gap: Pixels,
    pub title_px: Pixels,
    pub icon_md: f32,
    pub swatch_px: Pixels,
}

impl UiMetrics {
    pub fn from_density(density: UiDensity) -> Self {
        match density {
            UiDensity::XSmall => Self {
                control_size: Size::XSmall,
                titlebar_height: px(36.0),
                logo_px: px(16.0),
                page_pad: px(12.0),
                card_pad: px(10.0),
                section_gap: px(10.0),
                title_px: px(16.0),
                icon_md: 14.0,
                swatch_px: px(10.0),
            },
            UiDensity::Small => Self {
                control_size: Size::Small,
                titlebar_height: px(42.0),
                logo_px: px(18.0),
                page_pad: px(16.0),
                card_pad: px(14.0),
                section_gap: px(12.0),
                title_px: px(18.0),
                icon_md: 15.0,
                swatch_px: px(11.0),
            },
            UiDensity::Medium => Self {
                control_size: Size::Medium,
                titlebar_height: px(48.0),
                logo_px: px(20.0),
                page_pad: px(20.0),
                card_pad: px(16.0),
                section_gap: px(14.0),
                title_px: px(19.0),
                icon_md: 16.0,
                swatch_px: px(12.0),
            },
            UiDensity::Large => Self {
                control_size: Size::Large,
                titlebar_height: px(54.0),
                logo_px: px(22.0),
                page_pad: px(24.0),
                card_pad: px(18.0),
                section_gap: px(16.0),
                title_px: px(21.0),
                icon_md: 17.0,
                swatch_px: px(14.0),
            },
        }
    }
}

pub fn lucide(name: IconName, size_px: f32, color: Hsla) -> Icon {
    Icon::new(name).size(px(size_px)).text_color(color)
}

/// Interactive cluster wrapper inside `TitleBar`.
///
/// Stopping left mouse-down propagation on interactive clusters prevents Windows
/// `DefWindowProcW(WM_NCLBUTTONDOWN, HTCAPTION)` from starting a caption-drag loop
/// and swallowing `WM_NCLBUTTONUP`, while empty bar space stays natively draggable.
pub fn titlebar_cluster() -> Div {
    h_flex()
        .items_center()
        .gap_1()
        .on_mouse_down(MouseButton::Left, |_, _, cx| {
            cx.stop_propagation();
        })
}

/// Renders a GPUI Kit `Tab` with icon + label inside the inner padded content box.
pub fn icon_tab(icon: IconName, label: &'static str) -> Tab {
    Tab::new().aria_label(label).child(
        h_flex()
            .items_center()
            .gap_1p5()
            .child(Icon::new(icon).size(px(13.0)))
            .child(label),
    )
}

/// Native GPUI Kit `GroupBox` surface with clean title & subtle hairline border.
pub fn setting_group(
    id: impl Into<ElementId>,
    theme: &Theme,
    m: &UiMetrics,
    title: impl Into<SharedString>,
) -> GroupBox {
    let content_style = StyleRefinement {
        border_widths: EdgesRefinement {
            top: Some(px(1.0).into()),
            right: Some(px(1.0).into()),
            bottom: Some(px(1.0).into()),
            left: Some(px(1.0).into()),
        },
        border_color: Some(theme.colors.border),
        padding: EdgesRefinement {
            top: Some(m.card_pad.into()),
            right: Some(m.card_pad.into()),
            bottom: Some(m.card_pad.into()),
            left: Some(m.card_pad.into()),
        },
        gap: SizeRefinement {
            width: Some(px(10.0).into()),
            height: Some(px(10.0).into()),
        },
        ..Default::default()
    };

    GroupBox::new()
        .id(id)
        .fill()
        .title(
            div()
                .text_xs()
                .font_weight(FontWeight::SEMIBOLD)
                .text_color(theme.colors.muted_foreground)
                .child(title.into()),
        )
        .content_style(content_style)
}

/// Clean desktop preference row: label (+ optional description) on the left,
/// right-aligned control that wraps gracefully on narrow windows with zero overflow.
pub fn setting_row(
    theme: &Theme,
    label: impl Into<SharedString>,
    description: Option<SharedString>,
    control: impl IntoElement,
) -> Div {
    let mut left = v_flex().gap_0p5().min_w_0().child(
        div()
            .text_sm()
            .font_weight(FontWeight::MEDIUM)
            .text_color(theme.colors.foreground)
            .child(label.into()),
    );
    if let Some(desc) = description {
        left = left.child(
            div()
                .text_xs()
                .text_color(theme.colors.muted_foreground)
                .child(desc),
        );
    }

    h_flex()
        .w_full()
        .min_w_0()
        .flex_wrap()
        .items_center()
        .justify_between()
        .gap_x_4()
        .gap_y_2()
        .child(left)
        .child(
            h_flex()
                .min_w_0()
                .flex_wrap()
                .items_center()
                .gap_1p5()
                .child(control),
        )
}

/// Tactile selectable option button that scales with `UiDensity` and wraps cleanly in
/// `flex_wrap()` rows — eliminating horizontal overflow at any window width.
pub fn option_button(
    id: impl Into<ElementId>,
    label: &'static str,
    active: bool,
    sz: Size,
    icon: Option<IconName>,
) -> Button {
    let mut btn = Button::new(id).with_size(sz).label(label);
    if let Some(ic) = icon {
        btn = btn.icon(Icon::new(ic));
    }
    if active { btn.primary() } else { btn.outline() }
}

/// Clean card surface consuming `Theme` tokens directly (`group_box`, `border`, `radius`).
pub fn card_surface(theme: &Theme) -> Div {
    v_flex()
        .min_w_0()
        .rounded(theme.radius)
        .border_1()
        .border_color(theme.colors.border)
        .bg(theme.colors.group_box)
}

/// Subtle inner sub-surface (inset stat chip, active profile row, slider container).
pub fn subtle_surface(theme: &Theme) -> Div {
    v_flex()
        .min_w_0()
        .rounded(theme.radius)
        .border_1()
        .border_color(theme.colors.border.opacity(0.75))
        .bg(theme
            .colors
            .muted
            .opacity(if theme.is_dark() { 0.62 } else { 0.50 }))
}

/// Unified page title element used across all top-level views.
pub fn page_title(theme: &Theme, m: &UiMetrics, title: impl Into<SharedString>) -> Div {
    div()
        .text_size(m.title_px)
        .font_weight(FontWeight::BOLD)
        .text_color(theme.colors.foreground)
        .child(title.into())
}

/// Clean section header with icon, semibold title, and optional trailing slot.
pub fn section_header(
    theme: &Theme,
    m: &UiMetrics,
    icon: IconName,
    accent: Hsla,
    title: impl Into<SharedString>,
    trailing: Option<AnyElement>,
) -> Div {
    let mut row = h_flex()
        .w_full()
        .min_w_0()
        .items_center()
        .justify_between()
        .gap_2()
        .child(
            h_flex()
                .items_center()
                .gap_2()
                .min_w_0()
                .child(lucide(icon, m.icon_md, accent))
                .child(
                    div()
                        .text_sm()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(theme.colors.foreground)
                        .truncate()
                        .child(title.into()),
                ),
        );
    if let Some(el) = trailing {
        row = row.child(el);
    }
    row
}

/// Native GPUI Kit `Tag` wrapper for consistent semantic status badges.
pub fn status_tag(label: impl Into<SharedString>, variant: TagVariant) -> Tag {
    Tag::new()
        .with_variant(variant)
        .outline()
        .small()
        .rounded_full()
        .child(label.into())
}

/// Native GPUI Kit `Empty` state component.
pub fn empty_view(icon: IconName, title: impl Into<SharedString>, hint: Option<&str>) -> Empty {
    let mut header = EmptyHeader::new()
        .media(
            EmptyMedia::new()
                .with_variant(EmptyMediaVariant::Icon)
                .child(Icon::new(icon)),
        )
        .title(EmptyTitle::new().child(title.into()));
    if let Some(h) = hint {
        header = header.description(EmptyDescription::new().child(h.to_string()));
    }
    Empty::new().header(header)
}

/// Semantic progress bar using `theme.colors.muted` track and semantic fill color.
pub fn progress_bar(theme: &Theme, ratio: f32, fill: Hsla, height_px: f32) -> Div {
    div()
        .h(px(height_px))
        .w_full()
        .rounded_full()
        .bg(theme.colors.muted)
        .overflow_hidden()
        .child(
            div()
                .h_full()
                .w(relative(ratio.clamp(0.015, 1.0)))
                .rounded_full()
                .bg(fill),
        )
}

/// Dual-color stacked bar illustrating total relative magnitude plus download (`chart_1`) vs
/// upload (`chart_2`) split in a single clean track.
pub fn stacked_traffic_bar(
    theme: &Theme,
    total_ratio: f32,
    download_bytes: i64,
    upload_bytes: i64,
    height_px: f32,
) -> Div {
    let total = (download_bytes + upload_bytes).max(1);
    let down_share = (download_bytes as f32 / total as f32).clamp(0.0, 1.0);
    let clamped_total = total_ratio.clamp(0.015, 1.0);

    div()
        .h(px(height_px))
        .w_full()
        .rounded_full()
        .bg(theme.colors.muted)
        .overflow_hidden()
        .child(
            h_flex()
                .h_full()
                .w(relative(clamped_total))
                .rounded_full()
                .overflow_hidden()
                .when(download_bytes > 0, |el| {
                    el.child(
                        div()
                            .h_full()
                            .w(relative(down_share))
                            .bg(theme.colors.chart_1),
                    )
                })
                .when(upload_bytes > 0, |el| {
                    el.child(div().h_full().flex_1().bg(theme.colors.chart_2))
                }),
        )
}

/// Renders text verbatim without ever injecting or prepending synthetic flags.
/// Emoji spans are rendered with bundled `"Twemoji Mozilla"` COLR glyphs while keeping
/// Latin/CJK/digits on the native UI font.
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
