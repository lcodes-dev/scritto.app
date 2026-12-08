//! Keeping calendars on CalDAV servers in step: changes made in Scritto are
//! sent first, then calendars whose version changed are read again. When the
//! same event was changed on both sides, the server's version wins.

use std::collections::HashSet;

use anyhow::Result;
use jiff::Timestamp;
use jiff::tz::TimeZone;
use rusqlite::{Connection, OptionalExtension, params};
use serde::Deserialize;
use ts_rs::TS;
use ulid::Ulid;

use crate::Scritto;
use crate::caldav::{self, CalendarSignIn, RemoteCalendar, RemoteEvent, UploadResult};
use crate::icalendar::{self, EventToWrite};
use crate::outbox::SECONDS_TO_UNDO_SEND;
use crate::todos::unused_colour;

/// Events are read from a year back to two years ahead.
const DAYS_BACK: i64 = 366;
const DAYS_AHEAD: i64 = 2 * 366;

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewCalendarAccount {
    /// "icloud", "fastmail" or "caldav"
    pub provider: String,
    pub user_name: String,
    pub password: String,
    /// Only for "caldav": the server's address.
    pub server_address: String,
}

/// Where the account's calendars are found.
pub fn start_address(provider: &str, user_name: &str, typed_address: &str) -> String {
    match provider {
        "google" => format!("https://apidata.googleusercontent.com/caldav/v2/{user_name}/user"),
        "icloud" => "https://caldav.icloud.com/".to_owned(),
        "fastmail" => "https://caldav.fastmail.com/".to_owned(),
        _ if typed_address.contains("://") => typed_address.trim().to_owned(),
        _ => format!("https://{}", typed_address.trim()),
    }
}

/// The calendar account already in Scritto for this provider and user name.
pub fn find_calendar_account(connection: &Connection, provider: &str, user_name: &str) -> Result<Option<String>> {
    Ok(connection
        .query_row(
            "SELECT id FROM calendar_accounts WHERE provider = ?1 AND user_name = ?2 COLLATE NOCASE",
            params![provider, user_name],
            |row| row.get(0),
        )
        .optional()?)
}

pub fn insert_calendar_account(
    connection: &Connection,
    provider: &str,
    server_address: &str,
    user_name: &str,
) -> Result<String> {
    let account_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO calendar_accounts (id, provider, server_address, user_name, created_at)
         VALUES (?1, ?2, ?3, ?4, unixepoch())",
        params![account_id, provider, server_address, user_name],
    )?;
    Ok(account_id)
}

/// The account's provider, server address and user name.
pub fn read_calendar_account(connection: &Connection, account_id: &str) -> Result<(String, String, String)> {
    Ok(connection.query_row(
        "SELECT provider, server_address, user_name FROM calendar_accounts WHERE id = ?1",
        params![account_id],
        |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?)),
    )?)
}

pub fn calendar_accounts_to_sync(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare("SELECT id FROM calendar_accounts ORDER BY created_at")?;
    let account_ids = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(account_ids)
}

pub fn record_calendar_sync_result(connection: &Connection, account_id: &str, problem: Option<&str>) -> Result<()> {
    connection.execute(
        "UPDATE calendar_accounts SET sync_problem = ?2 WHERE id = ?1",
        params![account_id, problem],
    )?;
    Ok(())
}

/// One sync pass. Returns whether anything changed.
pub async fn sync_calendar_account(
    scritto: &Scritto,
    account_id: &str,
    sign_in: &CalendarSignIn,
    time_zone: &TimeZone,
) -> Result<bool> {
    let server_address = read_calendar_account(&scritto.changes(), account_id)?.1;
    let uploaded_anything = upload_changes(scritto, account_id, sign_in).await?;

    let remote_calendars = caldav::find_calendars(&server_address, sign_in).await?;
    let calendars_to_read = save_remote_calendars(&scritto.changes(), account_id, &remote_calendars)?;
    let now = Timestamp::now().as_second();
    for (calendar_id, calendar) in &calendars_to_read {
        let events = caldav::read_events(
            &calendar.address,
            sign_in,
            now - DAYS_BACK * 86_400,
            now + DAYS_AHEAD * 86_400,
        )
        .await?;
        save_remote_events(&scritto.changes(), calendar_id, &events, time_zone)?;
        scritto.changes().execute(
            "UPDATE calendars SET remote_version = ?2 WHERE id = ?1",
            params![calendar_id, calendar.version],
        )?;
    }
    Ok(uploaded_anything || !calendars_to_read.is_empty())
}

/// Adds new calendars, updates the others and removes those gone from the
/// server. Returns the calendars whose events changed.
fn save_remote_calendars(
    connection: &Connection,
    account_id: &str,
    remote_calendars: &[RemoteCalendar],
) -> Result<Vec<(String, RemoteCalendar)>> {
    let mut calendars_to_read = Vec::new();
    for remote in remote_calendars {
        let existing: Option<(String, String)> = connection
            .query_row(
                "SELECT id, remote_version FROM calendars WHERE calendar_account_id = ?1 AND remote_address = ?2",
                params![account_id, remote.address],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )
            .optional()?;
        let calendar_id = match existing {
            Some((calendar_id, version)) => {
                connection.execute(
                    "UPDATE calendars SET name = ?2, is_read_only = ?3 WHERE id = ?1",
                    params![calendar_id, remote.name, remote.is_read_only],
                )?;
                if version == remote.version && !version.is_empty() {
                    continue;
                }
                calendar_id
            }
            None => {
                let calendar_id = Ulid::generate().to_string();
                let colour = match &remote.colour {
                    Some(colour) => colour.clone(),
                    None => unused_colour(connection, "calendars")?,
                };
                connection.execute(
                    "INSERT INTO calendars (id, calendar_account_id, name, colour, remote_address, is_read_only,
                                            created_at)
                     VALUES (?1, ?2, ?3, ?4, ?5, ?6, unixepoch())",
                    params![
                        calendar_id,
                        account_id,
                        remote.name,
                        colour,
                        remote.address,
                        remote.is_read_only
                    ],
                )?;
                calendar_id
            }
        };
        calendars_to_read.push((calendar_id, remote.clone()));
    }

    let mut statement =
        connection.prepare("SELECT id, remote_address FROM calendars WHERE calendar_account_id = ?1")?;
    let local_calendars = statement
        .query_map(params![account_id], |row| Ok((row.get(0)?, row.get(1)?)))?
        .collect::<rusqlite::Result<Vec<(String, String)>>>()?;
    for (calendar_id, address) in local_calendars {
        if !remote_calendars.iter().any(|remote| remote.address == address) {
            connection.execute("DELETE FROM calendars WHERE id = ?1", params![calendar_id])?;
        }
    }
    Ok(calendars_to_read)
}

/// Replaces the events that changed on the server and removes those gone from
/// it, except events changed in Scritto that are still waiting to be sent.
pub fn save_remote_events(
    connection: &Connection,
    calendar_id: &str,
    remote_events: &[RemoteEvent],
    time_zone: &TimeZone,
) -> Result<()> {
    let transaction = connection.unchecked_transaction()?;
    for remote in remote_events {
        let (local_etag, waits_for_upload): (Option<String>, Option<bool>) = transaction.query_row(
            "SELECT max(remote_etag), max(needs_upload) FROM events WHERE calendar_id = ?1 AND remote_address = ?2",
            params![calendar_id, remote.address],
            |row| Ok((row.get(0)?, row.get(1)?)),
        )?;
        let is_unchanged = !remote.etag.is_empty() && local_etag.as_deref() == Some(remote.etag.as_str());
        if is_unchanged || waits_for_upload == Some(true) {
            continue;
        }
        let Some(calendar_object) = icalendar::parse(&remote.ical_text) else {
            continue;
        };
        // Links to emails and to-dos stay with the event's uid.
        let mut statement = transaction.prepare(
            "SELECT uid, from_message_id, todo_id FROM events WHERE calendar_id = ?1 AND remote_address = ?2",
        )?;
        let links = statement
            .query_map(params![calendar_id, remote.address], |row| {
                Ok((row.get(0)?, row.get(1)?, row.get(2)?))
            })?
            .collect::<rusqlite::Result<Vec<(String, Option<String>, Option<String>)>>>()?;
        transaction.execute(
            "DELETE FROM events WHERE calendar_id = ?1 AND remote_address = ?2",
            params![calendar_id, remote.address],
        )?;
        for event in icalendar::events_in(&calendar_object, time_zone) {
            let (from_message_id, todo_id) = links
                .iter()
                .find(|(uid, ..)| *uid == event.uid)
                .map(|(_, from_message_id, todo_id)| (from_message_id.clone(), todo_id.clone()))
                .unwrap_or_default();
            let skipped_starts: Vec<String> = event.skipped_starts.iter().map(i64::to_string).collect();
            transaction.execute(
                "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, time_zone, location,
                                     notes, repeat_rule, repeats_until, skipped_starts, is_changed_repeat,
                                     alert_minutes_before, from_message_id, todo_id, remote_address, remote_etag,
                                     ical_text, updated_at)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17, ?18, ?19, ?20,
                         unixepoch())",
                params![
                    Ulid::generate().to_string(),
                    calendar_id,
                    event.uid,
                    event.title,
                    event.starts_at,
                    event.ends_at,
                    event.is_all_day,
                    event.time_zone,
                    event.location,
                    event.notes,
                    event.repeat_rule,
                    event.repeats_until,
                    skipped_starts.join(" "),
                    event.is_changed_repeat,
                    event.alert_minutes_before,
                    from_message_id,
                    todo_id,
                    remote.address,
                    remote.etag,
                    remote.ical_text
                ],
            )?;
        }
    }

    let on_the_server: HashSet<&str> = remote_events.iter().map(|remote| remote.address.as_str()).collect();
    let mut statement = transaction.prepare(
        "SELECT DISTINCT remote_address FROM events
         WHERE calendar_id = ?1 AND remote_address IS NOT NULL AND needs_upload = 0",
    )?;
    let local_addresses = statement
        .query_map(params![calendar_id], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    drop(statement);
    for address in local_addresses {
        if !on_the_server.contains(address.as_str()) {
            transaction.execute(
                "DELETE FROM events WHERE calendar_id = ?1 AND remote_address = ?2",
                params![calendar_id, address],
            )?;
        }
    }
    transaction.commit()?;
    Ok(())
}

struct EventToUpload {
    event_id: String,
    calendar_address: String,
    remote_address: Option<String>,
    etag: Option<String>,
    ical_text: String,
    is_deleted: bool,
    updated_at: i64,
    event: EventToWrite,
}

/// Sends events changed, added or deleted in Scritto. Returns whether there were any.
async fn upload_changes(scritto: &Scritto, account_id: &str, sign_in: &CalendarSignIn) -> Result<bool> {
    let events_to_upload = read_events_to_upload(&scritto.changes(), account_id)?;
    let uploaded_anything = !events_to_upload.is_empty();
    for upload in events_to_upload {
        if upload.is_deleted {
            if let Some(address) = &upload.remote_address {
                caldav::delete_event(address, upload.etag.as_deref(), sign_in).await?;
            }
            scritto
                .changes()
                .execute("DELETE FROM events WHERE id = ?1", params![upload.event_id])?;
            continue;
        }
        let address = match &upload.remote_address {
            Some(address) => address.clone(),
            None => caldav::new_event_address(&upload.calendar_address, &upload.event.uid)?,
        };
        let existing = (!upload.ical_text.is_empty()).then_some(upload.ical_text.as_str());
        let ical_text = icalendar::calendar_text_for(&upload.event, existing, Timestamp::now());
        let etag = upload.remote_address.as_ref().and(upload.etag.as_deref());
        match caldav::upload_event(&address, &ical_text, etag, sign_in).await? {
            UploadResult::Saved(new_etag) => {
                scritto.changes().execute(
                    "UPDATE events SET remote_address = ?2, remote_etag = ?3, ical_text = ?4, needs_upload = 0
                     WHERE id = ?1 AND updated_at = ?5",
                    params![upload.event_id, address, new_etag, ical_text, upload.updated_at],
                )?;
            }
            UploadResult::ChangedOnTheServer => {
                scritto.changes().execute(
                    "UPDATE events SET needs_upload = 0, remote_etag = NULL WHERE id = ?1",
                    params![upload.event_id],
                )?;
            }
        }
    }
    Ok(uploaded_anything)
}

/// Deleted events wait until they can't be undone any more.
fn read_events_to_upload(connection: &Connection, account_id: &str) -> Result<Vec<EventToUpload>> {
    let mut statement = connection.prepare(
        "SELECT events.id, calendars.remote_address, events.remote_address, events.remote_etag, events.ical_text,
                events.deleted_at IS NOT NULL, events.updated_at, events.uid, events.title, events.starts_at,
                events.ends_at, events.is_all_day, events.location, events.notes, events.alert_minutes_before
         FROM events JOIN calendars ON calendars.id = events.calendar_id
         WHERE calendars.calendar_account_id = ?1 AND events.needs_upload
           AND coalesce(events.deleted_at, 0) <= ?2",
    )?;
    let events = statement
        .query_map(
            params![account_id, Timestamp::now().as_second() - SECONDS_TO_UNDO_SEND],
            |row| {
                Ok(EventToUpload {
                    event_id: row.get(0)?,
                    calendar_address: row.get(1)?,
                    remote_address: row.get(2)?,
                    etag: row.get(3)?,
                    ical_text: row.get(4)?,
                    is_deleted: row.get(5)?,
                    updated_at: row.get(6)?,
                    event: EventToWrite {
                        uid: row.get(7)?,
                        title: row.get(8)?,
                        starts_at: row.get(9)?,
                        ends_at: row.get(10)?,
                        is_all_day: row.get(11)?,
                        location: row.get(12)?,
                        notes: row.get(13)?,
                        alert_minutes_before: row.get(14)?,
                    },
                })
            },
        )?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(events)
}

/// When the next deleted event can't be undone any more and should be sent.
pub fn next_deletion_to_send_at(connection: &Connection) -> Result<Option<i64>> {
    Ok(connection.query_row(
        "SELECT min(deleted_at) + ?1 FROM events WHERE needs_upload AND deleted_at IS NOT NULL",
        params![SECONDS_TO_UNDO_SEND],
        |row| row.get(0),
    )?)
}
