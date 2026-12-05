//! Signing in to Gmail in the browser (OAuth with PKCE and a loopback
//! address): Google sends the browser back to a tiny server on this computer
//! with a code, which is exchanged for a token that can read the mail.

use std::time::Duration;

use anyhow::{Context, Result, bail};
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD as BASE64_URL;
use serde::Deserialize;
use sha2::{Digest, Sha256};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;
use tokio::time::timeout;

const CLIENT_ID: Option<&str> = option_env!("SCRITTO_GOOGLE_CLIENT_ID");
const CLIENT_SECRET: Option<&str> = option_env!("SCRITTO_GOOGLE_CLIENT_SECRET");
const SIGN_IN_PAGE: &str = "https://accounts.google.com/o/oauth2/v2/auth";
const TOKEN_ADDRESS: &str = "https://oauth2.googleapis.com/token";
const USER_INFO_ADDRESS: &str = "https://openidconnect.googleapis.com/v1/userinfo";
const SCOPES: &str = "https://mail.google.com/ email";
const LONGEST_SIGN_IN: Duration = Duration::from_secs(10 * 60);

pub struct GoogleSignInInProgress {
    pub sign_in_page: String,
    listener: TcpListener,
    redirect_address: String,
    code_verifier: String,
    state: String,
}

pub struct GoogleAccount {
    pub email_address: String,
    pub refresh_token: String,
}

#[derive(Deserialize)]
struct Tokens {
    access_token: String,
    refresh_token: Option<String>,
}

#[derive(Deserialize)]
struct UserInfo {
    email: String,
}

fn client_id_and_secret() -> Result<(&'static str, &'static str)> {
    match (CLIENT_ID, CLIENT_SECRET) {
        (Some(client_id), Some(client_secret)) => Ok((client_id, client_secret)),
        _ => bail!("Gmail sign-in isn't available in this build of Scritto yet."),
    }
}

pub async fn start_google_sign_in() -> Result<GoogleSignInInProgress> {
    let (client_id, _) = client_id_and_secret()?;
    let listener = TcpListener::bind("127.0.0.1:0").await?;
    let redirect_address = format!("http://127.0.0.1:{}", listener.local_addr()?.port());
    let code_verifier = random_text(64);
    let state = random_text(24);
    let code_challenge = BASE64_URL.encode(Sha256::digest(code_verifier.as_bytes()));
    let sign_in_page = reqwest::Url::parse_with_params(
        SIGN_IN_PAGE,
        [
            ("client_id", client_id),
            ("redirect_uri", &redirect_address),
            ("response_type", "code"),
            ("scope", SCOPES),
            ("code_challenge", &code_challenge),
            ("code_challenge_method", "S256"),
            ("state", &state),
            ("access_type", "offline"),
            ("prompt", "consent"),
        ],
    )?
    .to_string();
    Ok(GoogleSignInInProgress {
        sign_in_page,
        listener,
        redirect_address,
        code_verifier,
        state,
    })
}

/// Waits for the browser to come back from Google's sign-in page.
pub async fn finish_google_sign_in(sign_in: GoogleSignInInProgress) -> Result<GoogleAccount> {
    let (client_id, client_secret) = client_id_and_secret()?;
    let code = timeout(LONGEST_SIGN_IN, receive_code(&sign_in))
        .await
        .context("The Google sign-in took too long. Please try again.")??;

    let tokens: Tokens = reqwest::Client::new()
        .post(TOKEN_ADDRESS)
        .form(&[
            ("client_id", client_id),
            ("client_secret", client_secret),
            ("code", &code),
            ("code_verifier", &sign_in.code_verifier),
            ("grant_type", "authorization_code"),
            ("redirect_uri", &sign_in.redirect_address),
        ])
        .send()
        .await?
        .error_for_status()
        .context("Google didn't accept the sign-in.")?
        .json()
        .await?;
    let user_info: UserInfo = reqwest::Client::new()
        .get(USER_INFO_ADDRESS)
        .bearer_auth(&tokens.access_token)
        .send()
        .await?
        .error_for_status()?
        .json()
        .await?;
    Ok(GoogleAccount {
        email_address: user_info.email,
        refresh_token: tokens
            .refresh_token
            .context("Google didn't allow offline access to the mail.")?,
    })
}

pub async fn fresh_access_token(refresh_token: &str) -> Result<String> {
    let (client_id, client_secret) = client_id_and_secret()?;
    let tokens: Tokens = reqwest::Client::new()
        .post(TOKEN_ADDRESS)
        .form(&[
            ("client_id", client_id),
            ("client_secret", client_secret),
            ("refresh_token", refresh_token),
            ("grant_type", "refresh_token"),
        ])
        .send()
        .await?
        .error_for_status()
        .context("Google signed Scritto out. Please sign in to Gmail again.")?
        .json()
        .await?;
    Ok(tokens.access_token)
}

async fn receive_code(sign_in: &GoogleSignInInProgress) -> Result<String> {
    loop {
        let (mut browser, _) = sign_in.listener.accept().await?;
        let mut request = vec![0; 8192];
        let length = browser.read(&mut request).await?;
        let request = String::from_utf8_lossy(&request[..length]);
        let Some(code) = code_from_redirect(&request, &sign_in.state) else {
            // Browsers also ask for things like /favicon.ico.
            browser
                .write_all(b"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n")
                .await?;
            continue;
        };
        let page = "<html><body style=\"font-family: sans-serif; padding: 40px\">\
                    <h2>You're signed in</h2><p>You can close this tab and go back to Scritto.</p></body></html>";
        let response = format!(
            "HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{page}",
            page.len()
        );
        browser.write_all(response.as_bytes()).await?;
        return code;
    }
}

/// The code in a request line like "GET /?state=...&code=... HTTP/1.1".
fn code_from_redirect(request: &str, expected_state: &str) -> Option<Result<String>> {
    let path = request.lines().next()?.split_whitespace().nth(1)?;
    let url = reqwest::Url::parse(&format!("http://127.0.0.1{path}")).ok()?;
    let parameter = |name: &str| {
        url.query_pairs()
            .find(|(key, _)| key == name)
            .map(|(_, value)| value.into_owned())
    };
    if let Some(error) = parameter("error") {
        return Some(Err(anyhow::anyhow!("Google sign-in was cancelled ({error}).")));
    }
    let code = parameter("code")?;
    if parameter("state").as_deref() != Some(expected_state) {
        return Some(Err(anyhow::anyhow!(
            "The Google sign-in came back for another request."
        )));
    }
    Some(Ok(code))
}

fn random_text(length: usize) -> String {
    std::iter::repeat_with(fastrand::alphanumeric).take(length).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_code_is_taken_from_the_redirect_only_when_the_state_matches() {
        let request = "GET /?state=abc&code=4%2F0Ab&scope=email HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n";
        assert_eq!(code_from_redirect(request, "abc").unwrap().unwrap(), "4/0Ab");
        assert!(code_from_redirect(request, "other").unwrap().is_err());
        assert!(code_from_redirect("GET /favicon.ico HTTP/1.1\r\n", "abc").is_none());
        assert!(
            code_from_redirect("GET /?error=access_denied&state=abc HTTP/1.1\r\n", "abc")
                .unwrap()
                .is_err()
        );
    }
}
