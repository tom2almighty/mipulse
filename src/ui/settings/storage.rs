use crate::format::{format_bytes, format_timestamp_tooltip};
use crate::storage::{DAILY_BUCKET_MS, StorageStats};
use crate::ui::components::{
    UiMetrics, card_surface, lucide, section_header, segmented_tabs, setting_group, setting_row,
    subtle_surface, text_tab,
};
use crate::ui::state::{MiPulseApp, date_time_to_ms_range};
use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::button::{Button, ButtonVariant, ButtonVariants};
use gpui_kit::component::date_picker::DatePicker;
use gpui_kit::component::separator::Separator;
use gpui_kit::component::{Icon, Sizable, Theme, WindowExt, h_flex, v_flex};
use gpui_kit::*;
use rust_i18n::t;

fn format_count(n: i64) -> String {
    let raw = n.max(0).to_string();
    let bytes = raw.as_bytes();
    let mut out = String::with_capacity(raw.len() + raw.len() / 3);
    for (i, &b) in bytes.iter().enumerate() {
        if i > 0 && (bytes.len() - i).is_multiple_of(3) {
            out.push(',');
        }
        out.push(b as char);
    }
    out
}

#[inline(never)]
pub(super) fn render_storage_tab(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    db_stats: StorageStats,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let db_path_display = app.state.paths.db_path.display().to_string();
    let data_dir = app.state.paths.data_dir.clone();
    let state_for_open = app.state.clone();

    let metric_tile =
        |icon: IconName, accent: Hsla, label: String, value: String, sub: Option<String>| {
            let mut col = v_flex()
                .flex_1()
                .min_w_0()
                .px_3()
                .py_2()
                .gap_1()
                .child(
                    h_flex()
                        .items_center()
                        .gap_1p5()
                        .child(lucide(icon, 13.0, accent))
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::MEDIUM)
                                .text_color(theme.colors.muted_foreground)
                                .truncate()
                                .child(label),
                        ),
                )
                .child(
                    div()
                        .text_lg()
                        .font_weight(FontWeight::BOLD)
                        .text_color(theme.colors.foreground)
                        .truncate()
                        .child(value),
                );
            if let Some(s_text) = sub {
                col = col.child(
                    div()
                        .text_xs()
                        .text_color(theme.colors.muted_foreground)
                        .truncate()
                        .child(s_text),
                );
            }
            col
        };

    let total_disk_bytes = (db_stats.db_size_bytes + db_stats.wal_size_bytes) as i64;
    let db_sub = format!(
        "DB {} · WAL {}",
        format_bytes(db_stats.db_size_bytes as i64),
        format_bytes(db_stats.wal_size_bytes as i64)
    );

    let tile_size = metric_tile(
        IconName::HardDrive,
        theme.colors.chart_1,
        t!("storage.db_size").to_string(),
        format_bytes(total_disk_bytes),
        Some(db_sub),
    );
    let tile_detail = metric_tile(
        IconName::Clock,
        theme.colors.chart_2,
        t!("storage.detail_rows").to_string(),
        format_count(db_stats.detail_row_count),
        None,
    );
    let tile_summary = metric_tile(
        IconName::Calendar,
        theme.colors.chart_3,
        t!("storage.summary_rows").to_string(),
        format_count(db_stats.summary_row_count),
        None,
    );

    let metrics_strip: AnyElement = if is_compact {
        subtle_surface(theme)
            .w_full()
            .p_1()
            .child(tile_size)
            .child(Separator::horizontal())
            .child(
                h_flex()
                    .w_full()
                    .items_stretch()
                    .child(tile_detail)
                    .child(div().py_2().child(Separator::vertical()))
                    .child(tile_summary),
            )
            .into_any_element()
    } else {
        subtle_surface(theme)
            .w_full()
            .py_1()
            .child(
                h_flex()
                    .w_full()
                    .items_stretch()
                    .child(tile_size)
                    .child(div().py_2().child(Separator::vertical()))
                    .child(tile_detail)
                    .child(div().py_2().child(Separator::vertical()))
                    .child(tile_summary),
            )
            .into_any_element()
    };

    let path_row = h_flex()
        .w_full()
        .min_w_0()
        .items_center()
        .justify_between()
        .gap_2()
        .child(
            h_flex()
                .items_center()
                .gap_2()
                .flex_1()
                .min_w_0()
                .text_xs()
                .child(
                    div()
                        .flex_shrink_0()
                        .font_weight(FontWeight::MEDIUM)
                        .text_color(theme.colors.muted_foreground)
                        .child(t!("storage.db_path").to_string()),
                )
                .child(
                    div()
                        .flex_1()
                        .min_w_0()
                        .text_color(theme.colors.foreground)
                        .truncate()
                        .child(db_path_display),
                ),
        )
        .child(
            Button::new("storage-open-dir")
                .xsmall()
                .ghost()
                .icon(Icon::new(IconName::FolderOpen))
                .on_click(move |_, _, _| {
                    if let Err(e) = open::that(&data_dir) {
                        state_for_open.notify_err(e.to_string());
                    }
                }),
        );

    let cfg = app.state.core.config();
    let oldest_ts = [db_stats.oldest_detail_ts, db_stats.oldest_summary_ts]
        .into_iter()
        .filter(|&t| t > 0)
        .min()
        .unwrap_or(0);
    let span_text = if oldest_ts > 0 && db_stats.newest_ts > 0 {
        format!(
            "{} → {}",
            format_timestamp_tooltip(oldest_ts, true),
            format_timestamp_tooltip(db_stats.newest_ts, true)
        )
    } else {
        "-".to_string()
    };

    let span_row = h_flex()
        .w_full()
        .min_w_0()
        .items_center()
        .justify_between()
        .gap_2()
        .text_xs()
        .child(
            div()
                .font_weight(FontWeight::MEDIUM)
                .text_color(theme.colors.muted_foreground)
                .child(t!("storage.time_span").to_string()),
        )
        .child(
            div()
                .text_color(theme.colors.foreground)
                .truncate()
                .child(span_text),
        );

    let retention_options = [7u32, 30, 90, 365];
    let retention_idx = retention_options
        .iter()
        .position(|&d| d == cfg.monitor.retention_days)
        .unwrap_or(1);
    let view_ret = cx.entity().clone();
    let retention_tabs = segmented_tabs(
        "storage-retention-tabs",
        m,
        retention_idx,
        retention_options
            .into_iter()
            .map(|days| text_tab(t!("storage.retention_days", days = days).to_string(), m)),
        move |idx, _, cx| {
            let days = retention_options[idx.min(retention_options.len() - 1)];
            view_ret.update(cx, |this, cx| {
                let mut next = this.state.core.config();
                next.monitor.retention_days = days;
                let _ = this.state.core.save_config(next);
                cx.notify();
            });
        },
    );

    let summary_group = setting_group(
        "settings-grp-storage",
        theme,
        m,
        t!("storage.title").to_string(),
    )
    .child(metrics_strip)
    .child(span_row)
    .child(path_row)
    .child(Separator::horizontal())
    .child(setting_row(
        theme,
        t!("storage.retention_title").to_string(),
        None,
        retention_tabs,
    ))
    .child(Separator::horizontal())
    .child(
        h_flex()
            .flex_wrap()
            .gap_2()
            .child(
                Button::new("storage-flush")
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::RefreshCw))
                    .label(t!("storage.flush").to_string())
                    .on_click(cx.listener(|this, _, _, cx| {
                        let state = this.state.clone();
                        cx.spawn(async move |this, cx| {
                            let res = cx
                                .background_executor()
                                .spawn(async move { state.collector.flush_all_buckets() })
                                .await;
                            let _ = this.update(cx, |app, cx| {
                                match res {
                                    Ok(()) => app.state.notify_ok(t!("toast.flushed_buffer")),
                                    Err(e) => app.state.notify_err(e.to_string()),
                                }
                                app.request_storage_stats_refresh(cx);
                                app.request_overview_refresh(true, app.last_is_compact, cx);
                                cx.notify();
                            });
                        })
                        .detach();
                    })),
            )
            .child(
                Button::new("storage-vacuum")
                    .with_size(sz)
                    .outline()
                    .icon(Icon::new(IconName::Sparkles))
                    .label(t!("storage.vacuum").to_string())
                    .on_click(cx.listener(|this, _, _, cx| {
                        let state = this.state.clone();
                        cx.spawn(async move |this, cx| {
                            let res = cx
                                .background_executor()
                                .spawn(async move { state.storage.vacuum() })
                                .await;
                            let _ = this.update(cx, |app, cx| {
                                match res {
                                    Ok((before, after)) => {
                                        let b = format_bytes(before as i64);
                                        let a = format_bytes(after as i64);
                                        app.state.notify_ok(t!(
                                            "toast.vacuum_done",
                                            before = b,
                                            after = a
                                        ));
                                    }
                                    Err(e) => app.state.notify_err(e.to_string()),
                                }
                                app.request_storage_stats_refresh(cx);
                                cx.notify();
                            });
                        })
                        .detach();
                    })),
            ),
    );

    let scope_id = app.storage_cleanup_backend_id;
    let scope_name = scope_id
        .and_then(|bid| app.backends_cache.iter().find(|b| b.id == bid))
        .map(|b| b.name.clone())
        .unwrap_or_else(|| t!("common.all_backends").to_string());
    let danger_col = theme.colors.danger;

    let has_selected_range =
        date_time_to_ms_range(app.storage_date_picker.read(cx).date_time()).is_some();
    let range_picker = DatePicker::new(&app.storage_date_picker)
        .with_size(sz)
        .cleanable(true)
        .placeholder(t!("storage.range_placeholder").to_string());
    let clear_range_scope = scope_name.clone();
    let clear_range_btn = Button::new("storage-clear-range")
        .with_size(sz)
        .danger()
        .disabled(!has_selected_range)
        .icon(Icon::new(IconName::Trash))
        .label(t!("storage.clear_range").to_string())
        .on_click(cx.listener(move |this, _, window, cx| {
            let dt = this.storage_date_picker.read(cx).date_time();
            let Some((s_ms, e_ms)) = date_time_to_ms_range(dt) else {
                this.state.notify_err(t!("storage.range_required"));
                cx.notify();
                return;
            };
            let range_text = dt
                .format("%Y-%m-%d")
                .map(|v| v.to_string())
                .unwrap_or_default();
            let desc = format!(
                "{} {} ({clear_range_scope})",
                t!("storage.confirm_clear_range_desc"),
                range_text
            );
            let app_entity = cx.entity().clone();
            open_cleanup_confirm(
                window,
                cx,
                app_entity,
                danger_col,
                t!("storage.confirm_clear_range_title").to_string(),
                desc,
                t!("storage.clear_range").to_string(),
                t!("common.cancel").to_string(),
                Some(s_ms),
                Some(e_ms),
                None,
            );
        }));

    let range_inputs: AnyElement = if is_compact {
        v_flex()
            .gap_2()
            .child(range_picker)
            .child(h_flex().justify_end().child(clear_range_btn))
            .into_any_element()
    } else {
        h_flex()
            .gap_2()
            .items_center()
            .child(div().flex_1().min_w_0().child(range_picker))
            .child(clear_range_btn)
            .into_any_element()
    };

    let clear_all_btn = {
        let scope_label = scope_name.clone();
        Button::new("storage-clear")
            .with_size(sz)
            .danger()
            .icon(Icon::new(IconName::Trash))
            .label(t!("storage.clear_all").to_string())
            .on_click(cx.listener(move |_, _, window, cx| {
                let app_entity = cx.entity().clone();
                let desc = format!("{} ({scope_label})", t!("storage.confirm_clear_all_desc"));
                open_cleanup_confirm(
                    window,
                    cx,
                    app_entity,
                    danger_col,
                    t!("storage.confirm_clear_all_title").to_string(),
                    desc,
                    t!("storage.clear_all").to_string(),
                    t!("common.cancel").to_string(),
                    None,
                    None,
                    None,
                );
            }))
    };

    let scope_row = (app.backends_cache.len() > 1).then(|| {
        let mut scope_ids: Vec<Option<i64>> = vec![None];
        let mut tabs = vec![text_tab(t!("common.all_backends").to_string(), m)];
        for b in &app.backends_cache {
            scope_ids.push(Some(b.id));
            tabs.push(text_tab(b.name.clone(), m));
        }
        let selected_idx = scope_ids.iter().position(|&id| id == scope_id).unwrap_or(0);
        let view_scope = cx.entity().clone();
        let scope_tabs = segmented_tabs(
            "storage-scope-tabs",
            m,
            selected_idx,
            tabs,
            move |idx, _, cx| {
                let next_id = scope_ids.get(idx).copied().flatten();
                view_scope.update(cx, |this, cx| {
                    this.storage_cleanup_backend_id = next_id;
                    cx.notify();
                });
            },
        );
        setting_row(
            theme,
            t!("storage.cleanup_scope").to_string(),
            None,
            scope_tabs,
        )
    });

    let mut cleanup_card = card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .gap(m.group_gap)
        .border_color(danger_col.opacity(0.45))
        .child(section_header(
            theme,
            m,
            IconName::TriangleAlert,
            danger_col,
            t!("storage.cleanup_title").to_string(),
            None,
        ));
    if let Some(row) = scope_row {
        cleanup_card = cleanup_card.child(row).child(Separator::horizontal());
    }
    let cleanup_card = cleanup_card
        .child(
            h_flex()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_2()
                .child(
                    h_flex().flex_wrap().gap_2().children(
                        [
                            (7i64, t!("storage.older_7d").to_string()),
                            (30, t!("storage.older_30d").to_string()),
                            (90, t!("storage.older_90d").to_string()),
                        ]
                        .into_iter()
                        .enumerate()
                        .map(|(idx, (days, lbl))| {
                            let scope_label = scope_name.clone();
                            let lbl_click = lbl.clone();
                            Button::new(("storage-older", idx))
                                .with_size(sz)
                                .outline()
                                .label(lbl)
                                .on_click(cx.listener(move |_, _, window, cx| {
                                    let cutoff = chrono::Utc::now().timestamp_millis()
                                        - days * DAILY_BUCKET_MS;
                                    let app_entity = cx.entity().clone();
                                    let desc = format!(
                                        "{} {lbl_click} ({scope_label})",
                                        t!("storage.confirm_clear_range_desc"),
                                    );
                                    open_cleanup_confirm(
                                        window,
                                        cx,
                                        app_entity,
                                        danger_col,
                                        t!("storage.confirm_clear_range_title").to_string(),
                                        desc,
                                        lbl_click.clone(),
                                        t!("common.cancel").to_string(),
                                        None,
                                        Some(cutoff),
                                        Some(days),
                                    );
                                }))
                        }),
                    ),
                )
                .child(clear_all_btn),
        )
        .child(Separator::horizontal())
        .child(range_inputs);

    v_flex()
        .gap(m.section_gap)
        .child(summary_group)
        .child(cleanup_card)
        .into_any_element()
}

#[allow(clippy::too_many_arguments)]
fn open_cleanup_confirm(
    window: &mut Window,
    cx: &mut App,
    app_entity: Entity<MiPulseApp>,
    danger_col: Hsla,
    title: String,
    desc: String,
    ok_label: String,
    cancel_label: String,
    start_ms: Option<i64>,
    end_ms: Option<i64>,
    days_toast: Option<i64>,
) {
    window.open_alert_dialog(cx, move |alert, _, _| {
        let entity_ok = app_entity.clone();
        alert
            .confirm()
            .centered()
            .icon(lucide(IconName::TriangleAlert, 18.0, danger_col))
            .title(title.clone())
            .description(desc.clone())
            .ok_text(ok_label.clone())
            .ok_variant(ButtonVariant::Danger)
            .cancel_text(cancel_label.clone())
            .on_ok(move |_, _, cx| {
                entity_ok.update(cx, |this, cx| {
                    let state = this.state.clone();
                    let target_bid = this.storage_cleanup_backend_id;
                    cx.spawn(async move |this, cx| {
                        let res = cx
                            .background_executor()
                            .spawn(async move {
                                if start_ms.is_none() && end_ms.is_none() {
                                    state.collector.clear_buffer(target_bid);
                                    state.storage.clear_traffic(target_bid).map(|()| None)
                                } else {
                                    state
                                        .collector
                                        .clear_buffer_range(target_bid, start_ms, end_ms);
                                    state
                                        .storage
                                        .clear_traffic_range(target_bid, start_ms, end_ms)
                                        .map(Some)
                                }
                            })
                            .await;
                        let _ = this.update(cx, |app, cx| {
                            match res {
                                Ok(None) => app.state.notify_ok(t!("toast.cleared_all_traffic")),
                                Ok(Some((d_det, d_sum))) => {
                                    let msg = if let Some(d) = days_toast {
                                        t!(
                                            "toast.deleted_older_rows",
                                            detail = d_det,
                                            daily = d_sum,
                                            days = d
                                        )
                                    } else {
                                        t!(
                                            "toast.deleted_range_rows",
                                            detail = d_det,
                                            daily = d_sum
                                        )
                                    };
                                    app.state.notify_ok(msg);
                                }
                                Err(e) => app.state.notify_err(e.to_string()),
                            }
                            app.state.collector.bump_data_version();
                            app.request_storage_stats_refresh(cx);
                            app.request_overview_refresh(true, app.last_is_compact, cx);
                            cx.notify();
                        });
                    })
                    .detach();
                });
                true
            })
    });
}
