use std::path::PathBuf;
use std::sync::{Arc, OnceLock};

use anyhow::{Result, anyhow};
use nsh_core::JsonValue;
use nsh_core::prelude::*;
use scritto_core::Scritto;

#[native_module("scritto-native")]
fn native(registry: &mut Registry) {
    registry.module::<Core>();
}

const DEMO_MESSAGE_COUNT: u32 = 2_000;

static SCRITTO: OnceLock<Arc<Scritto>> = OnceLock::new();

fn scritto() -> Result<&'static Arc<Scritto>> {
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
    /// Opens the profile kept in `profile_folder` and starts syncing its accounts.
    /// Without a folder (headless tests) it opens a new throwaway profile.
    pub fn open_profile(profile_folder: Option<String>) -> Result<()> {
        if SCRITTO.get().is_some() {
            return Ok(());
        }
        let mut scritto = match profile_folder {
            Some(folder) => Scritto::open(&PathBuf::from(folder))?,
            None => {
                let throwaway_folder = std::env::temp_dir().join(format!("scritto-profile-{}", std::process::id()));
                let mut scritto = Scritto::open(&throwaway_folder)?;
                scritto.keep_passwords_in_memory();
                scritto
            }
        };
        if let Ok(time) = std::env::var("SCRITTO_PRETEND_THE_TIME_IS") {
            scritto.pretend_the_time_is(time.parse()?);
        }
        let scritto = SCRITTO.get_or_init(|| Arc::new(scritto));
        scritto.start_syncing()
    }

    /// Whether any account (or the demo mail) was added yet.
    pub fn has_accounts() -> Result<bool> {
        scritto()?.has_accounts()
    }

    /// Made-up mail, to try Scritto without an account.
    pub fn add_demo_mailbox() -> Result<()> {
        scritto()?.add_demo_mailbox(DEMO_MESSAGE_COUNT)
    }

    /// Checks the password with the server, then adds the account and starts syncing it.
    pub async fn add_password_account(new_account: JsonValue) -> Result<()> {
        let new_account = serde_json::from_value(new_account)?;
        scritto()?.add_password_account(new_account).await
    }

    /// Returns the address of the sign-in page of `provider` ("gmail" or "outlook"), to open in the browser.
    pub async fn start_browser_sign_in(provider: String) -> Result<String> {
        scritto()?.start_browser_sign_in(&provider).await
    }

    /// Resolves once the person signed in in the browser and the account is added.
    pub async fn finish_browser_sign_in() -> Result<()> {
        scritto()?.finish_browser_sign_in().await
    }

    /// The counts next to the pages, and the accounts with how their sync is going.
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

    /// The years, accounts and people the Inbox can be narrowed to; people match `typed_person`.
    pub fn read_filter_choices(typed_person: String) -> Result<JsonValue> {
        to_json(scritto()?.read_filter_choices(&typed_person)?)
    }

    /// The usual Later times, plus the time `typed` means ("fri 9am", "in 2 days") if any.
    pub fn read_later_choices(typed: String) -> Result<JsonValue> {
        to_json(scritto()?.read_later_choices(&typed))
    }

    /// One conversation showing `shown_message_id` (or its newest message), or null once it's gone.
    pub fn read_conversation_screen(conversation_id: String, shown_message_id: Option<String>) -> Result<JsonValue> {
        to_json(scritto()?.read_conversation_screen(&conversation_id, shown_message_id.as_deref())?)
    }

    /// The email's HTML with the images from other websites put in.
    pub async fn read_message_body_with_images(message_id: String) -> Result<String> {
        scritto()?.read_message_body_with_images(&message_id).await
    }

    /// Starts a new email, reply or forward and returns its draft's id.
    pub fn start_draft(new_draft: JsonValue) -> Result<String> {
        scritto()?.start_draft(&serde_json::from_value(new_draft)?)
    }

    /// The draft as the composer shows it, or null once it was sent or discarded.
    pub fn read_draft_screen(draft_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_draft_screen(&draft_id)?)
    }

    /// Saves what was typed in the composer.
    pub fn save_draft(draft_id: String, changes: JsonValue) -> Result<()> {
        scritto()?.save_draft(&draft_id, &serde_json::from_value(changes)?)
    }

    /// Adds a file the person picked to the draft.
    pub fn add_attachment_to_draft(
        draft_id: String,
        file_name: String,
        content_type: String,
        content: Vec<u8>,
    ) -> Result<()> {
        scritto()?.add_attachment_to_draft(&draft_id, &file_name, &content_type, &content)
    }

    /// Takes a file off the draft.
    pub fn remove_attachment_from_draft(attachment_id: String) -> Result<()> {
        scritto()?.remove_attachment_from_draft(&attachment_id)
    }

    /// Deletes the draft for good.
    pub fn discard_draft(draft_id: String) -> Result<()> {
        scritto()?.discard_draft(&draft_id)
    }

    /// Every account with the addresses it sends from and their signatures.
    pub fn read_sender_addresses_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_sender_addresses_screen()?)
    }

    /// Adds another address the account can send from.
    pub fn add_sender_address(account_id: String, email_address: String) -> Result<()> {
        scritto()?.add_sender_address(&account_id, &email_address)
    }

    /// Saves a sender address's name and signature.
    pub fn save_sender_address(sender_address: JsonValue) -> Result<()> {
        scritto()?.save_sender_address(&serde_json::from_value(sender_address)?)
    }

    /// Removes an added sender address (never the account's own).
    pub fn remove_sender_address(sender_address_id: String) -> Result<()> {
        scritto()?.remove_sender_address(&sender_address_id)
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
