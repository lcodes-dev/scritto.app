//! Signing in to Gmail, Outlook or Google Calendar in the browser (OAuth with
//! PKCE and a loopback address): the provider sends the browser back to a tiny server on
//! this computer with a code, which is exchanged for a token that can read
//! the mail.

use std::time::Duration;

use anyhow::{Context, Result, bail};
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD as BASE64_URL;
use serde::Deserialize;
use sha2::{Digest, Sha256};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;
use tokio::time::timeout;

const LONGEST_SIGN_IN: Duration = Duration::from_secs(10 * 60);

/// A provider whose accounts sign in in the browser.
pub struct BrowserSignInProvider {
    pub provider: &'static str,
    pub name: &'static str,
    pub imap_host: &'static str,
    pub smtp_host: &'static str,
    pub smtp_port: u16,
    sign_in_page: &'static str,
    token_address: &'static str,
    scopes: &'static str,
    client_id: Option<&'static str>,
    /// Google wants one even from desktop apps, where it can't be kept secret.
    client_secret: Option<&'static str>,
    /// Microsoft wants the scopes again when a token is refreshed.
    scopes_on_refresh: bool,
    /// The scope Scritto can't work without. Google lets people untick it on
    /// its consent page, and then the mail server refuses the token.
    needed_scope: &'static str,
    /// What `needed_scope` lets Scritto do, for the message when it's missing.
    needed_for: &'static str,
}

pub const GMAIL: BrowserSignInProvider = BrowserSignInProvider {
    provider: "gmail",
    name: "Google",
    imap_host: "imap.gmail.com",
    smtp_host: "smtp.gmail.com",
    smtp_port: 465,
    sign_in_page: "https://accounts.google.com/o/oauth2/v2/auth",
    token_address: "https://oauth2.googleapis.com/token",
    scopes: "https://mail.google.com/ openid email",
    client_id: option_env!("SCRITTO_GOOGLE_CLIENT_ID"),
    client_secret: option_env!("SCRITTO_GOOGLE_CLIENT_SECRET"),
    scopes_on_refresh: false,
    needed_scope: "https://mail.google.com/",
    needed_for: "read, compose, send and delete your email",
};

pub const OUTLOOK: BrowserSignInProvider = BrowserSignInProvider {
    provider: "outlook",
    name: "Microsoft",
    imap_host: "outlook.office365.com",
    smtp_host: "smtp-mail.outlook.com",
    smtp_port: 587,
    sign_in_page: "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
    token_address: "https://login.microsoftonline.com/common/oauth2/v2.0/token",
    scopes: "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access openid email",
    client_id: option_env!("SCRITTO_MICROSOFT_CLIENT_ID"),
    client_secret: None,
    scopes_on_refresh: true,
    needed_scope: "https://outlook.office.com/IMAP.AccessAsUser.All",
    needed_for: "read and write your mail",
};

/// For Google calendars only, over CalDAV.
pub const GOOGLE_CALENDAR: BrowserSignInProvider = BrowserSignInProvider {
    provider: "google-calendar",
    scopes: "https://www.googleapis.com/auth/calendar openid email",
    needed_scope: "https://www.googleapis.com/auth/calendar",
    needed_for: "see, edit, share and delete your calendars",
    imap_host: "",
    smtp_host: "",
    ..GMAIL
};

pub fn provider_named(provider: &str) -> Option<&'static BrowserSignInProvider> {
    [&GMAIL, &OUTLOOK, &GOOGLE_CALENDAR]
        .into_iter()
        .find(|known| known.provider == provider)
}

pub struct SignInInProgress {
    pub provider: &'static BrowserSignInProvider,
    pub sign_in_page: String,
    listener: TcpListener,
    redirect_address: String,
    code_verifier: String,
    state: String,
}

pub struct SignedInAccount {
    pub email_address: String,
    pub refresh_token: String,
}

pub struct FreshToken {
    pub access_token: String,
    /// Microsoft hands out a new refresh token each time; it replaces the old one.
    pub new_refresh_token: Option<String>,
}

#[derive(Deserialize)]
struct Tokens {
    access_token: String,
    refresh_token: Option<String>,
    id_token: Option<String>,
    /// The scopes granted, separated by spaces.
    scope: Option<String>,
}

#[derive(Deserialize)]
struct Identity {
    email: Option<String>,
    preferred_username: Option<String>,
}

impl BrowserSignInProvider {
    fn client_id(&self) -> Result<&'static str> {
        match self.client_id {
            Some(client_id) => Ok(client_id),
            None => bail!("{} sign-in isn't available in this build of Scritto yet.", self.name),
        }
    }

    /// The client id, and the client secret when the provider wants one.
    fn client_parameters(&self) -> Result<Vec<(&'static str, &'static str)>> {
        let mut parameters = vec![("client_id", self.client_id()?)];
        if let Some(client_secret) = self.client_secret {
            parameters.push(("client_secret", client_secret));
        }
        Ok(parameters)
    }

    async fn request_tokens(&self, request: &[(&str, &str)]) -> Result<Tokens> {
        let mut form = self.client_parameters()?;
        form.extend_from_slice(request);
        let response = reqwest::Client::new()
            .post(self.token_address)
            .form(&form)
            .send()
            .await
            .with_context(|| format!("{} can't be reached.", self.name))?;
        if !response.status().is_success() {
            let answer: serde_json::Value = response.json().await.unwrap_or_default();
            bail!(
                "{} didn't accept the sign-in ({}). Please sign in again.",
                self.name,
                refusal_reason(&answer)
            );
        }
        let tokens: Tokens = response.json().await?;
        self.check_scope(tokens.scope.as_deref())?;
        Ok(tokens)
    }

    fn check_scope(&self, granted: Option<&str>) -> Result<()> {
        let Some(granted) = granted else {
            return Ok(());
        };
        if !granted.split_whitespace().any(|scope| scope == self.needed_scope) {
            bail!(
                "{} didn't let Scritto {}. Sign in again and tick that box on {}'s page.",
                self.name,
                self.needed_for,
                self.name
            );
        }
        Ok(())
    }
}

/// `email_address` is suggested on the sign-in page, when signing in again.
pub async fn start_sign_in(
    provider: &'static BrowserSignInProvider,
    email_address: Option<String>,
) -> Result<SignInInProgress> {
    let listener = TcpListener::bind("127.0.0.1:0").await?;
    let redirect_address = format!("http://127.0.0.1:{}", listener.local_addr()?.port());
    let code_verifier = random_text(64);
    let state = random_text(24);
    let code_challenge = BASE64_URL.encode(Sha256::digest(code_verifier.as_bytes()));
    let mut sign_in_page = reqwest::Url::parse_with_params(
        provider.sign_in_page,
        [
            ("client_id", provider.client_id()?),
            ("redirect_uri", &redirect_address),
            ("response_type", "code"),
            ("scope", provider.scopes),
            ("code_challenge", &code_challenge),
            ("code_challenge_method", "S256"),
            ("state", &state),
            ("access_type", "offline"),
            ("prompt", "consent"),
        ],
    )?;
    if let Some(email_address) = &email_address {
        sign_in_page.query_pairs_mut().append_pair("login_hint", email_address);
    }
    let sign_in_page = sign_in_page.to_string();
    Ok(SignInInProgress {
        provider,
        sign_in_page,
        listener,
        redirect_address,
        code_verifier,
        state,
    })
}

/// Waits for the browser to come back from the provider's sign-in page.
pub async fn finish_sign_in(sign_in: SignInInProgress) -> Result<SignedInAccount> {
    let provider = sign_in.provider;
    let code = timeout(LONGEST_SIGN_IN, receive_code(&sign_in))
        .await
        .context("The sign-in took too long. Please try again.")??;
    let tokens = provider
        .request_tokens(&[
            ("code", &code),
            ("code_verifier", &sign_in.code_verifier),
            ("grant_type", "authorization_code"),
            ("redirect_uri", &sign_in.redirect_address),
        ])
        .await?;
    let identity = identity_in(tokens.id_token.as_deref().unwrap_or_default())?;
    Ok(SignedInAccount {
        email_address: identity
            .email
            .or(identity.preferred_username)
            .context("The sign-in didn't say which email address it was for.")?,
        refresh_token: tokens
            .refresh_token
            .context("The sign-in didn't allow Scritto to keep reading the mail.")?,
    })
}

pub async fn fresh_access_token(provider: &BrowserSignInProvider, refresh_token: &str) -> Result<FreshToken> {
    let mut request = vec![("refresh_token", refresh_token), ("grant_type", "refresh_token")];
    if provider.scopes_on_refresh {
        request.push(("scope", provider.scopes));
    }
    let tokens = provider.request_tokens(&request).await?;
    Ok(FreshToken {
        access_token: tokens.access_token,
        new_refresh_token: tokens.refresh_token.filter(|new| new != refresh_token),
    })
}

/// Google and Microsoft say why in `error_description`, or else in `error`.
fn refusal_reason(answer: &serde_json::Value) -> String {
    let reason = answer["error_description"]
        .as_str()
        .or(answer["error"].as_str())
        .unwrap_or("no reason given");
    // Microsoft adds trace and correlation ids on further lines.
    reason.lines().next().unwrap_or(reason).trim().to_owned()
}

/// The identity token came straight from the provider over TLS, so its
/// claims are read without checking its signature.
fn identity_in(id_token: &str) -> Result<Identity> {
    let payload = id_token.split('.').nth(1).context("The sign-in sent no identity.")?;
    Ok(serde_json::from_slice(
        &BASE64_URL.decode(payload.trim_end_matches('='))?,
    )?)
}

async fn receive_code(sign_in: &SignInInProgress) -> Result<String> {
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
        return Some(Err(anyhow::anyhow!("The sign-in was cancelled ({error}).")));
    }
    let code = parameter("code")?;
    if parameter("state").as_deref() != Some(expected_state) {
        return Some(Err(anyhow::anyhow!("The sign-in came back for another request.")));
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
    fn the_email_address_is_read_from_the_identity_token() {
        let payload = BASE64_URL.encode(r#"{"email":"me@example.com","sub":"1"}"#);
        let identity = identity_in(&format!("header.{payload}.signature")).unwrap();
        assert_eq!(identity.email.as_deref(), Some("me@example.com"));
    }

    #[test]
    fn a_sign_in_without_the_mail_scope_is_refused() {
        let only_email = "openid https://www.googleapis.com/auth/userinfo.email";
        assert!(GMAIL.check_scope(Some(only_email)).is_err());
        assert!(GMAIL.check_scope(Some(&format!("{only_email} https://mail.google.com/"))).is_ok());
        assert!(GMAIL.check_scope(None).is_ok());
    }

    #[test]
    fn a_refusal_says_why_in_one_line() {
        let microsoft = serde_json::json!({
            "error": "invalid_grant",
            "error_description": "AADSTS70000: The grant expired.\r\nTrace ID: 1\r\nCorrelation ID: 2"
        });
        assert_eq!(refusal_reason(&microsoft), "AADSTS70000: The grant expired.");
        assert_eq!(refusal_reason(&serde_json::json!({ "error": "invalid_client" })), "invalid_client");
    }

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
