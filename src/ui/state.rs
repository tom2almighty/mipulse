use crate::app_state::AppState;
use crate::config::{ProfileKind, ThemePreset};
use crate::mihomo::{DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED, DNS_MODE_NORMAL};
use crate::storage::{
    BackendRecord, DAILY_BUCKET_MS, Dimension, FlowKind, OverviewAnalyticsSnapshot,
    OverviewTrendSnapshot, SortBy, StorageStats, parse_date_range_ms,
};
use crate::theme::{parse_hex_color, preset_spec};
use gpui_kit::component::VirtualListScrollHandle;
use gpui_kit::component::color_picker::ColorPickerState;
use gpui_kit::component::date_picker::{DatePickerState, DateTime};
use gpui_kit::component::h_flex;
use gpui_kit::component::input::InputState;
use gpui_kit::component::select::{SearchableVec, SelectItem, SelectState};
use gpui_kit::component::slider::SliderState;
use gpui_kit::*;
use rust_i18n::t;
use std::time::Instant;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum NavTab {
    Overview,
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

#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub enum TrendChartKind {
    #[default]
    Bar,
    Area,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub enum TrendMetric {
    #[default]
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
pub enum CoreTab {
    Local,
    Backends,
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

pub fn build_theme_preset_options(
    is_zh: bool,
    custom_hex: &str,
    active_preset: ThemePreset,
) -> (Vec<ThemePresetOption>, usize) {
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
        label: t!("theme.custom").to_string().into(),
        swatch: custom_swatch,
    });

    let selected_row = options
        .iter()
        .position(|opt| opt.preset == active_preset)
        .unwrap_or(0);
    (options, selected_row)
}

#[derive(Clone)]
pub struct DnsFilterOption {
    pub value: String,
    pub label: SharedString,
}

impl SelectItem for DnsFilterOption {
    type Value = String;

    fn title(&self) -> SharedString {
        self.label.clone()
    }

    fn value(&self) -> &Self::Value {
        &self.value
    }
}

pub fn build_dns_filter_options(active_filter: &str) -> (Vec<DnsFilterOption>, usize) {
    let options = vec![
        DnsFilterOption {
            value: String::new(),
            label: t!("dns.all").to_string().into(),
        },
        DnsFilterOption {
            value: DNS_MODE_FAKE_IP.to_string(),
            label: t!("dns.fakeip_short").to_string().into(),
        },
        DnsFilterOption {
            value: DNS_MODE_FAKE_IP_UNRESOLVED.to_string(),
            label: t!("dns.unresolved").to_string().into(),
        },
        DnsFilterOption {
            value: DNS_MODE_NORMAL.to_string(),
            label: t!("dns.normal").to_string().into(),
        },
    ];
    let selected_row = options
        .iter()
        .position(|opt| opt.value == active_filter)
        .unwrap_or(0);
    (options, selected_row)
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OverviewQueryKey {
    pub sub_tab: OverviewSubTab,
    pub backend_id: Option<i64>,
    pub time_range: TimeRange,
    pub custom_range_ms: Option<(i64, i64)>,
    pub dns_filter: String,
    pub insight_tab: OverviewInsightTab,
    pub explorer_view_mode: ExplorerViewMode,
    pub explorer_dim: Dimension,
    pub explorer_drill_dim: Option<Dimension>,
    pub explorer_sort: SortBy,
    pub explorer_selected_label: Option<String>,
    pub explorer_flow_kind: FlowKind,
    pub domain_grouping: bool,
    pub exclude_direct: bool,
    pub is_compact: bool,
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
    pub core_tab: CoreTab,
    pub settings_tab: SettingsTab,
    pub core_settings_open: bool,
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

    // Async view-model caches (keep render() free of synchronous SQLite I/O)
    pub overview_trend_cache: OverviewTrendSnapshot,
    pub overview_analytics_cache: OverviewAnalyticsSnapshot,
    pub overview_loaded_key: Option<OverviewQueryKey>,
    pub overview_pending_key: Option<OverviewQueryKey>,
    pub overview_loaded_data_ver: u64,
    pub overview_last_refresh_at: Option<Instant>,
    pub overview_fetch_seq: u64,
    pub overview_fetch_in_flight: bool,

    pub storage_stats_cache: StorageStats,
    pub storage_stats_loaded: bool,
    pub storage_stats_in_flight: bool,
    pub storage_cleanup_backend_id: Option<i64>,

    pub backends_cache: Vec<BackendRecord>,
    pub backends_loaded: bool,
    pub backends_in_flight: bool,

    // Stateful GPUI Kit components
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
    pub dns_filter_select: Entity<SelectState<SearchableVec<DnsFilterOption>>>,
    pub custom_color_picker: Entity<ColorPickerState>,
    pub custom_radius_slider: Entity<SliderState>,
    pub autostart_delay_input: Entity<InputState>,
    pub explorer_scroll_handle: VirtualListScrollHandle,

    pub _subscriptions: Vec<Subscription>,
}

#[cfg(test)]
mod tests {
    use super::{DAILY_BUCKET_MS, TimeRange};

    #[test]
    fn day7_and_custom_over_2d_use_daily_buckets_with_summary() {
        let now = 1_750_000_000_000_i64;
        let (start, end, bucket, use_summary, daily_fmt) = TimeRange::Day7.query_params(now, None);
        assert_eq!(end, now);
        assert_eq!(start, now - 7 * DAILY_BUCKET_MS);
        assert_eq!(bucket, DAILY_BUCKET_MS);
        assert!(use_summary);
        assert!(daily_fmt);

        let (_, _, b_short, sum_short, fmt_short) =
            TimeRange::Custom.query_params(now, Some((now - 3_600_000, now)));
        assert_eq!(b_short, 60_000);
        assert!(!sum_short);
        assert!(!fmt_short);

        let (_, _, b_mid, sum_mid, fmt_mid) =
            TimeRange::Custom.query_params(now, Some((now - 86_400_000, now)));
        assert_eq!(b_mid, 3_600_000);
        assert!(!sum_mid);
        assert!(!fmt_mid);

        let (_, _, b_long, sum_long, fmt_long) =
            TimeRange::Custom.query_params(now, Some((now - 5 * DAILY_BUCKET_MS, now)));
        assert_eq!(b_long, DAILY_BUCKET_MS);
        assert!(sum_long);
        assert!(fmt_long);
    }
}
