//! Calendars and their events as the Calendar page, Today and the event panel
//! show them. Events of calendars on a server are changed here first and
//! marked for upload; the calendar sync sends them.

use anyhow::{Result, bail};
use jiff::civil::{Date, Time};
use jiff::tz::TimeZone;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::icalendar::{all_day_date, all_day_seconds};
use crate::reminders::{ReminderRow, read_open_reminders};
use crate::repeats::{RepeatingEvent, repeat_label, starts_between};
use crate::time_labels::{day_label, local_time};
use crate::todos::{SourceEmail, read_source_email, unused_colour};

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct CalendarView {
    /// "week" or "month"
    pub kind: String,
    /// Any day in the week or month, as 2026-12-03.
    pub day: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct CalendarScreen {
    /// "30 Nov – 6 Dec 2026" or "December 2026"
    pub title: String,
    pub previous_day: String,
    pub next_day: String,
    pub today: String,
    pub days: Vec<CalendarDay>,
    pub mini_month: MiniMonth,
    pub calendars: Vec<CalendarChoice>,
    pub calendar_accounts: Vec<CalendarAccountRow>,
    pub reminders: Vec<ReminderRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct CalendarDay {
    pub day: String,
    /// "Thu"
    pub weekday_label: String,
    /// "3"
    pub number_label: String,
    pub is_today: bool,
    pub is_past: bool,
    /// False for the days of the next or previous month in the month view.
    pub is_in_month: bool,
    pub all_day_events: Vec<ShownEvent>,
    pub timed_events: Vec<ShownEvent>,
    pub todos: Vec<DayTodo>,
    pub reminders: Vec<DayReminder>,
    /// Minutes since midnight now, on today only: where the red line goes.
    pub now_minute: Option<u32>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ShownEvent {
    pub event_id: String,
    pub title: String,
    /// "15:00–15:45"
    pub time_label: String,
    pub location: String,
    pub colour: String,
    /// Minutes since midnight of the day where the block starts and ends.
    pub top_minute: u32,
    pub bottom_minute: u32,
    /// Overlapping events sit side by side: this one's column, of `lane_count`.
    pub lane: u32,
    pub lane_count: u32,
    pub is_from_email: bool,
    pub repeats: bool,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DayTodo {
    pub todo_id: String,
    pub title: String,
    pub colour: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DayReminder {
    pub reminder_id: String,
    pub title: String,
    pub time_label: String,
    pub minute: u32,
    pub conversation_id: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct MiniMonth {
    /// "December 2026"
    pub title: String,
    /// Empty places before the 1st, as weeks start on Monday.
    pub leading_blanks: u32,
    pub days: Vec<MiniDay>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct MiniDay {
    pub day: String,
    pub number_label: String,
    pub is_today: bool,
    pub is_in_view: bool,
    pub has_events: bool,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct CalendarChoice {
    pub calendar_id: String,
    pub name: String,
    /// The account it comes from, or "On this computer".
    pub detail: String,
    pub colour: String,
    pub is_shown: bool,
    pub is_read_only: bool,
    pub is_on_this_computer: bool,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct CalendarAccountRow {
    pub calendar_account_id: String,
    pub user_name: String,
    pub sync_problem: Option<String>,
}

/// An event as the event panel shows and edits it.
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct EventDetail {
    pub event_id: String,
    pub calendar_id: String,
    pub calendar_name: String,
    pub colour: String,
    pub title: String,
    pub day: String,
    pub day_label: String,
    /// "15:00"
    pub starts: String,
    pub ends: String,
    pub is_all_day: bool,
    pub location: String,
    pub notes: String,
    #[ts(type = "number | null")]
    pub alert_minutes_before: Option<i64>,
    pub repeat_label: String,
    /// Read-only calendars and repeating events are changed in the app they come from.
    pub can_be_changed: bool,
    pub source_email: Option<SourceEmail>,
    pub todo: Option<EventTodo>,
    pub calendars: Vec<CalendarChoice>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct EventTodo {
    pub todo_id: String,
    pub title: String,
    pub is_done: bool,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct EventChanges {
    pub calendar_id: String,
    pub title: String,
    pub day: String,
    pub starts: String,
    pub ends: String,
    pub is_all_day: bool,
    pub location: String,
    pub notes: String,
    #[ts(type = "number | null")]
    pub alert_minutes_before: Option<i64>,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewEvent {
    pub title: String,
    pub day: String,
    /// "15:00", or empty for an all-day event.
    pub starts: String,
    pub from_message_id: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ComingUpEvent {
    pub event_id: String,
    /// "15:00" or "All day"
    pub time_label: String,
    /// "Today", "Sat"
    pub day_label: String,
    pub title: String,
    pub detail: String,
    pub colour: String,
}

/// One time an event happens: the event's row with this time's start and end.
#[derive(Debug, Clone)]
pub struct Occurrence {
    pub event_id: String,
    pub title: String,
    pub location: String,
    pub colour: String,
    pub starts_at: i64,
    pub ends_at: i64,
    pub is_all_day: bool,
    pub repeats: bool,
    pub is_from_email: bool,
    pub alert_minutes_before: Option<i64>,
}

pub fn read_calendar_screen(
    connection: &Connection,
    view: &CalendarView,
    now: &ZonedDateTime,
) -> Result<CalendarScreen> {
    let today = now.date();
    let chosen_day: Date = view.day.parse().unwrap_or(today);
    let is_month = view.kind == "month";
    let first_of_month = chosen_day.first_of_month();
    let (first_day, last_day, previous_day, next_day, title) = if is_month {
        let first_day = monday_of(first_of_month);
        let last_day = monday_of(first_of_month.last_of_month()).checked_add(6.days())?;
        (
            first_day,
            last_day,
            first_of_month.checked_sub(1.month())?,
            first_of_month.checked_add(1.month())?,
            first_of_month.strftime("%B %Y").to_string(),
        )
    } else {
        let monday = monday_of(chosen_day);
        let sunday = monday.checked_add(6.days())?;
        let title = if monday.month() == sunday.month() {
            format!("{} – {}", monday.day(), sunday.strftime("%-d %b %Y"))
        } else {
            format!("{} – {}", monday.strftime("%-d %b"), sunday.strftime("%-d %b %Y"))
        };
        (
            monday,
            sunday,
            monday.checked_sub(7.days())?,
            monday.checked_add(7.days())?,
            title,
        )
    };

    let zone = now.time_zone();
    let from = day_start(first_day, zone);
    let until = day_start(last_day.checked_add(1.day())?, zone);
    let occurrences = read_occurrences(connection, from, until, now)?;
    let open_todos = read_dated_todos(connection)?;
    let reminders = read_open_reminders(connection, now)?;

    let mut days = Vec::new();
    let mut day = first_day;
    while day <= last_day {
        let start = day_start(day, zone);
        let end = day_start(day.checked_add(1.day())?, zone);
        let mut all_day_events = Vec::new();
        let mut timed_events = Vec::new();
        for occurrence in &occurrences {
            if occurrence.is_all_day {
                let first = all_day_date(occurrence.starts_at);
                let after_last = all_day_date(occurrence.ends_at);
                if first <= day && (day < after_last || first == after_last && first == day) {
                    all_day_events.push(shown_event(occurrence, 0, 0, now));
                }
            } else if occurrence.starts_at < end && (occurrence.ends_at > start || occurrence.starts_at >= start) {
                let top_minute = ((occurrence.starts_at.max(start) - start) / 60) as u32;
                let bottom_minute = ((occurrence.ends_at.min(end) - start) / 60) as u32;
                timed_events.push(shown_event(occurrence, top_minute, bottom_minute.max(top_minute), now));
            }
        }
        put_overlapping_events_side_by_side(&mut timed_events);
        let day_text = day.to_string();
        days.push(CalendarDay {
            weekday_label: day.strftime("%a").to_string(),
            number_label: day.day().to_string(),
            is_today: day == today,
            is_past: day < today,
            is_in_month: !is_month || day.month() == first_of_month.month(),
            all_day_events,
            timed_events,
            todos: open_todos
                .iter()
                .filter(|(due_on, _)| *due_on == day_text)
                .map(|(_, todo)| todo.clone())
                .collect(),
            reminders: reminders
                .iter()
                .filter_map(|reminder| {
                    let moment = local_time(reminder.remind_at, now);
                    (moment.date() == day).then(|| DayReminder {
                        reminder_id: reminder.reminder_id.clone(),
                        title: reminder.title.clone(),
                        time_label: moment.strftime("%H:%M").to_string(),
                        minute: (moment.hour() as u32) * 60 + moment.minute() as u32,
                        conversation_id: reminder.conversation_id.clone(),
                    })
                })
                .collect(),
            now_minute: (day == today).then(|| (now.hour() as u32) * 60 + now.minute() as u32),
            day: day_text,
        });
        day = day.checked_add(1.day())?;
    }

    Ok(CalendarScreen {
        title,
        previous_day: previous_day.to_string(),
        next_day: next_day.to_string(),
        today: today.to_string(),
        mini_month: read_mini_month(connection, chosen_day, first_day, last_day, now)?,
        days,
        calendars: read_calendar_choices(connection)?,
        calendar_accounts: read_calendar_accounts(connection)?,
        reminders,
    })
}

fn monday_of(day: Date) -> Date {
    day.checked_sub((day.weekday().to_monday_zero_offset() as i64).days())
        .unwrap_or(day)
}

fn day_start(day: Date, zone: &TimeZone) -> i64 {
    day.to_zoned_datetime(zone.clone())
        .map(|start| start.timestamp().as_second())
        .unwrap_or_default()
}

fn shown_event(occurrence: &Occurrence, top_minute: u32, bottom_minute: u32, now: &ZonedDateTime) -> ShownEvent {
    ShownEvent {
        event_id: occurrence.event_id.clone(),
        title: occurrence.title.clone(),
        time_label: if occurrence.is_all_day {
            "All day".to_owned()
        } else {
            format!(
                "{}–{}",
                local_time(occurrence.starts_at, now).strftime("%H:%M"),
                local_time(occurrence.ends_at, now).strftime("%H:%M")
            )
        },
        location: occurrence.location.clone(),
        colour: occurrence.colour.clone(),
        top_minute,
        bottom_minute,
        lane: 0,
        lane_count: 1,
        is_from_email: occurrence.is_from_email,
        repeats: occurrence.repeats,
    }
}

/// Events that overlap share the day's width: each gets the first free column
/// of its group of overlapping events.
fn put_overlapping_events_side_by_side(events: &mut [ShownEvent]) {
    events.sort_by_key(|event| (event.top_minute, std::cmp::Reverse(event.bottom_minute)));
    let mut group_start = 0;
    let mut group_end_minute = 0;
    let mut lane_ends: Vec<u32> = Vec::new();
    for index in 0..events.len() {
        let event_top = events[index].top_minute;
        if index > 0 && event_top >= group_end_minute {
            let lane_count = lane_ends.len() as u32;
            events[group_start..index]
                .iter_mut()
                .for_each(|event| event.lane_count = lane_count);
            group_start = index;
            lane_ends.clear();
        }
        let bottom = events[index].bottom_minute.max(event_top + 20);
        let lane = match lane_ends.iter().position(|end| *end <= event_top) {
            Some(free_lane) => {
                lane_ends[free_lane] = bottom;
                free_lane
            }
            None => {
                lane_ends.push(bottom);
                lane_ends.len() - 1
            }
        };
        events[index].lane = lane as u32;
        group_end_minute = if index == group_start {
            bottom
        } else {
            group_end_minute.max(bottom)
        };
    }
    let lane_count = lane_ends.len().max(1) as u32;
    events[group_start..]
        .iter_mut()
        .for_each(|event| event.lane_count = lane_count);
}

/// Every time an event of a shown calendar happens from `from` to `until`.
pub fn read_occurrences(
    connection: &Connection,
    from: i64,
    until: i64,
    now: &ZonedDateTime,
) -> Result<Vec<Occurrence>> {
    let mut statement = connection.prepare(
        "SELECT events.id, events.title, events.location, calendars.colour, events.starts_at, events.ends_at,
                events.is_all_day, events.time_zone, events.repeat_rule, events.skipped_starts,
                events.from_message_id IS NOT NULL, events.alert_minutes_before
         FROM events JOIN calendars ON calendars.id = events.calendar_id
         WHERE calendars.is_shown AND events.deleted_at IS NULL AND events.starts_at < ?2
           AND (events.ends_at > ?1 OR events.repeat_rule != '' AND coalesce(events.repeats_until, ?1) >= ?1
                OR events.starts_at >= ?1)
         ORDER BY events.starts_at",
    )?;
    let mut occurrences = Vec::new();
    let rows = statement.query_map(params![from, until], |row| {
        Ok((
            Occurrence {
                event_id: row.get(0)?,
                title: row.get(1)?,
                location: row.get(2)?,
                colour: row.get(3)?,
                starts_at: row.get(4)?,
                ends_at: row.get(5)?,
                is_all_day: row.get(6)?,
                repeats: false,
                is_from_email: row.get(10)?,
                alert_minutes_before: row.get(11)?,
            },
            row.get::<_, String>(7)?,
            row.get::<_, String>(8)?,
            row.get::<_, String>(9)?,
        ))
    })?;
    for row in rows {
        let (event, time_zone, repeat_rule, skipped_starts) = row?;
        if repeat_rule.is_empty() {
            occurrences.push(event);
            continue;
        }
        let zone = TimeZone::get(&time_zone).unwrap_or_else(|_| now.time_zone().clone());
        let skipped_starts: Vec<i64> = skipped_starts
            .split_whitespace()
            .filter_map(|start| start.parse().ok())
            .collect();
        let length = event.ends_at - event.starts_at;
        let repeating = RepeatingEvent {
            starts_at: event.starts_at,
            is_all_day: event.is_all_day,
            time_zone: &zone,
            repeat_rule: &repeat_rule,
            skipped_starts: &skipped_starts,
        };
        for start in starts_between(&repeating, from - length.max(0), until) {
            occurrences.push(Occurrence {
                starts_at: start,
                ends_at: start + length,
                repeats: true,
                ..event.clone()
            });
        }
    }
    occurrences.sort_by_key(|occurrence| occurrence.starts_at);
    Ok(occurrences)
}

fn read_dated_todos(connection: &Connection) -> Result<Vec<(String, DayTodo)>> {
    let mut statement = connection.prepare(
        "SELECT todos.due_on, todos.id, todos.title, coalesce(todo_lists.colour, '#9aa0aa')
         FROM todos LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
         WHERE todos.due_on IS NOT NULL AND todos.done_at IS NULL AND todos.deleted_at IS NULL
         ORDER BY todos.created_at",
    )?;
    let todos = statement
        .query_map([], |row| {
            Ok((
                row.get(0)?,
                DayTodo {
                    todo_id: row.get(1)?,
                    title: row.get(2)?,
                    colour: row.get(3)?,
                },
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(todos)
}

fn read_mini_month(
    connection: &Connection,
    chosen_day: Date,
    first_day_in_view: Date,
    last_day_in_view: Date,
    now: &ZonedDateTime,
) -> Result<MiniMonth> {
    let first_of_month = chosen_day.first_of_month();
    let zone = now.time_zone();
    let from = day_start(first_of_month, zone);
    let until = day_start(first_of_month.last_of_month().checked_add(1.day())?, zone);
    let occurrences = read_occurrences(connection, from, until, now)?;
    let days = (1..=first_of_month.days_in_month())
        .filter_map(|number| first_of_month.with().day(number).build().ok())
        .map(|day| {
            let start = day_start(day, zone);
            let end = start + 86_400;
            MiniDay {
                day: day.to_string(),
                number_label: day.day().to_string(),
                is_today: day == now.date(),
                is_in_view: day >= first_day_in_view && day <= last_day_in_view,
                has_events: occurrences.iter().any(|occurrence| {
                    if occurrence.is_all_day {
                        all_day_date(occurrence.starts_at) <= day && day < all_day_date(occurrence.ends_at)
                    } else {
                        occurrence.starts_at < end && occurrence.ends_at > start
                    }
                }),
            }
        })
        .collect();
    Ok(MiniMonth {
        title: first_of_month.strftime("%B %Y").to_string(),
        leading_blanks: first_of_month.weekday().to_monday_zero_offset() as u32,
        days,
    })
}

pub fn read_calendar_choices(connection: &Connection) -> Result<Vec<CalendarChoice>> {
    let mut statement = connection.prepare(
        "SELECT calendars.id, calendars.name, coalesce(calendar_accounts.user_name, ''), calendars.colour,
                calendars.is_shown, calendars.is_read_only, calendars.calendar_account_id IS NULL
         FROM calendars LEFT JOIN calendar_accounts ON calendar_accounts.id = calendars.calendar_account_id
         ORDER BY calendars.is_read_only, calendars.created_at, calendars.name",
    )?;
    let calendars = statement
        .query_map([], |row| {
            let is_on_this_computer: bool = row.get(6)?;
            let account: String = row.get(2)?;
            Ok(CalendarChoice {
                calendar_id: row.get(0)?,
                name: row.get(1)?,
                detail: if is_on_this_computer {
                    "On this computer".to_owned()
                } else {
                    account
                },
                colour: row.get(3)?,
                is_shown: row.get(4)?,
                is_read_only: row.get(5)?,
                is_on_this_computer,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(calendars)
}

fn read_calendar_accounts(connection: &Connection) -> Result<Vec<CalendarAccountRow>> {
    let mut statement =
        connection.prepare("SELECT id, user_name, sync_problem FROM calendar_accounts ORDER BY created_at")?;
    let accounts = statement
        .query_map([], |row| {
            Ok(CalendarAccountRow {
                calendar_account_id: row.get(0)?,
                user_name: row.get(1)?,
                sync_problem: row.get(2)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(accounts)
}

/// The next few events from now on, for Today.
pub fn read_coming_up(connection: &Connection, now: &ZonedDateTime, most: usize) -> Result<Vec<ComingUpEvent>> {
    let now_seconds = now.timestamp().as_second();
    let today_start = day_start(now.date(), now.time_zone());
    let occurrences = read_occurrences(connection, today_start, now_seconds + 14 * 86_400, now)?;
    let coming_up = occurrences
        .into_iter()
        .filter(|occurrence| {
            if occurrence.is_all_day {
                all_day_date(occurrence.ends_at) > now.date()
            } else {
                occurrence.ends_at > now_seconds
            }
        })
        .take(most)
        .map(|occurrence| {
            let day = if occurrence.is_all_day {
                all_day_date(occurrence.starts_at).max(now.date())
            } else {
                local_time(occurrence.starts_at, now).date()
            };
            let mut details = Vec::new();
            if !occurrence.location.is_empty() {
                details.push(occurrence.location.clone());
            }
            if occurrence.is_from_email {
                details.push("from an email".to_owned());
            }
            ComingUpEvent {
                event_id: occurrence.event_id,
                time_label: if occurrence.is_all_day {
                    "All day".to_owned()
                } else {
                    local_time(occurrence.starts_at, now).strftime("%H:%M").to_string()
                },
                day_label: day_label(day, now.date()),
                title: occurrence.title,
                detail: details.join(" · "),
                colour: occurrence.colour,
            }
        })
        .collect();
    Ok(coming_up)
}

pub fn read_event_detail(connection: &Connection, event_id: &str, now: &ZonedDateTime) -> Result<Option<EventDetail>> {
    let event = connection
        .query_row(
            "SELECT events.calendar_id, calendars.name, calendars.colour, events.title, events.starts_at,
                    events.ends_at, events.is_all_day, events.location, events.notes, events.alert_minutes_before,
                    events.repeat_rule, events.is_changed_repeat, calendars.is_read_only, events.from_message_id,
                    events.todo_id
             FROM events JOIN calendars ON calendars.id = events.calendar_id
             WHERE events.id = ?1 AND events.deleted_at IS NULL",
            params![event_id],
            |row| {
                let starts_at: i64 = row.get(4)?;
                let ends_at: i64 = row.get(5)?;
                let is_all_day: bool = row.get(6)?;
                let repeat_rule: String = row.get(10)?;
                let is_changed_repeat: bool = row.get(11)?;
                let is_read_only: bool = row.get(12)?;
                let day = if is_all_day {
                    all_day_date(starts_at)
                } else {
                    local_time(starts_at, now).date()
                };
                Ok((
                    EventDetail {
                        event_id: event_id.to_owned(),
                        calendar_id: row.get(0)?,
                        calendar_name: row.get(1)?,
                        colour: row.get(2)?,
                        title: row.get(3)?,
                        day: day.to_string(),
                        day_label: day_label(day, now.date()),
                        starts: local_time(starts_at, now).strftime("%H:%M").to_string(),
                        ends: local_time(ends_at, now).strftime("%H:%M").to_string(),
                        is_all_day,
                        location: row.get(7)?,
                        notes: row.get(8)?,
                        alert_minutes_before: row.get(9)?,
                        repeat_label: if is_changed_repeat {
                            "Changed on this day only".to_owned()
                        } else {
                            repeat_label(&repeat_rule)
                        },
                        can_be_changed: !is_read_only && repeat_rule.is_empty() && !is_changed_repeat,
                        source_email: None,
                        todo: None,
                        calendars: Vec::new(),
                    },
                    row.get::<_, Option<String>>(13)?,
                    row.get::<_, Option<String>>(14)?,
                ))
            },
        )
        .optional()?;
    let Some((mut detail, from_message_id, todo_id)) = event else {
        return Ok(None);
    };
    if let Some(message_id) = from_message_id {
        detail.source_email = read_source_email(connection, &message_id, now)?;
    }
    if let Some(todo_id) = todo_id {
        detail.todo = connection
            .query_row(
                "SELECT title, done_at IS NOT NULL FROM todos WHERE id = ?1 AND deleted_at IS NULL",
                params![todo_id],
                |row| {
                    Ok(EventTodo {
                        todo_id: todo_id.clone(),
                        title: row.get(0)?,
                        is_done: row.get(1)?,
                    })
                },
            )
            .optional()?;
    }
    detail.calendars = read_calendar_choices(connection)?
        .into_iter()
        .filter(|calendar| !calendar.is_read_only)
        .collect();
    Ok(Some(detail))
}

/// Adds an event to the first calendar that can take one (made on this
/// computer when there is none yet) and returns its id.
pub fn add_event(connection: &Connection, new_event: &NewEvent, now: &ZonedDateTime) -> Result<String> {
    let day: Date = new_event.day.parse()?;
    let is_all_day = new_event.starts.is_empty();
    let (starts_at, ends_at) = if is_all_day {
        (all_day_seconds(day), all_day_seconds(day.checked_add(1.day())?))
    } else {
        let starts_at = local_moment(day, &new_event.starts, now)?;
        (starts_at, starts_at + 3_600)
    };
    let calendar_id = calendar_for_new_events(connection)?;
    insert_event(
        connection,
        &calendar_id,
        &new_event.title,
        starts_at,
        ends_at,
        is_all_day,
        new_event.from_message_id.as_deref(),
        None,
    )
}

/// Puts an hour for the to-do in the calendar: on its day at 9:00, or today
/// at the next full hour.
pub fn block_time_for_todo(connection: &Connection, todo_id: &str, now: &ZonedDateTime) -> Result<String> {
    let (title, due_on): (String, Option<String>) = connection.query_row(
        "SELECT title, due_on FROM todos WHERE id = ?1",
        params![todo_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;
    let day: Date = due_on.and_then(|day| day.parse().ok()).unwrap_or(now.date());
    let hour = if day == now.date() { (now.hour() + 1).min(23) } else { 9 };
    let start = local_moment(day, &format!("{hour:02}:00"), now)?;
    let calendar_id = calendar_for_new_events(connection)?;
    insert_event(
        connection,
        &calendar_id,
        &title,
        start,
        start + 3_600,
        false,
        None,
        Some(todo_id),
    )
}

#[allow(clippy::too_many_arguments)]
fn insert_event(
    connection: &Connection,
    calendar_id: &str,
    title: &str,
    starts_at: i64,
    ends_at: i64,
    is_all_day: bool,
    from_message_id: Option<&str>,
    todo_id: Option<&str>,
) -> Result<String> {
    let event_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, from_message_id, todo_id,
                             needs_upload, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
                 (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2), unixepoch())",
        params![
            event_id,
            calendar_id,
            format!("{}@scritto.app", event_id.to_lowercase()),
            title.trim(),
            starts_at,
            ends_at,
            is_all_day,
            from_message_id,
            todo_id
        ],
    )?;
    Ok(event_id)
}

fn calendar_for_new_events(connection: &Connection) -> Result<String> {
    let writable: Option<String> = connection
        .query_row(
            "SELECT id FROM calendars WHERE NOT is_read_only ORDER BY created_at LIMIT 1",
            [],
            |row| row.get(0),
        )
        .optional()?;
    match writable {
        Some(calendar_id) => Ok(calendar_id),
        None => add_calendar_on_this_computer(connection, "Calendar", None),
    }
}

/// `starts` and `ends` are local times; an end before the start is on the next day.
pub fn save_event(connection: &Connection, event_id: &str, changes: &EventChanges, now: &ZonedDateTime) -> Result<()> {
    let (old_calendar_id, old_length): (String, i64) = connection.query_row(
        "SELECT calendar_id, ends_at - starts_at FROM events WHERE id = ?1",
        params![event_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;
    let day: Date = changes.day.parse()?;
    let (starts_at, ends_at) = if changes.is_all_day {
        let starts_at = all_day_seconds(day);
        let days = (old_length / 86_400).max(1);
        (starts_at, starts_at + days * 86_400)
    } else {
        let starts_at = local_moment(day, &changes.starts, now)?;
        let mut ends_at = local_moment(day, &changes.ends, now)?;
        if ends_at <= starts_at {
            ends_at += 86_400;
        }
        (starts_at, ends_at)
    };

    if changes.calendar_id != old_calendar_id {
        leave_a_deletion_for_the_old_calendar(connection, event_id)?;
    }
    connection.execute(
        "UPDATE events SET calendar_id = ?2, title = ?3, starts_at = ?4, ends_at = ?5, is_all_day = ?6,
                           time_zone = '', location = ?7, notes = ?8, alert_minutes_before = ?9,
                           needs_upload = (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2),
                           updated_at = unixepoch()
         WHERE id = ?1",
        params![
            event_id,
            changes.calendar_id,
            changes.title.trim(),
            starts_at,
            ends_at,
            changes.is_all_day,
            changes.location.trim(),
            changes.notes,
            changes.alert_minutes_before
        ],
    )?;
    Ok(())
}

/// An event moved to another calendar is removed from the server it was on,
/// and added to the new calendar's as a new event.
fn leave_a_deletion_for_the_old_calendar(connection: &Connection, event_id: &str) -> Result<()> {
    connection.execute(
        "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, remote_address, remote_etag,
                             needs_upload, deleted_at, updated_at)
         SELECT ?2, calendar_id, uid, title, starts_at, ends_at, remote_address, remote_etag, 1, 0, unixepoch()
         FROM events WHERE id = ?1 AND remote_address IS NOT NULL",
        params![event_id, Ulid::generate().to_string()],
    )?;
    connection.execute(
        "UPDATE events SET remote_address = NULL, remote_etag = NULL, ical_text = '' WHERE id = ?1",
        params![event_id],
    )?;
    Ok(())
}

fn local_moment(day: Date, time_text: &str, now: &ZonedDateTime) -> Result<i64> {
    let Ok(time) = Time::strptime("%H:%M", time_text) else {
        bail!("{time_text} isn't a time like 15:30.");
    };
    Ok(day
        .to_datetime(time)
        .to_zoned_datetime(now.time_zone().clone())?
        .timestamp()
        .as_second())
}

/// Returns the new calendar's id.
pub fn add_calendar_on_this_computer(connection: &Connection, name: &str, colour: Option<&str>) -> Result<String> {
    let colour = match colour {
        Some(colour) => colour.to_owned(),
        None => unused_colour(connection, "calendars")?,
    };
    let calendar_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO calendars (id, name, colour, created_at) VALUES (?1, ?2, ?3, unixepoch())",
        params![calendar_id, name.trim(), colour],
    )?;
    Ok(calendar_id)
}

pub fn show_calendar(connection: &Connection, calendar_id: &str, is_shown: bool) -> Result<()> {
    connection.execute(
        "UPDATE calendars SET is_shown = ?2 WHERE id = ?1",
        params![calendar_id, is_shown],
    )?;
    Ok(())
}

/// Only calendars on this computer are removed; the others go with their account.
pub fn remove_calendar_on_this_computer(connection: &Connection, calendar_id: &str) -> Result<()> {
    connection.execute(
        "DELETE FROM calendars WHERE id = ?1 AND calendar_account_id IS NULL",
        params![calendar_id],
    )?;
    Ok(())
}

pub fn remove_calendar_account(connection: &Connection, calendar_account_id: &str) -> Result<()> {
    connection.execute(
        "DELETE FROM calendar_accounts WHERE id = ?1",
        params![calendar_account_id],
    )?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::database;

    fn thursday_morning() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
    }

    fn seconds(text: &str) -> i64 {
        text.parse::<ZonedDateTime>().unwrap().timestamp().as_second()
    }

    fn new_database() -> Connection {
        let mut connection = Connection::open_in_memory().unwrap();
        database::bring_schema_up_to_date(&mut connection).unwrap();
        connection
    }

    fn add(connection: &Connection, title: &str, day: &str, starts: &str) -> String {
        let new_event = NewEvent {
            title: title.to_owned(),
            day: day.to_owned(),
            starts: starts.to_owned(),
            from_message_id: None,
        };
        add_event(connection, &new_event, &thursday_morning()).unwrap()
    }

    fn week(connection: &Connection) -> CalendarScreen {
        let view = CalendarView {
            kind: "week".to_owned(),
            day: "2026-12-03".to_owned(),
        };
        read_calendar_screen(connection, &view, &thursday_morning()).unwrap()
    }

    #[test]
    fn the_week_shows_events_on_their_days_from_monday() {
        let connection = new_database();
        add(&connection, "Call with Kiko", "2026-12-03", "15:00");
        add(&connection, "Immacolata", "2026-12-08", "");
        add(&connection, "Lunch with parents", "2026-12-06", "12:30");

        let screen = week(&connection);
        assert_eq!(screen.title, "30 Nov – 6 Dec 2026");
        assert_eq!(screen.days.len(), 7);
        assert_eq!(screen.days[0].weekday_label, "Mon");
        let thursday = &screen.days[3];
        assert!(thursday.is_today);
        assert_eq!(thursday.now_minute, Some(10 * 60 + 15));
        assert_eq!(thursday.timed_events[0].title, "Call with Kiko");
        assert_eq!(thursday.timed_events[0].time_label, "15:00–16:00");
        assert_eq!(thursday.timed_events[0].top_minute, 15 * 60);
        assert_eq!(screen.days[6].timed_events[0].title, "Lunch with parents");
        assert!(screen.days.iter().all(|day| day.all_day_events.is_empty()));
        assert_eq!(screen.calendars[0].name, "Calendar");
        assert_eq!(screen.calendars[0].detail, "On this computer");
    }

    #[test]
    fn overlapping_events_sit_side_by_side() {
        let connection = new_database();
        add(&connection, "Design review", "2026-12-03", "09:00");
        add(&connection, "Call", "2026-12-03", "09:30");
        add(&connection, "Lunch", "2026-12-03", "12:30");
        let thursday = &week(&connection).days[3];
        let lanes: Vec<(&str, u32, u32)> = thursday
            .timed_events
            .iter()
            .map(|event| (event.title.as_str(), event.lane, event.lane_count))
            .collect();
        assert_eq!(lanes, [("Design review", 0, 2), ("Call", 1, 2), ("Lunch", 0, 1)]);
    }

    #[test]
    fn repeating_events_show_every_time_in_the_view() {
        let connection = new_database();
        let gym = add(&connection, "Gym", "2026-11-30", "19:00");
        connection
            .execute(
                "UPDATE events SET repeat_rule = 'FREQ=WEEKLY;BYDAY=MO,TH', time_zone = 'Europe/Rome' WHERE id = ?1",
                params![gym],
            )
            .unwrap();
        let screen = week(&connection);
        let gym_days: Vec<&str> = screen
            .days
            .iter()
            .filter(|day| !day.timed_events.is_empty())
            .map(|day| day.weekday_label.as_str())
            .collect();
        assert_eq!(gym_days, ["Mon", "Thu"]);
        let detail = read_event_detail(&connection, &gym, &thursday_morning())
            .unwrap()
            .unwrap();
        assert_eq!(detail.repeat_label, "Every week on Mon and Thu");
        assert!(!detail.can_be_changed);
    }

    #[test]
    fn saving_an_event_moves_it_and_keeps_all_day_days() {
        let connection = new_database();
        let call = add(&connection, "Call with Kiko", "2026-12-03", "15:00");
        let detail = read_event_detail(&connection, &call, &thursday_morning())
            .unwrap()
            .unwrap();
        save_event(
            &connection,
            &call,
            &EventChanges {
                calendar_id: detail.calendar_id.clone(),
                title: "Call with Kiko, phase 2".to_owned(),
                day: "2026-12-04".to_owned(),
                starts: "23:30".to_owned(),
                ends: "00:15".to_owned(),
                is_all_day: false,
                location: "Google Meet".to_owned(),
                notes: String::new(),
                alert_minutes_before: Some(10),
            },
            &thursday_morning(),
        )
        .unwrap();
        let (starts_at, ends_at): (i64, i64) = connection
            .query_row(
                "SELECT starts_at, ends_at FROM events WHERE id = ?1",
                params![call],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )
            .unwrap();
        assert_eq!(starts_at, seconds("2026-12-04T23:30:00[Europe/Rome]"));
        assert_eq!(ends_at, seconds("2026-12-05T00:15:00[Europe/Rome]"));
        let detail = read_event_detail(&connection, &call, &thursday_morning())
            .unwrap()
            .unwrap();
        assert_eq!(detail.day_label, "Tomorrow");
        assert_eq!(detail.alert_minutes_before, Some(10));
    }

    #[test]
    fn coming_up_lists_the_next_events_from_now() {
        let connection = new_database();
        add(&connection, "Breakfast", "2026-12-03", "08:00");
        add(&connection, "Call with Kiko", "2026-12-03", "15:00");
        add(&connection, "Immacolata", "2026-12-08", "");
        let coming_up = read_coming_up(&connection, &thursday_morning(), 4).unwrap();
        let labels: Vec<(&str, &str, &str)> = coming_up
            .iter()
            .map(|event| {
                (
                    event.title.as_str(),
                    event.day_label.as_str(),
                    event.time_label.as_str(),
                )
            })
            .collect();
        assert_eq!(
            labels,
            [("Call with Kiko", "Today", "15:00"), ("Immacolata", "Tue", "All day")]
        );
    }

    #[test]
    fn block_time_puts_the_todo_in_the_calendar_at_the_next_hour() {
        let connection = new_database();
        connection
            .execute(
                "INSERT INTO todos (id, title, due_on, created_at) VALUES ('t1', 'Estimate the B2B area', '2026-12-03', 0)",
                [],
            )
            .unwrap();
        let event_id = block_time_for_todo(&connection, "t1", &thursday_morning()).unwrap();
        let detail = read_event_detail(&connection, &event_id, &thursday_morning())
            .unwrap()
            .unwrap();
        assert_eq!((detail.starts.as_str(), detail.ends.as_str()), ("11:00", "12:00"));
        assert_eq!(detail.todo.unwrap().title, "Estimate the B2B area");
    }
}
