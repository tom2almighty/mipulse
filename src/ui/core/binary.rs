use crate::config::AppConfig;
use crate::ui::components::{UiMetrics, card_surface, section_header, setting_row};
use crate::ui::state::MiPulseApp;
use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::switch::Switch;
use gpui_kit::component::{Icon, Sizable, Theme, h_flex, v_flex};
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub(super) fn render_binary_card(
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

    card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .gap(m.group_gap)
        .child(section_header(
            theme,
            m,
            IconName::FolderCog,
            theme.colors.chart_3,
            t!("core.binary_path").to_string(),
            None,
        ))
        .child(binary_form)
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
