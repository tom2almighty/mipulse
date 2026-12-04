use crate::format::format_speed;
use crate::storage::BackendRecord;
use crate::ui::components::{
    UiMetrics, card_surface, empty_view, filter_chip, form_field, section_header, status_tag,
    subtle_surface,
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
pub(super) fn render_backends_card(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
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
            .label(
                if app.add_backend_open {
                    t!("common.cancel")
                } else {
                    t!("backend.add_btn")
                }
                .to_string(),
            )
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

    let name_field = form_field(
        theme,
        t!("backend.name").to_string(),
        Input::new(&app.backend_name_input).with_size(sz),
    )
    .when(!is_compact, |el| el.w(px(160.0)));

    let url_field = form_field(
        theme,
        t!("backend.url").to_string(),
        Input::new(&app.backend_url_input).with_size(sz),
    )
    .flex_1();

    let secret_field = form_field(
        theme,
        t!("backend.secret").to_string(),
        Input::new(&app.backend_secret_input).with_size(sz),
    )
    .when(!is_compact, |el| el.w(px(170.0)));

    let add_btn = Button::new("add-backend-btn")
        .with_size(sz)
        .primary()
        .icon(Icon::new(IconName::Check))
        .label(t!("common.add").to_string())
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
                    this.request_backends_refresh(cx);
                    this.request_overview_refresh(true, this.last_is_compact, cx);
                    this.state.notify_ok(t!("toast.added_backend"));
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
        empty_view(IconName::Server, t!("common.no_data").to_string(), None).into_any_element()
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
                                        st.active_connections,
                                        t!("overview.kpi_active_connections")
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
                        theme.colors.list_active_border
                    } else {
                        theme.colors.border.opacity(0.75)
                    })
                    .bg(if is_selected {
                        theme.colors.list_active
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
                                            t!("common.managed_core_badge").to_string(),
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
                            .gap_2()
                            .flex_shrink_0()
                            .when_some(metrics_block.flatten(), |el, blk| el.child(blk))
                            .child(
                                filter_chip(
                                    ("inspect-backend", bid as usize),
                                    theme,
                                    cx,
                                    if is_selected {
                                        t!("backend.active_view")
                                    } else {
                                        t!("backend.switch_view")
                                    }
                                    .to_string(),
                                    is_selected,
                                    None,
                                    sz,
                                    is_selected.then_some(IconName::Check),
                                )
                                .on_click(cx.listener(
                                    move |this, _, _, cx| {
                                        this.selected_backend_id =
                                            if is_selected { None } else { Some(bid) };
                                        this.request_overview_refresh(
                                            true,
                                            this.last_is_compact,
                                            cx,
                                        );
                                        cx.notify();
                                    },
                                )),
                            )
                            .when(!b.is_managed, |el| {
                                el.child(
                                    Button::new(("del-backend", bid as usize))
                                        .with_size(sz)
                                        .ghost()
                                        .icon(Icon::new(IconName::Trash))
                                        .tooltip(t!("common.delete").to_string())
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
            t!("backend.title").to_string(),
            Some(toggle_btn.into_any_element()),
        ))
        .when(app.add_backend_open, |el| el.child(add_backend_form))
        .child(backend_list)
        .into_any_element()
}
