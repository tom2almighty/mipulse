fn main() {
    #[cfg(windows)]
    windows_build::embed_resources();
}

#[cfg(windows)]
mod windows_build {
    use std::path::PathBuf;

    pub fn embed_resources() {
        println!("cargo:rerun-if-changed=assets/logo.svg");

        // Windows defaults to a 1 MiB main-thread stack (vs 8 MiB on macOS/Linux),
        // which unoptimized GPUI debug frames with nested Switch/Input widgets can exceed.
        if std::env::var("CARGO_CFG_TARGET_ENV").as_deref() == Ok("msvc") {
            println!("cargo:rustc-link-arg=/STACK:8388608");
        }

        let out_dir = PathBuf::from(std::env::var("OUT_DIR").expect("OUT_DIR"));
        let ico_path = out_dir.join("mipulse.ico");

        if let Err(err) = generate_ico("assets/logo.svg", &ico_path) {
            println!("cargo:warning=failed to generate Windows ICO from assets/logo.svg: {err}");
            return;
        }

        // Note: GPUI embeds the Windows DPI/Common-Controls manifest itself, so we only
        // embed the executable icon resource here to avoid CVT1100 duplicate MANIFEST errors.
        let mut res = winresource::WindowsResource::new();
        res.set_icon(ico_path.to_str().expect("ico utf-8 path"));
        if let Err(err) = res.compile() {
            println!("cargo:warning=failed to compile Windows resources: {err}");
        }
    }

    fn generate_ico(
        svg_path: &str,
        out_path: &std::path::Path,
    ) -> Result<(), Box<dyn std::error::Error>> {
        let svg_bytes = std::fs::read(svg_path)?;
        let opt = resvg::usvg::Options::default();
        let tree = resvg::usvg::Tree::from_data(&svg_bytes, &opt)?;
        let tree_size = tree.size();

        let size: u32 = 256;
        let mut pixmap =
            resvg::tiny_skia::Pixmap::new(size, size).ok_or("failed to allocate pixmap")?;
        let sx = size as f32 / tree_size.width();
        let sy = size as f32 / tree_size.height();
        let transform = resvg::tiny_skia::Transform::from_scale(sx, sy);
        resvg::render(&tree, transform, &mut pixmap.as_mut());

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
        img.save_with_format(out_path, image::ImageFormat::Ico)?;
        Ok(())
    }
}
