//! Brand logos (BIMI): a domain can publish its logo in DNS. The logo is only
//! shown when the email passed DMARC, so nobody can borrow another brand's logo.

use anyhow::{Result, bail};
use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use hickory_resolver::TokioResolver;
use rusqlite::{Connection, OptionalExtension, params};

use crate::remote_images::public_internet_client;

const LARGEST_LOGO_IN_BYTES: usize = 32 * 1024;

pub enum BrandLogo {
    NotLookedUpYet,
    Known(Option<String>),
}

pub fn read_brand_logo(connection: &Connection, domain: &str) -> Result<BrandLogo> {
    let logo: Option<Option<String>> = connection
        .query_row(
            "SELECT logo_data_address FROM brand_logos WHERE domain = ?1",
            params![domain],
            |row| row.get(0),
        )
        .optional()?;
    Ok(match logo {
        Some(logo) => BrandLogo::Known(logo),
        None => BrandLogo::NotLookedUpYet,
    })
}

/// The logo of the sender's domain as a list shows it: only for an email that passed DMARC.
pub const LOGO_OF_VERIFIED_SENDER: &str = "(SELECT logo_data_address FROM brand_logos
      WHERE newest.sender_is_verified AND brand_logos.domain = substr(newest.sender_address, instr(newest.sender_address, '@') + 1))";

/// An email passed DMARC when the receiving server says so.
pub fn sender_passed_dmarc(parsed: &mail_parser::Message) -> bool {
    parsed
        .headers()
        .get("Authentication-Results")
        .is_some_and(|header| String::from_utf8_lossy(header.raw_value()).to_lowercase().contains("dmarc=pass"))
}

/// Domains of verified senders in the inbox whose logo was never looked up, a few at a time.
pub fn read_domains_to_look_up(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare(
        "SELECT DISTINCT substr(sender_address, instr(sender_address, '@') + 1) AS domain FROM messages
         WHERE sender_is_verified AND mailbox = 'inbox'
           AND domain NOT IN (SELECT domain FROM brand_logos)
         LIMIT 10",
    )?;
    let domains = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(domains)
}

pub fn save_brand_logo(connection: &Connection, domain: &str, logo: Option<&str>) -> Result<()> {
    connection.execute(
        "INSERT OR REPLACE INTO brand_logos (domain, logo_data_address) VALUES (?1, ?2)",
        params![domain, logo],
    )?;
    Ok(())
}

/// The logo as a data address, or None when the domain publishes none.
pub async fn look_up_brand_logo(domain: &str) -> Result<Option<String>> {
    let resolver = TokioResolver::builder_tokio()?.build()?;
    let Ok(lookup) = resolver.txt_lookup(format!("default._bimi.{domain}.")).await else {
        return Ok(None);
    };
    let Some(logo_address) = lookup
        .answers()
        .iter()
        .find_map(|record| logo_address_in_bimi_record(&record.data.to_string()))
    else {
        return Ok(None);
    };

    let mut response = public_internet_client()?
        .get(&logo_address)
        .send()
        .await?
        .error_for_status()?;
    let mut logo = Vec::new();
    while let Some(chunk) = response.chunk().await? {
        logo.extend_from_slice(&chunk);
        if logo.len() > LARGEST_LOGO_IN_BYTES {
            bail!("the logo of {domain} is too large");
        }
    }
    if !String::from_utf8_lossy(&logo).contains("<svg") {
        bail!("the logo of {domain} is not an SVG image");
    }
    Ok(Some(format!("data:image/svg+xml;base64,{}", BASE64.encode(logo))))
}

/// A BIMI record looks like `v=BIMI1; l=https://example.com/logo.svg; a=...`.
fn logo_address_in_bimi_record(record: &str) -> Option<String> {
    let mut tags = record.split(';').map(str::trim);
    if !tags.next()?.eq_ignore_ascii_case("v=BIMI1") {
        return None;
    }
    tags.find_map(|tag| tag.strip_prefix("l="))
        .filter(|address| address.starts_with("https://"))
        .map(str::to_owned)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_logo_address_is_read_from_a_bimi_record() {
        assert_eq!(
            logo_address_in_bimi_record("v=BIMI1; l=https://shop.example/logo.svg; a=https://shop.example/vmc.pem"),
            Some("https://shop.example/logo.svg".to_owned())
        );
    }

    #[test]
    fn records_without_a_secure_logo_address_have_no_logo() {
        for record in ["v=BIMI1; l=", "v=BIMI1; l=http://shop.example/logo.svg", "v=spf1 -all"] {
            assert_eq!(logo_address_in_bimi_record(record), None, "{record}");
        }
    }
}
