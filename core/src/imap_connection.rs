use std::fmt::Debug;
use std::sync::Arc;
use std::time::Duration;

use anyhow::{Context, Result, anyhow};
use async_imap::imap_proto::{Capability, Outcome, Response, ResponseCode};
use rustls_platform_verifier::ConfigVerifierExt;
use tokio::io::{AsyncRead, AsyncWrite};
use tokio::net::TcpStream;
use tokio::time::timeout;
use tokio_rustls::TlsConnector;
use tokio_rustls::rustls::client::danger::{HandshakeSignatureValid, ServerCertVerified, ServerCertVerifier};
use tokio_rustls::rustls::crypto::{WebPkiSupportedAlgorithms, verify_tls12_signature, verify_tls13_signature};
use tokio_rustls::rustls::pki_types::{CertificateDer, ServerName, UnixTime};
use tokio_rustls::rustls::{self, ClientConfig, DigitallySignedStruct, SignatureScheme};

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

/// Connects with TLS. A server on this computer (a bridge app, or a test
/// server) is reached with STARTTLS when it offers it, else without TLS.
pub async fn connect_and_sign_in(server: &MailServer, sign_in: SignIn) -> Result<ImapSession> {
    let address = (server.imap_host.as_str(), server.imap_port);
    let tcp_stream = timeout(CONNECT_TIMEOUT, TcpStream::connect(address))
        .await
        .map_err(|_| anyhow!("{} didn't answer.", server.imap_host))?
        .with_context(|| format!("Couldn't reach {}.", server.imap_host))?;
    tcp_stream.set_nodelay(true)?;

    let client = if is_on_this_computer(&server.imap_host) {
        connect_on_this_computer(tcp_stream, &server.imap_host).await?
    } else {
        let tls_config = ClientConfig::with_platform_verifier()?;
        let server_name = ServerName::try_from(server.imap_host.clone())?;
        let tls_stream = TlsConnector::from(Arc::new(tls_config))
            .connect(server_name, tcp_stream)
            .await
            .with_context(|| format!("Couldn't open a secure connection to {}.", server.imap_host))?;
        let mut client = async_imap::Client::new(Box::new(tls_stream) as Box<dyn ServerStream>);
        read_greeting(&mut client, &server.imap_host).await?;
        client
    };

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

async fn read_greeting(client: &mut async_imap::Client<Box<dyn ServerStream>>, host: &str) -> Result<()> {
    client
        .read_response()
        .await?
        .ok_or_else(|| anyhow!("{host} closed the connection."))?;
    Ok(())
}

/// A bridge app (Proton Mail Bridge) offers STARTTLS with a certificate it made
/// itself. The connection never leaves this computer, so that certificate is
/// accepted as it is.
async fn connect_on_this_computer(
    tcp_stream: TcpStream,
    host: &str,
) -> Result<async_imap::Client<Box<dyn ServerStream>>> {
    let mut plain_client = async_imap::Client::new(tcp_stream);
    let greeting = plain_client
        .read_response()
        .await?
        .ok_or_else(|| anyhow!("{host} closed the connection."))?;
    if !greeting_offers_starttls(greeting.parsed()) {
        return Ok(async_imap::Client::new(Box::new(plain_client.into_inner())));
    }
    plain_client.run_command_and_check_ok("STARTTLS", None).await?;
    let tls_config = ClientConfig::builder()
        .dangerous()
        .with_custom_certificate_verifier(Arc::new(AnyCertificateOnThisComputer))
        .with_no_client_auth();
    let tls_stream = TlsConnector::from(Arc::new(tls_config))
        .connect(ServerName::try_from(host.to_owned())?, plain_client.into_inner())
        .await
        .with_context(|| format!("Couldn't open a secure connection to {host}."))?;
    Ok(async_imap::Client::new(Box::new(tls_stream)))
}

fn greeting_offers_starttls(greeting: &Response) -> bool {
    let Response::Data {
        outcome: Outcome {
            code: Some(ResponseCode::Capabilities(capabilities)),
            ..
        },
        ..
    } = greeting
    else {
        return false;
    };
    capabilities
        .iter()
        .any(|capability| matches!(capability, Capability::Atom(name) if name.eq_ignore_ascii_case("STARTTLS")))
}

#[derive(Debug)]
struct AnyCertificateOnThisComputer;

impl ServerCertVerifier for AnyCertificateOnThisComputer {
    fn verify_server_cert(
        &self,
        _end_entity: &CertificateDer<'_>,
        _intermediates: &[CertificateDer<'_>],
        _server_name: &ServerName<'_>,
        _ocsp_response: &[u8],
        _now: UnixTime,
    ) -> Result<ServerCertVerified, rustls::Error> {
        Ok(ServerCertVerified::assertion())
    }

    fn verify_tls12_signature(
        &self,
        message: &[u8],
        certificate: &CertificateDer<'_>,
        signature: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        verify_tls12_signature(message, certificate, signature, &supported_signatures())
    }

    fn verify_tls13_signature(
        &self,
        message: &[u8],
        certificate: &CertificateDer<'_>,
        signature: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        verify_tls13_signature(message, certificate, signature, &supported_signatures())
    }

    fn supported_verify_schemes(&self) -> Vec<SignatureScheme> {
        supported_signatures().supported_schemes()
    }
}

fn supported_signatures() -> WebPkiSupportedAlgorithms {
    rustls::crypto::CryptoProvider::get_default()
        .map(|provider| provider.signature_verification_algorithms)
        .unwrap_or_else(|| rustls::crypto::aws_lc_rs::default_provider().signature_verification_algorithms)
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

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn starttls_is_used_when_the_greeting_offers_it() {
        let (_, bridge) = Response::parse(b"* OK [CAPABILITY IMAP4rev1 IDLE STARTTLS] Bridge ready\r\n").unwrap();
        let (_, plain) = Response::parse(b"* OK [CAPABILITY IMAP4rev1 IDLE] Ready\r\n").unwrap();
        assert!(greeting_offers_starttls(&bridge));
        assert!(!greeting_offers_starttls(&plain));
    }
}
