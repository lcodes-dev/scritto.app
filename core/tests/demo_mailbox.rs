use std::sync::Arc;

use scritto_core::{InboxFilters, InboxView, NewDraft, Scritto, UserAction};

fn demo_with_messages(message_count: u32) -> (tempfile::TempDir, Arc<Scritto>) {
    let profile_folder = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile_folder.path()).unwrap();
    scritto.pretend_the_time_is("2026-12-03T10:15:00[Europe/Rome]".parse().unwrap());
    scritto.add_demo_mailbox(message_count).unwrap();
    (profile_folder, Arc::new(scritto))
}

fn everything() -> InboxFilters {
    InboxFilters::default()
}

#[test]
fn inbox_shows_newest_conversations_first_in_windows() {
    let (_profile, scritto) = demo_with_messages(30);

    let first_window = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    let second_window = scritto.read_inbox_screen(&everything(), 10, 10).unwrap();

    // 30 messages: four of them my replies, one a newsletter in its bundle; Sara's invitation and Anna's answer; one new sender shown above the list.
    assert_eq!(first_window.conversation_count, 26);
    assert_eq!(first_window.rows.len(), 10);
    assert_eq!(first_window.rows[0].day_section_label, "Today");
    assert_ne!(
        first_window.rows[9].conversation_id,
        second_window.rows[0].conversation_id
    );
    insta::assert_yaml_snapshot!(first_window.rows[..4], { "[].conversationId" => "[conversation id]" });
}

#[test]
fn search_finds_words_by_their_start() {
    let (_profile, scritto) = demo_with_messages(30);

    let results = scritto
        .read_inbox_screen(
            &InboxFilters {
                search_text: "weekly desk".to_owned(),
                ..InboxFilters::default()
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

    let conversation = scritto.read_conversation_screen(&newsletter_id, None).unwrap().unwrap();

    let newsletter = conversation.shown_message;
    assert_eq!(newsletter.sender_name, "The Weekly Desk");
    assert!(newsletter.body_html.contains("<table"));
    assert!(!newsletter.body_html.contains("<script"));
}

#[test]
fn opening_a_message_marks_it_as_read() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0].clone();
    assert!(newest.is_unread);

    let result = scritto
        .perform_user_action(UserAction::OpenConversation {
            conversation_id: newest.conversation_id.clone(),
        })
        .unwrap();

    assert_eq!(result.confirmation, None);
    let conversation = scritto
        .read_conversation_screen(&newest.conversation_id, None)
        .unwrap()
        .unwrap();
    assert!(!conversation.is_unread);
}

#[test]
fn archiving_removes_a_message_from_the_inbox_and_undo_brings_it_back() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();

    let archived = scritto
        .perform_user_action(UserAction::ArchiveConversation {
            conversation_id: newest_id.clone(),
        })
        .unwrap();
    assert_eq!(archived.confirmation.as_deref(), Some("Archived"));
    assert!(archived.can_be_undone);
    assert_eq!(
        scritto
            .read_inbox_screen(&everything(), 0, 10)
            .unwrap()
            .conversation_count,
        4
    );

    let undone = scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    assert_eq!(undone.confirmation.as_deref(), Some("Undone: archived"));
    let inbox = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    assert_eq!(inbox.conversation_count, 5);
    assert_eq!(inbox.rows[0].conversation_id, newest_id);
}

#[test]
fn opening_a_message_is_not_what_undo_reverses() {
    let (_profile, scritto) = demo_with_messages(5);
    let rows = scritto.read_inbox_screen(&everything(), 0, 2).unwrap().rows;

    scritto
        .perform_user_action(UserAction::ArchiveConversation {
            conversation_id: rows[0].conversation_id.clone(),
        })
        .unwrap();
    scritto
        .perform_user_action(UserAction::OpenConversation {
            conversation_id: rows[1].conversation_id.clone(),
        })
        .unwrap();
    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();

    let inbox = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    assert_eq!(inbox.conversation_count, 5);
    assert!(!inbox.rows[1].is_unread);
}

#[test]
fn today_lists_unread_mail_from_this_week() {
    let (_profile, scritto) = demo_with_messages(30);

    let today = scritto.read_today_screen().unwrap();

    assert_eq!(today.date_title, "Thursday 3 December");
    let to_read = today
        .needs_you
        .iter()
        .find(|section| section.title == "To read")
        .unwrap();
    assert!(!to_read.rows.is_empty());
}

#[tokio::test]
async fn a_change_wakes_whoever_waits_for_one() {
    let (_profile, scritto) = demo_with_messages(5);
    let seen = scritto.latest_change_number();
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();

    let waiting = tokio::spawn({
        let scritto = scritto.clone();
        async move { scritto.wait_until_something_changes(seen).await }
    });
    scritto
        .perform_user_action(UserAction::MarkConversationAsUnread {
            conversation_id: newest_id,
        })
        .unwrap();

    assert!(waiting.await.unwrap() > seen);
}

#[test]
fn my_reply_joins_the_conversation_it_answers() {
    let (_profile, scritto) = demo_with_messages(8);
    let inbox = scritto.read_inbox_screen(&everything(), 0, 10).unwrap();
    let conversation_with_reply = inbox
        .rows
        .iter()
        .find(|row| row.sender_names.ends_with(", Me"))
        .unwrap();

    let conversation = scritto
        .read_conversation_screen(&conversation_with_reply.conversation_id, None)
        .unwrap()
        .unwrap();

    assert_eq!(conversation.messages.len(), 2);
    assert_eq!(conversation.messages[1].sender_name, "Me");
    assert!(conversation.messages[1].is_shown);
}

fn search_one(scritto: &Scritto, words: &str) -> String {
    let results = scritto
        .read_inbox_screen(
            &InboxFilters {
                search_text: words.to_owned(),
                ..InboxFilters::default()
            },
            0,
            1,
        )
        .unwrap();
    results.rows[0].conversation_id.clone()
}

#[test]
fn a_conversation_put_off_until_later_leaves_the_inbox_until_it_is_brought_back() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();
    let tomorrow = scritto.read_later_choices("")[1].clone();

    let put_off = scritto
        .perform_user_action(UserAction::PutConversationOffUntil {
            conversation_id: newest_id.clone(),
            until: tomorrow.until,
            time_label: tomorrow.time_label.clone(),
        })
        .unwrap();

    assert_eq!(put_off.confirmation.as_deref(), Some("Later: Tomorrow, 09:00"));
    assert_eq!(
        scritto
            .read_inbox_screen(&everything(), 0, 10)
            .unwrap()
            .conversation_count,
        4
    );
    let later = scritto
        .read_inbox_screen(
            &InboxFilters {
                view: InboxView::Later,
                ..InboxFilters::default()
            },
            0,
            10,
        )
        .unwrap();
    assert_eq!(later.rows.len(), 1);
    assert_eq!(later.rows[0].conversation_id, newest_id);
    assert_eq!(later.rows[0].day_section_label, "Coming back");
    assert_eq!(scritto.read_sidebar_screen().unwrap().conversations_in_later, 1);

    let brought_back = scritto
        .perform_user_action(UserAction::BringConversationBackFromLater {
            conversation_id: newest_id.clone(),
        })
        .unwrap();
    assert_eq!(brought_back.confirmation.as_deref(), Some("Back in the inbox"));
    assert_eq!(
        scritto
            .read_inbox_screen(&everything(), 0, 10)
            .unwrap()
            .conversation_count,
        5
    );
}

#[test]
fn blocking_a_sender_hides_their_old_mail_and_undo_shows_it_again() {
    let (_profile, scritto) = demo_with_messages(30);
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();
    let sender_address = scritto
        .read_conversation_screen(&newest_id, None)
        .unwrap()
        .unwrap()
        .shown_message
        .sender_address;
    let conversations_before = scritto
        .read_inbox_screen(&everything(), 0, 50)
        .unwrap()
        .conversation_count;

    let blocked = scritto
        .perform_user_action(UserAction::BlockSender {
            sender_address: sender_address.clone(),
        })
        .unwrap();

    assert!(blocked.can_be_undone);
    let inbox = scritto.read_inbox_screen(&everything(), 0, 50).unwrap();
    assert!(inbox.conversation_count < conversations_before - 1);
    assert!(inbox.rows.iter().all(|row| row.conversation_id != newest_id));

    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    assert_eq!(
        scritto
            .read_inbox_screen(&everything(), 0, 50)
            .unwrap()
            .conversation_count,
        conversations_before
    );
}

#[test]
fn a_blocked_domain_is_listed_in_settings_until_unblocked() {
    let (_profile, scritto) = demo_with_messages(30);
    let conversations_before = scritto
        .read_inbox_screen(&everything(), 0, 50)
        .unwrap()
        .conversation_count;

    scritto
        .perform_user_action(UserAction::BlockSendersDomain {
            sender_address: "anna@kiko.example".to_owned(),
        })
        .unwrap();
    assert_eq!(
        scritto.read_settings_screen().unwrap().blocked_senders,
        ["@kiko.example"]
    );

    scritto
        .perform_user_action(UserAction::UnblockSender {
            sender_or_domain: "@kiko.example".to_owned(),
        })
        .unwrap();
    assert!(scritto.read_settings_screen().unwrap().blocked_senders.is_empty());
    assert_eq!(
        scritto
            .read_inbox_screen(&everything(), 0, 50)
            .unwrap()
            .conversation_count,
        conversations_before
    );
}

#[test]
fn each_account_in_the_sidebar_counts_its_own_unread_conversations() {
    let (_profile, scritto) = demo_with_messages(30);

    let sidebar = scritto.read_sidebar_screen().unwrap();

    let unread_of_accounts: u32 = sidebar
        .accounts
        .iter()
        .map(|account| account.unread_conversations_in_inbox)
        .sum();
    assert_eq!(unread_of_accounts, sidebar.unread_conversations_in_inbox);
    assert!(
        sidebar
            .accounts
            .iter()
            .all(|account| account.unread_conversations_in_inbox > 0)
    );
}

#[test]
fn allowed_senders_are_no_longer_new() {
    let (_profile, scritto) = demo_with_messages(30);
    let new_senders = scritto.read_today_screen().unwrap().new_senders;
    assert!(!new_senders.is_empty());

    scritto
        .perform_user_action(UserAction::AllowSender {
            sender_address: new_senders[0].sender_address.clone(),
        })
        .unwrap();

    let still_new = scritto.read_today_screen().unwrap().new_senders;
    assert_eq!(still_new.len(), new_senders.len() - 1);
    assert!(
        still_new
            .iter()
            .all(|sender| sender.sender_address != new_senders[0].sender_address)
    );
}

#[test]
fn the_unread_filter_leaves_only_unread_conversations() {
    let (_profile, scritto) = demo_with_messages(30);

    let unread = scritto
        .read_inbox_screen(
            &InboxFilters {
                only_unread: true,
                ..InboxFilters::default()
            },
            0,
            50,
        )
        .unwrap();

    assert!(!unread.rows.is_empty());
    assert!(unread.rows.iter().all(|row| row.is_unread));
    assert_eq!(unread.conversation_count, unread.unread_conversation_count);
}

#[test]
fn an_email_pretending_to_be_a_brand_shows_why_it_looks_suspicious() {
    let (_profile, scritto) = demo_with_messages(30);
    let pretend_bank_id = search_one(&scritto, "account on hold");

    let conversation = scritto
        .read_conversation_screen(&pretend_bank_id, None)
        .unwrap()
        .unwrap();

    insta::assert_yaml_snapshot!(conversation.shown_message.phishing_hints);
    assert!(!conversation.shown_message.sender_is_verified);
}

#[test]
fn a_verified_sender_shows_the_logo_their_domain_publishes() {
    let (_profile, scritto) = demo_with_messages(30);
    let newsletter_id = search_one(&scritto, "weekly desk");

    let shown = scritto
        .read_conversation_screen(&newsletter_id, None)
        .unwrap()
        .unwrap()
        .shown_message;

    assert!(shown.sender_is_verified);
    assert!(shown.brand_logo.unwrap().starts_with("data:image/svg+xml;base64,"));
}

#[test]
fn the_person_filter_leaves_conversations_with_that_person() {
    let (_profile, scritto) = demo_with_messages(60);
    let anna = scritto.read_filter_choices("anna").unwrap().people[0].clone();
    assert_eq!(anna.name, "Anna Ferri");

    let with_anna = scritto
        .read_inbox_screen(
            &InboxFilters {
                people: vec![anna.email_address],
                ..InboxFilters::default()
            },
            0,
            50,
        )
        .unwrap();

    assert!(!with_anna.rows.is_empty());
    assert!(with_anna.rows.iter().all(|row| row.sender_names.contains("Anna")));
}

#[test]
fn forwarding_an_email_keeps_its_attachments() {
    let (_profile, scritto) = demo_with_messages(30);
    let inbox = scritto.read_inbox_screen(&everything(), 0, 50).unwrap();
    let with_attachment = inbox.rows.iter().find(|row| row.has_attachments).unwrap();
    let conversation = scritto
        .read_conversation_screen(&with_attachment.conversation_id, None)
        .unwrap()
        .unwrap();

    let draft_id = scritto
        .start_draft(&NewDraft::Forward {
            message_id: conversation.shown_message.message_id,
        })
        .unwrap();

    let draft = scritto.read_draft_screen(&draft_id).unwrap().unwrap();
    assert_eq!(draft.subject, format!("Fwd: {}", conversation.subject));
    assert_eq!(draft.to, "");
    assert_eq!(draft.attachments[0].file_name, "notes.pdf");
    assert!(
        draft
            .body
            .starts_with("\n\nLorenzo\n\n---------- Forwarded message ----------")
    );
}

#[test]
fn an_email_link_fills_in_the_recipients_subject_and_text_but_never_a_hidden_copy() {
    let (_profile, scritto) = demo_with_messages(5);

    let draft_id = scritto
        .start_draft(&NewDraft::Mailto {
            link: "mailto:anna@example.com?cc=marco@example.com&bcc=spy@example.com&subject=Lunch%20on%20Friday&body=Shall%20we%3F"
                .to_owned(),
        })
        .unwrap();

    let draft = scritto.read_draft_screen(&draft_id).unwrap().unwrap();
    assert_eq!(draft.to, "anna@example.com");
    assert_eq!(draft.cc, "marco@example.com");
    assert_eq!(draft.bcc, "");
    assert_eq!(draft.subject, "Lunch on Friday");
    assert!(draft.body.starts_with("Shall we?\n\n"));
}

#[test]
fn today_lists_todos_and_reminders_due_and_the_events_coming_up() {
    let (_profile, scritto) = demo_with_messages(30);
    let today = scritto.read_today_screen().unwrap();
    let plans: Vec<(&str, &str)> = today
        .todos_and_reminders
        .iter()
        .map(|plan| (plan.title.as_str(), plan.time_label.as_str()))
        .collect();
    assert_eq!(
        plans,
        [
            ("Send the Q3 report", "Overdue"),
            ("Renew the domain", ""),
            ("Answer Anna about the launch date", "11:30"),
            ("Call mum", "18:00"),
        ]
    );
    let coming_up: Vec<&str> = today.coming_up.iter().map(|event| event.title.as_str()).collect();
    assert_eq!(
        coming_up,
        [
            "Lunch with Marco",
            "Call with Kiko",
            "Gym",
            "Dinner in Isola",
            "Focus: B2B area",
            "Lunch with parents",
            "Gym",
            "Holiday"
        ]
    );
}

#[test]
fn new_senders_wait_above_the_inbox_unless_the_person_lets_them_straight_in() {
    let (_profile, scritto) = demo_with_messages(30);
    let held = scritto.read_inbox_screen(&everything(), 0, 50).unwrap();
    assert_eq!(held.new_senders.len(), 1);

    scritto.switch_setting("hold_new_senders", false).unwrap();

    let let_in = scritto.read_inbox_screen(&everything(), 0, 50).unwrap();
    assert!(let_in.new_senders.is_empty());
    assert_eq!(let_in.conversation_count, held.conversation_count + 1);
}

#[test]
fn finishing_a_todo_made_from_an_email_offers_a_reply_and_puts_it_in_to_reply() {
    let (_profile, scritto) = demo_with_messages(30);
    let answer_anna = scritto.read_today_screen().unwrap().todos_and_reminders[2].clone();
    assert_eq!(answer_anna.title, "Answer Anna about the launch date");

    let done = scritto
        .perform_user_action(UserAction::MarkTodoDone {
            todo_id: answer_anna.id.clone(),
        })
        .unwrap();
    assert!(done.reply_to_message_id.is_some());

    let today = scritto.read_today_screen().unwrap();
    let to_reply = today
        .needs_you
        .iter()
        .find(|section| section.title == "To reply")
        .unwrap();
    let finished = to_reply
        .rows
        .iter()
        .find(|row| Some(&row.conversation_id) == answer_anna.conversation_id.as_ref())
        .unwrap();
    assert_eq!(finished.detail, "Finished: Answer Anna about the launch date");
}

#[test]
fn to_reply_lists_answers_to_my_emails_that_wait_for_mine() {
    let (_profile, scritto) = demo_with_messages(30);
    let today = scritto.read_today_screen().unwrap();
    let to_reply = today
        .needs_you
        .iter()
        .find(|section| section.title == "To reply")
        .unwrap();
    let rows: Vec<(&str, &str)> = to_reply
        .rows
        .iter()
        .map(|row| (row.title.as_str(), row.detail.as_str()))
        .collect();
    assert_eq!(rows, [("Anna Ferri", "Re: Website quote, phase 2")]);
}

#[test]
fn an_invitation_found_in_mail_becomes_an_event_when_added() {
    let (_profile, scritto) = demo_with_messages(30);
    let dinner = scritto
        .read_today_screen()
        .unwrap()
        .coming_up
        .into_iter()
        .find(|event| event.title == "Dinner in Isola")
        .unwrap();
    assert_eq!(dinner.detail, "Via Borsieri · Found in an email from Sara Monti");
    assert_eq!(dinner.event_id, "");

    let event_id = scritto
        .add_invitation_to_calendar(dinner.invitation_id.as_deref().unwrap())
        .unwrap();

    let dinner = scritto
        .read_today_screen()
        .unwrap()
        .coming_up
        .into_iter()
        .find(|event| event.title == "Dinner in Isola")
        .unwrap();
    assert_eq!(dinner.event_id, event_id);
    assert_eq!(dinner.invitation_id, None);
}

#[test]
fn marking_a_todo_done_takes_it_off_today_until_undone() {
    let (_profile, scritto) = demo_with_messages(30);
    let renew = scritto.read_today_screen().unwrap().todos_and_reminders[1].clone();
    scritto
        .perform_user_action(UserAction::MarkTodoDone {
            todo_id: renew.id.clone(),
        })
        .unwrap();
    let today = scritto.read_today_screen().unwrap();
    assert!(today.todos_and_reminders.iter().all(|plan| plan.id != renew.id));

    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    let today = scritto.read_today_screen().unwrap();
    assert!(today.todos_and_reminders.iter().any(|plan| plan.id == renew.id));
}

#[tokio::test]
async fn replying_ticks_off_the_todo_made_from_the_email_but_not_the_linked_issue() {
    let (_profile, scritto) = demo_with_messages(30);
    let answer_anna = scritto.read_today_screen().unwrap().todos_and_reminders[2].clone();
    let conversation_id = answer_anna.conversation_id.clone().unwrap();
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    let linked: Vec<(&str, &str)> = conversation
        .linked
        .iter()
        .map(|item| (item.title.as_str(), item.detail.as_str()))
        .collect();
    assert_eq!(
        linked,
        [
            ("Launch checklist for January", "Linear ENG-219"),
            ("Answer Anna about the launch date", "Today · Reminder 11:30"),
            ("Call with Kiko", "Today · 15:00"),
            ("Call with Kiko", "Agenda")
        ]
    );

    let draft_id = scritto
        .start_draft(&NewDraft::Reply {
            message_id: conversation.shown_message.message_id.clone(),
            to_everyone: false,
        })
        .unwrap();
    scritto.perform_user_action(UserAction::SendDraft { draft_id }).unwrap();
    scritto.send_outbox_without_waiting().await.unwrap();

    let today = scritto.read_today_screen().unwrap();
    assert!(today.todos_and_reminders.iter().all(|plan| plan.id != answer_anna.id));
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    let done: Vec<&str> = conversation
        .linked
        .iter()
        .filter(|item| item.is_done)
        .map(|item| item.title.as_str())
        .collect();
    assert_eq!(done, ["Answer Anna about the launch date"]);
}

fn bundle_filter(bundle: &str) -> InboxFilters {
    InboxFilters {
        bundle: Some(bundle.to_owned()),
        ..InboxFilters::default()
    }
}

#[test]
fn newsletters_and_notifications_wait_in_their_bundles_instead_of_the_inbox() {
    let (_profile, scritto) = demo_with_messages(5);

    let inbox = scritto.read_inbox_screen(&everything(), 0, 20).unwrap();
    let cards: Vec<(&str, u32, &str)> = inbox
        .bundles
        .iter()
        .map(|card| (card.name.as_str(), card.conversation_count, card.senders.as_str()))
        .collect();
    assert_eq!(
        cards,
        [
            ("Newsletters", 3, "The Weekly Desk, Figma, Linear"),
            ("Notifications", 3, "Studio CI, Stripe, GitHub")
        ]
    );
    assert!(inbox.rows.iter().all(|row| row.sender_names != "Figma"));
    let newsletters = scritto.read_inbox_screen(&bundle_filter("newsletters"), 0, 20).unwrap();
    assert_eq!(newsletters.title, "Newsletters");
    assert_eq!(newsletters.rows.len(), 3);
    assert_eq!(scritto.read_today_screen().unwrap().bundles.len(), 2);
}

#[test]
fn archiving_a_bundle_empties_it_until_undone() {
    let (_profile, scritto) = demo_with_messages(30);
    let newsletters = scritto.read_inbox_screen(&bundle_filter("newsletters"), 0, 50).unwrap();
    assert!(newsletters.conversation_count > 0);

    scritto
        .perform_user_action(UserAction::ArchiveBundle {
            bundle: "newsletters".to_owned(),
        })
        .unwrap();
    assert_eq!(
        scritto
            .read_inbox_screen(&bundle_filter("newsletters"), 0, 50)
            .unwrap()
            .conversation_count,
        0
    );

    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    assert_eq!(
        scritto
            .read_inbox_screen(&bundle_filter("newsletters"), 0, 50)
            .unwrap()
            .conversation_count,
        newsletters.conversation_count
    );
}

#[test]
fn a_sender_put_in_a_bundle_leaves_the_inbox_until_undone() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0].clone();
    let sender_address = scritto
        .read_conversation_screen(&newest.conversation_id, None)
        .unwrap()
        .unwrap()
        .shown_message
        .sender_address;

    let moved = scritto
        .perform_user_action(UserAction::PutSenderInBundle {
            sender_address,
            bundle: "notifications".to_owned(),
        })
        .unwrap();
    assert_eq!(moved.confirmation.as_deref(), Some("Moved to Notifications"));
    let notifications = scritto
        .read_inbox_screen(&bundle_filter("notifications"), 0, 20)
        .unwrap();
    assert!(
        notifications
            .rows
            .iter()
            .any(|row| row.conversation_id == newest.conversation_id)
    );

    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    let inbox = scritto.read_inbox_screen(&everything(), 0, 1).unwrap();
    assert_eq!(inbox.rows[0].conversation_id, newest.conversation_id);
}

#[tokio::test]
async fn unsubscribing_by_email_sends_one_and_remembers_the_sender() {
    let (_profile, scritto) = demo_with_messages(5);
    let changelog = scritto
        .read_inbox_screen(&bundle_filter("newsletters"), 0, 20)
        .unwrap()
        .rows
        .into_iter()
        .find(|row| row.sender_names == "Linear")
        .unwrap();
    let shown = |scritto: &Arc<Scritto>| {
        scritto
            .read_conversation_screen(&changelog.conversation_id, None)
            .unwrap()
            .unwrap()
            .shown_message
    };
    assert!(shown(&scritto).can_unsubscribe);

    let result = scritto.unsubscribe(&changelog.conversation_id).await.unwrap();

    assert_eq!(result.confirmation, "Unsubscribed from Linear");
    assert!(shown(&scritto).is_unsubscribed);
    assert!(!shown(&scritto).can_unsubscribe);
}

#[test]
fn all_mail_keeps_what_was_archived_from_the_inbox() {
    let (_profile, scritto) = demo_with_messages(5);
    let all_mail = InboxFilters {
        view: InboxView::ArchivedAccount,
        ..InboxFilters::default()
    };
    let before = scritto.read_inbox_screen(&all_mail, 0, 50).unwrap();
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();

    scritto
        .perform_user_action(UserAction::ArchiveConversation {
            conversation_id: newest_id.clone(),
        })
        .unwrap();

    let after = scritto.read_inbox_screen(&all_mail, 0, 50).unwrap();
    assert_eq!(after.title, "All mail");
    assert_eq!(after.conversation_count, before.conversation_count);
    assert!(after.rows.iter().any(|row| row.conversation_id == newest_id));
}

#[test]
fn an_archived_account_leaves_the_inbox_and_its_mail_exports_as_mbox() {
    let (profile, scritto) = demo_with_messages(10);
    let inbox_before = scritto
        .read_inbox_screen(&everything(), 0, 50)
        .unwrap()
        .conversation_count;

    scritto.archive_account("demo-work").unwrap();

    let inbox_after = scritto.read_inbox_screen(&everything(), 0, 50).unwrap();
    assert!(inbox_after.conversation_count < inbox_before);
    let archive = scritto
        .read_inbox_screen(
            &InboxFilters {
                view: InboxView::ArchivedAccount,
                account_id: Some("demo-work".to_owned()),
                ..InboxFilters::default()
            },
            0,
            50,
        )
        .unwrap();
    assert_eq!(archive.title, "Studio");
    assert_eq!(archive.rows[0].day_section_label, "2026");
    assert!(archive.conversation_count >= inbox_before - inbox_after.conversation_count);
    let sidebar_account = scritto.read_sidebar_screen().unwrap().accounts.pop().unwrap();
    assert!(sidebar_account.is_archived);

    let mbox_file = scritto.export_account_as_mbox("demo-work", profile.path()).unwrap();
    let mbox = std::fs::read_to_string(mbox_file).unwrap();
    assert!(mbox.lines().filter(|line| line.starts_with("From ")).count() >= archive.conversation_count as usize);
}

#[test]
fn the_chosen_theme_and_appearance_are_kept_and_unknown_ones_refused() {
    let (_profile, scritto) = demo_with_messages(1);
    let settings = scritto.read_settings_screen().unwrap();
    assert_eq!(
        (settings.theme.as_str(), settings.appearance.as_str()),
        ("paper", "auto")
    );

    scritto.choose_look("sage", "dark").unwrap();
    assert!(scritto.choose_look("neon", "dark").is_err());

    let settings = scritto.read_settings_screen().unwrap();
    assert_eq!(
        (settings.theme.as_str(), settings.appearance.as_str()),
        ("sage", "dark")
    );
}

#[test]
fn the_chosen_app_icon_is_kept_and_unknown_ones_refused() {
    let (_profile, scritto) = demo_with_messages(1);
    assert_eq!(scritto.read_settings_screen().unwrap().app_icon, "paper");

    scritto.choose_app_icon("plum").unwrap();
    assert!(scritto.choose_app_icon("neon").is_err());

    assert_eq!(scritto.read_settings_screen().unwrap().app_icon, "plum");
}

#[test]
fn a_note_about_an_email_shows_on_its_conversation_and_its_todos_go_with_it_until_undone() {
    let (_profile, scritto) = demo_with_messages(50);
    let row = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows.remove(0);
    let conversation = scritto
        .read_conversation_screen(&row.conversation_id, None)
        .unwrap()
        .unwrap();
    let message_id = conversation.shown_message.message_id.clone();
    let note_id = scritto
        .start_note(Some(&message_id), "Booked the place for 8pm")
        .unwrap();
    let note = scritto.read_note_detail(&note_id).unwrap().unwrap();
    assert_eq!(note.title, conversation.subject);
    assert_eq!(note.email.unwrap().message_id, message_id);
    let notes = scritto.read_notes_screen("booked").unwrap();
    assert_eq!(notes.groups[0].rows[0].preview, "Booked the place for 8pm");

    let document = note.document.replace(
        r#"{"type":"paragraph"}"#,
        r#"{"type":"paragraph","content":[{"type":"text","text":"TODO: tell Marco"}]}"#,
    );
    scritto.save_note(&note_id, &document).unwrap();
    let conversation = scritto
        .read_conversation_screen(&row.conversation_id, None)
        .unwrap()
        .unwrap();
    assert!(
        conversation
            .linked
            .iter()
            .any(|item| item.kind == "note" && item.title == conversation.subject)
    );
    let todo_titles = || -> Vec<String> {
        let screen = scritto.read_todo_screen(None).unwrap();
        screen
            .groups
            .into_iter()
            .flat_map(|group| group.rows)
            .map(|row| row.title)
            .collect()
    };
    assert!(todo_titles().contains(&"tell Marco".to_owned()));

    scritto
        .perform_user_action(UserAction::DeleteNote {
            note_id: note_id.clone(),
        })
        .unwrap();
    assert!(scritto.read_note_detail(&note_id).unwrap().is_none());
    assert!(!todo_titles().contains(&"tell Marco".to_owned()));
    scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    assert!(scritto.read_note_detail(&note_id).unwrap().is_some());
    assert!(todo_titles().contains(&"tell Marco".to_owned()));
}

#[test]
fn a_removed_account_takes_its_mail_with_it() {
    let (_profile, scritto) = demo_with_messages(30);
    let accounts = scritto.read_sidebar_screen().unwrap().accounts;
    let (removed, kept) = (&accounts[0], &accounts[1]);

    scritto.remove_account(&removed.account_id).unwrap();

    let accounts_after = scritto.read_sidebar_screen().unwrap().accounts;
    assert_eq!(accounts_after.len(), 1);
    assert_eq!(accounts_after[0].account_id, kept.account_id);
    let inbox = scritto.read_inbox_screen(&everything(), 0, 50).unwrap();
    assert!(inbox.conversation_count > 0);
    let search = scritto
        .read_inbox_screen(
            &InboxFilters {
                search_text: "dinner".to_owned(),
                ..everything()
            },
            0,
            50,
        )
        .unwrap();
    assert!(!search.rows.is_empty());
    assert!(search.rows.iter().all(|row| row.account_color == kept.color));
    assert!(inbox.rows.iter().all(|row| row.account_color == kept.color));
}

#[test]
fn quick_capture_reads_the_time_and_finds_what_the_named_person_is_in() {
    let (_profile, scritto) = demo_with_messages(30);

    let capture = scritto.read_quick_capture("call Anna tomorrow 10").unwrap();

    assert_eq!(capture.title, "call Anna");
    assert_eq!(capture.day.as_deref(), Some("2026-12-04"));
    assert_eq!(capture.time.as_deref(), Some("10:00"));
    assert_eq!(capture.when_label, "Tomorrow, 10:00");
    assert_eq!(capture.calendar_label, "Free then");
    assert!(capture.mail_count > 0);
}

#[test]
fn quick_capture_reads_days_typed_in_italian_and_relative_days() {
    let (_profile, scritto) = demo_with_messages(30);

    let italian = scritto.read_quick_capture("chiamare Anna domani alle 15").unwrap();
    assert_eq!(italian.title, "chiamare Anna");
    assert_eq!(italian.when_label, "Tomorrow, 15:00");

    let in_three_days = scritto.read_quick_capture("send the invoice in 3 days").unwrap();
    assert_eq!(in_three_days.title, "send the invoice");
    assert_eq!(in_three_days.day.as_deref(), Some("2026-12-06"));
    assert_eq!(in_three_days.time, None);
}

#[test]
fn quick_capture_shows_a_few_found_mails_and_pages_through_the_rest() {
    let (_profile, scritto) = demo_with_messages(60);
    let typed = "the";

    let capture = scritto.read_quick_capture(typed).unwrap();
    assert_eq!(capture.mail.len(), 3);
    assert!(capture.mail_count > 13);

    let next_page = scritto.read_more_found_mail(typed, 3).unwrap();
    assert_eq!(next_page.len(), 10);
    let first_ids: Vec<_> = capture.mail.iter().map(|row| &row.conversation_id).collect();
    assert!(next_page.iter().all(|row| !first_ids.contains(&&row.conversation_id)));
}

#[test]
fn picking_a_year_finds_its_mail_even_when_archived() {
    let (_profile, scritto) = demo_with_messages(5);
    let newest_id = scritto.read_inbox_screen(&everything(), 0, 1).unwrap().rows[0]
        .conversation_id
        .clone();
    scritto
        .perform_user_action(UserAction::ArchiveConversation {
            conversation_id: newest_id.clone(),
        })
        .unwrap();

    let years = scritto.read_filter_choices("").unwrap().years;
    assert_eq!(years, vec![2026]);

    let in_2026 = scritto
        .read_inbox_screen(
            &InboxFilters {
                year: Some(2026),
                ..InboxFilters::default()
            },
            0,
            10,
        )
        .unwrap();
    assert_eq!(in_2026.title, "All mail");
    assert!(in_2026.rows.iter().any(|row| row.conversation_id == newest_id));
}
