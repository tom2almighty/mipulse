use crate::collector::LiveConnection;
use crate::format::{format_bytes, format_speed};
use crate::i18n;
use crate::mihomo::{
    DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL, DNS_MODE_REDIR_HOST,
};
use crate::ui::components::{
    UiMetrics, card_surface, emoji_text, empty_view, lucide, option_button, page_title, status_tag,
};
use crate::ui::{ConnFilterCacheKey, MiPulseApp};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariant, ButtonVariants};
use gpui_kit::component::input::Input;
use gpui_kit::component::pagination::Pagination;
use gpui_kit::component::scroll::{ScrollableElement, Scrollbar};
use gpui_kit::component::separator::Separator;
use gpui_kit::component::tag::{Tag, TagVariant};
use gpui_kit::component::{
    ActiveTheme, Icon, Sizable, Theme, VirtualListScrollHandle, WindowExt, h_flex, v_flex,
    v_virtual_list,
};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use std::rc::Rc;

#[inline(never)]
pub fn render_connections(
    app: &mut MiPulseApp,
    is_compact: bool,
    viewport: Size<Pixels>,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    let s = i18n::strings(app.state.locale());
    let theme = cx.theme().clone();
    let ui_cfg = app.state.core.config().ui;
    let m = UiMetrics::from_density(ui_cfg.ui_density);
    let query = app
        .conn_search_input
        .read(cx)
        .value()
        .to_string()
        .trim()
        .to_ascii_lowercase();

    let cache_key = ConnFilterCacheKey {
        live_version: if app.conn_paused {
            0
        } else {
            app.state.collector.live_version()
        },
        paused: app.conn_paused,
        paused_rev: app.conn_paused_rev,
        backend_id: app.selected_backend_id,
        dns_filter: app.dns_filter.clone(),
        query: query.clone(),
    };

    if app.conn_cache_key.as_ref() != Some(&cache_key) {
        let source = if app.conn_paused {
            app.conn_paused_snapshot.clone()
        } else {
            app.state
                .collector
                .live_connections(app.selected_backend_id)
        };
        let filtered: Vec<LiveConnection> = source
            .into_iter()
            .filter(|c| {
                let dns_ok = match cache_key.dns_filter.as_str() {
                    "" | "all" => true,
                    DNS_MODE_FAKE_IP => crate::mihomo::is_fake_ip_mode(&c.dns_mode),
                    other => c.dns_mode == other,
                };
                if !dns_ok {
                    return false;
                }
                if cache_key.query.is_empty() {
                    return true;
                }
                c.host.to_ascii_lowercase().contains(&cache_key.query)
                    || c.process.to_ascii_lowercase().contains(&cache_key.query)
                    || c.outbound.to_ascii_lowercase().contains(&cache_key.query)
                    || c.rule_group.to_ascii_lowercase().contains(&cache_key.query)
                    || c.destination_ip
                        .to_ascii_lowercase()
                        .contains(&cache_key.query)
            })
            .collect();
        app.conn_total_down_speed = filtered.iter().map(|c| c.download_speed).sum();
        app.conn_total_up_speed = filtered.iter().map(|c| c.upload_speed).sum();
        app.conn_filtered_cache = Rc::new(filtered);
        app.conn_cache_key = Some(cache_key);
    }

    let filtered_rc = app.conn_filtered_cache.clone();
    let total_down_speed = app.conn_total_down_speed;
    let total_up_speed = app.conn_total_up_speed;

    let total_items = filtered_rc.len();
    let page_size = app.conn_page_size.max(1);
    let total_pages = total_items.div_ceil(page_size).max(1);
    let current_page = app.conn_page.clamp(1, total_pages);
    let start_idx = (current_page - 1) * page_size;
    let end_idx = (start_idx + page_size).min(total_items);
    let page_len = end_idx.saturating_sub(start_idx);

    let sz = m.control_size;
    let title_row = h_flex()
        .flex_wrap()
        .items_center()
        .gap_2p5()
        .child(page_title(&theme, &m, s.connections_title))
        .child(status_tag(total_items.to_string(), TagVariant::Info))
        .when(app.conn_paused, |el| {
            el.child(status_tag(s.conn_paused_badge, TagVariant::Warning))
        })
        .child(
            h_flex()
                .items_center()
                .gap_2()
                .text_xs()
                .child(
                    div()
                        .text_color(theme.colors.chart_1)
                        .font_weight(FontWeight::MEDIUM)
                        .child(format!("↓ {}", format_speed(total_down_speed))),
                )
                .child(
                    div()
                        .text_color(theme.colors.chart_2)
                        .font_weight(FontWeight::MEDIUM)
                        .child(format!("↑ {}", format_speed(total_up_speed))),
                ),
        );

    let pause_btn = {
        let btn = Button::new("conn-pause-toggle")
            .with_size(sz)
            .icon(Icon::new(if app.conn_paused {
                IconName::Play
            } else {
                IconName::Pause
            }))
            .label(if app.conn_paused {
                s.conn_resume
            } else {
                s.conn_pause
            })
            .on_click(cx.listener(|this, _, _, cx| {
                this.toggle_connections_pause(cx);
            }));
        if app.conn_paused {
            btn.primary()
        } else {
            btn.outline()
        }
    };

    let warn_color = theme.colors.danger;
    let controls_row = h_flex()
        .items_center()
        .gap_2()
        .min_w_0()
        .child(
            div()
                .flex_1()
                .min_w(px(if is_compact { 120.0 } else { 230.0 }))
                .child(
                    Input::new(&app.conn_search_input)
                        .prefix(IconName::Search)
                        .cleanable(true)
                        .with_size(sz),
                ),
        )
        .child(pause_btn)
        .child(
            Button::new("close-all-conns")
                .with_size(sz)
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
                                entity_ok.update(cx, |this, cx| {
                                    this.close_all_live_connections(cx);
                                });
                                true
                            })
                    });
                })),
        );

    let header: AnyElement = if is_compact {
        v_flex()
            .w_full()
            .min_w_0()
            .gap_2p5()
            .child(title_row)
            .child(controls_row)
            .into_any_element()
    } else {
        h_flex()
            .w_full()
            .min_w_0()
            .flex_wrap()
            .items_center()
            .justify_between()
            .gap_3()
            .child(title_row)
            .child(controls_row)
            .into_any_element()
    };

    let dns_filters = h_flex()
        .w_full()
        .min_w_0()
        .flex_wrap()
        .items_center()
        .gap_1p5()
        .children(
            [
                ("", s.dns_all, Some(IconName::Funnel)),
                (DNS_MODE_FAKE_IP, s.dns_fakeip, None),
                (DNS_MODE_FAKE_IP_UNRESOLVED, s.dns_unresolved, None),
                (DNS_MODE_NORMAL, s.dns_normal, None),
            ]
            .into_iter()
            .enumerate()
            .map(|(idx, (code, lbl, icon))| {
                let active = app.dns_filter == code;
                option_button(("conn-dns-btn", idx), lbl, active, sz, icon).on_click(cx.listener(
                    move |this, _, _, cx| {
                        this.dns_filter = code.to_string();
                        this.conn_page = 1;
                        this.conn_scroll_handle = VirtualListScrollHandle::new();
                        cx.notify();
                    },
                ))
            }),
        );

    let table_w = (viewport.width.as_f32() - m.page_pad.as_f32() * 2.0).max(320.0);
    let list_body = if page_len == 0 {
        card_surface(&theme)
            .flex_1()
            .items_center()
            .justify_center()
            .child(empty_view(IconName::Network, s.no_data, Some(s.empty_hint)))
            .into_any_element()
    } else if is_compact {
        render_compact_cards(&theme, &m, s, &filtered_rc[start_idx..end_idx], cx)
    } else {
        render_desktop_table(
            app,
            &theme,
            &m,
            s,
            filtered_rc,
            start_idx,
            page_len,
            table_w,
            cx,
        )
    };

    let label_text = |text: String| {
        let base = div().text_color(theme.colors.muted_foreground);
        if m.is_compact_density() {
            base.text_xs()
        } else {
            base.text_sm()
        }
        .child(text)
    };

    let page_size_buttons = h_flex()
        .items_center()
        .gap_1()
        .when(!is_compact, |el| {
            el.child(
                div()
                    .mr_1()
                    .child(label_text(s.conn_page_size_label.to_string())),
            )
        })
        .children([20usize, 50, 100].into_iter().map(|ps| {
            let active = page_size == ps;
            let btn = Button::new(("conn-ps", ps))
                .with_size(sz)
                .label(ps.to_string())
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.conn_page_size = ps;
                    this.conn_page = 1;
                    this.conn_scroll_handle = VirtualListScrollHandle::new();
                    cx.notify();
                }));
            if active { btn.primary() } else { btn.outline() }
        }));

    let pagination_bar = h_flex()
        .flex_shrink_0()
        .w_full()
        .flex_wrap()
        .items_center()
        .justify_between()
        .gap_2()
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .gap_3()
                .child(label_text(s.fmt_conn_showing_range(
                    start_idx + 1,
                    end_idx,
                    total_items,
                )))
                .child(page_size_buttons),
        )
        .child(
            Pagination::new("conns-pagination")
                .with_size(sz)
                .p_0()
                .current_page(current_page)
                .total_pages(total_pages)
                .when(is_compact, |p| p.compact())
                .on_click(cx.listener(|this, page: &usize, _, cx| {
                    this.conn_page = *page;
                    this.conn_scroll_handle = VirtualListScrollHandle::new();
                    cx.notify();
                })),
        );

    let mut root = v_flex().size_full().min_w_0();
    root = if is_compact {
        root.p_3().gap_3()
    } else {
        root.p(m.page_pad).gap(m.section_gap)
    };

    root.child(header)
        .child(dns_filters)
        .child(list_body)
        .when(total_items > 0, |el| el.child(pagination_bar))
}

#[inline(never)]
fn render_compact_cards(
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    filtered: &[LiveConnection],
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    v_flex()
        .flex_1()
        .min_h_0()
        .min_w_0()
        .overflow_y_scrollbar()
        .gap_2()
        .children(filtered.iter().enumerate().map(|(idx, c)| {
            let bid = c.backend_id;
            let cid = c.id.clone();
            let host_port = format_host_port(&c.host, &c.destination_port);

            card_surface(theme)
                .p(m.card_pad)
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
                                        .text_color(theme.colors.foreground)
                                        .truncate()
                                        .child(host_port),
                                )
                                .child(
                                    div()
                                        .text_xs()
                                        .text_color(theme.colors.muted_foreground)
                                        .truncate()
                                        .child(format!(
                                            "{} · {} · {}",
                                            c.process,
                                            c.network.to_ascii_uppercase(),
                                            c.destination_ip
                                        )),
                                ),
                        )
                        .child(
                            Button::new(("close-conn-m", idx))
                                .small()
                                .ghost()
                                .icon(Icon::new(IconName::X))
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    this.close_live_connection(bid, cid.clone(), cx);
                                })),
                        ),
                )
                .child(Separator::horizontal())
                .child(
                    h_flex()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .child(
                            h_flex()
                                .items_center()
                                .gap_1p5()
                                .flex_1()
                                .min_w_0()
                                .child(dns_tag(s, &c.dns_mode))
                                .child(
                                    div()
                                        .flex_1()
                                        .min_w_0()
                                        .text_xs()
                                        .font_weight(FontWeight::MEDIUM)
                                        .text_color(theme.colors.foreground)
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
                                        .text_color(theme.colors.chart_1)
                                        .child(format!("↓{}", format_bytes(c.download))),
                                )
                                .child(
                                    div()
                                        .text_color(theme.colors.chart_2)
                                        .child(format!("↑{}", format_bytes(c.upload))),
                                ),
                        ),
                )
        }))
        .into_any_element()
}

/// Virtualized desktop table powered by GPUI Kit's `v_virtual_list` + `Scrollbar`,
/// keeping rendering cost O(visible_rows) even with thousands of concurrent connections.
/// Progressively hides secondary columns on narrower desktop widths so metrics & actions never clip.
#[inline(never)]
#[allow(clippy::too_many_arguments)]
fn render_desktop_table(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    s: &'static i18n::Strings,
    rows_rc: Rc<Vec<LiveConnection>>,
    start_idx: usize,
    row_count: usize,
    table_w: f32,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let show_rule = table_w >= 980.0;
    let show_dns = table_w >= 860.0;
    let proc_w = if table_w >= 1120.0 { 132.0 } else { 112.0 };
    let outbound_w = if table_w >= 1120.0 { 164.0 } else { 136.0 };

    let row_h = m.conn_row_h;
    let item_sizes = Rc::new(vec![size(px(0.0), px(row_h)); row_count]);
    let scroll_handle = app.conn_scroll_handle.clone();

    let border_col = theme.colors.border.opacity(0.6);
    let hover_col = theme.colors.list_hover;
    let close_hover_col = theme.colors.muted;
    let close_radius = theme.radius;
    let fg_col = theme.colors.foreground;
    let muted_col = theme.colors.muted_foreground;
    let down_col = theme.colors.chart_1;
    let up_col = theme.colors.chart_2;

    let vlist = v_virtual_list(
        cx.entity(),
        "live-conns-vlist",
        item_sizes,
        move |_, range, _, cx| {
            range
                .filter_map(|idx| rows_rc.get(start_idx + idx).map(|c| (idx, c)))
                .map(|(idx, c)| {
                    let bid = c.backend_id;
                    let cid = c.id.clone();
                    let host_port = format_host_port(&c.host, &c.destination_port);

                    let mut row = h_flex()
                        .id(("conn-row", idx))
                        .h(px(row_h))
                        .w_full()
                        .items_center()
                        .px_3p5()
                        .border_b_1()
                        .border_color(border_col)
                        .text_xs()
                        .text_color(fg_col)
                        .hover(move |st| st.bg(hover_col))
                        .child(
                            v_flex()
                                .flex_1()
                                .min_w(px(160.0))
                                .pr_2()
                                .child(
                                    div()
                                        .font_weight(FontWeight::MEDIUM)
                                        .truncate()
                                        .child(host_port),
                                )
                                .child(div().text_color(muted_col).truncate().child(format!(
                                    "{} · {}",
                                    c.network.to_ascii_uppercase(),
                                    c.destination_ip
                                ))),
                        )
                        .child(
                            div()
                                .w(px(proc_w))
                                .pr_2()
                                .truncate()
                                .child(c.process.clone()),
                        )
                        .child(
                            div()
                                .w(px(outbound_w))
                                .pr_2()
                                .font_weight(FontWeight::MEDIUM)
                                .child(emoji_text(&c.outbound)),
                        );

                    if show_rule {
                        row = row.child(
                            div()
                                .w(px(120.0))
                                .pr_2()
                                .text_color(muted_col)
                                .truncate()
                                .child(c.rule_group.clone()),
                        );
                    }
                    if show_dns {
                        row = row.child(
                            h_flex()
                                .w(px(84.0))
                                .items_center()
                                .child(dns_tag(s, &c.dns_mode)),
                        );
                    }

                    row.child(
                        v_flex()
                            .w(px(106.0))
                            .child(
                                div()
                                    .text_color(down_col)
                                    .child(format!("↓ {}", format_speed(c.download_speed))),
                            )
                            .child(
                                div()
                                    .text_color(up_col)
                                    .child(format!("↑ {}", format_speed(c.upload_speed))),
                            ),
                    )
                    .child(
                        v_flex()
                            .w(px(100.0))
                            .child(div().child(format!("↓ {}", format_bytes(c.download))))
                            .child(
                                div()
                                    .text_color(muted_col)
                                    .child(format!("↑ {}", format_bytes(c.upload))),
                            ),
                    )
                    .child(
                        div().w(px(40.0)).flex().justify_end().child(
                            h_flex()
                                .id(("close-conn", idx))
                                .size(px(24.0))
                                .items_center()
                                .justify_center()
                                .rounded(close_radius)
                                .cursor_pointer()
                                .hover(move |st| st.bg(close_hover_col))
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    this.close_live_connection(bid, cid.clone(), cx);
                                }))
                                .child(lucide(IconName::X, 13.0, muted_col)),
                        ),
                    )
                })
                .collect::<Vec<_>>()
        },
    )
    .track_scroll(&scroll_handle);

    let mut head = h_flex()
        .flex_shrink_0()
        .px_3p5()
        .py_2p5()
        .border_b_1()
        .border_color(theme.colors.border)
        .bg(theme.colors.list_head)
        .text_xs()
        .font_weight(FontWeight::SEMIBOLD)
        .text_color(theme.colors.muted_foreground)
        .child(div().flex_1().min_w(px(160.0)).child(s.col_host))
        .child(div().w(px(proc_w)).child(s.col_process))
        .child(div().w(px(outbound_w)).child(s.col_outbound));
    if show_rule {
        head = head.child(div().w(px(120.0)).child(s.col_rule));
    }
    if show_dns {
        head = head.child(div().w(px(84.0)).child(s.col_dns));
    }
    head = head
        .child(div().w(px(106.0)).child(s.col_speed))
        .child(div().w(px(100.0)).child(s.col_traffic))
        .child(div().w(px(40.0)).child(""));

    card_surface(theme)
        .flex_1()
        .min_h_0()
        .overflow_hidden()
        .child(head)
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

fn dns_tag(s: &'static i18n::Strings, mode: &str) -> Tag {
    let (label, variant) = match mode {
        DNS_MODE_FAKE_IP => (s.dns_badge_fakeip, TagVariant::Info),
        DNS_MODE_FAKE_IP_UNRESOLVED => (s.dns_badge_unresolved, TagVariant::Warning),
        DNS_MODE_REDIR_HOST => (s.dns_badge_redir, TagVariant::Primary),
        _ => (s.dns_badge_normal, TagVariant::Success),
    };
    Tag::new()
        .with_variant(variant)
        .outline()
        .xsmall()
        .rounded_full()
        .child(label)
}

fn format_host_port(host: &str, port: &str) -> String {
    if port.is_empty() {
        host.to_string()
    } else {
        format!("{host}:{port}")
    }
}
