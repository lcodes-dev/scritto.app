//! Images on other websites are only fetched when the person asks, and only
//! from the public internet, so an email can neither track opening nor reach
//! devices on the home or office network.

use std::net::{IpAddr, Ipv4Addr, Ipv6Addr, SocketAddr};
use std::time::Duration;

use anyhow::{Result, bail};
use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use futures::future::join_all;
use reqwest::dns::{Addrs, Name, Resolve, Resolving};

const MOST_IMAGES_PER_EMAIL: usize = 60;
const LARGEST_IMAGE_IN_BYTES: usize = 5_000_000;
const REMOTE_ADDRESS_STARTS: [&str; 2] = ["src=\"http", "background=\"http"];

pub fn has_remote_images(html: &str) -> bool {
    let html = html.to_ascii_lowercase();
    [
        "src=\"http",
        "src='http",
        "src=http",
        "url(http",
        "url('http",
        "url(\"http",
    ]
    .iter()
    .any(|start| html.contains(start))
}

/// Replaces the addresses of remote images in safe HTML with the images
/// themselves. Images that can't be fetched stay blocked.
pub async fn put_remote_images_in_html(safe_html: &str) -> String {
    let addresses = remote_image_addresses(safe_html);
    let client = match public_internet_client() {
        Ok(client) => client,
        Err(_) => return safe_html.to_owned(),
    };
    let images = join_all(addresses.iter().map(|address| fetch_image(&client, address))).await;

    let mut html = safe_html.to_owned();
    for (address, image) in addresses.iter().zip(images) {
        if let Ok(image_as_data_address) = image {
            html = html.replace(&format!("\"{address}\""), &format!("\"{image_as_data_address}\""));
        }
    }
    html
}

fn remote_image_addresses(safe_html: &str) -> Vec<String> {
    let mut addresses: Vec<String> = Vec::new();
    for start in REMOTE_ADDRESS_STARTS {
        for (position, _) in safe_html.match_indices(start) {
            let address_start = position + start.len() - "http".len();
            let Some(address_length) = safe_html[address_start..].find('"') else {
                continue;
            };
            let address = &safe_html[address_start..address_start + address_length];
            if !addresses.iter().any(|known| known == address) {
                addresses.push(address.to_owned());
            }
        }
    }
    addresses.truncate(MOST_IMAGES_PER_EMAIL);
    addresses
}

async fn fetch_image(client: &reqwest::Client, escaped_address: &str) -> Result<String> {
    let address = escaped_address.replace("&amp;", "&");
    let url = reqwest::Url::parse(&address)?;
    if let Some(url::Host::Ipv4(_) | url::Host::Ipv6(_)) = url.host() {
        let ip: IpAddr = url.host_str().unwrap_or_default().trim_matches(['[', ']']).parse()?;
        if !is_on_the_public_internet(ip) {
            bail!("{ip} is not on the public internet");
        }
    }

    let mut response = client.get(url).send().await?.error_for_status()?;
    let content_type = response
        .headers()
        .get(reqwest::header::CONTENT_TYPE)
        .and_then(|value| value.to_str().ok())
        .unwrap_or_default()
        .to_owned();
    if !content_type.starts_with("image/") {
        bail!("not an image: {content_type}");
    }
    let mut image = Vec::new();
    while let Some(chunk) = response.chunk().await? {
        image.extend_from_slice(&chunk);
        if image.len() > LARGEST_IMAGE_IN_BYTES {
            bail!("the image is too large");
        }
    }
    Ok(format!("data:{content_type};base64,{}", BASE64.encode(image)))
}

pub(crate) fn public_internet_client() -> Result<reqwest::Client> {
    Ok(reqwest::Client::builder()
        .dns_resolver(PublicInternetOnly)
        .timeout(Duration::from_secs(15))
        .redirect(reqwest::redirect::Policy::limited(5))
        .build()?)
}

struct PublicInternetOnly;

impl Resolve for PublicInternetOnly {
    fn resolve(&self, name: Name) -> Resolving {
        let host = name.as_str().to_owned();
        Box::pin(async move {
            let public_addresses: Vec<SocketAddr> = tokio::net::lookup_host((host.as_str(), 0))
                .await?
                .filter(|address| is_on_the_public_internet(address.ip()))
                .collect();
            if public_addresses.is_empty() {
                return Err(format!("{host} is not on the public internet").into());
            }
            Ok(Box::new(public_addresses.into_iter()) as Addrs)
        })
    }
}

fn is_on_the_public_internet(ip: IpAddr) -> bool {
    match ip {
        IpAddr::V4(ip) => is_public_ipv4(ip),
        IpAddr::V6(ip) => match ip.to_ipv4_mapped() {
            Some(ip) => is_public_ipv4(ip),
            None => is_public_ipv6(ip),
        },
    }
}

fn is_public_ipv4(ip: Ipv4Addr) -> bool {
    let [first, second, ..] = ip.octets();
    let is_shared_by_providers = first == 100 && (64..128).contains(&second);
    let is_reserved = first == 0 || first >= 240;
    !(ip.is_private()
        || ip.is_loopback()
        || ip.is_link_local()
        || ip.is_broadcast()
        || ip.is_documentation()
        || ip.is_multicast()
        || is_shared_by_providers
        || is_reserved)
}

fn is_public_ipv6(ip: Ipv6Addr) -> bool {
    let first_segment = ip.segments()[0];
    let is_unique_local = first_segment & 0xfe00 == 0xfc00;
    let is_link_local = first_segment & 0xffc0 == 0xfe80;
    !(ip.is_loopback() || ip.is_unspecified() || ip.is_multicast() || is_unique_local || is_link_local)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_addresses_on_the_public_internet_are_allowed() {
        for public in ["93.184.215.14", "2606:4700::1111", "::ffff:8.8.8.8"] {
            assert!(is_on_the_public_internet(public.parse().unwrap()), "{public}");
        }
        for private in [
            "127.0.0.1",
            "10.1.2.3",
            "192.168.1.10",
            "172.16.0.1",
            "169.254.169.254",
            "100.100.1.1",
            "0.0.0.0",
            "::1",
            "fd00::1",
            "fe80::1",
            "::ffff:192.168.1.1",
        ] {
            assert!(!is_on_the_public_internet(private.parse().unwrap()), "{private}");
        }
    }

    #[test]
    fn remote_image_addresses_are_found_once_each() {
        let html = r#"<img src="https://a.example/1.png"><td background="http://b.example/bg.jpg"><img src="https://a.example/1.png"><img src="data:image/png;base64,AA">"#;
        assert_eq!(
            remote_image_addresses(html),
            ["https://a.example/1.png", "http://b.example/bg.jpg"]
        );
    }

    #[tokio::test]
    async fn images_on_the_local_network_are_never_fetched() {
        let html = r#"<img src="http://127.0.0.1:9/tracker.png"><img src="http://localhost:9/a.png">"#;
        assert_eq!(put_remote_images_in_html(html).await, html);
    }
}
