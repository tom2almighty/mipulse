use crate::config::ThemeSetting;
use crate::i18n::Locale;
use crate::icons::{self, TrayIconState};
use anyhow::{Context, Result};
use std::collections::HashMap;
use tray_icon::menu::{
    CheckMenuItem, Menu, MenuEvent, MenuId, MenuItem, PredefinedMenuItem, Submenu,
};
use tray_icon::{MouseButton, MouseButtonState, TrayIcon, TrayIconBuilder, TrayIconEvent};

#[derive(Debug, Clone)]
pub enum TrayAction {
    OpenWindow,
    StartCore,
    RestartCore,
    StopCore,
    ToggleSystemProxy,
    ToggleTun,
    SwitchProfile(String),
    CopyProxyEnv(&'static str),
    OpenYaml,
    OpenWebUi,
    QuitStopCore,
}

#[derive(Debug, Clone, PartialEq, Eq)]
struct TrayMenuKey {
    locale: Locale,
    theme_setting: ThemeSetting,
    core_running: bool,
    proxy_enabled: bool,
    tun_enabled: bool,
    supports_system_proxy: bool,
    active_profile: String,
    profiles: Vec<String>,
    has_webui: bool,
}

#[derive(Debug, Clone)]
pub struct TrayRenderState {
    pub locale: Locale,
    pub theme_setting: ThemeSetting,
    pub core_running: bool,
    pub proxy_enabled: bool,
    pub tun_enabled: bool,
    pub supports_system_proxy: bool,
    pub active_profile: String,
    pub profiles: Vec<String>,
    pub has_webui: bool,
    pub tooltip: String,
}

impl TrayRenderState {
    fn menu_key(&self) -> TrayMenuKey {
        TrayMenuKey {
            locale: self.locale,
            theme_setting: self.theme_setting,
            core_running: self.core_running,
            proxy_enabled: self.proxy_enabled,
            tun_enabled: self.tun_enabled,
            supports_system_proxy: self.supports_system_proxy,
            active_profile: self.active_profile.clone(),
            profiles: self.profiles.clone(),
            has_webui: self.has_webui,
        }
    }
}

pub struct TrayController {
    tray: TrayIcon,
    actions: HashMap<MenuId, TrayAction>,
    last_icon_state: TrayIconState,
    last_menu_key: TrayMenuKey,
    last_tooltip: String,
}

impl TrayController {
    pub fn new(state: &TrayRenderState) -> Result<Self> {
        let icon_state = compute_icon_state(state);
        let icon = icons::build_tray_icon(icon_state)?;
        let (menu, actions) = build_menu(state);

        let tray = TrayIconBuilder::new()
            .with_tooltip(&state.tooltip)
            .with_icon(icon)
            .with_menu(Box::new(menu))
            .with_menu_on_left_click(false)
            .build()
            .context("Failed to initialize system tray icon")?;

        Ok(Self {
            tray,
            actions,
            last_icon_state: icon_state,
            last_menu_key: state.menu_key(),
            last_tooltip: state.tooltip.clone(),
        })
    }

    pub fn update(&mut self, state: &TrayRenderState) {
        let icon_state = compute_icon_state(state);
        if icon_state != self.last_icon_state
            && let Ok(icon) = icons::build_tray_icon(icon_state)
        {
            let _ = self.tray.set_icon(Some(icon));
            self.last_icon_state = icon_state;
        }

        if state.tooltip != self.last_tooltip {
            let _ = self.tray.set_tooltip(Some(&state.tooltip));
            self.last_tooltip = state.tooltip.clone();
        }

        // Only replace the native menu when items or checked states actually change.
        // Unconditionally calling `set_menu` on a timer dismisses an open Windows context menu.
        let next_key = state.menu_key();
        if next_key != self.last_menu_key {
            let (menu, actions) = build_menu(state);
            self.tray.set_menu(Some(Box::new(menu)));
            self.actions = actions;
            self.last_menu_key = next_key;
        }
    }

    pub fn poll_actions(&self) -> Vec<TrayAction> {
        let mut out = Vec::new();
        while let Ok(ev) = TrayIconEvent::receiver().try_recv() {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = ev
            {
                out.push(TrayAction::OpenWindow);
            }
        }
        while let Ok(ev) = MenuEvent::receiver().try_recv() {
            if let Some(action) = self.actions.get(&ev.id) {
                out.push(action.clone());
            }
        }
        out
    }
}

fn compute_icon_state(state: &TrayRenderState) -> TrayIconState {
    if !state.core_running {
        TrayIconState::Stopped
    } else if state.tun_enabled || state.proxy_enabled {
        TrayIconState::Active
    } else {
        TrayIconState::Running
    }
}

fn build_menu(state: &TrayRenderState) -> (Menu, HashMap<MenuId, TrayAction>) {
    let loc = state.locale.code();
    let menu = Menu::new();
    let mut actions = HashMap::new();

    let open_item = MenuItem::new(rust_i18n::t!("tray.open_window", locale = loc), true, None);
    actions.insert(open_item.id().clone(), TrayAction::OpenWindow);
    let _ = menu.append(&open_item);
    let _ = menu.append(&PredefinedMenuItem::separator());

    if state.core_running {
        let restart_item =
            MenuItem::new(rust_i18n::t!("tray.restart_core", locale = loc), true, None);
        actions.insert(restart_item.id().clone(), TrayAction::RestartCore);
        let _ = menu.append(&restart_item);

        let stop_item = MenuItem::new(rust_i18n::t!("tray.stop_core", locale = loc), true, None);
        actions.insert(stop_item.id().clone(), TrayAction::StopCore);
        let _ = menu.append(&stop_item);
    } else {
        let start_item = MenuItem::new(rust_i18n::t!("tray.start_core", locale = loc), true, None);
        actions.insert(start_item.id().clone(), TrayAction::StartCore);
        let _ = menu.append(&start_item);
    }

    let _ = menu.append(&PredefinedMenuItem::separator());

    if state.supports_system_proxy {
        let proxy_item = CheckMenuItem::new(
            rust_i18n::t!("tray.system_proxy", locale = loc),
            true,
            state.proxy_enabled,
            None,
        );
        actions.insert(proxy_item.id().clone(), TrayAction::ToggleSystemProxy);
        let _ = menu.append(&proxy_item);
    }

    let tun_item = CheckMenuItem::new(
        rust_i18n::t!("tray.tun_mode", locale = loc),
        state.core_running,
        state.tun_enabled,
        None,
    );
    actions.insert(tun_item.id().clone(), TrayAction::ToggleTun);
    let _ = menu.append(&tun_item);

    if !state.profiles.is_empty() {
        let sub = Submenu::new(rust_i18n::t!("tray.profiles", locale = loc), true);
        for name in &state.profiles {
            let item = CheckMenuItem::new(name, true, name == &state.active_profile, None);
            actions.insert(item.id().clone(), TrayAction::SwitchProfile(name.clone()));
            let _ = sub.append(&item);
        }
        let _ = menu.append(&sub);
    }

    let _ = menu.append(&PredefinedMenuItem::separator());

    let env_sub = Submenu::new(rust_i18n::t!("tray.copy_env", locale = loc), true);
    let ps_item = MenuItem::new(
        rust_i18n::t!("core.copy_proxy_ps", locale = loc),
        true,
        None,
    );
    actions.insert(ps_item.id().clone(), TrayAction::CopyProxyEnv("powershell"));
    let _ = env_sub.append(&ps_item);
    let cmd_item = MenuItem::new(
        rust_i18n::t!("core.copy_proxy_cmd", locale = loc),
        true,
        None,
    );
    actions.insert(cmd_item.id().clone(), TrayAction::CopyProxyEnv("cmd"));
    let _ = env_sub.append(&cmd_item);
    let bash_item = MenuItem::new(
        rust_i18n::t!("core.copy_proxy_bash", locale = loc),
        true,
        None,
    );
    actions.insert(bash_item.id().clone(), TrayAction::CopyProxyEnv("bash"));
    let _ = env_sub.append(&bash_item);
    let _ = menu.append(&env_sub);

    let yaml_item = MenuItem::new(rust_i18n::t!("tray.open_yaml", locale = loc), true, None);
    actions.insert(yaml_item.id().clone(), TrayAction::OpenYaml);
    let _ = menu.append(&yaml_item);

    let webui_item = MenuItem::new(
        rust_i18n::t!("tray.open_webui", locale = loc),
        state.has_webui,
        None,
    );
    actions.insert(webui_item.id().clone(), TrayAction::OpenWebUi);
    let _ = menu.append(&webui_item);

    let _ = menu.append(&PredefinedMenuItem::separator());

    let quit_label = if state.core_running {
        rust_i18n::t!("tray.quit_stop_core", locale = loc)
    } else {
        rust_i18n::t!("tray.quit", locale = loc)
    };
    let quit_stop = MenuItem::new(quit_label, true, None);
    actions.insert(quit_stop.id().clone(), TrayAction::QuitStopCore);
    let _ = menu.append(&quit_stop);

    (menu, actions)
}
