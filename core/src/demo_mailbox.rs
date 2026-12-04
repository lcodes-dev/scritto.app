//! A made-up mailbox, used to try the app without an account and to measure
//! it with tens of thousands of messages.

use std::path::Path;

use anyhow::Result;
use jiff::{Timestamp, ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};

use crate::mail_store::{NewMessage, save_new_message};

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

const SUBJECTS: [&str; 16] = [
    "Website quote, phase 2",
    "Saturday climbing?",
    "Documents for the December tax payment",
    "Dinner on Friday",
    "Invoice for November",
    "Photos from the weekend",
    "Flights to Lisbon",
    "Draft contract, please check",
    "Meeting notes",
    "Can we move our call?",
    "New logo files",
    "Quick question about the B2B area",
    "Your booking is confirmed",
    "Payout on its way",
    "Feedback on the prototype",
    "Plans for January",
];

const OPENINGS: [&str; 8] = [
    "Looks good to me, can we move the launch to January?",
    "Weather looks fine, 8:30 at the usual place?",
    "I need the supplier invoices by Friday to prepare the payment.",
    "Booked a table for four at eight, tell me if you can make it.",
    "Attached you will find the files we talked about yesterday.",
    "Thanks for the call today, here is a short summary of what we decided.",
    "Could you have a look before Monday? Nothing urgent.",
    "A few good ones from the weekend, you on the last climb!",
];

/// Fills a new database with demo accounts and `message_count` messages,
/// newest first in time from `now` backwards. Messages older than two days
/// are read.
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
    }

    let mut random = fastrand::Rng::with_seed(7);
    let two_days_ago = now.checked_sub(2.days())?.timestamp();
    let mut sent_at = now.timestamp();
    for number in 0..message_count {
        let account_id = DEMO_ACCOUNTS[random.usize(..DEMO_ACCOUNTS.len())].0;
        let raw_message = if number == 3 {
            newsletter_email(sent_at)
        } else {
            let person = &PEOPLE[random.usize(..PEOPLE.len())];
            let subject = SUBJECTS[random.usize(..SUBJECTS.len())];
            let opening = OPENINGS[random.usize(..OPENINGS.len())];
            let attachment = (random.u8(..10) == 0).then_some("notes.pdf");
            person_email(person, subject, opening, sent_at, attachment)
        };
        save_new_message(
            &transaction,
            vault_folder,
            NewMessage {
                account_id,
                mailbox: "inbox",
                raw_message: raw_message.as_bytes(),
                is_read: sent_at < two_days_ago,
            },
        )?;
        // Recent mail is dense, older mail thins out: about 10 a day at first.
        let gap_in_minutes = random.i64(20..120) + i64::from(number / 200);
        sent_at = sent_at.checked_sub(gap_in_minutes.minutes())?;
    }
    transaction.commit()?;
    Ok(())
}

fn mail_date(sent_at: Timestamp) -> String {
    sent_at.strftime("%a, %d %b %Y %H:%M:%S +0000").to_string()
}

fn person_email(person: &Person, subject: &str, opening: &str, sent_at: Timestamp, attachment: Option<&str>) -> String {
    let first_name = person.name.split(' ').next().unwrap_or_default();
    let body = format!("Hi Lorenzo,\r\n\r\n{opening}\r\n\r\nSee you soon,\r\n{first_name}\r\n");
    let headers = format!(
        "From: {} <{}>\r\nTo: Lorenzo <lorenzo@example.com>\r\nSubject: {subject}\r\nDate: {}\r\nMIME-Version: 1.0\r\n",
        person.name,
        person.address,
        mail_date(sent_at)
    );
    match attachment {
        None => format!("{headers}Content-Type: text/plain; charset=utf-8\r\n\r\n{body}"),
        Some(file_name) => format!(
            "{headers}Content-Type: multipart/mixed; boundary=\"part\"\r\n\r\n\
             --part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n{body}\r\n\
             --part\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"{file_name}\"\r\n\
             Content-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQKJcfsj6IK\r\n--part--\r\n"
        ),
    }
}

fn newsletter_email(sent_at: Timestamp) -> String {
    format!(
        "From: The Weekly Desk <letters@weeklydesk.example>\r\nTo: lorenzo@example.com\r\n\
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

const NEWSLETTER_HTML: &str = r##"<html><head><style>
.issue { font-family: Georgia, serif; color: #1d1d1f; }
.button { background: #2f6bff; color: #ffffff; padding: 10px 18px; border-radius: 6px; text-decoration: none; }
@media (max-width: 600px) { .column { display: block; width: 100% !important; } }
</style></head><body>
<table width="100%" cellpadding="0" cellspacing="0" bgcolor="#f4f1ea"><tr><td align="center">
<table class="issue" width="600" cellpadding="24" cellspacing="0" bgcolor="#ffffff">
<tr><td><h1 style="margin:0">The Weekly Desk</h1><p style="color:#6e6e73">Issue 112 &middot; working offline, on purpose</p></td></tr>
<tr><td><h2>Mail that stays with you</h2>
<p>More people keep a full copy of their mail on their own computer. Search is instant, nothing is lost when a provider deletes old messages, and a train without signal is no longer a problem.</p>
<p><a class="button" href="https://weeklydesk.example/112">Read the issue</a></p></td></tr>
<tr><td><table width="100%"><tr>
<td class="column" width="50%" valign="top"><h3>Three habits</h3><p>Archive what is done, keep the inbox for what still needs you, and read newsletters in one sitting.</p></td>
<td class="column" width="50%" valign="top"><h3>One tool</h3><p>A calm daily page that gathers replies, to-dos and new senders in one place.</p></td>
</tr></table></td></tr>
<tr><td style="font-size:12px;color:#6e6e73">You get this because you subscribed. <a href="https://weeklydesk.example/unsubscribe">Unsubscribe</a></td></tr>
</table></td></tr></table></body></html>"##;
