//! Rules the person makes: "when the sender contains 'figma.com', archive it".
//! They run on every new message in the inbox, right after it is downloaded,
//! and on the inbox's mail when a rule is added. A rule's changes sync to the
//! mail server like the person's own.

use anyhow::{Result, bail};
use rusqlite::{Connection, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::user_actions::{ChangeKind, change_by_rule};

pub const FIELDS: [(&str, &str); 3] = [("sender", "Sender"), ("subject", "Subject"), ("recipients", "To")];
pub const ACTIONS: [(&str, &str); 5] = [
    ("archive", "Archive it"),
    ("mark_as_read", "Mark it as read"),
    ("trash", "Move it to the trash"),
    ("newsletters", "Put it in Newsletters"),
    ("notifications", "Put it in Notifications"),
];

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct RulesScreen {
    pub rules: Vec<RuleRow>,
    pub fields: Vec<RuleChoice>,
    pub actions: Vec<RuleChoice>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct RuleRow {
    pub rule_id: String,
    /// "When the sender contains “figma.com”"
    pub when: String,
    /// "Archive it"
    pub then: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct RuleChoice {
    pub id: String,
    pub name: String,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewRule {
    pub field: String,
    pub contains: String,
    pub action: String,
}

struct Rule {
    field: String,
    contains: String,
    action: String,
}

pub fn read_rules_screen(connection: &Connection) -> Result<RulesScreen> {
    let choices = |pairs: &[(&str, &str)]| {
        pairs
            .iter()
            .map(|(id, name)| RuleChoice {
                id: (*id).to_owned(),
                name: (*name).to_owned(),
            })
            .collect()
    };
    let mut statement = connection.prepare("SELECT id, field, contains, action FROM rules ORDER BY created_at, id")?;
    let rules = statement
        .query_map([], |row| {
            let field: String = row.get(1)?;
            let contains: String = row.get(2)?;
            let action: String = row.get(3)?;
            Ok(RuleRow {
                rule_id: row.get(0)?,
                when: format!(
                    "When the {} contains “{contains}”",
                    name_of(&FIELDS, &field).to_lowercase()
                ),
                then: name_of(&ACTIONS, &action).to_owned(),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(RulesScreen {
        rules,
        fields: choices(&FIELDS),
        actions: choices(&ACTIONS),
    })
}

fn name_of<'a>(pairs: &[(&str, &'a str)], id: &str) -> &'a str {
    pairs
        .iter()
        .find(|(pair_id, _)| *pair_id == id)
        .map_or("", |(_, name)| name)
}

/// Adds the rule and runs it on the inbox. Returns how many emails it changed.
pub fn add_rule(connection: &Connection, new_rule: &NewRule) -> Result<usize> {
    let contains = new_rule.contains.trim().to_lowercase();
    if contains.is_empty() {
        bail!(
            "Type what the {} should contain.",
            name_of(&FIELDS, &new_rule.field).to_lowercase()
        );
    }
    if name_of(&FIELDS, &new_rule.field).is_empty() || name_of(&ACTIONS, &new_rule.action).is_empty() {
        bail!("This rule can't be made.");
    }
    connection.execute(
        "INSERT INTO rules (id, field, contains, action, created_at) VALUES (?1, ?2, ?3, ?4, unixepoch())",
        params![Ulid::generate().to_string(), new_rule.field, contains, new_rule.action],
    )?;
    let rule = Rule {
        field: new_rule.field.clone(),
        contains,
        action: new_rule.action.clone(),
    };
    let mut statement = connection.prepare(
        "SELECT id FROM messages
         WHERE mailbox = 'inbox' AND account_id NOT IN (SELECT id FROM accounts WHERE archived_at IS NOT NULL)",
    )?;
    let inbox = statement
        .query_map([], |row| row.get::<_, String>(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    let mut changed_count = 0;
    for message_id in inbox {
        if rule_matches(connection, &rule, &message_id)? {
            apply_rule(connection, &rule, &message_id)?;
            changed_count += 1;
        }
    }
    Ok(changed_count)
}

pub fn remove_rule(connection: &Connection, rule_id: &str) -> Result<()> {
    connection.execute("DELETE FROM rules WHERE id = ?1", params![rule_id])?;
    Ok(())
}

/// Runs every rule on a message that just arrived in the inbox.
pub fn run_rules_on_new_message(connection: &Connection, message_id: &str) -> Result<()> {
    let mut statement =
        connection.prepare_cached("SELECT field, contains, action FROM rules ORDER BY created_at, id")?;
    let rules = statement
        .query_map([], |row| {
            Ok(Rule {
                field: row.get(0)?,
                contains: row.get(1)?,
                action: row.get(2)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    for rule in rules {
        if rule_matches(connection, &rule, message_id)? {
            apply_rule(connection, &rule, message_id)?;
        }
    }
    Ok(())
}

fn rule_matches(connection: &Connection, rule: &Rule, message_id: &str) -> Result<bool> {
    let field_text = match rule.field.as_str() {
        "sender" => "sender_name || ' ' || sender_address",
        "subject" => "subject",
        _ => "recipients || ' ' || recipient_addresses",
    };
    let matches = connection.query_row(
        &format!("SELECT instr(lower({field_text}), ?2) > 0 FROM messages WHERE id = ?1"),
        params![message_id, rule.contains],
        |row| row.get(0),
    )?;
    Ok(matches)
}

fn apply_rule(connection: &Connection, rule: &Rule, message_id: &str) -> Result<()> {
    match rule.action.as_str() {
        "archive" => change_by_rule(connection, message_id, ChangeKind::MoveToMailbox, "archive"),
        "trash" => change_by_rule(connection, message_id, ChangeKind::MoveToMailbox, "trash"),
        "mark_as_read" => change_by_rule(connection, message_id, ChangeKind::SetRead, "true"),
        bundle => {
            connection.execute(
                "UPDATE messages SET bundle_guess = ?2 WHERE id = ?1",
                params![message_id, bundle],
            )?;
            Ok(())
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::database;

    fn new_database() -> Connection {
        let mut connection = Connection::open_in_memory().unwrap();
        database::bring_schema_up_to_date(&mut connection).unwrap();
        connection
            .execute_batch(
                "INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
                 VALUES ('a', 'me@example.com', 'Me', 'demo', '#000', 0);
                 INSERT INTO messages (id, account_id, conversation_id, mailbox, message_id_header,
                                       replied_to_message_ids, sender_name, sender_address, recipients,
                                       subject, preview, received_at, raw_message_file)
                 VALUES ('m1', 'a', 'c1', 'inbox', '<1@x>', '', 'Figma', 'news@figma.com', 'Me',
                         'What''s new', '', 0, ''),
                        ('m2', 'a', 'c2', 'inbox', '<2@x>', '', 'Anna', 'anna@example.com', 'Me',
                         'Invoice for November', '', 0, '');",
            )
            .unwrap();
        connection
    }

    fn mailbox_of(connection: &Connection, message_id: &str) -> String {
        connection
            .query_row(
                "SELECT mailbox FROM messages WHERE id = ?1",
                params![message_id],
                |row| row.get(0),
            )
            .unwrap()
    }

    #[test]
    fn a_new_rule_runs_on_the_inbox_and_reads_like_a_sentence() {
        let connection = new_database();
        let changed = add_rule(
            &connection,
            &NewRule {
                field: "sender".to_owned(),
                contains: "Figma.com ".to_owned(),
                action: "archive".to_owned(),
            },
        )
        .unwrap();
        assert_eq!(changed, 1);
        assert_eq!(mailbox_of(&connection, "m1"), "archive");
        assert_eq!(mailbox_of(&connection, "m2"), "inbox");
        let screen = read_rules_screen(&connection).unwrap();
        assert_eq!(screen.rules[0].when, "When the sender contains “figma.com”");
        assert_eq!(screen.rules[0].then, "Archive it");
    }

    #[test]
    fn rules_run_on_new_mail_and_their_changes_wait_to_sync() {
        let connection = new_database();
        connection
            .execute(
                "INSERT INTO rules (id, field, contains, action, created_at)
                 VALUES ('r1', 'subject', 'invoice', 'mark_as_read', 0)",
                [],
            )
            .unwrap();
        run_rules_on_new_message(&connection, "m2").unwrap();
        let (is_read, waiting): (bool, String) = connection
            .query_row(
                "SELECT is_read, (SELECT state FROM pending_changes WHERE target = 'm2') FROM messages WHERE id = 'm2'",
                [],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )
            .unwrap();
        assert!(is_read);
        assert_eq!(waiting, "waiting");
    }
}
