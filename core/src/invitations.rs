//! Calendar invitations that come by email (a text/calendar part). Today shows
//! them under Coming up with + Add until a calendar has the event.

use anyhow::{Result, bail};
use jiff::tz::TimeZone;
use mail_parser::Message;
use rusqlite::{Connection, OptionalExtension, params};
use ulid::Ulid;

use crate::events::insert_event_from_invitation;
use crate::icalendar::{events_in, parse};

/// An SQL condition on an invitation called `invitations`.
pub const NOT_IN_A_CALENDAR_YET: &str = "
    invitations.uid NOT IN (SELECT uid FROM events WHERE deleted_at IS NULL)
    AND (SELECT mailbox FROM messages WHERE id = invitations.message_id) != 'trash'";

pub fn save_invitations(connection: &Connection, message_id: &str, parsed: &Message) -> Result<()> {
    for part in parsed.parts().filter(|part| part.is_content_type("text", "calendar")) {
        let Some(calendar) = parse(&String::from_utf8_lossy(&part.decoded())) else {
            continue;
        };
        for event in events_in(&calendar, &TimeZone::system()) {
            if event.uid.is_empty() || event.is_changed_repeat {
                continue;
            }
            connection.execute(
                "INSERT INTO invitations (id, message_id, uid, title, starts_at, ends_at, is_all_day, location)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)",
                params![
                    Ulid::generate().to_string(),
                    message_id,
                    event.uid,
                    event.title,
                    event.starts_at,
                    event.ends_at,
                    event.is_all_day,
                    event.location
                ],
            )?;
        }
    }
    Ok(())
}

/// Puts the invited event in the calendar new events go to. Returns the event's id.
pub fn add_invitation_to_calendar(connection: &Connection, invitation_id: &str) -> Result<String> {
    let invitation = connection
        .query_row(
            "SELECT message_id, uid, title, starts_at, ends_at, is_all_day, location FROM invitations WHERE id = ?1",
            params![invitation_id],
            |row| {
                Ok(EventFromInvitation {
                    message_id: row.get(0)?,
                    uid: row.get(1)?,
                    title: row.get(2)?,
                    starts_at: row.get(3)?,
                    ends_at: row.get(4)?,
                    is_all_day: row.get(5)?,
                    location: row.get(6)?,
                })
            },
        )
        .optional()?;
    let Some(invitation) = invitation else {
        bail!("This invitation is gone.");
    };
    insert_event_from_invitation(connection, &invitation)
}

pub struct EventFromInvitation {
    pub message_id: String,
    pub uid: String,
    pub title: String,
    pub starts_at: i64,
    pub ends_at: i64,
    pub is_all_day: bool,
    pub location: String,
}

/// Ignore: the meeting is no longer offered, in Calendar or on Today.
pub fn ignore_invitation(connection: &Connection, invitation_id: &str) -> Result<()> {
    connection.execute("DELETE FROM invitations WHERE id = ?1", params![invitation_id])?;
    Ok(())
}
