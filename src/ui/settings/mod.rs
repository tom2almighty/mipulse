mod about;
mod appearance;
mod general;
mod storage;

use crate::ui::components::{UiMetrics, icon_tab, page_title};
use crate::ui::state::{MiPulseApp, SettingsTab};
use gpui_kit::assets::IconName;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::{ActiveTheme, Sizable, v_flex};
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub fn render_settings(
    app: &mut MiPulseApp,
    is_compact: bool,
    window: &mut Window,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    if app.settings_tab == SettingsTab::Appearance && !app.fonts_loaded {
        app.ensure_fonts_loaded(window, cx);
    }
    if app.settings_tab == SettingsTab::Storage {
        if !app.storage_stats_loaded {
            app.request_storage_stats_refresh(cx);
        }
        if !app.backends_loaded {
            app.request_backends_refresh(cx);
        }
    }

    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let m = UiMetrics::from_density(cfg.ui.ui_density);
    let snap = app.state.core.snapshot();
    let db_stats = app.storage_stats_cache.clone();

    let tab_idx = match app.settings_tab {
        SettingsTab::General => 0,
        SettingsTab::Appearance => 1,
        SettingsTab::Storage => 2,
        SettingsTab::About => 3,
    };

    let sz = m.control_size;
    let tab_bar = TabBar::new("settings-inner-tabs")
        .underline()
        .with_size(sz)
        .max_w_full()
        .min_w_0()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(icon_tab(
            IconName::SlidersHorizontal,
            t!("settings.tab_general").to_string(),
            &m,
        ))
        .child(icon_tab(
            IconName::Palette,
            t!("settings.tab_appearance").to_string(),
            &m,
        ))
        .child(icon_tab(
            IconName::Database,
            t!("settings.tab_storage").to_string(),
            &m,
        ))
        .child(icon_tab(
            IconName::Info,
            t!("settings.tab_about").to_string(),
            &m,
        ))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.settings_tab = match *idx {
                0 => SettingsTab::General,
                1 => SettingsTab::Appearance,
                2 => SettingsTab::Storage,
                _ => SettingsTab::About,
            };
            if this.settings_tab == SettingsTab::Storage {
                this.request_storage_stats_refresh(cx);
                this.request_backends_refresh(cx);
            }
            cx.notify();
        }));

    let header = v_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .gap_2()
        .child(page_title(&theme, &m, t!("settings.title").to_string()))
        .child(div().w_full().min_w_0().child(tab_bar));

    let tab_body: AnyElement = match app.settings_tab {
        SettingsTab::General => general::render_general_tab(app, &theme, &m, &cfg, &snap, cx),
        SettingsTab::Appearance => appearance::render_appearance_tab(app, &theme, &m, &cfg, cx),
        SettingsTab::Storage => {
            storage::render_storage_tab(app, &theme, &m, db_stats, is_compact, cx)
        }
        SettingsTab::About => about::render_about_tab(app, &theme, &m, is_compact, cx),
    };

    let pad = if is_compact { px(12.0) } else { m.page_pad };

    v_flex().size_full().min_w_0().overflow_y_scrollbar().child(
        v_flex()
            .w_full()
            .max_w(px(840.0))
            .mx_auto()
            .p(pad)
            .gap(m.section_gap)
            .child(header)
            .child(tab_body),
    )
}
