//! Scritto GPUI sample: the agreed UX in miniature.
//!
//! - Today: one calm column. "Needs you" (reply, to-dos due, reminders, new to
//!   read, new senders), then "Coming up", then bundle cards.
//! - Inbox: a list only. Clicking an email opens it on top; Close (or Esc)
//!   returns to the list.
//! - ⌘K / Ctrl+K: command palette (go to a page, jump to an email).
//! - One HTML newsletter rendered with Blitz (feature `html`, on by default).

mod app;
#[cfg(feature = "html")]
mod html;
mod theme;

use gpui_kit::*;

actions!(scritto, [TogglePalette, Dismiss, GoToday, GoInbox, Quit]);

fn main() {
    gpui_kit::application().run(|cx: &mut App| {
        gpui_kit::init(cx);

        // Cmd on macOS, Ctrl on Linux.
        #[cfg(target_os = "macos")]
        let [k, one, two, q] = ["cmd-k", "cmd-1", "cmd-2", "cmd-q"];
        #[cfg(not(target_os = "macos"))]
        let [k, one, two, q] = ["ctrl-k", "ctrl-1", "ctrl-2", "ctrl-q"];
        cx.bind_keys([
            KeyBinding::new(k, TogglePalette, None),
            KeyBinding::new("escape", Dismiss, None),
            KeyBinding::new(one, GoToday, None),
            KeyBinding::new(two, GoInbox, None),
            KeyBinding::new(q, Quit, None),
        ]);
        cx.on_action(|_: &Quit, cx| cx.quit());

        let bounds = Bounds::centered(None, size(px(1180.), px(800.)), cx);
        gpui_kit::open_window(
            WindowOptions {
                window_bounds: Some(WindowBounds::Windowed(bounds)),
                titlebar: Some(TitlebarOptions {
                    title: Some("Scritto (GPUI sample)".into()),
                    ..Default::default()
                }),
                app_id: Some("app.scritto.gpui-sample".into()),
                window_min_size: Some(size(px(720.), px(520.))),
                ..Default::default()
            },
            cx,
            |window, cx| cx.new(|cx| app::ScrittoApp::new(window, cx)),
        )
        .expect("failed to open window");
        cx.activate(true);
    });
}
