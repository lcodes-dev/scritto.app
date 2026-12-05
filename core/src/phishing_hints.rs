//! Warnings shown above an email that looks like it pretends to come from
//! someone else. No guessing with AI: each hint is a plain rule a person can
//! check in the email's headers.

/// Brands whose names and domains are often imitated.
const BRANDS: [(&str, &str); 20] = [
    ("PayPal", "paypal.com"),
    ("Apple", "apple.com"),
    ("iCloud", "icloud.com"),
    ("Google", "google.com"),
    ("Gmail", "gmail.com"),
    ("Microsoft", "microsoft.com"),
    ("Outlook", "outlook.com"),
    ("Amazon", "amazon.com"),
    ("Netflix", "netflix.com"),
    ("Facebook", "facebook.com"),
    ("Instagram", "instagram.com"),
    ("LinkedIn", "linkedin.com"),
    ("DHL", "dhl.com"),
    ("UPS", "ups.com"),
    ("FedEx", "fedex.com"),
    ("Poste Italiane", "poste.it"),
    ("Intesa Sanpaolo", "intesasanpaolo.com"),
    ("UniCredit", "unicredit.it"),
    ("Agenzia delle Entrate", "agenziaentrate.gov.it"),
    ("Revolut", "revolut.com"),
];

pub struct SenderToCheck<'a> {
    pub display_name: &'a str,
    pub address: &'a str,
    pub reply_to_address: Option<&'a str>,
    /// The Authentication-Results header the person's provider added.
    pub authentication_results: Option<&'a str>,
    /// Someone the person wrote to or allowed.
    pub is_known: bool,
}

pub fn phishing_hints(sender: &SenderToCheck) -> Vec<String> {
    let domain = domain_of(sender.address);
    let mut hints = Vec::new();

    if let Some(results) = sender.authentication_results
        && results.to_lowercase().contains("dmarc=fail")
    {
        hints.push(format!(
            "{domain} couldn't confirm that this email really comes from it."
        ));
    }

    if let Some(reply_to) = sender.reply_to_address
        && main_domain(&domain_of(reply_to)) != main_domain(&domain)
    {
        hints.push(format!("Replies go to {reply_to}, not to {}.", sender.address));
    }

    let name_address = sender.display_name.split_whitespace().find(|word| word.contains('@'));
    if let Some(name_address) = name_address {
        let name_address = name_address.trim_matches(|c: char| !c.is_alphanumeric()).to_lowercase();
        if name_address != sender.address.to_lowercase() {
            hints.push(format!(
                "The name shows {name_address}, but the email comes from {}.",
                sender.address
            ));
        }
    }

    let sender_main_domain = main_domain(&domain);
    for (brand, brand_domain) in BRANDS {
        if sender_main_domain == brand_domain {
            continue;
        }
        let brand_label = brand_domain.split('.').next().unwrap_or_default();
        let sender_label = sender_main_domain.split('.').next().unwrap_or_default();
        let looks_like_the_brand = (brand_label.len() >= 4 && edit_distance(sender_label, brand_label) == 1)
            || sender_label.split('-').any(|part| part == brand_label) && sender_label != brand_label;
        if looks_like_the_brand {
            hints.push(format!(
                "{domain} looks like {brand_domain}, but it's a different address."
            ));
        } else if !sender.is_known && names_the_brand(sender.display_name, brand) {
            hints.push(format!(
                "The name says {brand}, but the email doesn't come from {brand_domain}."
            ));
        }
    }
    hints
}

fn names_the_brand(display_name: &str, brand: &str) -> bool {
    let display_name = display_name.to_lowercase();
    let brand = brand.to_lowercase();
    display_name
        .split(|c: char| !c.is_alphanumeric())
        .collect::<Vec<_>>()
        .windows(brand.split(' ').count())
        .any(|words| words.join(" ") == brand)
}

fn domain_of(address: &str) -> String {
    address.rsplit('@').next().unwrap_or_default().to_lowercase()
}

/// The part of a domain someone registered: "mail.paypal.com" is "paypal.com",
/// "news.bbc.co.uk" is "bbc.co.uk".
fn main_domain(domain: &str) -> String {
    let labels: Vec<&str> = domain.split('.').collect();
    let second_level_suffixes = ["co", "com", "gov", "org", "ac", "net", "edu"];
    let label_count = match labels.as_slice() {
        [.., second_last, _] if labels.len() >= 3 && second_level_suffixes.contains(second_last) => 3,
        _ => 2,
    };
    labels[labels.len().saturating_sub(label_count)..].join(".")
}

/// How many letters to add, remove or change to turn one word into the other.
fn edit_distance(first: &str, second: &str) -> usize {
    let second: Vec<char> = second.chars().collect();
    let mut previous_row: Vec<usize> = (0..=second.len()).collect();
    for (row, first_char) in first.chars().enumerate() {
        let mut row_values = vec![row + 1];
        for (column, second_char) in second.iter().enumerate() {
            let substitution = previous_row[column] + usize::from(first_char != *second_char);
            row_values.push(
                substitution
                    .min(previous_row[column + 1] + 1)
                    .min(row_values[column] + 1),
            );
        }
        previous_row = row_values;
    }
    previous_row[second.len()]
}

#[cfg(test)]
mod tests {
    use super::*;

    fn hints_for(display_name: &str, address: &str) -> Vec<String> {
        phishing_hints(&SenderToCheck {
            display_name,
            address,
            reply_to_address: None,
            authentication_results: None,
            is_known: false,
        })
    }

    #[test]
    fn mail_from_the_real_domain_has_no_hints() {
        assert!(hints_for("PayPal", "service@mail.paypal.com").is_empty());
        assert!(hints_for("Anna Ferri", "anna@kiko.example").is_empty());
    }

    #[test]
    fn lookalike_domains_are_pointed_out() {
        assert_eq!(
            hints_for("Service", "info@paypa1.com"),
            ["paypa1.com looks like paypal.com, but it's a different address."]
        );
        assert_eq!(
            hints_for("Security", "alert@paypal-security.net"),
            ["paypal-security.net looks like paypal.com, but it's a different address."]
        );
    }

    #[test]
    fn a_brand_name_from_an_unknown_domain_is_pointed_out() {
        assert_eq!(
            hints_for("Apple Support", "help@support-desk.example"),
            ["The name says Apple, but the email doesn't come from apple.com."]
        );
        assert!(hints_for("Pineapple Studio", "hello@pineapple.example").is_empty());
    }

    #[test]
    fn a_different_address_in_the_name_is_pointed_out() {
        assert_eq!(
            hints_for("ceo@acme.example", "x@random.example"),
            ["The name shows ceo@acme.example, but the email comes from x@random.example."]
        );
    }

    #[test]
    fn replies_to_another_domain_and_failed_dmarc_are_pointed_out() {
        let hints = phishing_hints(&SenderToCheck {
            display_name: "Marco",
            address: "marco@acme.example",
            reply_to_address: Some("marco@elsewhere.example"),
            authentication_results: Some("mx.google.com; dkim=fail; spf=softfail; dmarc=fail (p=REJECT)"),
            is_known: true,
        });
        assert_eq!(
            hints,
            [
                "acme.example couldn't confirm that this email really comes from it.",
                "Replies go to marco@elsewhere.example, not to marco@acme.example."
            ]
        );
    }
}
