mod accounts;
mod ai_app_setup;
mod ai_apps;
mod brand_logos;
mod browser_sign_in;
mod bundle_model;
mod bundles;
mod caldav;
mod calendar;
mod calendar_sync;
mod connections;
mod conversation;
mod database;
mod demo_mailbox;
mod drafts;
mod subject;
mod events;
mod html_mail;
mod icalendar;
mod imap_connection;
mod inbox;
mod invitations;
mod jmap;
mod jmap_sync;
mod later_times;
mod licence;
mod linked;
mod mail_store;
mod mail_sync;
mod mbox;
mod mcp_server;
mod notes;
mod notifications;
mod outbox;
mod phishing_hints;
mod quick_capture;
mod remote_images;
mod repeats;
mod rules;
mod secrets;
mod sender_addresses;
mod senders;
mod settings;
mod sidebar;
mod thunderbird_import;
mod time_labels;
mod typed_dates;
mod today;
mod todos;
mod unsubscribe;
mod user_actions;

use std::collections::HashSet;
use std::fs;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU32, Ordering};
use std::sync::{Arc, LazyLock, Mutex, MutexGuard};
use std::time::Duration;

use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::Connection;
use tokio::runtime::Runtime;
use tokio::sync::watch;

use accounts::MailServer;
use browser_sign_in::SignInInProgress;
use caldav::CalendarSignIn;
use imap_connection::{ImapSession, SignIn};
use jmap::JmapClient;
use secrets::Secrets;
use unsubscribe::UnsubscribeWay;

pub use accounts::NewPasswordAccount;
pub use ai_apps::{
    AccountPermissions, ActivityGroup, ActivityRow, AiAppRow, AiPermission, ClaudeCodeAndCodexScreen,
    mcp_key_file_location,
};
pub use bundle_model::MODEL_ADDRESS as BUNDLE_MODEL_ADDRESS;
pub use bundles::BundleCard;
pub use calendar::{
    CalendarAccountRow, CalendarChoice, CalendarDay, CalendarScreen, CalendarView, ComingUpEvent, DayReminder, DayTodo,
    ShownEvent,
};
pub use calendar_sync::NewCalendarAccount;
pub use connections::{ConnectionRow, ConnectionsScreen, NewConnection, ServiceToAdd};
pub use conversation::{AddressLine, ConversationMessage, ConversationScreen, OutgoingReply, ShownMessage, SuggestedReply};
pub use drafts::{DraftAttachment, DraftChanges, DraftScreen, NewDraft, ReplySenders, SenderChoice};
pub use events::{EventChanges, EventDetail, EventTodo, NewEvent};
pub use inbox::{FilterChoices, FilterPerson, InboxFilters, InboxRow, InboxScreen, InboxView};
pub use later_times::LaterChoice;
pub use licence::{LicenceScreen, make_code as make_licence_code};
pub use linked::LinkedItem;
pub use notes::{NoteDetail, NoteGroup, NoteRow, NotesScreen};
pub use notifications::DueNotification;
pub use quick_capture::{FoundTodo, QuickCapture};
pub use rules::{NewRule, RuleChoice, RuleRow, RulesScreen};
pub use sender_addresses::{AccountSenderAddresses, SenderAddress, SenderAddressesScreen};
pub use senders::NewSender;
pub use settings::{SettingSwitch, SettingsScreen};
pub use sidebar::{SidebarAccount, SidebarScreen};
pub use today::{NoReplyYet, NotSentEmail, PlanRow, TodayRow, TodayScreen, TodaySection};
pub use todos::{
    DayChoice, ImportedLink, LinkedEvent, NewTodo, NoteLink, SourceEmail, TimeChoice, TodoChanges, TodoDetail,
    TodoGroup, TodoList, TodoRow, TodoScreen, TodoStep, TypedTodo,
};
pub use unsubscribe::UnsubscribeResult;
pub use user_actions::{ActionResult, UserAction};

/// The whole app behind the screens: one per profile folder.
pub struct Scritto {
    vault_folder: PathBuf,
    connection_for_screens: Mutex<Connection>,
    connection_for_changes: Mutex<Connection>,
    secrets: Secrets,
    /// Goes up whenever anything changes: screens on display should be read again.
    change_number: watch::Sender<u32>,
    /// Goes up whenever the person changes something: sync loops send it.
    user_change_number: watch::Sender<u32>,
    browser_sign_in: Mutex<Option<SignInInProgress>>,
    /// The accounts with a sync loop, once syncing started.
    syncing_accounts: Mutex<Option<HashSet<String>>>,
    /// Accounts in the middle of a sync pass, for the sidebar.
    syncing_now: Mutex<HashSet<String>>,
    /// Goes up each time the person asks for new mail, so a long sync of a
    /// big folder stops for a moment and fetches the inbox first.
    new_mail_requests: AtomicU32,
    /// Emails an AI app wrote through the MCP server, for the app to open.
    drafts_to_show: Mutex<Vec<String>>,
    /// Where `scritto-mcp` finds the port and key while the MCP server listens.
    mcp_key_file: Option<PathBuf>,
    /// Connect the installed Claude Code and Codex while the MCP server is on.
    connects_installed_apps: bool,
    mcp_listening_since: Mutex<Option<i64>>,
    licence_server: String,
    /// How the licence server knows this computer; see licence::this_computer.
    computer: String,
    /// Where the bundle model downloads from; None doesn't use it (tests).
    bundle_model_address: Option<String>,
    /// What the bundle model is doing, for Settings.
    bundle_model_status: Mutex<&'static str>,
    fixed_time: Option<ZonedDateTime>,
}

/// Network work (sync, sign-in, images) runs here, whatever runs the caller.
static NETWORK_RUNTIME: LazyLock<Runtime> = LazyLock::new(|| {
    tokio::runtime::Builder::new_multi_thread()
        .worker_threads(2)
        .thread_name("scritto-network")
        .enable_all()
        .build()
        .expect("the network runtime could not start")
});

const LONGEST_IDLE: Duration = Duration::from_secs(25 * 60);
const CHECK_WITHOUT_IDLE_EVERY: Duration = Duration::from_secs(2 * 60);
const SYNC_CALENDARS_EVERY: Duration = Duration::from_secs(5 * 60);
const SYNC_CONNECTIONS_EVERY: Duration = Duration::from_secs(5 * 60);
const SYNC_JMAP_ACCOUNTS_EVERY: Duration = Duration::from_secs(60);

impl Scritto {
    pub fn open(profile_folder: &Path) -> Result<Scritto> {
        fs::create_dir_all(profile_folder)?;
        let database_file = profile_folder.join("scritto.sqlite");
        let mut connection_for_changes = database::open_database(&database_file)?;
        database::bring_schema_up_to_date(&mut connection_for_changes)?;
        let computer = licence::this_computer(&connection_for_changes)?;
        Ok(Scritto {
            vault_folder: profile_folder.join("messages"),
            connection_for_screens: Mutex::new(database::open_database(&database_file)?),
            connection_for_changes: Mutex::new(connection_for_changes),
            secrets: Secrets::Keychain,
            change_number: watch::Sender::new(0),
            user_change_number: watch::Sender::new(0),
            browser_sign_in: Mutex::new(None),
            syncing_accounts: Mutex::new(None),
            syncing_now: Mutex::default(),
            new_mail_requests: AtomicU32::new(0),
            drafts_to_show: Mutex::default(),
            mcp_key_file: None,
            connects_installed_apps: false,
            mcp_listening_since: Mutex::default(),
            licence_server: licence::LICENCE_SERVER.to_owned(),
            computer,
            bundle_model_address: None,
            bundle_model_status: Mutex::new("Downloads in the background, 135 MB"),
            fixed_time: None,
        })
    }

    pub fn has_accounts(&self) -> Result<bool> {
        let count: u32 = self
            .screens()
            .query_row("SELECT count(*) FROM accounts", [], |row| row.get(0))?;
        Ok(count > 0)
    }

    pub fn add_demo_mailbox(&self, message_count: u32) -> Result<()> {
        demo_mailbox::create_demo_mailbox(&mut self.changes(), &self.vault_folder, message_count, &self.now())?;
        self.announce_change();
        Ok(())
    }

    pub fn read_sidebar_screen(&self) -> Result<SidebarScreen> {
        let mut screen = sidebar::read_sidebar_screen(&self.screens(), &self.now())?;
        let syncing_now = self.syncing_now.lock().unwrap();
        for account in &mut screen.accounts {
            if syncing_now.contains(&account.account_id) && !account.is_paused {
                account.is_syncing = true;
                if !account.has_sync_problem {
                    account.sync_status = "Syncing now…".to_owned();
                }
            }
        }
        Ok(screen)
    }

    pub fn read_today_screen(self: &Arc<Self>) -> Result<TodayScreen> {
        self.look_up_missing_brand_logos()?;
        today::read_today_screen(&self.screens(), &self.now())
    }

    pub fn read_inbox_screen(
        &self,
        filters: &InboxFilters,
        first_row_number: u32,
        row_count: u32,
    ) -> Result<InboxScreen> {
        inbox::read_inbox_screen(&self.screens(), filters, first_row_number, row_count, &self.now())
    }

    pub fn read_filter_choices(&self, typed_person: &str) -> Result<FilterChoices> {
        inbox::read_filter_choices(&self.screens(), typed_person, &self.now())
    }

    /// The preset Later times, then the time `typed` means, if any.
    pub fn read_later_choices(&self, typed: &str) -> Vec<LaterChoice> {
        let now = self.now();
        let mut choices = later_times::later_presets(&now);
        choices.extend(later_times::typed_later_time(typed, &now));
        choices
    }

    pub fn read_conversation_screen(
        self: &Arc<Self>,
        conversation_id: &str,
        shown_message_id: Option<&str>,
    ) -> Result<Option<ConversationScreen>> {
        let screen = conversation::read_conversation_screen(
            &self.screens(),
            &self.vault_folder,
            conversation_id,
            shown_message_id,
            &self.now(),
        )?;
        if let Some(screen) = &screen
            && screen.shown_message.sender_is_verified
        {
            self.remember_verified_sender(&screen.shown_message.message_id, &screen.shown_message.sender_address)?;
        }
        Ok(screen)
    }

    /// Saves an attachment of the message in `folder` and opens it with the
    /// app the computer opens such files with; returns where it was saved.
    pub fn open_attachment(&self, message_id: &str, index: usize, folder: &Path) -> Result<String> {
        let path = conversation::save_attachment(&self.screens(), &self.vault_folder, message_id, index, folder)?;
        open_with_default_app(&path)?;
        Ok(path.display().to_string())
    }

    /// Saves all the message's attachments in one zip file in `folder` and
    /// shows it in the file manager; returns where it was saved.
    pub fn save_attachments_as_zip(&self, message_id: &str, folder: &Path) -> Result<String> {
        let path = conversation::save_attachments_as_zip(&self.screens(), &self.vault_folder, message_id, folder)?;
        show_in_file_manager(&path)?;
        Ok(path.display().to_string())
    }

    /// One message of a conversation as it shows open.
    pub fn read_message(self: &Arc<Self>, message_id: &str) -> Result<Option<ShownMessage>> {
        let message = conversation::read_message(&self.screens(), &self.vault_folder, message_id, &self.now())?;
        if let Some(message) = &message
            && message.sender_is_verified
        {
            self.remember_verified_sender(&message.message_id, &message.sender_address)?;
        }
        Ok(message)
    }

    /// Mail saved before Scritto kept who passed DMARC learns it once opened, so lists show its logo too.
    fn remember_verified_sender(self: &Arc<Self>, message_id: &str, sender_address: &str) -> Result<()> {
        self.changes().execute(
            "UPDATE messages SET sender_is_verified = 1 WHERE id = ?1 AND NOT sender_is_verified",
            rusqlite::params![message_id],
        )?;
        self.look_up_brand_logo_once(conversation::sender_domain(sender_address))
    }

    fn look_up_missing_brand_logos(self: &Arc<Self>) -> Result<()> {
        let domains = brand_logos::read_domains_to_look_up(&self.screens())?;
        for domain in domains {
            self.look_up_brand_logo_once(&domain)?;
        }
        Ok(())
    }

    /// Runs in the background; the screen is read again once the logo arrives.
    fn look_up_brand_logo_once(self: &Arc<Self>, domain: &str) -> Result<()> {
        if !matches!(
            brand_logos::read_brand_logo(&self.changes(), domain)?,
            brand_logos::BrandLogo::NotLookedUpYet
        ) {
            return Ok(());
        }
        brand_logos::save_brand_logo(&self.changes(), domain, None)?;
        let scritto = Arc::clone(self);
        let domain = domain.to_owned();
        NETWORK_RUNTIME.spawn(async move {
            if let Ok(Some(logo)) = brand_logos::look_up_brand_logo(&domain).await
                && brand_logos::save_brand_logo(&scritto.changes(), &domain, Some(&logo)).is_ok()
            {
                scritto.announce_change();
            }
        });
        Ok(())
    }

    /// The message's HTML with the images from other websites put in.
    pub async fn read_message_body_with_images(self: &Arc<Self>, message_id: &str) -> Result<String> {
        let safe_html = conversation::read_safe_body_html(&self.screens(), &self.vault_folder, message_id)?;
        let with_images =
            NETWORK_RUNTIME.spawn(async move { remote_images::put_remote_images_in_html(&safe_html).await });
        Ok(with_images.await?)
    }

    /// Leaves the list the conversation's newest email came from.
    pub async fn unsubscribe(self: &Arc<Self>, conversation_id: &str) -> Result<UnsubscribeResult> {
        let list_email = unsubscribe::read_newest_list_email(&self.screens(), conversation_id)?;
        let raw_message = conversation::read_raw_message(&self.screens(), &self.vault_folder, &list_email.message_id)?;
        let parsed = mail_parser::MessageParser::default().parse(&raw_message);
        let Some(way) = parsed.as_ref().and_then(unsubscribe::unsubscribe_way) else {
            anyhow::bail!("This email doesn't say how to unsubscribe.");
        };
        match way {
            UnsubscribeWay::OneClick { address } => {
                NETWORK_RUNTIME
                    .spawn(async move { unsubscribe::unsubscribe_with_one_click(&address).await })
                    .await??;
            }
            UnsubscribeWay::Email { to, subject, body } => {
                self.send_unsubscribe_email(&list_email.message_id, to, subject, body)?;
            }
            UnsubscribeWay::WebPage { address } => {
                return Ok(UnsubscribeResult {
                    confirmation: format!("{}'s page to unsubscribe opens in your browser", list_email.sender_name),
                    web_page_to_open: Some(address),
                });
            }
        }
        unsubscribe::record_unsubscribed_sender(&self.changes(), &list_email.sender_address)?;
        self.announce_change();
        Ok(UnsubscribeResult {
            confirmation: format!("Unsubscribed from {}", list_email.sender_name),
            web_page_to_open: None,
        })
    }

    /// Written as a reply to the list's email, so it goes from the address the list sends to.
    fn send_unsubscribe_email(&self, list_message_id: &str, to: String, subject: String, body: String) -> Result<()> {
        let draft_id = self.start_draft(&NewDraft::Reply {
            message_id: list_message_id.to_owned(),
            to_everyone: false,
        })?;
        let draft = drafts::read_draft_screen(&self.screens(), &draft_id)?
            .ok_or_else(|| anyhow::anyhow!("The unsubscribe email couldn't be written."))?;
        self.save_draft(
            &draft_id,
            &DraftChanges {
                sender_address_id: draft.sender_address_id,
                to,
                cc: String::new(),
                bcc: String::new(),
                subject,
                body,
                follow_up_after_days: 0,
            },
        )?;
        self.perform_user_action(UserAction::SendDraft { draft_id })?;
        Ok(())
    }

    pub fn perform_user_action(&self, action: UserAction) -> Result<ActionResult> {
        let result = user_actions::perform_user_action(&mut self.changes(), action)?;
        self.announce_change_by_person();
        Ok(result)
    }

    /// Starts an email and returns its draft's id.
    pub fn start_draft(&self, new_draft: &NewDraft) -> Result<String> {
        drafts::start_draft(&self.changes(), &self.vault_folder, new_draft, &self.now())
    }

    /// The draft as the composer shows it, or None once it was sent or discarded.
    pub fn read_draft_screen(&self, draft_id: &str) -> Result<Option<DraftScreen>> {
        drafts::read_draft_screen(&self.screens(), draft_id)
    }

    pub fn save_draft(&self, draft_id: &str, changes: &DraftChanges) -> Result<()> {
        drafts::save_draft(&self.changes(), draft_id, changes)
    }

    /// Who a quick reply to the message would go out from, and the other choices.
    pub fn read_reply_senders(&self, message_id: &str) -> Result<ReplySenders> {
        drafts::read_reply_senders(&self.screens(), &self.vault_folder, message_id, &self.now())
    }

    /// The styled version of the draft, sent along with its plain text.
    pub fn save_draft_html(&self, draft_id: &str, html: &str) -> Result<()> {
        drafts::save_draft_html(&self.changes(), draft_id, html)
    }

    pub fn add_attachment_to_draft(
        &self,
        draft_id: &str,
        file_name: &str,
        content_type: &str,
        content: &[u8],
    ) -> Result<()> {
        drafts::add_attachment(&self.changes(), draft_id, file_name, content_type, content)
    }

    /// The bytes of a file dropped from the file manager, by its `file:` URL.
    pub fn read_dropped_file(&self, uri: &str) -> Result<Vec<u8>> {
        let path = url::Url::parse(uri)
            .ok()
            .and_then(|url| url.to_file_path().ok())
            .ok_or_else(|| anyhow::anyhow!("This isn't a file on this computer."))?;
        Ok(std::fs::read(path)?)
    }

    pub fn remove_attachment_from_draft(&self, attachment_id: &str) -> Result<()> {
        drafts::remove_attachment(&self.changes(), attachment_id)
    }

    pub fn discard_draft(&self, draft_id: &str) -> Result<()> {
        drafts::discard_draft(&self.changes(), draft_id)?;
        self.announce_change();
        Ok(())
    }

    /// Stops syncing the account and forgets its password; its mail stays, read-only.
    pub fn archive_account(&self, account_id: &str) -> Result<()> {
        accounts::archive_account(&self.changes(), account_id)?;
        self.secrets.remove(account_id).ok();
        self.announce_change_by_person();
        Ok(())
    }

    /// Pauses syncing the account (Scritto stops talking to its server at
    /// once), or resumes it.
    /// Asks every account's server for new mail now, instead of waiting for
    /// the next check (or for an account to try again after a problem).
    pub fn check_for_new_mail(self: &Arc<Self>) -> Result<()> {
        for account_id in accounts::accounts_to_sync(&self.screens())? {
            self.start_syncing_account(&account_id);
        }
        self.new_mail_requests.fetch_add(1, Ordering::Relaxed);
        self.announce_change_by_person();
        Ok(())
    }

    pub fn pause_syncing(self: &Arc<Self>, account_id: &str, paused: bool) -> Result<()> {
        accounts::pause_syncing(&self.changes(), account_id, paused)?;
        self.announce_change_by_person();
        if !paused {
            self.start_syncing_account(account_id);
        }
        Ok(())
    }

    /// Deletes the account and its mail from this computer, and forgets its password.
    pub fn remove_account(&self, account_id: &str) -> Result<()> {
        let raw_message_files = accounts::remove_account(&mut self.changes(), account_id)?;
        for file in raw_message_files {
            let _ = fs::remove_file(self.vault_folder.join(file));
        }
        self.secrets.remove(account_id).ok();
        self.announce_change_by_person();
        Ok(())
    }

    /// Checks the new password with the server, keeps it, and syncs the
    /// account again, also when it was archived.
    pub async fn sign_in_again_with_password(self: &Arc<Self>, account_id: &str, password: &str) -> Result<()> {
        let server = accounts::read_mail_server(&self.changes(), account_id)?;
        let checked_password = password.to_owned();
        NETWORK_RUNTIME
            .spawn(async move { check_password(&server, checked_password).await })
            .await??;
        self.secrets.save(account_id, password)?;
        accounts::bring_back_account(&self.changes(), account_id)?;
        self.announce_change_by_person();
        self.start_syncing_account(account_id);
        Ok(())
    }

    /// Like start_browser_sign_in, for an account already here: its address
    /// is suggested on the sign-in page, and finish_browser_sign_in gives the
    /// account the new token.
    pub async fn start_signing_in_again(&self, account_id: &str) -> Result<String> {
        let server = accounts::read_mail_server(&self.changes(), account_id)?;
        self.start_sign_in_with(&server.provider, Some(server.email_address)).await
    }

    /// Writes the account's mail to an mbox file in `folder` and returns the file's path.
    pub fn export_account_as_mbox(&self, account_id: &str, folder: &Path) -> Result<String> {
        let email_address: String = self.screens().query_row(
            "SELECT email_address FROM accounts WHERE id = ?1",
            rusqlite::params![account_id],
            |row| row.get(0),
        )?;
        let mbox_file = folder.join(format!("{email_address}.mbox"));
        mbox::export_mbox(&self.screens(), &self.vault_folder, account_id, &mbox_file)?;
        Ok(mbox_file.display().to_string())
    }

    /// Brings in the mail of Thunderbird's Local Folders, found under `home_folder`,
    /// as an archived account. Returns how many emails came in.
    pub async fn import_from_thunderbird(self: &Arc<Self>, home_folder: PathBuf) -> Result<usize> {
        let scritto = Arc::clone(self);
        let added_count = NETWORK_RUNTIME
            .spawn_blocking(move || {
                let mut connection = scritto.changes();
                let transaction = connection.transaction()?;
                let added_count =
                    thunderbird_import::import_from_thunderbird(&transaction, &scritto.vault_folder, &home_folder)?;
                transaction.commit()?;
                anyhow::Ok(added_count)
            })
            .await??;
        self.announce_change();
        Ok(added_count)
    }

    pub fn read_rules_screen(&self) -> Result<RulesScreen> {
        rules::read_rules_screen(&self.screens())
    }

    /// Adds the rule and runs it on the inbox; returns how many emails it changed.
    pub fn add_rule(&self, new_rule: &NewRule) -> Result<usize> {
        let changed_count = rules::add_rule(&self.changes(), new_rule)?;
        self.announce_change_by_person();
        Ok(changed_count)
    }

    pub fn remove_rule(&self, rule_id: &str) -> Result<()> {
        rules::remove_rule(&self.changes(), rule_id)?;
        self.announce_change();
        Ok(())
    }

    pub fn read_sender_addresses_screen(&self) -> Result<SenderAddressesScreen> {
        sender_addresses::read_sender_addresses_screen(&self.screens())
    }

    pub fn add_sender_address(&self, account_id: &str, email_address: &str) -> Result<()> {
        sender_addresses::add_sender_address(&self.changes(), account_id, email_address)?;
        self.announce_change();
        Ok(())
    }

    pub fn save_sender_address(&self, sender_address: &SenderAddress) -> Result<()> {
        sender_addresses::save_sender_address(&self.changes(), sender_address)?;
        self.announce_change();
        Ok(())
    }

    pub fn remove_sender_address(&self, sender_address_id: &str) -> Result<()> {
        sender_addresses::remove_sender_address(&self.changes(), sender_address_id)?;
        self.announce_change();
        Ok(())
    }

    pub fn read_notes_screen(&self, search: &str) -> Result<NotesScreen> {
        notes::read_notes_screen(&self.screens(), search, &self.now())
    }

    /// The note as the editor shows it, or None once it's deleted.
    pub fn read_note_detail(&self, note_id: &str) -> Result<Option<NoteDetail>> {
        notes::read_note_detail(&self.screens(), note_id, &self.now())
    }

    /// Starts a note, about an email and quoting a passage of it when given them.
    pub fn start_note(&self, from_message_id: Option<&str>, passage: &str) -> Result<String> {
        let note_id = notes::start_note(&self.changes(), from_message_id, passage, &self.now())?;
        self.announce_change();
        Ok(note_id)
    }

    pub fn start_titled_note(&self, title: &str) -> Result<String> {
        let note_id = notes::start_titled_note(&self.changes(), title, &self.now())?;
        self.announce_change();
        Ok(note_id)
    }

    /// Starts (or opens again) the notes for a call, from Calendar's "Take notes for this call?".
    pub fn start_meeting_note(&self, event_id: &str) -> Result<String> {
        let note_id = notes::start_meeting_note(&self.changes(), event_id, &self.now())?;
        self.announce_change();
        Ok(note_id)
    }

    /// Keeps the editor's document; its to-do lines become to-dos.
    pub fn save_note(&self, note_id: &str, document: &str) -> Result<()> {
        notes::save_note(&self.changes(), note_id, document, &self.now())?;
        self.announce_change();
        Ok(())
    }

    pub fn read_connections_screen(&self) -> Result<ConnectionsScreen> {
        connections::read_connections_screen(&self.screens(), &self.now())
    }

    /// Checks the token by importing the open items, then keeps the connection.
    pub async fn add_connection(self: &Arc<Self>, new_connection: NewConnection) -> Result<()> {
        let server_address = connections::server_address_of(&new_connection)?;
        let items = self
            .fetch_open_items(
                &new_connection.service,
                &server_address,
                &new_connection.user_name,
                &new_connection.token,
            )
            .await?;
        let connection_id = connections::insert_connection(
            &self.changes(),
            &new_connection.service,
            &server_address,
            new_connection.user_name.trim(),
        )?;
        self.secrets.save(&connection_id, &new_connection.token)?;
        connections::keep_imported_todos(&self.changes(), &connection_id, &items, &self.now())?;
        connections::record_sync_result(&self.changes(), &connection_id, None)?;
        self.announce_change();
        Ok(())
    }

    pub fn remove_connection(&self, connection_id: &str) -> Result<()> {
        connections::remove_connection(&self.changes(), connection_id)?;
        self.secrets.remove(connection_id).ok();
        self.announce_change();
        Ok(())
    }

    /// Imports the open items again; what went wrong is kept on the connection too.
    pub async fn sync_connection(self: &Arc<Self>, connection_id: &str) -> Result<()> {
        let (service, server_address, user_name) = connections::read_connection(&self.changes(), connection_id)?;
        let token = self.secrets.read(connection_id)?;
        let result = self
            .fetch_open_items(&service, &server_address, &user_name, &token)
            .await;
        let problem = result.as_ref().err().map(|error| error.to_string());
        if let Ok(items) = &result {
            connections::keep_imported_todos(&self.changes(), connection_id, items, &self.now())?;
        }
        connections::record_sync_result(&self.changes(), connection_id, problem.as_deref())?;
        self.announce_change();
        result.map(|_| ())
    }

    async fn fetch_open_items(
        &self,
        service: &str,
        server_address: &str,
        user_name: &str,
        token: &str,
    ) -> Result<Vec<connections::ImportedItem>> {
        let (service, server_address, user_name, token) = (
            service.to_owned(),
            server_address.to_owned(),
            user_name.to_owned(),
            token.trim().to_owned(),
        );
        let today = self.now().date().to_string();
        NETWORK_RUNTIME
            .spawn(async move { connections::fetch_open_items(&service, &server_address, &user_name, &token, &today).await })
            .await?
    }

    pub fn read_todo_screen(&self, list_id: Option<&str>) -> Result<TodoScreen> {
        todos::read_todo_screen(&self.screens(), list_id, &self.now())
    }

    /// The to-do as the detail panel shows it, or None once it's deleted.
    pub fn read_todo_detail(&self, todo_id: &str) -> Result<Option<TodoDetail>> {
        todos::read_todo_detail(&self.screens(), todo_id, &self.now())
    }

    /// What the words typed in ⌘K would add, and what they find.
    pub fn read_quick_capture(&self, typed: &str) -> Result<QuickCapture> {
        quick_capture::read_quick_capture(&self.screens(), typed, &self.now())
    }

    /// The next page of mail the words typed in ⌘K find.
    pub fn read_more_found_mail(&self, typed: &str, already_shown: u32) -> Result<Vec<InboxRow>> {
        quick_capture::read_more_found_mail(&self.screens(), typed, already_shown, &self.now())
    }

    /// The day and list the typed words name, shown while typing.
    pub fn read_typed_todo(&self, typed: &str) -> Result<TypedTodo> {
        todos::read_typed_todo(&self.screens(), typed, &self.now())
    }

    pub fn add_todo(&self, new_todo: &NewTodo) -> Result<String> {
        let todo_id = todos::add_todo(&self.changes(), new_todo, &self.now())?;
        self.announce_change();
        Ok(todo_id)
    }

    pub fn save_todo(&self, todo_id: &str, changes: &TodoChanges) -> Result<()> {
        todos::save_todo(&self.changes(), todo_id, changes)?;
        self.announce_change();
        Ok(())
    }

    pub fn link_issue_to_email(&self, todo_id: &str, message_id: &str) -> Result<()> {
        todos::link_issue_to_email(&self.changes(), todo_id, Some(message_id))?;
        self.announce_change();
        Ok(())
    }

    pub fn unlink_issue_from_email(&self, todo_id: &str) -> Result<()> {
        todos::link_issue_to_email(&self.changes(), todo_id, None)?;
        self.announce_change();
        Ok(())
    }

    pub fn add_todo_step(&self, todo_id: &str, title: &str) -> Result<()> {
        todos::add_step(&self.changes(), todo_id, title)?;
        self.announce_change();
        Ok(())
    }

    pub fn set_todo_step_done(&self, step_id: &str, is_done: bool) -> Result<()> {
        todos::set_step_done(&self.changes(), step_id, is_done)?;
        self.announce_change();
        Ok(())
    }

    pub fn remove_todo_step(&self, step_id: &str) -> Result<()> {
        todos::remove_step(&self.changes(), step_id)?;
        self.announce_change();
        Ok(())
    }

    pub fn add_todo_list(&self, name: &str, colour: Option<&str>) -> Result<String> {
        let list_id = todos::add_list(&self.changes(), name, colour)?;
        self.announce_change();
        Ok(list_id)
    }

    pub fn remove_todo_list(&self, list_id: &str) -> Result<()> {
        todos::remove_list(&self.changes(), list_id)?;
        self.announce_change();
        Ok(())
    }

    /// A reminder: a to-do with a time.
    pub fn add_todo_with_time(&self, title: &str, remind_at: i64, from_message_id: Option<&str>) -> Result<String> {
        let todo_id = todos::add_todo_with_time(&self.changes(), title, remind_at, from_message_id, &self.now())?;
        self.announce_change();
        Ok(todo_id)
    }

    /// Puts an event invited to by email in the calendar. Returns the event's id.
    pub fn add_invitation_to_calendar(&self, invitation_id: &str) -> Result<String> {
        let event_id = invitations::add_invitation_to_calendar(&self.changes(), invitation_id)?;
        self.announce_change_by_person();
        Ok(event_id)
    }

    /// Ignore on a meeting found in mail: it is no longer offered.
    pub fn ignore_invitation(&self, invitation_id: &str) -> Result<()> {
        invitations::ignore_invitation(&self.changes(), invitation_id)?;
        self.announce_change_by_person();
        Ok(())
    }

    pub fn read_calendar_screen(&self, view: &CalendarView) -> Result<CalendarScreen> {
        calendar::read_calendar_screen(&self.screens(), view, &self.now())
    }

    /// The event as its panel shows it, or None once it's deleted.
    pub fn read_event_detail(&self, event_id: &str) -> Result<Option<EventDetail>> {
        events::read_event_detail(&self.screens(), event_id, &self.now())
    }

    pub fn add_event(&self, new_event: &NewEvent) -> Result<String> {
        let event_id = events::add_event(&self.changes(), new_event, &self.now())?;
        self.announce_change_by_person();
        Ok(event_id)
    }

    pub fn save_event(&self, event_id: &str, changes: &EventChanges) -> Result<()> {
        events::save_event(&self.changes(), event_id, changes, &self.now())?;
        self.announce_change_by_person();
        Ok(())
    }

    /// Puts an hour for the to-do in the calendar and returns the event's id.
    pub fn block_time_for_todo(&self, todo_id: &str) -> Result<String> {
        let event_id = events::block_time_for_todo(&self.changes(), todo_id, &self.now())?;
        self.announce_change_by_person();
        Ok(event_id)
    }

    pub fn add_calendar_on_this_computer(&self, name: &str, colour: Option<&str>) -> Result<String> {
        let calendar_id = calendar::add_calendar_on_this_computer(&self.changes(), name, colour)?;
        self.announce_change();
        Ok(calendar_id)
    }

    pub fn show_calendar(&self, calendar_id: &str, is_shown: bool) -> Result<()> {
        calendar::show_calendar(&self.changes(), calendar_id, is_shown)?;
        self.announce_change();
        Ok(())
    }

    pub fn remove_calendar_on_this_computer(&self, calendar_id: &str) -> Result<()> {
        calendar::remove_calendar_on_this_computer(&self.changes(), calendar_id)?;
        self.announce_change();
        Ok(())
    }

    /// Checks the password by finding the calendars, then adds the account and syncs it.
    pub async fn add_calendar_account(self: &Arc<Self>, new_account: NewCalendarAccount) -> Result<()> {
        let server_address = calendar_sync::start_address(
            &new_account.provider,
            &new_account.user_name,
            &new_account.server_address,
        );
        let sign_in = CalendarSignIn::Password {
            user_name: new_account.user_name.clone(),
            password: new_account.password.clone(),
        };
        let checked_address = server_address.clone();
        NETWORK_RUNTIME
            .spawn(async move { caldav::find_calendars(&checked_address, &sign_in).await })
            .await??;
        let account_id = calendar_sync::insert_calendar_account(
            &self.changes(),
            &new_account.provider,
            &server_address,
            &new_account.user_name,
        )?;
        self.secrets.save(&account_id, &new_account.password)?;
        self.sync_calendar_account_once(&account_id).await
    }

    pub fn remove_calendar_account(&self, calendar_account_id: &str) -> Result<()> {
        calendar::remove_calendar_account(&self.changes(), calendar_account_id)?;
        self.secrets.remove(calendar_account_id).ok();
        self.announce_change();
        Ok(())
    }

    /// One sync pass for a calendar account.
    pub async fn sync_calendar_account_once(self: &Arc<Self>, calendar_account_id: &str) -> Result<()> {
        let scritto = Arc::clone(self);
        let calendar_account_id = calendar_account_id.to_owned();
        NETWORK_RUNTIME
            .spawn(async move { scritto.sync_calendar_account(&calendar_account_id).await })
            .await?
    }

    /// Reminders, to-do reminders and event alerts due now, each given once.
    pub fn take_due_notifications(&self) -> Result<Vec<DueNotification>> {
        // Taken also while switched off, so switching on again doesn't bring a pile of old ones.
        let due = notifications::take_due_notifications(&self.changes(), &self.now())?;
        if !settings::is_on(&self.screens(), "notifications")? {
            return Ok(Vec::new());
        }
        Ok(due)
    }

    pub fn read_licence_screen(&self) -> Result<LicenceScreen> {
        let now = self.now().timestamp().as_second();
        licence::remember_time_seen(&self.changes(), now)?;
        licence::read_licence_screen(&self.screens(), now, &self.computer)
    }

    /// Takes a licence code, or a Creem licence key, which is activated for this computer first.
    pub async fn enter_licence(&self, typed: &str) -> Result<()> {
        let typed = typed.trim().to_owned();
        let code = if licence::is_licence_code(&typed) {
            typed
        } else {
            let licence_server = self.licence_server.clone();
            let computer = self.computer.clone();
            let computer_name = computer_name();
            NETWORK_RUNTIME
                .spawn(async move {
                    licence::activate_licence_key(&licence_server, &typed, &computer_name, &computer).await
                })
                .await??
        };
        licence::enter_code(&self.changes(), &code, &self.computer)?;
        self.announce_change();
        Ok(())
    }

    /// Starts the 7-day trial, or brings back this computer's trial after a reinstall.
    pub async fn start_trial(&self) -> Result<()> {
        let licence_server = self.licence_server.clone();
        let computer = self.computer.clone();
        let code = NETWORK_RUNTIME
            .spawn(async move { licence::start_trial(&licence_server, &computer).await })
            .await??;
        licence::enter_code(&self.changes(), &code, &self.computer)?;
        self.announce_change();
        Ok(())
    }

    /// Downloads the bundle model from `model_address` once Scritto is licensed, and sorts mail with it.
    pub fn use_the_bundle_model_from(&mut self, model_address: &str) {
        self.bundle_model_address = Some(model_address.to_owned());
    }

    /// For tests: asks this licence server instead of Scritto's, as this computer.
    pub fn use_licence_server(&mut self, licence_server: &str, computer: &str) {
        self.licence_server = licence_server.to_owned();
        self.computer = computer.to_owned();
    }

    pub fn read_settings_screen(&self) -> Result<SettingsScreen> {
        let mut screen = settings::read_settings_screen(&self.screens())?;
        screen.bundle_model_status = self.bundle_model_status.lock().unwrap().to_string();
        Ok(screen)
    }

    pub fn switch_setting(&self, setting: &str, is_on: bool) -> Result<()> {
        settings::switch(&self.changes(), setting, is_on)?;
        self.announce_change_by_person();
        Ok(())
    }

    /// The theme and whether it shows light, dark or as the system does.
    pub fn choose_look(&self, theme: &str, appearance: &str) -> Result<()> {
        settings::choose_look(&self.changes(), theme, appearance)
    }

    /// The icon the app shows in the Dock or the app list.
    pub fn choose_app_icon(&self, app_icon: &str) -> Result<()> {
        settings::choose_app_icon(&self.changes(), app_icon)
    }

    /// The emails AI apps wrote since the last call, for the app to open.
    pub fn take_drafts_to_show(&self) -> Vec<String> {
        std::mem::take(&mut *self.drafts_to_show.lock().unwrap())
    }

    /// Only the profile the person uses writes it, so `scritto-mcp` reaches that one.
    pub fn keep_mcp_key_file_at(&mut self, file: PathBuf) {
        self.mcp_key_file = Some(file);
    }

    /// For the app the person uses: whenever the MCP server is on, Claude Code
    /// and Codex, where installed, are connected to it without a terminal.
    pub fn connect_installed_claude_code_and_codex(&mut self) {
        self.connects_installed_apps = true;
    }

    /// Adds Scritto to the Claude app's MCP servers; the app picks it up once reopened.
    pub fn add_to_claude_app(&self) -> Result<()> {
        ai_app_setup::add_to_claude_app()
    }

    /// Adds Scritto to Codex's MCP servers, which its app, CLI and IDE extension share.
    pub fn add_to_codex(&self) -> Result<()> {
        ai_app_setup::add_to_codex()
    }

    pub fn read_claude_code_and_codex_screen(&self) -> Result<ClaudeCodeAndCodexScreen> {
        let on_since = *self.mcp_listening_since.lock().unwrap();
        ai_apps::read_claude_code_and_codex_screen(&self.screens(), on_since, &self.now())
    }

    pub fn set_ai_permission(&self, account_id: &str, permission: AiPermission, is_allowed: bool) -> Result<()> {
        ai_apps::set_permission(&self.changes(), account_id, permission, is_allowed)?;
        self.announce_change();
        Ok(())
    }

    pub fn set_same_ai_permissions_for_every_account(&self, is_on: bool) -> Result<()> {
        ai_apps::set_same_for_every_account(&self.changes(), is_on)?;
        self.announce_change();
        Ok(())
    }

    /// Deletes the draft, to-do or note an AI app made.
    pub fn undo_ai_activity(&self, activity_id: &str) -> Result<()> {
        let (made_kind, made_id) = ai_apps::mark_activity_undone(&self.changes(), activity_id, &self.now())?;
        match made_kind.as_str() {
            "draft" => self.discard_draft(&made_id),
            "todo" => self
                .perform_user_action(UserAction::DeleteTodo { todo_id: made_id })
                .map(drop),
            _ => self
                .perform_user_action(UserAction::DeleteNote { note_id: made_id })
                .map(drop),
        }
    }

    /// Stops the MCP server and forgets the apps; what they made stays.
    pub fn disconnect_ai_apps(&self) -> Result<()> {
        ai_apps::forget_apps(&self.changes())?;
        self.announce_change_by_person();
        Ok(())
    }

    /// Asks the app used last (Claude Code or Codex) to draft the reply in the background, when the
    /// person presses Draft reply. Gives the app's name, or None when no app may draft for this account
    /// or neither is installed. Finding them reads the login shell's PATH once.
    pub fn draft_reply_with_ai_app(&self, conversation_id: &str) -> Result<Option<String>> {
        let connection = self.screens();
        if !settings::is_on(&connection, "mcp")? {
            return Ok(None);
        }
        let account_id: String = connection.query_row(
            "SELECT account_id FROM messages WHERE conversation_id = ?1 LIMIT 1",
            rusqlite::params![conversation_id],
            |row| row.get(0),
        )?;
        let allows_it = ai_apps::account_allows(&connection, &account_id, AiPermission::Read)?
            && ai_apps::account_allows(&connection, &account_id, AiPermission::Draft)?;
        if !allows_it {
            return Ok(None);
        }
        // The app used last first, then the other: whichever is installed drafts it.
        let used_last = ai_apps::app_used_last(&connection)?.filter(|app| app == "Codex");
        let apps = match used_last {
            Some(_) => ["Codex", "Claude Code"],
            None => ["Claude Code", "Codex"],
        };
        let Some((app_name, mut command)) = apps
            .into_iter()
            .find_map(|app_name| Some((app_name, ai_apps::reply_draft_command(app_name, conversation_id)?)))
        else {
            return Ok(None);
        };
        std::thread::spawn(move || {
            let _ = command.status();
        });
        Ok(Some(app_name.to_owned()))
    }

    pub(crate) fn show_draft_to_the_person(&self, draft_id: &str) {
        self.drafts_to_show.lock().unwrap().push(draft_id.to_owned());
        self.announce_change();
    }

    /// Sends every email in the outbox, also those still waiting for Undo.
    pub async fn send_outbox_without_waiting(self: &Arc<Self>) -> Result<()> {
        let draft_ids = outbox::drafts_in_outbox(&self.screens())?;
        let scritto = Arc::clone(self);
        NETWORK_RUNTIME
            .spawn(async move { scritto.send_emails(draft_ids).await })
            .await?;
        Ok(())
    }

    /// Checks the password with the server before saving the account.
    pub async fn add_password_account(self: &Arc<Self>, new_account: NewPasswordAccount) -> Result<()> {
        let server = MailServer::for_new_account(&new_account)?;
        let checked_server = server.clone();
        let password = new_account.password.clone();
        NETWORK_RUNTIME
            .spawn(async move { check_password(&checked_server, password).await })
            .await??;
        let known = accounts::find_account(&self.changes(), &server.email_address, &server.provider)?;
        if let Some(account_id) = known {
            return self.sign_in_again_with_password(&account_id, &new_account.password).await;
        }
        let account_id = accounts::insert_account(&self.changes(), &server)?;
        self.secrets.save(&account_id, &new_account.password)?;
        self.announce_change();
        self.start_syncing_account(&account_id);
        Ok(())
    }

    /// Returns the address of the provider's sign-in page ("gmail", "outlook" or
    /// "google-calendar"), to open in the browser.
    pub async fn start_browser_sign_in(&self, provider: &str) -> Result<String> {
        self.start_sign_in_with(provider, None).await
    }

    async fn start_sign_in_with(&self, provider: &str, email_address: Option<String>) -> Result<String> {
        let Some(provider) = browser_sign_in::provider_named(provider) else {
            anyhow::bail!("{provider} doesn't sign in in the browser.");
        };
        let sign_in = NETWORK_RUNTIME
            .spawn(browser_sign_in::start_sign_in(provider, email_address))
            .await??;
        let sign_in_page = sign_in.sign_in_page.clone();
        *self.browser_sign_in.lock().unwrap() = Some(sign_in);
        Ok(sign_in_page)
    }

    /// Waits until the person has signed in in the browser, then adds the account.
    pub async fn finish_browser_sign_in(self: &Arc<Self>) -> Result<()> {
        let Some(sign_in) = self.browser_sign_in.lock().unwrap().take() else {
            anyhow::bail!("No sign-in was started.");
        };
        let provider = sign_in.provider;
        let account = NETWORK_RUNTIME
            .spawn(browser_sign_in::finish_sign_in(sign_in))
            .await??;
        if provider.provider == browser_sign_in::GOOGLE_CALENDAR.provider {
            let known = calendar_sync::find_calendar_account(&self.changes(), "google", &account.email_address)?;
            let account_id = match known {
                Some(account_id) => account_id,
                None => {
                    let server_address = calendar_sync::start_address("google", &account.email_address, "");
                    calendar_sync::insert_calendar_account(
                        &self.changes(),
                        "google",
                        &server_address,
                        &account.email_address,
                    )?
                }
            };
            self.secrets.save(&account_id, &account.refresh_token)?;
            return self.sync_calendar_account_once(&account_id).await;
        }
        // Signing in again to an account already here gives it the new token.
        let known = accounts::find_account(&self.changes(), &account.email_address, provider.provider)?;
        let account_id = match known {
            Some(account_id) => {
                accounts::bring_back_account(&self.changes(), &account_id)?;
                account_id
            }
            None => {
                let server = MailServer::signed_in_in_browser(provider, &account.email_address);
                accounts::insert_account(&self.changes(), &server)?
            }
        };
        self.secrets.save(&account_id, &account.refresh_token)?;
        self.announce_change_by_person();
        self.start_syncing_account(&account_id);
        Ok(())
    }

    /// Keeps every mail and calendar account in step with its server from now
    /// on, and announces when conversations come back from Later and when
    /// notifications are due.
    pub fn start_syncing(self: &Arc<Self>) -> Result<()> {
        self.syncing_accounts.lock().unwrap().get_or_insert_default();
        NETWORK_RUNTIME.spawn(Arc::clone(self).announce_timed_changes());
        NETWORK_RUNTIME.spawn(Arc::clone(self).keep_sending_outbox());
        NETWORK_RUNTIME.spawn(Arc::clone(self).keep_calendars_in_sync());
        NETWORK_RUNTIME.spawn(Arc::clone(self).keep_connections_in_sync());
        NETWORK_RUNTIME.spawn(Arc::clone(self).keep_mcp_server_running());
        NETWORK_RUNTIME.spawn(Arc::clone(self).keep_bundling_with_the_model());
        for account_id in accounts::accounts_to_sync(&self.screens())? {
            self.start_syncing_account(&account_id);
        }
        Ok(())
    }

    /// One sync pass for an account, without waiting for news afterwards.
    pub async fn sync_account_once(self: &Arc<Self>, account_id: &str) -> Result<()> {
        let scritto = Arc::clone(self);
        let account_id = account_id.to_owned();
        NETWORK_RUNTIME
            .spawn(async move {
                if let Some(client) = scritto.connect_to_jmap_server(&account_id).await? {
                    jmap_sync::sync_account(&scritto, &account_id, &client).await?;
                } else {
                    let mut session = scritto.sign_in_to_server(&account_id).await?;
                    let abilities = mail_sync::read_server_abilities(&mut session).await?;
                    mail_sync::sync_account(&scritto, &account_id, &mut session, &abilities).await?;
                    session.logout().await.ok();
                }
                accounts::record_sync_result(&scritto.changes(), &account_id, None)?;
                scritto.announce_change();
                anyhow::Ok(())
            })
            .await?
    }

    /// Adds an account for a test server on this computer, without checking it.
    pub fn add_test_account(
        &self,
        imap_port: u16,
        smtp_port: u16,
        email_address: &str,
        password: &str,
    ) -> Result<String> {
        let server = MailServer::for_new_account(&NewPasswordAccount {
            provider: "imap".to_owned(),
            email_address: email_address.to_owned(),
            password: password.to_owned(),
            imap_host: "127.0.0.1".to_owned(),
            imap_port,
            smtp_host: "127.0.0.1".to_owned(),
            smtp_port,
        })?;
        let account_id = accounts::insert_account(&self.changes(), &server)?;
        self.secrets.save(&account_id, password)?;
        Ok(account_id)
    }

    /// Adds an account for a JMAP test server on this computer, without checking it.
    pub fn add_test_jmap_account(&self, session_address: &str, email_address: &str, token: &str) -> Result<String> {
        let mut server = MailServer::for_new_account(&NewPasswordAccount {
            provider: "fastmail".to_owned(),
            email_address: email_address.to_owned(),
            password: token.to_owned(),
            imap_host: String::new(),
            imap_port: 0,
            smtp_host: String::new(),
            smtp_port: 0,
        })?;
        server.jmap_session_address = session_address.to_owned();
        let account_id = accounts::insert_account(&self.changes(), &server)?;
        self.secrets.save(&account_id, token)?;
        Ok(account_id)
    }

    /// For throwaway profiles: passwords are not saved in the keychain.
    pub fn keep_passwords_in_memory(&mut self) {
        self.secrets = Secrets::InMemory(Mutex::default());
    }

    fn start_syncing_account(self: &Arc<Self>, account_id: &str) {
        let mut syncing_accounts = self.syncing_accounts.lock().unwrap();
        let Some(syncing_accounts) = syncing_accounts.as_mut() else {
            return;
        };
        if syncing_accounts.insert(account_id.to_owned()) {
            NETWORK_RUNTIME.spawn(Arc::clone(self).keep_account_in_sync(account_id.to_owned()));
        }
    }

    /// Wakes up when a conversation comes back from Later or a notification is
    /// due, and looks again after every change.
    async fn announce_timed_changes(self: Arc<Self>) {
        loop {
            let seen_change = self.latest_change_number();
            let next_return: Option<i64> = self
                .screens()
                .query_row(
                    "SELECT min(later_until) FROM conversations WHERE later_until > unixepoch()",
                    [],
                    |row| row.get(0),
                )
                .unwrap_or(None);
            let next_notification = notifications::next_notification_at(&self.screens(), &self.now()).unwrap_or(None);
            let next_change = next_return.into_iter().chain(next_notification).min();
            let seconds_to_wait =
                next_change.map_or(3600, |next_change| next_change - self.now().timestamp().as_second());
            tokio::select! {
                _ = tokio::time::sleep(Duration::from_secs(seconds_to_wait.clamp(1, 3600) as u64)) => {
                    self.announce_change();
                }
                _ = self.wait_until_something_changes(seen_change) => {}
            }
        }
    }

    /// Syncs every few minutes, and soon after the person changed an event.
    async fn keep_calendars_in_sync(self: Arc<Self>) {
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            let account_ids = calendar_sync::calendar_accounts_to_sync(&self.screens()).unwrap_or_default();
            for account_id in account_ids {
                let _ = self.sync_calendar_account(&account_id).await;
            }
            let next_deletion = calendar_sync::next_deletion_to_send_at(&self.screens()).unwrap_or(None);
            let wait = next_deletion.map_or(SYNC_CALENDARS_EVERY, |next_deletion| {
                let seconds = (next_deletion - jiff::Timestamp::now().as_second()).clamp(1, 300);
                Duration::from_secs(seconds as u64)
            });
            tokio::select! {
                _ = tokio::time::sleep(wait) => {}
                _ = self.wait_for_user_change(seen_user_change) => {}
            }
        }
    }

    async fn keep_connections_in_sync(self: Arc<Self>) {
        loop {
            let connection_ids = connections::connection_ids(&self.screens()).unwrap_or_default();
            for connection_id in connection_ids {
                let _ = self.sync_connection(&connection_id).await;
            }
            tokio::time::sleep(SYNC_CONNECTIONS_EVERY).await;
        }
    }

    /// The outcome is kept on the account, where the Calendar page shows it.
    async fn sync_calendar_account(&self, account_id: &str) -> Result<()> {
        let (provider, _, user_name) = calendar_sync::read_calendar_account(&self.changes(), account_id)?;
        let sign_in = if provider == "google" {
            let token = self
                .fresh_access_token(&browser_sign_in::GOOGLE_CALENDAR, account_id)
                .await?;
            CalendarSignIn::AccessToken(token)
        } else {
            CalendarSignIn::Password {
                user_name,
                password: self.secrets.read(account_id)?,
            }
        };
        let time_zone = self.now().time_zone().clone();
        let result = calendar_sync::sync_calendar_account(self, account_id, &sign_in, &time_zone).await;
        let problem = result.as_ref().err().map(|error| error.to_string());
        calendar_sync::record_calendar_sync_result(&self.changes(), account_id, problem.as_deref())?;
        self.announce_change();
        result.map(|_| ())
    }

    /// Downloads the bundle model in the background as soon as Scritto is
    /// licensed, then reads the mail the headers didn't bundle, as it arrives.
    async fn keep_bundling_with_the_model(self: Arc<Self>) {
        let Some(model_address) = self.bundle_model_address.clone() else {
            return;
        };
        let folder = self.vault_folder.with_file_name("bundle-model");
        self.wait_until_licensed().await;
        self.show_bundle_model_status("Downloading in the background, 135 MB");
        while bundle_model::download_model(&model_address, &bundle_model::MODEL_FILES, &folder)
            .await
            .is_err()
        {
            self.show_bundle_model_status("Couldn't download yet, tries again in an hour");
            tokio::time::sleep(Duration::from_secs(3600)).await;
        }
        let Ok(Ok(model)) = tokio::task::spawn_blocking(move || bundle_model::BundleModel::load(&folder)).await else {
            self.show_bundle_model_status("Couldn't start; bundles go by the headers");
            return;
        };
        self.show_bundle_model_status("Ready, reads new mail on this computer");
        let model = Arc::new(model);
        loop {
            let seen_change = *self.change_number.borrow();
            let messages = bundle_model::messages_to_read(&self.screens()).unwrap_or_default();
            if messages.is_empty() {
                self.wait_until_something_changes(seen_change).await;
                continue;
            }
            let reading_model = Arc::clone(&model);
            let guesses = tokio::task::spawn_blocking(move || {
                messages
                    .into_iter()
                    .map(|(message_id, text)| (message_id, reading_model.guess_bundle(&text).ok().flatten()))
                    .collect::<Vec<_>>()
            })
            .await
            .unwrap_or_default();
            for (message_id, bundle) in guesses {
                let _ = bundle_model::keep_guess(&self.changes(), &message_id, bundle);
            }
            self.announce_change();
        }
    }

    async fn wait_until_licensed(&self) {
        loop {
            let seen_change = *self.change_number.borrow();
            if self.read_licence_screen().is_ok_and(|screen| screen.is_licensed) {
                return;
            }
            self.wait_until_something_changes(seen_change).await;
        }
    }

    fn show_bundle_model_status(&self, status: &'static str) {
        *self.bundle_model_status.lock().unwrap() = status;
        self.announce_change();
    }

    /// Listens while the person has the MCP server switched on.
    async fn keep_mcp_server_running(self: Arc<Self>) {
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            if self.mcp_server_is_on()
                && let Ok(listener) = tokio::net::TcpListener::bind(("127.0.0.1", mcp_server::MCP_PORT)).await
            {
                *self.mcp_listening_since.lock().unwrap() = Some(self.now().timestamp().as_second());
                self.write_mcp_key_file();
                if self.connects_installed_apps {
                    tokio::task::spawn_blocking(ai_app_setup::connect_installed_clis);
                }
                tokio::select! {
                    _ = mcp_server::serve(Arc::clone(&self), listener) => {}
                    _ = self.wait_until_mcp_server_is_switched_off() => {}
                }
                *self.mcp_listening_since.lock().unwrap() = None;
                if let Some(file) = &self.mcp_key_file {
                    let _ = fs::remove_file(file);
                }
                continue;
            }
            self.wait_for_user_change(seen_user_change).await;
        }
    }

    /// Readable by the person only, as it holds the key.
    fn write_mcp_key_file(&self) {
        let Some(file) = &self.mcp_key_file else {
            return;
        };
        let key = settings::read_text(&self.screens(), "mcp_key")
            .ok()
            .flatten()
            .unwrap_or_default();
        let contents = serde_json::json!({ "port": mcp_server::MCP_PORT, "key": key }).to_string();
        let written = file
            .parent()
            .map_or(Ok(()), fs::create_dir_all)
            .and_then(|_| fs::write(file, contents));
        #[cfg(unix)]
        if written.is_ok() {
            use std::os::unix::fs::PermissionsExt;
            let _ = fs::set_permissions(file, fs::Permissions::from_mode(0o600));
        }
    }

    fn mcp_server_is_on(&self) -> bool {
        settings::is_on(&self.screens(), "mcp").unwrap_or(false)
    }

    async fn wait_until_mcp_server_is_switched_off(&self) {
        while self.mcp_server_is_on() {
            let seen_user_change = *self.user_change_number.borrow();
            self.wait_for_user_change(seen_user_change).await;
        }
    }

    /// The outbox uses the real clock, also when screens pretend another time.
    async fn keep_sending_outbox(self: Arc<Self>) {
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            let due_draft_ids = outbox::drafts_due_to_send(&self.screens(), jiff::Timestamp::now());
            self.send_emails(due_draft_ids.unwrap_or_default()).await;
            let next_send_at = outbox::next_send_at(&self.screens()).unwrap_or(None);
            let seconds_to_wait =
                next_send_at.map_or(3600, |next_send_at| next_send_at - jiff::Timestamp::now().as_second());
            tokio::select! {
                _ = tokio::time::sleep(Duration::from_secs(seconds_to_wait.clamp(1, 3600) as u64)) => {}
                _ = self.wait_for_user_change(seen_user_change) => {}
            }
        }
    }

    /// A problem keeps the email as a draft, with the problem shown on Today.
    async fn send_emails(&self, draft_ids: Vec<String>) {
        for draft_id in draft_ids {
            if let Err(problem) = self.send_email(&draft_id).await {
                let _ = outbox::record_send_problem(&self.changes(), &draft_id, &problem.to_string());
            }
            self.announce_change();
        }
    }

    async fn send_email(&self, draft_id: &str) -> Result<()> {
        let email = outbox::build_email(&self.screens(), &self.vault_folder, draft_id, &ZonedDateTime::now())?;
        let server = accounts::read_mail_server(&self.screens(), &email.account_id)?;
        if let Some(client) = self.connect_to_jmap_server(&email.account_id).await? {
            jmap_sync::send_email(&client, &email.email).await?;
            outbox::keep_sent_email(&self.changes(), &self.vault_folder, &email, &ZonedDateTime::now())?;
            return Ok(());
        }
        let is_demo = server.provider == "demo";
        if !is_demo {
            let sign_in = self.sign_in_for(&email.account_id, &server.provider).await?;
            outbox::send_with_smtp(&server, sign_in, &email.email).await?;
        }
        outbox::keep_sent_email(&self.changes(), &self.vault_folder, &email, &ZonedDateTime::now())?;

        // A copy for the server's Sent folder: a failure only means it's missing there.
        let sent_folder = outbox::sent_folder_to_copy_to(&self.screens(), &email.account_id)?;
        if let Some(sent_folder) = sent_folder
            && let Ok(mut session) = self.sign_in_to_server(&email.account_id).await
        {
            let _ = session
                .append(&sent_folder, Some("(\\Seen)"), None, email.email.formatted())
                .await;
            session.logout().await.ok();
        }
        Ok(())
    }

    /// A connection that synced and then dropped (servers close idle ones,
    /// and Gmail and Outlook ones when the access token runs out) is opened
    /// again right away; a problem is shown only when that doesn't work.
    async fn keep_account_in_sync(self: Arc<Self>, account_id: String) {
        let mut wait_after_problem = Duration::from_secs(30);
        loop {
            let still_syncs = accounts::accounts_to_sync(&self.screens()).is_ok_and(|ids| ids.contains(&account_id));
            if !still_syncs {
                if let Some(syncing_accounts) = self.syncing_accounts.lock().unwrap().as_mut() {
                    syncing_accounts.remove(&account_id);
                }
                return;
            }
            let mut has_synced = false;
            let result = tokio::select! {
                result = self.sync_until_disconnected(&account_id, &mut has_synced) => result,
                // Paused, archived or removed: stop talking to the server now.
                _ = self.wait_until_not_synced(&account_id) => continue,
            };
            if has_synced {
                wait_after_problem = Duration::from_secs(30);
                tokio::time::sleep(Duration::from_secs(2)).await;
                continue;
            }
            let problem = match result {
                Ok(()) => "The server closed the connection.".to_owned(),
                Err(error) => error.to_string(),
            };
            let _ = accounts::record_sync_result(&self.changes(), &account_id, Some(&problem));
            self.announce_change();
            let seen_user_change = *self.user_change_number.borrow();
            tokio::select! {
                _ = tokio::time::sleep(wait_after_problem) => {}
                _ = self.wait_for_user_change(seen_user_change) => {}
            }
            wait_after_problem = (wait_after_problem * 2).min(Duration::from_secs(15 * 60));
        }
    }

    async fn sync_until_disconnected(&self, account_id: &str, has_synced: &mut bool) -> Result<()> {
        if let Some(client) = self.connect_to_jmap_server(account_id).await? {
            return self.sync_jmap_account_until_it_fails(account_id, &client, has_synced).await;
        }
        let mut session = self.sign_in_to_server(account_id).await?;
        let abilities = mail_sync::read_server_abilities(&mut session).await?;
        let can_idle = session.capabilities().await?.has_str("IDLE");
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            let syncing = self.syncing_now(account_id);
            mail_sync::sync_account(self, account_id, &mut session, &abilities).await?;
            drop(syncing);
            accounts::record_sync_result(&self.changes(), account_id, None)?;
            *has_synced = true;
            self.announce_change();

            if can_idle {
                session.select("INBOX").await?;
                let mut idle = session.idle();
                idle.init().await?;
                let (news_from_server, stop_waiting) = idle.wait_with_timeout(LONGEST_IDLE);
                tokio::select! {
                    result = news_from_server => { result?; }
                    _ = self.wait_for_user_change(seen_user_change) => { drop(stop_waiting); }
                }
                session = idle.done().await?;
            } else {
                tokio::select! {
                    _ = tokio::time::sleep(CHECK_WITHOUT_IDLE_EVERY) => {}
                    _ = self.wait_for_user_change(seen_user_change) => {}
                }
            }
        }
    }

    /// JMAP servers are asked for news every minute, and soon after the person changed something.
    async fn sync_jmap_account_until_it_fails(
        &self,
        account_id: &str,
        client: &JmapClient,
        has_synced: &mut bool,
    ) -> Result<()> {
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            let syncing = self.syncing_now(account_id);
            jmap_sync::sync_account(self, account_id, client).await?;
            drop(syncing);
            accounts::record_sync_result(&self.changes(), account_id, None)?;
            *has_synced = true;
            self.announce_change();
            tokio::select! {
                _ = tokio::time::sleep(SYNC_JMAP_ACCOUNTS_EVERY) => {}
                _ = self.wait_for_user_change(seen_user_change) => {}
            }
        }
    }

    /// None for accounts that sync over IMAP.
    async fn connect_to_jmap_server(&self, account_id: &str) -> Result<Option<JmapClient>> {
        let server = accounts::read_mail_server(&self.changes(), account_id)?;
        if server.jmap_session_address.is_empty() {
            return Ok(None);
        }
        let token = self.secrets.read(account_id)?;
        Ok(Some(JmapClient::connect(&server.jmap_session_address, &token).await?))
    }

    async fn sign_in_to_server(&self, account_id: &str) -> Result<ImapSession> {
        let server = accounts::read_mail_server(&self.changes(), account_id)?;
        let sign_in = self.sign_in_for(account_id, &server.provider).await?;
        imap_connection::connect_and_sign_in(&server, sign_in).await
    }

    /// The password, or a fresh access token for accounts that signed in in the browser.
    async fn sign_in_for(&self, account_id: &str, provider: &str) -> Result<SignIn> {
        Ok(match browser_sign_in::provider_named(provider) {
            Some(provider) => SignIn::AccessToken(self.fresh_access_token(provider, account_id).await?),
            None => SignIn::Password(self.secrets.read(account_id)?),
        })
    }

    /// Keeps the new refresh token when the provider hands one out.
    async fn fresh_access_token(
        &self,
        provider: &browser_sign_in::BrowserSignInProvider,
        account_id: &str,
    ) -> Result<String> {
        let refresh_token = self.secrets.read(account_id)?;
        let fresh = browser_sign_in::fresh_access_token(provider, &refresh_token).await?;
        if let Some(new_refresh_token) = &fresh.new_refresh_token {
            self.secrets.save(account_id, new_refresh_token)?;
        }
        Ok(fresh.access_token)
    }

    /// Returns once the person paused, archived or removed the account.
    async fn wait_until_not_synced(&self, account_id: &str) {
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            let still_syncs = accounts::accounts_to_sync(&self.screens()).is_ok_and(|ids| ids.iter().any(|id| id == account_id));
            if !still_syncs {
                return;
            }
            self.wait_for_user_change(seen_user_change).await;
        }
    }

    /// Marks the account as syncing until the returned guard goes away.
    fn syncing_now(&self, account_id: &str) -> SyncingNow<'_> {
        self.syncing_now.lock().unwrap().insert(account_id.to_owned());
        self.announce_change();
        SyncingNow {
            scritto: self,
            account_id: account_id.to_owned(),
        }
    }

    async fn wait_for_user_change(&self, seen_user_change: u32) {
        let mut user_changes = self.user_change_number.subscribe();
        let _ = user_changes.wait_for(|&number| number > seen_user_change).await;
    }

    pub fn latest_change_number(&self) -> u32 {
        *self.change_number.borrow()
    }

    /// Returns as soon as anything has changed after `seen_change_number`,
    /// with the new change number. Screens on display should be read again.
    pub async fn wait_until_something_changes(&self, seen_change_number: u32) -> u32 {
        let mut changes = self.change_number.subscribe();
        let new_change_number = changes
            .wait_for(|&change_number| change_number > seen_change_number)
            .await
            .map(|change_number| *change_number);
        new_change_number.unwrap_or(seen_change_number)
    }

    /// Makes every screen and the demo mailbox use this time instead of the
    /// clock, so tests and screenshots always look the same.
    pub fn pretend_the_time_is(&mut self, now: ZonedDateTime) {
        self.fixed_time = Some(now);
    }

    pub(crate) fn now(&self) -> ZonedDateTime {
        self.fixed_time.clone().unwrap_or_else(ZonedDateTime::now)
    }

    /// How many times the person asked for new mail, to compare with later.
    pub(crate) fn new_mail_requests(&self) -> u32 {
        self.new_mail_requests.load(Ordering::Relaxed)
    }

    pub(crate) fn announce_change(&self) {
        self.change_number.send_modify(|change_number| *change_number += 1);
    }

    /// Also wakes the sync loops, which send what the person changed.
    fn announce_change_by_person(&self) {
        self.user_change_number.send_modify(|number| *number += 1);
        self.announce_change();
    }

    pub(crate) fn screens(&self) -> MutexGuard<'_, Connection> {
        self.connection_for_screens
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner())
    }

    pub(crate) fn changes(&self) -> MutexGuard<'_, Connection> {
        self.connection_for_changes
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner())
    }
}

/// Signs in to the account's server with the password (or Fastmail API token) and out again.
async fn check_password(server: &MailServer, password: String) -> Result<()> {
    if !server.jmap_session_address.is_empty() {
        JmapClient::connect(&server.jmap_session_address, &password).await?;
        return Ok(());
    }
    let mut session = imap_connection::connect_and_sign_in(server, SignIn::Password(password)).await?;
    session.logout().await.ok();
    Ok(())
}

/// Shown in Creem as the computer the licence is used on.
fn computer_name() -> String {
    std::process::Command::new("hostname")
        .output()
        .ok()
        .map(|output| String::from_utf8_lossy(&output.stdout).trim().to_owned())
        .filter(|name| !name.is_empty())
        .unwrap_or_else(|| format!("{} computer", std::env::consts::OS))
}

/// While it lives, the sidebar shows its account as syncing.
struct SyncingNow<'a> {
    scritto: &'a Scritto,
    account_id: String,
}

impl Drop for SyncingNow<'_> {
    fn drop(&mut self) {
        self.scritto.syncing_now.lock().unwrap().remove(&self.account_id);
        self.scritto.announce_change();
    }
}

/// Opens the file as a double click in the file manager would.
fn open_with_default_app(path: &Path) -> Result<()> {
    #[cfg(target_os = "macos")]
    let mut command = std::process::Command::new("open");
    #[cfg(target_os = "windows")]
    let mut command = {
        let mut command = std::process::Command::new("cmd");
        command.args(["/C", "start", ""]);
        command
    };
    #[cfg(not(any(target_os = "macos", target_os = "windows")))]
    let mut command = std::process::Command::new("xdg-open");
    command.arg(path).spawn()?;
    Ok(())
}

/// Shows the file selected in the file manager (Finder), or its folder.
fn show_in_file_manager(path: &Path) -> Result<()> {
    #[cfg(target_os = "macos")]
    std::process::Command::new("open").arg("-R").arg(path).spawn()?;
    #[cfg(target_os = "windows")]
    std::process::Command::new("explorer").arg(format!("/select,{}", path.display())).spawn()?;
    #[cfg(not(any(target_os = "macos", target_os = "windows")))]
    std::process::Command::new("xdg-open")
        .arg(path.parent().unwrap_or(path))
        .spawn()?;
    Ok(())
}
