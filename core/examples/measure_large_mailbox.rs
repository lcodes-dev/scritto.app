//! cargo run --release --example measure_large_mailbox [message count]
//!
//! Times the reads the app makes on a demo mailbox with many messages.

use std::time::{Duration, Instant};

use scritto_core::{InboxFilters, Scritto};

fn main() -> anyhow::Result<()> {
    let message_count: u32 = std::env::args()
        .nth(1)
        .map(|count| count.parse())
        .transpose()?
        .unwrap_or(50_000);
    let profile_folder = tempfile::tempdir()?;
    let scritto = std::sync::Arc::new(Scritto::open(profile_folder.path())?);

    let (_, took) = timed(|| scritto.add_demo_mailbox(message_count));
    println!("create {message_count} demo messages: {}", seconds(took));

    let everything = InboxFilters::default();
    let (first_window, took) = timed(|| scritto.read_inbox_screen(&everything, 0, 100));
    println!("inbox, first 100 rows: {}", milliseconds(took));
    let first_window = first_window?;

    let (_, took) = timed(|| scritto.read_inbox_screen(&everything, message_count - 100, 100));
    println!("inbox, last 100 rows: {}", milliseconds(took));

    let search = InboxFilters {
        search_text: "contract".to_owned(),
        ..InboxFilters::default()
    };
    let (results, took) = timed(|| scritto.read_inbox_screen(&search, 0, 100));
    println!(
        "search \"contract\" ({} found): {}",
        results?.conversation_count,
        milliseconds(took)
    );

    let (_, took) = timed(|| scritto.read_today_screen());
    println!("today: {}", milliseconds(took));

    let (_, took) = timed(|| scritto.read_conversation_screen(&first_window.rows[0].conversation_id, None));
    println!("open the newest message: {}", milliseconds(took));
    Ok(())
}

fn timed<T>(work: impl FnOnce() -> T) -> (T, Duration) {
    let started = Instant::now();
    let result = work();
    (result, started.elapsed())
}

fn seconds(duration: Duration) -> String {
    format!("{:.1} s", duration.as_secs_f64())
}

fn milliseconds(duration: Duration) -> String {
    format!("{:.1} ms", duration.as_secs_f64() * 1000.0)
}
