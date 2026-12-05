//! A small JMAP client (RFC 8620 and 8621), for Fastmail.

use anyhow::{Context, Result, bail};
use reqwest::header::{AUTHORIZATION, CONTENT_TYPE};
use serde_json::{Value, json};

pub const FASTMAIL_SESSION_ADDRESS: &str = "https://api.fastmail.com/jmap/session";

const CAPABILITIES: [&str; 3] = [
    "urn:ietf:params:jmap:core",
    "urn:ietf:params:jmap:mail",
    "urn:ietf:params:jmap:submission",
];

pub struct JmapClient {
    http: reqwest::Client,
    token: String,
    api_address: String,
    download_address: String,
    upload_address: String,
    account_id: String,
}

impl JmapClient {
    /// Reads the session, which says where to call and which account holds the mail.
    pub async fn connect(session_address: &str, token: &str) -> Result<JmapClient> {
        let http = reqwest::Client::new();
        let response = http
            .get(session_address)
            .header(AUTHORIZATION, format!("Bearer {token}"))
            .send()
            .await
            .context("Couldn't reach the mail server.")?;
        if response.status() == reqwest::StatusCode::UNAUTHORIZED {
            bail!("The server didn't accept the API token.");
        }
        let session: Value = response.error_for_status()?.json().await?;
        let text = |name: &str| session[name].as_str().unwrap_or_default().to_owned();
        let account_id = session["primaryAccounts"]["urn:ietf:params:jmap:mail"]
            .as_str()
            .context("The server has no mail account for this token.")?
            .to_owned();
        Ok(JmapClient {
            http,
            token: token.to_owned(),
            api_address: text("apiUrl"),
            download_address: text("downloadUrl"),
            upload_address: text("uploadUrl"),
            account_id,
        })
    }

    /// Calls one method on the mail account and returns its answer.
    pub async fn call(&self, method: &str, mut arguments: Value) -> Result<Value> {
        arguments["accountId"] = json!(self.account_id);
        let request = json!({
            "using": CAPABILITIES,
            "methodCalls": [[method, arguments, "0"]],
        });
        let response: Value = self
            .http
            .post(&self.api_address)
            .header(AUTHORIZATION, format!("Bearer {}", self.token))
            .json(&request)
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        let answer = &response["methodResponses"][0];
        if answer[0] == "error" {
            bail!(
                "The server refused {method}: {}",
                answer[1]["type"].as_str().unwrap_or("unknown error")
            );
        }
        Ok(answer[1].clone())
    }

    pub async fn download_message(&self, blob_id: &str) -> Result<Vec<u8>> {
        let address = self
            .download_address
            .replace("{accountId}", &self.account_id)
            .replace("{blobId}", blob_id)
            .replace("{name}", "message.eml")
            .replace("{type}", "message/rfc822");
        let response = self
            .http
            .get(address)
            .header(AUTHORIZATION, format!("Bearer {}", self.token))
            .send()
            .await?
            .error_for_status()?;
        Ok(response.bytes().await?.to_vec())
    }

    /// Returns the id of the uploaded blob.
    pub async fn upload_message(&self, raw_message: Vec<u8>) -> Result<String> {
        let address = self.upload_address.replace("{accountId}", &self.account_id);
        let uploaded: Value = self
            .http
            .post(address)
            .header(AUTHORIZATION, format!("Bearer {}", self.token))
            .header(CONTENT_TYPE, "message/rfc822")
            .body(raw_message)
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        Ok(uploaded["blobId"]
            .as_str()
            .context("The server didn't keep the upload.")?
            .to_owned())
    }
}
