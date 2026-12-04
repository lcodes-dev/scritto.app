//! Colours and sizes taken from the agreed prototype (v3), light theme only.

use gpui_kit::{Hsla, Rgba, rgb, rgba};

pub fn panel() -> Rgba { rgb(0xf6f7f9) }
pub fn card() -> Rgba { rgb(0xffffff) }
pub fn sidebar() -> Rgba { rgb(0xeef0f4) }
pub fn ink() -> Rgba { rgb(0x111318) }
pub fn mute() -> Rgba { rgb(0x6b717c) }
pub fn faint() -> Rgba { rgb(0x9aa0aa) }
pub fn line() -> Rgba { rgba(0x11131814) }
pub fn hover() -> Rgba { rgba(0x1113180b) }
pub fn active() -> Rgba { rgba(0x11131813) }
pub fn accent() -> Rgba { rgb(0x2f6bff) }
pub fn accent_soft() -> Rgba { rgb(0xebf1ff) }
pub fn accent_text() -> Rgba { rgb(0x1f56e0) }
pub fn ok() -> Rgba { rgb(0x16a34a) }
pub fn warn() -> Rgba { rgb(0xe08a00) }
pub fn warn_soft() -> Rgba { rgb(0xfff4e0) }
pub fn scrim() -> Rgba { rgba(0x0a0c1047) }

/// A stable avatar colour per sender name.
pub fn avatar(name: &str) -> Hsla {
    let h = name.bytes().fold(7u32, |a, b| a.wrapping_mul(31).wrapping_add(b as u32));
    gpui_kit::hsla((h % 360) as f32 / 360.0, 0.55, 0.52, 1.0)
}

pub fn initials(name: &str) -> String {
    name.split_whitespace()
        .filter_map(|w| w.chars().next())
        .take(2)
        .collect::<String>()
        .to_uppercase()
}
