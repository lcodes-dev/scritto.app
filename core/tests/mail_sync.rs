mod support;

use std::sync::Arc;

use scritto_core::{InboxFilters, Scritto, UserAction};
use support::fake_mail_server::{FakeMailServer, PASSWORD};

struct Setup {
    _profile: tempfile::TempDir,
    scritto: Arc<Scritto>,
    server: FakeMailServer,
    account_id: String,
}

async fn signed_in_to(acts_like_gmail: bool) -> Setup {
    let server = FakeMailServer::start(acts_like_gmail).await;
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let account_id = scritto
        .add_test_account(server.port, 0, "me@example.com", PASSWORD)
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

    fn inbox_subjects(&self) -> Vec<String> {
        let inbox = self
            .scritto
            .read_inbox_screen(&InboxFilters::default(), 0, 100)
            .unwrap();
        inbox.rows.into_iter().map(|row| row.subject).collect()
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
async fn new_mail_on_the_server_appears_in_the_inbox() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.server.deliver("Archive", "old@example.com", "Old news");

    setup.sync().await;

    assert_eq!(setup.inbox_subjects(), ["Dinner on Friday"]);
}

#[tokio::test]
async fn archiving_in_scritto_moves_the_message_on_the_server() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;

    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::ArchiveConversation { conversation_id });
    setup.sync().await;

    assert_eq!(setup.server.folders_of("first@example.com"), ["Archive"]);
    assert!(setup.inbox_subjects().is_empty());
}

#[tokio::test]
async fn reading_in_scritto_marks_the_message_read_on_the_server() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;

    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::OpenConversation { conversation_id });
    setup.sync().await;

    assert!(setup.server.is_read("first@example.com"));
}

#[tokio::test]
async fn reading_on_another_device_marks_the_conversation_read_in_scritto() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;

    setup.server.set_read("first@example.com", true);
    setup.sync().await;

    let inbox = setup
        .scritto
        .read_inbox_screen(&InboxFilters::default(), 0, 10)
        .unwrap();
    assert!(!inbox.rows[0].is_unread);
}

#[tokio::test]
async fn a_message_moved_to_the_trash_elsewhere_follows_in_one_sync() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;

    setup.server.move_message("first@example.com", "INBOX", "Trash");
    setup.sync().await;

    assert!(setup.inbox_subjects().is_empty());
    let search = InboxFilters {
        search_text: "dinner".to_owned(),
        ..InboxFilters::default()
    };
    assert_eq!(
        setup
            .scritto
            .read_inbox_screen(&search, 0, 10)
            .unwrap()
            .conversation_count,
        0
    );
}

#[tokio::test]
async fn mail_deleted_on_the_server_stays_in_scritto() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("Archive", "old@example.com", "Old news");
    setup.sync().await;

    setup.server.move_message("old@example.com", "Archive", "Gone");
    setup.sync().await;

    let conversation_id = setup.conversation_with_subject("old news");
    let conversation = setup
        .scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    assert!(conversation.shown_message.body_html.contains("Hello!"));
}

#[tokio::test]
async fn a_change_made_while_offline_is_sent_at_the_next_sync() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;
    let conversation_id = setup.conversation_with_subject("Dinner");

    setup.perform(UserAction::MoveConversationToTrash { conversation_id });
    assert_eq!(setup.server.folders_of("first@example.com"), ["INBOX"]);
    setup.sync().await;

    assert_eq!(setup.server.folders_of("first@example.com"), ["Trash"]);
}

#[tokio::test]
async fn undo_after_the_change_was_sent_moves_the_message_back_on_the_server() {
    let setup = signed_in_to(false).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;
    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::ArchiveConversation { conversation_id });
    setup.sync().await;

    setup.perform(UserAction::UndoLastAction);
    setup.sync().await;

    assert_eq!(setup.server.folders_of("first@example.com"), ["INBOX"]);
    assert_eq!(setup.inbox_subjects(), ["Dinner on Friday"]);
}

#[tokio::test]
async fn gmail_archiving_keeps_the_message_in_all_mail() {
    let setup = signed_in_to(true).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup.sync().await;
    assert_eq!(setup.inbox_subjects(), ["Dinner on Friday"]);

    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::ArchiveConversation { conversation_id });
    setup.sync().await;
    setup.sync().await;

    assert_eq!(setup.server.folders_of("first@example.com"), ["[Gmail]/All Mail"]);
    assert!(setup.inbox_subjects().is_empty());
}

#[tokio::test]
async fn gmail_moving_back_to_the_inbox_adds_the_inbox_label() {
    let setup = signed_in_to(true).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup
        .server
        .move_message("first@example.com", "INBOX", "[Gmail]/All Mail");
    setup.sync().await;
    assert!(setup.inbox_subjects().is_empty());

    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::MoveConversationToInbox { conversation_id });
    setup.sync().await;

    assert_eq!(
        setup.server.folders_of("first@example.com"),
        ["INBOX", "[Gmail]/All Mail"]
    );
    assert_eq!(setup.inbox_subjects(), ["Dinner on Friday"]);
}

#[tokio::test]
async fn gmail_mail_in_the_inbox_and_all_mail_is_saved_once() {
    let setup = signed_in_to(true).await;
    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    setup
        .server
        .deliver("[Gmail]/Sent Mail", "reply@example.com", "Re: Dinner on Friday");

    setup.sync().await;
    setup.sync().await;

    let search = InboxFilters {
        search_text: "dinner".to_owned(),
        ..InboxFilters::default()
    };
    assert_eq!(
        setup
            .scritto
            .read_inbox_screen(&search, 0, 10)
            .unwrap()
            .conversation_count,
        2
    );
    assert_eq!(setup.inbox_subjects(), ["Dinner on Friday"]);
}

#[tokio::test]
async fn a_wrong_password_is_reported() {
    let server = FakeMailServer::start(false).await;
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let account_id = scritto
        .add_test_account(server.port, 0, "me@example.com", "wrong")
        .unwrap();

    let error = Arc::new(scritto).sync_account_once(&account_id).await.unwrap_err();

    assert!(error.to_string().contains("didn't accept"), "{error}");
}

#[tokio::test]
async fn while_syncing_new_mail_and_changes_go_both_ways_without_asking() {
    let setup = signed_in_to(false).await;
    setup.scritto.start_syncing().unwrap();

    setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday");
    wait_until(&setup, |setup| setup.inbox_subjects() == ["Dinner on Friday"]).await;

    let conversation_id = setup.conversation_with_subject("Dinner");
    setup.perform(UserAction::ArchiveConversation { conversation_id });
    wait_until(&setup, |setup| {
        setup.server.folders_of("first@example.com") == ["Archive"]
    })
    .await;
}

async fn wait_until(setup: &Setup, condition: impl Fn(&Setup) -> bool) {
    let waiting = async {
        while !condition(setup) {
            tokio::time::sleep(std::time::Duration::from_millis(20)).await;
        }
    };
    tokio::time::timeout(std::time::Duration::from_secs(10), waiting)
        .await
        .unwrap();
}
