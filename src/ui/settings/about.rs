use crate::config::APP_VERSION;
use crate::format::format_bytes;
use crate::ui::components::{
    UiMetrics, card_surface, page_title, progress_bar, setting_group, setting_row, status_tag,
    subtle_surface,
};
use crate::ui::state::MiPulseApp;
use crate::updater::{GITHUB_REPO_URL, UpdatePhase};
use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::description_list::DescriptionList;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::*;
use rust_i18n::t;
use std::time::Duration;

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

#[inline(never)]
pub(super) fn render_about_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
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
        .item(
            t!("about.version").to_string(),
            format!("v{APP_VERSION}"),
            1,
        )
        .item(t!("about.license").to_string(), "AGPL-3.0-only", 1)
        .item(
            t!("about.tech_stack").to_string(),
            "Rust · GPUI Kit · Tokio · SQLite",
            2,
        );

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
                                        .child(page_title(theme, m, t!("app.title").to_string()))
                                        .child(status_tag(
                                            format!("v{APP_VERSION}"),
                                            TagVariant::Info,
                                        )),
                                )
                                .child(
                                    div()
                                        .text_xs()
                                        .text_color(theme.colors.muted_foreground)
                                        .child(t!("app.subtitle").to_string()),
                                ),
                        ),
                )
                .child(
                    Button::new("about-open-github")
                        .with_size(sz)
                        .outline()
                        .icon(Icon::new(IconName::ExternalLink))
                        .label(t!("about.open_github").to_string())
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
                .child(t!("about.description").to_string()),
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
            .child(t!("update.checking").to_string())
            .into_any_element(),
        UpdatePhase::UpToDate => {
            status_tag(t!("update.up_to_date").to_string(), TagVariant::Success).into_any_element()
        }
        UpdatePhase::Available => {
            let ver = update_snap
                .release
                .as_ref()
                .map(|r| r.version.as_str())
                .unwrap_or("");
            status_tag(
                format!("{} · v{ver}", t!("update.available_title")),
                TagVariant::Info,
            )
            .into_any_element()
        }
        UpdatePhase::Downloading { .. } => div()
            .text_xs()
            .text_color(theme.colors.primary)
            .child(t!("update.downloading").to_string())
            .into_any_element(),
        UpdatePhase::Installing => div()
            .text_xs()
            .text_color(theme.colors.primary)
            .child(t!("update.installing").to_string())
            .into_any_element(),
        UpdatePhase::Error(err) => status_tag(
            format!("{}{err}", t!("update.failed_prefix")),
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
        .label(t!("update.check_btn").to_string())
        .disabled(is_busy)
        .on_click(cx.listener(|this, _, _, cx| {
            let state = this.state.clone();
            let updater = state.updater.clone();
            let loc = state.locale().code();
            let handle = this.state.runtime.spawn(async move {
                match updater.check_for_updates(false).await {
                    Ok(snap) => {
                        if let Some(rel) = snap.release {
                            state.notify_ok(t!(
                                "toast.update_available",
                                locale = loc,
                                version = &rel.version
                            ));
                        } else {
                            state.notify_ok(t!(
                                "toast.update_up_to_date",
                                locale = loc,
                                version = APP_VERSION
                            ));
                        }
                    }
                    Err(e) => {
                        state
                            .notify_err(format!("{}{e}", t!("update.failed_prefix", locale = loc)));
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
                    .label(t!("update.install_btn").to_string())
                    .on_click(cx.listener(|this, _, _, cx| {
                        let state = this.state.clone();
                        let updater = state.updater.clone();
                        let collector = state.collector.clone();
                        let loc = state.locale().code();
                        let handle = this.state.runtime.spawn(async move {
                            if let Err(e) = updater.download_and_install(collector).await {
                                state.notify_err(format!(
                                    "{}{e}",
                                    t!("update.failed_prefix", locale = loc)
                                ));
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
                    .label(t!("update.open_release_btn").to_string())
                    .on_click(move |_, _, _| {
                        if let Err(e) = open::that(&url) {
                            state_for_rel.notify_err(e.to_string());
                        }
                    }),
            );
        }
    }

    let mut update_card = setting_group(
        "settings-grp-update",
        theme,
        m,
        t!("update.section_title").to_string(),
    )
    .child(setting_row(
        theme,
        t!("update.auto_check").to_string(),
        Some(t!("update.auto_check_desc").to_string().into()),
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
                    .child(t!("update.manual_hint").to_string()),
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
