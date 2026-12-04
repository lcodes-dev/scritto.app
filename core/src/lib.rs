mod database;
mod demo_mailbox;
mod html_mail;
mod inbox;
mod mail_store;
mod message;
mod sidebar;
mod time_labels;
mod today;
mod user_actions;

use std::fs;
use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard};

use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::Connection;
use tokio::sync::watch;

pub use inbox::{InboxFilters, InboxRow, InboxScreen};
pub use message::MessageScreen;
pub use sidebar::SidebarScreen;
pub use today::{TodayRow, TodayScreen, TodaySection};
pub use user_actions::{ActionResult, UserAction};

/// The whole app behind the screens: one per profile folder.
pub struct Scritto {
    vault_folder: PathBuf,
    connection_for_screens: Mutex<Connection>,
    connection_for_changes: Mutex<Connection>,
    change_number: watch::Sender<u32>,
    fixed_time: Option<ZonedDateTime>,
}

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
            change_number: watch::Sender::new(0),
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

    pub fn read_message_screen(&self, message_id: &str) -> Result<Option<MessageScreen>> {
        message::read_message_screen(&self.screens(), &self.vault_folder, message_id, &self.now())
    }

    pub fn perform_user_action(&self, action: UserAction) -> Result<ActionResult> {
        let result = user_actions::perform_user_action(&mut self.changes(), action)?;
        self.announce_change();
        Ok(result)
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

    fn announce_change(&self) {
        self.change_number.send_modify(|change_number| *change_number += 1);
    }

    fn screens(&self) -> MutexGuard<'_, Connection> {
        self.connection_for_screens
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner())
    }

    fn changes(&self) -> MutexGuard<'_, Connection> {
        self.connection_for_changes
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner())
    }
}
