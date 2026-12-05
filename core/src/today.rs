use anyhow::Result;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::time_labels::{long_date_label, short_time_label};

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodayScreen {
    pub date_title: String,
    pub summary: String,
    pub needs_you: Vec<TodaySection>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodaySection {
    pub title: String,
    pub rows: Vec<TodayRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodayRow {
    pub conversation_id: String,
    pub title: String,
    pub detail: String,
    pub time_label: String,
}

const MOST_ROWS_PER_SECTION: u32 = 20;

pub fn read_today_screen(connection: &Connection, now: &ZonedDateTime) -> Result<TodayScreen> {
    let one_week_ago = now.checked_sub(7.days())?.timestamp().as_second();
    let mut statement = connection.prepare(
        "SELECT conversation_id, sender_name, subject, max(received_at) AS latest_received_at FROM messages
         WHERE mailbox = 'inbox' AND NOT is_read AND received_at >= ?1
         GROUP BY conversation_id
         ORDER BY latest_received_at DESC LIMIT ?2",
    )?;
    let new_to_read = statement
        .query_map(params![one_week_ago, MOST_ROWS_PER_SECTION], |row| {
            Ok(TodayRow {
                conversation_id: row.get(0)?,
                title: row.get(1)?,
                detail: row.get(2)?,
                time_label: short_time_label(row.get(3)?, now),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;

    let needs_you: Vec<TodaySection> = [("To read", new_to_read)]
        .into_iter()
        .filter(|(_, rows)| !rows.is_empty())
        .map(|(title, rows)| TodaySection {
            title: title.to_owned(),
            rows,
        })
        .collect();

    let things_count: usize = needs_you.iter().map(|section| section.rows.len()).sum();
    let summary = match things_count {
        0 => "Nothing needs you right now".to_owned(),
        1 => "1 thing needs you".to_owned(),
        count => format!("{count} things need you"),
    };

    Ok(TodayScreen {
        date_title: long_date_label(now),
        summary,
        needs_you,
    })
}
