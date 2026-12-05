use std::collections::HashMap;
use std::sync::Mutex;

use anyhow::{Context, Result};

const KEYCHAIN_SERVICE: &str = "app.scritto.mail";

/// Passwords and sign-in tokens, one per account. They live in the system's
/// keychain (macOS Keychain, or the Secret Service on Linux), never in the
/// database.
pub enum Secrets {
    Keychain,
    /// For tests and throwaway profiles: forgotten when the app quits.
    InMemory(Mutex<HashMap<String, String>>),
}

impl Secrets {
    pub fn save(&self, account_id: &str, secret: &str) -> Result<()> {
        match self {
            Secrets::Keychain => keyring::Entry::new(KEYCHAIN_SERVICE, account_id)?
                .set_password(secret)
                .context("the password could not be saved in the keychain"),
            Secrets::InMemory(secrets) => {
                secrets.lock().unwrap().insert(account_id.to_owned(), secret.to_owned());
                Ok(())
            }
        }
    }

    pub fn read(&self, account_id: &str) -> Result<String> {
        match self {
            Secrets::Keychain => keyring::Entry::new(KEYCHAIN_SERVICE, account_id)?
                .get_password()
                .context("the password is missing from the keychain"),
            Secrets::InMemory(secrets) => secrets
                .lock()
                .unwrap()
                .get(account_id)
                .cloned()
                .context("the password is missing"),
        }
    }

    pub fn forget(&self, account_id: &str) {
        match self {
            Secrets::Keychain => {
                if let Ok(entry) = keyring::Entry::new(KEYCHAIN_SERVICE, account_id) {
                    let _ = entry.delete_credential();
                }
            }
            Secrets::InMemory(secrets) => {
                secrets.lock().unwrap().remove(account_id);
            }
        }
    }
}
