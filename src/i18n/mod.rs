#![allow(dead_code)]

mod en_us;
mod zh_cn;

use crate::config::LanguageSetting;
use crate::platform::{AutostartLevel, PlatformKind};

pub use en_us::EN_US;
pub use zh_cn::ZH_CN;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Locale {
    ZhCn,
    EnUs,
}

impl Locale {
    pub fn resolve(setting: LanguageSetting) -> Self {
        match setting {
            LanguageSetting::ZhCn => Locale::ZhCn,
            LanguageSetting::EnUs => Locale::EnUs,
            LanguageSetting::Auto => detect_system_locale(),
        }
    }

    pub fn is_zh(self) -> bool {
        matches!(self, Locale::ZhCn)
    }
}

/// Synchronizes GPUI Kit's internal `rust_i18n` locale (used by Calendar, DatePicker, etc.)
/// with mipulse's active language setting.
pub fn sync_gpui_locale(locale: Locale) {
    gpui_kit::component::set_locale(match locale {
        Locale::ZhCn => "zh-CN",
        Locale::EnUs => "en",
    });
}

fn detect_system_locale() -> Locale {
    for key in ["LC_ALL", "LC_MESSAGES", "LANG"] {
        if let Ok(val) = std::env::var(key)
            && val.to_ascii_lowercase().starts_with("zh")
        {
            return Locale::ZhCn;
        }
    }
    #[cfg(windows)]
    {
        Locale::ZhCn
    }
    #[cfg(not(windows))]
    {
        Locale::EnUs
    }
}

pub struct Strings {
    pub app_title: &'static str,
    pub app_subtitle: &'static str,

    // Navigation (desktop full + mobile compact labels)
    pub nav_overview: &'static str,
    pub nav_explorer: &'static str,
    pub nav_connections: &'static str,
    pub nav_core: &'static str,
    pub nav_settings: &'static str,
    pub tab_overview: &'static str,
    pub tab_explorer: &'static str,
    pub tab_connections: &'static str,
    pub tab_core: &'static str,
    pub tab_settings: &'static str,
    pub sidebar_collapse: &'static str,
    pub sidebar_expand: &'static str,
    pub backend_select_title: &'static str,

    // Common
    pub refresh: &'static str,
    pub save: &'static str,
    pub cancel: &'static str,
    pub delete: &'static str,
    pub add: &'static str,
    pub apply: &'static str,
    pub search_placeholder: &'static str,
    pub all_backends: &'static str,
    pub managed_core_badge: &'static str,
    pub connected: &'static str,
    pub disconnected: &'static str,
    pub running: &'static str,
    pub stopped: &'static str,
    pub enabled: &'static str,
    pub disabled: &'static str,
    pub upload: &'static str,
    pub download: &'static str,
    pub total: &'static str,
    pub count: &'static str,
    pub no_data: &'static str,
    pub empty_hint: &'static str,
    pub open_webui_short: &'static str,

    // Time ranges
    pub range_1h: &'static str,
    pub range_24h: &'static str,
    pub range_7d: &'static str,
    pub range_30d: &'static str,
    pub range_all: &'static str,
    pub range_custom_placeholder: &'static str,

    // Overview
    pub overview_tab_trend: &'static str,
    pub overview_tab_analytics: &'static str,
    pub kpi_realtime_speed: &'static str,
    pub kpi_total_traffic: &'static str,
    pub kpi_fakeip_ratio: &'static str,
    pub kpi_active_connections: &'static str,
    pub chart_traffic_trend: &'static str,
    pub chart_type_area: &'static str,
    pub chart_type_bar: &'static str,
    pub chart_type_split: &'static str,
    pub metric_both: &'static str,
    pub metric_download: &'static str,
    pub metric_upload: &'static str,
    pub chart_top_outbounds: &'static str,
    pub chart_top_processes: &'static str,
    pub chart_top_hosts: &'static str,
    pub chart_dns_breakdown: &'static str,
    pub traffic_breakdown_title: &'static str,
    pub traffic_direction_title: &'static str,
    pub click_to_explore_hint: &'static str,
    pub filter_hide_direct: &'static str,
    pub toggle_domain_grouping_short: &'static str,

    // Explorer
    pub explorer_title: &'static str,
    pub dim_process: &'static str,
    pub dim_host: &'static str,
    pub dim_outbound: &'static str,
    pub dim_rule: &'static str,
    pub dim_source_ip: &'static str,
    pub dim_dns_mode: &'static str,
    pub dns_all: &'static str,
    pub dns_fakeip: &'static str,
    pub dns_unresolved: &'static str,
    pub dns_normal: &'static str,
    pub dns_badge_fakeip: &'static str,
    pub dns_badge_unresolved: &'static str,
    pub dns_badge_normal: &'static str,
    pub dns_badge_redir: &'static str,
    pub back_to_list: &'static str,
    pub substats_title: &'static str,
    pub select_item_hint: &'static str,

    // Connections
    pub connections_title: &'static str,
    pub close_all_connections: &'static str,
    pub close_connection: &'static str,
    pub col_host: &'static str,
    pub col_process: &'static str,
    pub col_outbound: &'static str,
    pub col_rule: &'static str,
    pub col_dns: &'static str,
    pub col_speed: &'static str,
    pub col_traffic: &'static str,
    pub col_action: &'static str,
    pub conn_pause: &'static str,
    pub conn_resume: &'static str,
    pub conn_paused_badge: &'static str,
    pub conn_page_size_label: &'static str,
    pub conn_showing_range: &'static str,

    // Core tabs & controls
    pub core_title: &'static str,
    pub core_tab_runtime: &'static str,
    pub core_tab_profiles: &'static str,
    pub core_tab_binary: &'static str,
    pub core_tab_backends: &'static str,
    pub core_status: &'static str,
    pub core_start: &'static str,
    pub core_restart: &'static str,
    pub core_stop: &'static str,
    pub core_binary_path: &'static str,
    pub core_browse: &'static str,
    pub core_auto_start: &'static str,
    pub system_proxy: &'static str,
    pub tun_mode: &'static str,
    pub copy_proxy_ps: &'static str,
    pub copy_proxy_cmd: &'static str,
    pub copy_proxy_bash: &'static str,
    pub open_yaml: &'static str,
    pub open_webui: &'static str,
    pub webui_hint: &'static str,
    pub restart_as_admin: &'static str,
    pub profiles_title: &'static str,
    pub profile_local: &'static str,
    pub profile_url: &'static str,
    pub profile_activate: &'static str,
    pub profile_active_badge: &'static str,
    pub profile_name: &'static str,
    pub profile_source: &'static str,
    pub backends_title: &'static str,
    pub backend_name: &'static str,
    pub backend_url: &'static str,
    pub backend_secret: &'static str,

    // Platform localized hints
    pub tun_hint_windows: &'static str,
    pub tun_hint_macos: &'static str,
    pub tun_hint_linux: &'static str,
    pub system_proxy_unsupported_linux: &'static str,

    // Settings tabs & controls
    pub settings_title: &'static str,
    pub settings_tab_general: &'static str,
    pub settings_tab_appearance: &'static str,
    pub settings_tab_storage: &'static str,
    pub settings_tab_about: &'static str,
    pub autostart_title: &'static str,
    pub autostart_off: &'static str,
    pub autostart_normal: &'static str,
    pub autostart_admin: &'static str,
    pub autostart_delay: &'static str,
    pub tray_behavior_title: &'static str,
    pub prefs_title: &'static str,
    pub pref_interface_group: &'static str,
    pub pref_language: &'static str,
    pub pref_theme: &'static str,
    pub pref_theme_preset: &'static str,
    pub theme_custom: &'static str,
    pub theme_custom_color: &'static str,
    pub pref_radius: &'static str,
    pub radius_sharp: &'static str,
    pub radius_compact: &'static str,
    pub radius_default: &'static str,
    pub radius_rounded: &'static str,
    pub radius_custom: &'static str,
    pub radius_custom_label: &'static str,
    pub pref_ui_density: &'static str,
    pub density_xsmall: &'static str,
    pub density_compact: &'static str,
    pub density_standard: &'static str,
    pub density_large: &'static str,
    pub pref_shadow: &'static str,
    pub pref_font: &'static str,
    pub font_system_default: &'static str,
    pub font_select_placeholder: &'static str,
    pub font_search_placeholder: &'static str,
    pub theme_system: &'static str,
    pub theme_light: &'static str,
    pub theme_dark: &'static str,
    pub pref_filter_direct: &'static str,
    pub pref_domain_grouping: &'static str,
    pub pref_autostart_to_tray: &'static str,
    pub pref_autostart_to_tray_desc: &'static str,
    pub pref_autostart_to_tray_close_warn: &'static str,
    pub pref_close_to_tray: &'static str,
    pub pref_close_to_tray_desc: &'static str,
    pub pref_tray_unavailable_desc: &'static str,
    pub storage_title: &'static str,
    pub storage_db_size: &'static str,
    pub storage_detail_rows: &'static str,
    pub storage_summary_rows: &'static str,
    pub storage_vacuum: &'static str,
    pub storage_flush: &'static str,
    pub storage_clear_all: &'static str,
    pub storage_range_title: &'static str,
    pub storage_range_placeholder: &'static str,
    pub storage_range_required: &'static str,
    pub storage_clear_range: &'static str,
    pub storage_older_7d: &'static str,
    pub storage_older_30d: &'static str,
    pub storage_older_90d: &'static str,

    // Dialog confirmations
    pub confirm_close_all_title: &'static str,
    pub confirm_close_all_desc: &'static str,
    pub confirm_clear_all_title: &'static str,
    pub confirm_clear_all_desc: &'static str,
    pub confirm_clear_range_title: &'static str,
    pub confirm_clear_range_desc: &'static str,

    // About
    pub about_title: &'static str,
    pub about_description: &'static str,
    pub about_version: &'static str,
    pub about_license: &'static str,
    pub about_tech_stack: &'static str,
    pub about_repository: &'static str,
    pub about_open_github: &'static str,

    // Software Update
    pub update_section_title: &'static str,
    pub update_auto_check: &'static str,
    pub update_auto_check_desc: &'static str,
    pub update_check_btn: &'static str,
    pub update_checking: &'static str,
    pub update_up_to_date: &'static str,
    pub update_available_title: &'static str,
    pub update_install_btn: &'static str,
    pub update_open_release_btn: &'static str,
    pub update_downloading: &'static str,
    pub update_installing: &'static str,
    pub update_manual_hint: &'static str,
    pub update_failed_prefix: &'static str,
    pub update_status_badge: &'static str,
    pub toast_update_up_to_date: &'static str,
    pub toast_update_available: &'static str,

    // Tray
    pub tray_open_window: &'static str,
    pub tray_start_core: &'static str,
    pub tray_restart_core: &'static str,
    pub tray_stop_core: &'static str,
    pub tray_system_proxy: &'static str,
    pub tray_tun_mode: &'static str,
    pub tray_profiles: &'static str,
    pub tray_copy_env: &'static str,
    pub tray_open_yaml: &'static str,
    pub tray_open_webui: &'static str,
    pub tray_quit: &'static str,
    pub tray_quit_stop_core: &'static str,

    // File picker prompts & Toasts
    pub pick_core_binary_prompt: &'static str,
    pub pick_yaml_prompt: &'static str,
    pub toast_closed_all_conns: &'static str,
    pub toast_core_started: &'static str,
    pub toast_core_restarted: &'static str,
    pub toast_core_stopped: &'static str,
    pub toast_proxy_enabled: &'static str,
    pub toast_proxy_disabled: &'static str,
    pub toast_tun_enabled: &'static str,
    pub toast_tun_disabled: &'static str,
    pub toast_switched_profile: &'static str,
    pub toast_copied_proxy_env: &'static str,
    pub toast_no_active_yaml: &'static str,
    pub toast_no_webui_url: &'static str,
    pub toast_saved_core_path: &'static str,
    pub toast_profile_fields_required: &'static str,
    pub toast_saved_profile: &'static str,
    pub toast_added_backend: &'static str,
    pub toast_flushed_buffer: &'static str,
    pub toast_vacuum_done: &'static str,
    pub toast_cleared_all_traffic: &'static str,
    pub toast_deleted_range_rows: &'static str,
    pub toast_deleted_older_rows: &'static str,
    pub toast_autostart_updated: &'static str,
    pub toast_autostart_off: &'static str,
    pub err_start_core_before_tun: &'static str,
    pub err_no_controller_yaml: &'static str,
    pub err_no_proxy_port_yaml: &'static str,
    pub err_no_active_profile: &'static str,
    pub err_profile_yaml_empty: &'static str,
    pub err_core_path_empty: &'static str,
    pub err_core_exited: &'static str,
    pub err_profile_not_found: &'static str,
    pub err_read_local_yaml: &'static str,
    pub err_remote_not_cached: &'static str,
    pub sidebar_nav_group: &'static str,
    pub sidebar_system_group: &'static str,
    pub core_tab_engine: &'static str,
    pub explorer_share_chart: &'static str,
    pub explorer_subdomains: &'static str,
    pub explorer_items_suffix: &'static str,
    pub storage_db_path: &'static str,
    pub other_items: &'static str,

    // System proxy customization
    pub sys_proxy_config_title: &'static str,
    pub sys_proxy_mode_default: &'static str,
    pub sys_proxy_mode_custom: &'static str,
    pub sys_proxy_host: &'static str,
    pub sys_proxy_port: &'static str,
    pub sys_proxy_bypass: &'static str,
    pub sys_proxy_reset_default: &'static str,
    pub sys_proxy_default_desc: &'static str,
    pub toast_saved_sys_proxy: &'static str,
    pub err_invalid_proxy_port: &'static str,

    // Core backends tab
    pub core_backend_switch_view: &'static str,
    pub core_backend_active_view: &'static str,

    // Storage enhancements
    pub storage_time_span: &'static str,
    pub storage_retention_title: &'static str,
    pub storage_retention_days: &'static str,
    pub storage_cleanup_title: &'static str,
    pub storage_cleanup_scope: &'static str,

    // Charts & Explorer enhancements
    pub explorer_view_ranking: &'static str,
    pub explorer_view_flow: &'static str,
    pub explorer_search_placeholder: &'static str,
    pub explorer_scale_linear: &'static str,
    pub explorer_scale_sqrt: &'static str,
    pub explorer_top3_concentration: &'static str,
    pub explorer_active_items: &'static str,
    pub explorer_entity_trend: &'static str,
    pub explorer_col_name: &'static str,
    pub explorer_col_hits: &'static str,
    pub explorer_col_share: &'static str,
    pub flow_proc_outbound: &'static str,
    pub flow_rule_outbound: &'static str,
    pub flow_proc_host: &'static str,
    pub flow_outbound_host: &'static str,
    pub chart_peak: &'static str,
    pub chart_avg: &'static str,
    pub chart_bucket_rate: &'static str,
}

impl Strings {
    pub fn tun_privilege_hint(&self, platform: PlatformKind) -> &'static str {
        match platform {
            PlatformKind::Windows => self.tun_hint_windows,
            PlatformKind::MacOs => self.tun_hint_macos,
            PlatformKind::Linux => self.tun_hint_linux,
        }
    }

    pub fn system_proxy_note(
        &self,
        platform: PlatformKind,
        supported: bool,
    ) -> Option<&'static str> {
        if !supported && platform == PlatformKind::Linux {
            Some(self.system_proxy_unsupported_linux)
        } else {
            None
        }
    }

    pub fn autostart_level_label(&self, level: AutostartLevel) -> &'static str {
        match level {
            AutostartLevel::Off => self.autostart_off,
            AutostartLevel::Normal => self.autostart_normal,
            AutostartLevel::Admin => self.autostart_admin,
        }
    }

    pub fn fmt_switched_profile(&self, name: &str) -> String {
        self.toast_switched_profile.replace("{name}", name)
    }

    pub fn fmt_copied_proxy_env(&self, shell: &str) -> String {
        self.toast_copied_proxy_env.replace("{shell}", shell)
    }

    pub fn fmt_saved_profile(&self, name: &str) -> String {
        self.toast_saved_profile.replace("{name}", name)
    }

    pub fn fmt_profile_not_found(&self, name: &str) -> String {
        self.err_profile_not_found.replace("{name}", name)
    }

    pub fn fmt_read_local_yaml(&self, path: &str) -> String {
        self.err_read_local_yaml.replace("{path}", path)
    }

    pub fn fmt_vacuum_done(&self, before: &str, after: &str) -> String {
        self.toast_vacuum_done
            .replace("{before}", before)
            .replace("{after}", after)
    }

    pub fn fmt_deleted_range_rows(&self, detail: usize, daily: usize) -> String {
        self.toast_deleted_range_rows
            .replace("{detail}", &detail.to_string())
            .replace("{daily}", &daily.to_string())
    }

    pub fn fmt_deleted_older_rows(&self, detail: usize, daily: usize, days: i64) -> String {
        self.toast_deleted_older_rows
            .replace("{detail}", &detail.to_string())
            .replace("{daily}", &daily.to_string())
            .replace("{days}", &days.to_string())
    }

    pub fn fmt_autostart_updated(&self, level: AutostartLevel, delay: u32) -> String {
        if level == AutostartLevel::Off {
            self.toast_autostart_off.to_string()
        } else {
            self.toast_autostart_updated
                .replace("{level}", self.autostart_level_label(level))
                .replace("{delay}", &delay.to_string())
        }
    }

    pub fn fmt_conn_showing_range(&self, start: usize, end: usize, total: usize) -> String {
        self.conn_showing_range
            .replace("{start}", &start.to_string())
            .replace("{end}", &end.to_string())
            .replace("{total}", &total.to_string())
    }

    pub fn fmt_update_up_to_date(&self, version: &str) -> String {
        self.toast_update_up_to_date.replace("{version}", version)
    }

    pub fn fmt_update_available(&self, version: &str) -> String {
        self.toast_update_available.replace("{version}", version)
    }

    pub fn fmt_retention_days(&self, days: u32) -> String {
        self.storage_retention_days
            .replace("{days}", &days.to_string())
    }
}

pub fn strings(locale: Locale) -> &'static Strings {
    match locale {
        Locale::ZhCn => &ZH_CN,
        Locale::EnUs => &EN_US,
    }
}
