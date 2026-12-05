//! Exports an account's mail as one mbox file, the format other mail apps
//! import: every message after a "From " line, with lines in the message that
//! start with "From " (after any ">") given one more ">" so they don't split it.

use std::fs::File;
use std::io::{BufWriter, Write};
use std::path::Path;

use anyhow::Result;
use jiff::Timestamp;
use rusqlite::{Connection, params};

use crate::conversation::read_saved_message;

/// Returns how many messages were written. Trashed mail is left out.
pub fn export_mbox(connection: &Connection, vault_folder: &Path, account_id: &str, mbox_file: &Path) -> Result<usize> {
    let mut statement = connection.prepare(
        "SELECT sender_address, received_at, raw_message_file FROM messages
         WHERE account_id = ?1 AND mailbox != 'trash' ORDER BY received_at",
    )?;
    let messages = statement
        .query_map(params![account_id], |row| {
            Ok((
                row.get::<_, String>(0)?,
                row.get::<_, i64>(1)?,
                row.get::<_, String>(2)?,
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    let mut mbox = BufWriter::new(File::create(mbox_file)?);
    for (sender_address, received_at, raw_message_file) in &messages {
        let raw_message = read_saved_message(vault_folder, raw_message_file)?;
        write_message(&mut mbox, sender_address, *received_at, &raw_message)?;
    }
    mbox.flush()?;
    Ok(messages.len())
}

fn write_message(mbox: &mut impl Write, sender_address: &str, received_at: i64, raw_message: &[u8]) -> Result<()> {
    let date = Timestamp::from_second(received_at)?.strftime("%a %b %e %H:%M:%S %Y");
    let sender = if sender_address.is_empty() {
        "MAILER-DAEMON"
    } else {
        sender_address
    };
    writeln!(mbox, "From {sender} {date}")?;
    for line in raw_message.split_inclusive(|byte| *byte == b'\n') {
        let line = line.strip_suffix(b"\n").unwrap_or(line);
        let line = line.strip_suffix(b"\r").unwrap_or(line);
        if line
            .iter()
            .skip_while(|byte| **byte == b'>')
            .take(5)
            .eq(b"From ".iter())
        {
            mbox.write_all(b">")?;
        }
        mbox.write_all(line)?;
        mbox.write_all(b"\n")?;
    }
    mbox.write_all(b"\n")?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn lines_starting_with_from_get_one_more_quote() {
        let mut mbox = Vec::new();
        let message = b"Subject: Hi\r\n\r\nFrom here on\r\n>From the start\r\nAll fine\r\n";
        write_message(&mut mbox, "anna@example.com", 0, message).unwrap();
        assert_eq!(
            String::from_utf8(mbox).unwrap(),
            "From anna@example.com Thu Jan  1 00:00:00 1970\nSubject: Hi\n\n>From here on\n>>From the start\nAll fine\n\n"
        );
    }
}
