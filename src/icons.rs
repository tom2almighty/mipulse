use anyhow::{Context, Result, anyhow};
use gpui_kit::RenderImage;
use smallvec::smallvec;
use std::sync::{Arc, OnceLock};

pub const LOGO_SVG: &[u8] = include_bytes!("../assets/logo.svg");
pub const TRAY_STOPPED_SVG: &[u8] = include_bytes!("../assets/tray-stopped.svg");
pub const TRAY_RUNNING_SVG: &[u8] = include_bytes!("../assets/tray-running.svg");
pub const TRAY_ACTIVE_SVG: &[u8] = include_bytes!("../assets/tray-active.svg");

/// Embedded Mozilla Twemoji COLR v0 font so Regional Indicator country flag emojis
/// (e.g. 🇭🇰, 🇯🇵, 🇺🇸) and color emojis render natively on Windows, macOS, and Linux.
pub const TWEMOJI_FONT_TTF: &[u8] = include_bytes!("../assets/fonts/Twemoji.Mozilla.ttf");
pub const TWEMOJI_FONT_FAMILY: &str = "Twemoji Mozilla";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TrayIconState {
    Stopped,
    Running,
    Active,
}

/// Render an SVG into standard straight-alpha RGBA bytes at `width x height`.
pub fn rasterize_svg_rgba(svg_bytes: &[u8], width: u32, height: u32) -> Result<Vec<u8>> {
    let opt = resvg::usvg::Options::default();
    let tree = resvg::usvg::Tree::from_data(svg_bytes, &opt)
        .map_err(|e| anyhow!("Parse SVG failed: {e}"))?;
    let tree_size = tree.size();
    let mut pixmap = resvg::tiny_skia::Pixmap::new(width, height)
        .ok_or_else(|| anyhow!("Failed to allocate pixmap"))?;

    let scale_x = width as f32 / tree_size.width().max(1.0);
    let scale_y = height as f32 / tree_size.height().max(1.0);
    let scale = scale_x.min(scale_y);
    let dx = (width as f32 - tree_size.width() * scale) * 0.5;
    let dy = (height as f32 - tree_size.height() * scale) * 0.5;
    let transform = resvg::tiny_skia::Transform::from_scale(scale, scale).post_translate(dx, dy);
    resvg::render(&tree, transform, &mut pixmap.as_mut());

    let mut rgba = pixmap.take();
    for px in rgba.as_chunks_mut::<4>().0 {
        let a = px[3] as u16;
        if a > 0 && a < 255 {
            px[0] = ((px[0] as u16 * 255) / a).min(255) as u8;
            px[1] = ((px[1] as u16 * 255) / a).min(255) as u8;
            px[2] = ((px[2] as u16 * 255) / a).min(255) as u8;
        }
    }
    Ok(rgba)
}

/// Convert straight RGBA bytes into a GPUI `RenderImage` (BGRA byte order).
pub fn rgba_to_render_image(
    mut rgba: Vec<u8>,
    width: u32,
    height: u32,
) -> Result<Arc<RenderImage>> {
    for px in rgba.as_chunks_mut::<4>().0 {
        px.swap(0, 2); // RGBA -> BGRA
    }
    let img = image::RgbaImage::from_raw(width, height, rgba)
        .ok_or_else(|| anyhow!("Invalid RGBA buffer dimensions"))?;
    let frame = image::Frame::new(img);
    Ok(Arc::new(RenderImage::new(smallvec![frame])))
}

pub fn svg_to_render_image(svg_bytes: &[u8], width: u32, height: u32) -> Result<Arc<RenderImage>> {
    let rgba = rasterize_svg_rgba(svg_bytes, width, height)?;
    rgba_to_render_image(rgba, width, height)
}

pub fn build_tray_icon(state: TrayIconState) -> Result<tray_icon::Icon> {
    let svg = match state {
        TrayIconState::Stopped => TRAY_STOPPED_SVG,
        TrayIconState::Running => TRAY_RUNNING_SVG,
        TrayIconState::Active => TRAY_ACTIVE_SVG,
    };
    let size = crate::platform::tray_icon_size();
    let rgba = rasterize_svg_rgba(svg, size, size)?;
    tray_icon::Icon::from_rgba(rgba, size, size).context("Create tray_icon::Icon")
}

/// Holds the lazily rasterized brand logo for GPUI rendering (avoids allocating bitmap
/// memory when starting minimized to tray).
#[derive(Clone)]
pub struct IconCache {
    logo: Arc<OnceLock<Arc<RenderImage>>>,
}

impl IconCache {
    pub fn new() -> Self {
        Self {
            logo: Arc::new(OnceLock::new()),
        }
    }

    pub fn logo(&self) -> Arc<RenderImage> {
        self.logo
            .get_or_init(|| {
                svg_to_render_image(LOGO_SVG, 128, 128)
                    .unwrap_or_else(|_| rgba_to_render_image(vec![0; 4], 1, 1).unwrap())
            })
            .clone()
    }
}

impl Default for IconCache {
    fn default() -> Self {
        Self::new()
    }
}

/// Check whether a character belongs to Regional Indicator Symbols (flag emojis) or color emoji blocks
/// that should be shaped with the embedded Twemoji COLR font on Windows.
fn is_emoji_codepoint(c: char) -> bool {
    let cp = c as u32;
    matches!(
        cp,
        0x1F1E6..=0x1F1FF // Regional Indicator Symbols (country flags)
        | 0x1F300..=0x1F5FF // Misc Symbols & Pictographs
        | 0x1F600..=0x1F64F // Emoticons
        | 0x1F680..=0x1F6FF // Transport & Map Symbols
        | 0x1F700..=0x1F77F // Alchemical
        | 0x1F900..=0x1F9FF // Supplemental Symbols & Pictographs
        | 0x1FA70..=0x1FAFF // Symbols & Pictographs Extended-A
        | 0x2600..=0x26FF   // Misc Symbols
        | 0x2700..=0x27BF   // Dingbats
        | 0xFE0F            // Variation Selector-16 (emoji presentation)
        | 0x200D            // Zero Width Joiner
        | 0xE0020..=0xE007F // Tag characters (subdivision flags like England/Scotland)
    )
}

pub fn has_emoji(text: &str) -> bool {
    text.chars().any(is_emoji_codepoint)
}

/// Split `text` into contiguous `(slice, is_emoji)` runs without ever injecting or removing characters.
/// This allows GPUI DirectWrite to render flag/emoji runs directly via `"Twemoji Mozilla"` while
/// keeping ASCII/CJK/digits on the crisp native UI font.
pub fn split_emoji_runs(text: &str) -> Vec<(&str, bool)> {
    let mut runs = Vec::new();
    let mut chars = text.char_indices().peekable();
    while let Some(&(start, first_ch)) = chars.peek() {
        let emoji = is_emoji_codepoint(first_ch);
        let mut end = start + first_ch.len_utf8();
        chars.next();
        while let Some(&(idx, ch)) = chars.peek() {
            if is_emoji_codepoint(ch) == emoji {
                end = idx + ch.len_utf8();
                chars.next();
            } else {
                break;
            }
        }
        runs.push((&text[start..end], emoji));
    }
    runs
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rasterize_brand_logo_and_tray_states() {
        let logo = rasterize_svg_rgba(LOGO_SVG, 32, 32).expect("rasterize logo");
        assert_eq!(logo.len(), 32 * 32 * 4);
        for svg in [TRAY_STOPPED_SVG, TRAY_RUNNING_SVG, TRAY_ACTIVE_SVG] {
            let icon = rasterize_svg_rgba(svg, 32, 32).expect("rasterize tray");
            assert_eq!(icon.len(), 32 * 32 * 4);
        }
    }

    #[test]
    fn split_emoji_runs_preserves_exact_text() {
        let input = "🇭🇰 香港节点 01";
        let runs = split_emoji_runs(input);
        assert_eq!(runs, vec![("🇭🇰", true), (" 香港节点 01", false)]);
        assert!(!has_emoji("香港节点 01"));
        assert!(!has_emoji("DIRECT"));
    }
}
