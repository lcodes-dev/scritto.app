use std::path::PathBuf;
use std::sync::{Arc, OnceLock};

use anyhow::{Result, anyhow};
use nsh_core::JsonValue;
use nsh_core::prelude::*;
use scritto_core::Scritto;

mod app_icon;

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
            Some(folder) => {
                let mut scritto = Scritto::open(&PathBuf::from(folder))?;
                if let Some(key_file) = scritto_core::mcp_key_file_location() {
                    scritto.keep_mcp_key_file_at(key_file);
                }
                scritto.connect_installed_claude_code_and_codex();
                scritto.use_the_bundle_model_from(scritto_core::BUNDLE_MODEL_ADDRESS);
                scritto
            }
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

    /// The command line's arguments, such as the mailto: link Linux starts the mail app with.
    pub fn launch_arguments() -> Vec<String> {
        std::env::args().skip(1).collect()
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

    /// Returns the address of the sign-in page of `provider` ("gmail", "outlook" or
    /// "google-calendar"), to open in the browser.
    pub async fn start_browser_sign_in(provider: String) -> Result<String> {
        scritto()?.start_browser_sign_in(&provider).await
    }

    /// The sign-in page for an account already in Scritto (Gmail, Outlook), to open in the browser.
    /// finish_browser_sign_in then gives the account the new sign-in.
    pub async fn start_signing_in_again(account_id: String) -> Result<String> {
        scritto()?.start_signing_in_again(&account_id).await
    }

    /// Checks the new password with the server, then syncs the account again, also once archived.
    pub async fn sign_in_again_with_password(account_id: String, password: String) -> Result<()> {
        scritto()?.sign_in_again_with_password(&account_id, &password).await
    }

    /// Pauses syncing the account, or resumes it.
    /// Asks every account's server for new mail now.
    pub fn check_for_new_mail() -> Result<()> {
        scritto()?.check_for_new_mail()
    }

    pub fn pause_syncing(account_id: String, paused: bool) -> Result<()> {
        scritto()?.pause_syncing(&account_id, paused)
    }

    /// Deletes the account and its mail from this computer.
    pub fn remove_account(account_id: String) -> Result<()> {
        scritto()?.remove_account(&account_id)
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

    /// One message of a conversation as it shows open, or null once it is gone.
    pub fn read_message(message_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_message(&message_id)?)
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

    /// Who a quick reply to the message would go out from, and the other choices.
    pub fn read_reply_senders(message_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_reply_senders(&message_id)?)
    }

    /// The styled version of the draft, sent along with its plain text.
    pub fn save_draft_html(draft_id: String, html: String) -> Result<()> {
        scritto()?.save_draft_html(&draft_id, &html)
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

    /// The bytes of a file dropped from the file manager, by its `file:` URL.
    pub fn read_dropped_file(uri: String) -> Result<Vec<u8>> {
        scritto()?.read_dropped_file(&uri)
    }

    /// Takes a file off the draft.
    pub fn remove_attachment_from_draft(attachment_id: String) -> Result<()> {
        scritto()?.remove_attachment_from_draft(&attachment_id)
    }

    /// Deletes the draft for good.
    pub fn discard_draft(draft_id: String) -> Result<()> {
        scritto()?.discard_draft(&draft_id)
    }

    /// Stops syncing the account and forgets its password; its mail stays, read-only.
    pub fn archive_account(account_id: String) -> Result<()> {
        scritto()?.archive_account(&account_id)
    }

    /// Writes the account's mail to an mbox file in Downloads and returns its path.
    /// Saves the email's attachment in Downloads and opens it; returns where it went.
    pub fn open_attachment(message_id: String, index: u32) -> Result<String> {
        scritto()?.open_attachment(&message_id, index as usize, &downloads_folder()?)
    }

    /// Saves all the email's attachments in one zip file in Downloads; returns where it went.
    pub fn save_attachments_as_zip(message_id: String) -> Result<String> {
        scritto()?.save_attachments_as_zip(&message_id, &downloads_folder()?)
    }

    pub fn export_account_as_mbox(account_id: String) -> Result<String> {
        let home_folder = std::path::PathBuf::from(std::env::var("HOME")?);
        let downloads_folder = home_folder.join("Downloads");
        let folder = if downloads_folder.is_dir() {
            downloads_folder
        } else {
            home_folder
        };
        scritto()?.export_account_as_mbox(&account_id, &folder)
    }

    /// Brings in the mail of Thunderbird's Local Folders as an archived account; returns how many emails came in.
    pub async fn import_from_thunderbird() -> Result<usize> {
        let home_folder = PathBuf::from(std::env::var("HOME")?);
        scritto()?.import_from_thunderbird(home_folder).await
    }

    /// Whether a right licence code was typed in, and where to buy one.
    pub fn read_licence_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_licence_screen()?)
    }

    /// Takes a licence code, or a Creem licence key activated for this computer first;
    /// otherwise says what is wrong.
    pub async fn enter_licence(typed: String) -> Result<()> {
        scritto()?.enter_licence(&typed).await
    }

    /// Starts the 7-day trial with Scritto's licence server; otherwise says what is wrong.
    pub async fn start_trial() -> Result<()> {
        scritto()?.start_trial().await
    }

    /// The Settings page: its switches, and where AI apps reach the MCP server.
    pub fn read_settings_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_settings_screen()?)
    }

    /// Turns a setting on or off.
    pub fn switch_setting(setting: String, is_on: bool) -> Result<()> {
        scritto()?.switch_setting(&setting, is_on)
    }

    /// Saves the theme and whether it shows light, dark or "auto".
    pub fn choose_look(theme: String, appearance: String) -> Result<()> {
        scritto()?.choose_look(&theme, &appearance)
    }

    /// Saves the icon for the Dock or the app list.
    pub fn choose_app_icon(app_icon: String) -> Result<()> {
        scritto()?.choose_app_icon(&app_icon)
    }

    /// Shows the chosen icon in the Dock or the app list.
    pub async fn show_app_icon(app_icon: String) -> Result<()> {
        app_icon::show(&app_icon).await
    }

    /// The emails AI apps wrote since the last call, to open for the person to check.
    pub fn take_drafts_to_show() -> Result<Vec<String>> {
        Ok(scritto()?.take_drafts_to_show())
    }

    /// The person's rules, and the choices for a new one.
    pub fn read_rules_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_rules_screen()?)
    }

    /// Adds a rule, runs it on the inbox and returns how many emails it changed.
    pub fn add_rule(new_rule: JsonValue) -> Result<u32> {
        Ok(scritto()?.add_rule(&serde_json::from_value(new_rule)?)? as u32)
    }

    /// Removes a rule; what it already changed stays.
    pub fn remove_rule(rule_id: String) -> Result<()> {
        scritto()?.remove_rule(&rule_id)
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

    /// The To-do page for one list, or for all of them.
    pub fn read_todo_screen(list_id: Option<String>) -> Result<JsonValue> {
        to_json(scritto()?.read_todo_screen(list_id.as_deref())?)
    }

    /// One to-do with its steps and email, or null once it's deleted.
    pub fn read_todo_detail(todo_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_todo_detail(&todo_id)?)
    }

    /// The day and list the typed words name ("Call Anna tomorrow #work").
    pub fn read_typed_todo(typed: String) -> Result<JsonValue> {
        to_json(scritto()?.read_typed_todo(&typed)?)
    }

    /// Adds a to-do and returns its id.
    pub fn add_todo(new_todo: JsonValue) -> Result<String> {
        scritto()?.add_todo(&serde_json::from_value(new_todo)?)
    }

    /// Saves the title, notes, day, reminder and list of a to-do.
    pub fn save_todo(todo_id: String, changes: JsonValue) -> Result<()> {
        scritto()?.save_todo(&todo_id, &serde_json::from_value(changes)?)
    }

    /// Ties an imported issue to an email.
    pub fn link_issue_to_email(todo_id: String, message_id: String) -> Result<()> {
        scritto()?.link_issue_to_email(&todo_id, &message_id)
    }

    /// Unties an imported issue from its email.
    pub fn unlink_issue_from_email(todo_id: String) -> Result<()> {
        scritto()?.unlink_issue_from_email(&todo_id)
    }

    /// Adds a step at the end of a to-do's steps.
    pub fn add_todo_step(todo_id: String, title: String) -> Result<()> {
        scritto()?.add_todo_step(&todo_id, &title)
    }

    /// Ticks a step off, or brings it back.
    pub fn set_todo_step_done(step_id: String, is_done: bool) -> Result<()> {
        scritto()?.set_todo_step_done(&step_id, is_done)
    }

    /// Removes a step from its to-do.
    pub fn remove_todo_step(step_id: String) -> Result<()> {
        scritto()?.remove_todo_step(&step_id)
    }

    /// Adds a list and returns its id; without a colour it gets the next free one.
    pub fn add_todo_list(name: String, colour: Option<String>) -> Result<String> {
        scritto()?.add_todo_list(&name, colour.as_deref())
    }

    /// Its to-dos stay, without a list.
    pub fn remove_todo_list(list_id: String) -> Result<()> {
        scritto()?.remove_todo_list(&list_id)
    }

    /// `remind_at` is in Unix seconds.
    pub fn add_todo_with_time(title: String, remind_at: f64, from_message_id: Option<String>) -> Result<String> {
        scritto()?.add_todo_with_time(&title, remind_at as i64, from_message_id.as_deref())
    }

    /// Puts an event invited to by email in the calendar. Returns the event's id.
    pub fn add_invitation_to_calendar(invitation_id: String) -> Result<String> {
        scritto()?.add_invitation_to_calendar(&invitation_id)
    }

    /// The Calendar page: a week or a month and the calendars.
    pub fn read_calendar_screen(view: JsonValue) -> Result<JsonValue> {
        to_json(scritto()?.read_calendar_screen(&serde_json::from_value(view)?)?)
    }

    /// One event as its panel shows it, or null once it's deleted.
    pub fn read_event_detail(event_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_event_detail(&event_id)?)
    }

    /// Adds an event and returns its id.
    pub fn add_event(new_event: JsonValue) -> Result<String> {
        scritto()?.add_event(&serde_json::from_value(new_event)?)
    }

    /// Saves an event; the calendar sync uploads it.
    pub fn save_event(event_id: String, changes: JsonValue) -> Result<()> {
        scritto()?.save_event(&event_id, &serde_json::from_value(changes)?)
    }

    /// Puts an hour for the to-do in the calendar and returns the event's id.
    pub fn block_time_for_todo(todo_id: String) -> Result<String> {
        scritto()?.block_time_for_todo(&todo_id)
    }

    /// Adds a calendar that is never synced and returns its id.
    pub fn add_calendar_on_this_computer(name: String, colour: Option<String>) -> Result<String> {
        scritto()?.add_calendar_on_this_computer(&name, colour.as_deref())
    }

    /// Shows or hides a calendar's events.
    pub fn show_calendar(calendar_id: String, is_shown: bool) -> Result<()> {
        scritto()?.show_calendar(&calendar_id, is_shown)
    }

    /// Deletes a calendar on this computer with its events.
    pub fn remove_calendar_on_this_computer(calendar_id: String) -> Result<()> {
        scritto()?.remove_calendar_on_this_computer(&calendar_id)
    }

    /// Leaves the list the conversation's email came from.
    pub async fn unsubscribe(conversation_id: String) -> Result<JsonValue> {
        to_json(scritto()?.unsubscribe(&conversation_id).await?)
    }

    /// The notes, newest first, narrowed to those with the searched words.
    pub fn read_notes_screen(search: String) -> Result<JsonValue> {
        to_json(scritto()?.read_notes_screen(&search)?)
    }

    /// One note with its document, email and to-dos, or null once it's deleted.
    pub fn read_note_detail(note_id: String) -> Result<JsonValue> {
        to_json(scritto()?.read_note_detail(&note_id)?)
    }

    /// Starts a note, about an email and quoting a passage of it when given them; returns its id.
    pub fn start_note(from_message_id: Option<String>, passage: String) -> Result<String> {
        scritto()?.start_note(from_message_id.as_deref(), &passage)
    }

    /// Starts a note with this title; returns its id.
    pub fn start_titled_note(title: String) -> Result<String> {
        scritto()?.start_titled_note(&title)
    }

    /// What the words typed in the command palette would add, and the mail, to-dos and notes they find.
    pub fn read_quick_capture(typed: String) -> Result<JsonValue> {
        to_json(scritto()?.read_quick_capture(&typed)?)
    }

    /// The next page of mail the words typed in the command palette find.
    pub fn read_more_found_mail(typed: String, already_shown: u32) -> Result<JsonValue> {
        to_json(scritto()?.read_more_found_mail(&typed, already_shown)?)
    }

    /// Keeps the editor's document (JSON); its to-do lines become to-dos.
    pub fn save_note(note_id: String, document: String) -> Result<()> {
        scritto()?.save_note(&note_id, &document)
    }

    /// The connected services and those that can be added.
    pub fn read_connections_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_connections_screen()?)
    }

    /// Checks the token by importing the open items, then keeps the connection.
    pub async fn add_connection(new_connection: JsonValue) -> Result<()> {
        let new_connection = serde_json::from_value(new_connection)?;
        scritto()?.add_connection(new_connection).await
    }

    /// Imports the connection's open items again.
    pub async fn sync_connection(connection_id: String) -> Result<()> {
        scritto()?.sync_connection(&connection_id).await
    }

    /// Removes a connection, its token and the to-dos it imported.
    pub fn remove_connection(connection_id: String) -> Result<()> {
        scritto()?.remove_connection(&connection_id)
    }

    /// Adds Scritto to the Claude app's MCP servers; the app picks it up once reopened.
    pub fn add_to_claude_app() -> Result<()> {
        scritto()?.add_to_claude_app()
    }

    /// Adds Scritto to Codex's MCP servers, which its app, CLI and IDE extension share.
    pub fn add_to_codex() -> Result<()> {
        scritto()?.add_to_codex()
    }

    /// Its setup, what each account allows and what Claude Code and Codex made.
    pub fn read_claude_code_and_codex_screen() -> Result<JsonValue> {
        to_json(scritto()?.read_claude_code_and_codex_screen()?)
    }

    /// `permission` is "read", "draft" or "plan".
    pub fn set_ai_permission(account_id: String, permission: JsonValue, is_allowed: bool) -> Result<()> {
        let permission = serde_json::from_value(permission)?;
        scritto()?.set_ai_permission(&account_id, permission, is_allowed)
    }

    /// On, every account gets the first account's permissions, and changes go to all.
    pub fn set_same_ai_permissions_for_every_account(is_on: bool) -> Result<()> {
        scritto()?.set_same_ai_permissions_for_every_account(is_on)
    }

    /// Starts (or opens again) the notes for a call; gives the note's id.
    pub fn start_meeting_note(event_id: String) -> Result<String> {
        scritto()?.start_meeting_note(&event_id)
    }

    /// Ignore on a meeting found in mail: it is no longer offered.
    pub fn ignore_invitation(invitation_id: String) -> Result<()> {
        scritto()?.ignore_invitation(&invitation_id)
    }

    /// Asks Claude Code or Codex to draft the reply; gives the app's name, or null when none may.
    pub fn draft_reply_with_ai_app(conversation_id: String) -> Result<Option<String>> {
        scritto()?.draft_reply_with_ai_app(&conversation_id)
    }

    /// Deletes the draft, to-do or note Claude Code or Codex made.
    pub fn undo_ai_activity(activity_id: String) -> Result<()> {
        scritto()?.undo_ai_activity(&activity_id)
    }

    /// Stops the MCP server and forgets the apps; what they made stays.
    pub fn disconnect_ai_apps() -> Result<()> {
        scritto()?.disconnect_ai_apps()
    }

    /// Checks the password by finding the calendars, then adds the account.
    pub async fn add_calendar_account(new_account: JsonValue) -> Result<()> {
        let new_account = serde_json::from_value(new_account)?;
        scritto()?.add_calendar_account(new_account).await
    }

    /// Removes a calendar account, its calendars and its password.
    pub fn remove_calendar_account(calendar_account_id: String) -> Result<()> {
        scritto()?.remove_calendar_account(&calendar_account_id)
    }

    /// Notifications due now; each is given only once.
    pub fn take_due_notifications() -> Result<JsonValue> {
        to_json(scritto()?.take_due_notifications()?)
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

/// Downloads, or the home folder where there is none.
fn downloads_folder() -> Result<std::path::PathBuf> {
    let home_folder = std::path::PathBuf::from(std::env::var("HOME")?);
    let downloads_folder = home_folder.join("Downloads");
    Ok(if downloads_folder.is_dir() { downloads_folder } else { home_folder })
}
