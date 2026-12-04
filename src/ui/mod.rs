pub mod actions;
pub mod charts;
pub mod components;
mod core;
mod overview;
mod settings;
pub mod shell;
pub mod state;

pub use state::MiPulseApp;

use crate::app_state::AppState;
use crate::config::{ProfileKind, RadiusPreset, ThemePreset, ThemeSetting, UiDensity};
use crate::i18n;
use crate::storage::{
    Dimension, FlowKind, OverviewAnalyticsSnapshot, OverviewTrendSnapshot, SortBy, StorageStats,
};
use crate::theme::{apply_ui_theme, hsla_to_hex, parse_hex_color};
use components::{COMPACT_BREAKPOINT_PX, UiMetrics};
use gpui_kit::component::color_picker::{ColorPickerEvent, ColorPickerState};
use gpui_kit::component::date_picker::{DatePickerEvent, DatePickerState};
use gpui_kit::component::input::{InputEvent, InputState};
use gpui_kit::component::notification::Notification;
use gpui_kit::component::select::{SearchableVec, SelectEvent, SelectState};
use gpui_kit::component::slider::{SliderEvent, SliderState};
use gpui_kit::component::{ActiveTheme, IndexPath, VirtualListScrollHandle, WindowExt, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;
use state::{
    CoreTab, DnsFilterOption, ExplorerViewMode, NavTab, OverviewInsightTab, OverviewSubTab,
    SettingsTab, ThemePresetOption, TimeRange, TrendChartKind, TrendMetric,
    build_dns_filter_options, build_theme_preset_options, date_time_to_ms_range,
};
use std::time::Duration;

impl MiPulseApp {
    pub fn new(state: AppState, window: &mut Window, cx: &mut Context<Self>) -> Self {
        window.set_window_title(crate::config::APP_NAME);
        i18n::sync_locale(state.locale());
        let cfg = state.core.config();
        let core_path = cfg.core.path.clone();
        let core_settings_open = core_path.trim().is_empty();

        let explorer_search_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder(t!("explorer.search_placeholder").to_string())
        });
        let core_path_input = cx.new(|cx| {
            InputState::new(window, cx)
                .placeholder(t!("core.path_placeholder").to_string())
                .default_value(core_path)
        });
        let sys_proxy_host_input = cx.new(|cx| {
            InputState::new(window, cx)
                .placeholder(crate::config::DEFAULT_PROXY_HOST)
                .default_value(cfg.system_proxy.host.clone())
        });
        let sys_proxy_port_input = cx.new(|cx| {
            InputState::new(window, cx)
                .placeholder("0")
                .default_value(cfg.system_proxy.port.to_string())
        });
        let sys_proxy_bypass_input = cx.new(|cx| {
            InputState::new(window, cx)
                .placeholder(crate::config::DEFAULT_PROXY_BYPASS)
                .default_value(cfg.system_proxy.bypass.clone())
        });
        let profile_name_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(t!("profile.name").to_string()));
        let profile_source_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(t!("profile.source").to_string()));
        let backend_name_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(t!("backend.name").to_string()));
        let backend_url_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder(t!("backend.url_placeholder").to_string())
        });
        let backend_secret_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(t!("backend.secret").to_string()));

        let data_date_picker = cx.new(|cx| {
            DatePickerState::range(window, cx)
                .date_format("%Y-%m-%d")
                .number_of_months(2)
        });
        let storage_date_picker = cx.new(|cx| {
            DatePickerState::range(window, cx)
                .date_format("%Y-%m-%d")
                .number_of_months(2)
        });

        let font_default_sentinel = t!("settings.font_system_default").to_string();
        let trimmed_font = cfg.ui.font_family.trim().to_string();
        let mut font_options = Vec::with_capacity(2);
        font_options.push(font_default_sentinel.clone());
        if !trimmed_font.is_empty() {
            font_options.push(trimmed_font.clone());
        }
        let selected_font_idx = if trimmed_font.is_empty() {
            Some(IndexPath::default().row(0))
        } else {
            Some(IndexPath::default().row(1))
        };
        let font_select = cx.new(|cx| {
            SelectState::new(
                SearchableVec::new(font_options),
                selected_font_idx,
                window,
                cx,
            )
            .searchable(true)
        });

        let (preset_options, selected_preset_row) = build_theme_preset_options(
            state.locale().is_zh(),
            &cfg.ui.custom_primary_hex,
            cfg.ui.theme_preset,
        );
        let theme_preset_select = cx.new(|cx| {
            SelectState::new(
                SearchableVec::new(preset_options),
                Some(IndexPath::default().row(selected_preset_row)),
                window,
                cx,
            )
        });

        let (dns_options, selected_dns_row) = build_dns_filter_options("");
        let dns_filter_select = cx.new(|cx| {
            SelectState::new(
                SearchableVec::new(dns_options),
                Some(IndexPath::default().row(selected_dns_row)),
                window,
                cx,
            )
        });

        let initial_custom_color = parse_hex_color(&cfg.ui.custom_primary_hex)
            .unwrap_or_else(|| hsla(214.0 / 360.0, 0.50, 0.41, 1.0));
        let custom_color_picker =
            cx.new(|cx| ColorPickerState::new(window, cx).default_value(initial_custom_color));

        let custom_radius_slider = cx.new(|_| {
            SliderState::new()
                .min(0.0)
                .max(14.0)
                .step(1.0)
                .default_value(cfg.ui.custom_radius_px as f32)
        });

        let autostart_delay_seconds = state.core.snapshot().autostart.delay_seconds.min(120);
        let autostart_delay_input = cx.new(|cx| {
            InputState::new(window, cx)
                .default_value(autostart_delay_seconds.to_string())
                .step(5.0)
                .min(0.0)
                .max(120.0)
        });

        apply_ui_theme(&cfg.ui, window, cx);

        let mut subscriptions = Vec::new();

        let state_for_appearance = state.clone();
        subscriptions.push(window.observe_window_appearance(move |window, cx| {
            let ui = state_for_appearance.core.config().ui;
            if ui.theme == ThemeSetting::System {
                apply_ui_theme(&ui, window, cx);
            }
        }));

        subscriptions.push(cx.subscribe_in(
            &explorer_search_input,
            window,
            |this, _, ev: &InputEvent, _, cx| {
                if matches!(ev, InputEvent::Change) {
                    this.explorer_scroll_handle = VirtualListScrollHandle::new();
                    cx.notify();
                }
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &data_date_picker,
            window,
            |this, _, ev: &DatePickerEvent, _, cx| {
                let DatePickerEvent::Change(dt) = ev;
                if let Some(range) = date_time_to_ms_range(*dt) {
                    this.custom_range_ms = Some(range);
                    this.time_range = TimeRange::Custom;
                } else {
                    this.custom_range_ms = None;
                    if this.time_range == TimeRange::Custom {
                        this.time_range = TimeRange::Hour24;
                    }
                }
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &font_select,
            window,
            |this, _, ev: &SelectEvent<SearchableVec<String>>, window, cx| {
                let SelectEvent::Confirm(choice) = ev;
                match choice {
                    None => this.apply_font_family(String::new(), window, cx),
                    Some(name) if name == &this.font_default_sentinel => {
                        this.apply_font_family(String::new(), window, cx)
                    }
                    Some(name) => this.apply_font_family(name.clone(), window, cx),
                }
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &theme_preset_select,
            window,
            |this, _, ev: &SelectEvent<SearchableVec<ThemePresetOption>>, window, cx| {
                if let SelectEvent::Confirm(Some(preset)) = ev {
                    this.apply_theme_preset(*preset, window, cx);
                }
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &dns_filter_select,
            window,
            |this, _, ev: &SelectEvent<SearchableVec<DnsFilterOption>>, _, cx| {
                let SelectEvent::Confirm(choice) = ev;
                this.dns_filter = choice.clone().unwrap_or_default();
                this.explorer_scroll_handle = VirtualListScrollHandle::new();
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &custom_color_picker,
            window,
            |this, _, ev: &ColorPickerEvent, window, cx| {
                if let ColorPickerEvent::Change(Some(color)) = ev {
                    let hex = hsla_to_hex(*color);
                    this.update_ui_theme(window, cx, |ui| {
                        ui.theme_preset = ThemePreset::Custom;
                        ui.custom_primary_hex = hex;
                    });
                }
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &custom_radius_slider,
            window,
            |this, _, ev: &SliderEvent, window, cx| {
                let raw = match ev {
                    SliderEvent::Change(v) | SliderEvent::Release(v) => v.end(),
                };
                let radius_px = raw.round().clamp(0.0, 14.0) as u8;
                this.update_ui_theme(window, cx, |ui| {
                    ui.radius_preset = RadiusPreset::Custom;
                    ui.custom_radius_px = radius_px;
                });
            },
        ));

        subscriptions.push(cx.subscribe_in(
            &autostart_delay_input,
            window,
            |this, input, ev: &InputEvent, _window, cx| match ev {
                InputEvent::Change => {
                    let raw = input.read(cx).value().trim().to_string();
                    if let Ok(parsed) = raw.parse::<f64>() {
                        this.autostart_delay_seconds = parsed.round().clamp(0.0, 120.0) as u32;
                        cx.notify();
                    }
                }
                InputEvent::Blur | InputEvent::PressEnter { .. } => {
                    let raw = input.read(cx).value().trim().to_string();
                    if let Ok(parsed) = raw.parse::<f64>() {
                        let clamped = parsed.round().clamp(0.0, 120.0) as u32;
                        this.autostart_delay_seconds = clamped;
                    }
                    let snap = this.state.core.snapshot();
                    if snap.autostart.level != crate::platform::AutostartLevel::Off
                        && snap.autostart.delay_seconds != this.autostart_delay_seconds
                    {
                        this.apply_autostart(snap.autostart.level, cx);
                    } else {
                        cx.notify();
                    }
                }
                _ => {}
            },
        ));

        // Kick off initial background data loads immediately after constructing view
        cx.spawn(async move |this, cx| {
            let _ = this.update(cx, |app, cx| {
                app.request_overview_refresh(true, false, cx);
                app.request_backends_refresh(cx);
            });
        })
        .detach();

        // Periodic 1-second UI refresh for live speeds, active connections, charts, and toasts
        cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor().timer(Duration::from_secs(1)).await;
                let updated = this.update(cx, |app, cx| {
                    if app.active_tab == NavTab::Overview {
                        app.request_overview_refresh(false, app.last_is_compact, cx);
                    }
                    cx.notify();
                });
                if updated.is_err() {
                    break;
                }
            }
        })
        .detach();

        Self {
            state,
            active_tab: NavTab::Overview,
            overview_sub_tab: OverviewSubTab::Trend,
            time_range: TimeRange::Hour24,
            custom_range_ms: None,
            trend_chart_kind: TrendChartKind::Bar,
            trend_metric: TrendMetric::Both,
            overview_insight_tab: OverviewInsightTab::Outbounds,
            core_tab: CoreTab::Local,
            settings_tab: SettingsTab::General,
            core_settings_open,
            sys_proxy_config_open: false,
            add_profile_open: false,
            add_backend_open: false,
            selected_backend_id: None,
            explorer_view_mode: ExplorerViewMode::Ranking,
            explorer_dim: Dimension::Process,
            explorer_drill_dim: None,
            explorer_metric: TrendMetric::Both,
            explorer_sort: SortBy::Total,
            explorer_sqrt_scale: false,
            explorer_selected_label: None,
            explorer_flow_kind: FlowKind::ProcessToOutbound,
            dns_filter: String::new(),
            new_profile_kind: ProfileKind::Local,
            font_default_sentinel,
            fonts_loaded: false,
            autostart_delay_seconds,
            last_is_compact: false,
            overview_trend_cache: OverviewTrendSnapshot::default(),
            overview_analytics_cache: OverviewAnalyticsSnapshot::default(),
            overview_loaded_key: None,
            overview_pending_key: None,
            overview_loaded_data_ver: 0,
            overview_last_refresh_at: None,
            overview_fetch_seq: 0,
            overview_fetch_in_flight: false,
            storage_stats_cache: StorageStats::default(),
            storage_stats_loaded: false,
            storage_stats_in_flight: false,
            storage_cleanup_backend_id: None,
            backends_cache: Vec::new(),
            backends_loaded: false,
            backends_in_flight: false,
            explorer_search_input,
            core_path_input,
            sys_proxy_host_input,
            sys_proxy_port_input,
            sys_proxy_bypass_input,
            profile_name_input,
            profile_source_input,
            backend_name_input,
            backend_url_input,
            backend_secret_input,
            data_date_picker,
            storage_date_picker,
            font_select,
            theme_preset_select,
            dns_filter_select,
            custom_color_picker,
            custom_radius_slider,
            autostart_delay_input,
            explorer_scroll_handle: VirtualListScrollHandle::new(),
            _subscriptions: subscriptions,
        }
    }
}

impl Render for MiPulseApp {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let viewport = window.viewport_size();
        let density = self.state.core.config().ui.ui_density;
        let m = UiMetrics::from_density(density);
        let compact_bp = match density {
            UiDensity::Comfortable => 860.0,
            UiDensity::Standard => 800.0,
            UiDensity::Compact => COMPACT_BREAKPOINT_PX,
        };
        let is_compact = viewport.width < px(compact_bp);
        self.last_is_compact = is_compact;

        for msg in self.state.drain_notifications() {
            let placement = if is_compact {
                Anchor::TopRight
            } else {
                Anchor::BottomRight
            };
            let note = if msg.is_error {
                Notification::error(msg.text)
            } else {
                Notification::success(msg.text)
            }
            .placement(placement);
            window.push_notification(note, cx);
        }

        let theme = cx.theme().clone();
        let live = self
            .state
            .collector
            .aggregated_status(self.selected_backend_id);

        let backend_label = match self.selected_backend_id {
            None => t!("common.all_backends").to_string(),
            Some(_) => live.backend_name.clone(),
        };

        let titlebar = self.render_titlebar(&theme, &m, is_compact, cx);
        let status_bar = self.render_status_bar(&theme, is_compact, backend_label, &live, cx);

        let content: AnyElement = match self.active_tab {
            NavTab::Overview => {
                overview::render_overview(self, is_compact, viewport, cx).into_any_element()
            }
            NavTab::Core => core::render_core(self, is_compact, cx).into_any_element(),
            NavTab::Settings => {
                settings::render_settings(self, is_compact, window, cx).into_any_element()
            }
        };

        v_flex()
            .size_full()
            .bg(theme.colors.background)
            .text_color(theme.colors.foreground)
            .child(titlebar)
            .when(is_compact, |el| {
                el.child(self.render_compact_top_nav(&theme, &m, cx))
            })
            .child(
                v_flex()
                    .flex_1()
                    .min_h_0()
                    .min_w_0()
                    .w_full()
                    .overflow_hidden()
                    .child(content),
            )
            .child(status_bar)
    }
}
