use std::collections::HashSet;

/// Keeps the layout and styling of an HTML email and drops everything that
/// could run code or reach the network on its own (scripts, forms, frames,
/// event handlers). Remote images stay in the markup; the web view's content
/// policy decides whether they load.
pub fn make_html_safe_to_show(html: &str) -> String {
    ammonia::Builder::default()
        .add_tags(["style", "center", "font"])
        .add_generic_attributes(["style", "class", "align", "valign", "width", "height", "bgcolor", "dir"])
        .add_tag_attributes("table", ["border", "cellpadding", "cellspacing", "role"])
        .add_tag_attributes("td", ["colspan", "rowspan", "nowrap"])
        .add_tag_attributes("th", ["colspan", "rowspan"])
        .add_tag_attributes("font", ["color", "face", "size"])
        .add_tag_attributes("img", ["src", "alt", "border"])
        .rm_clean_content_tags(["style"])
        .url_schemes(HashSet::from(["http", "https", "mailto", "cid", "data"]))
        .link_rel(Some("noopener noreferrer"))
        .strip_comments(true)
        .clean(html)
        .to_string()
}

/// Shows a plain-text email as HTML: escaped, line breaks kept, links clickable.
pub fn plain_text_as_html(text: &str) -> String {
    let mut html = String::from("<div style=\"white-space: pre-wrap; word-wrap: break-word\">");
    for (index, line) in text.lines().enumerate() {
        if index > 0 {
            html.push('\n');
        }
        html.push_str(&link_web_addresses(&escape_html(line)));
    }
    html.push_str("</div>");
    html
}

fn escape_html(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
}

fn link_web_addresses(escaped_line: &str) -> String {
    escaped_line
        .split(' ')
        .map(|word| {
            if word.starts_with("https://") || word.starts_with("http://") {
                format!("<a href=\"{word}\">{word}</a>")
            } else {
                word.to_owned()
            }
        })
        .collect::<Vec<_>>()
        .join(" ")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn scripts_and_event_handlers_are_removed() {
        let safe = make_html_safe_to_show(
            r#"<p onclick="steal()">Hi</p><script>steal()</script><iframe src="https://x.test"></iframe>"#,
        );
        assert_eq!(safe, "<p>Hi</p>");
    }

    #[test]
    fn newsletter_layout_and_styles_are_kept() {
        let safe = make_html_safe_to_show(
            r#"<style>.a{color:red}</style><table width="600" cellpadding="0"><tr><td class="a" style="padding:8px">Hi</td></tr></table>"#,
        );
        assert!(safe.contains("<style>.a{color:red}</style>"));
        assert!(safe.contains(r#"<table width="600" cellpadding="0">"#));
        assert!(safe.contains(r#"<td class="a" style="padding:8px">"#));
    }

    #[test]
    fn plain_text_keeps_lines_and_links_web_addresses() {
        assert_eq!(
            plain_text_as_html("Hi <you>\nsee https://scritto.app now"),
            "<div style=\"white-space: pre-wrap; word-wrap: break-word\">Hi &lt;you&gt;\nsee <a href=\"https://scritto.app\">https://scritto.app</a> now</div>"
        );
    }
}
