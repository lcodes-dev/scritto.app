//! Scritto starts once a licence is typed in. Licences are sold on Creem, which
//! emails the buyer a licence key. The key is exchanged once, through Scritto's
//! activation server (it holds the Creem API key, which can't ship in the app),
//! for a licence code that is then checked here without any server. A code is
//! what it was made for and an Ed25519 signature of it:
//! "<text in base64url>.<signature in base64url>".
//!
//! Release builds check against the public key given at build time
//! (SCRITTO_LICENCE_PUBLIC_KEY); without one, no code works. Debug builds use
//! a test key, whose codes only open debug builds.

use anyhow::{Context, Result, bail};
use aws_lc_rs::signature::{ED25519, Ed25519KeyPair, KeyPair, UnparsedPublicKey};
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD as BASE64;
use rusqlite::Connection;
use serde::Serialize;
use serde_json::{Value, json};
use ts_rs::TS;

use crate::settings;

/// The page on scritto.app that logs the buyer in and opens Creem's checkout.
pub const BUY_ADDRESS: &str = match option_env!("SCRITTO_BUY_ADDRESS") {
    Some(address) => address,
    None => "https://scritto.app/buy",
};

/// The scritto.app address that turns a Creem licence key into a licence code.
pub const ACTIVATION_ADDRESS: &str = match option_env!("SCRITTO_LICENCE_ACTIVATION_ADDRESS") {
    Some(address) => address,
    None => "https://scritto.app/api/activate-licence",
};

/// The test key's seed; its codes open debug builds only.
pub const TEST_SEED: [u8; 32] = [7; 32];

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct LicenceScreen {
    pub is_licensed: bool,
    /// What the licence was made for: the buyer's address, or the Creem licence key.
    pub licensed_to: String,
    pub buy_address: String,
}

pub fn read_licence_screen(connection: &Connection) -> Result<LicenceScreen> {
    let code = settings::read_text(connection, "licence_code")?.unwrap_or_default();
    let licensed_to = check_code(&code).unwrap_or_default();
    Ok(LicenceScreen {
        is_licensed: !licensed_to.is_empty(),
        licensed_to,
        buy_address: BUY_ADDRESS.to_owned(),
    })
}

/// Keeps the code if it is right.
pub fn enter_code(connection: &Connection, code: &str) -> Result<()> {
    let code = code.trim();
    check_code(code)?;
    settings::save_text(connection, "licence_code", code)
}

/// Codes have a dot between their two parts; Creem's licence keys have none.
pub fn is_licence_code(typed: &str) -> bool {
    typed.contains('.')
}

/// Activates the Creem licence key for this computer and returns its licence code.
pub async fn activate_licence_key(activation_address: &str, key: &str, computer_name: &str) -> Result<String> {
    let answer = reqwest::Client::new()
        .post(activation_address)
        .json(&json!({ "key": key, "instance_name": computer_name }))
        .send()
        .await
        .context("Scritto couldn't reach its licence server. Check the connection and try again.")?;
    let is_success = answer.status().is_success();
    let body: Value = answer.json().await.unwrap_or_default();
    if !is_success {
        let problem = body["message"]
            .as_str()
            .unwrap_or("This licence key isn't right. Please copy it again from your email.");
        bail!("{problem}");
    }
    body["code"]
        .as_str()
        .map(str::to_owned)
        .context("The licence server gave no licence code.")
}

/// Returns what the code was made for.
fn check_code(code: &str) -> Result<String> {
    let wrong_code = || "This licence key isn't right. Please copy it again from your email.";
    let (address, signature) = code.split_once('.').context(wrong_code())?;
    let address = BASE64.decode(address).ok().context(wrong_code())?;
    let signature = BASE64.decode(signature).ok().context(wrong_code())?;
    let Some(public_key) = public_key() else {
        bail!("This copy of Scritto was built without a licence key, so no code works in it.");
    };
    UnparsedPublicKey::new(&ED25519, public_key)
        .verify(&address, &signature)
        .ok()
        .context(wrong_code())?;
    Ok(String::from_utf8_lossy(&address).into_owned())
}

fn public_key() -> Option<Vec<u8>> {
    if cfg!(debug_assertions) {
        let test_key = Ed25519KeyPair::from_seed_unchecked(&TEST_SEED).ok()?;
        return Some(test_key.public_key().as_ref().to_vec());
    }
    BASE64.decode(option_env!("SCRITTO_LICENCE_PUBLIC_KEY")?).ok()
}

/// A code for `address`, signed with the key whose seed is `seed`.
pub fn make_code(seed: &[u8], address: &str) -> Result<String> {
    let key = Ed25519KeyPair::from_seed_unchecked(seed)
        .ok()
        .context("That isn't a signing key.")?;
    let signature = key.sign(address.as_bytes());
    Ok(format!(
        "{}.{}",
        BASE64.encode(address),
        BASE64.encode(signature.as_ref())
    ))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_code_signed_with_the_key_opens_scritto_for_its_address_and_a_changed_one_does_not() {
        let code = make_code(&TEST_SEED, "anna@example.com").unwrap();
        assert_eq!(check_code(&code).unwrap(), "anna@example.com");

        let (_, signature) = code.split_once('.').unwrap();
        let changed = format!("{}.{signature}", BASE64.encode("marco@example.com"));
        assert!(check_code(&changed).is_err());
        assert!(check_code("hello").is_err());
    }
}
