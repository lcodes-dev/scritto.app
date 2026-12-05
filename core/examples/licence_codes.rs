//! Makes licence codes for buyers.
//!
//!   cargo run --example licence_codes -- new-key
//!       prints a new signing key (keep it secret) and its public key, which
//!       release builds get as SCRITTO_LICENCE_PUBLIC_KEY
//!   SCRITTO_LICENCE_SIGNING_KEY=<key> cargo run --example licence_codes -- anna@example.com
//!       prints Anna's licence code

use anyhow::{Context, Result};
use aws_lc_rs::signature::{Ed25519KeyPair, KeyPair};
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD as BASE64;

fn main() -> Result<()> {
    let argument = std::env::args().nth(1).context("Give an email address, or new-key.")?;
    if argument == "new-key" {
        let mut seed = [0u8; 32];
        getrandom::fill(&mut seed)?;
        let key = Ed25519KeyPair::from_seed_unchecked(&seed)?;
        println!("Signing key (secret): {}", BASE64.encode(seed));
        println!("Public key:           {}", BASE64.encode(key.public_key().as_ref()));
        return Ok(());
    }
    let signing_key = std::env::var("SCRITTO_LICENCE_SIGNING_KEY").context("Set SCRITTO_LICENCE_SIGNING_KEY.")?;
    let seed = BASE64.decode(signing_key.trim())?;
    println!("{}", scritto_core::make_licence_code(&seed, argument.trim())?);
    Ok(())
}
