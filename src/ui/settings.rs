use crate::config::{
    APP_VERSION, AppConfig, LanguageSetting, RadiusPreset, ThemePreset, ThemeSetting, UiDensity,
};
use crate::core_manager::CoreSnapshot;
use crate::format::{format_bytes, format_timestamp_tooltip};
use crate::i18n;
use crate::platform::{AutostartLevel, AutostartStatus};
use crate::storage::{DAILY_BUCKET_MS, StorageStats};
use crate::theme::{parse_hex_color, preset_spec};
use crate::ui::components::{
    UiMetrics, card_surface, icon_tab, lucide, option_button, page_title, progress_bar,
    setting_group, setting_row, status_tag, subtle_surface,
};
use crate::ui::{MiPulseApp, SettingsTab, date_time_to_ms_range};
use crate::updater::{GITHUB_REPO_URL, UpdatePhase};
use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::button::{Button, ButtonVariant, ButtonVariants};
use gpui_kit::component::color_picker::ColorPicker;
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::description_list::DescriptionList;
use gpui_kit::component::input::NumberInput;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::select::Select;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::slider::Slider;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{ActiveTheme, Icon, Sizable, Theme, WindowExt, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use std::time::Duration;

#[inline(never)]
pub fn render_settings(
    app: &mut MiPulseApp,
    is_compact: bool,
    window: &mut Window,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    if app.settings_tab == SettingsTab::Appearance && !app.fonts_loaded {
        app.ensure_fonts_loaded(window, cx);
    }
    if app.settings_tab == SettingsTab::Storage {
        if !app.storage_stats_loaded {
            app.request_storage_stats_refresh(cx);
        }
        if !app.backends_loaded {
            app.request_backends_refresh(cx);
        }
    }

    let locale = app.state.locale();
    let s = i18n::strings(locale);
    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let m = UiMetrics::from_density(cfg.ui.ui_density);
    let snap = app.state.core.snapshot();
    let db_stats = app.storage_stats_cache.clone();

    let tab_idx = match app.settings_tab {
        SettingsTab::General => 0,
        SettingsTab::Appearance => 1,
        SettingsTab::Storage => 2,
        SettingsTab::About => 3,
    };

    let sz = m.control_size;
    let tab_bar = TabBar::new("settings-inner-tabs")
        .underline()
        .with_size(sz)
        .max_w_full()
        .min_w_0()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(icon_tab(
            IconName::SlidersHorizontal,
            s.settings_tab_general,
        ))
        .child(icon_tab(IconName::Palette, s.settings_tab_appearance))
        .child(icon_tab(IconName::Database, s.settings_tab_storage))
        .child(icon_tab(IconName::Info, s.settings_tab_about))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.settings_tab = match *idx {
                0 => SettingsTab::General,
                1 => SettingsTab::Appearance,
                2 => SettingsTab::Storage,
                _ => SettingsTab::About,
            };
            if this.settings_tab == SettingsTab::Storage {
                this.request_storage_stats_refresh(cx);
                this.request_backends_refresh(cx);
            }
            cx.notify();
        }));

    let header = v_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .gap_2()
        .child(page_title(&theme, &m, s.settings_title))
        .child(div().w_full().min_w_0().child(tab_bar));

    let tab_body: AnyElement = match app.settings_tab {
        SettingsTab::General => v_flex()
            .w_full()
            .gap(m.section_gap)
            .child(render_autostart_group(app, &theme, &m, s, &snap, cx))
            .child(render_tray_behavior_group(
                &theme,
                &m,
                s,
                &cfg,
                app.state.is_tray_available(),
                cx,
            ))
            .into_any_element(),
        SettingsTab::Appearance => v_flex()
            .w_full()
            .gap(m.section_gap)
            .child(render_appearance_tab(
                app,
                &theme,
                &m,
                s,
                locale.is_zh(),
                &cfg,
                cx,
            ))
            .into_any_element(),
        SettingsTab::Storage => v_flex()
            .w_full()
            .gap(m.section_gap)
            .child(render_storage_tab(
                app, &theme, &m, s, db_stats, is_compact, cx,
            ))
            .into_any_element(),
        SettingsTab::About => render_about_tab(app, &theme, &m, s, is_compact, cx),
    };

    let mut root = v_flex().size_full().min_w_0().overflow_y_scrollbar();
    root = if is_compact {
        root.p_3()
    } else {
        root.p(m.page_pad)
    };

    root.child(
        v_flex()
            .w_full()
            .max_w(px(840.0))
            .mx_auto()
            .gap(m.section_gap)
            .child(header)
            .child(tab_body),
    )
}

#[inline(never)]
fn render_autostart_group(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    snap: &CoreSnapshot,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let caps = snap.capabilities;
    let sz = m.control_size;

    // Wrapping native option buttons: cleanly wrap onto a second line on narrow windows,
    // completely eliminating horizontal TabBar background overflow.
    let level_buttons = h_flex()
        .flex_wrap()
        .items_center()
        .gap_1p5()
        .child(
            option_button(
                "autostart-off",
                s.autostart_off,
                snap.autostart.level == AutostartLevel::Off,
                sz,
                None,
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.apply_autostart(AutostartLevel::Off, cx);
            })),
        )
        .child(
            option_button(
                "autostart-normal",
                s.autostart_normal,
                snap.autostart.level == AutostartLevel::Normal,
                sz,
                None,
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.apply_autostart(AutostartLevel::Normal, cx);
            })),
        )
        .when(caps.supports_admin_autostart, |el| {
            el.child(
                option_button(
                    "autostart-admin",
                    s.autostart_admin,
                    snap.autostart.level == AutostartLevel::Admin,
                    sz,
                    Some(IconName::ShieldCheck),
                )
                .on_click(cx.listener(|this, _, _, cx| {
                    this.apply_autostart(AutostartLevel::Admin, cx);
                })),
            )
        });

    setting_group(
        "settings-grp-autostart",
        theme,
        m,
        format!("{} · {}", s.autostart_title, caps.platform_name),
    )
    .footer(s.tun_privilege_hint(caps.platform))
    .child(setting_row(theme, s.autostart_title, None, level_buttons))
    .when(caps.supports_autostart_delay, |el| {
        let dirty = snap.autostart.level != AutostartLevel::Off
            && snap.autostart.delay_seconds != app.autostart_delay_seconds;
        let current_level = snap.autostart.level;
        el.child(Separator::horizontal()).child(setting_row(
            theme,
            s.autostart_delay,
            None,
            h_flex()
                .items_center()
                .gap_2()
                .child(
                    div().w(px(124.0)).child(
                        NumberInput::new(&app.autostart_delay_input)
                            .with_size(sz)
                            .suffix(
                                div()
                                    .pr_1()
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .child("s"),
                            ),
                    ),
                )
                .when(dirty, |row| {
                    row.child(
                        Button::new("apply-autostart-delay")
                            .with_size(sz)
                            .primary()
                            .icon(Icon::new(IconName::Check))
                            .label(s.apply)
                            .on_click(cx.listener(move |this, _, _, cx| {
                                this.apply_autostart(current_level, cx);
                            })),
                    )
                }),
        ))
    })
    .into_any_element()
}

#[inline(never)]
fn render_tray_behavior_group(
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    tray_available: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;

    setting_group("settings-grp-tray", theme, m, s.tray_behavior_title)
        .child(setting_row(
            theme,
            s.pref_close_to_tray,
            Some(
                if tray_available {
                    s.pref_close_to_tray_desc
                } else {
                    s.pref_tray_unavailable_desc
                }
                .into(),
            ),
            Switch::new("pref-close-tray")
                .with_size(sz)
                .checked(cfg.ui.close_to_tray)
                .on_click(cx.listener(|this, checked, _, cx| {
                    let mut next = this.state.core.config();
                    next.ui.close_to_tray = *checked;
                    let _ = this.state.core.save_config(next);
                    cx.set_quit_mode(if *checked && this.state.is_tray_available() {
                        QuitMode::Explicit
                    } else {
                        QuitMode::LastWindowClosed
                    });
                    cx.notify();
                })),
        ))
        .child(Separator::horizontal())
        .child(setting_row(
            theme,
            s.pref_autostart_to_tray,
            Some(
                if !tray_available {
                    s.pref_tray_unavailable_desc
                } else if cfg.ui.autostart_to_tray && !cfg.ui.close_to_tray {
                    s.pref_autostart_to_tray_close_warn
                } else {
                    s.pref_autostart_to_tray_desc
                }
                .into(),
            ),
            Switch::new("pref-autostart-tray")
                .with_size(sz)
                .checked(cfg.ui.autostart_to_tray)
                .on_click(cx.listener(|this, checked, _, cx| {
                    let mut next = this.state.core.config();
                    next.ui.autostart_to_tray = *checked;
                    let _ = this.state.core.save_config(next);
                    if *checked {
                        let core = this.state.core.clone();
                        let state = this.state.clone();
                        cx.spawn(async move |_, cx| {
                            let res = cx
                                .background_executor()
                                .spawn(async move { core.sync_autostart_launch_arg() })
                                .await;
                            if let Err(e) = res {
                                state.notify_err(e.to_string());
                            }
                        })
                        .detach();
                    }
                    cx.notify();
                })),
        ))
        .into_any_element()
}

#[inline(never)]
fn render_appearance_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    is_zh: bool,
    cfg: &AppConfig,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let primary = theme.colors.primary;
    let primary_soft = primary.opacity(if theme.is_dark() { 0.16 } else { 0.10 });
    let custom_swatch = parse_hex_color(&cfg.ui.custom_primary_hex).unwrap_or(primary);
    let custom_theme_active = cfg.ui.theme_preset == ThemePreset::Custom;
    let swatch_px = m.swatch_px;

    let mode_buttons = h_flex().flex_wrap().items_center().gap_1p5().children(
        [
            (ThemeSetting::System, s.theme_system, IconName::Monitor),
            (ThemeSetting::Light, s.theme_light, IconName::Sun),
            (ThemeSetting::Dark, s.theme_dark, IconName::Moon),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (setting, lbl, ic))| {
            option_button(
                ("pref-theme-mode-btn", idx),
                lbl,
                cfg.ui.theme == setting,
                sz,
                Some(ic),
            )
            .on_click(cx.listener(move |this, _, window, cx| {
                this.apply_theme_setting(setting, window, cx);
            }))
        }),
    );

    let preset_cards = h_flex()
        .flex_wrap()
        .gap_2()
        .children(ThemePreset::BUILTIN.into_iter().map(|preset| {
            let spec = preset_spec(preset);
            let active = cfg.ui.theme_preset == preset;
            let label = if is_zh { spec.label_zh } else { spec.label_en };
            Button::new(("theme-preset", preset as usize))
                .with_size(sz)
                .outline()
                .when(active, |btn| btn.border_color(primary).bg(primary_soft))
                .on_click(cx.listener(move |this, _, window, cx| {
                    this.apply_theme_preset(preset, window, cx);
                }))
                .child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(div().size(swatch_px).rounded_full().bg(spec.swatch))
                        .child(
                            div()
                                .font_weight(if active {
                                    FontWeight::SEMIBOLD
                                } else {
                                    FontWeight::MEDIUM
                                })
                                .text_color(if active {
                                    primary
                                } else {
                                    theme.colors.foreground
                                })
                                .child(label),
                        ),
                )
        }))
        .child(
            Button::new("theme-preset-custom")
                .with_size(sz)
                .outline()
                .when(custom_theme_active, |btn| {
                    btn.border_color(primary).bg(primary_soft)
                })
                .on_click(cx.listener(|this, _, window, cx| {
                    this.apply_theme_preset(ThemePreset::Custom, window, cx);
                }))
                .child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(div().size(swatch_px).rounded_full().bg(custom_swatch))
                        .child(
                            div()
                                .font_weight(if custom_theme_active {
                                    FontWeight::SEMIBOLD
                                } else {
                                    FontWeight::MEDIUM
                                })
                                .text_color(if custom_theme_active {
                                    primary
                                } else {
                                    theme.colors.foreground
                                })
                                .child(s.theme_custom),
                        ),
                ),
        );

    let density_buttons = h_flex().flex_wrap().items_center().gap_1p5().children(
        [
            (UiDensity::XSmall, s.density_xsmall),
            (UiDensity::Small, s.density_compact),
            (UiDensity::Medium, s.density_standard),
            (UiDensity::Large, s.density_large),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (d, lbl))| {
            option_button(
                ("pref-density-btn", idx),
                lbl,
                cfg.ui.ui_density == d,
                sz,
                None,
            )
            .on_click(cx.listener(move |this, _, window, cx| {
                this.apply_ui_density(d, window, cx);
            }))
        }),
    );

    let radius_buttons = h_flex().flex_wrap().items_center().gap_1p5().children(
        [
            (RadiusPreset::Sharp, s.radius_sharp),
            (RadiusPreset::Compact, s.radius_compact),
            (RadiusPreset::Default, s.radius_default),
            (RadiusPreset::Rounded, s.radius_rounded),
            (RadiusPreset::Custom, s.radius_custom),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (rp, lbl))| {
            option_button(
                ("pref-radius-btn", idx),
                lbl,
                cfg.ui.radius_preset == rp,
                sz,
                None,
            )
            .on_click(cx.listener(move |this, _, window, cx| {
                this.apply_radius_preset(rp, window, cx);
            }))
        }),
    );

    let theme_group = setting_group("settings-grp-theme", theme, m, s.pref_theme_preset)
        .child(setting_row(theme, s.pref_theme, None, mode_buttons))
        .child(Separator::horizontal())
        .child(preset_cards)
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
                                        .child(s.theme_custom_color),
                                )
                                .child(status_tag(
                                    cfg.ui.custom_primary_hex.clone(),
                                    TagVariant::Primary,
                                )),
                        )
                        .child(ColorPicker::new(&app.custom_color_picker).with_size(sz)),
                ),
            )
        });

    let active_font_label = if cfg.ui.font_family.trim().is_empty() {
        s.font_system_default.to_string()
    } else {
        cfg.ui.font_family.clone()
    };

    let lang_buttons = h_flex().flex_wrap().items_center().gap_1p5().children(
        [
            (LanguageSetting::Auto, "Auto"),
            (LanguageSetting::ZhCn, "简体中文"),
            (LanguageSetting::EnUs, "English"),
        ]
        .into_iter()
        .enumerate()
        .map(|(idx, (lang, lbl))| {
            option_button(
                ("pref-lang-btn", idx),
                lbl,
                cfg.ui.language == lang,
                sz,
                None,
            )
            .on_click(cx.listener(move |this, _, _, cx| {
                let mut next = this.state.core.config();
                next.ui.language = lang;
                let _ = this.state.core.save_config(next);
                i18n::sync_gpui_locale(i18n::Locale::resolve(lang));
                cx.notify();
            }))
        }),
    );

    let layout_group = setting_group("settings-grp-layout", theme, m, s.pref_interface_group)
        .child(setting_row(theme, s.pref_language, None, lang_buttons))
        .child(Separator::horizontal())
        .child(setting_row(theme, s.pref_ui_density, None, density_buttons))
        .child(Separator::horizontal())
        .child(setting_row(theme, s.pref_radius, None, radius_buttons))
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
                                .child(s.radius_custom_label),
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
                                .child(s.pref_font),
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
                                    .placeholder(s.font_select_placeholder)
                                    .search_placeholder(s.font_search_placeholder),
                            ),
                        )
                        .child(
                            Button::new("font-reset-default")
                                .with_size(sz)
                                .outline()
                                .label(s.font_system_default)
                                .on_click(cx.listener(|this, _, window, cx| {
                                    this.font_select.update(cx, |sel, cx| {
                                        sel.set_selected_index(
                                            Some(gpui_kit::component::IndexPath::default().row(0)),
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

fn format_count(n: i64) -> String {
    let raw = n.max(0).to_string();
    let bytes = raw.as_bytes();
    let mut out = String::with_capacity(raw.len() + raw.len() / 3);
    for (i, &b) in bytes.iter().enumerate() {
        if i > 0 && (bytes.len() - i).is_multiple_of(3) {
            out.push(',');
        }
        out.push(b as char);
    }
    out
}

#[inline(never)]
fn render_storage_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    db_stats: StorageStats,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let db_path_display = app.state.paths.db_path.display().to_string();
    let data_dir = app.state.paths.data_dir.clone();
    let state_for_open = app.state.clone();

    let metric_tile =
        |icon: IconName, accent: Hsla, label: &str, value: String, sub: Option<String>| {
            let mut col = v_flex()
                .flex_1()
                .min_w_0()
                .px_3()
                .py_2()
                .gap_1()
                .child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(lucide(icon, 13.0, accent))
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::MEDIUM)
                                .text_color(theme.colors.muted_foreground)
                                .truncate()
                                .child(label.to_string()),
                        ),
                )
                .child(
                    div()
                        .text_lg()
                        .font_weight(FontWeight::BOLD)
                        .text_color(theme.colors.foreground)
                        .truncate()
                        .child(value),
                );
            if let Some(s_text) = sub {
                col = col.child(
                    div()
                        .text_xs()
                        .text_color(theme.colors.muted_foreground)
                        .truncate()
                        .child(s_text),
                );
            }
            col
        };

    let total_disk_bytes = (db_stats.db_size_bytes + db_stats.wal_size_bytes) as i64;
    let db_sub = format!(
        "DB {} · WAL {}",
        format_bytes(db_stats.db_size_bytes as i64),
        format_bytes(db_stats.wal_size_bytes as i64)
    );

    let tile_size = metric_tile(
        IconName::HardDrive,
        theme.colors.chart_1,
        s.storage_db_size,
        format_bytes(total_disk_bytes),
        Some(db_sub),
    );
    let tile_detail = metric_tile(
        IconName::Clock,
        theme.colors.chart_2,
        s.storage_detail_rows,
        format_count(db_stats.detail_row_count),
        None,
    );
    let tile_summary = metric_tile(
        IconName::Calendar,
        theme.colors.chart_3,
        s.storage_summary_rows,
        format_count(db_stats.summary_row_count),
        None,
    );

    let metrics_strip: AnyElement = if is_compact {
        subtle_surface(theme)
            .w_full()
            .p_1()
            .child(tile_size)
            .child(Separator::horizontal())
            .child(
                h_flex()
                    .w_full()
                    .items_stretch()
                    .child(tile_detail)
                    .child(div().py_2().child(Separator::vertical()))
                    .child(tile_summary),
            )
            .into_any_element()
    } else {
        subtle_surface(theme)
            .w_full()
            .py_1()
            .child(
                h_flex()
                    .w_full()
                    .items_stretch()
                    .child(tile_size)
                    .child(div().py_2().child(Separator::vertical()))
                    .child(tile_detail)
                    .child(div().py_2().child(Separator::vertical()))
                    .child(tile_summary),
            )
            .into_any_element()
    };

    let path_row = h_flex()
        .w_full()
        .min_w_0()
        .items_center()
        .justify_between()
        .gap_2()
        .child(
            h_flex()
                .items_center()
                .gap_2()
                .flex_1()
                .min_w_0()
                .text_xs()
                .child(
                    div()
                        .flex_shrink_0()
                        .font_weight(FontWeight::MEDIUM)
                        .text_color(theme.colors.muted_foreground)
                        .child(s.storage_db_path),
                )
                .child(
                    div()
                        .flex_1()
                        .min_w_0()
                        .text_color(theme.colors.foreground)
                        .truncate()
                        .child(db_path_display),
                ),
        )
        .child(
            Button::new("storage-open-dir")
                .xsmall()
                .ghost()
                .icon(Icon::new(IconName::FolderOpen))
                .on_click(move |_, _, _| {
                    if let Err(e) = open::that(&data_dir) {
                        state_for_open.notify_err(e.to_string());
                    }
                }),
        );

    let cfg = app.state.core.config();
    let oldest_ts = [db_stats.oldest_detail_ts, db_stats.oldest_summary_ts]
        .into_iter()
        .filter(|&t| t > 0)
        .min()
        .unwrap_or(0);
    let span_text = if oldest_ts > 0 && db_stats.newest_ts > 0 {
        format!(
            "{} → {}",
            format_timestamp_tooltip(oldest_ts, true),
            format_timestamp_tooltip(db_stats.newest_ts, true)
        )
    } else {
        "-".to_string()
    };

    let span_row = h_flex()
        .w_full()
        .min_w_0()
        .items_center()
        .justify_between()
        .gap_2()
        .text_xs()
        .child(
            div()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(s.storage_time_span),
        )
        .child(
            div()
                .text_color(theme.colors.foreground)
                .truncate()
                .child(span_text),
        );

    let retention_row = setting_row(
        theme,
        s.storage_retention_title,
        None,
        h_flex().flex_wrap().items_center().gap_1p5().children(
            [7u32, 30, 90, 365]
                .into_iter()
                .enumerate()
                .map(|(idx, days)| {
                    let active = cfg.monitor.retention_days == days;
                    let btn = Button::new(("storage-retention", idx))
                        .with_size(sz)
                        .label(s.fmt_retention_days(days))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            let mut next = this.state.core.config();
                            next.monitor.retention_days = days;
                            let _ = this.state.core.save_config(next);
                            cx.notify();
                        }));
                    if active { btn.primary() } else { btn.outline() }
                }),
        ),
    );

    let summary_group = setting_group("settings-grp-storage", theme, m, s.storage_title)
        .child(metrics_strip)
        .child(span_row)
        .child(path_row)
        .child(Separator::horizontal())
        .child(retention_row)
        .child(Separator::horizontal())
        .child(
            h_flex()
                .flex_wrap()
                .gap_2()
                .child(
                    Button::new("storage-flush")
                        .with_size(sz)
                        .outline()
                        .icon(Icon::new(IconName::RefreshCw))
                        .label(s.storage_flush)
                        .on_click(cx.listener(|this, _, _, cx| {
                            let state = this.state.clone();
                            cx.spawn(async move |this, cx| {
                                let res = cx
                                    .background_executor()
                                    .spawn(async move { state.collector.flush_all_buckets() })
                                    .await;
                                let _ = this.update(cx, |app, cx| {
                                    let s = i18n::strings(app.state.locale());
                                    match res {
                                        Ok(()) => app.state.notify_ok(s.toast_flushed_buffer),
                                        Err(e) => app.state.notify_err(e.to_string()),
                                    }
                                    app.request_storage_stats_refresh(cx);
                                    app.request_overview_refresh(true, app.last_is_compact, cx);
                                    cx.notify();
                                });
                            })
                            .detach();
                        })),
                )
                .child(
                    Button::new("storage-vacuum")
                        .with_size(sz)
                        .outline()
                        .icon(Icon::new(IconName::Sparkles))
                        .label(s.storage_vacuum)
                        .on_click(cx.listener(|this, _, _, cx| {
                            let state = this.state.clone();
                            cx.spawn(async move |this, cx| {
                                let res = cx
                                    .background_executor()
                                    .spawn(async move { state.storage.vacuum() })
                                    .await;
                                let _ = this.update(cx, |app, cx| {
                                    let s = i18n::strings(app.state.locale());
                                    match res {
                                        Ok((before, after)) => {
                                            app.state.notify_ok(s.fmt_vacuum_done(
                                                &format_bytes(before as i64),
                                                &format_bytes(after as i64),
                                            ))
                                        }
                                        Err(e) => app.state.notify_err(e.to_string()),
                                    }
                                    app.request_storage_stats_refresh(cx);
                                    cx.notify();
                                });
                            })
                            .detach();
                        })),
                ),
        );

    let scope_id = app.storage_cleanup_backend_id;
    let scope_name = scope_id
        .and_then(|bid| app.backends_cache.iter().find(|b| b.id == bid))
        .map(|b| b.name.clone())
        .unwrap_or_else(|| s.all_backends.to_string());
    let danger_col = theme.colors.danger;

    let has_selected_range =
        date_time_to_ms_range(app.storage_date_picker.read(cx).date_time()).is_some();
    let range_picker = DatePicker::new(&app.storage_date_picker)
        .with_size(sz)
        .cleanable(true)
        .placeholder(s.storage_range_placeholder);
    let clear_range_scope = scope_name.clone();
    let clear_range_btn = Button::new("storage-clear-range")
        .with_size(sz)
        .danger()
        .disabled(!has_selected_range)
        .icon(Icon::new(IconName::Trash))
        .label(s.storage_clear_range)
        .on_click(cx.listener(move |this, _, window, cx| {
            let dt = this.storage_date_picker.read(cx).date_time();
            let Some((s_ms, e_ms)) = date_time_to_ms_range(dt) else {
                this.state.notify_err(s.storage_range_required);
                cx.notify();
                return;
            };
            let range_text = dt
                .format("%Y-%m-%d")
                .map(|v| v.to_string())
                .unwrap_or_default();
            let desc = format!(
                "{} {} ({})",
                s.confirm_clear_range_desc, range_text, clear_range_scope
            );
            let app_entity = cx.entity().clone();
            open_cleanup_confirm(
                window,
                cx,
                app_entity,
                danger_col,
                s.confirm_clear_range_title,
                desc,
                s.storage_clear_range,
                s.cancel,
                Some(s_ms),
                Some(e_ms),
                None,
            );
        }));

    let range_inputs: AnyElement = if is_compact {
        v_flex()
            .gap_2()
            .child(range_picker)
            .child(h_flex().justify_end().child(clear_range_btn))
            .into_any_element()
    } else {
        h_flex()
            .gap_2()
            .items_center()
            .child(div().flex_1().min_w_0().child(range_picker))
            .child(clear_range_btn)
            .into_any_element()
    };

    let clear_all_btn = {
        let scope_label = scope_name.clone();
        Button::new("storage-clear")
            .with_size(sz)
            .danger()
            .icon(Icon::new(IconName::Trash))
            .label(s.storage_clear_all)
            .on_click(cx.listener(move |_, _, window, cx| {
                let app_entity = cx.entity().clone();
                let desc = format!("{} ({})", s.confirm_clear_all_desc, scope_label);
                open_cleanup_confirm(
                    window,
                    cx,
                    app_entity,
                    danger_col,
                    s.confirm_clear_all_title,
                    desc,
                    s.storage_clear_all,
                    s.cancel,
                    None,
                    None,
                    None,
                );
            }))
    };

    let scope_row = (app.backends_cache.len() > 1).then(|| {
        let mut btns = h_flex().flex_wrap().items_center().gap_1p5().child(
            option_button(
                "storage-scope-all",
                s.all_backends,
                scope_id.is_none(),
                sz,
                None,
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.storage_cleanup_backend_id = None;
                cx.notify();
            })),
        );
        for b in &app.backends_cache {
            let bid = b.id;
            let active = scope_id == Some(bid);
            let btn = Button::new(("storage-scope-b", bid as usize))
                .with_size(sz)
                .label(b.name.clone())
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.storage_cleanup_backend_id = Some(bid);
                    cx.notify();
                }));
            btns = btns.child(if active { btn.primary() } else { btn.outline() });
        }
        setting_row(theme, s.storage_cleanup_scope, None, btns)
    });

    let mut range_group = setting_group("settings-grp-cleanup", theme, m, s.storage_cleanup_title);
    if let Some(row) = scope_row {
        range_group = range_group.child(row).child(Separator::horizontal());
    }
    let range_group = range_group
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_2()
                .child(
                    h_flex().flex_wrap().gap_2().children(
                        [
                            (7i64, s.storage_older_7d),
                            (30, s.storage_older_30d),
                            (90, s.storage_older_90d),
                        ]
                        .into_iter()
                        .enumerate()
                        .map(|(idx, (days, lbl))| {
                            let scope_label = scope_name.clone();
                            Button::new(("storage-older", idx))
                                .with_size(sz)
                                .outline()
                                .label(lbl)
                                .on_click(cx.listener(move |_, _, window, cx| {
                                    let cutoff = chrono::Utc::now().timestamp_millis()
                                        - days * DAILY_BUCKET_MS;
                                    let app_entity = cx.entity().clone();
                                    let desc = format!(
                                        "{} {} ({})",
                                        s.confirm_clear_range_desc, lbl, scope_label
                                    );
                                    open_cleanup_confirm(
                                        window,
                                        cx,
                                        app_entity,
                                        danger_col,
                                        s.confirm_clear_range_title,
                                        desc,
                                        lbl,
                                        s.cancel,
                                        None,
                                        Some(cutoff),
                                        Some(days),
                                    );
                                }))
                        }),
                    ),
                )
                .child(clear_all_btn),
        )
        .child(Separator::horizontal())
        .child(range_inputs);

    v_flex()
        .gap(m.section_gap)
        .child(summary_group)
        .child(range_group)
        .into_any_element()
}

#[allow(clippy::too_many_arguments)]
fn open_cleanup_confirm(
    window: &mut Window,
    cx: &mut App,
    app_entity: Entity<MiPulseApp>,
    danger_col: Hsla,
    title: &'static str,
    desc: String,
    ok_label: &'static str,
    cancel_label: &'static str,
    start_ms: Option<i64>,
    end_ms: Option<i64>,
    days_toast: Option<i64>,
) {
    window.open_alert_dialog(cx, move |alert, _, _| {
        let entity_ok = app_entity.clone();
        alert
            .confirm()
            .centered()
            .icon(lucide(IconName::TriangleAlert, 18.0, danger_col))
            .title(title)
            .description(desc.clone())
            .ok_text(ok_label)
            .ok_variant(ButtonVariant::Danger)
            .cancel_text(cancel_label)
            .on_ok(move |_, _, cx| {
                entity_ok.update(cx, |this, cx| {
                    let state = this.state.clone();
                    let target_bid = this.storage_cleanup_backend_id;
                    cx.spawn(async move |this, cx| {
                        let res = cx
                            .background_executor()
                            .spawn(async move {
                                if start_ms.is_none() && end_ms.is_none() {
                                    state.collector.clear_buffer(target_bid);
                                    state.storage.clear_traffic(target_bid).map(|()| None)
                                } else {
                                    state
                                        .collector
                                        .clear_buffer_range(target_bid, start_ms, end_ms);
                                    state
                                        .storage
                                        .clear_traffic_range(target_bid, start_ms, end_ms)
                                        .map(Some)
                                }
                            })
                            .await;
                        let _ = this.update(cx, |app, cx| {
                            let s = i18n::strings(app.state.locale());
                            match res {
                                Ok(None) => app.state.notify_ok(s.toast_cleared_all_traffic),
                                Ok(Some((d_det, d_sum))) => {
                                    let msg = if let Some(d) = days_toast {
                                        s.fmt_deleted_older_rows(d_det, d_sum, d)
                                    } else {
                                        s.fmt_deleted_range_rows(d_det, d_sum)
                                    };
                                    app.state.notify_ok(msg);
                                }
                                Err(e) => app.state.notify_err(e.to_string()),
                            }
                            app.state.collector.bump_data_version();
                            app.request_storage_stats_refresh(cx);
                            app.request_overview_refresh(true, app.last_is_compact, cx);
                            cx.notify();
                        });
                    })
                    .detach();
                });
                true
            })
    });
}

#[inline(never)]
fn render_about_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let logo = app.state.icons.logo();
    let state_for_link = app.state.clone();
    let sz = m.control_size;
    let cfg = app.state.core.config();
    let update_snap = app.state.updater.snapshot();
    let is_busy = app.state.updater.is_busy();

    let info_list = DescriptionList::horizontal()
        .with_size(sz)
        .columns(if is_compact { 1 } else { 2 })
        .label_width(px(96.0))
        .item(s.about_version, format!("v{APP_VERSION}"), 1)
        .item(s.about_license, "AGPL-3.0-only", 1)
        .item(s.about_tech_stack, "Rust · GPUI Kit · Tokio · SQLite", 2);

    let about_card = card_surface(theme)
        .p(m.card_pad)
        .gap(m.section_gap)
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_3()
                .child(
                    h_flex()
                        .items_center()
                        .gap_4()
                        .min_w_0()
                        .child(
                            div()
                                .size(px(52.0))
                                .rounded(theme.radius)
                                .border_1()
                                .border_color(theme.colors.border)
                                .bg(theme.colors.muted)
                                .flex()
                                .items_center()
                                .justify_center()
                                .flex_shrink_0()
                                .child(img(ImageSource::Render(logo)).size(px(36.0))),
                        )
                        .child(
                            v_flex()
                                .min_w_0()
                                .gap_1()
                                .child(
                                    h_flex()
                                        .items_center()
                                        .gap_2()
                                        .child(page_title(theme, m, s.app_title))
                                        .child(status_tag(
                                            format!("v{APP_VERSION}"),
                                            TagVariant::Info,
                                        )),
                                )
                                .child(
                                    div()
                                        .text_xs()
                                        .text_color(theme.colors.muted_foreground)
                                        .child(s.app_subtitle),
                                ),
                        ),
                )
                .child(
                    Button::new("about-open-github")
                        .with_size(sz)
                        .primary()
                        .icon(Icon::new(IconName::ExternalLink))
                        .label(s.about_open_github)
                        .on_click(move |_, _, _| {
                            if let Err(e) = open::that(GITHUB_REPO_URL) {
                                state_for_link.notify_err(e.to_string());
                            }
                        }),
                ),
        )
        .child(Separator::horizontal())
        .child(
            div()
                .text_xs()
                .text_color(theme.colors.foreground)
                .child(s.about_description),
        )
        .child(info_list);

    let status_el: AnyElement = match &update_snap.phase {
        UpdatePhase::Idle => div()
            .text_xs()
            .text_color(theme.colors.muted_foreground)
            .child(format!("v{APP_VERSION}"))
            .into_any_element(),
        UpdatePhase::Checking => div()
            .text_xs()
            .text_color(theme.colors.muted_foreground)
            .child(s.update_checking)
            .into_any_element(),
        UpdatePhase::UpToDate => {
            status_tag(s.update_up_to_date, TagVariant::Success).into_any_element()
        }
        UpdatePhase::Available => {
            let ver = update_snap
                .release
                .as_ref()
                .map(|r| r.version.as_str())
                .unwrap_or("");
            status_tag(
                format!("{} · v{ver}", s.update_available_title),
                TagVariant::Info,
            )
            .into_any_element()
        }
        UpdatePhase::Downloading { .. } => div()
            .text_xs()
            .text_color(theme.colors.primary)
            .child(s.update_downloading)
            .into_any_element(),
        UpdatePhase::Installing => div()
            .text_xs()
            .text_color(theme.colors.primary)
            .child(s.update_installing)
            .into_any_element(),
        UpdatePhase::Error(err) => status_tag(
            format!("{}{}", s.update_failed_prefix, err),
            TagVariant::Danger,
        )
        .into_any_element(),
    };

    let release_opt = update_snap.release.clone();
    let can_self_update = release_opt.as_ref().is_some_and(|r| r.can_self_update);
    let release_html_url = release_opt.as_ref().map(|r| r.html_url.clone());

    let check_btn = Button::new("update-check-btn")
        .with_size(sz)
        .outline()
        .icon(Icon::new(IconName::RotateCw))
        .label(s.update_check_btn)
        .disabled(is_busy)
        .on_click(cx.listener(|this, _, _, cx| {
            let state = this.state.clone();
            let updater = state.updater.clone();
            let locale = state.locale();
            let handle = this.state.runtime.spawn(async move {
                let st = i18n::strings(locale);
                match updater.check_for_updates(false).await {
                    Ok(snap) => {
                        if let Some(rel) = snap.release {
                            state.notify_ok(st.fmt_update_available(&rel.version));
                        } else {
                            state.notify_ok(st.fmt_update_up_to_date(APP_VERSION));
                        }
                    }
                    Err(e) => {
                        state.notify_err(format!("{}{e}", st.update_failed_prefix));
                    }
                }
            });
            cx.spawn(async move |this, cx| {
                while !handle.is_finished() {
                    cx.background_executor()
                        .timer(Duration::from_millis(120))
                        .await;
                    let _ = this.update(cx, |_, cx| cx.notify());
                }
                let _ = this.update(cx, |_, cx| cx.notify());
            })
            .detach();
            cx.notify();
        }));

    let mut action_row = h_flex().flex_wrap().items_center().gap_2().child(check_btn);

    if update_snap.phase == UpdatePhase::Available {
        if can_self_update {
            action_row = action_row.child(
                Button::new("update-install-btn")
                    .with_size(sz)
                    .primary()
                    .icon(Icon::new(IconName::Download))
                    .label(s.update_install_btn)
                    .on_click(cx.listener(|this, _, _, cx| {
                        let state = this.state.clone();
                        let updater = state.updater.clone();
                        let collector = state.collector.clone();
                        let locale = state.locale();
                        let handle = this.state.runtime.spawn(async move {
                            if let Err(e) = updater.download_and_install(collector).await {
                                let st = i18n::strings(locale);
                                state.notify_err(format!("{}{e}", st.update_failed_prefix));
                            }
                        });
                        cx.spawn(async move |this, cx| {
                            while !handle.is_finished() {
                                cx.background_executor()
                                    .timer(Duration::from_millis(120))
                                    .await;
                                let _ = this.update(cx, |_, cx| cx.notify());
                            }
                            let _ = this.update(cx, |_, cx| cx.notify());
                        })
                        .detach();
                        cx.notify();
                    })),
            );
        }
        if let Some(url) = release_html_url {
            let state_for_rel = app.state.clone();
            action_row = action_row.child(
                Button::new("update-open-release-btn")
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::ExternalLink))
                    .label(s.update_open_release_btn)
                    .on_click(move |_, _, _| {
                        if let Err(e) = open::that(&url) {
                            state_for_rel.notify_err(e.to_string());
                        }
                    }),
            );
        }
    }

    let mut update_card = setting_group("settings-grp-update", theme, m, s.update_section_title)
        .child(setting_row(
            theme,
            s.update_auto_check,
            Some(s.update_auto_check_desc.into()),
            Switch::new("pref-auto-check-updates")
                .with_size(sz)
                .checked(cfg.ui.auto_check_updates)
                .on_click(cx.listener(|this, checked, _, cx| {
                    let mut next = this.state.core.config();
                    next.ui.auto_check_updates = *checked;
                    let _ = this.state.core.save_config(next);
                    cx.notify();
                })),
        ))
        .child(Separator::horizontal())
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_3()
                .child(status_el)
                .child(action_row),
        );

    if let UpdatePhase::Downloading { downloaded, total } = update_snap.phase {
        let ratio = match total {
            Some(t) if t > 0 => (downloaded as f32 / t as f32).clamp(0.0, 1.0),
            _ => 0.15,
        };
        let progress_label = match total {
            Some(t) if t > 0 => format!(
                "{} / {}",
                format_bytes(downloaded as i64),
                format_bytes(t as i64)
            ),
            _ => format_bytes(downloaded as i64),
        };
        update_card = update_card.child(
            v_flex()
                .w_full()
                .gap_1p5()
                .child(
                    div()
                        .text_xs()
                        .text_color(theme.colors.muted_foreground)
                        .child(progress_label),
                )
                .child(progress_bar(theme, ratio, theme.colors.primary, 6.0)),
        );
    }

    if update_snap.phase == UpdatePhase::Available
        && let Some(rel) = release_opt
    {
        if !rel.can_self_update {
            update_card = update_card.child(
                div()
                    .text_xs()
                    .text_color(theme.colors.muted_foreground)
                    .child(s.update_manual_hint),
            );
        }
        let preview = truncate_release_notes(&rel.notes);
        if !preview.is_empty() {
            update_card = update_card.child(
                subtle_surface(theme).p_2p5().child(
                    div()
                        .text_xs()
                        .text_color(theme.colors.foreground)
                        .child(preview),
                ),
            );
        }
    }

    v_flex()
        .w_full()
        .gap(m.section_gap)
        .child(about_card)
        .child(update_card)
        .into_any_element()
}

fn truncate_release_notes(notes: &str) -> String {
    let lines: Vec<&str> = notes
        .lines()
        .map(str::trim_end)
        .filter(|l| !l.trim().is_empty())
        .take(10)
        .collect();
    let joined = lines.join("\n");
    if joined.chars().count() > 600 {
        let clipped: String = joined.chars().take(600).collect();
        format!("{clipped}...")
    } else {
        joined
    }
}

impl MiPulseApp {
    pub fn apply_autostart(&mut self, level: AutostartLevel, cx: &mut Context<Self>) {
        let s = i18n::strings(self.state.locale());
        let delay = self.autostart_delay_seconds;
        let status = AutostartStatus {
            level,
            delay_seconds: delay,
            has_launch_arg: level != AutostartLevel::Off,
        };
        match self.state.core.set_autostart(status) {
            Ok(()) => self.state.notify_ok(s.fmt_autostart_updated(level, delay)),
            Err(e) => self.state.notify_err(e.to_string()),
        }
        cx.notify();
    }
}
