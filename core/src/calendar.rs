//! Calendars and their events as the Calendar page, Today and the event panel
//! show them. Events of calendars on a server are changed here first and
//! marked for upload; the calendar sync sends them.

use anyhow::Result;
use jiff::civil::Date;
use jiff::tz::TimeZone;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::icalendar::all_day_date;
use crate::invitations::NOT_IN_A_CALENDAR_YET;
use crate::repeats::{RepeatingEvent, starts_between};
use crate::settings;
use crate::time_labels::{day_heading, local_time};
use crate::todos::unused_colour;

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
    /// What the View menu switches on.
    pub shows_todos: bool,
    pub shows_reminders: bool,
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
    /// Timed meetings emails invite to, not in a calendar yet.
    pub found_in_mail: Vec<FoundMeeting>,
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
    /// The video call's address, found in its place or notes.
    pub join_address: Option<String>,
    /// Starts within 15 minutes or is on now: the time to show Join.
    pub is_starting: bool,
}

/// A meeting an email invites to, not in a calendar yet: Add puts it there, Ignore hides it.
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct FoundMeeting {
    pub invitation_id: String,
    pub title: String,
    /// "20:30–22:30"
    pub time_label: String,
    pub location: String,
    pub sender_name: String,
    pub top_minute: u32,
    pub bottom_minute: u32,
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
    pub todo_id: String,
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

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ComingUpEvent {
    /// Empty for an invitation found in mail.
    pub event_id: String,
    /// An invitation found in mail, which + Add puts in the calendar.
    pub invitation_id: Option<String>,
    /// "15:00" or "All day"
    pub time_label: String,
    /// "Today", "Tomorrow", "Saturday 5 December"
    pub day_heading: String,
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
    pub notes: String,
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
    let shows_todos = settings::is_on(connection, "calendar_todos")?;
    let shows_reminders = settings::is_on(connection, "calendar_reminders")?;
    let open_todos = if shows_todos {
        read_dated_todos(connection)?
    } else {
        Vec::new()
    };
    let reminders = if shows_reminders {
        read_open_reminders(connection)?
    } else {
        Vec::new()
    };
    let invitations = read_timed_invitations(connection, from, until)?;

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
                .filter_map(|(remind_at, todo_id, title, conversation_id)| {
                    let moment = local_time(*remind_at, now);
                    (moment.date() == day).then(|| DayReminder {
                        todo_id: todo_id.clone(),
                        title: title.clone(),
                        time_label: moment.strftime("%H:%M").to_string(),
                        minute: (moment.hour() as u32) * 60 + moment.minute() as u32,
                        conversation_id: conversation_id.clone(),
                    })
                })
                .collect(),
            found_in_mail: invitations
                .iter()
                .filter(|invitation| invitation.starts_at < end && invitation.ends_at > start)
                .map(|invitation| FoundMeeting {
                    invitation_id: invitation.invitation_id.clone(),
                    title: invitation.title.clone(),
                    time_label: format!(
                        "{}–{}",
                        local_time(invitation.starts_at, now).strftime("%H:%M"),
                        local_time(invitation.ends_at, now).strftime("%H:%M")
                    ),
                    location: invitation.location.clone(),
                    sender_name: invitation.sender_name.clone(),
                    top_minute: ((invitation.starts_at.max(start) - start) / 60) as u32,
                    bottom_minute: ((invitation.ends_at.min(end) - start) / 60) as u32,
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
        shows_todos,
        shows_reminders,
    })
}

struct TimedInvitation {
    invitation_id: String,
    title: String,
    starts_at: i64,
    ends_at: i64,
    location: String,
    sender_name: String,
}

fn read_timed_invitations(connection: &Connection, from: i64, until: i64) -> Result<Vec<TimedInvitation>> {
    if !settings::is_on(connection, "find_meetings_in_mail")? {
        return Ok(Vec::new());
    }
    let mut statement = connection.prepare(&format!(
        "SELECT invitations.id, invitations.title, invitations.starts_at, invitations.ends_at,
                invitations.location, messages.sender_name
         FROM invitations JOIN messages ON messages.id = invitations.message_id
         WHERE NOT invitations.is_all_day AND invitations.starts_at < ?2 AND invitations.ends_at > ?1
           AND {NOT_IN_A_CALENDAR_YET}
         ORDER BY invitations.starts_at"
    ))?;
    let invitations = statement
        .query_map(params![from, until], |row| {
            Ok(TimedInvitation {
                invitation_id: row.get(0)?,
                title: row.get(1)?,
                starts_at: row.get(2)?,
                ends_at: row.get(3)?,
                location: row.get(4)?,
                sender_name: row.get(5)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(invitations)
}

fn monday_of(day: Date) -> Date {
    day.checked_sub((day.weekday().to_monday_zero_offset() as i64).days())
        .unwrap_or(day)
}

pub fn day_start(day: Date, zone: &TimeZone) -> i64 {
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
        join_address: join_address(&format!("{} {}", occurrence.location, occurrence.notes)),
        is_starting: !occurrence.is_all_day
            && now.timestamp().as_second() >= occurrence.starts_at - 15 * 60
            && now.timestamp().as_second() < occurrence.ends_at,
    }
}

/// The first web address in the text that looks like a video call.
pub fn join_address(text: &str) -> Option<String> {
    const CALL_HOSTS: [&str; 6] = ["meet.google.com", "zoom.us", "teams.microsoft.com", "whereby.com", "meet.jit.si", "facetime.apple.com"];
    text.split_whitespace()
        .map(|word| word.trim_matches(|character: char| "<>()[]\"',;".contains(character)))
        .find(|word| word.starts_with("https://") && CALL_HOSTS.iter().any(|host| word.contains(host)))
        .map(str::to_owned)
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
                events.from_message_id IS NOT NULL, events.alert_minutes_before, events.notes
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
                notes: row.get(12)?,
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
         WHERE todos.due_on IS NOT NULL AND todos.remind_at IS NULL AND todos.done_at IS NULL
           AND todos.deleted_at IS NULL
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

/// Open to-dos with a time, as (time, to-do id, title, conversation it came from).
fn read_open_reminders(connection: &Connection) -> Result<Vec<(i64, String, String, Option<String>)>> {
    let mut statement = connection.prepare(
        "SELECT todos.remind_at, todos.id, todos.title, messages.conversation_id
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE todos.remind_at IS NOT NULL AND todos.done_at IS NULL AND todos.deleted_at IS NULL
         ORDER BY todos.remind_at",
    )?;
    let reminders = statement
        .query_map([], |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?, row.get(3)?)))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(reminders)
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

/// Drawn dotted until + Add puts the event in a calendar.
const INVITATION_COLOUR: &str = "#2f6bff";

/// The next few events from now on, for Today, with the invitations found in mail
/// that no calendar has yet.
pub fn read_coming_up(connection: &Connection, now: &ZonedDateTime, most: usize) -> Result<Vec<ComingUpEvent>> {
    let now_seconds = now.timestamp().as_second();
    let today_start = day_start(now.date(), now.time_zone());
    let until = now_seconds + 14 * 86_400;
    let has_not_ended = |starts_at: i64, ends_at: i64, is_all_day: bool| {
        if is_all_day {
            all_day_date(ends_at) > now.date()
        } else {
            ends_at > now_seconds || starts_at >= now_seconds
        }
    };
    let mut coming_up: Vec<(i64, ComingUpEvent)> = Vec::new();
    for occurrence in read_occurrences(connection, today_start, until, now)? {
        if !has_not_ended(occurrence.starts_at, occurrence.ends_at, occurrence.is_all_day) {
            continue;
        }
        let mut details = vec![occurrence.location.clone()];
        if occurrence.is_from_email {
            details.push("from an email".to_owned());
        }
        coming_up.push((
            occurrence.starts_at,
            coming_up_row(
                &occurrence.title,
                occurrence.starts_at,
                occurrence.is_all_day,
                &details,
                &occurrence.colour,
                now,
            ),
        ));
        coming_up.last_mut().unwrap().1.event_id = occurrence.event_id;
    }

    let finds_meetings = settings::is_on(connection, "find_meetings_in_mail")?;
    let mut statement = connection.prepare(&format!(
        "SELECT invitations.id, invitations.title, invitations.starts_at, invitations.ends_at, invitations.is_all_day,
                invitations.location, messages.sender_name
         FROM invitations JOIN messages ON messages.id = invitations.message_id
         WHERE ?3 AND invitations.starts_at < ?2 AND invitations.ends_at >= ?1 AND {NOT_IN_A_CALENDAR_YET}
         ORDER BY invitations.starts_at"
    ))?;
    let invitations = statement.query_map(params![today_start, until, finds_meetings], |row| {
        Ok((
            row.get::<_, String>(0)?,
            row.get::<_, String>(1)?,
            row.get::<_, i64>(2)?,
            row.get::<_, i64>(3)?,
            row.get::<_, bool>(4)?,
            row.get::<_, String>(5)?,
            row.get::<_, String>(6)?,
        ))
    })?;
    for invitation in invitations {
        let (invitation_id, title, starts_at, ends_at, is_all_day, location, sender_name) = invitation?;
        if !has_not_ended(starts_at, ends_at, is_all_day) {
            continue;
        }
        let found_in = format!("Found in an email from {sender_name}");
        let mut row = coming_up_row(
            &title,
            starts_at,
            is_all_day,
            &[location, found_in],
            INVITATION_COLOUR,
            now,
        );
        row.invitation_id = Some(invitation_id);
        coming_up.push((starts_at, row));
    }

    coming_up.sort_by_key(|(starts_at, _)| *starts_at);
    Ok(coming_up.into_iter().take(most).map(|(_, row)| row).collect())
}

fn coming_up_row(
    title: &str,
    starts_at: i64,
    is_all_day: bool,
    details: &[String],
    colour: &str,
    now: &ZonedDateTime,
) -> ComingUpEvent {
    let day = if is_all_day {
        all_day_date(starts_at).max(now.date())
    } else {
        local_time(starts_at, now).date()
    };
    ComingUpEvent {
        event_id: String::new(),
        invitation_id: None,
        time_label: if is_all_day {
            "All day".to_owned()
        } else {
            local_time(starts_at, now).strftime("%H:%M").to_string()
        },
        day_heading: day_heading(day, now.date()),
        title: title.to_owned(),
        detail: details
            .iter()
            .filter(|detail| !detail.is_empty())
            .cloned()
            .collect::<Vec<_>>()
            .join(" · "),
        colour: colour.to_owned(),
    }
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
    use crate::events::{NewEvent, add_event, read_event_detail};

    fn thursday_morning() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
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
                    event.day_heading.as_str(),
                    event.time_label.as_str(),
                )
            })
            .collect();
        assert_eq!(
            labels,
            [
                ("Call with Kiko", "Today", "15:00"),
                ("Immacolata", "Tuesday 8 December", "All day")
            ]
        );
    }
}
