use std::fmt::Debug;
use std::sync::Arc;
use std::time::Duration;

use anyhow::{Context, Result, anyhow};
use rustls_platform_verifier::ConfigVerifierExt;
use tokio::io::{AsyncRead, AsyncWrite};
use tokio::net::TcpStream;
use tokio::time::timeout;
use tokio_rustls::TlsConnector;
use tokio_rustls::rustls::ClientConfig;
use tokio_rustls::rustls::pki_types::ServerName;

use crate::accounts::MailServer;

pub trait ServerStream: AsyncRead + AsyncWrite + Unpin + Send + Debug {}
impl<T: AsyncRead + AsyncWrite + Unpin + Send + Debug> ServerStream for T {}

pub type ImapSession = async_imap::Session<Box<dyn ServerStream>>;

pub enum SignIn {
    Password(String),
    /// From a browser sign-in (Gmail, Outlook).
    AccessToken(String),
}

const CONNECT_TIMEOUT: Duration = Duration::from_secs(20);

/// Connects with TLS. Only a server on this computer (a test server, or a
/// bridge app) is reached without it.
pub async fn connect_and_sign_in(server: &MailServer, sign_in: SignIn) -> Result<ImapSession> {
    let address = (server.imap_host.as_str(), server.imap_port);
    let tcp_stream = timeout(CONNECT_TIMEOUT, TcpStream::connect(address))
        .await
        .map_err(|_| anyhow!("{} didn't answer.", server.imap_host))?
        .with_context(|| format!("Couldn't reach {}.", server.imap_host))?;
    tcp_stream.set_nodelay(true)?;

    let stream: Box<dyn ServerStream> = if is_on_this_computer(&server.imap_host) {
        Box::new(tcp_stream)
    } else {
        let tls_config = ClientConfig::with_platform_verifier()?;
        let server_name = ServerName::try_from(server.imap_host.clone())?;
        let tls_stream = TlsConnector::from(Arc::new(tls_config))
            .connect(server_name, tcp_stream)
            .await
            .with_context(|| format!("Couldn't open a secure connection to {}.", server.imap_host))?;
        Box::new(tls_stream)
    };

    let mut client = async_imap::Client::new(stream);
    client
        .read_response()
        .await?
        .ok_or_else(|| anyhow!("{} closed the connection.", server.imap_host))?;

    let signed_in = match sign_in {
        SignIn::Password(password) => client.login(&server.sign_in_name, password).await,
        SignIn::AccessToken(access_token) => {
            let authenticator = AccessTokenAuthenticator {
                email_address: server.sign_in_name.clone(),
                access_token,
            };
            client.authenticate("XOAUTH2", authenticator).await
        }
    };
    signed_in.map_err(|(error, _)| anyhow!("The server didn't accept the sign-in: {error}"))
}

fn is_on_this_computer(host: &str) -> bool {
    matches!(host, "localhost" | "127.0.0.1" | "::1")
}

struct AccessTokenAuthenticator {
    email_address: String,
    access_token: String,
}

impl async_imap::Authenticator for AccessTokenAuthenticator {
    type Response = String;

    fn process(&mut self, _challenge: &[u8]) -> String {
        format!(
            "user={}\x01auth=Bearer {}\x01\x01",
            self.email_address, self.access_token
        )
    }
}
