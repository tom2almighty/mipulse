fn main() {
    println!("cargo:rerun-if-env-changed=MIPULSE_VERSION");
    let version = resolve_version();
    println!("cargo:rustc-env=MIPULSE_VERSION={version}");

    #[cfg(windows)]
    windows_build::embed_resources(&version);
}

fn resolve_version() -> String {
    if let Ok(raw) = std::env::var("MIPULSE_VERSION") {
        let trimmed = raw.trim().trim_start_matches('v').trim();
        if !trimmed.is_empty() {
            return trimmed.to_string();
        }
    }
    std::env::var("CARGO_PKG_VERSION").unwrap_or_else(|_| "0.0.0".to_string())
}

#[cfg(windows)]
mod windows_build {
    use std::io::Cursor;
    use std::path::PathBuf;

    fn pack_win_version(version: &str) -> u64 {
        let core = version.split('-').next().unwrap_or("");
        let mut parts = core.split('.');
        let major = parts
            .next()
            .and_then(|s| s.parse::<u16>().ok())
            .unwrap_or(0);
        let minor = parts
            .next()
            .and_then(|s| s.parse::<u16>().ok())
            .unwrap_or(0);
        let patch = parts
            .next()
            .and_then(|s| s.parse::<u16>().ok())
            .unwrap_or(0);
        ((major as u64) << 48) | ((minor as u64) << 32) | ((patch as u64) << 16)
    }

    pub fn embed_resources(version: &str) {
        println!("cargo:rerun-if-changed=assets/logo.svg");
        println!("cargo:rerun-if-changed=assets/tray-running.svg");

        // Windows defaults to a 1 MiB main-thread stack (vs 8 MiB on macOS/Linux),
        // which unoptimized GPUI debug frames with nested Switch/Input widgets can exceed.
        if std::env::var("CARGO_CFG_TARGET_ENV").as_deref() == Ok("msvc") {
            println!("cargo:rustc-link-arg=/STACK:8388608");
        }

        let out_dir = PathBuf::from(std::env::var("OUT_DIR").expect("OUT_DIR"));
        let ico_path = out_dir.join("mipulse.ico");

        if let Err(err) =
            generate_multi_res_ico("assets/logo.svg", "assets/tray-running.svg", &ico_path)
        {
            println!("cargo:warning=failed to generate Windows ICO: {err}");
            return;
        }

        // Note: GPUI embeds the Windows DPI/Common-Controls manifest itself, so we only
        // embed the executable icon resource here to avoid CVT1100 duplicate MANIFEST errors.
        let packed = pack_win_version(version);
        let mut res = winresource::WindowsResource::new();
        res.set_icon(ico_path.to_str().expect("ico utf-8 path"));
        res.set("FileVersion", version);
        res.set("ProductVersion", version);
        res.set_version_info(winresource::VersionInfo::FILEVERSION, packed);
        res.set_version_info(winresource::VersionInfo::PRODUCTVERSION, packed);
        if let Err(err) = res.compile() {
            println!("cargo:warning=failed to compile Windows resources: {err}");
        }
    }

    /// Generates a crisp multi-resolution Windows ICO containing PNG-encoded frames at every
    /// standard Explorer/Taskbar/DPI size so Windows never downscales a single 256px bitmap.
    /// Small sizes (<= 24px) use the simplified high-legibility tray silhouette.
    fn generate_multi_res_ico(
        large_svg_path: &str,
        small_svg_path: &str,
        out_path: &std::path::Path,
    ) -> Result<(), Box<dyn std::error::Error>> {
        let large_bytes = std::fs::read(large_svg_path)?;
        let small_bytes = std::fs::read(small_svg_path).unwrap_or_else(|_| large_bytes.clone());

        let opt = resvg::usvg::Options::default();
        let large_tree = resvg::usvg::Tree::from_data(&large_bytes, &opt)?;
        let small_tree = resvg::usvg::Tree::from_data(&small_bytes, &opt)?;

        const SIZES: [u32; 8] = [16, 20, 24, 32, 48, 64, 128, 256];
        let mut frames: Vec<(u32, Vec<u8>)> = Vec::with_capacity(SIZES.len());

        for size in SIZES {
            let tree = if size <= 24 { &small_tree } else { &large_tree };
            let png = render_svg_png(tree, size)?;
            frames.push((size, png));
        }

        let ico_bytes = encode_png_ico(&frames);
        std::fs::write(out_path, ico_bytes)?;
        Ok(())
    }

    fn render_svg_png(
        tree: &resvg::usvg::Tree,
        size: u32,
    ) -> Result<Vec<u8>, Box<dyn std::error::Error>> {
        let tree_size = tree.size();
        let mut pixmap =
            resvg::tiny_skia::Pixmap::new(size, size).ok_or("failed to allocate pixmap")?;
        let sx = size as f32 / tree_size.width();
        let sy = size as f32 / tree_size.height();
        let transform = resvg::tiny_skia::Transform::from_scale(sx, sy);
        resvg::render(tree, transform, &mut pixmap.as_mut());

        // tiny-skia outputs premultiplied RGBA; un-premultiply for standard RGBA.
        let mut rgba = pixmap.take();
        for px in rgba.as_chunks_mut::<4>().0 {
            let a = px[3] as u16;
            if a > 0 && a < 255 {
                px[0] = ((px[0] as u16 * 255) / a).min(255) as u8;
                px[1] = ((px[1] as u16 * 255) / a).min(255) as u8;
                px[2] = ((px[2] as u16 * 255) / a).min(255) as u8;
            }
        }

        let img = image::RgbaImage::from_raw(size, size, rgba).ok_or("invalid rgba buffer")?;
        let mut buf = Cursor::new(Vec::new());
        img.write_to(&mut buf, image::ImageFormat::Png)?;
        Ok(buf.into_inner())
    }

    fn encode_png_ico(frames: &[(u32, Vec<u8>)]) -> Vec<u8> {
        let count = frames.len() as u16;
        let header_size = 6 + 16 * frames.len();
        let total_size = header_size + frames.iter().map(|(_, p)| p.len()).sum::<usize>();
        let mut out = Vec::with_capacity(total_size);

        // ICONDIR header: reserved=0, type=1 (ICO), count
        out.extend_from_slice(&0u16.to_le_bytes());
        out.extend_from_slice(&1u16.to_le_bytes());
        out.extend_from_slice(&count.to_le_bytes());

        // ICONDIRENTRY table
        let mut offset = header_size as u32;
        for (size, png) in frames {
            let dim: u8 = if *size >= 256 { 0 } else { *size as u8 };
            out.push(dim); // bWidth
            out.push(dim); // bHeight
            out.push(0); // bColorCount
            out.push(0); // bReserved
            out.extend_from_slice(&1u16.to_le_bytes()); // wPlanes
            out.extend_from_slice(&32u16.to_le_bytes()); // wBitCount
            out.extend_from_slice(&(png.len() as u32).to_le_bytes()); // dwBytesInRes
            out.extend_from_slice(&offset.to_le_bytes()); // dwImageOffset
            offset += png.len() as u32;
        }

        // PNG image payloads
        for (_, png) in frames {
            out.extend_from_slice(png);
        }
        out
    }
}
