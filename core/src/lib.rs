mod accounts;
mod conversation;
mod database;
mod demo_mailbox;
mod google_sign_in;
mod html_mail;
mod imap_connection;
mod inbox;
mod mail_store;
mod mail_sync;
mod remote_images;
mod secrets;
mod sidebar;
mod time_labels;
mod today;
mod user_actions;

use std::collections::HashMap;
use std::fs;
use std::path::{Path, PathBuf};
use std::sync::{Arc, LazyLock, Mutex, MutexGuard};
use std::time::Duration;

use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::Connection;
use tokio::runtime::Runtime;
use tokio::sync::watch;

use accounts::MailServer;
use google_sign_in::GoogleSignInInProgress;
use imap_connection::{ImapSession, SignIn};
use secrets::Secrets;

pub use accounts::NewPasswordAccount;
pub use conversation::{ConversationMessage, ConversationScreen, ShownMessage};
pub use inbox::{InboxFilters, InboxRow, InboxScreen};
pub use sidebar::{SidebarAccount, SidebarScreen};
pub use today::{TodayRow, TodayScreen, TodaySection};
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
    google_sign_in: Mutex<Option<GoogleSignInInProgress>>,
    syncing_accounts: Mutex<Option<HashMap<String, tokio::task::AbortHandle>>>,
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

impl Scritto {
    pub fn open(profile_folder: &Path) -> Result<Scritto> {
        fs::create_dir_all(profile_folder)?;
        let database_file = profile_folder.join("scritto.sqlite");
        let mut connection_for_changes = database::open_database(&database_file)?;
        database::bring_schema_up_to_date(&mut connection_for_changes)?;
        Ok(Scritto {
            vault_folder: profile_folder.join("messages"),
            connection_for_screens: Mutex::new(database::open_database(&database_file)?),
            connection_for_changes: Mutex::new(connection_for_changes),
            secrets: Secrets::Keychain,
            change_number: watch::Sender::new(0),
            user_change_number: watch::Sender::new(0),
            google_sign_in: Mutex::new(None),
            syncing_accounts: Mutex::new(None),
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
        sidebar::read_sidebar_screen(&self.screens(), &self.now())
    }

    pub fn read_today_screen(&self) -> Result<TodayScreen> {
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

    pub fn read_conversation_screen(
        &self,
        conversation_id: &str,
        shown_message_id: Option<&str>,
    ) -> Result<Option<ConversationScreen>> {
        conversation::read_conversation_screen(
            &self.screens(),
            &self.vault_folder,
            conversation_id,
            shown_message_id,
            &self.now(),
        )
    }

    /// The message's HTML with the images from other websites put in.
    pub async fn read_message_body_with_images(self: &Arc<Self>, message_id: &str) -> Result<String> {
        let safe_html = conversation::read_safe_body_html(&self.screens(), &self.vault_folder, message_id)?;
        let with_images =
            NETWORK_RUNTIME.spawn(async move { remote_images::put_remote_images_in_html(&safe_html).await });
        Ok(with_images.await?)
    }

    pub fn perform_user_action(&self, action: UserAction) -> Result<ActionResult> {
        if let UserAction::RemoveAccount { account_id } = &action {
            self.stop_syncing(account_id);
            self.secrets.forget(account_id);
        }
        let result = user_actions::perform_user_action(&mut self.changes(), action)?;
        self.user_change_number.send_modify(|number| *number += 1);
        self.announce_change();
        Ok(result)
    }

    /// Checks the password with the server before saving the account.
    pub async fn add_password_account(self: &Arc<Self>, new_account: NewPasswordAccount) -> Result<()> {
        let server = MailServer::for_new_account(&new_account)?;
        let password = new_account.password.clone();
        let checked_server = server.clone();
        NETWORK_RUNTIME
            .spawn(async move {
                let mut session =
                    imap_connection::connect_and_sign_in(&checked_server, SignIn::Password(password)).await?;
                session.logout().await.ok();
                anyhow::Ok(())
            })
            .await??;
        let account_id = accounts::insert_account(&self.changes(), &server)?;
        self.secrets.save(&account_id, &new_account.password)?;
        self.announce_change();
        self.start_syncing_account(&account_id);
        Ok(())
    }

    /// Returns the address of Google's sign-in page, to open in the browser.
    pub async fn start_google_sign_in(&self) -> Result<String> {
        let sign_in = NETWORK_RUNTIME.spawn(google_sign_in::start_google_sign_in()).await??;
        let sign_in_page = sign_in.sign_in_page.clone();
        *self.google_sign_in.lock().unwrap() = Some(sign_in);
        Ok(sign_in_page)
    }

    /// Waits until the person has signed in in the browser, then adds the account.
    pub async fn finish_google_sign_in(self: &Arc<Self>) -> Result<()> {
        let Some(sign_in) = self.google_sign_in.lock().unwrap().take() else {
            anyhow::bail!("No Google sign-in was started.");
        };
        let google_account = NETWORK_RUNTIME
            .spawn(google_sign_in::finish_google_sign_in(sign_in))
            .await??;
        let account_id = accounts::insert_account(&self.changes(), &MailServer::gmail(&google_account.email_address))?;
        self.secrets.save(&account_id, &google_account.refresh_token)?;
        self.announce_change();
        self.start_syncing_account(&account_id);
        Ok(())
    }

    /// Keeps every account in step with its server from now on.
    pub fn start_syncing(self: &Arc<Self>) -> Result<()> {
        self.syncing_accounts.lock().unwrap().get_or_insert_default();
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
                let mut session = scritto.sign_in_to_server(&account_id).await?;
                let abilities = mail_sync::read_server_abilities(&mut session).await?;
                mail_sync::sync_account(&scritto, &account_id, &mut session, &abilities).await?;
                session.logout().await.ok();
                accounts::record_sync_result(&scritto.changes(), &account_id, None)?;
                scritto.announce_change();
                anyhow::Ok(())
            })
            .await?
    }

    /// Adds an account for a test server on this computer, without checking it.
    pub fn add_test_account(&self, imap_port: u16, email_address: &str, password: &str) -> Result<String> {
        let server = MailServer::for_new_account(&NewPasswordAccount {
            provider: "imap".to_owned(),
            email_address: email_address.to_owned(),
            password: password.to_owned(),
            imap_host: "127.0.0.1".to_owned(),
            imap_port,
        })?;
        let account_id = accounts::insert_account(&self.changes(), &server)?;
        self.secrets.save(&account_id, password)?;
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
        if syncing_accounts.contains_key(account_id) {
            return;
        }
        let task = NETWORK_RUNTIME.spawn(Arc::clone(self).keep_account_in_sync(account_id.to_owned()));
        syncing_accounts.insert(account_id.to_owned(), task.abort_handle());
    }

    fn stop_syncing(&self, account_id: &str) {
        if let Some(syncing_accounts) = self.syncing_accounts.lock().unwrap().as_mut()
            && let Some(task) = syncing_accounts.remove(account_id)
        {
            task.abort();
        }
    }

    async fn keep_account_in_sync(self: Arc<Self>, account_id: String) {
        let mut wait_after_problem = Duration::from_secs(30);
        loop {
            let problem = match self.sync_until_disconnected(&account_id).await {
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

    async fn sync_until_disconnected(&self, account_id: &str) -> Result<()> {
        let mut session = self.sign_in_to_server(account_id).await?;
        let abilities = mail_sync::read_server_abilities(&mut session).await?;
        let can_idle = session.capabilities().await?.has_str("IDLE");
        loop {
            let seen_user_change = *self.user_change_number.borrow();
            mail_sync::sync_account(self, account_id, &mut session, &abilities).await?;
            accounts::record_sync_result(&self.changes(), account_id, None)?;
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

    async fn sign_in_to_server(&self, account_id: &str) -> Result<ImapSession> {
        let server = accounts::read_mail_server(&self.changes(), account_id)?;
        let secret = self.secrets.read(account_id)?;
        let sign_in = if server.provider == "gmail" {
            SignIn::GoogleAccessToken(google_sign_in::fresh_access_token(&secret).await?)
        } else {
            SignIn::Password(secret)
        };
        imap_connection::connect_and_sign_in(&server, sign_in).await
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

    fn now(&self) -> ZonedDateTime {
        self.fixed_time.clone().unwrap_or_else(ZonedDateTime::now)
    }

    pub(crate) fn announce_change(&self) {
        self.change_number.send_modify(|change_number| *change_number += 1);
    }

    fn screens(&self) -> MutexGuard<'_, Connection> {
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
