//! Fake mailbox used by the sample. No network, no disk.

use crate::*;

struct M {
    id: &'static str,
    account: &'static str,
    name: &'static str,
    addr: &'static str,
    subject: &'static str,
    preview: &'static str,
    time: &'static str,
    unread: bool,
    attach: bool,
    needs_reply: bool,
    new_sender: bool,
}

const MESSAGES: &[M] = &[
    M { id: "m1", account: "personal", name: "Giulia Rossi", addr: "giulia@studio-rossi.it",
        subject: "Contract draft for the spring project",
        preview: "Hi Lorenzo, attached is the draft. Could you check section 4 before Friday?",
        time: "09:14", unread: true, attach: true, needs_reply: true, new_sender: false },
    M { id: "m2", account: "work", name: "Marco Bianchi", addr: "marco@acme.dev",
        subject: "Re: Release planning",
        preview: "Sounds good. Let's freeze on Monday and ship Wednesday.",
        time: "08:52", unread: true, attach: false, needs_reply: false, new_sender: false },
    M { id: "m3", account: "personal", name: "Fastmail", addr: "billing@fastmail.com",
        subject: "Your invoice for December",
        preview: "Thanks for being a customer. Your invoice is attached.",
        time: "07:30", unread: false, attach: true, needs_reply: false, new_sender: false },
    M { id: "m4", account: "work", name: "Sara Conti", addr: "sara@acme.dev",
        subject: "Design review notes",
        preview: "Notes from today. Two open points on the Today page density.",
        time: "Yesterday", unread: false, attach: false, needs_reply: true, new_sender: false },
    M { id: "m5", account: "personal", name: "Luca Moretti", addr: "luca.moretti@gmail.com",
        subject: "Dinner on Saturday?",
        preview: "We're thinking 8pm at the usual place. Are you in?",
        time: "Tue", unread: false, attach: false, needs_reply: false, new_sender: false },
    M { id: "m6", account: "personal", name: "Nora Weber", addr: "nora@newstartup.io",
        subject: "Quick intro",
        preview: "Hi! A mutual friend suggested I reach out about your email app.",
        time: "10:02", unread: true, attach: false, needs_reply: false, new_sender: true },
    M { id: "m7", account: "personal", name: "The Slow Ledger", addr: "issue@slowledger.example",
        subject: "Issue 48: Buy once, own it forever",
        preview: "Three indie apps went back to a one-time price. Here is what happened.",
        time: "06:30", unread: false, attach: false, needs_reply: false, new_sender: false },
];

pub(crate) fn state() -> State {
    let messages = MESSAGES
        .iter()
        .map(|m| Message {
            needs_reply: m.needs_reply,
            from_new_sender: m.new_sender,
            detail: MessageDetail {
                summary: MessageSummary {
                    id: m.id.into(),
                    account: m.account.into(),
                    from_name: m.name.into(),
                    from_address: m.addr.into(),
                    subject: m.subject.into(),
                    preview: m.preview.into(),
                    time_label: m.time.into(),
                    unread: m.unread,
                    has_attachment: m.attach,
                    linked_todo: (m.id == "m1").then(|| "Review contract section 4".to_string()),
                },
                to: vec!["Lorenzo <lorenzo@example.com>".into()],
                date_label: format!("Today, {}", m.time),
                html_body: html_for(m),
            },
        })
        .collect();

    State {
        messages,
        todos: vec![
            Todo { id: "t1".into(), title: "Review contract section 4".into(),
                   due_label: "Today".into(), message_id: Some("m1".into()), done: false },
            Todo { id: "t2".into(), title: "Book flights for Berlin".into(),
                   due_label: "Today".into(), message_id: None, done: false },
        ],
        reminders: vec![Reminder {
            id: "r1".into(), title: "Answer Giulia about the contract".into(),
            time_label: "16:00".into(), message_id: Some("m1".into()), done: false,
        }],
        events: vec![
            TodayRow { id: "e1".into(), kind: RowKind::Event, title: "Design sync".into(),
                       detail: "Video call".into(), time_label: "11:30".into(), message_id: None },
            TodayRow { id: "e2".into(), kind: RowKind::Event, title: "Dentist".into(),
                       detail: "Via Roma 12".into(), time_label: "17:00".into(), message_id: None },
        ],
        bundles: vec![
            BundleCard { name: "Notifications".into(), count: 7,
                         senders: vec!["GitHub".into(), "Linear".into(), "Apple".into()] },
            BundleCard { name: "Newsletters".into(), count: 4,
                         senders: vec!["This Week in Rust".into(), "Stratechery".into()] },
        ],
        blocked: vec![],
    }
}

fn html_for(m: &M) -> String {
    if m.id == "m7" {
        return NEWSLETTER_HTML.to_string();
    }
    if m.id == "m1" {
        // One "real-looking" HTML email to exercise the web view.
        return r#"<div style="font-family:-apple-system,system-ui,sans-serif;max-width:560px">
<p>Hi Lorenzo,</p>
<p>attached is the draft for the spring project. Could you check <strong>section 4</strong> (payment terms) before Friday?</p>
<table style="border-collapse:collapse;margin:16px 0;width:100%">
<tr><th style="text-align:left;border-bottom:1px solid #ddd;padding:6px">Milestone</th><th style="text-align:right;border-bottom:1px solid #ddd;padding:6px">Amount</th></tr>
<tr><td style="padding:6px">Kick-off</td><td style="text-align:right;padding:6px">€ 2,000</td></tr>
<tr><td style="padding:6px">Delivery</td><td style="text-align:right;padding:6px">€ 4,500</td></tr>
</table>
<p style="background:#f4f6fa;border-radius:8px;padding:12px">📎 contract-draft-v2.pdf (184 KB)</p>
<p>Thanks,<br>Giulia</p>
<p style="color:#888;font-size:12px">Studio Rossi · Milano</p>
</div>"#
            .to_string();
    }
    format!(
        "<div style=\"font-family:-apple-system,system-ui,sans-serif\"><p>{}</p><p>— {}</p></div>",
        m.preview, m.name
    )
}

/// A newsletter built the way real marketing email is: nested layout tables,
/// a 600 px centred column, a coloured masthead, an inline SVG hero (data:
/// URIs, since remote loads are blocked), a two-column story grid, a stats
/// table, bulletproof buttons, a sponsor box, a mobile media query and a
/// legal footer with unsubscribe links. Used to compare HTML rendering.
const NEWSLETTER_HTML: &str = r##"<style>
  .nl { background:#f3f1ec; margin:-8px 0 0; padding:24px 0; }
  .nl table { border-collapse:collapse; }
  .nl td { font-family: Georgia, 'Times New Roman', serif; color:#222; }
  .nl .sans, .nl .sans td { font-family: Helvetica, Arial, sans-serif; }
  .nl a { color:#c2410c; }
  .nl .btn a { display:inline-block; background:#c2410c; color:#fff !important; padding:11px 20px; border-radius:6px;
               font:600 14px Helvetica, Arial, sans-serif; text-decoration:none; }
  .nl .ghost a { display:inline-block; border:1px solid #1f3a5f; color:#1f3a5f !important; padding:9px 16px;
                 border-radius:6px; font:600 13px Helvetica, Arial, sans-serif; text-decoration:none; }
  .nl .pill { display:inline-block; background:#e8eef7; color:#1f3a5f; border-radius:999px; padding:3px 10px;
              font:600 11px Helvetica, Arial, sans-serif; letter-spacing:.6px; text-transform:uppercase; }
  .nl .stat td { border-top:1px solid #eee; padding:9px 4px; font:14px Helvetica, Arial, sans-serif; }
  .nl .up { color:#2e7d32; font-weight:700; text-align:right; }
  .nl .down { color:#b91c1c; font-weight:700; text-align:right; }
  @media (max-width: 620px) {
    .nl .col { display:block !important; width:100% !important; }
    .nl .hide-m { display:none !important; }
  }
</style>
<div class="nl">
<table role="presentation" width="100%"><tr><td align="center">
<table role="presentation" width="600" style="max-width:600px;width:100%;background:#fff;border:1px solid #e4e0d8;border-radius:10px;overflow:hidden">

  <tr><td style="background:#1f3a5f;padding:20px 26px">
    <table role="presentation" width="100%"><tr>
      <td style="color:#fff;font-size:26px;font-weight:bold;letter-spacing:.5px">The Slow Ledger</td>
      <td class="sans hide-m" align="right" style="color:#c9d6ea;font-size:12px">Issue 48 · 4 Dec 2026<br><a href="https://slowledger.example/web/48" style="color:#fff">View in browser</a></td>
    </tr></table>
  </td></tr>

  <tr><td>
    <img alt="Chart going up" width="600" style="display:block;width:100%;height:auto" src="data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 600 200'><rect width='600' height='200' fill='%23fde7d4'/><circle cx='520' cy='50' r='34' fill='%23f59e0b'/><polyline points='0,170 90,150 170,160 250,110 330,125 410,70 490,90 600,40' fill='none' stroke='%23c2410c' stroke-width='6'/><rect x='0' y='170' width='600' height='30' fill='%231f3a5f' opacity='.12'/></svg>">
  </td></tr>

  <tr><td style="padding:22px 26px 6px">
    <span class="pill">Lead story</span>
    <h1 style="font-size:24px;line-height:1.25;margin:10px 0 8px;color:#1f3a5f">Buy once, own it forever</h1>
    <p style="font-size:16px;line-height:1.6;margin:0 0 14px">Three indie apps switched from subscriptions back to a one-time price this year. Here is what happened to their revenue, their support load, and their sleep.</p>
    <table role="presentation" width="100%" class="stat">
      <tr><td>Notebook app, 6 months after</td><td class="up">+18%</td></tr>
      <tr><td>Photo tool, 6 months after</td><td class="up">+4%</td></tr>
      <tr><td>Mail client, 6 months after</td><td class="up">+31%</td></tr>
      <tr><td>Support tickets per 1,000 users</td><td class="down">−22%</td></tr>
    </table>
    <table role="presentation" style="margin:18px 0 8px"><tr>
      <td class="btn"><a href="https://slowledger.example/48/lead">Read the full story</a></td>
      <td style="width:10px"></td>
      <td class="ghost"><a href="https://slowledger.example/48/data">Get the data</a></td>
    </tr></table>
  </td></tr>

  <tr><td style="padding:10px 18px 4px"><hr style="border:0;border-top:1px solid #eee;margin:0 8px"></td></tr>

  <tr><td style="padding:8px 14px">
    <table role="presentation" width="100%"><tr>
      <td class="col" width="50%" valign="top" style="padding:10px 12px">
        <img alt="" width="100%" style="display:block;border-radius:8px;margin-bottom:10px" src="data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 260 120'><rect width='260' height='120' fill='%23e8eef7'/><rect x='24' y='26' width='90' height='68' rx='6' fill='%231f3a5f'/><rect x='130' y='34' width='100' height='10' rx='5' fill='%231f3a5f' opacity='.5'/><rect x='130' y='56' width='80' height='10' rx='5' fill='%231f3a5f' opacity='.3'/><rect x='130' y='78' width='60' height='10' rx='5' fill='%231f3a5f' opacity='.2'/></svg>">
        <h2 style="font-size:17px;margin:0 0 6px;color:#1f3a5f">Pricing pages that don't apologise</h2>
        <p style="font-size:14px;line-height:1.55;margin:0 0 8px">One price, one button, a refund promise. Why the shortest pricing pages convert best.</p>
        <a class="sans" style="font-size:13px;font-weight:600" href="https://slowledger.example/48/pricing">Read more →</a>
      </td>
      <td class="col" width="50%" valign="top" style="padding:10px 12px">
        <img alt="" width="100%" style="display:block;border-radius:8px;margin-bottom:10px" src="data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 260 120'><rect width='260' height='120' fill='%23ecf6ec'/><path d='M40 90 L90 40 L130 70 L170 30 L220 60' fill='none' stroke='%232e7d32' stroke-width='5'/><circle cx='170' cy='30' r='7' fill='%232e7d32'/></svg>">
        <h2 style="font-size:17px;margin:0 0 6px;color:#1f3a5f">Offline-first is a feature people pay for</h2>
        <p style="font-size:14px;line-height:1.55;margin:0 0 8px">Survey of 1,200 readers: 61% would pay more for an app that works on a plane.</p>
        <a class="sans" style="font-size:13px;font-weight:600" href="https://slowledger.example/48/offline">Read more →</a>
      </td>
    </tr></table>
  </td></tr>

  <tr><td style="padding:6px 26px 18px">
    <table role="presentation" width="100%" style="background:#fff8e6;border:1px dashed #e0b24a;border-radius:8px">
      <tr><td class="sans" style="padding:14px 16px;font-size:13px;line-height:1.5;color:#5c4400">
        <strong style="letter-spacing:.5px">SPONSOR</strong> · Tiny Invoices: send a PDF invoice from the menu bar. One-time price, no account.
        <a href="https://sponsor.example/tiny" style="color:#5c4400;font-weight:600">Try it free</a>
      </td></tr>
    </table>
  </td></tr>

  <tr><td style="padding:0 26px 20px">
    <h2 style="font-size:17px;margin:0 0 8px;color:#1f3a5f">Reader mail</h2>
    <blockquote style="margin:0;padding:10px 14px;border-left:3px solid #c2410c;background:#faf7f2;font-style:italic;font-size:15px;line-height:1.55">“How do you handle refunds on a one-time purchase without a support team?”<br><span class="sans" style="font-style:normal;font-size:12px;color:#777">— Anna, Bologna</span></blockquote>
    <ul style="font-size:15px;line-height:1.6;padding-left:20px;margin:12px 0 0">
      <li>Refund automatically within 30 days, no questions.</li>
      <li>Ask one optional question in the refund form.</li>
      <li>Read the answers every Friday.</li>
    </ul>
  </td></tr>

  <tr><td class="sans" style="background:#f7f5f0;border-top:1px solid #e4e0d8;padding:16px 26px;font-size:12px;line-height:1.6;color:#888">
    <table role="presentation" width="100%"><tr>
      <td>You get this because you subscribed at slowledger.example.<br>The Slow Ledger · Via Example 1 · 20100 Milano</td>
      <td align="right" valign="top" style="white-space:nowrap"><a href="https://slowledger.example/unsubscribe" style="color:#888">Unsubscribe</a> · <a href="https://slowledger.example/prefs" style="color:#888">Preferences</a></td>
    </tr></table>
  </td></tr>

</table>
</td></tr></table>
</div>"##;
