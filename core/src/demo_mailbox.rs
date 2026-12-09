//! A made-up mailbox, used to try the app without an account and to measure
//! it with tens of thousands of messages.

use std::path::Path;

use anyhow::Result;
use jiff::{Timestamp, ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};
use ulid::Ulid;

use crate::accounts::add_own_sender_address;
use crate::brand_logos::save_brand_logo;
use crate::calendar::add_calendar_on_this_computer;
use crate::icalendar::all_day_seconds;
use crate::mail_store::{NewMessage, save_new_message};
use serde_json::json;

use crate::notes::{save_note, start_note};
use crate::todos::{add_list, add_step, add_todo_with_time};

const DEMO_ACCOUNTS: [(&str, &str, &str, &str); 2] = [
    ("demo-personal", "lorenzo@example.com", "Personal", "#E5484D"),
    ("demo-work", "hello@studio.example", "Studio", "#2F6BFF"),
];

struct Person {
    name: &'static str,
    address: &'static str,
}

const PEOPLE: [Person; 12] = [
    Person {
        name: "Anna Ferri",
        address: "anna@kiko.example",
    },
    Person {
        name: "Marco Bassi",
        address: "marco.b@example.net",
    },
    Person {
        name: "Sara Monti",
        address: "sara.m@example.org",
    },
    Person {
        name: "Studio Verdi",
        address: "studio@verdi.example",
    },
    Person {
        name: "Elena Costa",
        address: "elena@kiko.example",
    },
    Person {
        name: "Paolo Riva",
        address: "paolo@studio.example",
    },
    Person {
        name: "Giulia Rinaldi",
        address: "giulia@rinaldi.example",
    },
    Person {
        name: "Davide Russo",
        address: "d.russo@acme.example",
    },
    Person {
        name: "Chiara Lodi",
        address: "chiara@lodi.example",
    },
    Person {
        name: "Tommaso Gallo",
        address: "tommaso@gallo.example",
    },
    Person {
        name: "Francesca Neri",
        address: "f.neri@example.com",
    },
    Person {
        name: "Luca Bianchi",
        address: "luca@bianchi.example",
    },
];

/// People writing for the first time; the person already let the others in.
const NEW_SENDERS: [&str; 2] = ["Elena Costa", "Luca Bianchi"];

/// Subjects with the first line of their email.
const SUBJECTS_AND_OPENINGS: [(&str, &str); 16] = [
    (
        "Website quote, phase 2",
        "Here is the quote for phase 2, can we move the launch to January?",
    ),
    ("Saturday climbing?", "Weather looks fine, 8:30 at the usual place?"),
    (
        "Documents for the December tax payment",
        "I need the supplier invoices by Friday to prepare the payment.",
    ),
    (
        "Dinner on Friday",
        "Booked a table for four at eight, tell me if you can make it.",
    ),
    (
        "Invoice for November",
        "Attached you will find the invoice for November.",
    ),
    (
        "Photos from the weekend",
        "A few good ones from the weekend, you on the last climb!",
    ),
    (
        "Flights to Lisbon",
        "Found two good flights for the 14th, which one do you prefer?",
    ),
    (
        "Draft contract, please check",
        "Could you have a look at the draft before Monday? Nothing urgent.",
    ),
    (
        "Meeting notes",
        "Thanks for the call today, here is a short summary of what we decided.",
    ),
    (
        "Can we move our call?",
        "Something came up on Thursday, would Friday morning work for you?",
    ),
    (
        "New logo files",
        "Attached are the new logo files in all the sizes we talked about.",
    ),
    (
        "Quick question about the B2B area",
        "Should resellers see the prices with or without VAT?",
    ),
    (
        "Your booking is confirmed",
        "Your room is booked for two nights. We look forward to seeing you.",
    ),
    (
        "Payout on its way",
        "Your payout of 1,240.00 EUR is on its way and arrives in 2 days.",
    ),
    (
        "Feedback on the prototype",
        "I tried the prototype on my phone, a few notes below.",
    ),
    ("Plans for January", "Shall we sit down next week and plan January?"),
];

struct DemoMessage {
    account_index: usize,
    person: &'static Person,
    subject_and_opening: (&'static str, &'static str),
    sent_at: Timestamp,
    attachment: Option<&'static str>,
}

/// Fills a new database with demo accounts and `message_count` messages,
/// newest first in time from `now` backwards. Messages older than two days
/// are read. Every seventh message is my reply to the message before it.
pub fn create_demo_mailbox(
    connection: &mut Connection,
    vault_folder: &Path,
    message_count: u32,
    now: &ZonedDateTime,
) -> Result<()> {
    let transaction = connection.transaction()?;
    for (account_id, email_address, display_name, color) in DEMO_ACCOUNTS {
        transaction.execute(
            "INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
             VALUES (?1, ?2, ?3, 'demo', ?4, unixepoch())",
            params![account_id, email_address, display_name, color],
        )?;
        add_own_sender_address(&transaction, account_id)?;
        transaction.execute(
            "UPDATE sender_addresses SET display_name = 'Lorenzo', signature = 'Lorenzo' WHERE id = ?1",
            params![account_id],
        )?;
    }

    for person in PEOPLE.iter().filter(|person| !NEW_SENDERS.contains(&person.name)) {
        transaction.execute(
            "INSERT INTO sender_decisions (sender_or_domain, decision) VALUES (?1, 'allowed')",
            params![person.address],
        )?;
    }

    let messages = random_demo_messages(message_count as usize, now)?;
    let two_days_ago = now.checked_sub(2.days())?.timestamp();
    for (number, message) in messages.iter().enumerate() {
        let replied_message = messages.get(number + 1).filter(|_| number % 7 == 5);
        let (mailbox, raw_message) = match replied_message {
            _ if number == 1 => ("inbox", pretend_bank_email(message.sent_at)),
            _ if number == 3 => ("inbox", newsletter_email(message.sent_at)),
            Some(replied_message) => ("sent", my_reply(number, message, number + 1, replied_message)),
            None => ("inbox", person_email(number, message)),
        };
        let (account_id, ..) = DEMO_ACCOUNTS[replied_message.unwrap_or(message).account_index];
        save_new_message(
            &transaction,
            vault_folder,
            NewMessage {
                account_id,
                mailbox,
                server_folder: None,
                server_uid: None,
                raw_message: raw_message.as_bytes(),
                is_read: mailbox == "sent" || message.sent_at < two_days_ago,
            },
        )?;
    }
    for (hours_ago, raw_message) in bundled_emails(now.timestamp()) {
        save_new_message(
            &transaction,
            vault_folder,
            NewMessage {
                account_id: DEMO_ACCOUNTS[0].0,
                mailbox: "inbox",
                server_folder: None,
                server_uid: None,
                raw_message: raw_message.as_bytes(),
                is_read: hours_ago > 48,
            },
        )?;
    }
    save_new_message(
        &transaction,
        vault_folder,
        NewMessage {
            account_id: DEMO_ACCOUNTS[0].0,
            mailbox: "inbox",
            server_folder: None,
            server_uid: None,
            raw_message: dinner_invitation_email(now)?.as_bytes(),
            is_read: true,
        },
    )?;
    for (mailbox, raw_message) in website_quote_thread(now.timestamp())? {
        save_new_message(
            &transaction,
            vault_folder,
            NewMessage {
                account_id: DEMO_ACCOUNTS[1].0,
                mailbox,
                server_folder: None,
                server_uid: None,
                raw_message: raw_message.as_bytes(),
                is_read: true,
            },
        )?;
    }
    save_brand_logo(&transaction, "weeklydesk.example", Some(WEEKLY_DESK_LOGO))?;
    add_demo_plans(&transaction, now)?;
    transaction.commit()?;
    Ok(())
}

/// To-dos, reminders and two calendars on this computer around `now`, some made from the newest email.
fn add_demo_plans(connection: &Connection, now: &ZonedDateTime) -> Result<()> {
    let newest_email: String = connection.query_row(
        "SELECT id FROM messages WHERE mailbox = 'inbox' ORDER BY received_at DESC LIMIT 1",
        [],
        |row| row.get(0),
    )?;
    let today = now.date();
    let day = |days: i64| today.checked_add(days.days()).unwrap_or(today);
    let at = |days: i64, hour: i8, minute: i8| -> Result<i64> {
        Ok(day(days)
            .to_datetime(jiff::civil::Time::new(hour, minute, 0, 0)?)
            .to_zoned_datetime(now.time_zone().clone())?
            .timestamp()
            .as_second())
    };

    let studio = add_list(connection, "Studio", None)?;
    let todos = [
        (
            "Answer Anna about the launch date",
            Some(day(0)),
            Some(&newest_email),
            None,
        ),
        ("Send the Q3 report", Some(day(-2)), None, Some(&studio)),
        ("Renew the domain", Some(day(0)), None, Some(&studio)),
        (
            "Send the November invoices to the accountant",
            Some(day(1)),
            None,
            Some(&studio),
        ),
        ("Estimate the B2B area", Some(day(5)), None, Some(&studio)),
        ("Book the Lisbon hotel", None, None, None),
    ];
    for (title, due_on, from_message_id, list_id) in todos {
        connection.execute(
            "INSERT INTO todos (id, title, due_on, from_message_id, list_id, created_at)
             VALUES (?1, ?2, ?3, ?4, ?5, ?6)",
            params![
                Ulid::generate().to_string(),
                title,
                due_on.map(|day| day.to_string()),
                from_message_id,
                list_id,
                at(-1, 9, 0)?
            ],
        )?;
    }
    let answer_anna: String = connection.query_row(
        "SELECT id FROM todos WHERE from_message_id = ?1",
        params![newest_email],
        |row| row.get(0),
    )?;
    add_step(connection, &answer_anna, "Ask Paolo about the test window")?;
    add_step(connection, &answer_anna, "Propose a date in January")?;
    connection.execute(
        "UPDATE todos SET notes = 'Two weeks of testing before the launch.', remind_at = ?2 WHERE id = ?1",
        params![answer_anna, at(0, 11, 30)?],
    )?;
    add_todo_with_time(connection, "Call mum", at(0, 18, 0)?, None, now)?;
    add_todo_with_time(connection, "Water the plants", at(2, 10, 0)?, None, now)?;

    let work = add_calendar_on_this_computer(connection, "Work", Some("#2f6bff"))?;
    let personal = add_calendar_on_this_computer(connection, "Personal", Some("#16a34a"))?;
    let monday = day(-(today.weekday().to_monday_zero_offset() as i64));
    let events = [
        (
            &work,
            "Call with Kiko",
            at(0, 15, 0)?,
            45,
            "Google Meet",
            Some(&newest_email),
            "",
        ),
        (&personal, "Lunch with Marco", at(0, 12, 30)?, 60, "Pescaria", None, ""),
        (&work, "Design review", at(-1, 10, 0)?, 60, "", None, ""),
        (&work, "Focus: B2B area", at(2, 14, 0)?, 150, "", None, ""),
        (&personal, "Lunch with parents", at(3, 12, 30)?, 120, "Monza", None, ""),
        (&personal, "Dentist", at(6, 10, 30)?, 45, "Via Tortona 12", None, ""),
        (
            &personal,
            "Gym",
            at((monday - today).get_days() as i64, 19, 0)?,
            60,
            "",
            None,
            "FREQ=WEEKLY;BYDAY=MO,TH",
        ),
    ];
    for (calendar_id, title, starts_at, minutes, location, from_message_id, repeat_rule) in events {
        connection.execute(
            "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, time_zone, location, repeat_rule,
                                 from_message_id, alert_minutes_before, updated_at)
             VALUES (?1, ?2, ?1, ?3, ?4, ?5, ?6, ?7, ?8, ?9, 10, unixepoch())",
            params![
                Ulid::generate().to_string(),
                calendar_id,
                title,
                starts_at,
                starts_at + minutes * 60,
                now.time_zone().iana_name().unwrap_or_default(),
                location,
                repeat_rule,
                from_message_id
            ],
        )?;
    }
    connection.execute(
        "UPDATE events SET notes = 'Launch date: Anna wants January\nB2B price lists per customer\nhttps://meet.google.com/kfr-wqzt-bnd'
         WHERE title = 'Call with Kiko'",
        [],
    )?;
    connection.execute(
        "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, updated_at)
         VALUES ('demo-holiday', ?1, 'demo-holiday', 'Holiday', ?2, ?3, 1, unixepoch())",
        params![personal, all_day_seconds(day(5)), all_day_seconds(day(6))],
    )?;
    add_demo_imports(connection, &newest_email, now)?;
    add_demo_notes(connection, &newest_email, now)
}

/// Open work from GitHub and Linear; the launch checklist is linked to the newest email.
fn add_demo_imports(connection: &Connection, newest_email: &str, now: &ZonedDateTime) -> Result<()> {
    let imports = [
        (
            "github",
            "https://api.github.com",
            "https://github.com/studio/kiko-shop/issues",
            vec![
                ("231", "Safari: payment page stays blank", "kiko-shop#231"),
                ("228", "Import B2B price lists from CSV", "kiko-shop#228"),
            ],
        ),
        (
            "linear",
            "https://api.linear.app",
            "https://linear.app/studio/issue",
            vec![("ENG-219", "Launch checklist for January", "ENG-219")],
        ),
    ];
    for (service, server_address, item_addresses, items) in imports {
        let connection_id = Ulid::generate().to_string();
        connection.execute(
            "INSERT INTO connections (id, service, server_address, synced_at, created_at)
             VALUES (?1, ?2, ?3, ?4, ?4)",
            params![connection_id, service, server_address, now.timestamp().as_second()],
        )?;
        for (imported_id, title, label) in items {
            connection.execute(
                "INSERT INTO todos (id, title, connection_id, imported_id, imported_address, imported_label,
                                    from_message_id, created_at)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)",
                params![
                    Ulid::generate().to_string(),
                    title,
                    connection_id,
                    imported_id,
                    format!("{item_addresses}/{imported_id}"),
                    label,
                    (imported_id == "ENG-219").then_some(newest_email),
                    now.timestamp().as_second()
                ],
            )?;
        }
    }
    Ok(())
}

fn add_demo_notes(connection: &Connection, newest_email: &str, now: &ZonedDateTime) -> Result<()> {
    let paragraph = |text: &str| json!({ "type": "paragraph", "content": [{ "type": "text", "text": text }] });
    let heading = |level: u8, text: &str| json!({ "type": "heading", "attrs": { "level": level }, "content": [{ "type": "text", "text": text }] });
    let bullets = |items: &[&str]| json!({ "type": "bulletList", "content": items.iter().map(|item| json!({ "type": "listItem", "content": [paragraph(item)] })).collect::<Vec<_>>() });
    let checklist = |items: &[(&str, bool)]| {
        json!({ "type": "taskList", "content": items.iter().map(|(item, checked)| json!({
            "type": "taskItem", "attrs": { "checked": checked }, "content": [paragraph(item)]
        })).collect::<Vec<_>>() })
    };
    let call_with_kiko = json!({ "type": "doc", "content": [
        heading(1, "Call with Kiko"),
        heading(2, "Agenda"),
        bullets(&["Launch date: Anna wants January", "B2B price lists per customer, imported from their ERP as CSV"]),
        json!({ "type": "blockquote", "content": [paragraph("Can we move the launch to January? Our warehouse closes for inventory in December.")] }),
        checklist(&[("Ask Paolo about the test window", true), ("Send the revised timeline after the call", false)]),
        heading(2, "Decisions"),
        paragraph("TODO: confirm the new launch date to Anna in writing"),
    ]});
    let note_id = start_note(connection, Some(newest_email), "", now)?;
    save_note(connection, &note_id, &call_with_kiko.to_string(), now)?;

    let lisbon = json!({ "type": "doc", "content": [
        heading(1, "Lisbon in May"),
        paragraph("Flights from Bergamo, 9 May. Areas: Principe Real or Alfama."),
        checklist(&[("Compare two hotels", false)]),
    ]});
    let note_id = start_note(connection, None, "", now)?;
    save_note(connection, &note_id, &lisbon.to_string(), now)?;
    Ok(())
}

fn random_demo_messages(message_count: usize, now: &ZonedDateTime) -> Result<Vec<DemoMessage>> {
    let mut random = fastrand::Rng::with_seed(7);
    let mut sent_at = now.timestamp();
    let mut messages = Vec::with_capacity(message_count);
    for number in 0..message_count {
        messages.push(DemoMessage {
            account_index: random.usize(..DEMO_ACCOUNTS.len()),
            person: &PEOPLE[random.usize(..PEOPLE.len())],
            subject_and_opening: SUBJECTS_AND_OPENINGS[random.usize(..SUBJECTS_AND_OPENINGS.len())],
            sent_at,
            attachment: (random.u8(..10) == 0).then_some("notes.pdf"),
        });
        // Recent mail is dense, older mail thins out: about 10 a day at first.
        let gap_in_minutes = random.i64(20..120) + (number / 200) as i64;
        sent_at = sent_at.checked_sub(gap_in_minutes.minutes())?;
    }
    Ok(messages)
}

fn mail_date(sent_at: Timestamp) -> String {
    sent_at.strftime("%a, %d %b %Y %H:%M:%S +0000").to_string()
}

fn message_id_header(number: usize) -> String {
    format!("<demo-{number}@scritto.example>")
}

fn person_email(number: usize, message: &DemoMessage) -> String {
    let person = message.person;
    let first_name = person.name.split(' ').next().unwrap_or_default();
    let body = format!(
        "Hi Lorenzo,\r\n\r\n{}\r\n\r\nSee you soon,\r\n{first_name}\r\n",
        message.subject_and_opening.1
    );
    let headers = format!(
        "From: {} <{}>\r\nTo: Lorenzo <{}>\r\nSubject: {}\r\nDate: {}\r\nMessage-ID: {}\r\nMIME-Version: 1.0\r\n",
        person.name,
        person.address,
        DEMO_ACCOUNTS[message.account_index].1,
        message.subject_and_opening.0,
        mail_date(message.sent_at),
        message_id_header(number)
    );
    match message.attachment {
        None => format!("{headers}Content-Type: text/plain; charset=utf-8\r\n\r\n{body}"),
        Some(file_name) => format!(
            "{headers}Content-Type: multipart/mixed; boundary=\"part\"\r\n\r\n\
             --part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n{body}\r\n\
             --part\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"{file_name}\"\r\n\
             Content-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQKJcfsj6IK\r\n--part--\r\n"
        ),
    }
}

fn my_reply(number: usize, message: &DemoMessage, replied_number: usize, replied_message: &DemoMessage) -> String {
    let person = replied_message.person;
    let first_name = person.name.split(' ').next().unwrap_or_default();
    format!(
        "From: Lorenzo <{}>\r\nTo: {} <{}>\r\nSubject: Re: {}\r\nDate: {}\r\nMessage-ID: {}\r\n\
         In-Reply-To: {}\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n\
         Hi {first_name},\r\n\r\nSounds good, thank you!\r\n\r\nLorenzo\r\n\r\n> {}\r\n",
        DEMO_ACCOUNTS[replied_message.account_index].1,
        person.name,
        person.address,
        replied_message.subject_and_opening.0,
        mail_date(message.sent_at),
        message_id_header(number),
        message_id_header(replied_number),
        replied_message.subject_and_opening.1
    )
}

fn newsletter_email(sent_at: Timestamp) -> String {
    format!(
        "From: The Weekly Desk <letters@weeklydesk.example>\r\nTo: lorenzo@example.com\r\n\
         Message-ID: <weekly-desk-112@weeklydesk.example>\r\n\
         Authentication-Results: mx.example.com; dkim=pass; spf=pass; dmarc=pass header.from=weeklydesk.example\r\n\
         Subject: Issue 112: working offline, on purpose\r\nDate: {}\r\nMIME-Version: 1.0\r\n\
         List-Unsubscribe: <https://weeklydesk.example/unsubscribe>\r\n\
         Content-Type: multipart/alternative; boundary=\"alt\"\r\n\r\n\
         --alt\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n\
         This week: why more people keep their mail on their own computer.\r\n\
         --alt\r\nContent-Type: text/html; charset=utf-8\r\n\r\n{}\r\n--alt--\r\n",
        mail_date(sent_at),
        NEWSLETTER_HTML
    )
}

/// Sara's invitation to dinner tomorrow at 20:00, sent yesterday.
/// My quote to Anna and her answer, which waits for mine.
fn website_quote_thread(now: Timestamp) -> Result<[(&'static str, String); 2]> {
    let quote = format!(
        "From: Lorenzo <{}>\r\nTo: Anna Ferri <anna@kiko.example>\r\nSubject: Website quote, phase 2\r\n\
         Date: {}\r\nMessage-ID: <quote-phase-2@studio.example>\r\nMIME-Version: 1.0\r\n\
         Content-Type: text/plain; charset=utf-8\r\n\r\n\
         Hi Anna,\r\n\r\nattached the quote for phase 2: catalogue, search and the B2B area. Timeline is 6 weeks.\r\n\r\nLorenzo\r\n",
        DEMO_ACCOUNTS[1].1,
        mail_date(now.checked_sub(jiff::SignedDuration::from_hours(40))?)
    );
    let answer = format!(
        "From: Anna Ferri <anna@kiko.example>\r\nTo: Lorenzo <{}>\r\nSubject: Re: Website quote, phase 2\r\n\
         Date: {}\r\nMessage-ID: <quote-phase-2-answer@kiko.example>\r\n\
         In-Reply-To: <quote-phase-2@studio.example>\r\nMIME-Version: 1.0\r\n\
         Content-Type: text/plain; charset=utf-8\r\n\r\n\
         Thanks! Two questions: does the B2B area include price lists per customer? And can invoices be sent from it?\r\n\r\nAnna\r\n",
        DEMO_ACCOUNTS[1].1,
        mail_date(now.checked_sub(jiff::SignedDuration::from_hours(3))?)
    );
    Ok([("sent", quote), ("inbox", answer)])
}

fn dinner_invitation_email(now: &ZonedDateTime) -> Result<String> {
    let dinner = now
        .date()
        .tomorrow()?
        .to_datetime(jiff::civil::Time::new(20, 0, 0, 0)?)
        .to_zoned_datetime(now.time_zone().clone())?
        .timestamp();
    let ical_time = |moment: Timestamp| moment.strftime("%Y%m%dT%H%M%SZ").to_string();
    Ok(format!(
        "From: Sara Monti <sara.m@example.org>\r\nTo: lorenzo@example.com\r\n\
         Message-ID: <dinner-isola@example.org>\r\n\
         Subject: Dinner in Isola\r\nDate: {}\r\nMIME-Version: 1.0\r\n\
         Content-Type: multipart/mixed; boundary=\"mixed\"\r\n\r\n\
         --mixed\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n\
         Booked the place in Isola for four. Tell me if Marco comes.\r\n\
         --mixed\r\nContent-Type: text/calendar; charset=utf-8; method=REQUEST\r\n\r\n\
         BEGIN:VCALENDAR\r\nVERSION:2.0\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\n\
         UID:dinner-isola@example.org\r\nSUMMARY:Dinner in Isola\r\nLOCATION:Via Borsieri\r\n\
         DTSTART:{}\r\nDTEND:{}\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n\
         --mixed--\r\n",
        mail_date(now.timestamp().checked_sub(jiff::SignedDuration::from_hours(20))?),
        ical_time(dinner),
        ical_time(dinner.checked_add(jiff::SignedDuration::from_hours(2))?)
    ))
}

/// Newsletters and notifications for the bundles, with how many hours ago they came.
fn bundled_emails(now: Timestamp) -> Vec<(i64, String)> {
    let emails = [
        (
            1,
            "Studio CI <builds@ci.example>",
            "Auto-Submitted: auto-generated\r\n",
            "Build passed: scritto main",
            "All 184 checks passed in 6 minutes.",
        ),
        (
            5,
            "Stripe <notifications@stripe.example>",
            "",
            "Your payout of €1,240.00 is on the way",
            "It should reach your bank account by Monday.",
        ),
        (
            20,
            "Figma <news@figma.example>",
            "List-Unsubscribe: <https://figma.example/unsubscribe/42>\r\n\
             List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n",
            "What's new in December",
            "Variables in prototypes, faster files and a new plugin API.",
        ),
        (
            30,
            "Linear <changelog@linear.example>",
            "List-Unsubscribe: <mailto:leave@linear.example?subject=unsubscribe>\r\n",
            "Changelog: triage rules",
            "Route new issues to the right team automatically.",
        ),
        (
            70,
            "GitHub <notifications@github.example>",
            "",
            "[scritto] A new comment on issue 12",
            "Kiko: I can reproduce it on Hyprland too.",
        ),
    ];
    emails
        .into_iter()
        .enumerate()
        .map(|(number, (hours_ago, from, headers, subject, body))| {
            let sent_at = now - (hours_ago * 3600).seconds();
            let raw_message = format!(
                "From: {from}\r\nTo: lorenzo@example.com\r\nMessage-ID: <bundled-{number}@scritto.example>\r\n\
                 {headers}Subject: {subject}\r\nDate: {}\r\nMIME-Version: 1.0\r\n\
                 Content-Type: text/plain; charset=utf-8\r\n\r\n{body}\r\n",
                mail_date(sent_at)
            );
            (hours_ago, raw_message)
        })
        .collect()
}

/// An email that pretends to come from PayPal, to show the phishing hints.
fn pretend_bank_email(sent_at: Timestamp) -> String {
    format!(
        "From: PayPal <service@paypal-accounts.example>\r\nTo: lorenzo@example.com\r\n\
         Reply-To: help@account-review.example\r\n\
         Authentication-Results: mx.example.com; dkim=fail; spf=softfail; dmarc=fail header.from=paypal-accounts.example\r\n\
         Message-ID: <review-0042@paypal-accounts.example>\r\n\
         Subject: Your account is on hold\r\nDate: {}\r\nMIME-Version: 1.0\r\n\
         Content-Type: text/plain; charset=utf-8\r\n\r\n\
         We noticed unusual activity. Confirm your details within 24 hours to keep your account.\r\n",
        mail_date(sent_at)
    )
}

const WEEKLY_DESK_LOGO: &str = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCA2NCA2NCI+PHJlY3Qgd2lkdGg9IjY0IiBoZWlnaHQ9IjY0IiByeD0iMzIiIGZpbGw9IiMxZjNhMmUiLz48cGF0aCBkPSJNMTQgMjBsNiAyNCA2LTE2IDYgMTYgNi0yNCIgZmlsbD0ibm9uZSIgc3Ryb2tlPSIjZjVlNmMwIiBzdHJva2Utd2lkdGg9IjUiIHN0cm9rZS1saW5lam9pbj0icm91bmQiLz48Y2lyY2xlIGN4PSI0OSIgY3k9IjQ0IiByPSI0IiBmaWxsPSIjZjVlNmMwIi8+PC9zdmc+";

const NEWSLETTER_HTML: &str = r##"<html><head><style>
.issue { font-family: Georgia, serif; color: #1d1d1f; }
.button { background: #2f6bff; color: #ffffff; padding: 10px 18px; border-radius: 6px; text-decoration: none; }
@media (max-width: 600px) { .column { display: block; width: 100% !important; } }
</style></head><body>
<table width="100%" cellpadding="0" cellspacing="0" bgcolor="#f4f1ea"><tr><td align="center">
<table class="issue" width="600" cellpadding="24" cellspacing="0" bgcolor="#ffffff">
<tr><td><img src="https://weeklydesk.example/112/cover.jpg" width="552" alt="A desk by a window">
<h1 style="margin:0">The Weekly Desk</h1><p style="color:#6e6e73">Issue 112 &middot; working offline, on purpose</p></td></tr>
<tr><td><h2>Mail that stays with you</h2>
<p>More people keep a full copy of their mail on their own computer. Search is instant, nothing is lost when a provider deletes old messages, and a train without signal is no longer a problem.</p>
<p><a class="button" href="https://weeklydesk.example/112">Read the issue</a></p></td></tr>
<tr><td><table width="100%"><tr>
<td class="column" width="50%" valign="top"><h3>Three habits</h3><p>Archive what is done, keep the inbox for what still needs you, and read newsletters in one sitting.</p></td>
<td class="column" width="50%" valign="top"><h3>One tool</h3><p>A calm daily page that gathers replies, to-dos and new senders in one place.</p></td>
</tr></table></td></tr>
<tr><td style="font-size:12px;color:#6e6e73">You get this because you subscribed. <a href="https://weeklydesk.example/unsubscribe">Unsubscribe</a></td></tr>
</table></td></tr></table></body></html>"##;
