//! Fixed demo data. Names and companies are invented.

use super::*;

const NEWSLETTER_HTML: &str = r#"<!DOCTYPE html>
<html><head><style>
  body { margin:0; background:#f3f1ec; font-family: Georgia, 'Times New Roman', serif; color:#222; }
  .wrap { max-width: 600px; margin: 0 auto; padding: 24px; }
  .mast { background:#1f3a5f; color:#fff; padding: 22px 26px; border-radius: 10px 10px 0 0; }
  .mast h1 { margin:0; font-size: 26px; letter-spacing: .5px; }
  .mast p { margin: 6px 0 0; opacity: .8; font-family: Helvetica, Arial, sans-serif; font-size: 13px; }
  .card { background:#fff; padding: 22px 26px; border: 1px solid #e4e0d8; }
  .card h2 { font-size: 19px; margin: 0 0 8px; color:#1f3a5f; }
  .card p { font-size: 15px; line-height: 1.55; margin: 0 0 12px; }
  .row { display:flex; gap: 14px; }
  .pill { display:inline-block; background:#e8eef7; color:#1f3a5f; border-radius: 999px; padding: 3px 10px;
          font: 600 12px Helvetica, Arial, sans-serif; }
  table.t { border-collapse: collapse; width: 100%; font: 14px Helvetica, Arial, sans-serif; }
  table.t td { border-top: 1px solid #eee; padding: 8px 4px; }
  table.t td.n { text-align: right; color:#2e7d32; font-weight: 600; }
  .btn { display:inline-block; background:#c2410c; color:#fff; padding: 10px 18px; border-radius: 6px;
         font: 600 14px Helvetica, Arial, sans-serif; text-decoration:none; }
  .foot { font: 12px Helvetica, Arial, sans-serif; color:#888; padding: 16px 26px; }
</style></head>
<body><div class="wrap">
  <div class="mast"><h1>The Slow Ledger</h1><p>Issue 48 · A weekly letter about small software businesses</p></div>
  <div class="card">
    <span class="pill">This week</span>
    <h2>Buy once, own it forever</h2>
    <p>Three indie apps switched from subscriptions back to a one-time price this year. Here is what happened to
       their revenue, their support load, and their sleep.</p>
    <table class="t">
      <tr><td>Notebook app, 6 months after</td><td class="n">+18%</td></tr>
      <tr><td>Photo tool, 6 months after</td><td class="n">+4%</td></tr>
      <tr><td>Mail client, 6 months after</td><td class="n">+31%</td></tr>
    </table>
    <p style="margin-top:14px"><a class="btn" href="https://example.com/issue-48">Read the full issue</a></p>
  </div>
  <div class="card" style="border-top:0">
    <h2>Also inside</h2>
    <ul style="font-size:15px; line-height:1.6; padding-left:20px; margin:0">
      <li>Pricing pages that don't apologise</li>
      <li>Offline-first is a feature people pay for</li>
      <li>Reader mail: “how do you handle refunds?”</li>
    </ul>
  </div>
  <div class="foot">You get this because you subscribed at slowledger.example. Unsubscribe any time.</div>
</div></body></html>"#;

pub(super) fn store() -> Store {
    use InboxSection::*;
    let e = |id,
             account,
             from_name,
             from_addr,
             subject,
             snippet,
             when,
             section,
             unread,
             needs_reply,
             bundle: Option<&'static str>,
             body: &'static str| Email {
        id,
        account,
        from_name,
        from_addr,
        subject,
        snippet,
        when,
        section,
        unread,
        needs_reply,
        bundle,
        body: Body::Text(body.into()),
    };

    let mut emails = vec![
        e(1, "work", "Marta Rossi", "marta@studio-rossi.example", "Contract draft: can you check section 4?",
          "I attached the new draft. Section 4 changed the payment terms, can you confirm by Friday?",
          "09:12", Today, true, true, None,
          "Hi Lorenzo,\n\nI attached the new draft of the contract. Section 4 changed the payment terms: 30 days instead of 60, and a small deposit up front.\n\nCan you confirm by Friday so we can sign next week?\n\nThanks,\nMarta"),
        e(2, "personal", "Luca Bianchi", "luca@example.com", "Dinner on Saturday?",
          "We're thinking of the new place near the station, 8pm. Are you in?",
          "08:40", Today, true, true, None,
          "Hey!\n\nWe're thinking of the new place near the station, Saturday at 8pm. Giulia is coming too.\n\nAre you in?\n\nL."),
        e(3, "work", "Hetzner Billing", "billing@hetzner.example", "Your invoice for November",
          "Invoice 2026-11-0042 is available. Amount: €23.80.",
          "07:05", Today, true, false, None,
          "Hello,\n\nyour invoice 2026-11-0042 for November is now available in your account. Amount due: €23.80, charged to the card on file on 10 December.\n\nKind regards,\nBilling"),
        e(4, "personal", "The Slow Ledger", "letters@slowledger.example", "Buy once, own it forever",
          "Three indie apps switched back to a one-time price. Here is what happened.",
          "06:30", Today, true, false, Some("Newsletters"), ""),
        e(5, "work", "GitHub", "noreply@github.example", "[scritto] New issue: Sync stalls on large folders",
          "A new issue was opened by a contributor.",
          "06:02", Today, true, false, Some("Notifications"),
          "A new issue was opened: Sync stalls on large folders."),
        e(6, "work", "Linear", "notify@linear.example", "3 issues assigned to you",
          "SCR-12, SCR-15 and SCR-19 were assigned to you.",
          "Yesterday", Yesterday, false, false, Some("Notifications"),
          "SCR-12, SCR-15 and SCR-19 were assigned to you."),
        e(7, "work", "Anna Weber", "anna@weber-design.example", "Logo files for Scritto",
          "Here are the final logo files in SVG and PNG, plus the dark variant.",
          "Yesterday", Yesterday, false, false, None,
          "Hi,\n\nhere are the final logo files in SVG and PNG, plus the dark variant you asked for. Let me know if the icon needs a squarer version for Linux launchers.\n\nAnna"),
        e(8, "personal", "Morning Brew Digest", "digest@brew.example", "Your Thursday digest",
          "Five stories in four minutes.",
          "Tue", EarlierThisWeek, false, false, Some("Newsletters"),
          "Five stories in four minutes."),
        e(9, "personal", "Sara Conti", "sara.conti@example.com", "Photos from the hike",
          "Uploaded everything to the shared album, the one at the lake is the best.",
          "Mon", EarlierThisWeek, false, false, None,
          "Uploaded everything to the shared album. The one at the lake is the best, I think we should print it.\n\nSara"),
    ];
    emails[3].body = Body::Html {
        html: NEWSLETTER_HTML.into(),
        text: "The Slow Ledger, issue 48: Buy once, own it forever.\n\nThree indie apps switched from subscriptions back to a one-time price this year...".into(),
    };

    Store {
        emails,
        todos: vec![
            Todo { id: 1, title: "Review contract section 4", due: "Fri", done: false, email: Some(1) },
            Todo { id: 2, title: "Pay Hetzner invoice", due: "Today", done: false, email: Some(3) },
            Todo { id: 3, title: "Send logo feedback to Anna", due: "Today", done: true, email: Some(7) },
        ],
        reminders: vec![Reminder { title: "Answer Luca about Saturday", at: "18:00", email: Some(2) }],
        new_senders: vec![NewSender {
            name: "Paolo Greco",
            addr: "paolo@greco-legal.example",
            subject: "Introduction from Marta",
        }],
        events: vec![
            Event { time: "11:00", title: "Call with Marta", detail: "Contract review · 30 min" },
            Event { time: "14:30", title: "Dentist", detail: "Via Roma 12" },
            Event { time: "18:00", title: "Reminder: answer Luca", detail: "From “Dinner on Saturday?”" },
        ],
    }
}
