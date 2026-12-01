use crate::format::format_bytes;
use crate::i18n;
use crate::storage::FlowEdge;
use crate::ui::components::empty_view;
use gpui_kit::assets::IconName;
use gpui_kit::component::Theme;
use gpui_kit::component::chart::{SankeyChart, SankeyLabel};
use gpui_kit::component::plot::shape::{SankeyLink, SankeyValueScale};
use gpui_kit::*;
use std::collections::HashMap;

#[derive(Clone)]
struct FlowNode {
    label: SharedString,
    color: Hsla,
}

pub fn render_flow_sankey(
    theme: &Theme,
    s: &'static i18n::Strings,
    edges: &[FlowEdge],
    palette: &[Hsla; 7],
    others_col: Hsla,
) -> AnyElement {
    if edges.is_empty() {
        return div()
            .size_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(IconName::GitFork, s.no_data, Some(s.empty_hint)))
            .into_any_element();
    }

    let mut src_totals: HashMap<&str, i64> = HashMap::new();
    let mut dst_totals: HashMap<&str, i64> = HashMap::new();
    for e in edges {
        if e.total <= 0 {
            continue;
        }
        *src_totals.entry(e.source.as_str()).or_insert(0) += e.total;
        *dst_totals.entry(e.target.as_str()).or_insert(0) += e.total;
    }

    let top_keys = |map: HashMap<&str, i64>| -> Vec<String> {
        let mut items: Vec<(&str, i64)> = map.into_iter().collect();
        items.sort_by(|a, b| b.1.cmp(&a.1).then_with(|| a.0.cmp(b.0)));
        items
            .into_iter()
            .take(7)
            .map(|(k, _)| k.to_string())
            .collect()
    };

    let top_src = top_keys(src_totals);
    let top_dst = top_keys(dst_totals);

    let mut nodes: Vec<FlowNode> = Vec::new();
    let mut src_index: HashMap<String, usize> = HashMap::new();
    for (i, name) in top_src.iter().enumerate() {
        let idx = nodes.len();
        src_index.insert(name.clone(), idx);
        nodes.push(FlowNode {
            label: name.clone().into(),
            color: palette[i % palette.len()],
        });
    }
    let mut src_other_idx: Option<usize> = None;

    let dst_offset = top_src.len() + 1;
    let mut dst_index: HashMap<String, usize> = HashMap::new();
    let mut dst_nodes: Vec<FlowNode> = Vec::new();
    for (i, name) in top_dst.iter().enumerate() {
        let idx = dst_nodes.len();
        dst_index.insert(name.clone(), idx);
        dst_nodes.push(FlowNode {
            label: name.clone().into(),
            color: palette[(i + 2) % palette.len()],
        });
    }
    let mut dst_other_rel: Option<usize> = None;

    let mut agg_links: HashMap<(usize, usize), i64> = HashMap::new();
    for e in edges {
        if e.total <= 0 {
            continue;
        }
        let s_idx = match src_index.get(&e.source) {
            Some(&id) => id,
            None => *src_other_idx.get_or_insert_with(|| {
                let id = nodes.len();
                nodes.push(FlowNode {
                    label: s.other_items.into(),
                    color: others_col,
                });
                id
            }),
        };
        let d_rel = match dst_index.get(&e.target) {
            Some(&id) => id,
            None => *dst_other_rel.get_or_insert_with(|| {
                let id = dst_nodes.len();
                dst_nodes.push(FlowNode {
                    label: s.other_items.into(),
                    color: others_col,
                });
                id
            }),
        };
        *agg_links.entry((s_idx, d_rel)).or_insert(0) += e.total;
    }

    let _ = dst_offset;
    let left_len = nodes.len();
    nodes.extend(dst_nodes);

    let links: Vec<SankeyLink> = agg_links
        .into_iter()
        .filter(|(_, val)| *val > 0)
        .map(|((s_idx, d_rel), val)| SankeyLink::new(s_idx, left_len + d_rel, val as f64))
        .collect();

    if links.is_empty() {
        return div()
            .size_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(IconName::GitFork, s.no_data, Some(s.empty_hint)))
            .into_any_element();
    }

    let fg = theme.colors.foreground;
    let muted = theme.colors.muted_foreground;

    SankeyChart::new(nodes, links)
        .id("explorer-flow-sankey")
        .value_scale(SankeyValueScale::Sqrt)
        .node_width(12.0)
        .node_padding(14.0)
        .node_corner_radius(px(3.0))
        .link_opacity(0.32)
        .min_link_width(1.5)
        .node_color(|n| n.color)
        .labels(move |n, val| {
            vec![
                SankeyLabel::new(n.label.clone()).color(fg).font_size(11.0),
                SankeyLabel::new(format_bytes(val.round() as i64))
                    .color(muted)
                    .font_size(10.0),
            ]
        })
        .tooltip_name(|n| n.label.clone())
        .tooltip_value(|_, v| format_bytes(v.round() as i64).into())
        .into_any_element()
}
