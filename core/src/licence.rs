//! Scritto opens for 7 days of trial, then needs a licence. Licences are sold
//! on Creem, which gives the buyer a licence key. Scritto's licence server
//! (scritto.app, which holds the Creem API key that can't ship in the app)
//! turns the key, or a request for the trial, into a licence code for this
//! computer, which is then checked here without any server. A code is what it
//! allows and an Ed25519 signature of it:
//! "<text in base64url>.<signature in base64url>". The text is JSON
//! {"for", "computer"?, "until"?}; plain text (codes made by hand) is for any
//! computer, for ever.
//!
//! Release builds check against the public key given at build time
//! (SCRITTO_LICENCE_PUBLIC_KEY); without one, no code works. Debug builds use
//! a test key, whose codes only open debug builds.

use anyhow::{Context, Result, bail};
use aws_lc_rs::signature::{ED25519, Ed25519KeyPair, KeyPair, UnparsedPublicKey};
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD as BASE64;
use rusqlite::Connection;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use sha2::{Digest, Sha256};
use ts_rs::TS;

use crate::settings;

/// The page on scritto.app that opens Creem's checkout.
pub const BUY_ADDRESS: &str = match option_env!("SCRITTO_BUY_ADDRESS") {
    Some(address) => address,
    None => "https://scritto.app/buy",
};

/// Scritto's licence server. For development, run server/ locally and build
/// with SCRITTO_LICENCE_SERVER=http://localhost:8000.
pub const LICENCE_SERVER: &str = match option_env!("SCRITTO_LICENCE_SERVER") {
    Some(address) => address,
    None => "https://scritto.app",
};

/// The test key's seed; its codes open debug builds only.
pub const TEST_SEED: [u8; 32] = [7; 32];

const DAY_IN_SECONDS: i64 = 24 * 60 * 60;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct LicenceScreen {
    /// Bought, or in the trial.
    pub is_licensed: bool,
    /// The licence key or address the licence was made for; empty in the trial.
    pub licensed_to: String,
    pub trial_days_left: Option<i32>,
    pub has_trial_ended: bool,
    pub buy_address: String,
}

/// What a code allows.
#[derive(Debug, Deserialize)]
struct Grant {
    #[serde(rename = "for")]
    for_whom: String,
    #[serde(default)]
    computer: String,
    /// Unix time; 0 is for ever.
    #[serde(default)]
    until: i64,
}

impl Grant {
    fn is_trial(&self) -> bool {
        self.until != 0
    }
}

pub fn read_licence_screen(connection: &Connection, now: i64, computer: &str) -> Result<LicenceScreen> {
    let code = settings::read_text(connection, "licence_code")?.unwrap_or_default();
    let mut screen = LicenceScreen {
        is_licensed: false,
        licensed_to: String::new(),
        trial_days_left: None,
        has_trial_ended: false,
        buy_address: BUY_ADDRESS.to_owned(),
    };
    let Ok(grant) = check_code(&code, computer) else {
        return Ok(screen);
    };
    if !grant.is_trial() {
        screen.is_licensed = true;
        screen.licensed_to = grant.for_whom;
        return Ok(screen);
    }
    // Turning the clock back doesn't give the trial more days.
    let latest_time_seen = latest_time_seen(connection)?.max(now);
    if latest_time_seen >= grant.until {
        screen.has_trial_ended = true;
    } else {
        screen.is_licensed = true;
        screen.trial_days_left = Some(((grant.until - latest_time_seen + DAY_IN_SECONDS - 1) / DAY_IN_SECONDS) as i32);
    }
    Ok(screen)
}

pub fn remember_time_seen(connection: &Connection, now: i64) -> Result<()> {
    if now > latest_time_seen(connection)? {
        settings::save_text(connection, "latest_time_seen", &now.to_string())?;
    }
    Ok(())
}

fn latest_time_seen(connection: &Connection) -> Result<i64> {
    Ok(settings::read_text(connection, "latest_time_seen")?
        .and_then(|time| time.parse().ok())
        .unwrap_or(0))
}

/// Keeps the code if it is right for this computer.
pub fn enter_code(connection: &Connection, code: &str, computer: &str) -> Result<()> {
    let code = code.trim();
    check_code(code, computer)?;
    settings::save_text(connection, "licence_code", code)
}

/// Codes have a dot between their two parts; Creem's licence keys have none.
pub fn is_licence_code(typed: &str) -> bool {
    typed.contains('.')
}

/// Activates the Creem licence key for this computer and returns its licence code.
pub async fn activate_licence_key(
    licence_server: &str,
    key: &str,
    computer_name: &str,
    computer: &str,
) -> Result<String> {
    ask_licence_server(
        &format!("{licence_server}/api/activate-licence"),
        json!({ "key": key, "instance_name": computer_name, "computer": computer }),
    )
    .await
}

/// Returns the trial's code for this computer. The server gives each computer
/// one trial, so asking again returns the same days.
pub async fn start_trial(licence_server: &str, computer: &str) -> Result<String> {
    ask_licence_server(
        &format!("{licence_server}/api/start-trial"),
        json!({ "computer": computer }),
    )
    .await
}

async fn ask_licence_server(address: &str, request: Value) -> Result<String> {
    let answer = reqwest::Client::new()
        .post(address)
        .json(&request)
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

fn check_code(code: &str, computer: &str) -> Result<Grant> {
    let wrong_code = || "This licence key isn't right. Please copy it again from your email.";
    let (text, signature) = code.split_once('.').context(wrong_code())?;
    let text = BASE64.decode(text).ok().context(wrong_code())?;
    let signature = BASE64.decode(signature).ok().context(wrong_code())?;
    let Some(public_key) = public_key() else {
        bail!("This copy of Scritto was built without a licence key, so no code works in it.");
    };
    UnparsedPublicKey::new(&ED25519, public_key)
        .verify(&text, &signature)
        .ok()
        .context(wrong_code())?;
    let grant = if text.starts_with(b"{") {
        serde_json::from_slice(&text).ok().context(wrong_code())?
    } else {
        Grant {
            for_whom: String::from_utf8_lossy(&text).into_owned(),
            computer: String::new(),
            until: 0,
        }
    };
    if !grant.computer.is_empty() && grant.computer != computer {
        bail!("This licence code was made for another computer. Type your licence key instead.");
    }
    Ok(grant)
}

fn public_key() -> Option<Vec<u8>> {
    if cfg!(debug_assertions) {
        let test_key = Ed25519KeyPair::from_seed_unchecked(&TEST_SEED).ok()?;
        return Some(test_key.public_key().as_ref().to_vec());
    }
    BASE64.decode(option_env!("SCRITTO_LICENCE_PUBLIC_KEY")?).ok()
}

/// A code for `text`, signed with the key whose seed is `seed`.
pub fn make_code(seed: &[u8], text: &str) -> Result<String> {
    let key = Ed25519KeyPair::from_seed_unchecked(seed)
        .ok()
        .context("That isn't a signing key.")?;
    let signature = key.sign(text.as_bytes());
    Ok(format!("{}.{}", BASE64.encode(text), BASE64.encode(signature.as_ref())))
}

/// Names this computer to the licence server without saying anything about
/// it: a hash of the id the system gives the hardware (the Mac's platform UUID,
/// Linux's machine-id). Without one, a random id kept in the settings.
pub fn this_computer(connection: &Connection) -> Result<String> {
    let hardware_id = if cfg!(target_os = "macos") {
        std::process::Command::new("ioreg")
            .args(["-rd1", "-c", "IOPlatformExpertDevice"])
            .output()
            .ok()
            .and_then(|output| {
                let listing = String::from_utf8_lossy(&output.stdout).into_owned();
                let line = listing
                    .lines()
                    .find(|line| line.contains("\"IOPlatformUUID\""))?
                    .to_owned();
                Some(line.rsplit('"').nth(1)?.to_owned())
            })
    } else {
        ["/etc/machine-id", "/var/lib/dbus/machine-id"]
            .iter()
            .find_map(|path| std::fs::read_to_string(path).ok())
            .map(|id| id.trim().to_owned())
    };
    let hardware_id = match hardware_id.filter(|id| !id.is_empty()) {
        Some(id) => id,
        None => match settings::read_text(connection, "random_computer_id")? {
            Some(id) => id,
            None => {
                let mut random = [0u8; 16];
                getrandom::fill(&mut random)?;
                let id = BASE64.encode(random);
                settings::save_text(connection, "random_computer_id", &id)?;
                id
            }
        },
    };
    let hash = Sha256::digest(format!("scritto computer {hardware_id}"));
    Ok(BASE64.encode(&hash[..18]))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_code_signed_with_the_key_opens_scritto_for_its_text_and_a_changed_one_does_not() {
        let code = make_code(&TEST_SEED, "anna@example.com").unwrap();
        assert_eq!(check_code(&code, "any").unwrap().for_whom, "anna@example.com");

        let (_, signature) = code.split_once('.').unwrap();
        let changed = format!("{}.{signature}", BASE64.encode("marco@example.com"));
        assert!(check_code(&changed, "any").is_err());
        assert!(check_code("hello", "any").is_err());
    }

    #[test]
    fn a_code_for_one_computer_does_not_open_another() {
        let code = make_code(&TEST_SEED, r#"{"for":"SCRT-1","computer":"computer-1"}"#).unwrap();
        assert_eq!(check_code(&code, "computer-1").unwrap().for_whom, "SCRT-1");
        assert_eq!(
            check_code(&code, "computer-2").unwrap_err().to_string(),
            "This licence code was made for another computer. Type your licence key instead."
        );
    }
}
