mod support;

use std::sync::Arc;

use scritto_core::{InboxFilters, NewConnection, Scritto, TodoRow};
use support::fake_work_server::{FakeWorkServer, JIRA_USER, TOKEN};

async fn connected_to(service: &str, server: &FakeWorkServer) -> (tempfile::TempDir, Arc<Scritto>) {
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let scritto = Arc::new(scritto);
    scritto
        .add_connection(NewConnection {
            service: service.to_owned(),
            token: TOKEN.to_owned(),
            server_address: server.address.clone(),
            user_name: if service == "jira" {
                JIRA_USER.to_owned()
            } else {
                String::new()
            },
        })
        .await
        .unwrap();
    (profile, scritto)
}

fn open_todos(scritto: &Scritto) -> Vec<TodoRow> {
    let screen = scritto.read_todo_screen(None).unwrap();
    screen.groups.into_iter().flat_map(|group| group.rows).collect()
}

#[tokio::test]
async fn each_service_imports_the_open_items_with_a_link_to_open_them() {
    for (service, label, address) in [
        (
            "github",
            "kiko-shop#230",
            "https://github.com/studio/kiko-shop/issues/7",
        ),
        ("jira", "KIKO-7", "/browse/KIKO-7"),
        ("linear", "ENG-7", "https://linear.app/studio/issue/ENG-7"),
        ("todoist", "Todoist", "https://app.todoist.com/app/task/7"),
    ] {
        let server = FakeWorkServer::start(vec![("7", "Fix rounding in invoice PDFs", Some("2026-12-04"))]).await;
        let (_profile, scritto) = connected_to(service, &server).await;
        let todos = open_todos(&scritto);
        assert_eq!(todos.len(), 1, "{service}");
        let imported = todos[0].imported.clone().unwrap();
        assert_eq!(todos[0].title, "Fix rounding in invoice PDFs");
        assert_eq!(imported.label, label);
        assert!(imported.address.ends_with(address), "{service}: {}", imported.address);
        let detail = scritto.read_todo_detail(&todos[0].todo_id).unwrap().unwrap();
        assert_eq!(detail.due_on.as_deref(), Some("2026-12-04"), "{service}");
        let connections = scritto.read_connections_screen().unwrap();
        assert!(connections.connected[0].detail.starts_with("1 open item"), "{service}");
        assert_eq!(connections.services_to_add.len(), 3);
    }
}

#[tokio::test]
async fn github_review_requests_are_due_the_day_they_arrive() {
    let server = FakeWorkServer::start(vec![("review-1", "Review the price list API", None)]).await;
    let (_profile, scritto) = connected_to("github", &server).await;
    let todos = open_todos(&scritto);
    assert_eq!(todos[0].title, "Review the price list API");
    assert_eq!(todos[0].due_label, "Today");
}

#[tokio::test]
async fn an_item_closed_in_its_app_is_ticked_off_at_the_next_sync() {
    let server = FakeWorkServer::start(vec![("1", "Fix rounding", None), ("2", "Write the changelog", None)]).await;
    let (_profile, scritto) = connected_to("linear", &server).await;
    server.close("1");
    let connection_id = scritto.read_connections_screen().unwrap().connected[0]
        .connection_id
        .clone();
    scritto.sync_connection(&connection_id).await.unwrap();
    let titles: Vec<String> = open_todos(&scritto).into_iter().map(|todo| todo.title).collect();
    assert_eq!(titles, ["Write the changelog"]);
}

#[tokio::test]
async fn an_issue_linked_to_an_email_shows_on_both_sides_and_closes_with_its_app() {
    let server = FakeWorkServer::start(vec![("1", "Fix rounding", None), ("2", "Write the changelog", None)]).await;
    let (_profile, scritto) = connected_to("linear", &server).await;
    let connection_id = scritto.read_connections_screen().unwrap().connected[0]
        .connection_id
        .clone();
    scritto.add_demo_mailbox(5).unwrap();
    let inbox = scritto.read_inbox_screen(&InboxFilters::default(), 0, 2).unwrap();
    let conversation_id = inbox.rows[1].conversation_id.clone();
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    let fix_rounding = conversation
        .issues_to_link
        .iter()
        .find(|issue| issue.title == "Fix rounding")
        .unwrap()
        .clone();
    assert_eq!(fix_rounding.detail, "Linear ENG-1");

    scritto
        .link_issue_to_email(&fix_rounding.id, &conversation.shown_message.message_id)
        .unwrap();

    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    let linked_issues: Vec<&str> = conversation
        .linked
        .iter()
        .filter(|item| item.kind == "issue")
        .map(|item| item.title.as_str())
        .collect();
    assert_eq!(linked_issues, ["Fix rounding"]);
    assert!(
        !conversation
            .issues_to_link
            .iter()
            .any(|issue| issue.id == fix_rounding.id)
    );
    let detail = scritto.read_todo_detail(&fix_rounding.id).unwrap().unwrap();
    assert_eq!(detail.source_email.unwrap().conversation_id, conversation_id);

    server.close("1");
    scritto.sync_connection(&connection_id).await.unwrap();
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    assert!(
        conversation
            .linked
            .iter()
            .any(|item| item.id == fix_rounding.id && item.is_done)
    );

    scritto.unlink_issue_from_email(&fix_rounding.id).unwrap();
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    assert!(!conversation.linked.iter().any(|item| item.kind == "issue"));
}

#[tokio::test]
async fn a_refused_token_adds_no_connection() {
    let server = FakeWorkServer::start(vec![]).await;
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let scritto = Arc::new(scritto);
    let error = scritto
        .add_connection(NewConnection {
            service: "todoist".to_owned(),
            token: "wrong".to_owned(),
            server_address: server.address.clone(),
            user_name: String::new(),
        })
        .await
        .unwrap_err();
    assert_eq!(
        error.to_string(),
        "Todoist refused the token. Make a new one and connect again."
    );
    assert!(scritto.read_connections_screen().unwrap().connected.is_empty());
}

#[tokio::test]
async fn removing_a_connection_removes_its_todos() {
    let server = FakeWorkServer::start(vec![("1", "Fix rounding", None)]).await;
    let (_profile, scritto) = connected_to("todoist", &server).await;
    let connection_id = scritto.read_connections_screen().unwrap().connected[0]
        .connection_id
        .clone();
    scritto.remove_connection(&connection_id).unwrap();
    assert!(open_todos(&scritto).is_empty());
}
