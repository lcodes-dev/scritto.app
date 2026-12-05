//! Unsubscribing from a list with the List-Unsubscribe header (RFC 2369). The
//! one-click way (RFC 8058) is a POST that needs nothing from the person; an
//! email address gets an email; a web page can only be opened in the browser.

use anyhow::{Result, bail};
use mail_parser::Message;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;
use url::Url;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct UnsubscribeResult {
    pub confirmation: String,
    /// The list only offers a web page: the app opens it in the browser.
    pub web_page_to_open: Option<String>,
}

#[derive(Debug, Clone, PartialEq)]
pub enum UnsubscribeWay {
    OneClick { address: String },
    Email { to: String, subject: String, body: String },
    WebPage { address: String },
}

pub struct ListEmail {
    pub message_id: String,
    pub sender_address: String,
    pub sender_name: String,
}

/// The conversation's newest email that wasn't sent by the person.
pub fn read_newest_list_email(connection: &Connection, conversation_id: &str) -> Result<ListEmail> {
    Ok(connection.query_row(
        "SELECT id, sender_address, sender_name FROM messages
         WHERE conversation_id = ?1 AND mailbox != 'trash'
           AND sender_address NOT IN (SELECT email_address FROM accounts)
         ORDER BY received_at DESC LIMIT 1",
        params![conversation_id],
        |row| {
            Ok(ListEmail {
                message_id: row.get(0)?,
                sender_address: row.get(1)?,
                sender_name: row.get(2)?,
            })
        },
    )?)
}

pub fn record_unsubscribed_sender(connection: &Connection, sender_address: &str) -> Result<()> {
    connection.execute(
        "INSERT OR REPLACE INTO unsubscribed_senders (sender_address, unsubscribed_at) VALUES (?1, unixepoch())",
        params![sender_address.to_lowercase()],
    )?;
    Ok(())
}

pub fn unsubscribe_way(parsed: &Message) -> Option<UnsubscribeWay> {
    let header = |name: &str| {
        let header = parsed.headers().get(name)?;
        Some(String::from_utf8_lossy(header.raw_value()).into_owned())
    };
    let addresses: Vec<Url> = header("List-Unsubscribe")?
        .split(',')
        .filter_map(|part| part.trim().strip_prefix('<')?.strip_suffix('>').map(str::trim))
        .filter_map(|address| Url::parse(address).ok())
        .collect();
    let web_address = addresses.iter().find(|address| address.scheme() == "https");
    let email_address = addresses.iter().find(|address| address.scheme() == "mailto");
    let offers_one_click =
        header("List-Unsubscribe-Post").is_some_and(|value| value.trim() == "List-Unsubscribe=One-Click");

    if let Some(address) = web_address.filter(|_| offers_one_click) {
        return Some(UnsubscribeWay::OneClick {
            address: address.to_string(),
        });
    }
    if let Some(address) = email_address {
        let field = |name: &str| {
            address
                .query_pairs()
                .find(|(key, _)| key.eq_ignore_ascii_case(name))
                .map(|(_, value)| value.into_owned())
        };
        return Some(UnsubscribeWay::Email {
            to: address.path().to_owned(),
            subject: field("subject").unwrap_or_else(|| "Unsubscribe".to_owned()),
            body: field("body").unwrap_or_else(|| "Unsubscribe".to_owned()),
        });
    }
    web_address.map(|address| UnsubscribeWay::WebPage {
        address: address.to_string(),
    })
}

pub async fn unsubscribe_with_one_click(address: &str) -> Result<()> {
    let response = reqwest::Client::new()
        .post(address)
        .form(&[("List-Unsubscribe", "One-Click")])
        .timeout(std::time::Duration::from_secs(20))
        .send()
        .await?;
    if !response.status().is_success() {
        bail!("The list didn't accept the unsubscribe ({}).", response.status());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use mail_parser::MessageParser;

    use super::*;

    fn way(headers: &str) -> Option<UnsubscribeWay> {
        let raw = format!("From: letters@news.example\r\n{headers}Subject: Hi\r\n\r\nHello\r\n");
        unsubscribe_way(&MessageParser::default().parse(raw.as_bytes()).unwrap())
    }

    #[test]
    fn one_click_comes_first_then_an_email_then_the_web_page() {
        let both = "List-Unsubscribe: <mailto:leave@news.example?subject=stop>, <https://news.example/u?id=7>\r\n";
        assert_eq!(
            way(&format!("{both}List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n")),
            Some(UnsubscribeWay::OneClick {
                address: "https://news.example/u?id=7".to_owned()
            })
        );
        assert_eq!(
            way(both),
            Some(UnsubscribeWay::Email {
                to: "leave@news.example".to_owned(),
                subject: "stop".to_owned(),
                body: "Unsubscribe".to_owned()
            })
        );
        assert_eq!(
            way("List-Unsubscribe: <https://news.example/u>\r\n"),
            Some(UnsubscribeWay::WebPage {
                address: "https://news.example/u".to_owned()
            })
        );
        assert_eq!(way(""), None);
    }
}
