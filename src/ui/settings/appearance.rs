use crate::config::{
    AppConfig, LanguageSetting, RadiusPreset, ThemePreset, ThemeSetting, UiDensity,
};
use crate::ui::components::{
    UiMetrics, filter_chip, icon_tab, segmented_tabs, setting_group, setting_row, status_tag,
    subtle_surface, text_tab,
};
use crate::ui::state::MiPulseApp;
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::color_picker::ColorPicker;
use gpui_kit::component::select::Select;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::slider::Slider;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{IndexPath, Sizable, Size, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub(super) fn render_appearance_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    cfg: &AppConfig,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let primary = theme.colors.primary;
    let custom_theme_active = cfg.ui.theme_preset == ThemePreset::Custom;

    let view_mode = cx.entity().clone();
    let mode_idx = match cfg.ui.theme {
        ThemeSetting::System => 0,
        ThemeSetting::Light => 1,
        ThemeSetting::Dark => 2,
    };
    let mode_tabs = segmented_tabs(
        "pref-theme-mode-tabs",
        m,
        mode_idx,
        [
            icon_tab(
                IconName::Monitor,
                t!("settings.theme_system").to_string(),
                m,
            ),
            icon_tab(IconName::Sun, t!("settings.theme_light").to_string(), m),
            icon_tab(IconName::Moon, t!("settings.theme_dark").to_string(), m),
        ],
        move |idx, window, cx| {
            let setting = match idx {
                0 => ThemeSetting::System,
                1 => ThemeSetting::Light,
                _ => ThemeSetting::Dark,
            };
            view_mode.update(cx, |this, cx| this.apply_theme_setting(setting, window, cx));
        },
    );

    let preset_select_row = setting_row(
        theme,
        t!("settings.theme_preset").to_string(),
        None,
        div()
            .w(px(210.0))
            .child(Select::new(&app.theme_preset_select).with_size(sz)),
    );

    let preview_row = subtle_surface(theme).px_3().py_2().child(
        h_flex()
            .w_full()
            .flex_wrap()
            .items_center()
            .justify_between()
            .gap_2()
            .child(
                div()
                    .text_xs()
                    .font_weight(FontWeight::MEDIUM)
                    .text_color(theme.colors.muted_foreground)
                    .child(t!("settings.theme_preview_label").to_string()),
            )
            .child(
                h_flex()
                    .flex_wrap()
                    .items_center()
                    .gap_2()
                    .child(
                        Button::new("pref-theme-preview-primary")
                            .with_size(Size::Small)
                            .primary()
                            .label(t!("settings.theme_preview_primary").to_string()),
                    )
                    .child(
                        Switch::new("pref-theme-preview-switch")
                            .with_size(Size::Small)
                            .checked(true),
                    )
                    .child(filter_chip(
                        "pref-theme-preview-chip",
                        theme,
                        cx,
                        t!("settings.theme_preview_chip").to_string(),
                        true,
                        None,
                        Size::Small,
                        Some(IconName::Check),
                    )),
            ),
    );

    let theme_group = setting_group(
        "settings-grp-theme",
        theme,
        m,
        t!("settings.theme_preset").to_string(),
    )
    .child(setting_row(
        theme,
        t!("settings.theme").to_string(),
        None,
        mode_tabs,
    ))
    .child(Separator::horizontal())
    .child(preset_select_row)
    .when(custom_theme_active, |el| {
        el.child(
            subtle_surface(theme).px_3().py_2().child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .gap_3()
                    .child(
                        h_flex()
                            .items_center()
                            .gap_2()
                            .child(
                                div()
                                    .text_xs()
                                    .font_weight(FontWeight::MEDIUM)
                                    .text_color(theme.colors.foreground)
                                    .child(t!("settings.theme_custom_color").to_string()),
                            )
                            .child(status_tag(
                                cfg.ui.custom_primary_hex.clone(),
                                TagVariant::Primary,
                            )),
                    )
                    .child(ColorPicker::new(&app.custom_color_picker).with_size(sz)),
            ),
        )
    })
    .child(preview_row);

    let view_lang = cx.entity().clone();
    let lang_idx = match cfg.ui.language {
        LanguageSetting::Auto => 0,
        LanguageSetting::ZhCn => 1,
        LanguageSetting::EnUs => 2,
    };
    let lang_tabs = segmented_tabs(
        "pref-lang-tabs",
        m,
        lang_idx,
        [
            text_tab(t!("settings.language_auto").to_string(), m),
            text_tab("简体中文", m),
            text_tab("English", m),
        ],
        move |idx, window, cx| {
            let lang = match idx {
                0 => LanguageSetting::Auto,
                1 => LanguageSetting::ZhCn,
                _ => LanguageSetting::EnUs,
            };
            view_lang.update(cx, |this, cx| this.apply_language(lang, window, cx));
        },
    );

    let view_density = cx.entity().clone();
    let density_idx = match cfg.ui.ui_density {
        UiDensity::Compact => 0,
        UiDensity::Standard => 1,
        UiDensity::Comfortable => 2,
    };
    let density_tabs = segmented_tabs(
        "pref-density-tabs",
        m,
        density_idx,
        [
            text_tab(t!("settings.density_compact").to_string(), m),
            text_tab(t!("settings.density_standard").to_string(), m),
            text_tab(t!("settings.density_large").to_string(), m),
        ],
        move |idx, window, cx| {
            let d = match idx {
                0 => UiDensity::Compact,
                1 => UiDensity::Standard,
                _ => UiDensity::Comfortable,
            };
            view_density.update(cx, |this, cx| this.apply_ui_density(d, window, cx));
        },
    );

    let view_radius = cx.entity().clone();
    let radius_idx = match cfg.ui.radius_preset {
        RadiusPreset::None => 0,
        RadiusPreset::Sharp => 1,
        RadiusPreset::Default => 2,
        RadiusPreset::Rounded => 3,
        RadiusPreset::Custom => 4,
    };
    let radius_tabs = segmented_tabs(
        "pref-radius-tabs",
        m,
        radius_idx,
        [
            text_tab(t!("settings.radius_none").to_string(), m),
            text_tab(t!("settings.radius_sharp").to_string(), m),
            text_tab(t!("settings.radius_default").to_string(), m),
            text_tab(t!("settings.radius_rounded").to_string(), m),
            text_tab(t!("settings.radius_custom").to_string(), m),
        ],
        move |idx, window, cx| {
            let rp = match idx {
                0 => RadiusPreset::None,
                1 => RadiusPreset::Sharp,
                2 => RadiusPreset::Default,
                3 => RadiusPreset::Rounded,
                _ => RadiusPreset::Custom,
            };
            view_radius.update(cx, |this, cx| this.apply_radius_preset(rp, window, cx));
        },
    );

    let active_font_label = if cfg.ui.font_family.trim().is_empty() {
        t!("settings.font_system_default").to_string()
    } else {
        cfg.ui.font_family.clone()
    };

    let layout_group = setting_group(
        "settings-grp-layout",
        theme,
        m,
        t!("settings.interface_group").to_string(),
    )
    .child(setting_row(
        theme,
        t!("settings.language").to_string(),
        None,
        lang_tabs,
    ))
    .child(Separator::horizontal())
    .child(setting_row(
        theme,
        t!("settings.ui_density").to_string(),
        None,
        density_tabs,
    ))
    .child(Separator::horizontal())
    .child(setting_row(
        theme,
        t!("settings.radius").to_string(),
        None,
        radius_tabs,
    ))
    .when(cfg.ui.radius_preset == RadiusPreset::Custom, |el| {
        el.child(
            subtle_surface(theme).px_3().py_2().child(
                h_flex()
                    .items_center()
                    .gap_3()
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(theme.colors.foreground)
                            .flex_shrink_0()
                            .child(t!("settings.radius_custom_label").to_string()),
                    )
                    .child(
                        div()
                            .flex_1()
                            .min_w(px(100.0))
                            .child(Slider::new(&app.custom_radius_slider)),
                    )
                    .child(
                        div()
                            .w(px(42.0))
                            .text_right()
                            .text_xs()
                            .font_weight(FontWeight::SEMIBOLD)
                            .text_color(primary)
                            .child(format!("{}px", cfg.ui.custom_radius_px)),
                    ),
            ),
        )
    })
    .child(Separator::horizontal())
    .child(
        v_flex()
            .gap_2()
            .child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .gap_2()
                    .child(
                        div()
                            .text_sm()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(theme.colors.foreground)
                            .child(t!("settings.font").to_string()),
                    )
                    .child(status_tag(active_font_label, TagVariant::Info)),
            )
            .child(
                h_flex()
                    .gap_2()
                    .items_center()
                    .child(
                        div().flex_1().min_w_0().child(
                            Select::new(&app.font_select)
                                .with_size(sz)
                                .cleanable(true)
                                .placeholder(t!("settings.font_select_placeholder").to_string())
                                .search_placeholder(
                                    t!("settings.font_search_placeholder").to_string(),
                                ),
                        ),
                    )
                    .child(
                        Button::new("font-reset-default")
                            .with_size(sz)
                            .outline()
                            .label(t!("settings.font_system_default").to_string())
                            .on_click(cx.listener(|this, _, window, cx| {
                                this.font_select.update(cx, |sel, cx| {
                                    sel.set_selected_index(
                                        Some(IndexPath::default().row(0)),
                                        window,
                                        cx,
                                    );
                                });
                                this.apply_font_family(String::new(), window, cx);
                            })),
                    ),
            ),
    );

    v_flex()
        .gap(m.section_gap)
        .child(theme_group)
        .child(layout_group)
        .into_any_element()
}
