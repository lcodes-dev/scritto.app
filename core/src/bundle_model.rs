//! The on-device model for bundles: multilingual-e5-small (MIT, about 100
//! languages), quantized to 118 MB, downloaded in the background after
//! Scritto is installed. Mail the headers didn't put in a bundle is read once:
//! its subject and first lines are compared with example newsletters,
//! notifications and personal mail, and it goes with the closest. Nothing
//! leaves the computer.

use std::path::{Path, PathBuf};
use std::sync::Arc;

use anyhow::{Context, Result, bail};
use rusqlite::{Connection, params};
use sha2::{Digest, Sha256};
use tokenizers::Tokenizer;
use tract_onnx::prelude::*;

/// A file of the model, and the SHA-256 its download must have.
pub struct ModelFile {
    pub name: &'static str,
    pub sha256: &'static str,
}

/// Where the model files are downloaded from; a build can point at its own copy.
pub const MODEL_ADDRESS: &str = match option_env!("SCRITTO_BUNDLE_MODEL_ADDRESS") {
    Some(address) => address,
    None => "https://huggingface.co/Xenova/multilingual-e5-small/resolve/main",
};

pub const MODEL_FILES: [ModelFile; 2] = [
    ModelFile {
        name: "onnx/model_quantized.onnx",
        sha256: "f80102d3f2a1229f387d3c81909990d8945513e347b0eab049f7de3c6f98c193",
    },
    ModelFile {
        name: "tokenizer.json",
        sha256: "0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39",
    },
];

const EMBEDDING_SIZE: usize = 384;
const LONGEST_TEXT_IN_TOKENS: usize = 256;
const MESSAGES_READ_AT_ONCE: u32 = 50;

/// Examples of each kind of mail, in a few languages; the model knows the rest.
const EXAMPLES: [(Option<&str>, &[&str]); 3] = [
    (
        Some("newsletters"),
        &[
            "The Weekly Desk: five stories you missed this week",
            "Our autumn sale starts today, 30% off everything",
            "Issue 142 of the design newsletter: typography, tools and links",
            "New on the blog: how we rebuilt our pricing page",
            "La newsletter di dicembre: novità, eventi e offerte",
            "Ihr wöchentlicher Newsletter mit den besten Angeboten",
            "Les nouveautés du mois et nos offres exclusives",
            "Últimas noticias y promociones de esta semana",
        ],
    ),
    (
        Some("notifications"),
        &[
            "Your order has shipped and will arrive on Thursday",
            "Your verification code is 482913",
            "New sign-in to your account from a Mac in Milan",
            "Your invoice for November is ready to download",
            "Anna commented on your pull request",
            "Il tuo pacco è stato consegnato",
            "Ihre Zahlung wurde erfolgreich verarbeitet",
            "Votre mot de passe a été modifié",
            "Recordatorio: tu cita es mañana a las 10:00",
        ],
    ),
    (
        None,
        &[
            "Hi Lorenzo, are you free for dinner on Friday? Let me know",
            "Can we move our call to Tuesday afternoon?",
            "Here are my notes from the meeting, what do you think about the second point?",
            "Thanks for the quote, we would like to go ahead with phase two",
            "Ciao, ti mando le foto del weekend, ci sentiamo stasera?",
            "Hallo, hast du am Wochenende Zeit? Ich würde gern vorbeikommen",
            "Salut, est-ce qu'on peut se voir lundi pour en parler ?",
            "Hola, ¿me puedes mandar el contrato firmado cuando puedas?",
        ],
    ),
];

fn is_right(file: &ModelFile, folder: &Path) -> bool {
    sha256_of_file(&folder.join(file.name)).ok().as_deref() == Some(file.sha256)
}

/// Downloads the files that are missing or not right; each is checked before it is kept.
pub async fn download_model(model_address: &str, files: &[ModelFile], folder: &Path) -> Result<()> {
    for file in files {
        if is_right(file, folder) {
            continue;
        }
        let path = folder.join(file.name);
        let mut response = reqwest::get(format!("{model_address}/{}", file.name))
            .await?
            .error_for_status()?;
        let mut content = Vec::new();
        while let Some(chunk) = response.chunk().await? {
            content.extend_from_slice(&chunk);
        }
        if hex(&Sha256::digest(&content)) != file.sha256 {
            bail!("{} didn't download right.", file.name);
        }
        std::fs::create_dir_all(path.parent().context("no folder")?)?;
        let partial_path = PathBuf::from(format!("{}.part", path.display()));
        std::fs::write(&partial_path, &content)?;
        std::fs::rename(partial_path, path)?;
    }
    Ok(())
}

fn sha256_of_file(path: &Path) -> Result<String> {
    Ok(hex(&Sha256::digest(std::fs::read(path)?)))
}

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|byte| format!("{byte:02x}")).collect()
}

pub struct BundleModel {
    tokenizer: Tokenizer,
    network: Arc<TypedRunnableModel>,
    /// Each kind of mail as the average of its examples.
    kinds: Vec<(Option<&'static str>, Vec<f32>)>,
}

impl BundleModel {
    pub fn load(folder: &Path) -> Result<BundleModel> {
        let tokenizer = Tokenizer::from_file(folder.join(MODEL_FILES[1].name)).map_err(anyhow::Error::msg)?;
        let network = tract_onnx::onnx()
            .model_for_path(folder.join(MODEL_FILES[0].name))?
            .into_optimized()?
            .into_runnable()?;
        let mut model = BundleModel {
            tokenizer,
            network,
            kinds: Vec::new(),
        };
        for (bundle, examples) in EXAMPLES {
            let mut sum = vec![0.0; EMBEDDING_SIZE];
            for example in examples {
                for (total, value) in sum.iter_mut().zip(model.meaning_of(example)?) {
                    *total += value;
                }
            }
            model.kinds.push((bundle, normalized(sum)));
        }
        Ok(model)
    }

    /// "newsletters", "notifications", or None for mail from a person.
    pub fn guess_bundle(&self, text: &str) -> Result<Option<&'static str>> {
        let meaning = self.meaning_of(text)?;
        let closeness = |kind: &[f32]| kind.iter().zip(&meaning).map(|(a, b)| a * b).sum::<f32>();
        let closest = self
            .kinds
            .iter()
            .max_by(|(_, a), (_, b)| closeness(a).total_cmp(&closeness(b)))
            .context("no kinds")?;
        Ok(closest.0)
    }

    /// The text's meaning as e5 gives it: the mean of its tokens, of length one.
    fn meaning_of(&self, text: &str) -> Result<Vec<f32>> {
        let encoding = self
            .tokenizer
            .encode(format!("query: {text}"), true)
            .map_err(anyhow::Error::msg)?;
        let token_ids: Vec<i64> = encoding
            .get_ids()
            .iter()
            .take(LONGEST_TEXT_IN_TOKENS)
            .map(|&id| id as i64)
            .collect();
        let count = token_ids.len();
        let input = |values: Vec<i64>| -> Result<TValue> {
            Ok(tract_ndarray::Array2::from_shape_vec((1, count), values)?
                .into_tensor()
                .into())
        };
        let outputs = self
            .network
            .run(tvec!(input(token_ids)?, input(vec![1; count])?, input(vec![0; count])?))?;
        let tokens = outputs[0].to_plain_array_view::<f32>()?;
        let mut sum = vec![0.0; EMBEDDING_SIZE];
        for token in 0..count {
            for (dimension, total) in sum.iter_mut().enumerate() {
                *total += tokens[[0, token, dimension]];
            }
        }
        Ok(normalized(sum))
    }
}

fn normalized(vector: Vec<f32>) -> Vec<f32> {
    let length = vector.iter().map(|value| value * value).sum::<f32>().sqrt();
    vector.into_iter().map(|value| value / length).collect()
}

/// Inbox mail the headers left out of bundles and the model hasn't read yet,
/// newest first, as (message id, subject and first lines).
pub fn messages_to_read(connection: &Connection) -> Result<Vec<(String, String)>> {
    let mut statement = connection.prepare(
        "SELECT id, subject || '. ' || preview FROM messages
         WHERE mailbox = 'inbox' AND bundle_guess IS NULL AND checked_by_bundle_model = 0
           AND lower(sender_address) NOT IN (SELECT email_address FROM people_i_wrote_to)
           AND lower(sender_address) NOT IN (SELECT email_address FROM accounts)
         ORDER BY received_at DESC LIMIT ?1",
    )?;
    let messages = statement
        .query_map(params![MESSAGES_READ_AT_ONCE], |row| Ok((row.get(0)?, row.get(1)?)))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(messages)
}

pub fn keep_guess(connection: &Connection, message_id: &str, bundle: Option<&str>) -> Result<()> {
    connection.execute(
        "UPDATE messages SET bundle_guess = ?2, checked_by_bundle_model = 1 WHERE id = ?1",
        params![message_id, bundle],
    )?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use tokio::io::{AsyncReadExt, AsyncWriteExt};
    use tokio::net::TcpListener;

    /// Serves `content` for every request.
    async fn start_file_server(content: &'static [u8]) -> String {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let address = format!("http://127.0.0.1:{}", listener.local_addr().unwrap().port());
        tokio::spawn(async move {
            while let Ok((mut stream, _)) = listener.accept().await {
                let mut request = [0; 2048];
                let _ = stream.read(&mut request).await;
                let head = format!(
                    "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
                    content.len()
                );
                let _ = stream.write_all(head.as_bytes()).await;
                let _ = stream.write_all(content).await;
            }
        });
        address
    }

    #[tokio::test]
    async fn the_model_is_kept_only_when_its_download_is_right() {
        let folder = tempfile::tempdir().unwrap();
        let address = start_file_server(b"model").await;
        let changed_on_the_way = [ModelFile {
            name: "onnx/model.onnx",
            sha256: "the sha-256 of other content",
        }];
        assert!(
            download_model(&address, &changed_on_the_way, folder.path())
                .await
                .is_err()
        );
        assert!(!folder.path().join("onnx/model.onnx").exists());

        let right = [ModelFile {
            name: "onnx/model.onnx",
            sha256: Box::leak(hex(&Sha256::digest(b"model")).into_boxed_str()),
        }];
        download_model(&address, &right, folder.path()).await.unwrap();
        assert_eq!(std::fs::read(folder.path().join("onnx/model.onnx")).unwrap(), b"model");
    }

    #[test]
    fn inbox_mail_the_headers_left_unbundled_is_read_once() {
        let profile = tempfile::tempdir().unwrap();
        let scritto = crate::Scritto::open(profile.path()).unwrap();
        scritto.add_demo_mailbox(60).unwrap();
        let to_read = messages_to_read(&scritto.screens()).unwrap();
        assert!(!to_read.is_empty());
        let (message_id, text) = &to_read[0];
        assert!(text.contains(". "));
        keep_guess(&scritto.changes(), message_id, Some("newsletters")).unwrap();
        let still_to_read = messages_to_read(&scritto.screens()).unwrap();
        assert!(still_to_read.iter().all(|(id, _)| id != message_id));
    }

    /// Needs the downloaded model, in the folder SCRITTO_BUNDLE_MODEL_FOLDER names.
    #[test]
    fn the_model_tells_newsletters_and_notifications_from_personal_mail_in_many_languages() {
        let Some(folder) = std::env::var_os("SCRITTO_BUNDLE_MODEL_FOLDER") else {
            return;
        };
        let model = BundleModel::load(Path::new(&folder)).unwrap();
        let mail = [
            (
                Some("newsletters"),
                "This week in Rust: new releases, articles and events",
            ),
            (
                Some("newsletters"),
                "Offerte imperdibili solo per questo weekend sul nostro shop",
            ),
            (Some("newsletters"), "Nieuwsbrief december: tips, nieuws en acties"),
            (
                Some("notifications"),
                "Security alert: a new device signed in to your Google account",
            ),
            (Some("notifications"), "Bonifico ricevuto: 1.200,00 EUR"),
            (Some("notifications"), "Código de verificação: 731552"),
            (None, "Ciao Lorenzo, domani riesci a passare in studio verso le 11?"),
            (None, "Lieber Lorenzo, vielen Dank für das nette Gespräch gestern"),
            (None, "Hej, kan vi ses på fredag och prata om projektet?"),
        ];
        for (bundle, text) in mail {
            assert_eq!(model.guess_bundle(text).unwrap(), bundle, "{text}");
        }
    }
}
