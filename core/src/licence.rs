//! Scritto starts once a licence code is typed in. A code is the buyer's email
//! address and an Ed25519 signature of it, checked here without any server:
//! "<address in base64url>.<signature in base64url>".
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
use ts_rs::TS;

use crate::settings;

pub const BUY_ADDRESS: &str = "https://scritto.app/buy";

/// The test key's seed; its codes open debug builds only.
pub const TEST_SEED: [u8; 32] = [7; 32];

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct LicenceScreen {
    pub is_licensed: bool,
    /// The address the licence was bought with.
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

/// Returns the address the code was made for.
fn check_code(code: &str) -> Result<String> {
    let wrong_code = || "This licence code isn't right. Please copy it again from your email.";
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
