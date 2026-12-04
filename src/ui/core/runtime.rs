use crate::config::{AppConfig, DEFAULT_PROXY_BYPASS, DEFAULT_PROXY_HOST, SystemProxyConfig};
use crate::core_manager::CoreSnapshot;
use crate::i18n;
use crate::ui::components::{
    UiMetrics, card_surface, form_field, lucide, section_header, segmented_tabs, setting_row,
    status_tag, subtle_surface, text_tab,
};
use crate::ui::state::MiPulseApp;
use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::alert::Alert;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::popover::Popover;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{Icon, Sizable, Size, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
#[allow(clippy::too_many_arguments)]
pub(super) fn render_runtime_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    cfg: &AppConfig,
    snap: &CoreSnapshot,
    has_webui: bool,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let caps = snap.capabilities;
    let locale = app.state.locale();
    let status_color = if snap.running {
        theme.colors.success
    } else {
        theme.colors.muted_foreground
    };
    let tun_on = snap.tun_enabled.unwrap_or(false);
    let sys_proxy_note = i18n::system_proxy_note(locale, caps.platform, caps.supports_system_proxy);
    let tun_hint = (!snap.is_elevated).then(|| i18n::tun_privilege_hint(locale, caps.platform));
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
                    .label(t!("core.start").to_string())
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
                    .label(t!("core.restart").to_string())
                    .on_click(cx.listener(|this, _, _, _| {
                        this.restart_managed_core();
                    })),
            )
            .child(
                Button::new("core-stop")
                    .with_size(sz)
                    .danger()
                    .icon(Icon::new(IconName::Square))
                    .label(t!("core.stop").to_string())
                    .on_click(cx.listener(|this, _, _, _| {
                        this.stop_managed_core();
                    })),
            )
        });

    let title_str = if snap.version.is_empty() {
        t!("core.status").to_string()
    } else {
        format!("{} · {}", t!("core.status"), snap.version)
    };
    let meta_line = format!(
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
    );

    let proxy_cfg_btn = {
        let btn = Button::new("core-sys-proxy-cfg-toggle")
            .with_size(Size::Small)
            .icon(Icon::new(IconName::SlidersHorizontal))
            .label(t!("core.sys_proxy_customize").to_string())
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
                            theme.colors.success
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
                                            .child(t!("core.system_proxy").to_string()),
                                    )
                                    .when(cfg.system_proxy.use_custom, |el| {
                                        el.child(status_tag(
                                            t!("core.sys_proxy_mode_custom").to_string(),
                                            TagVariant::Info,
                                        ))
                                    }),
                            )
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .child(
                                        if snap.proxy_enabled {
                                            t!("common.enabled")
                                        } else {
                                            t!("common.disabled")
                                        }
                                        .to_string(),
                                    ),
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
                            .color(theme.colors.success)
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
                                    .child(t!("core.tun_mode").to_string()),
                            )
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(theme.colors.muted_foreground)
                                    .child(
                                        if tun_on {
                                            t!("common.enabled")
                                        } else {
                                            t!("common.disabled")
                                        }
                                        .to_string(),
                                    ),
                            ),
                    ),
            )
            .child(
                h_flex()
                    .items_center()
                    .gap_1p5()
                    .flex_shrink_0()
                    .when(caps.supports_elevate_relaunch && !snap.is_elevated, |el| {
                        let mut btn = Button::new("core-relaunch-admin")
                            .with_size(Size::Small)
                            .outline()
                            .icon(Icon::new(IconName::Shield))
                            .label(t!("core.restart_as_admin").to_string())
                            .on_click(cx.listener(|this, _, _, _| {
                                this.relaunch_as_admin();
                            }));
                        if let Some(ref hint) = tun_hint {
                            btn = btn.tooltip(hint.clone());
                        }
                        el.child(btn)
                    })
                    .child(
                        Switch::new("core-tun")
                            .with_size(sz)
                            .color(theme.colors.success)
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
    let lbl_ps = t!("core.copy_proxy_ps").to_string();
    let lbl_cmd = t!("core.copy_proxy_cmd").to_string();
    let lbl_bash = t!("core.copy_proxy_bash").to_string();

    let copy_env_popover = Popover::new("core-copy-env-popover")
        .anchor(Anchor::TopLeft)
        .trigger(
            Button::new("core-copy-env-trigger")
                .with_size(sz)
                .outline()
                .icon(Icon::new(IconName::Terminal))
                .label(t!("core.copy_proxy_env").to_string()),
        )
        .content(move |_, _, cx| {
            let hover_bg = theme_pop.colors.list_hover;
            let item = |id: &'static str, label: String, shell: &'static str| {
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
                .child(item("copy-env-ps", lbl_ps.clone(), "powershell"))
                .child(item("copy-env-cmd", lbl_cmd.clone(), "cmd"))
                .child(item("copy-env-bash", lbl_bash.clone(), "bash"))
        });

    let core_settings_btn = {
        let btn = Button::new("core-settings-toggle")
            .with_size(sz)
            .icon(Icon::new(IconName::FolderCog))
            .label(t!("core.settings_toggle").to_string())
            .on_click(cx.listener(|this, _, _, cx| {
                this.core_settings_open = !this.core_settings_open;
                cx.notify();
            }));
        if app.core_settings_open {
            btn.outline()
        } else {
            btn.ghost()
        }
    };

    card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(section_header(
            theme,
            m,
            IconName::Cpu,
            status_color,
            title_str,
            Some(hero_actions.into_any_element()),
        ))
        .child(
            div()
                .text_xs()
                .text_color(theme.colors.muted_foreground)
                .truncate()
                .child(meta_line),
        )
        .child(toggle_deck)
        .when(
            caps.supports_system_proxy && app.sys_proxy_config_open,
            |el| {
                el.child(render_system_proxy_drawer(
                    app, theme, m, cfg, snap, is_compact, cx,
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
                            .outline()
                            .icon(Icon::new(IconName::ExternalLink))
                            .label(t!("core.open_webui").to_string())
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
                        .label(t!("core.open_yaml").to_string())
                        .on_click(cx.listener(|this, _, _, _| {
                            this.open_active_yaml();
                        })),
                )
                .child(copy_env_popover)
                .child(core_settings_btn),
        )
        .when(app.core_settings_open, |el| {
            el.child(render_core_settings_drawer(
                app, theme, m, cfg, is_compact, cx,
            ))
        })
        .child(
            h_flex()
                .items_center()
                .gap_1p5()
                .text_xs()
                .text_color(theme.colors.muted_foreground)
                .child(lucide(IconName::Info, 13.0, theme.colors.muted_foreground))
                .child(t!("core.webui_hint").to_string()),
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
    cfg: &AppConfig,
    snap: &CoreSnapshot,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let sp = &cfg.system_proxy;
    let use_custom = sp.use_custom;

    let view = cx.entity().clone();
    let mode_toggle = segmented_tabs(
        "sys-proxy-mode-tabs",
        m,
        if use_custom { 1 } else { 0 },
        [
            text_tab(t!("core.sys_proxy_mode_default").to_string(), m),
            text_tab(t!("core.sys_proxy_mode_custom").to_string(), m),
        ],
        move |idx, window, cx| {
            let want_custom = idx == 1;
            view.update(cx, |this, cx| {
                let mut next_sp = this.state.core.config().system_proxy;
                if next_sp.use_custom == want_custom {
                    return;
                }
                next_sp.use_custom = want_custom;
                if want_custom {
                    this.sys_proxy_host_input.update(cx, |st, cx| {
                        st.set_value(next_sp.host.clone(), window, cx);
                    });
                    this.sys_proxy_port_input.update(cx, |st, cx| {
                        st.set_value(next_sp.port.to_string(), window, cx);
                    });
                    this.sys_proxy_bypass_input.update(cx, |st, cx| {
                        st.set_value(next_sp.bypass.clone(), window, cx);
                    });
                    let mut c = this.state.core.config();
                    c.system_proxy = next_sp;
                    let _ = this.state.core.save_config(c);
                } else {
                    let core = this.state.core.clone();
                    let state = this.state.clone();
                    this.state.runtime.spawn(async move {
                        let loc = state.locale().code();
                        match core.apply_system_proxy_config(next_sp).await {
                            Ok(()) => {
                                state.notify_ok(t!("toast.saved_sys_proxy", locale = loc));
                            }
                            Err(e) => state.notify_err(e.to_string()),
                        }
                    });
                }
                cx.notify();
            });
        },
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
                    .child(t!("core.sys_proxy_default_desc").to_string()),
            )
            .child(status_tag(
                format!("{DEFAULT_PROXY_HOST}:{effective_port}"),
                TagVariant::Info,
            ))
            .into_any_element()
    } else {
        let host_field = form_field(
            theme,
            t!("core.sys_proxy_host").to_string(),
            Input::new(&app.sys_proxy_host_input).with_size(sz),
        )
        .flex_1()
        .min_w(px(140.0));
        let port_field = form_field(
            theme,
            t!("core.sys_proxy_port").to_string(),
            Input::new(&app.sys_proxy_port_input).with_size(sz),
        )
        .w(px(if is_compact { 140.0 } else { 180.0 }));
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

        let bypass_field = form_field(
            theme,
            t!("core.sys_proxy_bypass").to_string(),
            Input::new(&app.sys_proxy_bypass_input).with_size(sz),
        );

        let actions = h_flex()
            .justify_end()
            .flex_wrap()
            .gap_2()
            .child(
                Button::new("sys-proxy-reset-btn")
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::RotateCw))
                    .label(t!("core.sys_proxy_reset_default").to_string())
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
                            let loc = state.locale().code();
                            match core.apply_system_proxy_config(def).await {
                                Ok(()) => {
                                    state.notify_ok(t!("toast.saved_sys_proxy", locale = loc));
                                }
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
                    .label(t!("common.apply").to_string())
                    .on_click(cx.listener(|this, _, _, cx| {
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
                            this.state.notify_err(t!("error.invalid_proxy_port"));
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
                            let loc = state.locale().code();
                            match core.apply_system_proxy_config(next_sp).await {
                                Ok(()) => {
                                    state.notify_ok(t!("toast.saved_sys_proxy", locale = loc));
                                }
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
            t!("core.sys_proxy_config_title").to_string(),
            None,
            mode_toggle,
        ))
        .child(Separator::horizontal())
        .child(detail_el)
        .into_any_element()
}

#[inline(never)]
fn render_core_settings_drawer(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    cfg: &AppConfig,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let current_input = app.core_path_input.read(cx).value();
    let is_dirty = current_input.trim() != cfg.core.path.trim();

    let input_el = div()
        .flex_1()
        .min_w_0()
        .child(Input::new(&app.core_path_input).with_size(sz));

    let save_btn = {
        let btn = Button::new("save-core-bin")
            .with_size(sz)
            .icon(Icon::new(IconName::Check))
            .label(t!("common.apply").to_string())
            .on_click(cx.listener(|this, _, _, cx| {
                let val = this.core_path_input.read(cx).value().to_string();
                let mut next = this.state.core.config();
                next.core.path = val.trim().to_string();
                match this.state.core.save_config(next) {
                    Ok(()) => this.state.notify_ok(t!("toast.saved_core_path")),
                    Err(e) => this.state.notify_err(e.to_string()),
                }
                cx.notify();
            }));
        if is_dirty {
            btn.primary()
        } else {
            btn.outline().disabled(true)
        }
    };

    let buttons = h_flex()
        .gap_2()
        .child(
            Button::new("browse-core-bin")
                .with_size(sz)
                .outline()
                .icon(Icon::new(IconName::FolderOpen))
                .label(t!("core.browse").to_string())
                .on_click(cx.listener(|_, _, window, cx| {
                    let prompt_title = t!("pick.core_binary_prompt").to_string();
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
        .child(save_btn);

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

    subtle_surface(theme)
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(form_field(
            theme,
            t!("core.binary_path").to_string(),
            binary_form,
        ))
        .child(Separator::horizontal())
        .child(setting_row(
            theme,
            t!("core.auto_start").to_string(),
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
