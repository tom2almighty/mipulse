use super::ranking::render_view_mode_tabs;
use crate::storage::FlowKind;
use crate::ui::charts::sankey::render_flow_sankey;
use crate::ui::charts::{categorical_palette, others_color};
use crate::ui::components::{UiMetrics, card_surface, filter_chip, segmented_tabs, text_tab};
use crate::ui::state::MiPulseApp;
use gpui_kit::assets::IconName;
use gpui_kit::component::Theme;
use gpui_kit::component::{h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder as _;
use gpui_kit::*;
use rust_i18n::t;

#[inline(never)]
pub(super) fn render_flow_view(
    app: &MiPulseApp,
    theme: &Theme,
    m: &UiMetrics,
    domain_grouping: bool,
    fit_viewport: bool,
    cx: &mut Context<MiPulseApp>,
) -> AnyElement {
    let sz = m.control_size;
    let palette = categorical_palette(theme);
    let others_col = others_color(theme);

    let flow_idx = match app.explorer_flow_kind {
        FlowKind::ProcessToOutbound => 0,
        FlowKind::RuleToOutbound => 1,
        FlowKind::ProcessToHost => 2,
        FlowKind::OutboundToHost => 3,
    };
    let view = cx.entity().clone();
    let flow_tabs = segmented_tabs(
        "exp-flow-kind-tabs",
        m,
        flow_idx,
        [
            text_tab(t!("flow.proc_outbound").to_string(), m),
            text_tab(t!("flow.rule_outbound").to_string(), m),
            text_tab(t!("flow.proc_host").to_string(), m),
            text_tab(t!("flow.outbound_host").to_string(), m),
        ],
        move |idx, _, cx| {
            let fk = match idx {
                0 => FlowKind::ProcessToOutbound,
                1 => FlowKind::RuleToOutbound,
                2 => FlowKind::ProcessToHost,
                _ => FlowKind::OutboundToHost,
            };
            view.update(cx, |this, cx| {
                this.explorer_flow_kind = fk;
                this.request_overview_refresh(true, this.last_is_compact, cx);
                cx.notify();
            });
        },
    );

    let targets_host = matches!(
        app.explorer_flow_kind,
        FlowKind::ProcessToHost | FlowKind::OutboundToHost
    );

    let domain_group_btn = filter_chip(
        "exp-flow-domain-group",
        theme,
        cx,
        t!("overview.toggle_domain_grouping_short").to_string(),
        domain_grouping,
        None,
        sz,
        Some(IconName::Combine),
    )
    .tooltip(t!("settings.domain_grouping").to_string())
    .on_click(cx.listener(|this, _, _, cx| {
        this.toggle_domain_grouping(this.last_is_compact, cx);
    }));

    let flow_canvas = card_surface(theme)
        .w_full()
        .p(m.card_pad)
        .when(fit_viewport, |el| el.flex_1().min_h_0())
        .when(!fit_viewport, |el| el.h(px(440.0)).flex_shrink_0())
        .overflow_hidden()
        .child(render_flow_sankey(
            theme,
            &app.overview_analytics_cache.flow_edges,
            &palette,
            others_col,
        ));

    let view_switch = render_view_mode_tabs(app, m, cx);

    v_flex()
        .w_full()
        .min_w_0()
        .when(fit_viewport, |el| el.flex_1().min_h_0())
        .gap(m.section_gap)
        .child(
            h_flex()
                .flex_shrink_0()
                .w_full()
                .min_w_0()
                .flex_wrap()
                .items_center()
                .justify_between()
                .gap_2()
                .child(flow_tabs)
                .child(
                    h_flex()
                        .flex_wrap()
                        .items_center()
                        .gap_1p5()
                        .when(targets_host, |el| el.child(domain_group_btn))
                        .child(view_switch),
                ),
        )
        .child(flow_canvas)
        .into_any_element()
}
