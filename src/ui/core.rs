use crate::config::{AppConfig, ProfileConfig, ProfileKind};
use crate::core_manager::CoreSnapshot;
use crate::i18n;
use crate::ui::components::{
    Palette, card_surface, emoji_text, icon_tab, lucide, section_header, status_pill,
};
use crate::ui::{CoreTab, MiPulseApp};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::{ActiveTheme, Icon, Sizable, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

#[inline(never)]
pub fn render_core(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let p = Palette::from_theme(&theme, &cfg.ui);
    let snap = app.state.core.snapshot();
    let has_webui = app.preferred_webui_url().is_some();

    let tab_idx = match app.core_tab {
        CoreTab::Runtime => 0,
        CoreTab::Profiles => 1,
        CoreTab::Binary => 2,
    };
    let tab_bar = TabBar::new("core-inner-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(icon_tab(IconName::Cpu, s.core_tab_runtime))
        .child(icon_tab(IconName::FileText, s.core_tab_profiles))
        .child(icon_tab(IconName::HardDrive, s.core_tab_binary))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.core_tab = match *idx {
                0 => CoreTab::Runtime,
                1 => CoreTab::Profiles,
                _ => CoreTab::Binary,
            };
            cx.notify();
        }));

    let tab_body = match app.core_tab {
        CoreTab::Runtime => render_core_hero_card(&p, s, &snap, has_webui, is_compact, cx),
        CoreTab::Profiles => render_core_profiles_card(app, &p, s, &cfg, is_compact, cx),
        CoreTab::Binary => render_core_binary_card(app, &p, s, &cfg, is_compact, cx),
    };

    let header: AnyElement = if is_compact {
        v_flex()
            .gap_2p5()
            .child(
                div()
                    .text_xl()
                    .font_weight(FontWeight::BOLD)
                    .child(s.core_title),
            )
            .child(h_flex().justify_start().child(tab_bar))
            .into_any_element()
    } else {
        h_flex()
            .items_center()
            .justify_between()
            .gap_3()
            .child(
                div()
                    .text_xl()
                    .font_weight(FontWeight::BOLD)
                    .child(s.core_title),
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
fn render_core_hero_card(
    p: &Palette,
    s: &'static i18n::Strings,
    snap: &CoreSnapshot,
    has_webui: bool,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let caps = snap.capabilities;
    let status_color = if snap.running { p.success } else { p.muted };
    let sys_proxy_note = s.system_proxy_note(caps.platform, caps.supports_system_proxy);

    let hero_actions = h_flex()
        .flex_wrap()
        .gap_2()
        .when(!snap.running, |el| {
            el.child(
                Button::new("core-start")
                    .small()
                    .primary()
                    .icon(Icon::new(IconName::Play))
                    .label(s.core_start)
                    .on_click(cx.listener(|this, _, _, _| {
                        this.start_managed_core();
                    })),
            )
        })
        .when(snap.running, |el| {
            el.child(
                Button::new("core-restart")
                    .small()
                    .outline()
                    .icon(Icon::new(IconName::RotateCw))
                    .label(s.core_restart)
                    .on_click(cx.listener(|this, _, _, _| {
                        this.restart_managed_core();
                    })),
            )
            .child(
                Button::new("core-stop")
                    .small()
                    .danger()
                    .icon(Icon::new(IconName::Square))
                    .label(s.core_stop)
                    .on_click(cx.listener(|this, _, _, _| {
                        this.stop_managed_core();
                    })),
            )
        });

    let hero_identity = h_flex()
        .items_center()
        .gap_3()
        .min_w_0()
        .child(
            div()
                .size(px(42.0))
                .rounded(p.radius.md)
                .bg(status_color.opacity(if p.is_dark { 0.20 } else { 0.12 }))
                .flex()
                .items_center()
                .justify_center()
                .flex_shrink_0()
                .child(lucide(IconName::Cpu, 20.0, status_color)),
        )
        .child(
            v_flex()
                .min_w_0()
                .gap_0p5()
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .child(
                            div()
                                .text_base()
                                .font_weight(FontWeight::SEMIBOLD)
                                .child(s.core_status),
                        )
                        .child(status_pill(
                            p,
                            if snap.running { s.running } else { s.stopped },
                            status_color,
                        )),
                )
                .child(
                    div()
                        .text_xs()
                        .text_color(p.muted)
                        .truncate()
                        .child(format!(
                            "PID {} · {} · {} · Port {}",
                            if snap.pid > 0 {
                                snap.pid.to_string()
                            } else {
                                "-".into()
                            },
                            if snap.version.is_empty() {
                                "Mihomo"
                            } else {
                                &snap.version
                            },
                            if snap.endpoint.is_empty() {
                                "-"
                            } else {
                                &snap.endpoint
                            },
                            if snap.proxy_port > 0 {
                                snap.proxy_port.to_string()
                            } else {
                                "-".into()
                            }
                        )),
                ),
        );

    let hero_top: AnyElement = if is_compact {
        v_flex()
            .gap_3()
            .child(hero_identity)
            .child(hero_actions)
            .into_any_element()
    } else {
        h_flex()
            .items_center()
            .justify_between()
            .gap_3()
            .child(hero_identity)
            .child(hero_actions)
            .into_any_element()
    };

    card_surface(p)
        .p_5()
        .gap_4()
        .child(hero_top)
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_5()
                .pt_3()
                .border_t_1()
                .border_color(p.border_subtle)
                .when(caps.supports_system_proxy, |el| {
                    el.child(
                        Switch::new("core-sys-proxy")
                            .checked(snap.proxy_enabled)
                            .label(s.system_proxy)
                            .on_click(cx.listener(|this, _, _, _| {
                                this.toggle_system_proxy();
                            })),
                    )
                })
                .child(
                    Switch::new("core-tun")
                        .checked(snap.tun_enabled.unwrap_or(false))
                        .label(s.tun_mode)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.toggle_tun();
                        })),
                )
                .when(caps.supports_elevate_relaunch && !snap.is_elevated, |el| {
                    el.child(
                        Button::new("core-relaunch-admin")
                            .small()
                            .outline()
                            .icon(Icon::new(IconName::Shield))
                            .label(s.restart_as_admin)
                            .on_click(cx.listener(|this, _, _, _| {
                                this.relaunch_as_admin();
                            })),
                    )
                }),
        )
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_2()
                .when(has_webui, |el| {
                    el.child(
                        Button::new("open-webui")
                            .small()
                            .primary()
                            .icon(Icon::new(IconName::ExternalLink))
                            .label(s.open_webui)
                            .on_click(cx.listener(|this, _, _, _| {
                                this.open_external_webui();
                            })),
                    )
                })
                .child(
                    Button::new("open-yaml")
                        .small()
                        .outline()
                        .icon(Icon::new(IconName::FileCode))
                        .label(s.open_yaml)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.open_active_yaml();
                        })),
                )
                .child(
                    Button::new("copy-ps")
                        .small()
                        .ghost()
                        .icon(Icon::new(IconName::Terminal))
                        .label(s.copy_proxy_ps)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.copy_proxy_env("powershell");
                        })),
                )
                .child(
                    Button::new("copy-cmd")
                        .small()
                        .ghost()
                        .icon(Icon::new(IconName::Copy))
                        .label(s.copy_proxy_cmd)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.copy_proxy_env("cmd");
                        })),
                )
                .child(
                    Button::new("copy-bash")
                        .small()
                        .ghost()
                        .icon(Icon::new(IconName::Terminal))
                        .label(s.copy_proxy_bash)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.copy_proxy_env("bash");
                        })),
                ),
        )
        .child(
            h_flex()
                .items_center()
                .gap_1p5()
                .text_xs()
                .text_color(p.muted)
                .child(lucide(IconName::Info, 13.0, p.muted))
                .child(s.webui_hint),
        )
        .when(!snap.notice.is_empty(), |el| {
            el.child(
                h_flex()
                    .items_center()
                    .gap_2()
                    .px_3()
                    .py_2()
                    .rounded(p.radius.md)
                    .bg(p.warning.opacity(0.14))
                    .child(lucide(IconName::TriangleAlert, 14.0, p.warning))
                    .child(
                        div()
                            .text_xs()
                            .text_color(p.warning)
                            .child(snap.notice.clone()),
                    ),
            )
        })
        .when_some(sys_proxy_note, |el, note| {
            el.child(div().text_xs().text_color(p.muted).child(note))
        })
        .into_any_element()
}

#[inline(never)]
fn render_core_binary_card(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let input_el = div()
        .flex_1()
        .min_w_0()
        .child(Input::new(&app.core_path_input));
    let buttons = h_flex()
        .gap_2()
        .child(
            Button::new("browse-core-bin")
                .small()
                .outline()
                .icon(Icon::new(IconName::FolderOpen))
                .label(s.core_browse)
                .on_click(cx.listener(|this, _, window, cx| {
                    if let Some(path) = rfd::FileDialog::new().pick_file() {
                        let p_str = path.display().to_string();
                        this.core_path_input.update(cx, |st, cx| {
                            st.set_value(p_str, window, cx);
                        });
                    }
                })),
        )
        .child(
            Button::new("save-core-bin")
                .small()
                .primary()
                .icon(Icon::new(IconName::Check))
                .label(s.apply)
                .on_click(cx.listener(|this, _, _, cx| {
                    let val = this.core_path_input.read(cx).value().to_string();
                    let mut next = this.state.core.config();
                    next.core.path = val.trim().to_string();
                    match this.state.core.save_config(next) {
                        Ok(()) => this.state.notify_ok("Saved Mihomo binary path"),
                        Err(e) => this.state.notify_err(e.to_string()),
                    }
                    cx.notify();
                })),
        );

    let binary_form: AnyElement = if is_compact {
        v_flex()
            .gap_2()
            .child(input_el)
            .child(buttons)
            .into_any_element()
    } else {
        h_flex()
            .gap_2()
            .items_center()
            .child(input_el)
            .child(buttons)
            .into_any_element()
    };

    card_surface(p)
        .p_5()
        .gap_4()
        .child(section_header(
            p,
            IconName::HardDrive,
            p.info,
            s.core_binary_path,
            None,
        ))
        .child(binary_form)
        .child(
            Switch::new("core-auto-start-switch")
                .checked(cfg.core.auto_start_core)
                .label(s.core_auto_start)
                .on_click(cx.listener(|this, checked, _, cx| {
                    let mut next = this.state.core.config();
                    next.core.auto_start_core = *checked;
                    let _ = this.state.core.save_config(next);
                    cx.notify();
                })),
        )
        .into_any_element()
}

#[inline(never)]
fn render_core_profiles_card(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let name_in = Input::new(&app.profile_name_input);
    let src_in = Input::new(&app.profile_source_input);
    let browse_and_add = h_flex()
        .gap_2()
        .when(app.new_profile_kind == ProfileKind::Local, |el| {
            el.child(
                Button::new("browse-yaml")
                    .small()
                    .outline()
                    .icon(Icon::new(IconName::FolderOpen))
                    .label(s.core_browse)
                    .on_click(cx.listener(|this, _, window, cx| {
                        if let Some(path) = rfd::FileDialog::new()
                            .add_filter("YAML", &["yaml", "yml"])
                            .pick_file()
                        {
                            let ps = path.display().to_string();
                            this.profile_source_input.update(cx, |st, cx| {
                                st.set_value(ps, window, cx);
                            });
                        }
                    })),
            )
        })
        .child(
            Button::new("add-profile-btn")
                .small()
                .primary()
                .icon(Icon::new(IconName::Plus))
                .label(s.add)
                .on_click(cx.listener(|this, _, window, cx| {
                    let name = this.profile_name_input.read(cx).value().trim().to_string();
                    let src = this
                        .profile_source_input
                        .read(cx)
                        .value()
                        .trim()
                        .to_string();
                    if name.is_empty() || src.is_empty() {
                        this.state
                            .notify_err("Profile name and path/URL are required");
                        return;
                    }
                    let prof = match this.new_profile_kind {
                        ProfileKind::Local => ProfileConfig {
                            kind: ProfileKind::Local,
                            path: src,
                            url: String::new(),
                        },
                        ProfileKind::Url => ProfileConfig {
                            kind: ProfileKind::Url,
                            path: String::new(),
                            url: src,
                        },
                    };
                    let mut next = this.state.core.config();
                    next.profiles.insert(name.clone(), prof);
                    if next.profiles.len() == 1 {
                        next.core.active_profile = name.clone();
                    }
                    match this.state.core.save_config(next) {
                        Ok(()) => {
                            this.state.notify_ok(format!("Saved profile '{name}'"));
                            this.profile_name_input
                                .update(cx, |st, cx| st.set_value("", window, cx));
                            this.profile_source_input
                                .update(cx, |st, cx| st.set_value("", window, cx));
                        }
                        Err(e) => this.state.notify_err(e.to_string()),
                    }
                    cx.notify();
                })),
        );

    let add_profile_inputs: AnyElement = if is_compact {
        v_flex()
            .gap_2()
            .child(name_in)
            .child(src_in)
            .child(browse_and_add)
            .into_any_element()
    } else {
        h_flex()
            .gap_2()
            .items_center()
            .child(div().w(px(160.0)).child(name_in))
            .child(div().flex_1().min_w_0().child(src_in))
            .child(browse_and_add)
            .into_any_element()
    };

    let kind_idx = match app.new_profile_kind {
        ProfileKind::Local => 0,
        ProfileKind::Url => 1,
    };
    let kind_toggle = TabBar::new("new-prof-kind-tabs")
        .segmented()
        .small()
        .last_empty_space(div())
        .selected_index(kind_idx)
        .child(icon_tab(IconName::FileCode, s.profile_local))
        .child(icon_tab(IconName::Link, s.profile_url))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.new_profile_kind = if *idx == 0 {
                ProfileKind::Local
            } else {
                ProfileKind::Url
            };
            cx.notify();
        }));

    card_surface(p)
        .p_5()
        .gap_4()
        .child(section_header(
            p,
            IconName::FileText,
            p.info,
            s.profiles_title,
            None,
        ))
        .child(
            v_flex()
                .gap_2()
                .children(cfg.profiles.iter().enumerate().map(|(idx, (name, prof))| {
                    let is_active = name == &cfg.core.active_profile;
                    let name_for_activate = name.clone();
                    let name_for_del = name.clone();
                    let can_delete = cfg.profiles.len() > 1 && !is_active;
                    let (kind_icon, src_display) = match prof.kind {
                        ProfileKind::Local => (
                            IconName::FileCode,
                            format!("{} · {}", s.profile_local, prof.path),
                        ),
                        ProfileKind::Url => {
                            (IconName::Link, format!("{} · {}", s.profile_url, prof.url))
                        }
                    };

                    h_flex()
                        .items_center()
                        .justify_between()
                        .gap_3()
                        .p_3()
                        .rounded(p.radius.md)
                        .border_1()
                        .border_color(if is_active {
                            p.brand.opacity(0.65)
                        } else {
                            p.border_subtle
                        })
                        .bg(if is_active {
                            p.brand_soft
                        } else {
                            p.card_elevated
                        })
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2p5()
                                .flex_1()
                                .min_w_0()
                                .child(lucide(
                                    kind_icon,
                                    16.0,
                                    if is_active { p.brand } else { p.muted },
                                ))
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
                                                        .text_sm()
                                                        .font_weight(FontWeight::SEMIBOLD)
                                                        .child(emoji_text(name)),
                                                )
                                                .when(is_active, |el| {
                                                    el.child(status_pill(
                                                        p,
                                                        s.profile_active_badge,
                                                        p.success,
                                                    ))
                                                }),
                                        )
                                        .child(
                                            div()
                                                .text_xs()
                                                .text_color(p.muted)
                                                .truncate()
                                                .child(src_display),
                                        ),
                                ),
                        )
                        .child(
                            h_flex()
                                .gap_1p5()
                                .flex_shrink_0()
                                .when(!is_active, |el| {
                                    el.child(
                                        Button::new(("prof-act", idx))
                                            .small()
                                            .primary()
                                            .label(s.profile_activate)
                                            .on_click(cx.listener(move |this, _, _, _| {
                                                this.switch_profile(name_for_activate.clone());
                                            })),
                                    )
                                })
                                .when(can_delete, |el| {
                                    el.child(
                                        Button::new(("prof-del", idx))
                                            .small()
                                            .ghost()
                                            .icon(Icon::new(IconName::Trash))
                                            .tooltip(s.delete)
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                let mut next = this.state.core.config();
                                                next.profiles.remove(&name_for_del);
                                                let _ = this.state.core.save_config(next);
                                                cx.notify();
                                            })),
                                    )
                                }),
                        )
                })),
        )
        .child(
            v_flex()
                .pt_3()
                .border_t_1()
                .border_color(p.border_subtle)
                .gap_2p5()
                .child(h_flex().justify_start().child(kind_toggle))
                .child(add_profile_inputs),
        )
        .into_any_element()
}
