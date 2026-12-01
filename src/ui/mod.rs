pub mod charts;
pub mod components;
mod connections;
mod core;
mod explorer;
mod overview;
mod settings;

use crate::app_state::AppState;
use crate::collector::LiveConnection;
use crate::config::{
    LanguageSetting, ProfileKind, RadiusPreset, ThemePreset, ThemeSetting, UiDensity,
};
use crate::format::format_speed;
use crate::i18n;
use crate::storage::{
    BackendRecord, DAILY_BUCKET_MS, Dimension, FlowKind, OverviewAnalyticsSnapshot,
    OverviewTrendSnapshot, SortBy, StorageStats, parse_date_range_ms,
};
use crate::theme::{apply_ui_theme, hsla_to_hex, parse_hex_color, preset_spec};
use crate::updater::UpdatePhase;
use components::{COMPACT_BREAKPOINT_PX, UiMetrics, icon_tab, lucide, titlebar_cluster};
use gpui_kit::assets::IconName;
use gpui_kit::component::TitleBar;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::color_picker::{ColorPickerEvent, ColorPickerState};
use gpui_kit::component::date_picker::{DatePickerEvent, DatePickerState, DateTime};
use gpui_kit::component::input::{InputEvent, InputState};
use gpui_kit::component::notification::Notification;
use gpui_kit::component::popover::Popover;
use gpui_kit::component::select::{SearchableVec, SelectEvent, SelectItem, SelectState};
use gpui_kit::component::separator::Separator;
use gpui_kit::component::slider::{SliderEvent, SliderState};
use gpui_kit::component::status_bar::StatusBar;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::{
    ActiveTheme, Icon, IndexPath, Sizable, Theme, VirtualListScrollHandle, WindowExt, h_flex,
    v_flex,
};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use std::rc::Rc;
use std::time::{Duration, Instant};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum NavTab {
    Overview,
    Connections,
    Core,
    Settings,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum OverviewSubTab {
    Trend,
    Analytics,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TimeRange {
    Hour1,
    Hour24,
    Day7,
    Day30,
    All,
    Custom,
}

impl TimeRange {
    /// Returns `(start_ms, end_ms, bucket_ms, use_summary, daily_label_fmt)`.
    pub fn query_params(
        self,
        now_ms: i64,
        custom_ms: Option<(i64, i64)>,
    ) -> (i64, i64, i64, bool, bool) {
        match self {
            TimeRange::Hour1 => (now_ms - 3_600_000, now_ms, 60_000, false, false),
            TimeRange::Hour24 => (now_ms - 86_400_000, now_ms, 3_600_000, false, false),
            TimeRange::Day7 => (
                now_ms - 7 * DAILY_BUCKET_MS,
                now_ms,
                DAILY_BUCKET_MS,
                true,
                true,
            ),
            TimeRange::Day30 => (
                now_ms - 30 * DAILY_BUCKET_MS,
                now_ms,
                DAILY_BUCKET_MS,
                true,
                true,
            ),
            TimeRange::All => (0, now_ms, DAILY_BUCKET_MS, true, true),
            TimeRange::Custom => {
                if let Some((start_ms, end_ms)) = custom_ms {
                    let span = (end_ms - start_ms).max(60_000);
                    if span <= 2 * 3_600_000 {
                        (start_ms, end_ms, 60_000, false, false)
                    } else if span <= 2 * DAILY_BUCKET_MS {
                        (start_ms, end_ms, 3_600_000, false, false)
                    } else {
                        (start_ms, end_ms, DAILY_BUCKET_MS, true, true)
                    }
                } else {
                    (now_ms - 86_400_000, now_ms, 3_600_000, false, false)
                }
            }
        }
    }
}

pub fn date_time_to_ms_range(dt: DateTime) -> Option<(i64, i64)> {
    let formatted = dt.format("%Y-%m-%d")?;
    let (start_str, end_str) = formatted.split_once(" - ")?;
    let (start_opt, end_opt) = parse_date_range_ms(start_str.trim(), end_str.trim()).ok()?;
    Some((start_opt?, end_opt?))
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TrendChartKind {
    Area,
    Bar,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TrendMetric {
    Both,
    Download,
    Upload,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum OverviewInsightTab {
    Outbounds,
    Processes,
    Hosts,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ExplorerViewMode {
    Ranking,
    Flow,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SettingsTab {
    General,
    Appearance,
    Storage,
    About,
}

#[derive(Clone)]
pub struct ThemePresetOption {
    pub preset: ThemePreset,
    pub label: SharedString,
    pub swatch: Hsla,
}

impl SelectItem for ThemePresetOption {
    type Value = ThemePreset;

    fn title(&self) -> SharedString {
        self.label.clone()
    }

    fn display_title(&self) -> Option<AnyElement> {
        Some(
            h_flex()
                .items_center()
                .gap_2()
                .min_w_0()
                .child(
                    div()
                        .size(px(10.0))
                        .rounded_full()
                        .flex_shrink_0()
                        .bg(self.swatch),
                )
                .child(div().truncate().child(self.label.clone()))
                .into_any_element(),
        )
    }

    fn render(&self, _: &mut Window, _: &mut App) -> impl IntoElement {
        h_flex()
            .items_center()
            .gap_2()
            .min_w_0()
            .child(
                div()
                    .size(px(10.0))
                    .rounded_full()
                    .flex_shrink_0()
                    .bg(self.swatch),
            )
            .child(div().truncate().child(self.label.clone()))
    }

    fn value(&self) -> &Self::Value {
        &self.preset
    }
}

fn build_theme_preset_options(
    locale: i18n::Locale,
    custom_hex: &str,
    active_preset: ThemePreset,
) -> (Vec<ThemePresetOption>, usize) {
    let is_zh = locale.is_zh();
    let s = i18n::strings(locale);
    let custom_swatch =
        parse_hex_color(custom_hex).unwrap_or_else(|| hsla(214.0 / 360.0, 0.50, 0.41, 1.0));

    let mut options: Vec<ThemePresetOption> = ThemePreset::BUILTIN
        .into_iter()
        .map(|preset| {
            let spec = preset_spec(preset);
            ThemePresetOption {
                preset,
                label: if is_zh { spec.label_zh } else { spec.label_en }.into(),
                swatch: spec.swatch,
            }
        })
        .collect();
    options.push(ThemePresetOption {
        preset: ThemePreset::Custom,
        label: s.theme_custom.into(),
        swatch: custom_swatch,
    });

    let selected_row = options
        .iter()
        .position(|opt| opt.preset == active_preset)
        .unwrap_or(0);
    (options, selected_row)
}

#[derive(Clone, PartialEq, Eq)]
pub struct ConnFilterCacheKey {
    pub live_version: u64,
    pub paused: bool,
    pub paused_rev: u64,
    pub backend_id: Option<i64>,
    pub dns_filter: String,
    pub query: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
struct OverviewQueryKey {
    sub_tab: OverviewSubTab,
    backend_id: Option<i64>,
    time_range: TimeRange,
    custom_range_ms: Option<(i64, i64)>,
    dns_filter: String,
    insight_tab: OverviewInsightTab,
    explorer_view_mode: ExplorerViewMode,
    explorer_dim: Dimension,
    explorer_drill_dim: Option<Dimension>,
    explorer_sort: SortBy,
    explorer_selected_label: Option<String>,
    explorer_flow_kind: FlowKind,
    domain_grouping: bool,
    exclude_direct: bool,
    is_compact: bool,
}

pub struct MiPulseApp {
    pub state: AppState,
    pub active_tab: NavTab,
    pub overview_sub_tab: OverviewSubTab,
    pub time_range: TimeRange,
    pub custom_range_ms: Option<(i64, i64)>,
    pub trend_chart_kind: TrendChartKind,
    pub trend_metric: TrendMetric,
    pub overview_insight_tab: OverviewInsightTab,
    pub settings_tab: SettingsTab,
    pub sys_proxy_config_open: bool,
    pub add_profile_open: bool,
    pub add_backend_open: bool,
    pub selected_backend_id: Option<i64>,
    pub explorer_view_mode: ExplorerViewMode,
    pub explorer_dim: Dimension,
    pub explorer_drill_dim: Option<Dimension>,
    pub explorer_metric: TrendMetric,
    pub explorer_sort: SortBy,
    pub explorer_sqrt_scale: bool,
    pub explorer_selected_label: Option<String>,
    pub explorer_flow_kind: FlowKind,
    pub dns_filter: String,
    pub new_profile_kind: ProfileKind,
    pub font_default_sentinel: String,
    pub fonts_loaded: bool,
    pub autostart_delay_seconds: u32,
    pub last_is_compact: bool,

    // Connections pagination, pause & filter cache state
    pub conn_page: usize,
    pub conn_page_size: usize,
    pub conn_paused: bool,
    pub conn_paused_rev: u64,
    pub conn_paused_snapshot: Vec<LiveConnection>,
    pub conn_cache_key: Option<ConnFilterCacheKey>,
    pub conn_filtered_cache: Rc<Vec<LiveConnection>>,
    pub conn_total_down_speed: i64,
    pub conn_total_up_speed: i64,

    // Async view-model caches (keep render() free of synchronous SQLite I/O)
    pub overview_trend_cache: OverviewTrendSnapshot,
    pub overview_analytics_cache: OverviewAnalyticsSnapshot,
    overview_loaded_key: Option<OverviewQueryKey>,
    overview_pending_key: Option<OverviewQueryKey>,
    overview_loaded_data_ver: u64,
    overview_last_refresh_at: Option<Instant>,
    overview_fetch_seq: u64,
    overview_fetch_in_flight: bool,

    pub storage_stats_cache: StorageStats,
    pub storage_stats_loaded: bool,
    storage_stats_in_flight: bool,
    pub storage_cleanup_backend_id: Option<i64>,

    pub backends_cache: Vec<BackendRecord>,
    pub backends_loaded: bool,
    backends_in_flight: bool,

    // Stateful GPUI Kit components
    pub conn_search_input: Entity<InputState>,
    pub explorer_search_input: Entity<InputState>,
    pub core_path_input: Entity<InputState>,
    pub sys_proxy_host_input: Entity<InputState>,
    pub sys_proxy_port_input: Entity<InputState>,
    pub sys_proxy_bypass_input: Entity<InputState>,
    pub profile_name_input: Entity<InputState>,
    pub profile_source_input: Entity<InputState>,
    pub backend_name_input: Entity<InputState>,
    pub backend_url_input: Entity<InputState>,
    pub backend_secret_input: Entity<InputState>,
    pub data_date_picker: Entity<DatePickerState>,
    pub storage_date_picker: Entity<DatePickerState>,
    pub font_select: Entity<SelectState<SearchableVec<String>>>,
    pub theme_preset_select: Entity<SelectState<SearchableVec<ThemePresetOption>>>,
    pub custom_color_picker: Entity<ColorPickerState>,
    pub custom_radius_slider: Entity<SliderState>,
    pub autostart_delay_input: Entity<InputState>,
    pub conn_scroll_handle: VirtualListScrollHandle,
    pub explorer_scroll_handle: VirtualListScrollHandle,

    _subscriptions: Vec<Subscription>,
}

impl MiPulseApp {
    pub fn new(state: AppState, window: &mut Window, cx: &mut Context<Self>) -> Self {
        window.set_window_title(crate::config::APP_NAME);
        i18n::sync_gpui_locale(state.locale());
        let s = i18n::strings(state.locale());
        let cfg = state.core.config();
        let core_path = cfg.core.path.clone();

        let conn_search_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(s.search_placeholder));
        let explorer_search_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(s.explorer_search_placeholder));
        let core_path_input = cx.new(|cx| {
            InputState::new(window, cx)
                .placeholder("C:\\Tools\\mihomo\\mihomo.exe")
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
            cx.new(|cx| InputState::new(window, cx).placeholder(s.profile_name));
        let profile_source_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(s.profile_source));
        let backend_name_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(s.backend_name));
        let backend_url_input =
            cx.new(|cx| InputState::new(window, cx).placeholder("http://192.168.1.1:9090"));
        let backend_secret_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(s.backend_secret));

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

        let font_default_sentinel = s.font_system_default.to_string();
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
            state.locale(),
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
            &conn_search_input,
            window,
            |this, _, ev: &InputEvent, _, cx| {
                if matches!(ev, InputEvent::Change) {
                    this.conn_page = 1;
                    this.conn_scroll_handle = VirtualListScrollHandle::new();
                    cx.notify();
                }
            },
        ));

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
            trend_chart_kind: TrendChartKind::Area,
            trend_metric: TrendMetric::Both,
            overview_insight_tab: OverviewInsightTab::Outbounds,
            settings_tab: SettingsTab::General,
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
            conn_page: 1,
            conn_page_size: 50,
            conn_paused: false,
            conn_paused_rev: 0,
            conn_paused_snapshot: Vec::new(),
            conn_cache_key: None,
            conn_filtered_cache: Rc::new(Vec::new()),
            conn_total_down_speed: 0,
            conn_total_up_speed: 0,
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
            conn_search_input,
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
            custom_color_picker,
            custom_radius_slider,
            autostart_delay_input,
            conn_scroll_handle: VirtualListScrollHandle::new(),
            explorer_scroll_handle: VirtualListScrollHandle::new(),
            _subscriptions: subscriptions,
        }
    }

    pub fn ensure_fonts_loaded(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.fonts_loaded {
            return;
        }
        self.fonts_loaded = true;
        let mut installed_fonts = cx.text_system().all_font_names();
        installed_fonts.retain(|name| !name.starts_with('@') && !name.trim().is_empty());
        installed_fonts.sort_by_key(|f| f.to_ascii_lowercase());
        installed_fonts.dedup();

        let mut font_options = Vec::with_capacity(installed_fonts.len() + 1);
        font_options.push(self.font_default_sentinel.clone());
        font_options.extend(installed_fonts);

        let cur_font = self.state.core.config().ui.font_family.trim().to_string();
        let selected_idx = if cur_font.is_empty() {
            Some(IndexPath::default().row(0))
        } else {
            font_options
                .iter()
                .position(|f| f == &cur_font)
                .map(|row| IndexPath::default().row(row))
        };

        self.font_select.update(cx, |sel, cx| {
            sel.set_items(SearchableVec::new(font_options), window, cx);
            sel.set_selected_index(selected_idx, window, cx);
        });
    }

    fn current_overview_key(&self, is_compact: bool) -> OverviewQueryKey {
        let mon = &self.state.config.read().monitor;
        OverviewQueryKey {
            sub_tab: self.overview_sub_tab,
            backend_id: self.selected_backend_id,
            time_range: self.time_range,
            custom_range_ms: self.custom_range_ms,
            dns_filter: self.dns_filter.clone(),
            insight_tab: self.overview_insight_tab,
            explorer_view_mode: self.explorer_view_mode,
            explorer_dim: self.explorer_dim,
            explorer_drill_dim: self.explorer_drill_dim,
            explorer_sort: self.explorer_sort,
            explorer_selected_label: self.explorer_selected_label.clone(),
            explorer_flow_kind: self.explorer_flow_kind,
            domain_grouping: mon.domain_grouping_enabled,
            exclude_direct: mon.filter_direct_traffic,
            is_compact,
        }
    }

    pub fn request_overview_refresh(
        &mut self,
        force: bool,
        is_compact: bool,
        cx: &mut Context<Self>,
    ) {
        let key = self.current_overview_key(is_compact);
        let data_ver = self.state.collector.data_version();

        if !force {
            let matches_loaded = self.overview_loaded_key.as_ref() == Some(&key);
            if matches_loaded {
                let data_changed = data_ver != self.overview_loaded_data_ver;
                let throttled_ok = self
                    .overview_last_refresh_at
                    .is_none_or(|t| t.elapsed() >= Duration::from_secs(2));
                let rolling_window_stale =
                    matches!(key.time_range, TimeRange::Hour1 | TimeRange::Hour24)
                        && self
                            .overview_last_refresh_at
                            .is_none_or(|t| t.elapsed() >= Duration::from_secs(15));
                if !(data_changed && throttled_ok) && !rolling_window_stale {
                    return;
                }
            }
            if self.overview_fetch_in_flight && self.overview_pending_key.as_ref() == Some(&key) {
                return;
            }
        }

        self.overview_fetch_seq = self.overview_fetch_seq.wrapping_add(1);
        let seq = self.overview_fetch_seq;
        self.overview_fetch_in_flight = true;
        self.overview_pending_key = Some(key.clone());

        let state = self.state.clone();
        let now_ms = chrono::Utc::now().timestamp_millis();
        let (start_ms, end_ms, bucket_ms, use_summary, _) =
            key.time_range.query_params(now_ms, key.custom_range_ms);
        let breakdown_dim = match key.insight_tab {
            OverviewInsightTab::Outbounds => Dimension::Outbound,
            OverviewInsightTab::Processes => Dimension::Process,
            OverviewInsightTab::Hosts => Dimension::Host,
        };
        let sort_by = key.explorer_sort;
        let flow_kind =
            (key.explorer_view_mode == ExplorerViewMode::Flow).then_some(key.explorer_flow_kind);

        cx.spawn(async move |this, cx| {
            let key_bg = key.clone();
            let res = cx
                .background_executor()
                .spawn(async move {
                    let buf = state.collector.snapshot_buffer();
                    match key_bg.sub_tab {
                        OverviewSubTab::Trend => state
                            .storage
                            .query_overview_trend_snapshot(
                                key_bg.backend_id,
                                start_ms,
                                end_ms,
                                bucket_ms,
                                use_summary,
                                &key_bg.dns_filter,
                                breakdown_dim,
                                key_bg.domain_grouping,
                                key_bg.exclude_direct,
                                &buf,
                            )
                            .map(Ok),
                        OverviewSubTab::Analytics => state
                            .storage
                            .query_overview_analytics_snapshot(
                                key_bg.backend_id,
                                start_ms,
                                end_ms,
                                bucket_ms,
                                use_summary,
                                key_bg.explorer_dim,
                                key_bg.explorer_drill_dim,
                                &key_bg.dns_filter,
                                key_bg.domain_grouping,
                                key_bg.exclude_direct,
                                key_bg.explorer_selected_label.as_deref(),
                                key_bg.is_compact,
                                sort_by,
                                flow_kind,
                                &buf,
                            )
                            .map(Err),
                    }
                })
                .await;

            let _ = this.update(cx, |app, cx| {
                if app.overview_fetch_seq != seq {
                    return;
                }
                app.overview_fetch_in_flight = false;
                app.overview_loaded_key = Some(key);
                app.overview_loaded_data_ver = data_ver;
                app.overview_last_refresh_at = Some(Instant::now());
                if let Ok(payload) = res {
                    match payload {
                        Ok(trend_snap) => app.overview_trend_cache = trend_snap,
                        Err(analytics_snap) => app.overview_analytics_cache = analytics_snap,
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub fn request_storage_stats_refresh(&mut self, cx: &mut Context<Self>) {
        if self.storage_stats_in_flight {
            return;
        }
        self.storage_stats_in_flight = true;
        let storage = self.state.storage.clone();
        cx.spawn(async move |this, cx| {
            let stats = cx
                .background_executor()
                .spawn(async move { storage.storage_stats().unwrap_or_default() })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.storage_stats_cache = stats;
                app.storage_stats_loaded = true;
                app.storage_stats_in_flight = false;
                cx.notify();
            });
        })
        .detach();
    }

    pub fn request_backends_refresh(&mut self, cx: &mut Context<Self>) {
        if self.backends_in_flight {
            return;
        }
        self.backends_in_flight = true;
        let storage = self.state.storage.clone();
        cx.spawn(async move |this, cx| {
            let list = cx
                .background_executor()
                .spawn(async move { storage.list_backends().unwrap_or_default() })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.backends_cache = list;
                app.backends_loaded = true;
                app.backends_in_flight = false;
                cx.notify();
            });
        })
        .detach();
    }

    pub fn toggle_filter_direct(&mut self, is_compact: bool, cx: &mut Context<Self>) {
        let mut next = self.state.core.config();
        next.monitor.filter_direct_traffic = !next.monitor.filter_direct_traffic;
        let _ = self.state.core.save_config(next);
        self.request_overview_refresh(true, is_compact, cx);
        cx.notify();
    }

    pub fn toggle_domain_grouping(&mut self, is_compact: bool, cx: &mut Context<Self>) {
        let mut next = self.state.core.config();
        next.monitor.domain_grouping_enabled = !next.monitor.domain_grouping_enabled;
        let _ = self.state.core.save_config(next);
        self.request_overview_refresh(true, is_compact, cx);
        cx.notify();
    }

    pub fn toggle_connections_pause(&mut self, cx: &mut Context<Self>) {
        if self.conn_paused {
            self.conn_paused = false;
            self.conn_paused_snapshot.clear();
        } else {
            self.conn_paused_snapshot = self
                .state
                .collector
                .live_connections(self.selected_backend_id);
            self.conn_paused = true;
        }
        self.conn_paused_rev = self.conn_paused_rev.wrapping_add(1);
        cx.notify();
    }

    pub fn switch_tab(&mut self, tab: NavTab, cx: &mut Context<Self>) {
        self.active_tab = tab;
        match tab {
            NavTab::Overview => self.request_overview_refresh(false, self.last_is_compact, cx),
            NavTab::Core => {
                self.request_backends_refresh(cx);
                let core = self.state.core.clone();
                self.state.runtime.spawn(async move {
                    core.refresh_live_status().await;
                });
            }
            NavTab::Settings if self.settings_tab == SettingsTab::Storage => {
                self.request_storage_stats_refresh(cx);
                self.request_backends_refresh(cx);
            }
            _ => {}
        }
        cx.notify();
    }

    pub fn inspect_in_analytics(&mut self, dim: Dimension, label: String, cx: &mut Context<Self>) {
        self.explorer_view_mode = ExplorerViewMode::Ranking;
        self.explorer_dim = dim;
        self.explorer_drill_dim = None;
        self.explorer_selected_label = Some(label);
        self.explorer_scroll_handle = VirtualListScrollHandle::new();
        self.active_tab = NavTab::Overview;
        self.overview_sub_tab = OverviewSubTab::Analytics;
        self.request_overview_refresh(true, self.last_is_compact, cx);
        cx.notify();
    }

    pub fn sync_theme_preset_select(&self, window: &mut Window, cx: &mut Context<Self>) {
        let cfg = self.state.core.config();
        let (options, selected_row) = build_theme_preset_options(
            self.state.locale(),
            &cfg.ui.custom_primary_hex,
            cfg.ui.theme_preset,
        );
        self.theme_preset_select.update(cx, |sel, cx| {
            sel.set_items(SearchableVec::new(options), window, cx);
            sel.set_selected_index(Some(IndexPath::default().row(selected_row)), window, cx);
        });
    }

    pub fn update_ui_theme(
        &mut self,
        window: &mut Window,
        cx: &mut Context<Self>,
        edit: impl FnOnce(&mut crate::config::UiConfig),
    ) {
        let mut next = self.state.core.config();
        edit(&mut next.ui);
        let ui_copy = next.ui.clone();
        let _ = self.state.core.save_config(next);
        apply_ui_theme(&ui_copy, window, cx);
        self.sync_theme_preset_select(window, cx);
        cx.notify();
    }

    pub fn apply_theme_setting(
        &mut self,
        setting: ThemeSetting,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.update_ui_theme(window, cx, |ui| ui.theme = setting);
    }

    pub fn apply_theme_preset(
        &mut self,
        preset: ThemePreset,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.update_ui_theme(window, cx, |ui| ui.theme_preset = preset);
    }

    pub fn apply_radius_preset(
        &mut self,
        preset: RadiusPreset,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.update_ui_theme(window, cx, |ui| ui.radius_preset = preset);
    }

    pub fn apply_ui_density(
        &mut self,
        density: UiDensity,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.update_ui_theme(window, cx, |ui| ui.ui_density = density);
    }

    pub fn apply_font_family(
        &mut self,
        font_family: String,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.update_ui_theme(window, cx, |ui| ui.font_family = font_family);
    }

    /// Cycles cleanly through 3 states: System -> Light -> Dark -> System.
    pub fn cycle_theme_quick(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let cur = self.state.core.config().ui.theme;
        let next = match cur {
            ThemeSetting::System => ThemeSetting::Light,
            ThemeSetting::Light => ThemeSetting::Dark,
            ThemeSetting::Dark => ThemeSetting::System,
        };
        self.apply_theme_setting(next, window, cx);
    }

    /// Quick-toggles UI language between Chinese and English, syncing GPUI Kit's locale live.
    pub fn toggle_language_quick(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let next_lang = if self.state.locale().is_zh() {
            LanguageSetting::EnUs
        } else {
            LanguageSetting::ZhCn
        };
        let mut next = self.state.core.config();
        next.ui.language = next_lang;
        let _ = self.state.core.save_config(next);
        i18n::sync_gpui_locale(i18n::Locale::resolve(next_lang));
        self.sync_theme_preset_select(window, cx);
        cx.notify();
    }

    // --- Async Mihomo & Core Actions ---

    pub fn close_live_connection(
        &mut self,
        backend_id: i64,
        conn_id: String,
        cx: &mut Context<Self>,
    ) {
        if self.conn_paused {
            self.conn_paused_snapshot
                .retain(|c| !(c.backend_id == backend_id && c.id == conn_id));
            self.conn_paused_rev = self.conn_paused_rev.wrapping_add(1);
            cx.notify();
        }
        let Some((_, settings)) = self.state.collector.preferred_controller(Some(backend_id))
        else {
            return;
        };
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            if let Err(e) = state.client.close_connection(&settings, &conn_id).await {
                state.notify_err(e.to_string());
            }
        });
    }

    pub fn close_all_live_connections(&mut self, cx: &mut Context<Self>) {
        if self.conn_paused {
            match self.selected_backend_id {
                Some(bid) if bid > 0 => self.conn_paused_snapshot.retain(|c| c.backend_id != bid),
                _ => self.conn_paused_snapshot.clear(),
            }
            self.conn_paused_rev = self.conn_paused_rev.wrapping_add(1);
            self.conn_page = 1;
            cx.notify();
        }
        let Some((_, settings)) = self
            .state
            .collector
            .preferred_controller(self.selected_backend_id)
        else {
            return;
        };
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.client.close_all_connections(&settings).await {
                Ok(()) => state.notify_ok(s.toast_closed_all_conns),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn start_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.core.start_core().await {
                Ok(()) => state.notify_ok(s.toast_core_started),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn restart_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.core.restart_core().await {
                Ok(()) => state.notify_ok(s.toast_core_restarted),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn stop_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.core.stop_core(true).await {
                Ok(()) => state.notify_ok(s.toast_core_stopped),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn toggle_system_proxy(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.core.toggle_system_proxy().await {
                Ok(()) => {
                    let on = state.core.snapshot().proxy_enabled;
                    state.notify_ok(if on {
                        s.toast_proxy_enabled
                    } else {
                        s.toast_proxy_disabled
                    });
                }
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn toggle_tun(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.core.toggle_tun().await {
                Ok(()) => {
                    let on = state.core.snapshot().tun_enabled.unwrap_or(false);
                    state.notify_ok(if on {
                        s.toast_tun_enabled
                    } else {
                        s.toast_tun_disabled
                    });
                }
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn switch_profile(&self, name: String) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let s = i18n::strings(state.locale());
            match state.core.switch_profile(&name).await {
                Ok(()) => state.notify_ok(s.fmt_switched_profile(&name)),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn copy_proxy_env(&self, shell: &str) {
        let s = i18n::strings(self.state.locale());
        match self.state.core.copy_proxy_env_to_clipboard(shell) {
            Ok(_) => self.state.notify_ok(s.fmt_copied_proxy_env(shell)),
            Err(e) => self.state.notify_err(e.to_string()),
        }
    }

    pub fn open_active_yaml(&self) {
        let s = i18n::strings(self.state.locale());
        match self.state.core.active_yaml_path() {
            Some(path) => {
                if let Err(e) = open::that(&path) {
                    self.state.notify_err(e.to_string());
                }
            }
            None => self.state.notify_err(s.toast_no_active_yaml),
        }
    }

    pub fn open_external_webui(&self) {
        let s = i18n::strings(self.state.locale());
        if let Some(url) = self.preferred_webui_url() {
            if let Err(e) = open::that(&url) {
                self.state.notify_err(e.to_string());
            }
        } else {
            self.state.notify_err(s.toast_no_webui_url);
        }
    }

    pub fn preferred_webui_url(&self) -> Option<String> {
        if let Some(url) = self.state.core.snapshot().web_url {
            return Some(url);
        }
        self.state
            .collector
            .preferred_controller(self.selected_backend_id)
            .and_then(|(_, ctrl)| ctrl.web_ui_url())
    }

    pub fn relaunch_as_admin(&self) {
        if let Err(e) = self.state.core.relaunch_elevated() {
            self.state.notify_err(e.to_string());
        } else {
            self.state.collector.shutdown_and_flush();
            std::process::exit(0);
        }
    }

    /// Global backend scope popover placed in the bottom `StatusBar`.
    fn render_backend_popover(
        &self,
        theme: &Theme,
        backend_label: String,
        is_compact: bool,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let s = i18n::strings(self.state.locale());
        let app_entity = cx.entity().clone();
        let all_backends = self.state.collector.all_statuses();
        let any_connected = all_backends.iter().any(|b| b.connected);
        let selected_backend_id = self.selected_backend_id;
        let theme_pop = theme.clone();
        let all_backends_label = s.all_backends;
        let pop_title = s.backend_select_title;
        let manage_label = s.manage_backends;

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
                        .child(pop_title),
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
                                app.conn_page = 1;
                                app.conn_scroll_handle = VirtualListScrollHandle::new();
                                if app.conn_paused {
                                    app.conn_paused_snapshot =
                                        app.state.collector.live_connections(None);
                                    app.conn_paused_rev = app.conn_paused_rev.wrapping_add(1);
                                }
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
                                        .child(all_backends_label),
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
                                    app.conn_page = 1;
                                    app.conn_scroll_handle = VirtualListScrollHandle::new();
                                    if app.conn_paused {
                                        app.conn_paused_snapshot =
                                            app.state.collector.live_connections(Some(bid));
                                        app.conn_paused_rev = app.conn_paused_rev.wrapping_add(1);
                                    }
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
                                .child(manage_label),
                        ),
                );

                list
            })
            .into_any_element()
    }

    /// Native GPUI Kit segmented `TabBar` for primary 4-page navigation.
    /// Automatically inherits global `UiDensity` sizing (`with_size`) and corner radius
    /// (`theme.radius` / `theme.radius_lg`) with a spring-animated active pill indicator.
    fn render_primary_nav_tabs(
        &self,
        id: &'static str,
        m: &UiMetrics,
        cx: &mut Context<Self>,
    ) -> TabBar {
        let s = i18n::strings(self.state.locale());
        let active_idx = match self.active_tab {
            NavTab::Overview => 0,
            NavTab::Connections => 1,
            NavTab::Core => 2,
            NavTab::Settings => 3,
        };
        TabBar::new(id)
            .segmented()
            .with_size(m.control_size)
            .max_w_full()
            .min_w_0()
            .last_empty_space(div())
            .selected_index(active_idx)
            .on_click(cx.listener(|this, idx: &usize, _, cx| {
                let next = match *idx {
                    0 => NavTab::Overview,
                    1 => NavTab::Connections,
                    2 => NavTab::Core,
                    _ => NavTab::Settings,
                };
                this.switch_tab(next, cx);
            }))
            .child(icon_tab(IconName::Activity, s.nav_overview, m))
            .child(icon_tab(IconName::Network, s.nav_connections, m))
            .child(icon_tab(IconName::Cpu, s.nav_core, m))
            .child(icon_tab(IconName::Settings, s.nav_settings, m))
    }

    /// Unified Command `TitleBar` — houses Brand (left), primary 4-page
    /// segmented `TabBar` (center on desktop), and Proxy / TUN / Theme / Language controls
    /// (right). Height, button sizes, and corner radii scale with `UiDensity` and `theme.radius`.
    #[inline(never)]
    fn render_titlebar(
        &self,
        theme: &Theme,
        m: &UiMetrics,
        is_compact: bool,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let s = i18n::strings(self.state.locale());
        let core_snap = self.state.core.snapshot();
        let tun_on = core_snap.tun_enabled.unwrap_or(false);
        let theme_setting = self.state.core.config().ui.theme;
        let logo = self.state.icons.logo();
        let sep_h = px((m.titlebar_height.as_f32() * 0.38).round());

        let (theme_icon, theme_label) = match theme_setting {
            ThemeSetting::System => (IconName::Monitor, s.theme_system),
            ThemeSetting::Light => (IconName::Sun, s.theme_light),
            ThemeSetting::Dark => (IconName::Moon, s.theme_dark),
        };
        let lang_tooltip = if self.state.locale().is_zh() {
            format!("{}: 简体中文", s.pref_language)
        } else {
            format!("{}: English", s.pref_language)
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
                        .child(s.app_title),
                ),
        );

        let center_nav =
            titlebar_cluster().child(self.render_primary_nav_tabs("tb-nav-tabs", m, cx));

        let right_cluster = titlebar_cluster()
            .pr_1p5()
            .when(core_snap.capabilities.supports_system_proxy, |el| {
                let btn = Button::new("tb-proxy-toggle")
                    .with_size(m.control_size)
                    .icon(Icon::new(IconName::Globe))
                    .tooltip(format!(
                        "{}: {}",
                        s.system_proxy,
                        if core_snap.proxy_enabled {
                            s.enabled
                        } else {
                            s.disabled
                        }
                    ))
                    .on_click(cx.listener(|this, _, _, _| {
                        this.toggle_system_proxy();
                    }));
                el.child(if core_snap.proxy_enabled {
                    btn.primary()
                } else {
                    btn.ghost()
                })
            })
            .child({
                let btn = Button::new("tb-tun-toggle")
                    .with_size(m.control_size)
                    .icon(Icon::new(if tun_on {
                        IconName::ShieldCheck
                    } else {
                        IconName::Shield
                    }))
                    .tooltip(format!(
                        "{}: {}",
                        s.tun_mode,
                        if tun_on { s.enabled } else { s.disabled }
                    ))
                    .on_click(cx.listener(|this, _, _, _| {
                        this.toggle_tun();
                    }));
                if tun_on { btn.primary() } else { btn.ghost() }
            })
            .child(div().h(sep_h).mx_0p5().child(Separator::vertical()))
            .child(
                Button::new("tb-theme")
                    .with_size(m.control_size)
                    .ghost()
                    .icon(Icon::new(theme_icon))
                    .tooltip(format!("{}: {theme_label}", s.pref_theme))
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

    /// Seamless compact top navigation strip rendered right beneath `TitleBar` when window
    /// width drops below the responsive breakpoint — uses the exact same segmented `TabBar`.
    #[inline(never)]
    fn render_compact_top_nav(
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
    fn render_status_bar(
        &self,
        theme: &Theme,
        is_compact: bool,
        backend_label: String,
        live: &crate::collector::BackendLiveStatus,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let s = i18n::strings(self.state.locale());
        let snap = self.state.core.snapshot();
        let cfg = self.state.core.config();
        let tun_on = snap.tun_enabled.unwrap_or(false);

        let engine_label = if snap.running {
            if is_compact {
                s.running.to_string()
            } else {
                let ver = if snap.version.is_empty() {
                    "Mihomo"
                } else {
                    &snap.version
                };
                if cfg.core.active_profile.is_empty() {
                    format!("{} · {ver}", s.running)
                } else {
                    format!("{} · {ver} · {}", s.running, cfg.core.active_profile)
                }
            }
        } else {
            s.stopped.to_string()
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
                        .text_color(theme.colors.primary)
                        .child(lucide(IconName::Globe, 11.0, theme.colors.primary))
                        .child(s.system_proxy),
                )
            })
            .when(!is_compact && tun_on, |el| {
                el.child(
                    h_flex()
                        .items_center()
                        .gap_1()
                        .text_color(theme.colors.success)
                        .child(lucide(IconName::ShieldCheck, 11.0, theme.colors.success))
                        .child(s.tun_mode),
                )
            })
            .when(
                !is_compact && update_snap.phase == UpdatePhase::Available,
                |el| {
                    let ver_label = update_snap
                        .release
                        .as_ref()
                        .map(|r| format!("{} · v{}", s.update_status_badge, r.version))
                        .unwrap_or_else(|| s.update_status_badge.to_string());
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
                        h_flex()
                            .id("sb-conns-btn")
                            .items_center()
                            .gap_1()
                            .cursor_pointer()
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.switch_tab(NavTab::Connections, cx);
                            }))
                            .child(lucide(
                                IconName::Network,
                                11.0,
                                theme.colors.muted_foreground,
                            ))
                            .child(live.active_connections.to_string()),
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

        let s = i18n::strings(self.state.locale());
        let theme = cx.theme().clone();
        let live = self
            .state
            .collector
            .aggregated_status(self.selected_backend_id);

        let backend_label = match self.selected_backend_id {
            None => s.all_backends.to_string(),
            Some(_) => live.backend_name.clone(),
        };

        let titlebar = self.render_titlebar(&theme, &m, is_compact, cx);
        let status_bar = self.render_status_bar(&theme, is_compact, backend_label, &live, cx);

        let content: AnyElement = match self.active_tab {
            NavTab::Overview => {
                overview::render_overview(self, is_compact, viewport, cx).into_any_element()
            }
            NavTab::Connections => {
                connections::render_connections(self, is_compact, viewport, cx).into_any_element()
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

#[cfg(test)]
mod tests {
    use super::{DAILY_BUCKET_MS, TimeRange};

    #[test]
    fn day7_and_custom_over_2d_use_daily_buckets_with_summary() {
        let now_ms = 1_700_000_000_000;
        let (s7, e7, b7, sum7, daily7) = TimeRange::Day7.query_params(now_ms, None);
        assert_eq!(e7 - s7, 7 * DAILY_BUCKET_MS);
        assert_eq!(b7, DAILY_BUCKET_MS);
        assert!(sum7);
        assert!(daily7);

        let custom_7d = (now_ms - 7 * DAILY_BUCKET_MS, now_ms);
        let (_, _, bc, sumc, dailyc) = TimeRange::Custom.query_params(now_ms, Some(custom_7d));
        assert_eq!(bc, DAILY_BUCKET_MS);
        assert!(sumc);
        assert!(dailyc);
    }
}
