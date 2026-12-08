//! "Re:" and "Fwd:" in subjects. RFC 5322 (3.6.5) lets a reply's subject start
//! with one "Re: " before the original's; threads are joined by In-Reply-To and
//! References, and Gmail also wants the subjects to match once such prefixes
//! are set aside. So a reply gets exactly one "Re: ", whatever prefixes other
//! apps stacked up ("R: RE: Re[2]:"), and the screens show subjects without them.

/// Reply prefixes in the languages mail apps write them in: Re (English and
/// most), R and Rif (Italian), AW and Antw (German, Dutch), SV (Nordic),
/// VS (Finnish), Odp (Polish), RES (Portuguese), Ref.
const REPLY_PREFIXES: &[&str] = &["re", "r", "rif", "ri", "aw", "antw", "sv", "vs", "odp", "res", "ref"];

/// Forward prefixes: Fwd and Fw (English), I (Italian, "Inoltrato"), WG
/// (German), TR (French), RV and Enc (Spanish, Portuguese), Doorst (Dutch).
const FORWARD_PREFIXES: &[&str] = &["fwd", "fw", "i", "wg", "tr", "rv", "enc", "doorst"];

/// The subject of a reply: one "Re: " before the original's subject without
/// its reply prefixes. A forward's "Fwd:" stays, so "Fwd: Plan" becomes "Re: Fwd: Plan".
pub fn reply_subject(original: &str) -> String {
    format!("Re: {}", without_prefixes(original, REPLY_PREFIXES))
}

/// The subject of a forward: one "Fwd: " before the original's.
pub fn forward_subject(original: &str) -> String {
    format!("Fwd: {}", without_prefixes(original, FORWARD_PREFIXES))
}

/// The subject as the screens show it: without the replies' "Re:", which only
/// repeats what the conversation already says. A forward keeps its "Fwd:".
pub fn shown_subject(subject: &str) -> String {
    without_prefixes(subject, REPLY_PREFIXES).to_owned()
}

/// Without any reply or forward prefix, for file names.
pub fn base_subject(subject: &str) -> &str {
    let mut rest = subject.trim();
    loop {
        let shorter = without_prefixes(without_prefixes(rest, REPLY_PREFIXES), FORWARD_PREFIXES);
        if shorter == rest {
            return rest;
        }
        rest = shorter;
    }
}

/// `subject` with every leading prefix from `prefixes` taken off, each written
/// in any case, with a count ("Re[2]:", "Re(3):") or a space before the colon.
fn without_prefixes<'a>(subject: &'a str, prefixes: &[&str]) -> &'a str {
    let mut rest = subject.trim();
    while let Some(after) = after_prefix(rest, prefixes) {
        rest = after.trim_start();
    }
    rest
}

fn after_prefix<'a>(subject: &'a str, prefixes: &[&str]) -> Option<&'a str> {
    let word_end = subject
        .char_indices()
        .find(|(_, character)| !character.is_alphabetic())
        .map(|(index, _)| index)?;
    let word = subject[..word_end].to_lowercase();
    if !prefixes.contains(&word.as_str()) {
        return None;
    }
    let mut rest = &subject[word_end..];
    for (open, close) in [('[', ']'), ('(', ')')] {
        if let Some(inside) = rest.strip_prefix(open)
            && let Some((count, after)) = inside.split_once(close)
            && !count.is_empty()
            && count.chars().all(|character| character.is_ascii_digit())
        {
            rest = after;
        }
    }
    let rest = rest.trim_start_matches(' ');
    rest.strip_prefix(':').or_else(|| rest.strip_prefix('：'))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_reply_has_one_re_however_many_prefixes_the_original_had() {
        assert_eq!(reply_subject("Dinner"), "Re: Dinner");
        assert_eq!(reply_subject("Re: Dinner"), "Re: Dinner");
        assert_eq!(reply_subject("RE: R: Re[2]: AW : Dinner"), "Re: Dinner");
        assert_eq!(reply_subject("Fwd: Dinner"), "Re: Fwd: Dinner");
        assert_eq!(reply_subject("Agenda: lunedì"), "Re: Agenda: lunedì");
        assert_eq!(reply_subject("Results"), "Re: Results");
    }

    #[test]
    fn a_forward_has_one_fwd() {
        assert_eq!(forward_subject("Fw: I: Plan"), "Fwd: Plan");
        assert_eq!(forward_subject("Re: Plan"), "Fwd: Re: Plan");
    }

    #[test]
    fn screens_show_subjects_without_re() {
        assert_eq!(shown_subject("R: Re: preventivi"), "preventivi");
        assert_eq!(shown_subject("Re: Fwd: Plan"), "Fwd: Plan");
        assert_eq!(shown_subject("Re:"), "");
        assert_eq!(base_subject("Re: Fwd: R: Plan"), "Plan");
    }
}
