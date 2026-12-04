mod backends;
mod binary;
mod profiles;
mod runtime;

use crate::ui::components::{UiMetrics, page_title, status_tag};
use crate::ui::state::MiPulseApp;
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::tag::TagVariant;
use gpui_kit::component::{ActiveTheme, h_flex, v_flex};
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub fn render_core(
    app: &mut MiPulseApp,
    is_compact: bool,
    cx: &mut Context<MiPulseApp>,
) -> impl IntoElement {
    if !app.backends_loaded {
        app.request_backends_refresh(cx);
    }

    let theme = cx.theme().clone();
    let cfg = app.state.core.config();
    let m = UiMetrics::from_density(cfg.ui.ui_density);
    let snap = app.state.core.snapshot();
    let backends = app.backends_cache.clone();
    let has_webui = app.preferred_webui_url().is_some();

    let header = h_flex()
        .flex_shrink_0()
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
        ));

    let pad = if is_compact { px(12.0) } else { m.page_pad };

    v_flex().size_full().min_w_0().overflow_y_scrollbar().child(
        v_flex()
            .w_full()
            .max_w(px(920.0))
            .mx_auto()
            .p(pad)
            .gap(m.section_gap)
            .child(header)
            .child(runtime::render_runtime_card(
                app, &theme, &m, &cfg, &snap, has_webui, is_compact, cx,
            ))
            .child(profiles::render_profiles_card(
                app, &theme, &m, &cfg, is_compact, cx,
            ))
            .child(backends::render_backends_card(
                app, &theme, &m, backends, is_compact, cx,
            ))
            .child(binary::render_binary_card(
                app, &theme, &m, &cfg, is_compact, cx,
            )),
    )
}
