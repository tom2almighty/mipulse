pub mod components;
mod connections;
mod core;
mod explorer;
mod overview;
mod settings;

use crate::app_state::AppState;
use crate::config::{LanguageSetting, ProfileKind, RadiusPreset, ThemePreset, ThemeSetting};
use crate::i18n;
use crate::storage::{DAILY_BUCKET_MS, Dimension, parse_date_range_ms};
use crate::theme::{apply_ui_theme, hsla_to_hex, parse_hex_color};
use components::{COMPACT_BREAKPOINT_PX, Palette, lucide};
use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonVariants};
use gpui_kit::component::color_picker::{ColorPickerEvent, ColorPickerState};
use gpui_kit::component::date_picker::{DatePickerEvent, DatePickerState, DateTime};
use gpui_kit::component::input::InputState;
use gpui_kit::component::notification::Notification;
use gpui_kit::component::popover::Popover;
use gpui_kit::component::select::{SearchableVec, SelectEvent, SelectState};
use gpui_kit::component::slider::{SliderEvent, SliderState};
use gpui_kit::component::switch::Switch;
use gpui_kit::component::{
    ActiveTheme, Icon, IndexPath, Sizable, VirtualListScrollHandle, WindowExt, h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use std::time::Duration;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum NavTab {
    Overview,
    Explorer,
    Connections,
    Core,
    Settings,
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
    pub const PRESETS: [TimeRange; 5] = [
        TimeRange::Hour1,
        TimeRange::Hour24,
        TimeRange::Day7,
        TimeRange::Day30,
        TimeRange::All,
    ];

    pub fn preset_index(self) -> Option<usize> {
        match self {
            TimeRange::Hour1 => Some(0),
            TimeRange::Hour24 => Some(1),
            TimeRange::Day7 => Some(2),
            TimeRange::Day30 => Some(3),
            TimeRange::All => Some(4),
            TimeRange::Custom => None,
        }
    }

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
                6 * 3_600_000,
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
                    } else if span <= 14 * DAILY_BUCKET_MS {
                        (start_ms, end_ms, 6 * 3_600_000, true, true)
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
pub enum CoreTab {
    Runtime,
    Profiles,
    Binary,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SettingsTab {
    General,
    Appearance,
    Backends,
    Storage,
    About,
}

pub struct MiPulseApp {
    pub state: AppState,
    pub active_tab: NavTab,
    pub time_range: TimeRange,
    pub custom_range_ms: Option<(i64, i64)>,
    pub trend_chart_kind: TrendChartKind,
    pub trend_split: bool,
    pub trend_metric: TrendMetric,
    pub overview_dns_filter: String,
    pub overview_insight_tab: OverviewInsightTab,
    pub core_tab: CoreTab,
    pub settings_tab: SettingsTab,
    pub selected_backend_id: Option<i64>,
    pub explorer_dim: Dimension,
    pub explorer_metric: TrendMetric,
    pub explorer_selected_label: Option<String>,
    pub dns_filter: String,
    pub new_profile_kind: ProfileKind,
    pub sidebar_collapsed: bool,
    pub font_default_sentinel: String,
    pub autostart_delay_seconds: u32,

    // Stateful GPUI Kit components
    pub conn_search_input: Entity<InputState>,
    pub core_path_input: Entity<InputState>,
    pub profile_name_input: Entity<InputState>,
    pub profile_source_input: Entity<InputState>,
    pub backend_name_input: Entity<InputState>,
    pub backend_url_input: Entity<InputState>,
    pub backend_secret_input: Entity<InputState>,
    pub data_date_picker: Entity<DatePickerState>,
    pub storage_date_picker: Entity<DatePickerState>,
    pub font_select: Entity<SelectState<SearchableVec<String>>>,
    pub custom_color_picker: Entity<ColorPickerState>,
    pub custom_radius_slider: Entity<SliderState>,
    pub autostart_delay_slider: Entity<SliderState>,
    pub conn_scroll_handle: VirtualListScrollHandle,

    _subscriptions: Vec<Subscription>,
}

impl MiPulseApp {
    pub fn new(state: AppState, window: &mut Window, cx: &mut Context<Self>) -> Self {
        window.set_window_title(crate::config::APP_NAME);
        i18n::sync_gpui_locale(state.locale());
        let s = i18n::strings(state.locale());
        let cfg = state.core.config();
        let core_path = cfg.core.path.clone();
        let sidebar_collapsed = cfg.ui.sidebar_collapsed;

        let conn_search_input =
            cx.new(|cx| InputState::new(window, cx).placeholder(s.search_placeholder));
        let core_path_input = cx.new(|cx| {
            InputState::new(window, cx)
                .placeholder("C:\\Tools\\mihomo\\mihomo.exe")
                .default_value(core_path)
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

        let mut installed_fonts = cx.text_system().all_font_names();
        installed_fonts.retain(|name| !name.starts_with('@') && !name.trim().is_empty());
        installed_fonts.sort_by_key(|f| f.to_ascii_lowercase());
        installed_fonts.dedup();

        let font_default_sentinel = s.font_system_default.to_string();
        let mut font_options = Vec::with_capacity(installed_fonts.len() + 1);
        font_options.push(font_default_sentinel.clone());
        font_options.extend(installed_fonts);

        let selected_font_idx = if cfg.ui.font_family.trim().is_empty() {
            Some(IndexPath::default().row(0))
        } else {
            font_options
                .iter()
                .position(|f| f == cfg.ui.font_family.trim())
                .map(|row| IndexPath::default().row(row))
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

        let initial_custom_color = parse_hex_color(&cfg.ui.custom_primary_hex)
            .unwrap_or_else(|| hsla(214.0 / 360.0, 0.50, 0.41, 1.0));
        let custom_color_picker =
            cx.new(|cx| ColorPickerState::new(window, cx).default_value(initial_custom_color));

        let custom_radius_slider = cx.new(|_| {
            SliderState::new()
                .min(0.0)
                .max(20.0)
                .step(1.0)
                .default_value(cfg.ui.custom_radius_px as f32)
        });

        let autostart_delay_seconds = state.core.snapshot().autostart.delay_seconds.min(120);
        let autostart_delay_slider = cx.new(|_| {
            SliderState::new()
                .min(0.0)
                .max(120.0)
                .step(5.0)
                .default_value(autostart_delay_seconds as f32)
        });

        apply_ui_theme(&cfg.ui, window, cx);

        let mut subscriptions = Vec::new();

        // Live-sync when OS switches Light/Dark mode while ThemeSetting::System is active
        let state_for_appearance = state.clone();
        subscriptions.push(window.observe_window_appearance(move |window, cx| {
            let ui = state_for_appearance.core.config().ui;
            if ui.theme == ThemeSetting::System {
                apply_ui_theme(&ui, window, cx);
            }
        }));

        // Date range picker for Overview & Explorer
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
                cx.notify();
            },
        ));

        // Searchable font dropdown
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

        // Custom primary color picker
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

        // Custom corner radius slider (0..=20 px)
        subscriptions.push(cx.subscribe_in(
            &custom_radius_slider,
            window,
            |this, _, ev: &SliderEvent, window, cx| {
                let raw = match ev {
                    SliderEvent::Change(v) | SliderEvent::Release(v) => v.end(),
                };
                let radius_px = raw.round().clamp(0.0, 20.0) as u8;
                this.update_ui_theme(window, cx, |ui| {
                    ui.radius_preset = RadiusPreset::Custom;
                    ui.custom_radius_px = radius_px;
                });
            },
        ));

        // Autostart login delay slider (0..=120s, step 5s)
        subscriptions.push(cx.subscribe_in(
            &autostart_delay_slider,
            window,
            |this, _, ev: &SliderEvent, _, cx| match ev {
                SliderEvent::Change(v) => {
                    this.autostart_delay_seconds = v.end().round().clamp(0.0, 120.0) as u32;
                    cx.notify();
                }
                SliderEvent::Release(v) => {
                    let secs = v.end().round().clamp(0.0, 120.0) as u32;
                    this.autostart_delay_seconds = secs;
                    let level = this.state.core.snapshot().autostart.level;
                    if level != crate::platform::AutostartLevel::Off {
                        this.apply_autostart(level, cx);
                    } else {
                        cx.notify();
                    }
                }
            },
        ));

        // Periodic 1-second UI refresh for live speeds, active connections, charts, and toasts
        cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor().timer(Duration::from_secs(1)).await;
                let updated = this.update(cx, |_, cx| {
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
            time_range: TimeRange::Hour24,
            custom_range_ms: None,
            trend_chart_kind: TrendChartKind::Area,
            trend_split: false,
            trend_metric: TrendMetric::Both,
            overview_dns_filter: String::new(),
            overview_insight_tab: OverviewInsightTab::Outbounds,
            core_tab: CoreTab::Runtime,
            settings_tab: SettingsTab::General,
            selected_backend_id: None,
            explorer_dim: Dimension::Process,
            explorer_metric: TrendMetric::Both,
            explorer_selected_label: None,
            dns_filter: String::new(),
            new_profile_kind: ProfileKind::Local,
            sidebar_collapsed,
            font_default_sentinel,
            autostart_delay_seconds,
            conn_search_input,
            core_path_input,
            profile_name_input,
            profile_source_input,
            backend_name_input,
            backend_url_input,
            backend_secret_input,
            data_date_picker,
            storage_date_picker,
            font_select,
            custom_color_picker,
            custom_radius_slider,
            autostart_delay_slider,
            conn_scroll_handle: VirtualListScrollHandle::new(),
            _subscriptions: subscriptions,
        }
    }

    pub fn switch_tab(&mut self, tab: NavTab, cx: &mut Context<Self>) {
        self.active_tab = tab;
        if tab == NavTab::Core {
            let core = self.state.core.clone();
            self.state.runtime.spawn(async move {
                core.refresh_live_status().await;
            });
        }
        cx.notify();
    }

    pub fn inspect_in_explorer(&mut self, dim: Dimension, label: String, cx: &mut Context<Self>) {
        self.explorer_dim = dim;
        self.explorer_selected_label = Some(label);
        self.active_tab = NavTab::Explorer;
        cx.notify();
    }

    pub fn toggle_sidebar(&mut self, cx: &mut Context<Self>) {
        self.sidebar_collapsed = !self.sidebar_collapsed;
        let mut next = self.state.core.config();
        next.ui.sidebar_collapsed = self.sidebar_collapsed;
        let _ = self.state.core.save_config(next);
        cx.notify();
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

    pub fn apply_shadow_enabled(
        &mut self,
        enabled: bool,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.update_ui_theme(window, cx, |ui| ui.shadow_enabled = enabled);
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
    pub fn toggle_language_quick(&mut self, cx: &mut Context<Self>) {
        let next_lang = if self.state.locale().is_zh() {
            LanguageSetting::EnUs
        } else {
            LanguageSetting::ZhCn
        };
        let mut next = self.state.core.config();
        next.ui.language = next_lang;
        let _ = self.state.core.save_config(next);
        i18n::sync_gpui_locale(i18n::Locale::resolve(next_lang));
        cx.notify();
    }

    // --- Async Mihomo & Core Actions ---

    pub fn close_live_connection(&self, backend_id: i64, conn_id: String) {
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

    pub fn close_all_live_connections(&self) {
        let Some((_, settings)) = self
            .state
            .collector
            .preferred_controller(self.selected_backend_id)
        else {
            return;
        };
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.client.close_all_connections(&settings).await {
                Ok(()) => state.notify_ok("Closed all active connections"),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn start_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.core.start_core().await {
                Ok(()) => state.notify_ok("Mihomo core started"),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn restart_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.core.restart_core().await {
                Ok(()) => state.notify_ok("Mihomo core restarted"),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn stop_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.core.stop_core(true).await {
                Ok(()) => state.notify_ok("Mihomo core stopped"),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn toggle_system_proxy(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.core.toggle_system_proxy().await {
                Ok(()) => {
                    let on = state.core.snapshot().proxy_enabled;
                    state.notify_ok(if on {
                        "System Proxy enabled"
                    } else {
                        "System Proxy disabled"
                    });
                }
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn toggle_tun(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.core.toggle_tun().await {
                Ok(()) => {
                    let on = state.core.snapshot().tun_enabled.unwrap_or(false);
                    state.notify_ok(if on {
                        "TUN mode enabled"
                    } else {
                        "TUN mode disabled"
                    });
                }
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn switch_profile(&self, name: String) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            match state.core.switch_profile(&name).await {
                Ok(()) => state.notify_ok(format!("Switched to profile '{name}'")),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn copy_proxy_env(&self, shell: &str) {
        match self.state.core.copy_proxy_env_to_clipboard(shell) {
            Ok(_) => self.state.notify_ok(format!("Copied {shell} proxy env")),
            Err(e) => self.state.notify_err(e.to_string()),
        }
    }

    pub fn open_active_yaml(&self) {
        match self.state.core.active_yaml_path() {
            Some(path) => {
                if let Err(e) = open::that(&path) {
                    self.state.notify_err(e.to_string());
                }
            }
            None => self.state.notify_err("No active YAML file found"),
        }
    }

    pub fn open_external_webui(&self) {
        if let Some(url) = self.preferred_webui_url() {
            if let Err(e) = open::that(&url) {
                self.state.notify_err(e.to_string());
            }
        } else {
            self.state
                .notify_err("No external-controller URL configured");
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

    /// Minimal, streamlined titlebar: sidebar collapse + theme toggle on the left
    /// (with compact Proxy/TUN toggles when narrow so mobile viewports stay convenient),
    /// app name in the middle drag strip, and native window controls on the right.
    #[inline(never)]
    fn render_titlebar(
        &self,
        p: &Palette,
        is_compact: bool,
        window: &Window,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let s = i18n::strings(self.state.locale());
        let core_snap = self.state.core.snapshot();
        let tun_on = core_snap.tun_enabled.unwrap_or(false);
        let theme_setting = self.state.core.config().ui.theme;
        let is_maximized = window.is_maximized();

        let (theme_icon, theme_label) = match theme_setting {
            ThemeSetting::System => (IconName::Monitor, s.theme_system),
            ThemeSetting::Light => (IconName::Sun, s.theme_light),
            ThemeSetting::Dark => (IconName::Moon, s.theme_dark),
        };

        let lang_short = if self.state.locale().is_zh() {
            "中"
        } else {
            "EN"
        };

        let left_controls = h_flex()
            .h_full()
            .flex_shrink_0()
            .items_center()
            .gap_1()
            .pl(px(if cfg!(target_os = "macos") { 76.0 } else { 8.0 }))
            .when(!is_compact, |el| {
                el.child(
                    Button::new("tb-sidebar-toggle")
                        .xsmall()
                        .ghost()
                        .icon(Icon::new(if self.sidebar_collapsed {
                            IconName::PanelLeftOpen
                        } else {
                            IconName::PanelLeftClose
                        }))
                        .tooltip(if self.sidebar_collapsed {
                            s.sidebar_expand
                        } else {
                            s.sidebar_collapse
                        })
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.toggle_sidebar(cx);
                        })),
                )
            })
            .when(is_compact, |el| {
                el.child(
                    Button::new("tb-theme-compact")
                        .xsmall()
                        .ghost()
                        .icon(Icon::new(theme_icon))
                        .tooltip(format!("{}: {theme_label}", s.pref_theme))
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.cycle_theme_quick(window, cx);
                        })),
                )
                .child(
                    Button::new("tb-lang-compact")
                        .xsmall()
                        .ghost()
                        .label(lang_short)
                        .tooltip(s.pref_language)
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.toggle_language_quick(cx);
                        })),
                )
                .when(core_snap.capabilities.supports_system_proxy, |el| {
                    let btn = Button::new("tb-proxy-compact")
                        .xsmall()
                        .icon(Icon::new(IconName::Globe))
                        .tooltip(s.system_proxy)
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
                    let btn = Button::new("tb-tun-compact")
                        .xsmall()
                        .icon(Icon::new(if tun_on {
                            IconName::ShieldCheck
                        } else {
                            IconName::Shield
                        }))
                        .tooltip(s.tun_mode)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.toggle_tun();
                        }));
                    if tun_on { btn.primary() } else { btn.ghost() }
                })
            });

        // Dedicated drag strip with app name only — never overlaps interactive controls
        let drag_strip = h_flex()
            .id("titlebar-drag-strip")
            .flex_1()
            .min_w_0()
            .h_full()
            .px_2()
            .items_center()
            .window_control_area(WindowControlArea::Drag)
            .child(
                div()
                    .text_sm()
                    .font_weight(FontWeight::BOLD)
                    .text_color(p.foreground)
                    .truncate()
                    .child(s.app_title),
            );

        let win_controls: AnyElement = if cfg!(target_os = "macos") {
            div().w(px(6.0)).into_any_element()
        } else {
            let is_windows = cfg!(target_os = "windows");
            let max_icon = if is_maximized {
                IconName::Copy
            } else {
                IconName::Square
            };

            let make_ctrl =
                |id: &'static str, icon: IconName, area: WindowControlArea, is_close: bool| {
                    let hover_bg = if is_close { p.danger } else { p.hover };
                    let hover_fg = if is_close {
                        hsla(0.0, 0.0, 1.0, 1.0)
                    } else {
                        p.foreground
                    };
                    h_flex()
                        .id(id)
                        .w(px(38.0))
                        .h_full()
                        .items_center()
                        .justify_center()
                        .cursor_pointer()
                        .text_color(p.muted)
                        .hover(move |st| st.bg(hover_bg).text_color(hover_fg))
                        .when(is_windows, |el| el.window_control_area(area))
                        .when(!is_windows, move |el| {
                            el.on_click(move |_, window, _| match area {
                                WindowControlArea::Min => window.minimize_window(),
                                WindowControlArea::Max => window.zoom_window(),
                                WindowControlArea::Close => window.remove_window(),
                                _ => {}
                            })
                        })
                        .child(Icon::new(icon).size(px(13.0)))
                };

            h_flex()
                .h_full()
                .flex_shrink_0()
                .child(make_ctrl(
                    "wc-min",
                    IconName::Minus,
                    WindowControlArea::Min,
                    false,
                ))
                .child(make_ctrl("wc-max", max_icon, WindowControlArea::Max, false))
                .child(make_ctrl(
                    "wc-close",
                    IconName::X,
                    WindowControlArea::Close,
                    true,
                ))
                .into_any_element()
        };

        h_flex()
            .h(px(38.0))
            .w_full()
            .flex_shrink_0()
            .items_center()
            .bg(p.titlebar)
            .border_b_1()
            .border_color(p.border_subtle)
            .child(left_controls)
            .child(drag_strip)
            .child(win_controls)
            .into_any_element()
    }

    #[inline(never)]
    fn render_desktop_sidebar(
        &self,
        p: &Palette,
        backend_label: String,
        cx: &mut Context<Self>,
    ) -> AnyElement {
        let s = i18n::strings(self.state.locale());
        let core_snap = self.state.core.snapshot();
        let tun_on = core_snap.tun_enabled.unwrap_or(false);
        let collapsed = self.sidebar_collapsed;

        let nav_items = [
            (NavTab::Overview, IconName::Activity, s.nav_overview),
            (NavTab::Explorer, IconName::Compass, s.nav_explorer),
            (NavTab::Connections, IconName::Network, s.nav_connections),
            (NavTab::Core, IconName::Cpu, s.nav_core),
            (NavTab::Settings, IconName::Settings, s.nav_settings),
        ];

        let nav_section = v_flex()
            .flex_1()
            .gap_1()
            .children(nav_items.into_iter().map(|(tab, icon, label)| {
                let active = self.active_tab == tab;
                if collapsed {
                    h_flex()
                        .id(("nav-tab-c", tab as usize))
                        .size(px(42.0))
                        .mx_auto()
                        .items_center()
                        .justify_center()
                        .rounded(p.radius.md)
                        .cursor_pointer()
                        .bg(if active {
                            p.brand_soft
                        } else {
                            hsla(0.0, 0.0, 0.0, 0.0)
                        })
                        .hover(|st| st.bg(if active { p.brand_soft } else { p.hover }))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.switch_tab(tab, cx);
                        }))
                        .child(lucide(icon, 18.0, if active { p.brand } else { p.muted }))
                        .into_any_element()
                } else {
                    h_flex()
                        .id(("nav-tab", tab as usize))
                        .items_center()
                        .gap_2p5()
                        .h(px(38.0))
                        .px_3()
                        .rounded(p.radius.md)
                        .cursor_pointer()
                        .bg(if active {
                            p.brand_soft
                        } else {
                            hsla(0.0, 0.0, 0.0, 0.0)
                        })
                        .hover(|st| st.bg(if active { p.brand_soft } else { p.hover }))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.switch_tab(tab, cx);
                        }))
                        .child(lucide(icon, 16.0, if active { p.brand } else { p.muted }))
                        .child(
                            div()
                                .text_sm()
                                .font_weight(if active {
                                    FontWeight::SEMIBOLD
                                } else {
                                    FontWeight::MEDIUM
                                })
                                .text_color(if active { p.brand } else { p.foreground })
                                .truncate()
                                .child(label),
                        )
                        .into_any_element()
                }
            }));

        // Shared backend selector Popover (works in both expanded and collapsed sidebar!)
        let app_entity = cx.entity().clone();
        let all_backends = self.state.collector.all_statuses();
        let selected_backend_id = self.selected_backend_id;
        let p_pop = *p;
        let all_backends_label = s.all_backends;
        let pop_title = s.backend_select_title;

        let backend_trigger = if collapsed {
            Button::new("dock-backend-c")
                .small()
                .ghost()
                .icon(Icon::new(IconName::Server))
                .tooltip(backend_label.clone())
        } else {
            Button::new("dock-backend")
                .small()
                .ghost()
                .w_full()
                .justify_between()
                .icon(Icon::new(IconName::Server))
                .label(backend_label.clone())
        };

        let mut trig_style = StyleRefinement::default();
        if !collapsed {
            trig_style.size.width = Some(relative(1.0).into());
        }

        let backend_popover = Popover::new(if collapsed {
            "sidebar-backend-popover-c"
        } else {
            "sidebar-backend-popover"
        })
        .anchor(Anchor::BottomLeft)
        .trigger_style(trig_style)
        .trigger(backend_trigger)
        .content(move |_, _, cx| {
            let mut list = v_flex().w(px(210.0)).gap_1().child(
                div()
                    .px_2()
                    .pb_1()
                    .text_xs()
                    .font_weight(FontWeight::SEMIBOLD)
                    .text_color(p_pop.muted)
                    .child(pop_title),
            );

            // "All Backends" row
            let all_active = selected_backend_id.is_none();
            let app_all = app_entity.clone();
            list = list.child(
                h_flex()
                    .id("pop-backend-all")
                    .px_2p5()
                    .py_1p5()
                    .gap_2()
                    .items_center()
                    .justify_between()
                    .rounded(p_pop.radius.sm)
                    .cursor_pointer()
                    .bg(if all_active {
                        p_pop.brand_soft
                    } else {
                        hsla(0.0, 0.0, 0.0, 0.0)
                    })
                    .hover(|st| {
                        st.bg(if all_active {
                            p_pop.brand_soft
                        } else {
                            p_pop.hover
                        })
                    })
                    .on_click(cx.listener(move |pop_state, _, window, cx| {
                        app_all.update(cx, |app, cx| {
                            app.selected_backend_id = None;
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
                                if all_active { p_pop.brand } else { p_pop.muted },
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
                                        p_pop.brand
                                    } else {
                                        p_pop.foreground
                                    })
                                    .truncate()
                                    .child(all_backends_label),
                            ),
                    )
                    .when(all_active, |el| {
                        el.child(lucide(IconName::Check, 13.0, p_pop.brand))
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
                        .rounded(p_pop.radius.sm)
                        .cursor_pointer()
                        .bg(if active {
                            p_pop.brand_soft
                        } else {
                            hsla(0.0, 0.0, 0.0, 0.0)
                        })
                        .hover(|st| {
                            st.bg(if active {
                                p_pop.brand_soft
                            } else {
                                p_pop.hover
                            })
                        })
                        .on_click(cx.listener(move |pop_state, _, window, cx| {
                            app_one.update(cx, |app, cx| {
                                app.selected_backend_id = Some(bid);
                                cx.notify();
                            });
                            pop_state.dismiss(window, cx);
                        }))
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2()
                                .min_w_0()
                                .child(
                                    div()
                                        .size(px(7.0))
                                        .flex_shrink_0()
                                        .rounded(p_pop.radius.dot)
                                        .bg(if connected {
                                            p_pop.success
                                        } else {
                                            p_pop.muted
                                        }),
                                )
                                .child(
                                    div()
                                        .text_xs()
                                        .font_weight(if active {
                                            FontWeight::SEMIBOLD
                                        } else {
                                            FontWeight::MEDIUM
                                        })
                                        .text_color(if active {
                                            p_pop.brand
                                        } else {
                                            p_pop.foreground
                                        })
                                        .truncate()
                                        .child(name),
                                ),
                        )
                        .when(active, |el| {
                            el.child(lucide(IconName::Check, 13.0, p_pop.brand))
                        }),
                );
            }

            list
        });

        let theme_setting = self.state.core.config().ui.theme;
        let (theme_icon, theme_label) = match theme_setting {
            ThemeSetting::System => (IconName::Monitor, s.theme_system),
            ThemeSetting::Light => (IconName::Sun, s.theme_light),
            ThemeSetting::Dark => (IconName::Moon, s.theme_dark),
        };
        let lang_short = if self.state.locale().is_zh() {
            "中文"
        } else {
            "EN"
        };
        let lang_tiny = if self.state.locale().is_zh() {
            "中"
        } else {
            "EN"
        };

        let dock: AnyElement = if collapsed {
            v_flex()
                .pt_2()
                .border_t_1()
                .border_color(p.border_subtle)
                .gap_1p5()
                .items_center()
                .when(core_snap.capabilities.supports_system_proxy, |el| {
                    let btn = Button::new("dock-proxy-c")
                        .small()
                        .icon(Icon::new(IconName::Globe))
                        .tooltip(s.system_proxy)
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
                    let btn = Button::new("dock-tun-c")
                        .small()
                        .icon(Icon::new(if tun_on {
                            IconName::ShieldCheck
                        } else {
                            IconName::Shield
                        }))
                        .tooltip(s.tun_mode)
                        .on_click(cx.listener(|this, _, _, _| {
                            this.toggle_tun();
                        }));
                    if tun_on { btn.primary() } else { btn.ghost() }
                })
                .child(backend_popover)
                .child(
                    Button::new("dock-theme-c")
                        .small()
                        .ghost()
                        .icon(Icon::new(theme_icon))
                        .tooltip(format!("{}: {theme_label}", s.pref_theme))
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.cycle_theme_quick(window, cx);
                        })),
                )
                .child(
                    Button::new("dock-lang-c")
                        .small()
                        .ghost()
                        .label(lang_tiny)
                        .tooltip(s.pref_language)
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.toggle_language_quick(cx);
                        })),
                )
                .into_any_element()
        } else {
            v_flex()
                .pt_3()
                .border_t_1()
                .border_color(p.border_subtle)
                .gap_2p5()
                .when(core_snap.capabilities.supports_system_proxy, |el| {
                    el.child(
                        h_flex()
                            .px_1()
                            .items_center()
                            .justify_between()
                            .gap_2()
                            .child(
                                h_flex()
                                    .items_center()
                                    .gap_2()
                                    .min_w_0()
                                    .child(lucide(
                                        IconName::Globe,
                                        14.0,
                                        if core_snap.proxy_enabled {
                                            p.brand
                                        } else {
                                            p.muted
                                        },
                                    ))
                                    .child(
                                        div()
                                            .text_xs()
                                            .font_weight(FontWeight::MEDIUM)
                                            .text_color(p.foreground)
                                            .truncate()
                                            .child(s.system_proxy),
                                    ),
                            )
                            .child(
                                Switch::new("dock-proxy-switch")
                                    .small()
                                    .checked(core_snap.proxy_enabled)
                                    .on_click(cx.listener(|this, _, _, _| {
                                        this.toggle_system_proxy();
                                    })),
                            ),
                    )
                })
                .child(
                    h_flex()
                        .px_1()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .child(
                            h_flex()
                                .items_center()
                                .gap_2()
                                .min_w_0()
                                .child(lucide(
                                    if tun_on {
                                        IconName::ShieldCheck
                                    } else {
                                        IconName::Shield
                                    },
                                    14.0,
                                    if tun_on { p.brand } else { p.muted },
                                ))
                                .child(
                                    div()
                                        .text_xs()
                                        .font_weight(FontWeight::MEDIUM)
                                        .text_color(p.foreground)
                                        .truncate()
                                        .child(s.tun_mode),
                                ),
                        )
                        .child(
                            Switch::new("dock-tun-switch")
                                .small()
                                .checked(tun_on)
                                .on_click(cx.listener(|this, _, _, _| {
                                    this.toggle_tun();
                                })),
                        ),
                )
                .child(div().w_full().child(backend_popover))
                .child(
                    h_flex()
                        .pt_2()
                        .border_t_1()
                        .border_color(p.border_subtle)
                        .items_center()
                        .justify_between()
                        .gap_1()
                        .child(
                            Button::new("dock-theme")
                                .xsmall()
                                .ghost()
                                .icon(Icon::new(theme_icon))
                                .label(theme_label)
                                .tooltip(format!("{}: {theme_label}", s.pref_theme))
                                .on_click(cx.listener(|this, _, window, cx| {
                                    this.cycle_theme_quick(window, cx);
                                })),
                        )
                        .child(
                            Button::new("dock-lang")
                                .xsmall()
                                .ghost()
                                .label(lang_short)
                                .tooltip(s.pref_language)
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.toggle_language_quick(cx);
                                })),
                        ),
                )
                .into_any_element()
        };

        v_flex()
            .w(px(if collapsed { 66.0 } else { 228.0 }))
            .h_full()
            .flex_shrink_0()
            .border_r_1()
            .border_color(p.border_subtle)
            .bg(p.sidebar)
            .p(px(if collapsed { 10.0 } else { 12.0 }))
            .gap_3()
            .child(nav_section)
            .child(dock)
            .into_any_element()
    }

    /// iOS 26/27-inspired floating capsule tab bar (non-full-width centered pill, concentric
    /// global radius tokens, crisp active pill indicator and subtle hover feedback).
    #[inline(never)]
    fn render_floating_capsule_tabs(&self, p: &Palette, cx: &mut Context<Self>) -> AnyElement {
        let s = i18n::strings(self.state.locale());
        let nav_items = [
            (NavTab::Overview, IconName::Activity, s.tab_overview),
            (NavTab::Explorer, IconName::Compass, s.tab_explorer),
            (NavTab::Connections, IconName::Network, s.tab_connections),
            (NavTab::Core, IconName::Cpu, s.tab_core),
            (NavTab::Settings, IconName::Settings, s.tab_settings),
        ];

        h_flex()
            .absolute()
            .bottom(px(14.0))
            .left_0()
            .right_0()
            .justify_center()
            .px_3()
            .child(
                h_flex()
                    .p(px(5.0))
                    .gap(px(4.0))
                    .items_center()
                    .rounded(p.radius.capsule)
                    .bg(p.capsule_bg)
                    .border_1()
                    .border_color(p.capsule_border)
                    .when(p.shadow, |el| el.shadow_lg())
                    .children(nav_items.into_iter().map(|(tab, icon, label)| {
                        let active = self.active_tab == tab;
                        v_flex()
                            .id(("capsule-tab", tab as usize))
                            .min_w(px(58.0))
                            .px(px(12.0))
                            .py(px(6.0))
                            .items_center()
                            .justify_center()
                            .gap_0p5()
                            .rounded(p.radius.capsule_inner)
                            .border_1()
                            .border_color(if active {
                                p.capsule_active_border
                            } else {
                                hsla(0.0, 0.0, 0.0, 0.0)
                            })
                            .bg(if active {
                                p.capsule_active_bg
                            } else {
                                hsla(0.0, 0.0, 0.0, 0.0)
                            })
                            .cursor_pointer()
                            .hover(move |st| {
                                if active {
                                    st.bg(p.capsule_active_bg)
                                } else {
                                    st.bg(p.capsule_hover_bg)
                                }
                            })
                            .on_click(cx.listener(move |this, _, _, cx| {
                                this.switch_tab(tab, cx);
                            }))
                            .child(lucide(icon, 17.0, if active { p.brand } else { p.muted }))
                            .child(
                                div()
                                    .text_size(px(10.5))
                                    .font_weight(if active {
                                        FontWeight::SEMIBOLD
                                    } else {
                                        FontWeight::MEDIUM
                                    })
                                    .text_color(if active { p.brand } else { p.muted })
                                    .child(label),
                            )
                    })),
            )
            .into_any_element()
    }
}

impl Render for MiPulseApp {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let viewport_width = window.viewport_size().width;
        let is_compact = viewport_width < px(COMPACT_BREAKPOINT_PX);

        // Drain queued app notifications into GPUI Kit's native stackable Notification layer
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
        let ui_cfg = self.state.core.config().ui;
        let p = Palette::from_theme(&theme, &ui_cfg);
        let live = self
            .state
            .collector
            .aggregated_status(self.selected_backend_id);

        let backend_label = match self.selected_backend_id {
            None => s.all_backends.to_string(),
            Some(_) => live.backend_name.clone(),
        };

        let titlebar = self.render_titlebar(&p, is_compact, window, cx);

        let content: AnyElement = match self.active_tab {
            NavTab::Overview => {
                overview::render_overview(self, is_compact, viewport_width, cx).into_any_element()
            }
            NavTab::Explorer => explorer::render_explorer(self, is_compact, cx).into_any_element(),
            NavTab::Connections => {
                connections::render_connections(self, is_compact, cx).into_any_element()
            }
            NavTab::Core => core::render_core(self, is_compact, cx).into_any_element(),
            NavTab::Settings => settings::render_settings(self, is_compact, cx).into_any_element(),
        };

        let body: AnyElement = if is_compact {
            v_flex()
                .flex_1()
                .min_h_0()
                .w_full()
                .relative()
                .child(content)
                .child(self.render_floating_capsule_tabs(&p, cx))
                .into_any_element()
        } else {
            let sidebar = self.render_desktop_sidebar(&p, backend_label, cx);
            h_flex()
                .flex_1()
                .min_h_0()
                .w_full()
                .child(sidebar)
                .child(
                    v_flex()
                        .flex_1()
                        .h_full()
                        .min_w_0()
                        .relative()
                        .child(content),
                )
                .into_any_element()
        };

        v_flex()
            .size_full()
            .bg(p.canvas)
            .text_color(p.foreground)
            .child(titlebar)
            .child(body)
    }
}
