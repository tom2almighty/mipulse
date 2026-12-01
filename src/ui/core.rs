use crate::config::{
    AppConfig, DEFAULT_PROXY_BYPASS, DEFAULT_PROXY_HOST, ProfileConfig, ProfileKind,
    SystemProxyConfig,
};
use crate::core_manager::CoreSnapshot;
use crate::format::format_speed;
use crate::i18n;
use crate::storage::BackendRecord;
use crate::ui::MiPulseApp;
use crate::ui::components::{
    UiMetrics, card_surface, emoji_text, empty_view, lucide, option_button, page_title,
    section_header, setting_group, setting_row, status_tag, subtle_surface,
};
use gpui_kit::assets::IconName;
use gpui_kit::component::alert::Alert;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::popover::Popover;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{ActiveTheme, Icon, Sizable, Size, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;

#[inline(never)]
pub fn render_core(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    if !app.backends_loaded {
        app.request_backends_refresh(cx);
    }

    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let m = UiMetrics::from_density(cfg.ui.ui_density);
    let snap = app.state.core.snapshot();
    let backends = app.backends_cache.clone();
    let has_webui = app.preferred_webui_url().is_some();

    let header = h_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .items_center()
        .gap_2p5()
        .child(page_title(&theme, &m, s.core_title))
        .child(status_tag(
            if snap.running { s.running } else { s.stopped },
            if snap.running {
                TagVariant::Success
            } else {
                TagVariant::Secondary
            },
        ));

    let pad = if is_compact { px(12.0) } else { m.page_pad };

    v_flex().size_full().min_w_0().overflow_y_scrollbar().child(
        v_flex()
            .w_full()
            .max_w(px(920.0))
            .mx_auto()
            .p(pad)
            .gap(m.section_gap)
            .child(header)
            .child(render_core_hero_card(
                app, &theme, &m, s, &cfg, &snap, has_webui, is_compact, cx,
            ))
            .child(render_core_binary_group(
                app, &theme, &m, s, &cfg, is_compact, cx,
            ))
            .child(render_core_profiles_group(
                app, &theme, &m, s, &cfg, is_compact, cx,
            ))
            .child(render_core_backends_group(
                app, &theme, &m, s, backends, is_compact, cx,
            )),
    )
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_core_hero_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    snap: &CoreSnapshot,
    has_webui: bool,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let caps = snap.capabilities;
    let status_color = if snap.running {
        theme.colors.success
    } else {
        theme.colors.muted_foreground
    };
    let tun_on = snap.tun_enabled.unwrap_or(false);
    let sys_proxy_note = s.system_proxy_note(caps.platform, caps.supports_system_proxy);
    let sz = m.control_size;

    let hero_actions = h_flex()
        .flex_wrap()
        .gap_2()
        .when(!snap.running, |el| {
            el.child(
                Button::new("core-start")
                    .with_size(sz)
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
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::RotateCw))
                    .label(s.core_restart)
                    .on_click(cx.listener(|this, _, _, _| {
                        this.restart_managed_core();
                    })),
            )
            .child(
                Button::new("core-stop")
                    .with_size(sz)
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
                .size(px(40.0))
                .rounded(theme.radius)
                .bg(status_color.opacity(if theme.is_dark() { 0.18 } else { 0.12 }))
                .flex()
                .items_center()
                .justify_center()
                .flex_shrink_0()
                .child(lucide(IconName::Cpu, 19.0, status_color)),
        )
        .child(
            v_flex()
                .min_w_0()
                .gap_0p5()
                .child(
                    div()
                        .text_base()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(theme.colors.foreground)
                        .child(if snap.version.is_empty() {
                            s.core_status.to_string()
                        } else {
                            format!("{} · {}", s.core_status, snap.version)
                        }),
                )
                .child(
                    div()
                        .text_xs()
                        .text_color(theme.colors.muted_foreground)
                        .truncate()
                        .child(format!(
                            "PID {} · {} · Port {}",
                            if snap.pid > 0 {
                                snap.pid.to_string()
                            } else {
                                "-".into()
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
            .flex_wrap()
            .items_center()
            .justify_between()
            .gap_3()
            .child(hero_identity)
            .child(hero_actions)
            .into_any_element()
    };

    let proxy_cfg_btn = {
        let btn = Button::new("core-sys-proxy-cfg-toggle")
            .with_size(Size::Small)
            .icon(Icon::new(IconName::SlidersHorizontal))
            .label(s.sys_proxy_customize)
            .on_click(cx.listener(|this, _, _, cx| {
                this.sys_proxy_config_open = !this.sys_proxy_config_open;
                cx.notify();
            }));
        if app.sys_proxy_config_open {
            btn.outline()
        } else {
            btn.ghost()
        }
    };

    let proxy_tile = subtle_surface(theme).flex_1().p_3().child(
        h_flex()
            .items_center()
            .justify_between()
            .gap_2()
            .child(
                h_flex()
                    .items_center()
                    .gap_2()
                    .min_w_0()
                    .child(lucide(
                        IconName::Globe,
                        16.0,
                        if snap.proxy_enabled {
                            theme.colors.primary
                        } else {
                            theme.colors.muted_foreground
                        },
                    ))
                    .child(
                        v_flex()
                            .min_w_0()
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_1p5()
                                    .child(
                                        div()
                                            .text_sm()
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(theme.colors.foreground)
                                            .truncate()
                                            .child(s.system_proxy),
                                    )
                                    .when(cfg.system_proxy.use_custom, |el| {
                                        el.child(status_tag(
                                            s.sys_proxy_mode_custom,
                                            TagVariant::Info,
                                        ))
                                    }),
                            )
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .child(if snap.proxy_enabled {
                                        s.enabled
                                    } else {
                                        s.disabled
                                    }),
                            ),
                    ),
            )
            .child(
                h_flex()
                    .items_center()
                    .gap_1p5()
                    .flex_shrink_0()
                    .child(proxy_cfg_btn)
                    .child(
                        Switch::new("core-sys-proxy")
                            .with_size(sz)
                            .checked(snap.proxy_enabled)
                            .on_click(cx.listener(|this, _, _, _| {
                                this.toggle_system_proxy();
                            })),
                    ),
            ),
    );

    let tun_tile = subtle_surface(theme).flex_1().p_3().child(
        h_flex()
            .items_center()
            .justify_between()
            .gap_2()
            .child(
                h_flex()
                    .items_center()
                    .gap_2()
                    .min_w_0()
                    .child(lucide(
                        if tun_on {
                            IconName::ShieldCheck
                        } else {
                            IconName::Shield
                        },
                        16.0,
                        if tun_on {
                            theme.colors.success
                        } else {
                            theme.colors.muted_foreground
                        },
                    ))
                    .child(
                        v_flex()
                            .min_w_0()
                            .child(
                                div()
                                    .text_sm()
                                    .font_weight(FontWeight::MEDIUM)
                                    .text_color(theme.colors.foreground)
                                    .truncate()
                                    .child(s.tun_mode),
                            )
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .child(if tun_on { s.enabled } else { s.disabled }),
                            ),
                    ),
            )
            .child(
                h_flex()
                    .items_center()
                    .gap_1p5()
                    .flex_shrink_0()
                    .when(caps.supports_elevate_relaunch && !snap.is_elevated, |el| {
                        el.child(
                            Button::new("core-relaunch-admin")
                                .with_size(Size::Small)
                                .outline()
                                .icon(Icon::new(IconName::Shield))
                                .label(s.restart_as_admin)
                                .on_click(cx.listener(|this, _, _, _| {
                                    this.relaunch_as_admin();
                                })),
                        )
                    })
                    .child(
                        Switch::new("core-tun")
                            .with_size(sz)
                            .checked(tun_on)
                            .on_click(cx.listener(|this, _, _, _| {
                                this.toggle_tun();
                            })),
                    ),
            ),
    );

    let toggle_deck: AnyElement = if is_compact {
        v_flex()
            .w_full()
            .gap_2()
            .when(caps.supports_system_proxy, |el| el.child(proxy_tile))
            .child(tun_tile)
            .into_any_element()
    } else {
        h_flex()
            .w_full()
            .gap_3()
            .when(caps.supports_system_proxy, |el| el.child(proxy_tile))
            .child(tun_tile)
            .into_any_element()
    };

    let app_entity = cx.entity().clone();
    let theme_pop = theme.clone();
    let lbl_ps = s.copy_proxy_ps;
    let lbl_cmd = s.copy_proxy_cmd;
    let lbl_bash = s.copy_proxy_bash;

    let copy_env_popover = Popover::new("core-copy-env-popover")
        .anchor(Anchor::TopLeft)
        .trigger(
            Button::new("core-copy-env-trigger")
                .with_size(sz)
                .outline()
                .icon(Icon::new(IconName::Terminal))
                .label(s.copy_proxy_env),
        )
        .content(move |_, _, cx| {
            let hover_bg = theme_pop.colors.list_hover;
            let item = |id: &'static str, label: &'static str, shell: &'static str| {
                let app_ref = app_entity.clone();
                h_flex()
                    .id(id)
                    .px_2p5()
                    .py_1p5()
                    .gap_2()
                    .items_center()
                    .rounded(theme_pop.radius)
                    .cursor_pointer()
                    .hover(move |st| st.bg(hover_bg))
                    .on_click(cx.listener(move |pop_state, _, window, cx| {
                        app_ref.update(cx, |this, _| {
                            this.copy_proxy_env(shell);
                        });
                        pop_state.dismiss(window, cx);
                    }))
                    .child(lucide(
                        IconName::Copy,
                        12.0,
                        theme_pop.colors.muted_foreground,
                    ))
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(theme_pop.colors.foreground)
                            .child(label),
                    )
            };

            v_flex()
                .w(px(164.0))
                .gap_0p5()
                .child(item("copy-env-ps", lbl_ps, "powershell"))
                .child(item("copy-env-cmd", lbl_cmd, "cmd"))
                .child(item("copy-env-bash", lbl_bash, "bash"))
        });

    card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(hero_top)
        .child(toggle_deck)
        .when(
            caps.supports_system_proxy && app.sys_proxy_config_open,
            |el| {
                el.child(render_system_proxy_drawer(
                    app, theme, m, s, cfg, snap, is_compact, cx,
                ))
            },
        )
        .child(Separator::horizontal())
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_2()
                .when(has_webui, |el| {
                    el.child(
                        Button::new("open-webui")
                            .with_size(sz)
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
                        .with_size(sz)
                        .outline()
                        .icon(Icon::new(IconName::FileCode))
                        .label(s.open_yaml)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.open_active_yaml();
                        })),
                )
                .child(copy_env_popover),
        )
        .child(
            h_flex()
                .items_center()
                .gap_1p5()
                .text_xs()
                .text_color(theme.colors.muted_foreground)
                .child(lucide(IconName::Info, 13.0, theme.colors.muted_foreground))
                .child(s.webui_hint),
        )
        .when(!snap.notice.is_empty(), |el| {
            el.child(Alert::warning("core-notice-alert", snap.notice.clone()).small())
        })
        .when_some(sys_proxy_note, |el, note| {
            el.child(
                div()
                    .text_xs()
                    .text_color(theme.colors.muted_foreground)
                    .child(note),
            )
        })
        .into_any_element()
}

#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_system_proxy_drawer(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    snap: &CoreSnapshot,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let sp = &cfg.system_proxy;
    let use_custom = sp.use_custom;

    let mode_toggle = h_flex()
        .flex_wrap()
        .items_center()
        .gap_1p5()
        .child(
            option_button(
                "sys-proxy-mode-default",
                s.sys_proxy_mode_default,
                !use_custom,
                sz,
                None,
            )
            .on_click(cx.listener(|this, _, _, cx| {
                let mut next_sp = this.state.core.config().system_proxy;
                if !next_sp.use_custom {
                    return;
                }
                next_sp.use_custom = false;
                let core = this.state.core.clone();
                let state = this.state.clone();
                this.state.runtime.spawn(async move {
                    let st = i18n::strings(state.locale());
                    match core.apply_system_proxy_config(next_sp).await {
                        Ok(()) => state.notify_ok(st.toast_saved_sys_proxy),
                        Err(e) => state.notify_err(e.to_string()),
                    }
                });
                cx.notify();
            })),
        )
        .child(
            option_button(
                "sys-proxy-mode-custom",
                s.sys_proxy_mode_custom,
                use_custom,
                sz,
                None,
            )
            .on_click(cx.listener(|this, _, window, cx| {
                let mut next_sp = this.state.core.config().system_proxy;
                if next_sp.use_custom {
                    return;
                }
                next_sp.use_custom = true;
                this.sys_proxy_host_input
                    .update(cx, |st, cx| st.set_value(next_sp.host.clone(), window, cx));
                this.sys_proxy_port_input.update(cx, |st, cx| {
                    st.set_value(next_sp.port.to_string(), window, cx)
                });
                this.sys_proxy_bypass_input.update(cx, |st, cx| {
                    st.set_value(next_sp.bypass.clone(), window, cx)
                });
                let _ = this.state.core.save_config({
                    let mut c = this.state.core.config();
                    c.system_proxy = next_sp;
                    c
                });
                cx.notify();
            })),
        );

    let effective_port = if snap.proxy_port > 0 {
        snap.proxy_port.to_string()
    } else {
        "-".to_string()
    };

    let detail_el: AnyElement = if !use_custom {
        h_flex()
            .flex_wrap()
            .items_center()
            .justify_between()
            .gap_2()
            .child(
                div()
                    .text_xs()
                    .text_color(theme.colors.muted_foreground)
                    .child(s.sys_proxy_default_desc),
            )
            .child(status_tag(
                format!("{DEFAULT_PROXY_HOST}:{effective_port}"),
                TagVariant::Info,
            ))
            .into_any_element()
    } else {
        let host_field = v_flex()
            .flex_1()
            .min_w(px(140.0))
            .gap_1()
            .child(
                div()
                    .text_xs()
                    .font_weight(FontWeight::MEDIUM)
                    .text_color(theme.colors.muted_foreground)
                    .child(s.sys_proxy_host),
            )
            .child(Input::new(&app.sys_proxy_host_input).with_size(sz));
        let port_field = v_flex()
            .w(px(if is_compact { 140.0 } else { 180.0 }))
            .gap_1()
            .child(
                div()
                    .text_xs()
                    .font_weight(FontWeight::MEDIUM)
                    .text_color(theme.colors.muted_foreground)
                    .child(s.sys_proxy_port),
            )
            .child(Input::new(&app.sys_proxy_port_input).with_size(sz));
        let host_port_row: AnyElement = if is_compact {
            v_flex()
                .gap_2()
                .child(host_field)
                .child(port_field)
                .into_any_element()
        } else {
            h_flex()
                .gap_2()
                .items_end()
                .child(host_field)
                .child(port_field)
                .into_any_element()
        };

        let bypass_field = v_flex()
            .gap_1()
            .child(
                div()
                    .text_xs()
                    .font_weight(FontWeight::MEDIUM)
                    .text_color(theme.colors.muted_foreground)
                    .child(s.sys_proxy_bypass),
            )
            .child(Input::new(&app.sys_proxy_bypass_input).with_size(sz));

        let actions = h_flex()
            .justify_end()
            .flex_wrap()
            .gap_2()
            .child(
                Button::new("sys-proxy-reset-btn")
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::RotateCw))
                    .label(s.sys_proxy_reset_default)
                    .on_click(cx.listener(|this, _, window, cx| {
                        let def = SystemProxyConfig {
                            use_custom: true,
                            ..SystemProxyConfig::default()
                        };
                        this.sys_proxy_host_input.update(cx, |st, cx| {
                            st.set_value(DEFAULT_PROXY_HOST.to_string(), window, cx);
                        });
                        this.sys_proxy_port_input
                            .update(cx, |st, cx| st.set_value("0".to_string(), window, cx));
                        this.sys_proxy_bypass_input.update(cx, |st, cx| {
                            st.set_value(DEFAULT_PROXY_BYPASS.to_string(), window, cx);
                        });
                        let core = this.state.core.clone();
                        let state = this.state.clone();
                        this.state.runtime.spawn(async move {
                            let st = i18n::strings(state.locale());
                            match core.apply_system_proxy_config(def).await {
                                Ok(()) => state.notify_ok(st.toast_saved_sys_proxy),
                                Err(e) => state.notify_err(e.to_string()),
                            }
                        });
                        cx.notify();
                    })),
            )
            .child(
                Button::new("sys-proxy-save-btn")
                    .with_size(sz)
                    .primary()
                    .icon(Icon::new(IconName::Check))
                    .label(s.apply)
                    .on_click(cx.listener(|this, _, _, cx| {
                        let st = i18n::strings(this.state.locale());
                        let host_raw = this
                            .sys_proxy_host_input
                            .read(cx)
                            .value()
                            .trim()
                            .to_string();
                        let port_raw = this
                            .sys_proxy_port_input
                            .read(cx)
                            .value()
                            .trim()
                            .to_string();
                        let port = if port_raw.is_empty() {
                            0
                        } else if let Ok(p) = port_raw.parse::<u16>() {
                            p
                        } else {
                            this.state.notify_err(st.err_invalid_proxy_port);
                            return;
                        };
                        let bypass_raw = this
                            .sys_proxy_bypass_input
                            .read(cx)
                            .value()
                            .trim()
                            .to_string();
                        let next_sp = SystemProxyConfig {
                            use_custom: true,
                            host: if host_raw.is_empty() {
                                DEFAULT_PROXY_HOST.to_string()
                            } else {
                                host_raw
                            },
                            port,
                            bypass: bypass_raw,
                        };
                        let core = this.state.core.clone();
                        let state = this.state.clone();
                        this.state.runtime.spawn(async move {
                            let st = i18n::strings(state.locale());
                            match core.apply_system_proxy_config(next_sp).await {
                                Ok(()) => state.notify_ok(st.toast_saved_sys_proxy),
                                Err(e) => state.notify_err(e.to_string()),
                            }
                        });
                        cx.notify();
                    })),
            );

        v_flex()
            .gap_2p5()
            .child(host_port_row)
            .child(bypass_field)
            .child(actions)
            .into_any_element()
    };

    subtle_surface(theme)
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(setting_row(
            theme,
            s.sys_proxy_config_title,
            None,
            mode_toggle,
        ))
        .child(Separator::horizontal())
        .child(detail_el)
        .into_any_element()
}

#[inline(never)]
fn render_core_binary_group(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let input_el = div()
        .flex_1()
        .min_w_0()
        .child(Input::new(&app.core_path_input).with_size(sz));
    let buttons = h_flex()
        .gap_2()
        .child(
            Button::new("browse-core-bin")
                .with_size(sz)
                .outline()
                .icon(Icon::new(IconName::FolderOpen))
                .label(s.core_browse)
                .on_click(cx.listener(|_this, _, window, cx| {
                    let prompt_title = i18n::strings(_this.state.locale()).pick_core_binary_prompt;
                    let rx = cx.prompt_for_paths(PathPromptOptions {
                        files: true,
                        directories: false,
                        multiple: false,
                        prompt: Some(prompt_title.into()),
                    });
                    cx.spawn_in(window, async move |this, cx| {
                        if let Ok(Ok(Some(paths))) = rx.await
                            && let Some(path) = paths.into_iter().next()
                        {
                            let p_str = path.display().to_string();
                            let _ = this.update_in(cx, |this, window, cx| {
                                this.core_path_input.update(cx, |st, cx| {
                                    st.set_value(p_str, window, cx);
                                });
                            });
                        }
                    })
                    .detach();
                })),
        )
        .child(
            Button::new("save-core-bin")
                .with_size(sz)
                .primary()
                .icon(Icon::new(IconName::Check))
                .label(s.apply)
                .on_click(cx.listener(|this, _, _, cx| {
                    let s = i18n::strings(this.state.locale());
                    let val = this.core_path_input.read(cx).value().to_string();
                    let mut next = this.state.core.config();
                    next.core.path = val.trim().to_string();
                    match this.state.core.save_config(next) {
                        Ok(()) => this.state.notify_ok(s.toast_saved_core_path),
                        Err(e) => this.state.notify_err(e.to_string()),
                    }
                    cx.notify();
                })),
        );

    let binary_form: AnyElement = if is_compact {
        v_flex()
            .gap_2()
            .child(input_el)
            .child(h_flex().justify_end().child(buttons))
            .into_any_element()
    } else {
        h_flex()
            .gap_2()
            .items_center()
            .child(input_el)
            .child(buttons)
            .into_any_element()
    };

    setting_group("core-grp-binary", theme, m, s.core_binary_path)
        .child(binary_form)
        .child(Separator::horizontal())
        .child(setting_row(
            theme,
            s.core_auto_start,
            None,
            Switch::new("core-auto-start-switch")
                .with_size(sz)
                .checked(cfg.core.auto_start_core)
                .on_click(cx.listener(|this, checked, _, cx| {
                    let mut next = this.state.core.config();
                    next.core.auto_start_core = *checked;
                    let _ = this.state.core.save_config(next);
                    cx.notify();
                })),
        ))
        .into_any_element()
}

#[inline(never)]
fn render_core_profiles_group(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    cfg: &AppConfig,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;

    let toggle_btn = {
        let btn = Button::new("toggle-add-profile")
            .with_size(sz)
            .icon(Icon::new(if app.add_profile_open {
                IconName::X
            } else {
                IconName::Plus
            }))
            .label(if app.add_profile_open {
                s.cancel
            } else {
                s.profile_add_btn
            })
            .on_click(cx.listener(|this, _, _, cx| {
                this.add_profile_open = !this.add_profile_open;
                cx.notify();
            }));
        if app.add_profile_open {
            btn.ghost()
        } else {
            btn.outline()
        }
    };

    let kind_toggle = h_flex()
        .flex_wrap()
        .items_center()
        .gap_1p5()
        .child(
            option_button(
                "prof-kind-local",
                s.profile_local,
                app.new_profile_kind == ProfileKind::Local,
                sz,
                Some(IconName::FileCode),
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.new_profile_kind = ProfileKind::Local;
                cx.notify();
            })),
        )
        .child(
            option_button(
                "prof-kind-url",
                s.profile_url,
                app.new_profile_kind == ProfileKind::Url,
                sz,
                Some(IconName::Link),
            )
            .on_click(cx.listener(|this, _, _, cx| {
                this.new_profile_kind = ProfileKind::Url;
                cx.notify();
            })),
        );

    let name_field = v_flex()
        .gap_1()
        .when(!is_compact, |el| el.w(px(180.0)))
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(s.profile_name),
        )
        .child(Input::new(&app.profile_name_input).with_size(sz));

    let src_field = v_flex()
        .gap_1()
        .flex_1()
        .min_w_0()
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(s.profile_source),
        )
        .child(Input::new(&app.profile_source_input).with_size(sz));

    let browse_and_submit = h_flex()
        .justify_end()
        .flex_wrap()
        .gap_2()
        .when(app.new_profile_kind == ProfileKind::Local, |el| {
            el.child(
                Button::new("browse-yaml")
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::FolderOpen))
                    .label(s.core_browse)
                    .on_click(cx.listener(|this, _, window, cx| {
                        let prompt_title = i18n::strings(this.state.locale()).pick_yaml_prompt;
                        let rx = cx.prompt_for_paths(PathPromptOptions {
                            files: true,
                            directories: false,
                            multiple: false,
                            prompt: Some(prompt_title.into()),
                        });
                        cx.spawn_in(window, async move |this, cx| {
                            if let Ok(Ok(Some(paths))) = rx.await
                                && let Some(path) = paths.into_iter().next()
                            {
                                let ps = path.display().to_string();
                                let _ = this.update_in(cx, |this, window, cx| {
                                    this.profile_source_input.update(cx, |st, cx| {
                                        st.set_value(ps, window, cx);
                                    });
                                });
                            }
                        })
                        .detach();
                    })),
            )
        })
        .child(
            Button::new("add-profile-btn")
                .with_size(sz)
                .primary()
                .icon(Icon::new(IconName::Check))
                .label(s.add)
                .on_click(cx.listener(|this, _, window, cx| {
                    let s = i18n::strings(this.state.locale());
                    let name = this.profile_name_input.read(cx).value().trim().to_string();
                    let src = this
                        .profile_source_input
                        .read(cx)
                        .value()
                        .trim()
                        .to_string();
                    if name.is_empty() || src.is_empty() {
                        this.state.notify_err(s.toast_profile_fields_required);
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
                    if next.core.active_profile.is_empty()
                        || !next.profiles.contains_key(&next.core.active_profile)
                    {
                        next.core.active_profile = name.clone();
                    }
                    match this.state.core.save_config(next) {
                        Ok(()) => {
                            this.state.notify_ok(s.fmt_saved_profile(&name));
                            this.profile_name_input
                                .update(cx, |st, cx| st.set_value("", window, cx));
                            this.profile_source_input
                                .update(cx, |st, cx| st.set_value("", window, cx));
                            this.add_profile_open = false;
                        }
                        Err(e) => this.state.notify_err(e.to_string()),
                    }
                    cx.notify();
                })),
        );

    let add_form_el: AnyElement = subtle_surface(theme)
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(setting_row(theme, s.profile_type_label, None, kind_toggle))
        .child(if is_compact {
            v_flex()
                .gap_2()
                .child(name_field)
                .child(src_field)
                .into_any_element()
        } else {
            h_flex()
                .gap_2()
                .items_end()
                .child(name_field)
                .child(src_field)
                .into_any_element()
        })
        .child(browse_and_submit)
        .into_any_element();

    let profile_list: AnyElement = if cfg.profiles.is_empty() {
        empty_view(IconName::FileText, s.no_data, None).into_any_element()
    } else {
        v_flex()
            .gap_2()
            .children(cfg.profiles.iter().enumerate().map(|(idx, (name, prof))| {
                let is_active = name == &cfg.core.active_profile;
                let name_for_activate = name.clone();
                let name_for_del = name.clone();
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
                    .p(m.card_pad)
                    .rounded(theme.radius)
                    .border_1()
                    .border_color(if is_active {
                        theme.colors.primary.opacity(0.6)
                    } else {
                        theme.colors.border.opacity(0.75)
                    })
                    .bg(if is_active {
                        theme
                            .colors
                            .primary
                            .opacity(if theme.is_dark() { 0.14 } else { 0.08 })
                    } else {
                        theme
                            .colors
                            .muted
                            .opacity(if theme.is_dark() { 0.58 } else { 0.48 })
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
                                if is_active {
                                    theme.colors.primary
                                } else {
                                    theme.colors.muted_foreground
                                },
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
                                                    .text_color(theme.colors.foreground)
                                                    .child(emoji_text(name)),
                                            )
                                            .when(is_active, |el| {
                                                el.child(status_tag(
                                                    s.profile_active_badge,
                                                    TagVariant::Success,
                                                ))
                                            }),
                                    )
                                    .child(
                                        div()
                                            .text_xs()
                                            .text_color(theme.colors.muted_foreground)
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
                                        .with_size(sz)
                                        .primary()
                                        .label(s.profile_activate)
                                        .on_click(cx.listener(move |this, _, _, _| {
                                            this.switch_profile(name_for_activate.clone());
                                        })),
                                )
                            })
                            .child(
                                Button::new(("prof-del", idx))
                                    .with_size(sz)
                                    .ghost()
                                    .icon(Icon::new(IconName::Trash))
                                    .tooltip(s.delete)
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        let mut next = this.state.core.config();
                                        next.profiles.remove(&name_for_del);
                                        if next.core.active_profile == name_for_del {
                                            next.core.active_profile = next
                                                .profiles
                                                .keys()
                                                .next()
                                                .cloned()
                                                .unwrap_or_default();
                                        }
                                        let _ = this.state.core.save_config(next);
                                        cx.notify();
                                    })),
                            ),
                    )
            }))
            .into_any_element()
    };

    card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(section_header(
            theme,
            m,
            IconName::FileText,
            theme.colors.chart_1,
            s.profiles_title,
            Some(toggle_btn.into_any_element()),
        ))
        .when(app.add_profile_open, |el| el.child(add_form_el))
        .child(profile_list)
        .into_any_element()
}

#[inline(never)]
fn render_core_backends_group(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    backends: Vec<BackendRecord>,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let live_statuses = app.state.collector.all_statuses();

    let toggle_btn = {
        let btn = Button::new("toggle-add-backend")
            .with_size(sz)
            .icon(Icon::new(if app.add_backend_open {
                IconName::X
            } else {
                IconName::Plus
            }))
            .label(if app.add_backend_open {
                s.cancel
            } else {
                s.backend_add_btn
            })
            .on_click(cx.listener(|this, _, _, cx| {
                this.add_backend_open = !this.add_backend_open;
                cx.notify();
            }));
        if app.add_backend_open {
            btn.ghost()
        } else {
            btn.outline()
        }
    };

    let name_field = v_flex()
        .gap_1()
        .when(!is_compact, |el| el.w(px(160.0)))
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(s.backend_name),
        )
        .child(Input::new(&app.backend_name_input).with_size(sz));

    let url_field = v_flex()
        .gap_1()
        .flex_1()
        .min_w_0()
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(s.backend_url),
        )
        .child(Input::new(&app.backend_url_input).with_size(sz));

    let secret_field = v_flex()
        .gap_1()
        .when(!is_compact, |el| el.w(px(170.0)))
        .child(
            div()
                .text_xs()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(s.backend_secret),
        )
        .child(Input::new(&app.backend_secret_input).with_size(sz));

    let add_btn = Button::new("add-backend-btn")
        .with_size(sz)
        .primary()
        .icon(Icon::new(IconName::Check))
        .label(s.add)
        .on_click(cx.listener(|this, _, window, cx| {
            let s = i18n::strings(this.state.locale());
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
                    this.request_backends_refresh(cx);
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    this.state.notify_ok(s.toast_added_backend);
                    this.backend_name_input
                        .update(cx, |st, cx| st.set_value("", window, cx));
                    this.backend_url_input
                        .update(cx, |st, cx| st.set_value("", window, cx));
                    this.backend_secret_input
                        .update(cx, |st, cx| st.set_value("", window, cx));
                    this.add_backend_open = false;
                }
                Err(e) => this.state.notify_err(e.to_string()),
            }
            cx.notify();
        }));

    let add_backend_form: AnyElement = subtle_surface(theme)
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(if is_compact {
            v_flex()
                .gap_2()
                .child(name_field)
                .child(url_field)
                .child(secret_field)
                .into_any_element()
        } else {
            h_flex()
                .gap_2()
                .items_end()
                .child(name_field)
                .child(url_field)
                .child(secret_field)
                .into_any_element()
        })
        .child(h_flex().justify_end().child(add_btn))
        .into_any_element();

    let backend_list: AnyElement = if backends.is_empty() {
        empty_view(IconName::Server, s.no_data, None).into_any_element()
    } else {
        v_flex()
            .gap_2()
            .children(backends.into_iter().map(|b| {
                let bid = b.id;
                let live = live_statuses.iter().find(|st| st.backend_id == bid);
                let connected = live.is_some_and(|st| st.connected);
                let is_selected = app.selected_backend_id == Some(bid);

                let url_line = match live {
                    Some(st) if st.connected && !st.mihomo_version.is_empty() => {
                        format!("{} · {}", b.url, st.mihomo_version)
                    }
                    _ => b.url.clone(),
                };

                let metrics_block = (!is_compact).then(|| {
                    live.filter(|st| st.connected).map(|st| {
                        v_flex()
                            .items_end()
                            .flex_shrink_0()
                            .gap_0p5()
                            .text_xs()
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2()
                                    .child(
                                        div()
                                            .text_color(theme.colors.chart_1)
                                            .font_weight(FontWeight::MEDIUM)
                                            .child(format!(
                                                "↓ {}",
                                                format_speed(st.download_speed)
                                            )),
                                    )
                                    .child(
                                        div()
                                            .text_color(theme.colors.chart_2)
                                            .font_weight(FontWeight::MEDIUM)
                                            .child(format!("↑ {}", format_speed(st.upload_speed))),
                                    ),
                            )
                            .child(
                                div()
                                    .text_color(theme.colors.muted_foreground)
                                    .child(format!(
                                        "{} {}",
                                        st.active_connections, s.kpi_active_connections
                                    )),
                            )
                    })
                });

                h_flex()
                    .items_center()
                    .justify_between()
                    .gap_3()
                    .p(m.card_pad)
                    .rounded(theme.radius)
                    .border_1()
                    .border_color(if is_selected {
                        theme.colors.primary.opacity(0.6)
                    } else {
                        theme.colors.border.opacity(0.75)
                    })
                    .bg(if is_selected {
                        theme
                            .colors
                            .primary
                            .opacity(if theme.is_dark() { 0.14 } else { 0.08 })
                    } else {
                        theme
                            .colors
                            .muted
                            .opacity(if theme.is_dark() { 0.58 } else { 0.48 })
                    })
                    .child(
                        v_flex()
                            .flex_1()
                            .min_w_0()
                            .gap_0p5()
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2()
                                    .child(div().size(px(7.0)).flex_shrink_0().rounded_full().bg(
                                        if connected {
                                            theme.colors.success
                                        } else {
                                            theme.colors.muted_foreground
                                        },
                                    ))
                                    .child(
                                        div()
                                            .text_sm()
                                            .font_weight(FontWeight::SEMIBOLD)
                                            .text_color(theme.colors.foreground)
                                            .truncate()
                                            .child(b.name),
                                    )
                                    .when(b.is_managed, |el| {
                                        el.child(status_tag(
                                            s.managed_core_badge,
                                            TagVariant::Success,
                                        ))
                                    })
                                    .when_some(
                                        live.filter(|st| st.connected && !st.transport.is_empty()),
                                        |el, st| {
                                            el.child(status_tag(
                                                st.transport.to_ascii_uppercase(),
                                                TagVariant::Info,
                                            ))
                                        },
                                    ),
                            )
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .truncate()
                                    .child(url_line),
                            ),
                    )
                    .child(
                        h_flex()
                            .items_center()
                            .gap_2p5()
                            .flex_shrink_0()
                            .when_some(metrics_block.flatten(), |el, blk| el.child(blk))
                            .child({
                                let btn = Button::new(("inspect-backend", bid as usize))
                                    .with_size(sz)
                                    .label(if is_selected {
                                        s.core_backend_active_view
                                    } else {
                                        s.core_backend_switch_view
                                    })
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.selected_backend_id =
                                            if is_selected { None } else { Some(bid) };
                                        this.request_overview_refresh(
                                            true,
                                            this.last_is_compact,
                                            cx,
                                        );
                                        cx.notify();
                                    }));
                                if is_selected {
                                    btn.primary()
                                } else {
                                    btn.outline()
                                }
                            })
                            .when(!b.is_managed, |el| {
                                el.child(
                                    Button::new(("del-backend", bid as usize))
                                        .with_size(sz)
                                        .ghost()
                                        .icon(Icon::new(IconName::Trash))
                                        .tooltip(s.delete)
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            let _ = this.state.storage.delete_backend(bid);
                                            let _ = this.state.collector.reload_backends();
                                            if this.selected_backend_id == Some(bid) {
                                                this.selected_backend_id = None;
                                            }
                                            this.request_backends_refresh(cx);
                                            this.request_overview_refresh(
                                                true,
                                                this.last_is_compact,
                                                cx,
                                            );
                                            cx.notify();
                                        })),
                                )
                            }),
                    )
            }))
            .into_any_element()
    };

    card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(section_header(
            theme,
            m,
            IconName::Server,
            theme.colors.chart_2,
            s.backends_title,
            Some(toggle_btn.into_any_element()),
        ))
        .when(app.add_backend_open, |el| el.child(add_backend_form))
        .child(backend_list)
        .into_any_element()
}
