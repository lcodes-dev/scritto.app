mod support;

use std::sync::Arc;

use scritto_core::{DraftChanges, InboxFilters, NewDraft, Scritto, UserAction};
use support::fake_jmap_server::{FakeJmapServer, TOKEN};

struct Setup {
    _profile: tempfile::TempDir,
    scritto: Arc<Scritto>,
    server: FakeJmapServer,
    account_id: String,
}

async fn signed_in_to_fastmail() -> Setup {
    let server = FakeJmapServer::start().await;
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let account_id = scritto
        .add_test_jmap_account(&server.session_address, "me@example.com", TOKEN)
        .unwrap();
    let sender_address = "anna@example.com".to_owned();
    scritto
        .perform_user_action(UserAction::AllowSender { sender_address })
        .unwrap();
    Setup {
        _profile: profile,
        scritto: Arc::new(scritto),
        server,
        account_id,
    }
}

impl Setup {
    async fn sync(&self) {
        self.scritto.sync_account_once(&self.account_id).await.unwrap();
    }

    fn inbox(&self) -> Vec<(String, bool)> {
        let inbox = self
            .scritto
            .read_inbox_screen(&InboxFilters::default(), 0, 100)
            .unwrap();
        inbox.rows.into_iter().map(|row| (row.subject, row.is_unread)).collect()
    }

    fn conversation_with_subject(&self, subject: &str) -> String {
        let search = InboxFilters {
            search_text: subject.to_owned(),
            ..InboxFilters::default()
        };
        let results = self.scritto.read_inbox_screen(&search, 0, 1).unwrap();
        results.rows[0].conversation_id.clone()
    }

    fn perform(&self, action: UserAction) {
        self.scritto.perform_user_action(action).unwrap();
    }
}

#[tokio::test]
async fn mail_in_the_inbox_appears_and_mail_elsewhere_does_not() {
    let setup = signed_in_to_fastmail().await;
    setup.server.deliver("inbox", "dinner@example.com", "Dinner on Friday");
    setup.server.deliver("receipts", "receipt@example.com", "Your receipt");

    setup.sync().await;

    assert_eq!(setup.inbox(), [("Dinner on Friday".to_owned(), true)]);
}

#[tokio::test]
async fn new_mail_and_changes_made_in_other_apps_arrive_on_the_next_pass() {
    let setup = signed_in_to_fastmail().await;
    setup.server.deliver("inbox", "dinner@example.com", "Dinner on Friday");
    setup.server.deliver("inbox", "report@example.com", "Monthly report");
    setup.sync().await;

    setup.server.read_email("dinner@example.com");
    setup.server.move_email("report@example.com", "archive");
    setup.server.deliver("inbox", "trip@example.com", "Trip to Turin");
    setup.sync().await;

    assert_eq!(
        setup.inbox(),
        [
            ("Trip to Turin".to_owned(), true),
            ("Dinner on Friday".to_owned(), false)
        ]
    );
}

#[tokio::test]
async fn mail_deleted_on_the_server_stays_in_scritto_as_archived() {
    let setup = signed_in_to_fastmail().await;
    setup.server.deliver("inbox", "dinner@example.com", "Dinner on Friday");
    setup.sync().await;

    setup.server.delete_email("dinner@example.com");
    setup.sync().await;

    assert!(setup.inbox().is_empty());
    let search = InboxFilters {
        search_text: "Dinner".to_owned(),
        ..InboxFilters::default()
    };
    assert_eq!(setup.scritto.read_inbox_screen(&search, 0, 10).unwrap().rows.len(), 1);
}

#[tokio::test]
async fn reading_and_archiving_in_scritto_reach_the_server() {
    let setup = signed_in_to_fastmail().await;
    setup.server.deliver("inbox", "dinner@example.com", "Dinner on Friday");
    setup.sync().await;

    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::MarkConversationAsRead {
        conversation_id: conversation_id.clone(),
    });
    setup.perform(UserAction::ArchiveConversation { conversation_id });
    setup.sync().await;

    assert!(setup.server.is_read("dinner@example.com"));
    assert_eq!(setup.server.mailboxes_of("dinner@example.com"), ["archive"]);
    assert!(setup.inbox().is_empty());
}

#[tokio::test]
async fn sending_submits_the_email_and_keeps_one_copy_in_sent() {
    let setup = signed_in_to_fastmail().await;
    setup.sync().await;
    let draft_id = setup.scritto.start_draft(&NewDraft::New).unwrap();
    let draft = setup.scritto.read_draft_screen(&draft_id).unwrap().unwrap();
    setup
        .scritto
        .save_draft(
            &draft_id,
            &DraftChanges {
                sender_address_id: draft.sender_address_id,
                to: "Anna Ferri <anna@example.com>".to_owned(),
                cc: String::new(),
                bcc: "marco@example.com".to_owned(),
                subject: "Lunch on Friday".to_owned(),
                body: "Shall we?".to_owned(),
                follow_up_after_days: 0,
            },
        )
        .unwrap();

    setup.perform(UserAction::SendDraft { draft_id });
    setup.scritto.send_outbox_without_waiting().await.unwrap();
    setup.sync().await;

    let submissions = setup.server.submissions();
    assert_eq!(submissions.len(), 1);
    assert_eq!(submissions[0].recipients, ["anna@example.com", "marco@example.com"]);
    assert!(submissions[0].raw.contains("Subject: Lunch on Friday"));
    assert_eq!(setup.server.emails_in("sent").len(), 1);
    let conversation_id = setup.conversation_with_subject("Lunch");
    let conversation = setup
        .scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    assert_eq!(conversation.messages.len(), 1);
}
