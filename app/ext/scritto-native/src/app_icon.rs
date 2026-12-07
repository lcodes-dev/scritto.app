//! The icon in the Dock or the app list, as chosen in Settings. The app is
//! built with the first one; the others replace it on this computer.
use anyhow::{Result, bail};

const PAPER: &str = "paper";

#[cfg(target_os = "macos")]
const ICON_PICTURES: [(&str, &[u8]); 2] = [
    ("plum", include_bytes!("../../../../brand/icon-plum.png")),
    ("green", include_bytes!("../../../../brand/icon-green.png")),
];

#[cfg(target_os = "linux")]
const ICON_DRAWINGS: [(&str, &[u8]); 2] = [
    ("plum", include_bytes!("../../../../brand/icon-plum.svg")),
    ("green", include_bytes!("../../../../brand/icon-green.svg")),
];

/// The Dock shows the chosen icon while the app runs; Finder keeps the one it was built with.
#[cfg(target_os = "macos")]
pub async fn show(app_icon: &str) -> Result<()> {
    use nsh_core::prelude::run_on_main_thread;
    use objc2::{AllocAnyThread, MainThreadMarker};
    use objc2_app_kit::{NSApplication, NSImage};
    use objc2_foundation::NSData;

    let picture = match ICON_PICTURES.iter().find(|(name, _)| *name == app_icon) {
        Some((_, picture)) => Some(*picture),
        None if app_icon == PAPER => None,
        None => bail!("There is no app icon called {app_icon}."),
    };
    run_on_main_thread(move || {
        let main_thread = MainThreadMarker::new().expect("runs on the main thread");
        let image = picture.and_then(|bytes| NSImage::initWithData(NSImage::alloc(), &NSData::with_bytes(bytes)));
        unsafe { NSApplication::sharedApplication(main_thread).setApplicationIconImage(image.as_deref()) };
    })
    .await?;
    Ok(())
}

/// Desktops look in the person's own icon folder before the installed icons, so an
/// icon saved there under the app's id replaces it in docks and launchers.
#[cfg(target_os = "linux")]
pub async fn show(app_icon: &str) -> Result<()> {
    let Some(data_folder) = std::env::var_os("XDG_DATA_HOME")
        .map(std::path::PathBuf::from)
        .or_else(|| std::env::var_os("HOME").map(|home| std::path::PathBuf::from(home).join(".local/share")))
    else {
        return Ok(());
    };
    let icon_theme_folder = data_folder.join("icons/hicolor");
    let replacement = icon_theme_folder.join("scalable/apps/app.scritto.mail.svg");
    match ICON_DRAWINGS.iter().find(|(name, _)| *name == app_icon) {
        Some((_, drawing)) => {
            std::fs::create_dir_all(replacement.parent().expect("has a folder"))?;
            std::fs::write(&replacement, drawing)?;
        }
        None if app_icon == PAPER => {
            if replacement.exists() {
                std::fs::remove_file(&replacement)?;
            }
        }
        None => bail!("There is no app icon called {app_icon}."),
    }
    // Icon caches notice a change by the theme folder's modification time.
    if icon_theme_folder.exists() {
        std::fs::File::open(&icon_theme_folder)?.set_modified(std::time::SystemTime::now())?;
    }
    Ok(())
}

#[cfg(not(any(target_os = "macos", target_os = "linux")))]
pub async fn show(_app_icon: &str) -> Result<()> {
    Ok(())
}
