use crate::config::{
    APP_VERSION, AppConfig, LanguageSetting, RadiusPreset, ThemePreset, ThemeSetting,
};
use crate::core_manager::CoreSnapshot;
use crate::format::format_bytes;
use crate::i18n;
use crate::platform::{AutostartLevel, AutostartStatus};
use crate::storage::{BackendRecord, DAILY_BUCKET_MS, StorageStats};
use crate::theme::{parse_hex_color, preset_spec};
use crate::ui::components::{Palette, card_surface, icon_tab, lucide, section_header, status_pill};
use crate::ui::{MiPulseApp, SettingsTab, date_time_to_ms_range};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariant, ButtonVariants};
use gpui_kit::component::color_picker::ColorPicker;
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::input::Input;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::select::Select;
use gpui_kit::component::slider::Slider;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tab::{Tab, TabBar};
use gpui_kit::component::{ActiveTheme, Icon, Sizable, WindowExt, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

const GITHUB_REPO_URL: &str = "https://github.com/tom2almighty/mipulse";

#[inline(never)]
pub fn render_settings(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    let locale = app.state.locale();
    let s = i18n::strings(locale);
    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let p = Palette::from_theme(&theme, &cfg.ui);
    let snap = app.state.core.snapshot();
    let backends = app.state.storage.list_backends().unwrap_or_default();
    let db_stats = app.state.storage.storage_stats().unwrap_or_default();

    let tab_idx = match app.settings_tab {
        SettingsTab::General => 0,
        SettingsTab::Appearance => 1,
        SettingsTab::Backends => 2,
        SettingsTab::Storage => 3,
        SettingsTab::About => 4,
    };

    let tab_bar = TabBar::new("settings-inner-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(icon_tab(
            IconName::SlidersHorizontal,
            s.settings_tab_general,
        ))
        .child(icon_tab(IconName::Palette, s.settings_tab_appearance))
        .child(icon_tab(IconName::Server, s.settings_tab_backends))
        .child(icon_tab(IconName::Database, s.settings_tab_storage))
        .child(icon_tab(IconName::Info, s.settings_tab_about))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.settings_tab = match *idx {
                0 => SettingsTab::General,
                1 => SettingsTab::Appearance,
                2 => SettingsTab::Backends,
                3 => SettingsTab::Storage,
                _ => SettingsTab::About,
            };
            cx.notify();
        }));

    let tab_body: AnyElement = match app.settings_tab {
        SettingsTab::General => v_flex()
            .gap_4()
            .child(render_autostart_card(app, &p, s, &snap, cx))
            .child(render_general_prefs_card(&p, s, &cfg, cx))
            .into_any_element(),
        SettingsTab::Appearance => render_appearance_tab(app, &p, s, locale.is_zh(), &cfg, cx),
        SettingsTab::Backends => render_backends_card(app, &p, s, backends, is_compact, cx),
        SettingsTab::Storage => render_storage_tab(app, &p, s, db_stats, is_compact, cx),
        SettingsTab::About => render_about_tab(app, &p, s),
    };

    let header: AnyElement = if is_compact {
        v_flex()
            .gap_2p5()
            .child(
                div()
                    .text_xl()
                    .font_weight(FontWeight::BOLD)
                    .child(s.settings_title),
            )
            .child(h_flex().justify_start().child(tab_bar))
            .into_any_element()
    } else {
        h_flex()
            .flex_wrap()
            .items_center()
            .justify_between()
            .gap_3()
            .child(
                div()
                    .text_xl()
                    .font_weight(FontWeight::BOLD)
                    .child(s.settings_title),
            )
            .child(tab_bar)
            .into_any_element()
    };

    let mut root = v_flex().size_full().overflow_y_scrollbar();
    root = if is_compact {
        root.px_3().pt_3().pb(px(94.0)).gap_3()
    } else {
        root.p_6().gap_5()
    };

    root.child(header).child(tab_body)
}

#[inline(never)]
fn render_autostart_card(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    snap: &CoreSnapshot,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let caps = snap.capabilities;
    let level_idx = match snap.autostart.level {
        AutostartLevel::Off => 0,
        AutostartLevel::Normal => 1,
        AutostartLevel::Admin => 2,
    };

    let mut autostart_tabs = TabBar::new("autostart-level-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(level_idx)
        .child(Tab::new().label(s.autostart_off))
        .child(Tab::new().label(s.autostart_normal));
    if caps.supports_admin_autostart {
        autostart_tabs = autostart_tabs.child(icon_tab(IconName::ShieldCheck, s.autostart_admin));
    }
    autostart_tabs = autostart_tabs.on_click(cx.listener(|this, idx: &usize, _, cx| {
        let level = match *idx {
            0 => AutostartLevel::Off,
            1 => AutostartLevel::Normal,
            _ => AutostartLevel::Admin,
        };
        this.apply_autostart(level, cx);
    }));

    card_surface(p)
        .p_5()
        .gap_3p5()
        .child(section_header(
            p,
            IconName::Power,
            p.success,
            s.autostart_title,
            Some(status_pill(p, caps.platform_name, p.muted).into_any_element()),
        ))
        .child(h_flex().justify_start().child(autostart_tabs))
        .when(caps.supports_autostart_delay, |el| {
            el.child(
                h_flex()
                    .items_center()
                    .gap_3()
                    .px_3()
                    .py_2()
                    .rounded(p.radius.md)
                    .border_1()
                    .border_color(p.border_subtle)
                    .bg(p.card_elevated)
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .flex_shrink_0()
                            .child(s.autostart_delay),
                    )
                    .child(
                        div()
                            .flex_1()
                            .min_w(px(120.0))
                            .child(Slider::new(&app.autostart_delay_slider)),
                    )
                    .child(
                        div()
                            .w(px(40.0))
                            .text_right()
                            .text_xs()
                            .font_weight(FontWeight::SEMIBOLD)
                            .text_color(p.brand)
                            .child(format!("{}s", app.autostart_delay_seconds)),
                    ),
            )
        })
        .child(
            div()
                .text_xs()
                .text_color(p.muted)
                .child(s.tun_privilege_hint(caps.platform)),
        )
        .into_any_element()
}

#[inline(never)]
fn render_general_prefs_card(
    p: &Palette,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let lang_idx = match cfg.ui.language {
        LanguageSetting::Auto => 0,
        LanguageSetting::ZhCn => 1,
        LanguageSetting::EnUs => 2,
    };
    let lang_tabs = TabBar::new("pref-lang-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(lang_idx)
        .child(Tab::new().label("Auto"))
        .child(Tab::new().label("简体中文"))
        .child(Tab::new().label("English"))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            let lang = match *idx {
                1 => LanguageSetting::ZhCn,
                2 => LanguageSetting::EnUs,
                _ => LanguageSetting::Auto,
            };
            let mut next = this.state.core.config();
            next.ui.language = lang;
            let _ = this.state.core.save_config(next);
            i18n::sync_gpui_locale(i18n::Locale::resolve(lang));
            cx.notify();
        }));

    card_surface(p)
        .p_5()
        .gap_4()
        .child(section_header(
            p,
            IconName::SlidersHorizontal,
            p.info,
            s.prefs_title,
            None,
        ))
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_2()
                .child(
                    div()
                        .text_xs()
                        .font_weight(FontWeight::MEDIUM)
                        .child(s.pref_language),
                )
                .child(lang_tabs),
        )
        .child(
            v_flex()
                .pt_2()
                .border_t_1()
                .border_color(p.border_subtle)
                .gap_3()
                .child(
                    Switch::new("pref-filter-direct")
                        .checked(cfg.monitor.filter_direct_traffic)
                        .label(s.pref_filter_direct)
                        .on_click(cx.listener(|this, checked, _, cx| {
                            let mut next = this.state.core.config();
                            next.monitor.filter_direct_traffic = *checked;
                            let _ = this.state.core.save_config(next);
                            cx.notify();
                        })),
                )
                .child(
                    Switch::new("pref-domain-group")
                        .checked(cfg.monitor.domain_grouping_enabled)
                        .label(s.pref_domain_grouping)
                        .on_click(cx.listener(|this, checked, _, cx| {
                            let mut next = this.state.core.config();
                            next.monitor.domain_grouping_enabled = *checked;
                            let _ = this.state.core.save_config(next);
                            cx.notify();
                        })),
                )
                .child(
                    Switch::new("pref-close-tray")
                        .checked(cfg.ui.close_to_tray)
                        .label(s.pref_close_to_tray)
                        .on_click(cx.listener(|this, checked, _, cx| {
                            let mut next = this.state.core.config();
                            next.ui.close_to_tray = *checked;
                            let _ = this.state.core.save_config(next);
                            cx.set_quit_mode(if *checked {
                                QuitMode::Explicit
                            } else {
                                QuitMode::LastWindowClosed
                            });
                            cx.notify();
                        })),
                ),
        )
        .into_any_element()
}

#[inline(never)]
fn render_appearance_tab(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    is_zh: bool,
    cfg: &AppConfig,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let mode_idx = match cfg.ui.theme {
        ThemeSetting::System => 0,
        ThemeSetting::Light => 1,
        ThemeSetting::Dark => 2,
    };
    let mode_tabs = TabBar::new("pref-theme-mode-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(mode_idx)
        .child(icon_tab(IconName::Monitor, s.theme_system))
        .child(icon_tab(IconName::Sun, s.theme_light))
        .child(icon_tab(IconName::Moon, s.theme_dark))
        .on_click(cx.listener(|this, idx: &usize, window, cx| {
            let setting = match *idx {
                1 => ThemeSetting::Light,
                2 => ThemeSetting::Dark,
                _ => ThemeSetting::System,
            };
            this.apply_theme_setting(setting, window, cx);
        }));

    let custom_swatch = parse_hex_color(&cfg.ui.custom_primary_hex).unwrap_or(p.brand);
    let custom_theme_active = cfg.ui.theme_preset == ThemePreset::Custom;

    let preset_cards = h_flex()
        .flex_wrap()
        .gap_2()
        .children(ThemePreset::BUILTIN.into_iter().map(|preset| {
            let spec = preset_spec(preset);
            let active = cfg.ui.theme_preset == preset;
            let label = if is_zh { spec.label_zh } else { spec.label_en };
            h_flex()
                .id(("theme-preset", preset as usize))
                .h(px(36.0))
                .px_3()
                .gap_2()
                .items_center()
                .rounded(p.radius.md)
                .border_1()
                .border_color(if active { p.brand } else { p.border_subtle })
                .bg(if active {
                    p.brand_soft
                } else {
                    p.card_elevated
                })
                .cursor_pointer()
                .hover(|st| st.bg(if active { p.brand_soft } else { p.hover }))
                .on_click(cx.listener(move |this, _, window, cx| {
                    this.apply_theme_preset(preset, window, cx);
                }))
                .child(div().size(px(12.0)).rounded(p.radius.dot).bg(spec.swatch))
                .child(
                    div()
                        .text_xs()
                        .font_weight(if active {
                            FontWeight::SEMIBOLD
                        } else {
                            FontWeight::MEDIUM
                        })
                        .text_color(if active { p.brand } else { p.foreground })
                        .child(label),
                )
        }))
        .child(
            h_flex()
                .id("theme-preset-custom")
                .h(px(36.0))
                .px_3()
                .gap_2()
                .items_center()
                .rounded(p.radius.md)
                .border_1()
                .border_color(if custom_theme_active {
                    p.brand
                } else {
                    p.border_subtle
                })
                .bg(if custom_theme_active {
                    p.brand_soft
                } else {
                    p.card_elevated
                })
                .cursor_pointer()
                .hover(|st| {
                    st.bg(if custom_theme_active {
                        p.brand_soft
                    } else {
                        p.hover
                    })
                })
                .on_click(cx.listener(|this, _, window, cx| {
                    this.apply_theme_preset(ThemePreset::Custom, window, cx);
                }))
                .child(div().size(px(12.0)).rounded(p.radius.dot).bg(custom_swatch))
                .child(
                    div()
                        .text_xs()
                        .font_weight(if custom_theme_active {
                            FontWeight::SEMIBOLD
                        } else {
                            FontWeight::MEDIUM
                        })
                        .text_color(if custom_theme_active {
                            p.brand
                        } else {
                            p.foreground
                        })
                        .child(s.theme_custom),
                ),
        );

    let radius_idx = match cfg.ui.radius_preset {
        RadiusPreset::Sharp => 0,
        RadiusPreset::Compact => 1,
        RadiusPreset::Default => 2,
        RadiusPreset::Rounded => 3,
        RadiusPreset::Custom => 4,
    };
    let radius_tabs = TabBar::new("pref-radius-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(radius_idx)
        .child(Tab::new().label(s.radius_sharp))
        .child(Tab::new().label(s.radius_compact))
        .child(Tab::new().label(s.radius_default))
        .child(Tab::new().label(s.radius_rounded))
        .child(Tab::new().label(s.radius_custom))
        .on_click(cx.listener(|this, idx: &usize, window, cx| {
            let rp = match *idx {
                0 => RadiusPreset::Sharp,
                1 => RadiusPreset::Compact,
                2 => RadiusPreset::Default,
                3 => RadiusPreset::Rounded,
                _ => RadiusPreset::Custom,
            };
            this.apply_radius_preset(rp, window, cx);
        }));

    let theme_card = card_surface(p)
        .p_5()
        .gap_4()
        .child(section_header(
            p,
            IconName::Palette,
            p.brand,
            s.pref_theme_preset,
            None,
        ))
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_2()
                .child(
                    div()
                        .text_xs()
                        .font_weight(FontWeight::MEDIUM)
                        .child(s.pref_theme),
                )
                .child(mode_tabs),
        )
        .child(preset_cards)
        .when(custom_theme_active, |el| {
            el.child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .gap_3()
                    .px_3()
                    .py_2p5()
                    .rounded(p.radius.md)
                    .border_1()
                    .border_color(p.border_subtle)
                    .bg(p.card_elevated)
                    .child(
                        h_flex()
                            .items_center()
                            .gap_2()
                            .child(
                                div()
                                    .text_xs()
                                    .font_weight(FontWeight::MEDIUM)
                                    .child(s.theme_custom_color),
                            )
                            .child(status_pill(
                                p,
                                cfg.ui.custom_primary_hex.clone(),
                                custom_swatch,
                            )),
                    )
                    .child(ColorPicker::new(&app.custom_color_picker).small()),
            )
        })
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_2()
                .pt_2()
                .border_t_1()
                .border_color(p.border_subtle)
                .child(
                    div()
                        .text_xs()
                        .font_weight(FontWeight::MEDIUM)
                        .child(s.pref_radius),
                )
                .child(radius_tabs),
        )
        .when(cfg.ui.radius_preset == RadiusPreset::Custom, |el| {
            el.child(
                h_flex()
                    .items_center()
                    .gap_3()
                    .px_3()
                    .py_2p5()
                    .rounded(p.radius.md)
                    .border_1()
                    .border_color(p.border_subtle)
                    .bg(p.card_elevated)
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .flex_shrink_0()
                            .child(s.radius_custom_label),
                    )
                    .child(
                        div()
                            .flex_1()
                            .min_w(px(120.0))
                            .child(Slider::new(&app.custom_radius_slider)),
                    )
                    .child(
                        div()
                            .w(px(42.0))
                            .text_right()
                            .text_xs()
                            .font_weight(FontWeight::SEMIBOLD)
                            .text_color(p.brand)
                            .child(format!("{}px", cfg.ui.custom_radius_px)),
                    ),
            )
        })
        .child(
            Switch::new("pref-shadow")
                .checked(cfg.ui.shadow_enabled)
                .label(s.pref_shadow)
                .on_click(cx.listener(|this, checked, window, cx| {
                    this.apply_shadow_enabled(*checked, window, cx);
                })),
        );

    let active_font_label = if cfg.ui.font_family.trim().is_empty() {
        s.font_system_default.to_string()
    } else {
        cfg.ui.font_family.clone()
    };

    let font_card = card_surface(p)
        .p_5()
        .gap_3()
        .child(section_header(
            p,
            IconName::Type,
            p.info,
            s.pref_font,
            Some(status_pill(p, active_font_label, p.info).into_any_element()),
        ))
        .child(
            h_flex()
                .gap_2()
                .items_center()
                .child(
                    div().flex_1().min_w_0().child(
                        Select::new(&app.font_select)
                            .small()
                            .cleanable(true)
                            .placeholder(s.font_select_placeholder)
                            .search_placeholder(s.font_search_placeholder),
                    ),
                )
                .child(
                    Button::new("font-reset-default")
                        .small()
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
        );

    v_flex()
        .gap_4()
        .child(theme_card)
        .child(font_card)
        .into_any_element()
}

#[inline(never)]
fn render_backends_card(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    backends: Vec<BackendRecord>,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let name_in = Input::new(&app.backend_name_input);
    let url_in = Input::new(&app.backend_url_input);
    let secret_in = Input::new(&app.backend_secret_input);
    let add_btn = Button::new("add-backend-btn")
        .small()
        .primary()
        .icon(Icon::new(IconName::Plus))
        .label(s.add)
        .on_click(cx.listener(|this, _, window, cx| {
            let name = this.backend_name_input.read(cx).value().to_string();
            let url = this.backend_url_input.read(cx).value().to_string();
            let secret = this.backend_secret_input.read(cx).value().to_string();
            match this
                .state
                .storage
                .create_backend(&name, &url, &secret, true)
            {
                Ok(_) => {
                    let _ = this.state.collector.reload_backends();
                    this.state.notify_ok("Added remote Mihomo backend");
                    this.backend_name_input
                        .update(cx, |st, cx| st.set_value("", window, cx));
                    this.backend_url_input
                        .update(cx, |st, cx| st.set_value("", window, cx));
                    this.backend_secret_input
                        .update(cx, |st, cx| st.set_value("", window, cx));
                }
                Err(e) => this.state.notify_err(e.to_string()),
            }
            cx.notify();
        }));

    let add_backend_form: AnyElement = if is_compact {
        v_flex()
            .gap_2()
            .child(name_in)
            .child(url_in)
            .child(secret_in)
            .child(h_flex().justify_end().child(add_btn))
            .into_any_element()
    } else {
        h_flex()
            .gap_2()
            .items_center()
            .child(div().w(px(140.0)).child(name_in))
            .child(div().flex_1().min_w_0().child(url_in))
            .child(div().w(px(150.0)).child(secret_in))
            .child(add_btn)
            .into_any_element()
    };

    card_surface(p)
        .p_5()
        .gap_3()
        .child(section_header(
            p,
            IconName::Server,
            p.info,
            s.backends_title,
            None,
        ))
        .child(v_flex().gap_2().children(backends.into_iter().map(|b| {
            let bid = b.id;
            h_flex()
                .items_center()
                .justify_between()
                .gap_2()
                .p_3()
                .rounded(p.radius.md)
                .border_1()
                .border_color(p.border_subtle)
                .bg(p.card_elevated)
                .child(
                    v_flex()
                        .flex_1()
                        .min_w_0()
                        .gap_0p5()
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2()
                                .child(
                                    div()
                                        .text_xs()
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .truncate()
                                        .child(b.name),
                                )
                                .when(b.is_managed, |el| {
                                    el.child(status_pill(p, s.managed_core_badge, p.success))
                                }),
                        )
                        .child(div().text_xs().text_color(p.muted).truncate().child(b.url)),
                )
                .when(!b.is_managed, |el| {
                    el.child(
                        Button::new(("del-backend", bid as usize))
                            .small()
                            .ghost()
                            .icon(Icon::new(IconName::Trash))
                            .tooltip(s.delete)
                            .on_click(cx.listener(move |this, _, _, cx| {
                                let _ = this.state.storage.delete_backend(bid);
                                let _ = this.state.collector.reload_backends();
                                if this.selected_backend_id == Some(bid) {
                                    this.selected_backend_id = None;
                                }
                                cx.notify();
                            })),
                    )
                })
        })))
        .child(
            div()
                .pt_2()
                .border_t_1()
                .border_color(p.border_subtle)
                .child(add_backend_form),
        )
        .into_any_element()
}

#[inline(never)]
fn render_storage_tab(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    db_stats: StorageStats,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let summary_card = card_surface(p)
        .p_5()
        .gap_4()
        .child(section_header(
            p,
            IconName::Database,
            p.warning,
            s.storage_title,
            None,
        ))
        .child(
            h_flex()
                .flex_wrap()
                .gap_3()
                .child(stat_chip(
                    p,
                    s.storage_db_size,
                    format!(
                        "{} (WAL {})",
                        format_bytes(db_stats.db_size_bytes as i64),
                        format_bytes(db_stats.wal_size_bytes as i64)
                    ),
                ))
                .child(stat_chip(
                    p,
                    s.storage_detail_rows,
                    db_stats.detail_row_count.to_string(),
                ))
                .child(stat_chip(
                    p,
                    s.storage_summary_rows,
                    db_stats.summary_row_count.to_string(),
                )),
        )
        .child(
            h_flex()
                .flex_wrap()
                .gap_2()
                .child(
                    Button::new("storage-flush")
                        .small()
                        .outline()
                        .icon(Icon::new(IconName::RefreshCw))
                        .label(s.storage_flush)
                        .on_click(cx.listener(|this, _, _, cx| {
                            match this.state.collector.flush_all_buckets() {
                                Ok(()) => this.state.notify_ok("Flushed traffic buffer to SQLite"),
                                Err(e) => this.state.notify_err(e.to_string()),
                            }
                            cx.notify();
                        })),
                )
                .child(
                    Button::new("storage-vacuum")
                        .small()
                        .outline()
                        .icon(Icon::new(IconName::Sparkles))
                        .label(s.storage_vacuum)
                        .on_click(cx.listener(|this, _, _, cx| {
                            match this.state.storage.vacuum() {
                                Ok((before, after)) => this.state.notify_ok(format!(
                                    "VACUUM done: {} → {}",
                                    format_bytes(before as i64),
                                    format_bytes(after as i64)
                                )),
                                Err(e) => this.state.notify_err(e.to_string()),
                            }
                            cx.notify();
                        })),
                )
                .child({
                    let danger_col = p.danger;
                    Button::new("storage-clear")
                        .small()
                        .danger()
                        .icon(Icon::new(IconName::Trash))
                        .label(s.storage_clear_all)
                        .on_click(cx.listener(move |_, _, window, cx| {
                            let app_entity = cx.entity().clone();
                            window.open_alert_dialog(cx, move |alert, _, _| {
                                let entity_ok = app_entity.clone();
                                alert
                                    .confirm()
                                    .centered()
                                    .icon(lucide(IconName::TriangleAlert, 18.0, danger_col))
                                    .title(s.confirm_clear_all_title)
                                    .description(s.confirm_clear_all_desc)
                                    .ok_text(s.storage_clear_all)
                                    .ok_variant(ButtonVariant::Danger)
                                    .cancel_text(s.cancel)
                                    .on_ok(move |_, _, cx| {
                                        entity_ok.update(cx, |this, cx| {
                                            match this.state.storage.clear_traffic(None) {
                                                Ok(()) => this
                                                    .state
                                                    .notify_ok("Cleared all recorded traffic data"),
                                                Err(e) => this.state.notify_err(e.to_string()),
                                            }
                                            cx.notify();
                                        });
                                        true
                                    })
                            });
                        }))
                }),
        );

    let range_required_msg = s.storage_range_required;
    let danger_col = p.danger;
    let range_picker = DatePicker::new(&app.storage_date_picker)
        .small()
        .cleanable(true)
        .placeholder(s.storage_range_placeholder);
    let clear_range_btn = Button::new("storage-clear-range")
        .small()
        .danger()
        .icon(Icon::new(IconName::Trash))
        .label(s.storage_clear_range)
        .on_click(cx.listener(move |this, _, window, cx| {
            let dt = this.storage_date_picker.read(cx).date_time();
            let Some((s_ms, e_ms)) = date_time_to_ms_range(dt) else {
                this.state.notify_err(range_required_msg);
                cx.notify();
                return;
            };
            let range_text = dt
                .format("%Y-%m-%d")
                .map(|v| v.to_string())
                .unwrap_or_default();
            let desc = format!("{} {range_text}", s.confirm_clear_range_desc);
            let app_entity = cx.entity().clone();
            window.open_alert_dialog(cx, move |alert, _, _| {
                let entity_ok = app_entity.clone();
                alert
                    .confirm()
                    .centered()
                    .icon(lucide(IconName::TriangleAlert, 18.0, danger_col))
                    .title(s.confirm_clear_range_title)
                    .description(desc.clone())
                    .ok_text(s.storage_clear_range)
                    .ok_variant(ButtonVariant::Danger)
                    .cancel_text(s.cancel)
                    .on_ok(move |_, _, cx| {
                        entity_ok.update(cx, |this, cx| {
                            match this.state.storage.clear_traffic_range(
                                None,
                                Some(s_ms),
                                Some(e_ms),
                            ) {
                                Ok((d_det, d_sum)) => this.state.notify_ok(format!(
                                    "Deleted {d_det} detail rows & {d_sum} daily rows"
                                )),
                                Err(e) => this.state.notify_err(e.to_string()),
                            }
                            cx.notify();
                        });
                        true
                    })
            });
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

    let range_card = card_surface(p)
        .p_5()
        .gap_3p5()
        .child(section_header(
            p,
            IconName::Calendar,
            p.danger,
            s.storage_range_title,
            None,
        ))
        .child(
            h_flex()
                .flex_wrap()
                .gap_2()
                .children(
                    [
                        (7i64, s.storage_older_7d),
                        (30, s.storage_older_30d),
                        (90, s.storage_older_90d),
                    ]
                    .into_iter()
                    .enumerate()
                    .map(|(idx, (days, lbl))| {
                        Button::new(("storage-older", idx))
                            .small()
                            .outline()
                            .label(lbl)
                            .on_click(cx.listener(move |this, _, _, cx| {
                                let cutoff =
                                    chrono::Utc::now().timestamp_millis() - days * DAILY_BUCKET_MS;
                                match this
                                    .state
                                    .storage
                                    .clear_traffic_range(None, None, Some(cutoff))
                                {
                                    Ok((d_det, d_sum)) => this.state.notify_ok(format!(
                                        "Deleted {d_det} detail rows & {d_sum} daily rows older than {days}d"
                                    )),
                                    Err(e) => this.state.notify_err(e.to_string()),
                                }
                                cx.notify();
                            }))
                    }),
                ),
        )
        .child(range_inputs);

    v_flex()
        .gap_4()
        .child(summary_card)
        .child(range_card)
        .into_any_element()
}

#[inline(never)]
fn render_about_tab(app: &MiPulseApp, p: &Palette, s: &'static i18n::Strings) -> AnyElement {
    let logo = app.state.icons.logo();
    let state_for_link = app.state.clone();

    card_surface(p)
        .p_6()
        .gap_5()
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
                                .size(px(56.0))
                                .rounded(p.radius.lg)
                                .border_1()
                                .border_color(p.border_subtle)
                                .bg(p.card_elevated)
                                .flex()
                                .items_center()
                                .justify_center()
                                .flex_shrink_0()
                                .child(img(ImageSource::Render(logo)).size(px(38.0))),
                        )
                        .child(
                            v_flex()
                                .min_w_0()
                                .gap_1()
                                .child(
                                    h_flex()
                                        .items_center()
                                        .gap_2()
                                        .child(
                                            div()
                                                .text_xl()
                                                .font_weight(FontWeight::BOLD)
                                                .child(s.app_title),
                                        )
                                        .child(status_pill(p, format!("v{APP_VERSION}"), p.info)),
                                )
                                .child(div().text_xs().text_color(p.muted).child(s.app_subtitle)),
                        ),
                )
                .child(
                    Button::new("about-open-github")
                        .small()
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
        .child(
            div()
                .text_xs()
                .text_color(p.foreground)
                .child(s.about_description),
        )
        .child(
            h_flex()
                .flex_wrap()
                .gap_3()
                .child(stat_chip(p, s.about_version, format!("v{APP_VERSION}")))
                .child(stat_chip(p, s.about_license, "AGPL-3.0-only".into())),
        )
        .into_any_element()
}

fn stat_chip(p: &Palette, label: &str, value: String) -> Div {
    v_flex()
        .px_3()
        .py_2()
        .rounded(p.radius.md)
        .border_1()
        .border_color(p.border_subtle)
        .bg(p.card_elevated)
        .gap_0p5()
        .child(div().text_xs().text_color(p.muted).child(label.to_string()))
        .child(
            div()
                .text_sm()
                .font_weight(FontWeight::SEMIBOLD)
                .text_color(p.foreground)
                .child(value),
        )
}

impl MiPulseApp {
    pub fn apply_autostart(&mut self, level: AutostartLevel, cx: &mut Context<Self>) {
        let delay = self.autostart_delay_seconds;
        let status = AutostartStatus {
            level,
            delay_seconds: delay,
        };
        match self.state.core.set_autostart(status) {
            Ok(()) => {
                self.state
                    .notify_ok(format!("Autostart set to {} ({}s)", level.as_str(), delay))
            }
            Err(e) => self.state.notify_err(e.to_string()),
        }
        cx.notify();
    }
}
