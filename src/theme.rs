use crate::config::{ThemePreset, ThemeSetting, UiConfig};
use gpui_kit::component::{Theme, ThemeMode};
use gpui_kit::*;

#[derive(Clone, Copy)]
pub struct PresetSpec {
    pub label_zh: &'static str,
    pub label_en: &'static str,
    pub swatch: Hsla,
    pub light: SemanticColors,
    pub dark: SemanticColors,
}

#[derive(Clone, Copy)]
pub struct SemanticColors {
    pub background: Hsla,
    pub foreground: Hsla,
    pub sidebar: Hsla,
    pub card: Hsla,
    pub card_elevated: Hsla,
    pub primary: Hsla,
    pub primary_foreground: Hsla,
    pub secondary: Hsla,
    pub muted: Hsla,
    pub muted_foreground: Hsla,
    pub border: Hsla,
    pub info: Hsla,
    pub success: Hsla,
    pub warning: Hsla,
    pub danger: Hsla,
    pub violet: Hsla,
}

fn h(deg: f32, s: f32, l: f32) -> Hsla {
    hsla(deg / 360.0, s, l, 1.0)
}

pub fn parse_hex_color(raw: &str) -> Option<Hsla> {
    let hex = raw.trim().trim_start_matches('#');
    if hex.len() != 6 || !hex.bytes().all(|b| b.is_ascii_hexdigit()) {
        return None;
    }
    let r = u8::from_str_radix(&hex[0..2], 16).ok()? as f32 / 255.0;
    let g = u8::from_str_radix(&hex[2..4], 16).ok()? as f32 / 255.0;
    let b = u8::from_str_radix(&hex[4..6], 16).ok()? as f32 / 255.0;
    Some(Rgba { r, g, b, a: 1.0 }.into())
}

pub fn hsla_to_hex(color: Hsla) -> String {
    let rgba = Rgba::from(color);
    let ch = |v: f32| (v.clamp(0.0, 1.0) * 255.0).round() as u8;
    format!("#{:02X}{:02X}{:02X}", ch(rgba.r), ch(rgba.g), ch(rgba.b))
}

fn srgb_to_linear(c: f32) -> f32 {
    let c = c.clamp(0.0, 1.0);
    if c <= 0.04045 {
        c / 12.92
    } else {
        ((c + 0.055) / 1.055).powf(2.4)
    }
}

/// Computes WCAG 2.1 relative luminance in `[0.0, 1.0]`.
pub fn relative_luminance(color: Hsla) -> f32 {
    let rgba = Rgba::from(color);
    0.2126 * srgb_to_linear(rgba.r)
        + 0.7152 * srgb_to_linear(rgba.g)
        + 0.0722 * srgb_to_linear(rgba.b)
}

/// Picks either near-white or deep ink foreground against `bg` by maximizing WCAG contrast ratio.
pub fn contrast_foreground(bg: Hsla) -> Hsla {
    let lum_bg = relative_luminance(bg);
    let light_fg = h(0.0, 0.0, 0.99);
    let dark_fg = h(222.0, 0.25, 0.09);
    let contrast_white = (1.0 + 0.05) / (lum_bg + 0.05);
    let lum_dark = relative_luminance(dark_fg);
    let contrast_dark = (lum_bg + 0.05) / (lum_dark + 0.05);
    if contrast_dark > contrast_white {
        dark_fg
    } else {
        light_fg
    }
}

fn custom_semantic_colors(primary_hex: &str, is_dark: bool) -> SemanticColors {
    let seed = parse_hex_color(primary_hex).unwrap_or_else(|| h(214.0, 0.50, 0.41));
    let hue = seed.h;
    let tint_s = (seed.s * 0.28).clamp(0.04, 0.24);
    if is_dark {
        let primary_l = seed.l.clamp(0.48, 0.68);
        let primary_s = seed.s.clamp(0.35, 0.88);
        let primary = hsla(hue, primary_s, primary_l, 1.0);
        let primary_fg = contrast_foreground(primary);
        SemanticColors {
            background: hsla(hue, tint_s, 0.08, 1.0),
            foreground: hsla(hue, tint_s * 0.8, 0.94, 1.0),
            sidebar: hsla(hue, tint_s, 0.102, 1.0),
            card: hsla(hue, tint_s * 0.9, 0.128, 1.0),
            card_elevated: hsla(hue, tint_s * 0.85, 0.16, 1.0),
            primary,
            primary_foreground: primary_fg,
            secondary: hsla(hue, tint_s * 0.85, 0.185, 1.0),
            muted: hsla(hue, tint_s * 0.8, 0.165, 1.0),
            muted_foreground: hsla(hue, tint_s * 0.6, 0.63, 1.0),
            border: hsla(hue, tint_s * 0.85, 0.22, 1.0),
            info: h(212.0, 0.84, 0.62),
            success: h(154.0, 0.68, 0.48),
            warning: h(36.0, 0.92, 0.58),
            danger: h(352.0, 0.78, 0.60),
            violet: h(262.0, 0.72, 0.66),
        }
    } else {
        let primary_l = seed.l.clamp(0.34, 0.58);
        let primary_s = seed.s.clamp(0.30, 0.88);
        let primary = hsla(hue, primary_s, primary_l, 1.0);
        let primary_fg = contrast_foreground(primary);
        SemanticColors {
            background: hsla(hue, tint_s, 0.985, 1.0),
            foreground: hsla(hue, (tint_s * 1.3).min(0.32), 0.12, 1.0),
            sidebar: hsla(hue, tint_s, 0.958, 1.0),
            card: h(0.0, 0.0, 1.0),
            card_elevated: hsla(hue, tint_s * 0.9, 0.974, 1.0),
            primary,
            primary_foreground: primary_fg,
            secondary: hsla(hue, tint_s * 0.9, 0.925, 1.0),
            muted: hsla(hue, tint_s * 0.8, 0.94, 1.0),
            muted_foreground: hsla(hue, tint_s * 0.6, 0.45, 1.0),
            border: hsla(hue, tint_s * 0.85, 0.865, 1.0),
            info: h(212.0, 0.82, 0.50),
            success: h(154.0, 0.66, 0.40),
            warning: h(36.0, 0.92, 0.48),
            danger: h(352.0, 0.78, 0.52),
            violet: h(262.0, 0.70, 0.54),
        }
    }
}

pub fn preset_spec(preset: ThemePreset) -> PresetSpec {
    match preset {
        ThemePreset::PulseCobalt | ThemePreset::Custom => PresetSpec {
            label_zh: "脉搏钴蓝",
            label_en: "Pulse Cobalt",
            swatch: h(214.0, 0.50, 0.41),
            light: SemanticColors {
                background: h(216.0, 0.25, 0.985),
                foreground: h(222.0, 0.35, 0.12),
                sidebar: h(216.0, 0.24, 0.96),
                card: h(0.0, 0.0, 1.0),
                card_elevated: h(216.0, 0.22, 0.975),
                primary: h(214.0, 0.50, 0.41),
                primary_foreground: h(0.0, 0.0, 1.0),
                secondary: h(216.0, 0.20, 0.93),
                muted: h(216.0, 0.18, 0.94),
                muted_foreground: h(216.0, 0.14, 0.44),
                border: h(216.0, 0.18, 0.87),
                info: h(212.0, 0.82, 0.50),
                success: h(154.0, 0.66, 0.40),
                warning: h(36.0, 0.92, 0.48),
                danger: h(352.0, 0.78, 0.52),
                violet: h(262.0, 0.70, 0.54),
            },
            dark: SemanticColors {
                background: h(222.0, 0.18, 0.085),
                foreground: h(216.0, 0.20, 0.94),
                sidebar: h(222.0, 0.18, 0.105),
                card: h(222.0, 0.16, 0.13),
                card_elevated: h(222.0, 0.15, 0.16),
                primary: h(213.0, 0.80, 0.62),
                primary_foreground: h(222.0, 0.30, 0.08),
                secondary: h(220.0, 0.16, 0.19),
                muted: h(220.0, 0.16, 0.17),
                muted_foreground: h(216.0, 0.14, 0.62),
                border: h(220.0, 0.15, 0.22),
                info: h(212.0, 0.84, 0.62),
                success: h(154.0, 0.68, 0.48),
                warning: h(36.0, 0.92, 0.58),
                danger: h(352.0, 0.78, 0.60),
                violet: h(262.0, 0.72, 0.66),
            },
        },
        ThemePreset::ShadcnZinc => PresetSpec {
            label_zh: "Shadcn 极简锌灰",
            label_en: "Shadcn Zinc",
            swatch: h(240.0, 0.06, 0.22),
            light: SemanticColors {
                background: h(0.0, 0.0, 1.0),
                foreground: h(240.0, 0.10, 0.08),
                sidebar: h(240.0, 0.06, 0.97),
                card: h(0.0, 0.0, 1.0),
                card_elevated: h(240.0, 0.05, 0.975),
                primary: h(240.0, 0.06, 0.14),
                primary_foreground: h(0.0, 0.0, 0.98),
                secondary: h(240.0, 0.05, 0.94),
                muted: h(240.0, 0.05, 0.95),
                muted_foreground: h(240.0, 0.04, 0.46),
                border: h(240.0, 0.06, 0.89),
                info: h(214.0, 0.78, 0.50),
                success: h(152.0, 0.64, 0.40),
                warning: h(38.0, 0.90, 0.48),
                danger: h(0.0, 0.74, 0.52),
                violet: h(262.0, 0.66, 0.54),
            },
            dark: SemanticColors {
                background: h(240.0, 0.10, 0.055),
                foreground: h(0.0, 0.0, 0.96),
                sidebar: h(240.0, 0.08, 0.08),
                card: h(240.0, 0.07, 0.105),
                card_elevated: h(240.0, 0.06, 0.14),
                primary: h(0.0, 0.0, 0.94),
                primary_foreground: h(240.0, 0.08, 0.09),
                secondary: h(240.0, 0.05, 0.17),
                muted: h(240.0, 0.05, 0.16),
                muted_foreground: h(240.0, 0.05, 0.64),
                border: h(240.0, 0.05, 0.20),
                info: h(214.0, 0.80, 0.64),
                success: h(152.0, 0.65, 0.50),
                warning: h(38.0, 0.92, 0.58),
                danger: h(0.0, 0.76, 0.60),
                violet: h(262.0, 0.70, 0.68),
            },
        },
        ThemePreset::OceanSlate => PresetSpec {
            label_zh: "深海青岚",
            label_en: "Ocean Teal",
            swatch: h(192.0, 0.78, 0.38),
            light: SemanticColors {
                background: h(196.0, 0.28, 0.985),
                foreground: h(204.0, 0.35, 0.12),
                sidebar: h(196.0, 0.25, 0.955),
                card: h(0.0, 0.0, 1.0),
                card_elevated: h(196.0, 0.22, 0.975),
                primary: h(192.0, 0.78, 0.36),
                primary_foreground: h(0.0, 0.0, 1.0),
                secondary: h(196.0, 0.22, 0.92),
                muted: h(196.0, 0.18, 0.94),
                muted_foreground: h(200.0, 0.15, 0.44),
                border: h(196.0, 0.20, 0.86),
                info: h(210.0, 0.84, 0.48),
                success: h(148.0, 0.68, 0.39),
                warning: h(36.0, 0.90, 0.48),
                danger: h(352.0, 0.78, 0.52),
                violet: h(250.0, 0.68, 0.56),
            },
            dark: SemanticColors {
                background: h(205.0, 0.28, 0.08),
                foreground: h(196.0, 0.22, 0.94),
                sidebar: h(205.0, 0.26, 0.10),
                card: h(205.0, 0.22, 0.125),
                card_elevated: h(205.0, 0.20, 0.16),
                primary: h(188.0, 0.78, 0.50),
                primary_foreground: h(205.0, 0.35, 0.08),
                secondary: h(205.0, 0.20, 0.18),
                muted: h(205.0, 0.18, 0.16),
                muted_foreground: h(198.0, 0.14, 0.62),
                border: h(204.0, 0.18, 0.22),
                info: h(210.0, 0.86, 0.60),
                success: h(148.0, 0.70, 0.48),
                warning: h(38.0, 0.92, 0.58),
                danger: h(352.0, 0.78, 0.60),
                violet: h(254.0, 0.72, 0.68),
            },
        },
        ThemePreset::EmeraldForest => PresetSpec {
            label_zh: "苍翠森绿",
            label_en: "Emerald",
            swatch: h(156.0, 0.68, 0.38),
            light: SemanticColors {
                background: h(152.0, 0.20, 0.985),
                foreground: h(160.0, 0.28, 0.12),
                sidebar: h(152.0, 0.18, 0.955),
                card: h(0.0, 0.0, 1.0),
                card_elevated: h(152.0, 0.18, 0.975),
                primary: h(156.0, 0.68, 0.36),
                primary_foreground: h(0.0, 0.0, 1.0),
                secondary: h(152.0, 0.16, 0.92),
                muted: h(152.0, 0.14, 0.94),
                muted_foreground: h(158.0, 0.12, 0.44),
                border: h(152.0, 0.16, 0.86),
                info: h(206.0, 0.80, 0.48),
                success: h(156.0, 0.68, 0.38),
                warning: h(38.0, 0.90, 0.48),
                danger: h(352.0, 0.76, 0.52),
                violet: h(264.0, 0.66, 0.55),
            },
            dark: SemanticColors {
                background: h(164.0, 0.22, 0.075),
                foreground: h(152.0, 0.16, 0.94),
                sidebar: h(164.0, 0.20, 0.098),
                card: h(164.0, 0.18, 0.125),
                card_elevated: h(164.0, 0.16, 0.155),
                primary: h(154.0, 0.68, 0.48),
                primary_foreground: h(164.0, 0.35, 0.07),
                secondary: h(162.0, 0.16, 0.18),
                muted: h(162.0, 0.15, 0.16),
                muted_foreground: h(156.0, 0.12, 0.62),
                border: h(162.0, 0.16, 0.21),
                info: h(206.0, 0.82, 0.60),
                success: h(154.0, 0.70, 0.50),
                warning: h(38.0, 0.92, 0.58),
                danger: h(352.0, 0.78, 0.60),
                violet: h(264.0, 0.70, 0.66),
            },
        },
        ThemePreset::VioletDusk => PresetSpec {
            label_zh: "暮光紫韵",
            label_en: "Violet Dusk",
            swatch: h(262.0, 0.72, 0.56),
            light: SemanticColors {
                background: h(260.0, 0.22, 0.985),
                foreground: h(260.0, 0.28, 0.13),
                sidebar: h(260.0, 0.20, 0.96),
                card: h(0.0, 0.0, 1.0),
                card_elevated: h(260.0, 0.20, 0.975),
                primary: h(262.0, 0.72, 0.54),
                primary_foreground: h(0.0, 0.0, 1.0),
                secondary: h(260.0, 0.18, 0.93),
                muted: h(260.0, 0.16, 0.94),
                muted_foreground: h(260.0, 0.12, 0.46),
                border: h(260.0, 0.18, 0.87),
                info: h(216.0, 0.82, 0.52),
                success: h(154.0, 0.66, 0.40),
                warning: h(36.0, 0.92, 0.48),
                danger: h(350.0, 0.78, 0.52),
                violet: h(262.0, 0.74, 0.56),
            },
            dark: SemanticColors {
                background: h(258.0, 0.22, 0.085),
                foreground: h(258.0, 0.18, 0.94),
                sidebar: h(258.0, 0.20, 0.105),
                card: h(258.0, 0.18, 0.135),
                card_elevated: h(258.0, 0.16, 0.165),
                primary: h(262.0, 0.80, 0.68),
                primary_foreground: h(258.0, 0.35, 0.08),
                secondary: h(258.0, 0.16, 0.19),
                muted: h(258.0, 0.15, 0.17),
                muted_foreground: h(258.0, 0.14, 0.64),
                border: h(258.0, 0.16, 0.23),
                info: h(214.0, 0.84, 0.62),
                success: h(154.0, 0.68, 0.48),
                warning: h(36.0, 0.92, 0.58),
                danger: h(350.0, 0.78, 0.60),
                violet: h(262.0, 0.80, 0.68),
            },
        },
        ThemePreset::WarmAmber => PresetSpec {
            label_zh: "暖石琥珀",
            label_en: "Warm Stone",
            swatch: h(28.0, 0.86, 0.48),
            light: SemanticColors {
                background: h(36.0, 0.24, 0.98),
                foreground: h(24.0, 0.22, 0.13),
                sidebar: h(36.0, 0.22, 0.955),
                card: h(0.0, 0.0, 1.0),
                card_elevated: h(36.0, 0.20, 0.97),
                primary: h(26.0, 0.86, 0.46),
                primary_foreground: h(0.0, 0.0, 1.0),
                secondary: h(34.0, 0.18, 0.92),
                muted: h(34.0, 0.16, 0.935),
                muted_foreground: h(28.0, 0.12, 0.45),
                border: h(32.0, 0.18, 0.86),
                info: h(210.0, 0.78, 0.48),
                success: h(152.0, 0.64, 0.39),
                warning: h(34.0, 0.92, 0.48),
                danger: h(354.0, 0.78, 0.52),
                violet: h(266.0, 0.66, 0.55),
            },
            dark: SemanticColors {
                background: h(24.0, 0.14, 0.085),
                foreground: h(36.0, 0.16, 0.94),
                sidebar: h(24.0, 0.14, 0.105),
                card: h(24.0, 0.13, 0.13),
                card_elevated: h(24.0, 0.12, 0.16),
                primary: h(34.0, 0.90, 0.58),
                primary_foreground: h(24.0, 0.30, 0.08),
                secondary: h(24.0, 0.12, 0.19),
                muted: h(24.0, 0.12, 0.17),
                muted_foreground: h(30.0, 0.10, 0.63),
                border: h(24.0, 0.12, 0.22),
                info: h(210.0, 0.82, 0.62),
                success: h(152.0, 0.66, 0.48),
                warning: h(36.0, 0.92, 0.58),
                danger: h(354.0, 0.78, 0.60),
                violet: h(266.0, 0.70, 0.66),
            },
        },
    }
}

pub fn resolve_semantic_colors(ui: &UiConfig, is_dark: bool) -> SemanticColors {
    if ui.theme_preset == ThemePreset::Custom {
        custom_semantic_colors(&ui.custom_primary_hex, is_dark)
    } else {
        let spec = preset_spec(ui.theme_preset);
        if is_dark { spec.dark } else { spec.light }
    }
}

/// Applies mode (System/Light/Dark), semantic colors, global radius tokens, shadow toggle,
/// and user-selected system font family to GPUI Kit's global `Theme`.
pub fn apply_ui_theme(ui: &UiConfig, window: &mut Window, cx: &mut App) {
    let mode = match ui.theme {
        ThemeSetting::Light => ThemeMode::Light,
        ThemeSetting::Dark => ThemeMode::Dark,
        ThemeSetting::System => match window.appearance() {
            WindowAppearance::Dark | WindowAppearance::VibrantDark => ThemeMode::Dark,
            _ => ThemeMode::Light,
        },
    };
    Theme::change(mode, Some(window), cx);
    crate::platform::sync_native_menu_theme(ui.theme);

    let sem = resolve_semantic_colors(ui, mode.is_dark());
    let (base_px, lg_px) = ui
        .radius_preset
        .resolve_px(ui.custom_radius_px, ui.ui_density.max_control_radius());
    let radius_base = px(base_px);
    let radius_lg = px(lg_px);
    let font_family: SharedString = if ui.font_family.trim().is_empty() {
        ".SystemUIFont".into()
    } else {
        ui.font_family.trim().to_string().into()
    };

    Theme::update(cx, |theme| {
        theme.radius = radius_base;
        theme.radius_lg = radius_lg;
        theme.font_family = font_family;

        let list_hover = sem
            .secondary
            .opacity(if mode.is_dark() { 0.55 } else { 0.70 });
        let list_active = sem
            .primary
            .opacity(if mode.is_dark() { 0.18 } else { 0.12 });
        let list_active_border = sem.primary.opacity(0.45);
        let light_fg = hsla(0.0, 0.0, 1.0, 1.0);
        let primary_fg = sem.primary_foreground;
        let warning_fg = contrast_foreground(sem.warning);

        theme.colors.background = sem.background;
        theme.colors.foreground = sem.foreground;
        theme.colors.primary = sem.primary;
        theme.colors.primary_hover = sem.primary.opacity(0.90);
        theme.colors.primary_active = sem.primary.opacity(0.82);
        theme.colors.primary_foreground = primary_fg;
        theme.colors.secondary = sem.secondary;
        theme.colors.secondary_hover = sem.secondary.opacity(0.82);
        theme.colors.secondary_active = sem.secondary.opacity(0.72);
        theme.colors.secondary_foreground = sem.foreground;
        theme.colors.muted = sem.muted;
        theme.colors.muted_foreground = sem.muted_foreground;
        theme.colors.accent = sem.secondary;
        theme.colors.accent_foreground = sem.foreground;
        theme.colors.border = sem.border;
        theme.colors.input = sem.border;
        theme.colors.ring = sem.primary;
        theme.colors.caret = sem.primary;
        theme.colors.selection = sem
            .primary
            .opacity(if mode.is_dark() { 0.30 } else { 0.22 });
        theme.colors.link = sem.primary;
        theme.colors.link_hover = sem.primary.opacity(0.85);
        theme.colors.link_active = sem.primary.opacity(0.75);
        theme.colors.popover = sem.card;
        theme.colors.popover_foreground = sem.foreground;
        theme.colors.group_box = sem.card;
        theme.colors.group_box_foreground = sem.foreground;
        theme.colors.list = sem.card;
        theme.colors.list_hover = list_hover;
        theme.colors.list_active = list_active;
        theme.colors.list_active_border = list_active_border;
        theme.colors.list_head = sem.card_elevated;
        theme.colors.table = sem.card;
        theme.colors.table_head = sem.card_elevated;
        theme.colors.table_head_foreground = sem.muted_foreground;
        theme.colors.table_hover = list_hover;
        theme.colors.table_active = list_active;
        theme.colors.table_active_border = list_active_border;
        theme.colors.table_row_border = sem.border.opacity(0.65);
        theme.colors.sidebar = sem.sidebar;
        theme.colors.sidebar_foreground = sem.foreground;
        theme.colors.sidebar_border = sem.border;
        theme.colors.sidebar_accent = sem
            .primary
            .opacity(if mode.is_dark() { 0.18 } else { 0.12 });
        theme.colors.sidebar_accent_foreground = sem.primary;
        theme.colors.sidebar_primary = sem.primary;
        theme.colors.sidebar_primary_foreground = primary_fg;
        theme.colors.title_bar = sem.sidebar;
        theme.colors.title_bar_border = sem.border;
        theme.colors.status_bar = sem.sidebar;
        theme.colors.status_bar_border = sem.border;
        theme.colors.description_list_label = sem.card_elevated;
        theme.colors.description_list_label_foreground = sem.muted_foreground;
        theme.colors.switch = sem.border;

        // Button component tokens: `Button::primary()` / `secondary()` / semantic variants read
        // `theme.tokens.button_*`, which `Theme::update` reconciles from `theme.colors.button_*`.
        theme.colors.button_primary = sem.primary;
        theme.colors.button_primary_hover = sem.primary.opacity(0.90);
        theme.colors.button_primary_active = sem.primary.opacity(0.82);
        theme.colors.button_primary_foreground = primary_fg;
        theme.colors.button_secondary = sem.secondary;
        theme.colors.button_secondary_hover = sem.secondary.opacity(0.82);
        theme.colors.button_secondary_active = sem.secondary.opacity(0.72);
        theme.colors.button_secondary_foreground = sem.foreground;
        theme.colors.button_danger = sem.danger;
        theme.colors.button_danger_hover = sem.danger.opacity(0.90);
        theme.colors.button_danger_active = sem.danger.opacity(0.82);
        theme.colors.button_danger_foreground = light_fg;
        theme.colors.button_info = sem.info;
        theme.colors.button_info_hover = sem.info.opacity(0.90);
        theme.colors.button_info_active = sem.info.opacity(0.82);
        theme.colors.button_info_foreground = light_fg;
        theme.colors.button_success = sem.success;
        theme.colors.button_success_hover = sem.success.opacity(0.90);
        theme.colors.button_success_active = sem.success.opacity(0.82);
        theme.colors.button_success_foreground = light_fg;
        theme.colors.button_warning = sem.warning;
        theme.colors.button_warning_hover = sem.warning.opacity(0.90);
        theme.colors.button_warning_active = sem.warning.opacity(0.82);
        theme.colors.button_warning_foreground = warning_fg;

        // TabBar & Segmented tab tokens aligned with global palette
        theme.colors.tab_bar = sem.sidebar;
        theme.colors.tab_bar_segmented = sem.secondary;
        theme.colors.tab = sem.sidebar;
        theme.colors.tab_active = sem.card;
        theme.colors.tab_foreground = sem.muted_foreground;
        theme.colors.tab_active_foreground = sem.foreground;

        // Chart tokens aligned with semantic palette
        theme.colors.chart_1 = sem.info;
        theme.colors.chart_2 = sem.success;
        theme.colors.chart_3 = sem.warning;
        theme.colors.chart_4 = sem.violet;
        theme.colors.chart_5 = sem.danger;
        theme.colors.chart_grid = sem.border.opacity(if mode.is_dark() { 0.45 } else { 0.65 });

        // Unified semantic status tokens (including foregrounds for native Tag/Badge)
        theme.colors.info = sem.info;
        theme.colors.info_hover = sem.info.opacity(0.90);
        theme.colors.info_active = sem.info.opacity(0.82);
        theme.colors.info_foreground = light_fg;
        theme.colors.success = sem.success;
        theme.colors.success_hover = sem.success.opacity(0.90);
        theme.colors.success_active = sem.success.opacity(0.82);
        theme.colors.success_foreground = light_fg;
        theme.colors.warning = sem.warning;
        theme.colors.warning_hover = sem.warning.opacity(0.90);
        theme.colors.warning_active = sem.warning.opacity(0.82);
        theme.colors.warning_foreground = warning_fg;
        theme.colors.danger = sem.danger;
        theme.colors.danger_hover = sem.danger.opacity(0.90);
        theme.colors.danger_active = sem.danger.opacity(0.82);
        theme.colors.danger_foreground = light_fg;
        theme.colors.progress_bar = sem.primary;
        theme.colors.slider_bar = sem.primary;
    });
}
