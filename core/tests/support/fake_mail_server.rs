//! A small IMAP server for tests. It keeps mail in memory and acts either
//! like a usual IMAP server (one folder per message) or like Gmail (labels,
//! with All Mail holding everything that isn't in Trash or Spam).

use std::collections::{BTreeSet, HashMap};
use std::sync::{Arc, Mutex};

use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};
use tokio::sync::Notify;

pub const PASSWORD: &str = "correct horse";

const ALL_MAIL: &str = "[Gmail]/All Mail";

#[derive(Clone)]
pub struct FakeMailServer {
    pub port: u16,
    mail: Arc<Mutex<Mail>>,
    new_mail: Arc<Notify>,
}

struct Mail {
    acts_like_gmail: bool,
    /// Folder name and special-use attribute.
    folders: Vec<(String, &'static str)>,
    messages: Vec<StoredMessage>,
    /// Folder memberships, each with its UID: (folder, message number) -> UID.
    uids: HashMap<(String, usize), u32>,
    next_uid: HashMap<String, u32>,
    change_number: u64,
}

struct StoredMessage {
    message_id: String,
    raw: Vec<u8>,
    labels: BTreeSet<String>,
    is_read: bool,
    change_number: u64,
}

impl FakeMailServer {
    pub async fn start(acts_like_gmail: bool) -> FakeMailServer {
        let folders = if acts_like_gmail {
            vec![
                ("INBOX".to_owned(), ""),
                ("[Gmail]".to_owned(), "\\Noselect"),
                ("[Gmail]/Sent Mail".to_owned(), "\\Sent"),
                ("[Gmail]/Trash".to_owned(), "\\Trash"),
                ("[Gmail]/Spam".to_owned(), "\\Junk"),
                (ALL_MAIL.to_owned(), "\\All"),
            ]
        } else {
            vec![
                ("INBOX".to_owned(), ""),
                ("Sent".to_owned(), "\\Sent"),
                ("Trash".to_owned(), "\\Trash"),
                ("Junk".to_owned(), "\\Junk"),
                ("Archive".to_owned(), "\\Archive"),
            ]
        };
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let server = FakeMailServer {
            port: listener.local_addr().unwrap().port(),
            mail: Arc::new(Mutex::new(Mail {
                acts_like_gmail,
                folders,
                messages: Vec::new(),
                uids: HashMap::new(),
                next_uid: HashMap::new(),
                change_number: 1,
            })),
            new_mail: Arc::new(Notify::new()),
        };
        let accepting = server.clone();
        tokio::spawn(async move {
            while let Ok((stream, _)) = listener.accept().await {
                let connection = accepting.clone();
                tokio::spawn(async move { connection.serve(stream).await });
            }
        });
        server
    }

    /// Delivers an email with this Message-ID into a folder.
    pub fn deliver(&self, folder: &str, message_id: &str, subject: &str) {
        let raw = format!(
            "From: Anna Ferri <anna@example.com>\r\nTo: me@example.com\r\nSubject: {subject}\r\n\
             Date: Thu, 03 Dec 2026 09:00:00 +0000\r\nMessage-ID: <{message_id}>\r\n\r\nHello!\r\n"
        );
        self.store(folder, raw.into_bytes());
    }

    fn store(&self, folder: &str, raw: Vec<u8>) {
        let text = String::from_utf8_lossy(&raw);
        let message_id = text
            .split_once("Message-ID: <")
            .and_then(|(_, rest)| rest.split_once('>'))
            .map(|(message_id, _)| message_id.to_owned())
            .unwrap_or_default();
        let mut mail = self.mail.lock().unwrap();
        mail.change_number += 1;
        let change_number = mail.change_number;
        mail.messages.push(StoredMessage {
            message_id,
            raw,
            labels: BTreeSet::from([folder.to_owned()]),
            is_read: false,
            change_number,
        });
        mail.number_the_folders();
        drop(mail);
        self.new_mail.notify_waiters();
    }

    /// What another device does: moves a message between folders.
    pub fn move_message(&self, message_id: &str, from_folder: &str, to_folder: &str) {
        let mut mail = self.mail.lock().unwrap();
        let number = mail.number_of(message_id);
        mail.move_message(number, from_folder, to_folder);
    }

    pub fn set_read(&self, message_id: &str, is_read: bool) {
        let mut mail = self.mail.lock().unwrap();
        let number = mail.number_of(message_id);
        mail.set_read(number, is_read);
    }

    pub fn is_read(&self, message_id: &str) -> bool {
        let mail = self.mail.lock().unwrap();
        mail.messages[mail.number_of(message_id)].is_read
    }

    /// The folders a message is in, All Mail included.
    pub fn folders_of(&self, message_id: &str) -> Vec<String> {
        let mail = self.mail.lock().unwrap();
        let number = mail.number_of(message_id);
        let mut folders: Vec<String> = mail
            .uids
            .keys()
            .filter(|(_, member)| *member == number)
            .map(|(folder, _)| folder.clone())
            .collect();
        folders.sort();
        folders
    }

    async fn serve(self, stream: TcpStream) {
        stream.set_nodelay(true).unwrap();
        let (reader, mut writer) = stream.into_split();
        let mut lines = BufReader::new(reader).lines();
        let mut selected_folder = String::new();
        writer.write_all(b"* OK fake mail server ready\r\n").await.unwrap();
        while let Ok(Some(line)) = lines.next_line().await {
            let words = split_into_words(&line);
            let (tag, command) = (
                words[0].clone(),
                words.get(1).map(|word| word.to_uppercase()).unwrap_or_default(),
            );
            let arguments = &words[2.min(words.len())..];
            let reply = match command.as_str() {
                "CAPABILITY" => "* CAPABILITY IMAP4rev1 IDLE MOVE CONDSTORE UIDPLUS SPECIAL-USE\r\n".to_owned(),
                "LOGIN" if unquote(&arguments[1]) == PASSWORD => String::new(),
                "LOGIN" => {
                    writer
                        .write_all(format!("{tag} NO [AUTHENTICATIONFAILED] wrong password\r\n").as_bytes())
                        .await
                        .unwrap();
                    continue;
                }
                "LIST" => self.list(),
                "SELECT" | "EXAMINE" => {
                    selected_folder = unquote(&arguments[0]);
                    self.select(&selected_folder)
                }
                "CREATE" => {
                    self.mail.lock().unwrap().folders.push((unquote(&arguments[0]), ""));
                    String::new()
                }
                "APPEND" => {
                    let folder = unquote(&arguments[0]);
                    let size_in_bytes: usize = arguments.last().unwrap().trim_matches(['{', '}']).parse().unwrap();
                    writer.write_all(b"+ go ahead\r\n").await.unwrap();
                    let mut raw = vec![0; size_in_bytes];
                    lines.get_mut().read_exact(&mut raw).await.unwrap();
                    let _end_of_line = lines.next_line().await;
                    self.store(&folder, raw);
                    String::new()
                }
                "UID" => self.uid_command(&selected_folder, arguments),
                "EXPUNGE" => String::new(),
                "NOOP" => String::new(),
                "IDLE" => {
                    writer.write_all(b"+ idling\r\n").await.unwrap();
                    let new_mail = self.new_mail.notified();
                    tokio::select! {
                        _ = new_mail => {
                            let count = self.mail.lock().unwrap().messages_in(&selected_folder).len();
                            writer.write_all(format!("* {count} EXISTS\r\n").as_bytes()).await.unwrap();
                            let _done = lines.next_line().await;
                        }
                        _done = lines.next_line() => {}
                    }
                    String::new()
                }
                "LOGOUT" => {
                    writer
                        .write_all(format!("* BYE\r\n{tag} OK LOGOUT completed\r\n").as_bytes())
                        .await
                        .unwrap();
                    return;
                }
                other => {
                    writer
                        .write_all(format!("{tag} BAD unknown command {other}\r\n").as_bytes())
                        .await
                        .unwrap();
                    continue;
                }
            };
            writer.write_all(reply.as_bytes()).await.unwrap();
            writer
                .write_all(format!("{tag} OK {command} completed\r\n").as_bytes())
                .await
                .unwrap();
        }
    }

    fn list(&self) -> String {
        let mail = self.mail.lock().unwrap();
        mail.folders
            .iter()
            .map(|(name, attribute)| format!("* LIST (\\HasNoChildren {attribute}) \"/\" \"{name}\"\r\n"))
            .collect()
    }

    fn select(&self, folder: &str) -> String {
        let mut mail = self.mail.lock().unwrap();
        let count = mail.messages_in(folder).len();
        let next_uid = *mail.next_uid.entry(folder.to_owned()).or_insert(1);
        format!(
            "* {count} EXISTS\r\n* OK [UIDVALIDITY 7] ok\r\n* OK [UIDNEXT {next_uid}] ok\r\n\
             * OK [HIGHESTMODSEQ {}] ok\r\n",
            mail.change_number
        )
    }

    fn uid_command(&self, folder: &str, arguments: &[String]) -> String {
        let mut mail = self.mail.lock().unwrap();
        let members = mail.messages_in(folder);
        let subcommand = arguments[0].to_uppercase();
        if subcommand == "SEARCH" {
            let wanted_header = arguments
                .get(3)
                .map(|id| unquote(id).trim_matches(['<', '>']).to_owned());
            let uids: Vec<String> = members
                .iter()
                .filter(|(_, number)| match &wanted_header {
                    Some(message_id) => mail.messages[*number].message_id == *message_id,
                    None => true,
                })
                .map(|(uid, _)| uid.to_string())
                .collect();
            return format!(
                "* SEARCH{}\r\n",
                uids.iter().map(|uid| format!(" {uid}")).collect::<String>()
            );
        }

        let chosen: Vec<(usize, u32, usize)> = members
            .iter()
            .enumerate()
            .filter(|(_, (uid, _))| uid_set_contains(&arguments[1], *uid))
            .map(|(index, (uid, number))| (index + 1, *uid, *number))
            .collect();
        match subcommand.as_str() {
            "FETCH" => {
                let items = arguments[2].to_uppercase();
                let changed_since: u64 = arguments
                    .get(3)
                    .and_then(|modifier| {
                        modifier
                            .trim_matches(['(', ')'])
                            .split_whitespace()
                            .nth(1)?
                            .parse()
                            .ok()
                    })
                    .unwrap_or(0);
                let mut reply = String::new();
                for (sequence_number, uid, number) in chosen {
                    let message = &mail.messages[number];
                    if message.change_number <= changed_since {
                        continue;
                    }
                    let flags = if message.is_read { "\\Seen" } else { "" };
                    let mut attributes = format!("UID {uid} FLAGS ({flags}) MODSEQ ({})", message.change_number);
                    if items.contains("ENVELOPE") {
                        attributes += &format!(
                            " ENVELOPE (NIL NIL NIL NIL NIL NIL NIL NIL NIL \"<{}>\")",
                            message.message_id
                        );
                    }
                    if items.contains("BODY.PEEK[]") {
                        let raw = String::from_utf8_lossy(&message.raw);
                        attributes += &format!(" BODY[] {{{}}}\r\n{raw}", message.raw.len());
                    }
                    reply += &format!("* {sequence_number} FETCH ({attributes})\r\n");
                }
                reply
            }
            "STORE" => {
                let is_read = arguments[2].starts_with('+');
                let marks_deleted = arguments[3].contains("Deleted");
                for (_, _, number) in chosen {
                    if marks_deleted {
                        mail.remove_label(number, folder);
                    } else {
                        mail.set_read(number, is_read);
                    }
                }
                String::new()
            }
            "MOVE" | "COPY" => {
                let to_folder = unquote(&arguments[2]);
                for (_, _, number) in chosen {
                    if subcommand == "MOVE" {
                        mail.move_message(number, folder, &to_folder);
                    } else {
                        mail.copy_message(number, &to_folder);
                    }
                }
                String::new()
            }
            _ => String::new(),
        }
    }
}

impl Mail {
    fn number_of(&self, message_id: &str) -> usize {
        self.messages
            .iter()
            .position(|message| message.message_id == message_id)
            .unwrap()
    }

    /// (UID, message number) of every message in a folder, by UID.
    fn messages_in(&self, folder: &str) -> Vec<(u32, usize)> {
        let mut members: Vec<(u32, usize)> = self
            .uids
            .iter()
            .filter(|((member_folder, _), _)| member_folder == folder)
            .map(|((_, number), uid)| (*uid, *number))
            .collect();
        members.sort();
        members
    }

    fn set_read(&mut self, number: usize, is_read: bool) {
        self.change_number += 1;
        self.messages[number].is_read = is_read;
        self.messages[number].change_number = self.change_number;
    }

    fn copy_message(&mut self, number: usize, to_folder: &str) {
        if to_folder != ALL_MAIL {
            self.messages[number].labels.insert(to_folder.to_owned());
        }
        if self.acts_like_gmail && (to_folder.ends_with("Trash") || to_folder.ends_with("Spam")) {
            self.messages[number].labels = BTreeSet::from([to_folder.to_owned()]);
        }
        self.number_the_folders();
    }

    fn move_message(&mut self, number: usize, from_folder: &str, to_folder: &str) {
        self.copy_message(number, to_folder);
        self.remove_label(number, from_folder);
    }

    fn remove_label(&mut self, number: usize, folder: &str) {
        self.messages[number].labels.remove(folder);
        self.number_the_folders();
    }

    /// Gives new folder memberships a UID and drops the ones that ended.
    fn number_the_folders(&mut self) {
        let mut memberships: Vec<(String, usize)> = Vec::new();
        for (number, message) in self.messages.iter().enumerate() {
            for label in &message.labels {
                memberships.push((label.clone(), number));
            }
            let is_in_all_mail = !message
                .labels
                .iter()
                .any(|label| label.ends_with("Trash") || label.ends_with("Spam"));
            if self.acts_like_gmail && is_in_all_mail {
                memberships.push((ALL_MAIL.to_owned(), number));
            }
        }
        self.uids.retain(|membership, _| memberships.contains(membership));
        for membership in memberships {
            if !self.uids.contains_key(&membership) {
                let next_uid = self.next_uid.entry(membership.0.clone()).or_insert(1);
                self.uids.insert(membership, *next_uid);
                *next_uid += 1;
            }
        }
    }
}

fn uid_set_contains(uid_set: &str, uid: u32) -> bool {
    uid_set.split(',').any(|range| match range.split_once(':') {
        Some((first, "*")) => uid >= first.parse().unwrap(),
        Some((first, last)) => (first.parse().unwrap()..=last.parse().unwrap()).contains(&uid),
        None => range.parse() == Ok(uid),
    })
}

/// Splits a command into words, keeping "quoted strings" and (lists) whole.
fn split_into_words(line: &str) -> Vec<String> {
    let mut words = Vec::new();
    let mut word = String::new();
    let (mut in_quotes, mut depth) = (false, 0);
    for character in line.chars() {
        match character {
            '"' => in_quotes = !in_quotes,
            '(' | '[' if !in_quotes => depth += 1,
            ')' | ']' if !in_quotes => depth -= 1,
            ' ' if !in_quotes && depth == 0 => {
                if !word.is_empty() {
                    words.push(std::mem::take(&mut word));
                }
                continue;
            }
            _ => {}
        }
        word.push(character);
    }
    if !word.is_empty() {
        words.push(word);
    }
    words
}

fn unquote(word: &str) -> String {
    word.trim_matches('"').replace("\\\"", "\"").replace("\\\\", "\\")
}
