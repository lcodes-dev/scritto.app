mod support;

use std::sync::Arc;

use jiff::{ToSpan, ZonedDateTime};
use scritto_core::{DraftChanges, InboxFilters, NewDraft, Scritto, UserAction};
use support::fake_mail_server::{FakeMailServer, PASSWORD};
use support::fake_smtp_server::FakeSmtpServer;

struct Setup {
    _profile: tempfile::TempDir,
    scritto: Arc<Scritto>,
    mail_server: FakeMailServer,
    smtp_server: FakeSmtpServer,
    account_id: String,
}

/// Screens pretend it's four days from now, so follow-ups after three days are due.
async fn signed_in_with(password: &str) -> Setup {
    let mail_server = FakeMailServer::start(false).await;
    let smtp_server = FakeSmtpServer::start().await;
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    scritto.pretend_the_time_is(ZonedDateTime::now().checked_add(4.days()).unwrap());
    let account_id = scritto
        .add_test_account(mail_server.port, smtp_server.port, "me@example.com", password)
        .unwrap();
    let setup = Setup {
        _profile: profile,
        scritto: Arc::new(scritto),
        mail_server,
        smtp_server,
        account_id,
    };
    setup.scritto.sync_account_once(&setup.account_id).await.ok();
    setup
}

impl Setup {
    fn write(&self, draft_id: &str, to: &str, subject: &str, body: &str, follow_up_after_days: u32) {
        let draft = self.scritto.read_draft_screen(draft_id).unwrap().unwrap();
        self.scritto
            .save_draft(
                draft_id,
                &DraftChanges {
                    sender_address_id: draft.sender_address_id,
                    to: to.to_owned(),
                    cc: String::new(),
                    bcc: String::new(),
                    subject: subject.to_owned(),
                    body: body.to_owned(),
                    follow_up_after_days,
                },
            )
            .unwrap();
    }

    async fn send(&self, draft_id: &str) {
        self.scritto
            .perform_user_action(UserAction::SendDraft {
                draft_id: draft_id.to_owned(),
            })
            .unwrap();
        self.scritto.send_outbox_without_waiting().await.unwrap();
    }

    fn first_message_id_of(&self, subject: &str) -> String {
        let search = InboxFilters {
            search_text: subject.to_owned(),
            ..InboxFilters::default()
        };
        let conversation_id = self.scritto.read_inbox_screen(&search, 0, 1).unwrap().rows[0]
            .conversation_id
            .clone();
        let conversation = self
            .scritto
            .read_conversation_screen(&conversation_id, None)
            .unwrap()
            .unwrap();
        conversation.messages[0].message_id.clone()
    }
}

#[tokio::test]
async fn a_new_email_is_sent_and_kept_in_sent_on_the_server_too() {
    let setup = signed_in_with(PASSWORD).await;
    let draft_id = setup.scritto.start_draft(&NewDraft::New).unwrap();
    setup.write(
        &draft_id,
        "Anna Ferri <anna@example.com>",
        "Lunch on Friday",
        "Shall we?",
        0,
    );

    setup.send(&draft_id).await;

    let received = setup.smtp_server.received();
    assert_eq!(received.len(), 1);
    assert_eq!(received[0].recipients, ["anna@example.com"]);
    assert!(received[0].data.contains("Subject: Lunch on Friday"));
    let message_id_header = received[0]
        .data
        .split_once("Message-ID: <")
        .and_then(|(_, rest)| rest.split_once('>'))
        .unwrap()
        .0;
    assert_eq!(setup.mail_server.folders_of(message_id_header), ["Sent"]);
    assert!(setup.scritto.read_draft_screen(&draft_id).unwrap().is_none());
}

#[tokio::test]
async fn a_reply_quotes_the_original_and_continues_its_conversation() {
    let setup = signed_in_with(PASSWORD).await;
    setup
        .mail_server
        .deliver("INBOX", "dinner@example.com", "Dinner on Friday");
    setup.scritto.sync_account_once(&setup.account_id).await.unwrap();
    let original_id = setup.first_message_id_of("dinner");

    let draft_id = setup
        .scritto
        .start_draft(&NewDraft::Reply {
            message_id: original_id,
            to_everyone: false,
        })
        .unwrap();
    let draft = setup.scritto.read_draft_screen(&draft_id).unwrap().unwrap();
    assert_eq!(draft.to, "Anna Ferri <anna@example.com>");
    assert_eq!(draft.subject, "Re: Dinner on Friday");
    assert!(draft.body.contains("Anna Ferri wrote:\n> Hello!"));
    let search = InboxFilters {
        search_text: "dinner".to_owned(),
        ..InboxFilters::default()
    };
    let conversation_id = setup.scritto.read_inbox_screen(&search, 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();
    setup.write(&draft_id, &draft.to, &draft.subject, &format!("See you there\n{}", draft.below), 0);

    setup
        .scritto
        .perform_user_action(UserAction::SendDraft {
            draft_id: draft_id.clone(),
        })
        .unwrap();
    let sending = setup.scritto.read_conversation_screen(&conversation_id, None).unwrap().unwrap();
    assert_eq!(sending.outgoing.len(), 1);
    assert_eq!(sending.outgoing[0].preview, "See you there");
    assert_eq!(sending.outgoing[0].problem, "");
    setup.scritto.send_outbox_without_waiting().await.unwrap();

    let received = setup.smtp_server.received();
    assert!(received[0].data.contains("In-Reply-To: <dinner@example.com>"));
    let conversation = setup
        .scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    assert_eq!(conversation.messages.len(), 2);
    assert_eq!(conversation.messages[1].sender_name, "Me");
    assert!(conversation.outgoing.is_empty());
    let lines = &conversation.shown_message.address_lines;
    assert_eq!(lines[0].label, "From");
    assert!(lines[0].people[0].ends_with("<me@example.com>") || lines[0].people[0] == "me@example.com");
    assert_eq!(lines[1].label, "To");
    assert_eq!(lines[1].people, ["Anna Ferri <anna@example.com>"]);
}

#[tokio::test]
async fn a_quick_reply_goes_from_the_address_it_was_sent_to_with_its_styling() {
    let setup = signed_in_with(PASSWORD).await;
    setup
        .mail_server
        .deliver("INBOX", "dinner@example.com", "Dinner on Friday");
    setup.scritto.sync_account_once(&setup.account_id).await.unwrap();
    let original_id = setup.first_message_id_of("dinner");

    let senders = setup.scritto.read_reply_senders(&original_id).unwrap();
    assert_eq!(senders.sender_address_id, setup.account_id);
    assert!(!senders.sender_choices.is_empty());

    let draft_id = setup
        .scritto
        .start_draft(&NewDraft::Reply {
            message_id: original_id,
            to_everyone: false,
        })
        .unwrap();
    setup
        .scritto
        .save_draft_html(
            &draft_id,
            "<p>See you <strong>there</strong></p><img src=\"data:image/png;base64,iVBORw0KGgo=\" alt=\"map.png\">",
        )
        .unwrap();
    setup.send(&draft_id).await;

    let received = setup.smtp_server.received();
    assert!(received[0].data.contains("multipart/alternative"));
    assert!(received[0].data.contains("text/plain"));
    assert!(received[0].data.contains("<strong>there</strong>"));
    // The picture goes as an inline part, not as a data: URI.
    assert!(received[0].data.contains("multipart/related"));
    assert!(received[0].data.contains("src=3D\"cid:") || received[0].data.contains("src=\"cid:"));
    assert!(!received[0].data.contains("data:image/png"));
}

#[tokio::test]
async fn undo_takes_an_email_out_of_the_outbox_before_it_leaves() {
    let setup = signed_in_with(PASSWORD).await;
    let draft_id = setup.scritto.start_draft(&NewDraft::New).unwrap();
    setup.write(&draft_id, "anna@example.com", "Lunch", "Shall we?", 0);
    setup
        .scritto
        .perform_user_action(UserAction::SendDraft {
            draft_id: draft_id.clone(),
        })
        .unwrap();

    let undone = setup.scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    setup.scritto.send_outbox_without_waiting().await.unwrap();

    assert_eq!(undone.draft_to_reopen.as_deref(), Some(draft_id.as_str()));
    assert!(setup.smtp_server.received().is_empty());
    assert!(setup.scritto.read_draft_screen(&draft_id).unwrap().is_some());
}

#[tokio::test]
async fn an_email_the_server_refuses_stays_a_draft_and_shows_on_today() {
    let setup = signed_in_with("wrong").await;
    let draft_id = setup.scritto.start_draft(&NewDraft::New).unwrap();
    setup.write(&draft_id, "anna@example.com", "Lunch", "Shall we?", 0);

    setup.send(&draft_id).await;

    let today = setup.scritto.read_today_screen().unwrap();
    assert_eq!(today.not_sent.len(), 1);
    assert_eq!(today.not_sent[0].draft_id, draft_id);
    assert!(today.not_sent[0].send_problem.contains("127.0.0.1"));
}

#[tokio::test]
async fn a_sent_email_nobody_replied_to_comes_back_on_today() {
    let setup = signed_in_with(PASSWORD).await;
    let draft_id = setup.scritto.start_draft(&NewDraft::New).unwrap();
    setup.write(&draft_id, "Anna Ferri <anna@example.com>", "The quote", "Any news?", 3);

    setup.send(&draft_id).await;

    let today = setup.scritto.read_today_screen().unwrap();
    assert_eq!(today.no_reply_yet.len(), 1);
    assert_eq!(today.no_reply_yet[0].subject, "The quote");
    assert_eq!(today.no_reply_yet[0].recipients, "Anna Ferri");
}
