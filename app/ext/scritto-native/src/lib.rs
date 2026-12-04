use std::path::PathBuf;
use std::sync::OnceLock;

use anyhow::{Result, anyhow};
use nsh_core::JsonValue;
use nsh_core::prelude::*;
use scritto_core::Scritto;

#[native_module("scritto-native")]
fn native(registry: &mut Registry) {
    registry.module::<Core>();
}

const DEMO_MESSAGE_COUNT: u32 = 2_000;

static SCRITTO: OnceLock<Scritto> = OnceLock::new();

fn scritto() -> Result<&'static Scritto> {
    SCRITTO.get().ok_or_else(|| anyhow!("the profile is not open yet"))
}

fn to_json(value: impl serde::Serialize) -> Result<JsonValue> {
    Ok(serde_json::to_value(value)?)
}

/// The mail core: whole screens ready to draw, and one call for every change.
#[module]
pub struct Core;

#[module]
impl Core {
    /// Opens the profile kept in `profile_folder`, with a demo mailbox when it has no accounts yet.
    /// Without a folder (headless tests) it opens a new throwaway profile.
    pub fn open_profile(profile_folder: Option<String>) -> Result<()> {
        if SCRITTO.get().is_some() {
            return Ok(());
        }
        let profile_folder = match profile_folder {
            Some(folder) => PathBuf::from(folder),
            None => std::env::temp_dir().join(format!("scritto-profile-{}", std::process::id())),
        };
        let scritto = Scritto::open(&profile_folder)?;
        if !scritto.has_accounts()? {
            scritto.add_demo_mailbox(DEMO_MESSAGE_COUNT)?;
        }
        let _ = SCRITTO.set(scritto);
        Ok(())
    }

    /// The counts next to the pages in the sidebar.
    pub fn read_sidebar_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_sidebar_screen()?)
    }

    /// The Today page.
    pub fn read_today_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_today_screen()?)
    }

    /// `row_count` Inbox rows from `first_row_number` on, plus the totals.
    pub fn read_inbox_screen(filters: JsonValue, first_row_number: u32, row_count: u32) -> Result<JsonValue> {
        let filters = serde_json::from_value(filters)?;
        to_json(scritto()?.read_inbox_screen(&filters, first_row_number, row_count)?)
    }

    /// One email, or null once it no longer exists.
    pub fn read_message_screen(message_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_message_screen(&message_id)?)
    }

    /// Applies a change at once (it reaches the provider later) and says what to confirm.
    pub fn perform_user_action(action: JsonValue) -> Result<JsonValue> {
        let action = serde_json::from_value(action)?;
        to_json(scritto()?.perform_user_action(action)?)
    }

    /// The number of the latest change, to pass to `waitUntilSomethingChanges`.
    pub fn latest_change_number() -> Result<u32> {
        Ok(scritto()?.latest_change_number())
    }

    /// Resolves once anything changed after `seen_change_number`, with the new number.
    pub async fn wait_until_something_changes(seen_change_number: u32) -> Result<u32> {
        Ok(scritto()?.wait_until_something_changes(seen_change_number).await)
    }
}
