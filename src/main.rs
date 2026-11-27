#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod app_state;
mod collector;
mod config;
mod core_manager;
mod format;
mod i18n;
mod icons;
mod mihomo;
mod platform;
mod storage;
mod theme;
mod tray;
mod ui;

use app_state::AppState;
use gpui_kit::component::TitleBar;
use gpui_kit::*;
use std::borrow::Cow;
use std::cell::{Cell, RefCell};
use std::rc::Rc;
use std::time::Duration;
use tray::{TrayAction, TrayController, TrayRenderState};
use ui::MiPulseApp;

fn main() {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .init();

    // Limit Tokio worker threads to 2 for lightweight background footprint
    let tokio_rt = tokio::runtime::Builder::new_multi_thread()
        .worker_threads(2)
        .enable_all()
        .build()
        .expect("Failed to initialize Tokio runtime");

    let app_state = match AppState::bootstrap(tokio_rt.handle().clone()) {
        Ok(st) => st,
        Err(err) => {
            tracing::error!("mipulse bootstrap failed: {err:#}");
            std::process::exit(1);
        }
    };

    // Boot managed Mihomo core asynchronously (if configured)
    {
        let core = app_state.core.clone();
        tokio_rt.spawn(async move {
            core.boot().await;
            let mut ticker = tokio::time::interval(Duration::from_secs(5));
            loop {
                ticker.tick().await;
                core.refresh_live_status().await;
            }
        });
    }

    let close_to_tray = app_state.config.read().ui.close_to_tray;
    let start_minimized = app_state.config.read().ui.start_minimized;

    let app = gpui_kit::application()
        .with_assets(gpui_kit::assets::AllAssets)
        .with_quit_mode(if close_to_tray {
            QuitMode::Explicit
        } else {
            QuitMode::LastWindowClosed
        });

    app.run(move |cx| {
        gpui_kit::init(cx);
        i18n::sync_gpui_locale(app_state.locale());

        let twemoji_loaded = Rc::new(Cell::new(false));
        let main_window: Rc<RefCell<Option<AnyWindowHandle>>> = Rc::new(RefCell::new(None));
        let main_win_close = main_window.clone();
        let state_on_close = app_state.clone();
        cx.on_window_closed(move |cx, closed_id| {
            let mut slot = main_win_close.borrow_mut();
            if let Some(handle) = *slot
                && handle.window_id() == closed_id
            {
                *slot = None;
                state_on_close.collector.set_ui_active(false);
                state_on_close.storage.shrink_memory();
                // Allow GPUI to finish tearing down window surfaces, then trim OS working set.
                cx.spawn(async move |cx| {
                    cx.background_executor()
                        .timer(Duration::from_millis(400))
                        .await;
                    platform::trim_working_set();
                })
                .detach();
            }
        })
        .detach();

        let state_on_quit = app_state.clone();
        cx.on_app_quit(move |_cx| {
            let st = state_on_quit.clone();
            async move {
                st.collector.shutdown_and_flush();
            }
        })
        .detach();

        if !start_minimized {
            open_or_focus_window(&app_state, &main_window, &twemoji_loaded, cx);
        }

        // Sync Windows Win32 tray menu theme (dark/light/system) before building the tray icon.
        platform::sync_native_menu_theme(app_state.config.read().ui.theme);

        // Initialize cross-platform system tray icon & event polling loop
        let initial_tray = build_tray_state(&app_state);
        match TrayController::new(&initial_tray) {
            Ok(mut tray_ctrl) => {
                let st_tray = app_state.clone();
                let win_tray = main_window.clone();
                let twemoji_tray = twemoji_loaded.clone();
                cx.spawn(async move |cx| {
                    let mut ticks: u64 = 0;
                    loop {
                        cx.background_executor()
                            .timer(Duration::from_millis(80))
                            .await;
                        ticks = ticks.wrapping_add(1);

                        let actions = tray_ctrl.poll_actions();
                        for action in actions {
                            match action {
                                TrayAction::OpenWindow => {
                                    cx.update(|cx| {
                                        open_or_focus_window(
                                            &st_tray,
                                            &win_tray,
                                            &twemoji_tray,
                                            cx,
                                        );
                                    });
                                }
                                TrayAction::StartCore => {
                                    let c = st_tray.core.clone();
                                    st_tray.runtime.spawn(async move {
                                        let _ = c.start_core().await;
                                    });
                                }
                                TrayAction::RestartCore => {
                                    let c = st_tray.core.clone();
                                    st_tray.runtime.spawn(async move {
                                        let _ = c.restart_core().await;
                                    });
                                }
                                TrayAction::StopCore => {
                                    let c = st_tray.core.clone();
                                    st_tray.runtime.spawn(async move {
                                        let _ = c.stop_core(true).await;
                                    });
                                }
                                TrayAction::ToggleSystemProxy => {
                                    let c = st_tray.core.clone();
                                    st_tray.runtime.spawn(async move {
                                        let _ = c.toggle_system_proxy().await;
                                    });
                                }
                                TrayAction::ToggleTun => {
                                    let c = st_tray.core.clone();
                                    st_tray.runtime.spawn(async move {
                                        let _ = c.toggle_tun().await;
                                    });
                                }
                                TrayAction::SwitchProfile(name) => {
                                    let c = st_tray.core.clone();
                                    st_tray.runtime.spawn(async move {
                                        let _ = c.switch_profile(&name).await;
                                    });
                                }
                                TrayAction::CopyProxyEnv(shell) => {
                                    let _ = st_tray.core.copy_proxy_env_to_clipboard(shell);
                                }
                                TrayAction::OpenYaml => {
                                    if let Some(p) = st_tray.core.active_yaml_path() {
                                        let _ = open::that(&p);
                                    }
                                }
                                TrayAction::OpenWebUi => {
                                    if let Some(u) = st_tray.core.snapshot().web_url {
                                        let _ = open::that(&u);
                                    }
                                }
                                TrayAction::QuitStopCore => {
                                    let c = st_tray.core.clone();
                                    let col = st_tray.collector.clone();
                                    let handle = st_tray.runtime.clone();
                                    handle.block_on(async move {
                                        let _ = c.stop_core(true).await;
                                    });
                                    col.shutdown_and_flush();
                                    cx.update(|cx| cx.quit());
                                    break;
                                }
                            }
                        }

                        // Refresh tray icon state & tooltip every ~2s (menu only rebuilds when state changes)
                        if ticks.is_multiple_of(25) {
                            let next_state = build_tray_state(&st_tray);
                            tray_ctrl.update(&next_state);
                        }
                    }
                })
                .detach();
            }
            Err(err) => {
                tracing::warn!("System tray unavailable: {err:#}");
            }
        }
    });

    drop(tokio_rt);
}

fn open_or_focus_window(
    state: &AppState,
    slot: &Rc<RefCell<Option<AnyWindowHandle>>>,
    twemoji_loaded: &Rc<Cell<bool>>,
    cx: &mut App,
) {
    if let Some(handle) = *slot.borrow() {
        let focused = cx
            .update_window(handle, |_, window, _| {
                window.activate_window();
            })
            .is_ok();
        if focused {
            cx.activate(true);
            return;
        }
    }

    // Lazily register bundled Twemoji COLR color font only when a window is actually opened.
    if !twemoji_loaded.get() {
        if let Err(err) = cx
            .text_system()
            .add_fonts(vec![Cow::Borrowed(icons::TWEMOJI_FONT_TTF)])
        {
            tracing::warn!("Failed to register bundled Twemoji font: {err:#}");
        }
        twemoji_loaded.set(true);
    }

    state.collector.set_ui_active(true);

    let mut titlebar = TitleBar::title_bar_options();
    titlebar.title = Some(config::APP_NAME.into());

    let options = WindowOptions {
        titlebar: Some(titlebar),
        window_bounds: Some(WindowBounds::centered(
            None,
            size(px(1180.0), px(760.0)),
            cx,
        )),
        window_min_size: Some(size(px(390.0), px(580.0))),
        ..TitleBar::window_options()
    };

    let st = state.clone();
    match gpui_kit::open_window(options, cx, |window, cx| {
        cx.new(|cx| MiPulseApp::new(st, window, cx))
    }) {
        Ok((handle, _)) => {
            *slot.borrow_mut() = Some(handle);
            cx.activate(true);
        }
        Err(err) => {
            state.collector.set_ui_active(false);
            tracing::error!("Failed to open main window: {err:#}");
        }
    }
}

fn build_tray_state(state: &AppState) -> TrayRenderState {
    let locale = state.locale();
    let s = i18n::strings(locale);
    let snap = state.core.snapshot();
    let cfg = state.core.config();
    let live = state.collector.aggregated_status(None);
    let tooltip = format!(
        "mipulse · {} · ↓ {} ↑ {}",
        if snap.running { s.running } else { s.stopped },
        format::format_speed(live.download_speed),
        format::format_speed(live.upload_speed),
    );
    TrayRenderState {
        locale,
        theme_setting: cfg.ui.theme,
        core_running: snap.running,
        proxy_enabled: snap.proxy_enabled,
        tun_enabled: snap.tun_enabled.unwrap_or(false),
        supports_system_proxy: snap.capabilities.supports_system_proxy,
        active_profile: cfg.core.active_profile.clone(),
        profiles: cfg.profile_names(),
        has_webui: snap.web_url.is_some(),
        tooltip,
    }
}
