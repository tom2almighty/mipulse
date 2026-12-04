use crate::config::{LanguageSetting, RadiusPreset, ThemePreset, ThemeSetting, UiDensity};
use crate::i18n::{self, Locale};
use crate::storage::{Dimension, OverviewTrendSnapshot};
use crate::theme::apply_ui_theme;
use gpui_kit::component::select::SearchableVec;
use gpui_kit::component::{IndexPath, VirtualListScrollHandle};
use gpui_kit::*;
use rust_i18n::t;
use std::time::{Duration, Instant};

use super::state::{
    ExplorerViewMode, MiPulseApp, NavTab, OverviewInsightTab, OverviewQueryKey, OverviewSubTab,
    SettingsTab, TimeRange, build_dns_filter_options, build_theme_preset_options,
};

impl MiPulseApp {
    pub fn ensure_fonts_loaded(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.fonts_loaded {
            return;
        }
        self.fonts_loaded = true;
        self.refresh_font_select_options(window, cx);
    }

    pub fn refresh_font_select_options(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        self.font_default_sentinel = t!("settings.font_system_default").to_string();
        let mut installed_fonts = if self.fonts_loaded {
            let mut names = cx.text_system().all_font_names();
            names.retain(|name| !name.starts_with('@') && !name.trim().is_empty());
            names.sort_by_key(|f| f.to_ascii_lowercase());
            names.dedup();
            names
        } else {
            Vec::new()
        };

        let cur_font = self.state.core.config().ui.font_family.trim().to_string();
        if !self.fonts_loaded && !cur_font.is_empty() {
            installed_fonts.push(cur_font.clone());
        }

        let mut font_options = Vec::with_capacity(installed_fonts.len() + 1);
        font_options.push(self.font_default_sentinel.clone());
        font_options.extend(installed_fonts);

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
                            .map(Ok::<OverviewTrendSnapshot, _>),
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
            self.state.locale().is_zh(),
            &cfg.ui.custom_primary_hex,
            cfg.ui.theme_preset,
        );
        self.theme_preset_select.update(cx, |sel, cx| {
            sel.set_items(SearchableVec::new(options), window, cx);
            sel.set_selected_index(Some(IndexPath::default().row(selected_row)), window, cx);
        });
    }

    pub fn sync_dns_filter_select(&self, window: &mut Window, cx: &mut Context<Self>) {
        let (options, selected_row) = build_dns_filter_options(&self.dns_filter);
        self.dns_filter_select.update(cx, |sel, cx| {
            sel.set_items(SearchableVec::new(options), window, cx);
            sel.set_selected_index(Some(IndexPath::default().row(selected_row)), window, cx);
        });
    }

    pub fn sync_locale_controls(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let search_ph = t!("explorer.search_placeholder").to_string();
        let core_ph = t!("core.path_placeholder").to_string();
        let prof_name_ph = t!("profile.name").to_string();
        let prof_src_ph = t!("profile.source").to_string();
        let bk_name_ph = t!("backend.name").to_string();
        let bk_url_ph = t!("backend.url_placeholder").to_string();
        let bk_sec_ph = t!("backend.secret").to_string();

        self.explorer_search_input
            .update(cx, |st, cx| st.set_placeholder(search_ph, window, cx));
        self.core_path_input
            .update(cx, |st, cx| st.set_placeholder(core_ph, window, cx));
        self.profile_name_input
            .update(cx, |st, cx| st.set_placeholder(prof_name_ph, window, cx));
        self.profile_source_input
            .update(cx, |st, cx| st.set_placeholder(prof_src_ph, window, cx));
        self.backend_name_input
            .update(cx, |st, cx| st.set_placeholder(bk_name_ph, window, cx));
        self.backend_url_input
            .update(cx, |st, cx| st.set_placeholder(bk_url_ph, window, cx));
        self.backend_secret_input
            .update(cx, |st, cx| st.set_placeholder(bk_sec_ph, window, cx));

        self.sync_theme_preset_select(window, cx);
        self.sync_dns_filter_select(window, cx);
        self.refresh_font_select_options(window, cx);
    }

    pub fn apply_language(
        &mut self,
        lang: LanguageSetting,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let mut next = self.state.core.config();
        next.ui.language = lang;
        let _ = self.state.core.save_config(next);
        i18n::sync_locale(Locale::resolve(lang));
        self.sync_locale_controls(window, cx);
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

    /// Quick-toggles UI language between Chinese and English, refreshing all inputs & dropdowns.
    pub fn toggle_language_quick(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let next_lang = if self.state.locale().is_zh() {
            LanguageSetting::EnUs
        } else {
            LanguageSetting::ZhCn
        };
        self.apply_language(next_lang, window, cx);
    }

    // --- Async Mihomo & Core Actions ---

    pub fn start_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let loc = state.locale().code();
            match state.core.start_core().await {
                Ok(()) => state.notify_ok(t!("toast.core_started", locale = loc)),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn restart_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let loc = state.locale().code();
            match state.core.restart_core().await {
                Ok(()) => state.notify_ok(t!("toast.core_restarted", locale = loc)),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn stop_managed_core(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let loc = state.locale().code();
            match state.core.stop_core(true).await {
                Ok(()) => state.notify_ok(t!("toast.core_stopped", locale = loc)),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn toggle_system_proxy(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let loc = state.locale().code();
            match state.core.toggle_system_proxy().await {
                Ok(()) => {
                    let on = state.core.snapshot().proxy_enabled;
                    state.notify_ok(t!(
                        if on {
                            "toast.proxy_enabled"
                        } else {
                            "toast.proxy_disabled"
                        },
                        locale = loc
                    ));
                }
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn toggle_tun(&self) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let loc = state.locale().code();
            match state.core.toggle_tun().await {
                Ok(()) => {
                    let on = state.core.snapshot().tun_enabled.unwrap_or(false);
                    state.notify_ok(t!(
                        if on {
                            "toast.tun_enabled"
                        } else {
                            "toast.tun_disabled"
                        },
                        locale = loc
                    ));
                }
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn switch_profile(&self, name: String) {
        let state = self.state.clone();
        self.state.runtime.spawn(async move {
            let loc = state.locale().code();
            match state.core.switch_profile(&name).await {
                Ok(()) => state.notify_ok(t!("toast.switched_profile", locale = loc, name = &name)),
                Err(e) => state.notify_err(e.to_string()),
            }
        });
    }

    pub fn copy_proxy_env(&self, shell: &str) {
        match self.state.core.copy_proxy_env_to_clipboard(shell) {
            Ok(_) => self
                .state
                .notify_ok(t!("toast.copied_proxy_env", shell = shell)),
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
            None => self.state.notify_err(t!("toast.no_active_yaml")),
        }
    }

    pub fn open_external_webui(&self) {
        if let Some(url) = self.preferred_webui_url() {
            if let Err(e) = open::that(&url) {
                self.state.notify_err(e.to_string());
            }
        } else {
            self.state.notify_err(t!("toast.no_webui_url"));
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
}
