use crate::format::format_bytes;
use crate::storage::FlowEdge;
use crate::ui::components::{emoji_text, empty_view};
use gpui_kit::assets::IconName;
use gpui_kit::component::plot::shape::{
    Sankey, SankeyGraph, SankeyLink, SankeyLinkLayout, SankeyValueScale, sankey_link_path,
};
use gpui_kit::component::plot::tooltip::Tooltip;
use gpui_kit::component::plot::{
    PathCaches, Plot, PlotElement, PlotHover, ShapeKey, TooltipState, origin_point,
};
use gpui_kit::component::{Theme, h_flex, v_flex};
use gpui_kit::*;
use rust_i18n::t;
use std::collections::{BTreeMap, HashMap};

const NODE_WIDTH: f32 = 12.0;
const NODE_PADDING: f32 = 12.0;
const LINK_OPACITY: f32 = 0.34;
const HOVER_DIM: f32 = 0.72;
const MIN_LINK_WIDTH: f32 = 1.5;
const LABEL_GAP: f32 = 8.0;

#[derive(Clone)]
struct FlowNode {
    label: SharedString,
    color: Hsla,
}

#[derive(Clone)]
struct PlacedLabel {
    node_idx: usize,
    x: f32,
    y: f32,
    w: f32,
    h: f32,
}

struct SankeyFrame {
    graph: SankeyGraph,
    raw_throughputs: Vec<f64>,
    placed_labels: Vec<PlacedLabel>,
}

struct FlowSankeyPlot {
    nodes: Vec<FlowNode>,
    links: Vec<SankeyLink>,
    fg: Hsla,
    muted: Hsla,
    frame: Option<SankeyFrame>,
    hover: Option<(usize, f32)>,
}

impl FlowSankeyPlot {
    fn new(nodes: Vec<FlowNode>, links: Vec<SankeyLink>, fg: Hsla, muted: Hsla) -> Self {
        Self {
            nodes,
            links,
            fg,
            muted,
            frame: None,
            hover: None,
        }
    }

    fn raw_throughputs(&self) -> Vec<f64> {
        let mut incoming = vec![0.0f64; self.nodes.len()];
        let mut outgoing = vec![0.0f64; self.nodes.len()];
        for link in &self.links {
            if let (Some(o), Some(i)) =
                (outgoing.get_mut(link.source), incoming.get_mut(link.target))
            {
                *o += link.value;
                *i += link.value;
            }
        }
        incoming
            .into_iter()
            .zip(outgoing)
            .map(|(i, o)| i.max(o))
            .collect()
    }

    fn is_attached(link: &SankeyLinkLayout, node: usize) -> bool {
        link.source == node || link.target == node
    }
}

impl IntoElement for FlowSankeyPlot {
    type Element = PlotElement<Self>;

    fn into_element(self) -> Self::Element {
        PlotElement::new(self)
    }
}

fn layout_column_labels(
    nodes: &[&gpui_kit::component::plot::shape::SankeyNodeLayout],
    x: f32,
    w: f32,
    height: f32,
    two_line: bool,
) -> Vec<PlacedLabel> {
    if nodes.is_empty() || w <= 0.0 {
        return Vec::new();
    }
    let mut sorted = nodes.to_vec();
    sorted.sort_by(|a, b| a.y0.total_cmp(&b.y0));

    let item_h = if two_line { 28.0 } else { 18.0 };
    let gap = 2.0f32;
    let step = item_h + gap;
    let max_y = (height - item_h).max(0.0);

    let mut ys: Vec<f32> = sorted
        .iter()
        .map(|n| (((n.y0 + n.y1) * 0.5) - item_h * 0.5).clamp(0.0, max_y))
        .collect();

    // Forward pass: push overlapping labels downward
    for i in 1..ys.len() {
        let min_y = ys[i - 1] + step;
        if ys[i] < min_y {
            ys[i] = min_y;
        }
    }
    // Clamp bottom and pull upward if pushed past canvas bottom
    if let Some(last) = ys.last_mut()
        && *last > max_y
    {
        *last = max_y;
    }
    for i in (0..ys.len().saturating_sub(1)).rev() {
        let max_allowed = (ys[i + 1] - step).max(0.0);
        if ys[i] > max_allowed {
            ys[i] = max_allowed;
        }
    }

    sorted
        .into_iter()
        .zip(ys)
        .map(|(n, y)| PlacedLabel {
            node_idx: n.index,
            x,
            y,
            w,
            h: item_h,
        })
        .collect()
}

impl Plot for FlowSankeyPlot {
    fn id(&self) -> Option<ElementId> {
        Some(ElementId::Name("explorer-flow-sankey".into()))
    }

    fn interactive(&self) -> bool {
        true
    }

    fn prepaint(
        &mut self,
        bounds: Bounds<Pixels>,
        window: &mut Window,
        cx: &mut App,
    ) -> Vec<AnyElement> {
        self.frame = None;
        let width = bounds.size.width.as_f32();
        let height = bounds.size.height.as_f32();
        if self.nodes.is_empty() || self.links.is_empty() || width <= 40.0 || height <= 20.0 {
            return Vec::new();
        }

        let sankey = Sankey::new()
            .node_width(NODE_WIDTH)
            .node_padding(NODE_PADDING)
            .value_scale(SankeyValueScale::Sqrt);
        let Ok(topology) = sankey.topology(self.nodes.len(), &self.links) else {
            return Vec::new();
        };

        let side_margin = (width * 0.24)
            .clamp(108.0, 210.0)
            .min((width - 80.0) * 0.36);
        let left_margin = side_margin.max(60.0);
        let right_margin = side_margin.max(60.0);
        let top_pad = 6.0f32;
        let bottom_pad = 6.0f32;

        let graph = sankey
            .extent(
                left_margin,
                top_pad,
                (width - right_margin).max(left_margin + NODE_WIDTH + 16.0),
                (height - bottom_pad).max(top_pad + 16.0),
            )
            .layout_from(topology);

        let raw_throughputs = self.raw_throughputs();
        let layer_count = graph.layer_count().max(1);
        let left_nodes: Vec<_> = graph.nodes.iter().filter(|n| n.layer == 0).collect();
        let right_nodes: Vec<_> = graph
            .nodes
            .iter()
            .filter(|n| n.layer + 1 == layer_count)
            .collect();

        let max_col_len = left_nodes.len().max(right_nodes.len()).max(1);
        let two_line = (max_col_len as f32) * 30.0 <= height;

        let left_w = (left_margin - LABEL_GAP).max(40.0);
        let right_x = width - right_margin + LABEL_GAP;
        let right_w = (right_margin - LABEL_GAP).max(40.0);

        let mut placed_labels = layout_column_labels(&left_nodes, 0.0, left_w, height, two_line);
        placed_labels.extend(layout_column_labels(
            &right_nodes,
            right_x,
            right_w,
            height,
            two_line,
        ));

        let mut label_elements = Vec::with_capacity(placed_labels.len());
        for pl in &placed_labels {
            let Some(node_data) = self.nodes.get(pl.node_idx) else {
                continue;
            };
            let is_left = pl.x < 1.0;
            let bytes_str = format_bytes(raw_throughputs[pl.node_idx].round() as i64);

            let mut el = if two_line {
                let mut col = v_flex()
                    .w_full()
                    .h_full()
                    .justify_center()
                    .overflow_hidden()
                    .gap(px(1.0));
                col = if is_left {
                    col.items_end()
                } else {
                    col.items_start()
                };
                col.child(
                    div()
                        .max_w_full()
                        .text_size(px(11.0))
                        .line_height(px(13.0))
                        .font_weight(FontWeight::MEDIUM)
                        .text_color(self.fg)
                        .child(emoji_text(node_data.label.as_ref())),
                )
                .child(
                    div()
                        .max_w_full()
                        .text_size(px(10.0))
                        .line_height(px(12.0))
                        .text_color(self.muted)
                        .truncate()
                        .child(bytes_str),
                )
                .into_any_element()
            } else {
                let mut row = h_flex()
                    .w_full()
                    .h_full()
                    .items_center()
                    .overflow_hidden()
                    .gap_1();
                row = if is_left {
                    row.justify_end()
                } else {
                    row.justify_start()
                };
                row.child(
                    div()
                        .min_w_0()
                        .text_size(px(11.0))
                        .font_weight(FontWeight::MEDIUM)
                        .text_color(self.fg)
                        .child(emoji_text(node_data.label.as_ref())),
                )
                .child(
                    div()
                        .flex_shrink_0()
                        .text_size(px(10.0))
                        .text_color(self.muted)
                        .child(bytes_str),
                )
                .into_any_element()
            };

            el.prepaint_as_root(
                origin_point(px(pl.x), px(pl.y), bounds.origin),
                size(
                    AvailableSpace::Definite(px(pl.w)),
                    AvailableSpace::Definite(px(pl.h)),
                ),
                window,
                cx,
            );
            label_elements.push(el);
        }

        self.frame = Some(SankeyFrame {
            graph,
            raw_throughputs,
            placed_labels,
        });

        label_elements
    }

    fn paint(&mut self, bounds: Bounds<Pixels>, window: &mut Window, cx: &mut App) {
        let Some(frame) = &self.frame else {
            return;
        };

        let caches = PathCaches::for_paint("flow-sankey-links", window, cx);
        for (ix, link) in frame.graph.links.iter().enumerate() {
            if link.value <= 0.0 {
                continue;
            }
            let source = &frame.graph.nodes[link.source];
            let target = &frame.graph.nodes[link.target];
            let path = caches.update(cx, |caches, _| {
                let key = ShapeKey::new(())
                    .f32(source.x1)
                    .f32(target.x0)
                    .f32(link.y0)
                    .f32(link.y1)
                    .f32(link.source_width.max(MIN_LINK_WIDTH))
                    .f32(link.target_width.max(MIN_LINK_WIDTH))
                    .finish();
                caches.slot(ix).get(key, bounds.origin, || {
                    sankey_link_path(source, target, link, MIN_LINK_WIDTH, bounds.origin)
                })
            });
            let Some(path) = path else {
                continue;
            };
            let opacity = match self.hover {
                Some((hovered_node, focus)) if !Self::is_attached(link, hovered_node) => {
                    LINK_OPACITY * (1.0 - HOVER_DIM * focus)
                }
                _ => LINK_OPACITY,
            };
            let c0 = self.nodes[link.source].color.opacity(opacity);
            let c1 = self.nodes[link.target].color.opacity(opacity);
            window.paint_path(
                path,
                linear_gradient(90.0, linear_color_stop(c0, 0.0), linear_color_stop(c1, 1.0)),
            );
        }

        let radii = Corners::all(px(3.0));
        for node in &frame.graph.nodes {
            let bar_bounds = Bounds::from_corners(
                origin_point(px(node.x0), px(node.y0), bounds.origin),
                origin_point(px(node.x1), px(node.y1.max(node.y0 + 2.0)), bounds.origin),
            );
            window.paint_quad(fill(bar_bounds, self.nodes[node.index].color).corner_radii(radii));
        }
    }

    fn tooltip_state(
        &self,
        position: Point<Pixels>,
        _bounds: Bounds<Pixels>,
        _cx: &App,
    ) -> Option<TooltipState> {
        let frame = self.frame.as_ref()?;
        let (x, y) = (position.x.as_f32(), position.y.as_f32());

        if let Some(node) = frame
            .graph
            .nodes
            .iter()
            .find(|n| (n.x0..=n.x1).contains(&x) && (n.y0..=n.y1.max(n.y0 + 4.0)).contains(&y))
        {
            return Some(TooltipState::new(node.index, position, vec![]));
        }

        if let Some(lbl) = frame
            .placed_labels
            .iter()
            .find(|l| (l.x..=(l.x + l.w)).contains(&x) && (l.y..=(l.y + l.h)).contains(&y))
        {
            return Some(TooltipState::new(lbl.node_idx, position, vec![]));
        }

        None
    }

    fn hover(&mut self, hover: Option<&PlotHover>, _window: &mut Window, _cx: &mut App) {
        self.hover = hover.map(|h| (h.state().index, h.progress()));
    }

    fn tooltip(
        &self,
        state: &TooltipState,
        cursor: Point<Pixels>,
        bounds: Bounds<Pixels>,
        _window: &mut Window,
        _cx: &mut App,
    ) -> Option<AnyElement> {
        let frame = self.frame.as_ref()?;
        let node = self.nodes.get(state.index)?;
        let value = frame.raw_throughputs.get(state.index).copied()?;
        Some(
            Tooltip::new(cursor, bounds.size)
                .row(
                    node.color,
                    node.label.clone(),
                    format_bytes(value.round() as i64),
                )
                .into_any_element(),
        )
    }
}

pub fn render_flow_sankey(
    theme: &Theme,
    edges: &[FlowEdge],
    palette: &[Hsla; 7],
    others_col: Hsla,
) -> AnyElement {
    let no_data = t!("common.no_data").into_owned();
    let empty_hint = t!("common.empty_hint").into_owned();
    let others_lbl: SharedString = t!("common.others").into_owned().into();
    if edges.is_empty() {
        return div()
            .size_full()
            .flex()
            .items_center()
            .justify_center()
            .child(empty_view(IconName::GitFork, no_data, Some(&empty_hint)))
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

    let mut agg_links: BTreeMap<(usize, usize), i64> = BTreeMap::new();
    for e in edges {
        if e.total <= 0 {
            continue;
        }
        let s_idx = match src_index.get(&e.source) {
            Some(&id) => id,
            None => *src_other_idx.get_or_insert_with(|| {
                let id = nodes.len();
                nodes.push(FlowNode {
                    label: others_lbl.clone(),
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
                    label: others_lbl.clone(),
                    color: others_col,
                });
                id
            }),
        };
        *agg_links.entry((s_idx, d_rel)).or_insert(0) += e.total;
    }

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
            .child(empty_view(IconName::GitFork, no_data, Some(&empty_hint)))
            .into_any_element();
    }

    FlowSankeyPlot::new(
        nodes,
        links,
        theme.colors.foreground,
        theme.colors.muted_foreground,
    )
    .into_any_element()
}
