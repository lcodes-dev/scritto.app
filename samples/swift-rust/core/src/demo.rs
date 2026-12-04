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
