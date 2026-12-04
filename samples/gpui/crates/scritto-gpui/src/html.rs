//! HTML email bodies via Blitz, the approach Aviary uses in a much fuller form.
//!
//! Blitz parses the HTML, styles it with Stylo (Firefox's CSS engine), lays it
//! out with Taffy + Parley, and `blitz-paint` draws it into an `anyrender`
//! scene that `vello_cpu` rasterises into RGBA pixels. GPUI then shows those
//! pixels as an ordinary image. No web view, no JavaScript, no network: remote
//! resources are never fetched (there is no net provider), which is also the
//! privacy default a mail client wants.
//!
//! Simplifications compared with a real client: one bitmap for the whole body
//! (Aviary tiles it and re-renders on resize), a fixed width, no link clicks,
//! no text selection, light theme only.

use std::sync::Arc;

use anyrender::render_to_buffer;
use anyrender_vello_cpu::VelloCpuImageRenderer;
use blitz_dom::DocumentConfig;
use blitz_html::HtmlDocument;
use blitz_paint::paint_scene;
use blitz_traits::shell::{ColorScheme, Viewport};
use gpui_kit::RenderImage;

/// Logical width the body is laid out at.
pub const BODY_WIDTH: f32 = 680.0;

/// Pixels produced on a background thread; turned into a GPUI image on the
/// main thread.
pub struct Rendered {
    pub bgra: Vec<u8>,
    pub width: u32,
    pub height: u32,
    pub scale: f32,
}

/// Lay out and rasterise `html` at `BODY_WIDTH` logical pixels and `scale`
/// device pixels per logical pixel. Blocking; call it off the UI thread.
/// `HtmlDocument` is not `Send`, so it is created and dropped here.
pub fn render(html: &str, scale: f32) -> Rendered {
    let width = (BODY_WIDTH * scale).round() as u32;
    let mut doc = HtmlDocument::from_html(
        html,
        DocumentConfig {
            viewport: Some(Viewport::new(width, 800, scale, ColorScheme::Light)),
            ..Default::default()
        },
    );
    doc.resolve(0.0);

    let content_h = doc.root_element().final_layout().size.height;
    let height = ((content_h * scale).ceil() as u32).clamp(1, 20_000);

    let mut buf = render_to_buffer::<VelloCpuImageRenderer, _>(
        |scene| paint_scene(scene, &mut doc, scale as f64, width, height, 0, 0),
        width,
        height,
    );
    // vello_cpu gives RGBA; GPUI's RenderImage expects BGRA.
    for px in buf.chunks_exact_mut(4) {
        px.swap(0, 2);
    }
    Rendered { bgra: buf, width, height, scale }
}

impl Rendered {
    pub fn into_image(self) -> Option<Arc<RenderImage>> {
        let frame = image::RgbaImage::from_raw(self.width, self.height, self.bgra)?;
        Some(Arc::new(RenderImage::new(smallvec::smallvec![image::Frame::new(frame)])))
    }
}
