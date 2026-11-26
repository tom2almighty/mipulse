use crate::collector::LiveConnection;
use crate::format::{format_bytes, format_speed};
use crate::i18n;
use crate::mihomo::{
    DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL, DNS_MODE_REDIR_HOST,
};
use crate::ui::MiPulseApp;
use crate::ui::components::{
    Palette, card_surface, emoji_text, empty_state, icon_tab, lucide, status_pill,
};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariant, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::scroll::{ScrollableElement, Scrollbar};
use gpui_kit::component::tab::{Tab, TabBar};
use gpui_kit::component::{ActiveTheme, Icon, Sizable, WindowExt, h_flex, v_flex, v_virtual_list};
use gpui_kit::*;
use std::rc::Rc;

const DESKTOP_ROW_HEIGHT_PX: f32 = 48.0;

#[inline(never)]
pub fn render_connections(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let ui_cfg = app.state.core.config().ui;
    let p = Palette::from_theme(&theme, &ui_cfg);
    let query = app
        .conn_search_input
        .read(cx)
        .value()
        .to_string()
        .trim()
        .to_ascii_lowercase();

    let all_conns = app
        .state
        .collector
        .live_connections(app.selected_backend_id);
    let filtered: Vec<_> = all_conns
        .into_iter()
        .filter(|c| {
            let dns_ok = match app.dns_filter.as_str() {
                "" | "all" => true,
                DNS_MODE_FAKE_IP => crate::mihomo::is_fake_ip_mode(&c.dns_mode),
                other => c.dns_mode == other,
            };
            if !dns_ok {
                return false;
            }
            if query.is_empty() {
                return true;
            }
            c.host.to_ascii_lowercase().contains(&query)
                || c.process.to_ascii_lowercase().contains(&query)
                || c.outbound.to_ascii_lowercase().contains(&query)
                || c.rule_group.to_ascii_lowercase().contains(&query)
                || c.destination_ip.to_ascii_lowercase().contains(&query)
        })
        .collect();

    let title_row = h_flex()
        .items_center()
        .gap_2()
        .child(
            div()
                .text_xl()
                .font_weight(FontWeight::BOLD)
                .child(s.connections_title),
        )
        .child(status_pill(&p, filtered.len().to_string(), p.info));

    let warn_color = p.danger;
    let controls_row = h_flex()
        .items_center()
        .gap_2()
        .child(
            div()
                .flex_1()
                .min_w(px(if is_compact { 150.0 } else { 240.0 }))
                .child(Input::new(&app.conn_search_input)),
        )
        .child(
            Button::new("close-all-conns")
                .small()
                .danger()
                .icon(Icon::new(IconName::Trash))
                .label(s.close_all_connections)
                .on_click(cx.listener(move |_, _, window, cx| {
                    let app_entity = cx.entity().clone();
                    window.open_alert_dialog(cx, move |alert, _, _| {
                        let entity_ok = app_entity.clone();
                        alert
                            .confirm()
                            .centered()
                            .icon(lucide(IconName::TriangleAlert, 18.0, warn_color))
                            .title(s.confirm_close_all_title)
                            .description(s.confirm_close_all_desc)
                            .ok_text(s.close_all_connections)
                            .ok_variant(ButtonVariant::Danger)
                            .cancel_text(s.cancel)
                            .on_ok(move |_, _, cx| {
                                entity_ok.update(cx, |this, _| {
                                    this.close_all_live_connections();
                                });
                                true
                            })
                    });
                })),
        );

    let header: AnyElement = if is_compact {
        v_flex()
            .gap_2p5()
            .child(title_row)
            .child(controls_row)
            .into_any_element()
    } else {
        h_flex()
            .items_center()
            .justify_between()
            .gap_3()
            .child(title_row)
            .child(controls_row)
            .into_any_element()
    };

    let dns_idx = match app.dns_filter.as_str() {
        DNS_MODE_FAKE_IP => 1,
        DNS_MODE_FAKE_IP_UNRESOLVED => 2,
        DNS_MODE_NORMAL => 3,
        _ => 0,
    };
    let dns_bar = TabBar::new("conn-dns-tabs")
        .segmented()
        .last_empty_space(div())
        .selected_index(dns_idx)
        .child(icon_tab(IconName::Funnel, s.dns_all))
        .child(Tab::new().label(s.dns_fakeip))
        .child(Tab::new().label(s.dns_unresolved))
        .child(Tab::new().label(s.dns_normal))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.dns_filter = match *idx {
                1 => DNS_MODE_FAKE_IP.to_string(),
                2 => DNS_MODE_FAKE_IP_UNRESOLVED.to_string(),
                3 => DNS_MODE_NORMAL.to_string(),
                _ => String::new(),
            };
            cx.notify();
        }));

    let list_body = if filtered.is_empty() {
        card_surface(&p)
            .flex_1()
            .items_center()
            .justify_center()
            .child(empty_state(
                &p,
                IconName::Network,
                s.no_data,
                Some(s.empty_hint),
            ))
            .into_any_element()
    } else if is_compact {
        render_compact_cards(&p, s, filtered, cx)
    } else {
        render_desktop_table(app, &p, s, filtered, cx)
    };

    let mut root = v_flex().size_full();
    root = if is_compact {
        root.px_3().pt_3().pb(px(86.0)).gap_3()
    } else {
        root.p_6().gap_4()
    };

    root.child(header)
        .child(h_flex().justify_start().child(dns_bar))
        .child(list_body)
}

#[inline(never)]
fn render_compact_cards(
    p: &Palette,
    s: &'static i18n::Strings,
    filtered: Vec<LiveConnection>,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    v_flex()
        .flex_1()
        .min_h_0()
        .overflow_y_scrollbar()
        .gap_2()
        .children(filtered.into_iter().take(200).enumerate().map(|(idx, c)| {
            let dns_color = dns_mode_color(p, &c.dns_mode);
            let dns_label = dns_mode_label(s, &c.dns_mode);
            let bid = c.backend_id;
            let cid = c.id.clone();
            let host_port = format_host_port(&c.host, &c.destination_port);

            card_surface(p)
                .p_3()
                .gap_2()
                .child(
                    h_flex()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .child(
                            v_flex()
                                .flex_1()
                                .min_w_0()
                                .child(
                                    div()
                                        .text_xs()
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .truncate()
                                        .child(host_port),
                                )
                                .child(div().text_xs().text_color(p.muted).truncate().child(
                                    format!(
                                        "{} · {} · {}",
                                        c.process,
                                        c.network.to_ascii_uppercase(),
                                        c.destination_ip
                                    ),
                                )),
                        )
                        .child(
                            Button::new(("close-conn-m", idx))
                                .small()
                                .ghost()
                                .icon(Icon::new(IconName::X))
                                .on_click(cx.listener(move |this, _, _, _| {
                                    this.close_live_connection(bid, cid.clone());
                                })),
                        ),
                )
                .child(
                    h_flex()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .pt_1p5()
                        .border_t_1()
                        .border_color(p.border_subtle)
                        .child(
                            h_flex()
                                .items_center()
                                .gap_1p5()
                                .flex_1()
                                .min_w_0()
                                .child(dns_badge(p, dns_label, dns_color))
                                .child(
                                    div()
                                        .flex_1()
                                        .min_w_0()
                                        .text_xs()
                                        .font_weight(FontWeight::MEDIUM)
                                        .child(emoji_text(&c.outbound)),
                                ),
                        )
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2()
                                .flex_shrink_0()
                                .text_xs()
                                .child(
                                    div()
                                        .text_color(p.info)
                                        .child(format!("↓{}", format_bytes(c.download))),
                                )
                                .child(
                                    div()
                                        .text_color(p.success)
                                        .child(format!("↑{}", format_bytes(c.upload))),
                                ),
                        ),
                )
        }))
        .into_any_element()
}

/// Virtualized desktop table powered by GPUI Kit's `v_virtual_list` + `Scrollbar`,
/// keeping rendering cost O(visible_rows) even with thousands of concurrent connections.
#[inline(never)]
fn render_desktop_table(
    app: &MiPulseApp,
    p: &Palette,
    s: &'static i18n::Strings,
    filtered: Vec<LiveConnection>,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let row_count = filtered.len();
    let item_sizes = Rc::new(vec![size(px(0.0), px(DESKTOP_ROW_HEIGHT_PX)); row_count]);
    let rows_rc = Rc::new(filtered);
    let p_copy = *p;
    let scroll_handle = app.conn_scroll_handle.clone();

    let vlist = v_virtual_list(
        cx.entity(),
        "live-conns-vlist",
        item_sizes,
        move |_, range, _, cx| {
            range
                .filter_map(|idx| rows_rc.get(idx).map(|c| (idx, c)))
                .map(|(idx, c)| {
                    let dns_color = dns_mode_color(&p_copy, &c.dns_mode);
                    let bid = c.backend_id;
                    let cid = c.id.clone();
                    let host_port = format_host_port(&c.host, &c.destination_port);

                    h_flex()
                        .h(px(DESKTOP_ROW_HEIGHT_PX))
                        .w_full()
                        .items_center()
                        .px_3p5()
                        .border_b_1()
                        .border_color(p_copy.border_subtle.opacity(0.6))
                        .text_xs()
                        .hover(move |st| st.bg(p_copy.hover))
                        .child(
                            v_flex()
                                .flex_1()
                                .min_w(px(180.0))
                                .pr_2()
                                .child(
                                    div()
                                        .font_weight(FontWeight::MEDIUM)
                                        .truncate()
                                        .child(host_port),
                                )
                                .child(div().text_color(p_copy.muted).truncate().child(format!(
                                    "{} · {}",
                                    c.network.to_ascii_uppercase(),
                                    c.destination_ip
                                ))),
                        )
                        .child(
                            div()
                                .w(px(124.0))
                                .pr_2()
                                .truncate()
                                .child(c.process.clone()),
                        )
                        .child(
                            div()
                                .w(px(156.0))
                                .pr_2()
                                .font_weight(FontWeight::MEDIUM)
                                .child(emoji_text(&c.outbound)),
                        )
                        .child(
                            div()
                                .w(px(124.0))
                                .pr_2()
                                .text_color(p_copy.muted)
                                .truncate()
                                .child(c.rule_group.clone()),
                        )
                        .child(h_flex().w(px(86.0)).items_center().child(dns_badge(
                            &p_copy,
                            dns_mode_label(s, &c.dns_mode),
                            dns_color,
                        )))
                        .child(
                            v_flex()
                                .w(px(110.0))
                                .child(
                                    div()
                                        .text_color(p_copy.info)
                                        .child(format!("↓ {}", format_speed(c.download_speed))),
                                )
                                .child(
                                    div()
                                        .text_color(p_copy.muted)
                                        .child(format!("↑ {}", format_speed(c.upload_speed))),
                                ),
                        )
                        .child(
                            v_flex()
                                .w(px(104.0))
                                .child(div().child(format!("↓ {}", format_bytes(c.download))))
                                .child(
                                    div()
                                        .text_color(p_copy.muted)
                                        .child(format!("↑ {}", format_bytes(c.upload))),
                                ),
                        )
                        .child(
                            div().w(px(44.0)).flex().justify_end().child(
                                Button::new(("close-conn", idx))
                                    .xsmall()
                                    .ghost()
                                    .icon(Icon::new(IconName::X))
                                    .tooltip(s.close_connection)
                                    .on_click(cx.listener(move |this, _, _, _| {
                                        this.close_live_connection(bid, cid.clone());
                                    })),
                            ),
                        )
                })
                .collect::<Vec<_>>()
        },
    )
    .track_scroll(&scroll_handle);

    card_surface(p)
        .flex_1()
        .min_h_0()
        .overflow_hidden()
        .child(
            h_flex()
                .flex_shrink_0()
                .px_3p5()
                .py_2p5()
                .border_b_1()
                .border_color(p.border_subtle)
                .bg(p.card_elevated)
                .text_xs()
                .font_weight(FontWeight::SEMIBOLD)
                .text_color(p.muted)
                .child(div().flex_1().min_w(px(180.0)).child(s.col_host))
                .child(div().w(px(124.0)).child(s.col_process))
                .child(div().w(px(156.0)).child(s.col_outbound))
                .child(div().w(px(124.0)).child(s.col_rule))
                .child(div().w(px(86.0)).child(s.col_dns))
                .child(div().w(px(110.0)).child(s.col_speed))
                .child(div().w(px(104.0)).child(s.col_traffic))
                .child(div().w(px(44.0)).child("")),
        )
        .child(
            div()
                .relative()
                .flex_1()
                .min_h_0()
                .w_full()
                .child(vlist)
                .child(Scrollbar::vertical(&scroll_handle)),
        )
        .into_any_element()
}

fn dns_badge(p: &Palette, label: &'static str, color: Hsla) -> Div {
    h_flex()
        .h(px(22.0))
        .px_2()
        .items_center()
        .justify_center()
        .flex_shrink_0()
        .rounded(p.radius.sm)
        .bg(color.opacity(if p.is_dark { 0.18 } else { 0.13 }))
        .child(
            div()
                .text_xs()
                .line_height(px(14.0))
                .font_weight(FontWeight::MEDIUM)
                .text_color(color)
                .child(label),
        )
}

fn dns_mode_label(s: &'static i18n::Strings, mode: &str) -> &'static str {
    match mode {
        DNS_MODE_FAKE_IP => s.dns_badge_fakeip,
        DNS_MODE_FAKE_IP_UNRESOLVED => s.dns_badge_unresolved,
        DNS_MODE_REDIR_HOST => s.dns_badge_redir,
        _ => s.dns_badge_normal,
    }
}

fn dns_mode_color(p: &Palette, mode: &str) -> Hsla {
    match mode {
        DNS_MODE_FAKE_IP => p.info,
        DNS_MODE_FAKE_IP_UNRESOLVED => p.warning,
        DNS_MODE_REDIR_HOST => p.violet,
        _ => p.success,
    }
}

fn format_host_port(host: &str, port: &str) -> String {
    if port.is_empty() {
        host.to_string()
    } else {
        format!("{host}:{port}")
    }
}
