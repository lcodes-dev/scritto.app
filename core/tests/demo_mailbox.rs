use scritto_core::{InboxFilters, Scritto, UserAction};

fn demo_with_messages(message_count: u32) -> (tempfile::TempDir, Scritto) {
    let profile_folder = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile_folder.path()).unwrap();
    scritto.pretend_the_time_is("2026-12-03T10:15:00[Europe/Rome]".parse().unwrap());
    scritto.add_demo_mailbox(message_count).unwrap();
    (profile_folder, scritto)
}

fn everything() -> InboxFilters {
    InboxFilters::default()
}

#[test]
fn inbox_shows_newest_mail_first_in_windows() {
    let (_profile, scritto) = demo_with_messages(30);

    let first_window = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    let second_window = scritto.read_inbox_screen(&everything(), 10, 10).unwrap();

    assert_eq!(first_window.total_message_count, 30);
    assert_eq!(first_window.rows.len(), 10);
    assert_eq!(first_window.rows[0].day_section_label, "Today");
    assert_ne!(first_window.rows[9].message_id, second_window.rows[0].message_id);
    insta::assert_yaml_snapshot!(first_window.rows[..4], { "[].messageId" => "[message id]" });
}

#[test]
fn search_finds_words_by_their_start() {
    let (_profile, scritto) = demo_with_messages(30);

    let results = scritto
        .read_inbox_screen(
            &InboxFilters {
                search_text: "weekly desk".to_owned(),
            },
            0,
            10,
        )
        .unwrap();

    assert_eq!(results.title, "Search");
    assert_eq!(results.rows.len(), 1);
    assert_eq!(results.rows[0].subject, "Issue 112: working offline, on purpose");
}

#[test]
fn opening_an_html_newsletter_shows_its_layout_without_scripts() {
    let (_profile, scritto) = demo_with_messages(30);
    let newsletter_id = search_one(&scritto, "weekly desk");

    let message = scritto.read_message_screen(&newsletter_id).unwrap().unwrap();

    assert_eq!(message.sender_name, "The Weekly Desk");
    assert!(message.body_html.contains("<table"));
    assert!(!message.body_html.contains("<script"));
}

#[test]
fn opening_a_message_marks_it_as_read() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0].clone();
    assert!(newest.is_unread);

    let result = scritto
        .perform_user_action(UserAction::OpenMessage {
            message_id: newest.message_id.clone(),
        })
        .unwrap();

    assert_eq!(result.confirmation, None);
    assert!(
        !scritto
            .read_message_screen(&newest.message_id)
            .unwrap()
            .unwrap()
            .is_unread
    );
}

#[test]
fn archiving_removes_a_message_from_the_inbox_and_undo_brings_it_back() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .message_id
        .clone();

    let archived = scritto
        .perform_user_action(UserAction::ArchiveMessage {
            message_id: newest_id.clone(),
        })
        .unwrap();
    assert_eq!(archived.confirmation.as_deref(), Some("Archived"));
    assert!(archived.can_be_undone);
    assert_eq!(
        scritto
            .read_inbox_screen(&everything(), 0, 10)
            .unwrap()
            .total_message_count,
        4
    );

    let undone = scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    assert_eq!(undone.confirmation.as_deref(), Some("Undone: archived"));
    let inbox = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    assert_eq!(inbox.total_message_count, 5);
    assert_eq!(inbox.rows[0].message_id, newest_id);
}

#[test]
fn opening_a_message_is_not_what_undo_reverses() {
    let (_profile, scritto) = demo_with_messages(5);
    let rows = scritto.read_inbox_screen(&everything(), 0, 2).unwrap().rows;

    scritto
        .perform_user_action(UserAction::ArchiveMessage {
            message_id: rows[0].message_id.clone(),
        })
        .unwrap();
    scritto
        .perform_user_action(UserAction::OpenMessage {
            message_id: rows[1].message_id.clone(),
        })
        .unwrap();
    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();

    let inbox = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    assert_eq!(inbox.total_message_count, 5);
    assert!(!inbox.rows[1].is_unread);
}

#[test]
fn today_lists_unread_mail_from_this_week() {
    let (_profile, scritto) = demo_with_messages(30);

    let today = scritto.read_today_screen().unwrap();

    assert_eq!(today.date_title, "Thursday 3 December");
    assert_eq!(today.needs_you[0].title, "To read");
    assert!(!today.needs_you[0].rows.is_empty());
}

#[tokio::test]
async fn a_change_wakes_whoever_waits_for_one() {
    let (_profile, scritto) = demo_with_messages(5);
    let scritto = std::sync::Arc::new(scritto);
    let seen = scritto.latest_change_number();
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .message_id
        .clone();

    let waiting = tokio::spawn({
        let scritto = scritto.clone();
        async move { scritto.wait_until_something_changes(seen).await }
    });
    scritto
        .perform_user_action(UserAction::MarkMessageAsUnread { message_id: newest_id })
        .unwrap();

    assert!(waiting.await.unwrap() > seen);
}

fn search_one(scritto: &Scritto, words: &str) -> String {
    let results = scritto
        .read_inbox_screen(
            &InboxFilters {
                search_text: words.to_owned(),
            },
            0,
            1,
        )
        .unwrap();
    results.rows[0].message_id.clone()
}
