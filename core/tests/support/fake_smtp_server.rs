//! A small SMTP server for tests: it takes mail after a sign-in with the test
//! password and keeps what it received.

use std::sync::{Arc, Mutex};

use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};

use super::fake_mail_server::PASSWORD;

#[derive(Debug, Clone)]
pub struct ReceivedEmail {
    pub recipients: Vec<String>,
    pub data: String,
}

#[derive(Clone)]
pub struct FakeSmtpServer {
    pub port: u16,
    received: Arc<Mutex<Vec<ReceivedEmail>>>,
}

impl FakeSmtpServer {
    pub async fn start() -> FakeSmtpServer {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let server = FakeSmtpServer {
            port: listener.local_addr().unwrap().port(),
            received: Arc::default(),
        };
        let accepting = server.clone();
        tokio::spawn(async move {
            while let Ok((stream, _)) = listener.accept().await {
                let connection = accepting.clone();
                tokio::spawn(async move { connection.serve(stream).await });
            }
        });
        server
    }

    pub fn received(&self) -> Vec<ReceivedEmail> {
        self.received.lock().unwrap().clone()
    }

    async fn serve(self, stream: TcpStream) {
        let (reader, mut writer) = stream.into_split();
        let mut lines = BufReader::new(reader).lines();
        let mut recipients = Vec::new();
        writer.write_all(b"220 fake smtp server ready\r\n").await.unwrap();
        while let Ok(Some(line)) = lines.next_line().await {
            let command = line.split_whitespace().next().unwrap_or_default().to_uppercase();
            let reply = match command.as_str() {
                "EHLO" => "250-fake smtp server\r\n250 AUTH PLAIN LOGIN\r\n".to_owned(),
                "AUTH" => {
                    let credentials = line.split_whitespace().nth(2).unwrap_or_default();
                    let credentials = BASE64.decode(credentials).unwrap_or_default();
                    let password = credentials.split(|&byte| byte == 0).nth(2).unwrap_or_default();
                    if password == PASSWORD.as_bytes() {
                        "235 signed in\r\n".to_owned()
                    } else {
                        "535 wrong password\r\n".to_owned()
                    }
                }
                "MAIL" => "250 ok\r\n".to_owned(),
                "RCPT" => {
                    let recipient = line.split_once('<').and_then(|(_, rest)| rest.split_once('>'));
                    recipients.push(recipient.map(|(address, _)| address.to_owned()).unwrap_or_default());
                    "250 ok\r\n".to_owned()
                }
                "DATA" => {
                    writer.write_all(b"354 go ahead\r\n").await.unwrap();
                    let mut data = String::new();
                    while let Ok(Some(data_line)) = lines.next_line().await {
                        if data_line == "." {
                            break;
                        }
                        data.push_str(data_line.strip_prefix('.').unwrap_or(&data_line));
                        data.push_str("\r\n");
                    }
                    self.received.lock().unwrap().push(ReceivedEmail {
                        recipients: std::mem::take(&mut recipients),
                        data,
                    });
                    "250 queued\r\n".to_owned()
                }
                "QUIT" => {
                    writer.write_all(b"221 bye\r\n").await.unwrap();
                    return;
                }
                _ => "250 ok\r\n".to_owned(),
            };
            writer.write_all(reply.as_bytes()).await.unwrap();
        }
    }
}
