use crate::config::AppConfig;
use crate::core_manager::CoreSnapshot;
use crate::i18n;
use crate::platform::{AutostartLevel, AutostartStatus};
use crate::ui::components::{
    UiMetrics, icon_tab, segmented_tabs, setting_group, setting_row, text_tab,
};
use crate::ui::state::MiPulseApp;
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::NumberInput;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::{Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

impl MiPulseApp {
    pub fn apply_autostart(&mut self, level: AutostartLevel, cx: &mut Context<Self>) {
        let locale = self.state.locale();
        let delay = self.autostart_delay_seconds;
        let status = AutostartStatus {
            level,
            delay_seconds: delay,
            has_launch_arg: level != AutostartLevel::Off,
        };
        match self.state.core.set_autostart(status) {
            Ok(()) => self
                .state
                .notify_ok(i18n::fmt_autostart_updated(locale, level, delay)),
            Err(e) => self.state.notify_err(e.to_string()),
        }
        cx.notify();
    }
}

#[inline(never)]
pub(super) fn render_general_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    cfg: &AppConfig,
    snap: &CoreSnapshot,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let autostart = render_autostart_group(app, theme, m, snap, cx);
    let tray = render_tray_behavior_group(theme, m, cfg, app.state.is_tray_available(), cx);

    v_flex()
        .w_full()
        .gap(m.section_gap)
        .child(autostart)
        .child(tray)
        .into_any_element()
}

#[inline(never)]
fn render_autostart_group(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    snap: &CoreSnapshot,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let caps = snap.capabilities;
    let sz = m.control_size;
    let locale = app.state.locale();

    let mut level_tabs = vec![
        text_tab(t!("settings.autostart_off").to_string(), m),
        text_tab(t!("settings.autostart_normal").to_string(), m),
    ];
    if caps.supports_admin_autostart {
        level_tabs.push(icon_tab(
            IconName::ShieldCheck,
            t!("settings.autostart_admin").to_string(),
            m,
        ));
    }

    let selected_idx = match snap.autostart.level {
        AutostartLevel::Off => 0,
        AutostartLevel::Normal => 1,
        AutostartLevel::Admin => {
            if caps.supports_admin_autostart {
                2
            } else {
                1
            }
        }
    };

    let view = cx.entity().clone();
    let supports_admin = caps.supports_admin_autostart;
    let level_control = segmented_tabs(
        "settings-autostart-tabs",
        m,
        selected_idx,
        level_tabs,
        move |idx, _, cx| {
            let level = match idx {
                0 => AutostartLevel::Off,
                1 => AutostartLevel::Normal,
                _ if supports_admin => AutostartLevel::Admin,
                _ => AutostartLevel::Normal,
            };
            view.update(cx, |this, cx| this.apply_autostart(level, cx));
        },
    );

    setting_group(
        "settings-grp-autostart",
        theme,
        m,
        format!(
            "{} · {}",
            t!("settings.autostart_title"),
            caps.platform_name
        ),
    )
    .footer(i18n::tun_privilege_hint(locale, caps.platform))
    .child(setting_row(
        theme,
        t!("settings.autostart_title").to_string(),
        None,
        level_control,
    ))
    .when(caps.supports_autostart_delay, |el| {
        let dirty = snap.autostart.level != AutostartLevel::Off
            && snap.autostart.delay_seconds != app.autostart_delay_seconds;
        let current_level = snap.autostart.level;
        el.child(Separator::horizontal()).child(setting_row(
            theme,
            t!("settings.autostart_delay").to_string(),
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
                                    .child(t!("common.seconds_short").to_string()),
                            ),
                    ),
                )
                .when(dirty, |row| {
                    row.child(
                        Button::new("apply-autostart-delay")
                            .with_size(sz)
                            .primary()
                            .icon(Icon::new(IconName::Check))
                            .label(t!("common.apply").to_string())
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
    cfg: &AppConfig,
    tray_available: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;

    setting_group(
        "settings-grp-tray",
        theme,
        m,
        t!("settings.tray_behavior_title").to_string(),
    )
    .child(setting_row(
        theme,
        t!("settings.close_to_tray").to_string(),
        Some(
            if tray_available {
                t!("settings.close_to_tray_desc")
            } else {
                t!("settings.tray_unavailable_desc")
            }
            .to_string()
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
        t!("settings.autostart_to_tray").to_string(),
        Some(
            if !tray_available {
                t!("settings.tray_unavailable_desc")
            } else if cfg.ui.autostart_to_tray && !cfg.ui.close_to_tray {
                t!("settings.autostart_to_tray_close_warn")
            } else {
                t!("settings.autostart_to_tray_desc")
            }
            .to_string()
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
