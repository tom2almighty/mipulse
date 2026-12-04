use crate::config::{AppConfig, ProfileConfig, ProfileKind};
use crate::ui::components::{
    UiMetrics, card_surface, emoji_text, empty_view, form_field, icon_tab, lucide, section_header,
    segmented_tabs, setting_row, status_tag, subtle_surface,
};
use crate::ui::state::MiPulseApp;
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub(super) fn render_profiles_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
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
            .label(
                if app.add_profile_open {
                    t!("common.cancel")
                } else {
                    t!("profile.add_btn")
                }
                .to_string(),
            )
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

    let view = cx.entity().clone();
    let kind_toggle = segmented_tabs(
        "prof-kind-tabs",
        m,
        match app.new_profile_kind {
            ProfileKind::Local => 0,
            ProfileKind::Url => 1,
        },
        [
            icon_tab(IconName::FileCode, t!("profile.local").to_string(), m),
            icon_tab(IconName::Link, t!("profile.url").to_string(), m),
        ],
        move |idx, _, cx| {
            view.update(cx, |this, cx| {
                this.new_profile_kind = if idx == 0 {
                    ProfileKind::Local
                } else {
                    ProfileKind::Url
                };
                cx.notify();
            });
        },
    );

    let name_field = form_field(
        theme,
        t!("profile.name").to_string(),
        Input::new(&app.profile_name_input).with_size(sz),
    )
    .when(!is_compact, |el| el.w(px(180.0)));

    let src_field = form_field(
        theme,
        t!("profile.source").to_string(),
        Input::new(&app.profile_source_input).with_size(sz),
    )
    .flex_1();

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
                    .label(t!("core.browse").to_string())
                    .on_click(cx.listener(|_, _, window, cx| {
                        let prompt_title = t!("pick.yaml_prompt").to_string();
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
                .label(t!("common.add").to_string())
                .on_click(cx.listener(|this, _, window, cx| {
                    let name = this.profile_name_input.read(cx).value().trim().to_string();
                    let src = this
                        .profile_source_input
                        .read(cx)
                        .value()
                        .trim()
                        .to_string();
                    if name.is_empty() || src.is_empty() {
                        this.state.notify_err(t!("toast.profile_fields_required"));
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
                            this.state
                                .notify_ok(t!("toast.saved_profile", name = &name));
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
        .child(setting_row(
            theme,
            t!("profile.type_label").to_string(),
            None,
            kind_toggle,
        ))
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
        empty_view(IconName::FileText, t!("common.no_data").to_string(), None).into_any_element()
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
                        format!("{} · {}", t!("profile.local"), prof.path),
                    ),
                    ProfileKind::Url => (
                        IconName::Link,
                        format!("{} · {}", t!("profile.url"), prof.url),
                    ),
                };

                h_flex()
                    .items_center()
                    .justify_between()
                    .gap_3()
                    .p(m.card_pad)
                    .rounded(theme.radius)
                    .border_1()
                    .border_color(if is_active {
                        theme.colors.list_active_border
                    } else {
                        theme.colors.border.opacity(0.75)
                    })
                    .bg(if is_active {
                        theme.colors.list_active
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
                                                    t!("profile.active_badge").to_string(),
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
                                        .outline()
                                        .label(t!("profile.activate").to_string())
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
                                    .tooltip(t!("common.delete").to_string())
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
            t!("profile.title").to_string(),
            Some(toggle_btn.into_any_element()),
        ))
        .when(app.add_profile_open, |el| el.child(add_form_el))
        .child(profile_list)
        .into_any_element()
}
