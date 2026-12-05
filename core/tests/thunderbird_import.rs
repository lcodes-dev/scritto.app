use std::fs;
use std::path::Path;
use std::sync::Arc;

use scritto_core::{InboxFilters, InboxView, Scritto};

fn mbox_message(message_id: &str, subject: &str) -> String {
    format!(
        "From anna@example.com Thu Dec  3 09:00:00 2026\nFrom: Anna Ferri <anna@example.com>\nTo: me@example.com\n\
         Subject: {subject}\nDate: Thu, 03 Dec 2026 09:00:00 +0000\nMessage-ID: <{message_id}>\n\nHello!\n\n"
    )
}

fn make_thunderbird_profile(home_folder: &Path) {
    let thunderbird = home_folder.join(".thunderbird");
    let local_folders = thunderbird.join("abc123.default-release/Mail/Local Folders");
    fs::create_dir_all(local_folders.join("Projects.sbd")).unwrap();
    fs::write(
        thunderbird.join("profiles.ini"),
        "[Profile0]\nName=default-release\nIsRelative=1\nPath=abc123.default-release\nDefault=1\n",
    )
    .unwrap();
    fs::write(
        local_folders.join("Inbox"),
        mbox_message("one@example.com", "Old invoice"),
    )
    .unwrap();
    fs::write(local_folders.join("Inbox.msf"), "index, not mail").unwrap();
    fs::write(
        local_folders.join("Trash"),
        mbox_message("gone@example.com", "Thrown away"),
    )
    .unwrap();
    fs::write(
        local_folders.join("Projects.sbd/Website"),
        mbox_message("two@example.com", "Website quote"),
    )
    .unwrap();
}

#[tokio::test(flavor = "multi_thread")]
async fn local_folders_come_in_as_an_archived_account_once() {
    let home_folder = tempfile::tempdir().unwrap();
    make_thunderbird_profile(home_folder.path());
    let profile = tempfile::tempdir().unwrap();
    let scritto = Arc::new(Scritto::open(profile.path()).unwrap());

    let first_import = scritto
        .import_from_thunderbird(home_folder.path().to_owned())
        .await
        .unwrap();
    let second_import = scritto
        .import_from_thunderbird(home_folder.path().to_owned())
        .await
        .unwrap();

    assert_eq!((first_import, second_import), (2, 0));
    let sidebar = scritto.read_sidebar_screen().unwrap();
    let thunderbird = sidebar
        .accounts
        .iter()
        .find(|account| account.name == "Thunderbird")
        .unwrap();
    assert!(thunderbird.is_archived);
    let archived_mail = InboxFilters {
        view: InboxView::ArchivedAccount,
        account_id: Some(thunderbird.account_id.clone()),
        ..InboxFilters::default()
    };
    let mut subjects: Vec<String> = scritto
        .read_inbox_screen(&archived_mail, 0, 10)
        .unwrap()
        .rows
        .into_iter()
        .map(|row| row.subject)
        .collect();
    subjects.sort();
    assert_eq!(subjects, ["Old invoice", "Website quote"]);
    assert!(
        scritto
            .read_inbox_screen(&InboxFilters::default(), 0, 10)
            .unwrap()
            .rows
            .is_empty()
    );
}

#[tokio::test(flavor = "multi_thread")]
async fn without_thunderbird_the_import_says_so() {
    let home_folder = tempfile::tempdir().unwrap();
    let profile = tempfile::tempdir().unwrap();
    let scritto = Arc::new(Scritto::open(profile.path()).unwrap());

    let problem = scritto
        .import_from_thunderbird(home_folder.path().to_owned())
        .await
        .unwrap_err();

    assert_eq!(
        problem.to_string(),
        "Thunderbird has no mail in Local Folders on this computer."
    );
}
