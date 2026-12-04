use crate::config::UiDensity;
use crate::icons::{self, TWEMOJI_FONT_FAMILY};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonCustomVariant, ButtonVariants};
use gpui_kit::component::empty::{
    Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyMediaVariant, EmptyTitle,
};
use gpui_kit::component::group_box::{GroupBox, GroupBoxVariants};
use gpui_kit::component::tab::{Tab, TabBar};
use gpui_kit::component::tag::{Tag, TagVariant};
use gpui_kit::component::{Icon, Sizable, Size, Theme, h_flex, v_flex};
use gpui_kit::*;

pub const COMPACT_BREAKPOINT_PX: f32 = 760.0;

/// Unified spacing, typography, and control-size scale driven by `UiDensity`.
/// All colors come directly from `cx.theme()` — zero custom color palettes.
#[derive(Clone, Copy)]
pub struct UiMetrics {
    pub density: UiDensity,
    pub control_size: Size,
    pub titlebar_height: Pixels,
    pub logo_px: Pixels,
    pub page_pad: Pixels,
    pub card_pad: Pixels,
    pub section_gap: Pixels,
    pub group_gap: Pixels,
    pub title_px: Pixels,
    pub hero_value_px: Pixels,
    pub hero_pad_y: Pixels,
    pub icon_md: f32,
    pub tab_icon_px: f32,
    pub rank_row_h: f32,
}

impl UiMetrics {
    pub fn from_density(density: UiDensity) -> Self {
        match density {
            UiDensity::Compact => Self {
                density,
                control_size: Size::Small,
                titlebar_height: px(40.0),
                logo_px: px(18.0),
                page_pad: px(14.0),
                card_pad: px(12.0),
                section_gap: px(10.0),
                group_gap: px(8.0),
                title_px: px(17.0),
                hero_value_px: px(16.0),
                hero_pad_y: px(6.0),
                icon_md: 14.0,
                tab_icon_px: 12.0,
                rank_row_h: 30.0,
            },
            UiDensity::Standard => Self {
                density,
                control_size: Size::Medium,
                titlebar_height: px(46.0),
                logo_px: px(20.0),
                page_pad: px(18.0),
                card_pad: px(14.0),
                section_gap: px(12.0),
                group_gap: px(10.0),
                title_px: px(19.0),
                hero_value_px: px(18.0),
                hero_pad_y: px(8.0),
                icon_md: 15.0,
                tab_icon_px: 13.0,
                rank_row_h: 34.0,
            },
            UiDensity::Comfortable => Self {
                density,
                control_size: Size::Medium,
                titlebar_height: px(52.0),
                logo_px: px(22.0),
                page_pad: px(24.0),
                card_pad: px(18.0),
                section_gap: px(16.0),
                group_gap: px(12.0),
                title_px: px(21.0),
                hero_value_px: px(20.0),
                hero_pad_y: px(10.0),
                icon_md: 16.0,
                tab_icon_px: 14.0,
                rank_row_h: 38.0,
            },
        }
    }

    pub fn is_compact_density(&self) -> bool {
        self.density == UiDensity::Compact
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
pub fn icon_tab(icon: IconName, label: impl Into<SharedString>, m: &UiMetrics) -> Tab {
    let label: SharedString = label.into();
    let mut inner = h_flex()
        .items_center()
        .gap_1p5()
        .child(Icon::new(icon).size(px(m.tab_icon_px)))
        .child(label.clone());
    if m.is_compact_density() {
        inner = inner.text_xs();
    }
    Tab::new().aria_label(label).child(inner)
}

/// Renders a concise text-only GPUI Kit `Tab`.
pub fn text_tab(label: impl Into<SharedString>, m: &UiMetrics) -> Tab {
    let label: SharedString = label.into();
    let mut inner = h_flex().items_center().child(label.clone());
    if m.is_compact_density() {
        inner = inner.text_xs();
    }
    Tab::new().aria_label(label).child(inner)
}

/// Renders an icon-only GPUI Kit `Tab` for tight chart/mode toggles.
pub fn icon_only_tab(icon: IconName, aria_label: impl Into<SharedString>, m: &UiMetrics) -> Tab {
    let inner = h_flex()
        .items_center()
        .justify_center()
        .child(Icon::new(icon).size(px(m.tab_icon_px)));
    Tab::new().aria_label(aria_label).child(inner)
}

/// Native GPUI Kit segmented `TabBar` built directly on `.segmented()`.
pub fn segmented_tabs(
    id: impl Into<ElementId>,
    m: &UiMetrics,
    selected_idx: usize,
    tabs: impl IntoIterator<Item = Tab>,
    on_select: impl Fn(usize, &mut Window, &mut App) + 'static,
) -> TabBar {
    segmented_tabs_opt(id, m, Some(selected_idx), tabs, on_select)
}

/// Optional-selection variant of `segmented_tabs` (e.g., when a custom DatePicker overrides
/// preset ranges and none of the preset tabs should appear selected).
pub fn segmented_tabs_opt(
    id: impl Into<ElementId>,
    m: &UiMetrics,
    selected_idx: Option<usize>,
    tabs: impl IntoIterator<Item = Tab>,
    on_select: impl Fn(usize, &mut Window, &mut App) + 'static,
) -> TabBar {
    let mut bar = TabBar::new(id)
        .segmented()
        .with_size(m.control_size)
        .max_w_full()
        .min_w_0()
        .last_empty_space(div())
        .on_click(move |ix: &usize, window, cx| on_select(*ix, window, cx))
        .children(tabs);
    if let Some(ix) = selected_idx {
        bar = bar.selected_index(ix);
    }
    bar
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
        corner_radii: CornersRefinement {
            top_left: Some(theme.radius_lg.into()),
            top_right: Some(theme.radius_lg.into()),
            bottom_left: Some(theme.radius_lg.into()),
            bottom_right: Some(theme.radius_lg.into()),
        },
        padding: EdgesRefinement {
            top: Some(m.card_pad.into()),
            right: Some(m.card_pad.into()),
            bottom: Some(m.card_pad.into()),
            left: Some(m.card_pad.into()),
        },
        gap: SizeRefinement {
            width: Some(m.group_gap.into()),
            height: Some(m.group_gap.into()),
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

/// Soft tinted toggle/filter chip using `ButtonCustomVariant` when active and `.outline()`
/// when inactive, keeping `.primary()` reserved for page-level submit/launch CTAs.
#[allow(clippy::too_many_arguments)]
pub fn filter_chip(
    id: impl Into<ElementId>,
    theme: &Theme,
    cx: &App,
    label: impl Into<SharedString>,
    active: bool,
    accent: Option<Hsla>,
    sz: Size,
    icon: Option<IconName>,
) -> Button {
    let mut btn = Button::new(id).with_size(sz).label(label);
    if sz == Size::Small {
        btn = btn.text_xs();
    }
    if let Some(ic) = icon {
        btn = btn.icon(Icon::new(ic));
    }
    if active {
        let base = accent.unwrap_or(theme.colors.primary);
        let dark = theme.is_dark();
        let variant = ButtonCustomVariant::new(cx)
            .color(base.opacity(if dark { 0.22 } else { 0.14 }))
            .foreground(base)
            .hover_foreground(base)
            .hover(base.opacity(if dark { 0.30 } else { 0.22 }))
            .active(base.opacity(if dark { 0.38 } else { 0.28 }));
        btn.custom(variant)
    } else {
        btn.outline()
    }
}

/// Vertical form field wrapper (muted uppercase/small label + input/select control).
pub fn form_field(theme: &Theme, label: impl Into<SharedString>, control: impl IntoElement) -> Div {
    v_flex()
        .min_w_0()
        .gap_1()
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(label.into()),
        )
        .child(control)
}

/// Clean card surface consuming `Theme` tokens directly (`group_box`, `border`, `radius_lg`).
pub fn card_surface(theme: &Theme) -> Div {
    v_flex()
        .min_w_0()
        .rounded(theme.radius_lg)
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
