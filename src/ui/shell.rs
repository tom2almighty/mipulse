use crate::collector::BackendLiveStatus;
use crate::config::ThemeSetting;
use crate::format::format_speed;
use crate::updater::UpdatePhase;
use gpui_kit::assets::IconName;
use gpui_kit::component::TitleBar;
use gpui_kit::component::button::{Button, ButtonCustomVariant, ButtonVariants};
use gpui_kit::component::popover::Popover;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::status_bar::StatusBar;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::{Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

use super::components::{UiMetrics, icon_tab, lucide, segmented_tabs, titlebar_cluster};
use super::state::{CoreTab, MiPulseApp, NavTab, SettingsTab};

fn titlebar_toggle_button(
    id: &'static str,
    theme: &Theme,
    cx: &App,
    m: &UiMetrics,
    icon: IconName,
    active_accent: Option<Hsla>,
    tooltip_text: String,
) -> Button {
    let btn = Button::new(id)
        .with_size(m.control_size)
        .icon(Icon::new(icon))
        .tooltip(tooltip_text);
    if let Some(accent) = active_accent {
        let dark = theme.is_dark();
        let variant = ButtonCustomVariant::new(cx)
            .color(accent.opacity(if dark { 0.24 } else { 0.16 }))
            .foreground(accent)
            .hover_foreground(accent)
            .hover(accent.opacity(if dark { 0.32 } else { 0.24 }))
            .active(accent.opacity(if dark { 0.40 } else { 0.30 }));
        btn.custom(variant)
            .border_1()
            .border_color(accent.opacity(if dark { 0.42 } else { 0.30 }))
    } else {
        btn.ghost()
    }
}

impl MiPulseApp {
    /// Global backend scope popover placed in the bottom `StatusBar`.
    pub fn render_backend_popover(
        &self,
        theme: &Theme,
        backend_label: String,
        is_compact: bool,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let app_entity = cx.entity().clone();
        let all_backends = self.state.collector.all_statuses();
        let any_connected = all_backends.iter().any(|b| b.connected);
        let selected_backend_id = self.selected_backend_id;
        let theme_pop = theme.clone();
        let all_backends_label = t!("common.all_backends").to_string();
        let pop_title = t!("common.backend_select_title").to_string();
        let manage_label = t!("backend.manage").to_string();

        let trigger =
            Button::new("sb-backend-trigger").xsmall().ghost().child(
                h_flex()
                    .items_center()
                    .gap_1p5()
                    .max_w(px(if is_compact { 100.0 } else { 150.0 }))
                    .child(div().size(px(6.0)).flex_shrink_0().rounded_full().bg(
                        if any_connected {
                            theme.colors.success
                        } else {
                            theme.colors.muted_foreground
                        },
                    ))
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .text_color(theme.colors.foreground)
                            .truncate()
                            .child(backend_label),
                    )
                    .child(lucide(
                        IconName::ChevronsUpDown,
                        11.0,
                        theme.colors.muted_foreground,
                    )),
            );

        Popover::new("sb-backend-popover")
            .anchor(Anchor::BottomLeft)
            .trigger(trigger)
            .content(move |_, _, cx| {
                let mut list = v_flex().w(px(220.0)).gap_1().child(
                    div()
                        .px_2()
                        .pb_1()
                        .text_xs()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(theme_pop.colors.muted_foreground)
                        .child(pop_title.clone()),
                );

                let all_active = selected_backend_id.is_none();
                let app_all = app_entity.clone();
                let list_active = theme_pop.colors.list_active;
                let list_hover = theme_pop.colors.list_hover;
                list = list.child(
                    h_flex()
                        .id("pop-backend-all")
                        .px_2p5()
                        .py_1p5()
                        .gap_2()
                        .items_center()
                        .justify_between()
                        .rounded(theme_pop.radius)
                        .cursor_pointer()
                        .bg(if all_active {
                            list_active
                        } else {
                            hsla(0.0, 0.0, 0.0, 0.0)
                        })
                        .hover(move |st| st.bg(if all_active { list_active } else { list_hover }))
                        .on_click(cx.listener(move |pop_state, _, window, cx| {
                            app_all.update(cx, |app, cx| {
                                app.selected_backend_id = None;
                                app.request_overview_refresh(true, app.last_is_compact, cx);
                                cx.notify();
                            });
                            pop_state.dismiss(window, cx);
                        }))
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2()
                                .min_w_0()
                                .child(lucide(
                                    IconName::Server,
                                    13.0,
                                    if all_active {
                                        theme_pop.colors.primary
                                    } else {
                                        theme_pop.colors.muted_foreground
                                    },
                                ))
                                .child(
                                    div()
                                        .text_xs()
                                        .font_weight(if all_active {
                                            FontWeight::SEMIBOLD
                                        } else {
                                            FontWeight::MEDIUM
                                        })
                                        .text_color(if all_active {
                                            theme_pop.colors.primary
                                        } else {
                                            theme_pop.colors.foreground
                                        })
                                        .truncate()
                                        .child(all_backends_label.clone()),
                                ),
                        )
                        .when(all_active, |el| {
                            el.child(lucide(IconName::Check, 13.0, theme_pop.colors.primary))
                        }),
                );

                for b in all_backends.iter() {
                    let bid = b.backend_id;
                    let active = selected_backend_id == Some(bid);
                    let connected = b.connected;
                    let name = b.backend_name.clone();
                    let app_one = app_entity.clone();
                    list = list.child(
                        h_flex()
                            .id(("pop-backend-item", bid as usize))
                            .px_2p5()
                            .py_1p5()
                            .gap_2()
                            .items_center()
                            .justify_between()
                            .rounded(theme_pop.radius)
                            .cursor_pointer()
                            .bg(if active {
                                list_active
                            } else {
                                hsla(0.0, 0.0, 0.0, 0.0)
                            })
                            .hover(move |st| st.bg(if active { list_active } else { list_hover }))
                            .on_click(cx.listener(move |pop_state, _, window, cx| {
                                app_one.update(cx, |app, cx| {
                                    app.selected_backend_id = Some(bid);
                                    app.request_overview_refresh(true, app.last_is_compact, cx);
                                    cx.notify();
                                });
                                pop_state.dismiss(window, cx);
                            }))
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2()
                                    .min_w_0()
                                    .child(div().size(px(6.5)).flex_shrink_0().rounded_full().bg(
                                        if connected {
                                            theme_pop.colors.success
                                        } else {
                                            theme_pop.colors.muted_foreground
                                        },
                                    ))
                                    .child(
                                        div()
                                            .text_xs()
                                            .font_weight(if active {
                                                FontWeight::SEMIBOLD
                                            } else {
                                                FontWeight::MEDIUM
                                            })
                                            .text_color(if active {
                                                theme_pop.colors.primary
                                            } else {
                                                theme_pop.colors.foreground
                                            })
                                            .truncate()
                                            .child(name),
                                    ),
                            )
                            .when(active, |el| {
                                el.child(lucide(IconName::Check, 13.0, theme_pop.colors.primary))
                            }),
                    );
                }

                let manage_app = app_entity.clone();
                list = list.child(Separator::horizontal()).child(
                    h_flex()
                        .id("pop-manage-backends")
                        .px_2p5()
                        .py_1p5()
                        .gap_2()
                        .items_center()
                        .rounded(theme_pop.radius)
                        .cursor_pointer()
                        .hover(move |st| st.bg(list_hover))
                        .on_click(cx.listener(move |pop_state, _, window, cx| {
                            manage_app.update(cx, |app, cx| {
                                app.core_tab = CoreTab::Backends;
                                app.switch_tab(NavTab::Core, cx);
                            });
                            pop_state.dismiss(window, cx);
                        }))
                        .child(lucide(
                            IconName::Settings2,
                            13.0,
                            theme_pop.colors.muted_foreground,
                        ))
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::MEDIUM)
                                .text_color(theme_pop.colors.muted_foreground)
                                .child(manage_label.clone()),
                        ),
                );

                list
            })
            .into_any_element()
    }

    /// Primary 3-tab segmented `TabBar` (`Overview | Core | Settings`).
    fn render_primary_nav_tabs(
        &self,
        id: &'static str,
        m: &UiMetrics,
        cx: &mut Context<Self>,
    ) -> TabBar {
        let active_idx = match self.active_tab {
            NavTab::Overview => 0,
            NavTab::Core => 1,
            NavTab::Settings => 2,
        };
        let tabs = [
            icon_tab(IconName::Activity, t!("nav.overview").to_string(), m),
            icon_tab(IconName::Cpu, t!("nav.core").to_string(), m),
            icon_tab(IconName::Settings, t!("nav.settings").to_string(), m),
        ];
        let view = cx.entity().clone();
        segmented_tabs(id, m, active_idx, tabs, move |idx, _, cx| {
            let next = match idx {
                0 => NavTab::Overview,
                1 => NavTab::Core,
                _ => NavTab::Settings,
            };
            view.update(cx, |this, cx| this.switch_tab(next, cx));
        })
    }

    #[inline(never)]
    pub fn render_titlebar(
        &self,
        theme: &Theme,
        m: &UiMetrics,
        is_compact: bool,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let core_snap = self.state.core.snapshot();
        let tun_on = core_snap.tun_enabled.unwrap_or(false);
        let theme_setting = self.state.core.config().ui.theme;
        let logo = self.state.icons.logo();
        let sep_h = px((m.titlebar_height.as_f32() * 0.38).round());

        let (theme_icon, theme_label) = match theme_setting {
            ThemeSetting::System => (IconName::Monitor, t!("settings.theme_system")),
            ThemeSetting::Light => (IconName::Sun, t!("settings.theme_light")),
            ThemeSetting::Dark => (IconName::Moon, t!("settings.theme_dark")),
        };
        let lang_tooltip = if self.state.locale().is_zh() {
            format!("{}: 简体中文", t!("settings.language"))
        } else {
            format!("{}: English", t!("settings.language"))
        };

        let left_cluster = titlebar_cluster().child(
            h_flex()
                .items_center()
                .gap_1p5()
                .pr_1()
                .child(img(ImageSource::Render(logo)).size(m.logo_px))
                .child(
                    div()
                        .text_sm()
                        .font_weight(FontWeight::BOLD)
                        .text_color(theme.colors.foreground)
                        .child(t!("app.title").to_string()),
                ),
        );

        let center_nav =
            titlebar_cluster().child(self.render_primary_nav_tabs("tb-nav-tabs", m, cx));

        let proxy_tip = format!(
            "{}: {}",
            t!("core.system_proxy"),
            if core_snap.proxy_enabled {
                t!("common.enabled")
            } else {
                t!("common.disabled")
            }
        );
        let tun_tip = format!(
            "{}: {}",
            t!("core.tun_mode"),
            if tun_on {
                t!("common.enabled")
            } else {
                t!("common.disabled")
            }
        );

        let right_cluster = titlebar_cluster()
            .pr_1p5()
            .when(core_snap.capabilities.supports_system_proxy, |el| {
                el.child(
                    titlebar_toggle_button(
                        "tb-proxy-toggle",
                        theme,
                        cx,
                        m,
                        IconName::Globe,
                        core_snap.proxy_enabled.then_some(theme.colors.success),
                        proxy_tip,
                    )
                    .on_click(cx.listener(|this, _, _, _| {
                        this.toggle_system_proxy();
                    })),
                )
            })
            .child(
                titlebar_toggle_button(
                    "tb-tun-toggle",
                    theme,
                    cx,
                    m,
                    if tun_on {
                        IconName::ShieldCheck
                    } else {
                        IconName::Shield
                    },
                    tun_on.then_some(theme.colors.success),
                    tun_tip,
                )
                .on_click(cx.listener(|this, _, _, _| {
                    this.toggle_tun();
                })),
            )
            .child(div().h(sep_h).mx_0p5().child(Separator::vertical()))
            .child(
                Button::new("tb-theme")
                    .with_size(m.control_size)
                    .ghost()
                    .icon(Icon::new(theme_icon))
                    .tooltip(format!("{}: {theme_label}", t!("settings.theme")))
                    .on_click(cx.listener(|this, _, window, cx| {
                        this.cycle_theme_quick(window, cx);
                    })),
            )
            .child(
                Button::new("tb-lang")
                    .with_size(m.control_size)
                    .ghost()
                    .icon(Icon::new(IconName::Languages))
                    .tooltip(lang_tooltip)
                    .on_click(cx.listener(|this, _, window, cx| {
                        this.toggle_language_quick(window, cx);
                    })),
            );

        let mut bar = TitleBar::new().h(m.titlebar_height).child(left_cluster);
        if !is_compact {
            bar = bar.child(center_nav);
        }
        bar.child(right_cluster).into_any_element()
    }

    #[inline(never)]
    pub fn render_compact_top_nav(
        &self,
        theme: &Theme,
        m: &UiMetrics,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        h_flex()
            .flex_shrink_0()
            .w_full()
            .px_3()
            .py_1p5()
            .items_center()
            .justify_center()
            .bg(theme.colors.sidebar)
            .border_b_1()
            .border_color(theme.colors.border)
            .child(self.render_primary_nav_tabs("compact-nav-tabs", m, cx))
            .into_any_element()
    }

    /// Persistent slim `StatusBar` showing live engine health, backend selector, Proxy/TUN state, and speeds.
    #[inline(never)]
    pub fn render_status_bar(
        &self,
        theme: &Theme,
        is_compact: bool,
        backend_label: String,
        live: &BackendLiveStatus,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let snap = self.state.core.snapshot();
        let cfg = self.state.core.config();
        let tun_on = snap.tun_enabled.unwrap_or(false);

        let running_label = t!("common.running");
        let stopped_label = t!("common.stopped");
        let engine_label = if snap.running {
            if is_compact {
                running_label.to_string()
            } else {
                let ver = if snap.version.is_empty() {
                    "Mihomo"
                } else {
                    &snap.version
                };
                if cfg.core.active_profile.is_empty() {
                    format!("{running_label} · {ver}")
                } else {
                    format!("{running_label} · {ver} · {}", cfg.core.active_profile)
                }
            }
        } else {
            stopped_label.to_string()
        };

        let left_item = h_flex()
            .id("sb-engine-btn")
            .items_center()
            .gap_1p5()
            .px_1p5()
            .py(px(1.0))
            .rounded(px(4.0))
            .cursor_pointer()
            .hover({
                let hover = theme.colors.list_hover;
                move |st| st.bg(hover)
            })
            .on_click(cx.listener(|this, _, _, cx| {
                this.switch_tab(NavTab::Core, cx);
            }))
            .child(div().size(px(6.5)).rounded_full().bg(if snap.running {
                theme.colors.success
            } else {
                theme.colors.muted_foreground
            }))
            .child(div().text_xs().child(engine_label));

        let backend_item = self.render_backend_popover(theme, backend_label, is_compact, cx);

        let update_snap = self.state.updater.snapshot();
        let center_badges = h_flex()
            .items_center()
            .gap_2p5()
            .when(!is_compact && snap.proxy_enabled, |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1()
                        .text_color(theme.colors.success)
                        .child(lucide(IconName::Globe, 11.0, theme.colors.success))
                        .child(t!("core.system_proxy").to_string()),
                )
            })
            .when(!is_compact && tun_on, |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1()
                        .text_color(theme.colors.success)
                        .child(lucide(IconName::ShieldCheck, 11.0, theme.colors.success))
                        .child(t!("core.tun_mode").to_string()),
                )
            })
            .when(
                !is_compact && update_snap.phase == UpdatePhase::Available,
                |el| {
                    let badge = t!("update.status_badge");
                    let ver_label = update_snap
                        .release
                        .as_ref()
                        .map(|r| format!("{badge} · v{}", r.version))
                        .unwrap_or_else(|| badge.to_string());
                    el.child(
                        h_flex()
                            .id("sb-update-btn")
                            .items_center()
                            .gap_1()
                            .px_1p5()
                            .py(px(1.0))
                            .rounded(px(4.0))
                            .cursor_pointer()
                            .text_color(theme.colors.primary)
                            .hover({
                                let hover = theme.colors.list_hover;
                                move |st| st.bg(hover)
                            })
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.settings_tab = SettingsTab::About;
                                this.switch_tab(NavTab::Settings, cx);
                            }))
                            .child(lucide(IconName::Download, 11.0, theme.colors.primary))
                            .child(ver_label),
                    )
                },
            );

        let right_metrics = h_flex()
            .items_center()
            .gap_2p5()
            .child(
                div()
                    .text_color(theme.colors.chart_1)
                    .font_weight(FontWeight::MEDIUM)
                    .child(format!("↓ {}", format_speed(live.download_speed))),
            )
            .child(
                div()
                    .text_color(theme.colors.chart_2)
                    .font_weight(FontWeight::MEDIUM)
                    .child(format!("↑ {}", format_speed(live.upload_speed))),
            )
            .when(!is_compact, |el| {
                el.child(div().h(px(10.0)).child(Separator::vertical()))
                    .child(
                        Button::new("sb-conns-btn")
                            .xsmall()
                            .ghost()
                            .icon(Icon::new(IconName::Network))
                            .label(live.active_connections.to_string())
                            .tooltip(t!("overview.open_webui_hint").to_string())
                            .on_click(cx.listener(|this, _, _, _| {
                                this.open_external_webui();
                            })),
                    )
            });

        StatusBar::new()
            .left(left_item)
            .left(div().h(px(10.0)).child(Separator::vertical()))
            .left(backend_item)
            .child(center_badges)
            .right(right_metrics)
            .into_any_element()
    }
}
