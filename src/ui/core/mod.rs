mod backends;
mod profiles;
mod runtime;

use crate::ui::components::{UiMetrics, icon_tab, page_title, status_tag};
use crate::ui::state::{CoreTab, MiPulseApp};
use gpui_kit::assets::IconName;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::tab::TabBar;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{ActiveTheme, Sizable, h_flex, v_flex};
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub fn render_core(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    if app.core_tab == CoreTab::Backends && !app.backends_loaded {
        app.request_backends_refresh(cx);
    }

    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let m = UiMetrics::from_density(cfg.ui.ui_density);
    let snap = app.state.core.snapshot();
    let backends = app.backends_cache.clone();
    let has_webui = app.preferred_webui_url().is_some();

    let sz = m.control_size;
    let tab_idx = match app.core_tab {
        CoreTab::Local => 0,
        CoreTab::Backends => 1,
    };
    let tab_bar = TabBar::new("core-inner-tabs")
        .underline()
        .with_size(sz)
        .max_w_full()
        .min_w_0()
        .last_empty_space(div())
        .selected_index(tab_idx)
        .child(icon_tab(
            IconName::Cpu,
            t!("core.tab_local").to_string(),
            &m,
        ))
        .child(icon_tab(
            IconName::Server,
            t!("core.tab_backends").to_string(),
            &m,
        ))
        .on_click(cx.listener(|this, idx: &usize, _, cx| {
            this.core_tab = match *idx {
                0 => CoreTab::Local,
                _ => CoreTab::Backends,
            };
            if this.core_tab == CoreTab::Backends {
                this.request_backends_refresh(cx);
            }
            cx.notify();
        }));

    let header = v_flex()
        .flex_shrink_0()
        .w_full()
        .min_w_0()
        .gap_2()
        .child(
            h_flex()
                .w_full()
                .min_w_0()
                .items_center()
                .gap_2p5()
                .child(page_title(&theme, &m, t!("core.title").to_string()))
                .child(status_tag(
                    if snap.running {
                        t!("common.running")
                    } else {
                        t!("common.stopped")
                    }
                    .to_string(),
                    if snap.running {
                        TagVariant::Success
                    } else {
                        TagVariant::Secondary
                    },
                )),
        )
        .child(div().w_full().min_w_0().child(tab_bar));

    let tab_body: AnyElement = match app.core_tab {
        CoreTab::Local => v_flex()
            .w_full()
            .gap(m.section_gap)
            .child(runtime::render_runtime_card(
                app, &theme, &m, &cfg, &snap, has_webui, is_compact, cx,
            ))
            .child(profiles::render_profiles_card(
                app, &theme, &m, &cfg, is_compact, cx,
            ))
            .into_any_element(),
        CoreTab::Backends => {
            backends::render_backends_card(app, &theme, &m, backends, is_compact, cx)
        }
    };

    let pad = if is_compact { px(12.0) } else { m.page_pad };

    v_flex().size_full().min_w_0().overflow_y_scrollbar().child(
        v_flex()
            .w_full()
            .max_w(px(920.0))
            .mx_auto()
            .p(pad)
            .gap(m.section_gap)
            .child(header)
            .child(tab_body),
    )
}
