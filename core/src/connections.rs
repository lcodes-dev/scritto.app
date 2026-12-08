//! Connections import the person's open work from GitHub, Jira, Linear and
//! Todoist into To-do. Imports go one way: each item becomes a to-do with a
//! link to it in its own app, and nothing is written back. An item that is no
//! longer open there is ticked off here.

use std::collections::HashMap;

use anyhow::{Context, Result, bail};
use jiff::ZonedDateTime;
use reqwest::RequestBuilder;
use rusqlite::{Connection, params};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use ts_rs::TS;
use ulid::Ulid;

use crate::time_labels::short_time_label;

pub struct Service {
    pub id: &'static str,
    pub name: &'static str,
    pub imports: &'static str,
    /// Where the person makes the token Scritto asks for.
    pub token_page: &'static str,
    /// Where its API is; Jira's is the person's own site.
    pub api_address: &'static str,
}

pub const SERVICES: [Service; 4] = [
    Service {
        id: "github",
        name: "GitHub",
        imports: "Issues and pull requests assigned to you, and review requests",
        token_page: "https://github.com/settings/personal-access-tokens",
        api_address: "https://api.github.com",
    },
    Service {
        id: "jira",
        name: "Jira",
        imports: "Issues assigned to you that aren't done",
        token_page: "https://id.atlassian.com/manage-profile/security/api-tokens",
        api_address: "",
    },
    Service {
        id: "linear",
        name: "Linear",
        imports: "Open issues assigned to you",
        token_page: "https://linear.app/settings/account/security",
        api_address: "https://api.linear.app",
    },
    Service {
        id: "todoist",
        name: "Todoist",
        imports: "Your open tasks, with their dates",
        token_page: "https://app.todoist.com/app/settings/integrations/developer",
        api_address: "https://api.todoist.com",
    },
];

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ConnectionsScreen {
    pub connected: Vec<ConnectionRow>,
    pub services_to_add: Vec<ServiceToAdd>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ConnectionRow {
    pub connection_id: String,
    pub service: String,
    pub name: String,
    pub imports: String,
    /// "3 open items · synced 09:41"
    pub detail: String,
    /// What went wrong in the last sync; empty when it worked.
    pub sync_problem: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ServiceToAdd {
    pub service: String,
    pub name: String,
    pub imports: String,
    pub token_page: String,
    /// Jira asks for the site and the account's email address too.
    pub needs_site: bool,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewConnection {
    pub service: String,
    pub token: String,
    /// The Jira site, as https://studio.atlassian.net; empty for the service's own address.
    pub server_address: String,
    /// The Jira account's email address; empty for the others.
    pub user_name: String,
}

/// An open item in the service, as it becomes a to-do.
#[derive(Debug, Clone, PartialEq)]
pub struct ImportedItem {
    pub imported_id: String,
    pub title: String,
    pub address: String,
    /// "kiko-shop#231", "ENG-418"
    pub label: String,
    /// A day, as 2026-12-24.
    pub due_on: Option<String>,
}

pub fn service(id: &str) -> Result<&'static Service> {
    SERVICES
        .iter()
        .find(|service| service.id == id)
        .with_context(|| format!("There is no connection to {id}."))
}

pub fn read_connections_screen(connection: &Connection, now: &ZonedDateTime) -> Result<ConnectionsScreen> {
    let mut statement = connection.prepare(
        "SELECT id, service, synced_at, coalesce(sync_problem, ''),
                (SELECT count(*) FROM todos WHERE connection_id = connections.id
                   AND done_at IS NULL AND deleted_at IS NULL)
         FROM connections ORDER BY created_at",
    )?;
    let connected = statement
        .query_map([], |row| {
            Ok((
                row.get::<_, String>(0)?,
                row.get::<_, String>(1)?,
                row.get::<_, Option<i64>>(2)?,
                row.get::<_, String>(3)?,
                row.get::<_, u32>(4)?,
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    let connected = connected
        .into_iter()
        .map(|(connection_id, service_id, synced_at, sync_problem, open_count)| {
            let service = service(&service_id)?;
            let items = if open_count == 1 { "open item" } else { "open items" };
            Ok(ConnectionRow {
                connection_id,
                service: service_id,
                name: service.name.to_owned(),
                imports: service.imports.to_owned(),
                detail: match synced_at {
                    Some(synced_at) => format!("{open_count} {items} · synced {}", short_time_label(synced_at, now)),
                    None => "Not synced yet".to_owned(),
                },
                sync_problem,
            })
        })
        .collect::<Result<Vec<_>>>()?;
    let services_to_add = SERVICES
        .iter()
        .filter(|service| !connected.iter().any(|row| row.service == service.id))
        .map(|service| ServiceToAdd {
            service: service.id.to_owned(),
            name: service.name.to_owned(),
            imports: service.imports.to_owned(),
            token_page: service.token_page.to_owned(),
            needs_site: service.api_address.is_empty(),
        })
        .collect();
    Ok(ConnectionsScreen {
        connected,
        services_to_add,
    })
}

/// Where the service's API is for this new connection.
pub fn server_address_of(new_connection: &NewConnection) -> Result<String> {
    let service = service(&new_connection.service)?;
    let typed = new_connection.server_address.trim().trim_end_matches('/');
    let address = if typed.is_empty() { service.api_address } else { typed };
    if address.is_empty() {
        bail!("Type your {} site's address.", service.name);
    }
    if address.starts_with("http://") || address.starts_with("https://") {
        Ok(address.to_owned())
    } else {
        Ok(format!("https://{address}"))
    }
}

pub fn insert_connection(
    connection: &Connection,
    service: &str,
    server_address: &str,
    user_name: &str,
) -> Result<String> {
    let connection_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO connections (id, service, server_address, user_name, created_at) VALUES (?1, ?2, ?3, ?4, unixepoch())",
        params![connection_id, service, server_address, user_name],
    )?;
    Ok(connection_id)
}

/// (service, server address, user name)
pub fn read_connection(connection: &Connection, connection_id: &str) -> Result<(String, String, String)> {
    Ok(connection.query_row(
        "SELECT service, server_address, user_name FROM connections WHERE id = ?1",
        params![connection_id],
        |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?)),
    )?)
}

pub fn connection_ids(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare("SELECT id FROM connections ORDER BY created_at")?;
    let ids = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(ids)
}

/// Removes the connection and the to-dos it imported.
pub fn remove_connection(connection: &Connection, connection_id: &str) -> Result<()> {
    connection.execute("DELETE FROM connections WHERE id = ?1", params![connection_id])?;
    Ok(())
}

pub fn record_sync_result(connection: &Connection, connection_id: &str, problem: Option<&str>) -> Result<()> {
    connection.execute(
        "UPDATE connections SET sync_problem = ?2,
                synced_at = CASE WHEN ?2 IS NULL THEN unixepoch() ELSE synced_at END
         WHERE id = ?1",
        params![connection_id, problem],
    )?;
    Ok(())
}

/// Makes the connection's to-dos match the items open in the service.
pub fn keep_imported_todos(
    connection: &Connection,
    connection_id: &str,
    items: &[ImportedItem],
    now: &ZonedDateTime,
) -> Result<()> {
    let mut statement = connection.prepare("SELECT imported_id, id FROM todos WHERE connection_id = ?1")?;
    let todo_of_item: HashMap<String, String> = statement
        .query_map(params![connection_id], |row| Ok((row.get(0)?, row.get(1)?)))?
        .collect::<rusqlite::Result<_>>()?;
    let now_seconds = now.timestamp().as_second();
    for item in items {
        match todo_of_item.get(&item.imported_id) {
            Some(todo_id) => connection.execute(
                "UPDATE todos SET title = ?2, imported_address = ?3, imported_label = ?4,
                        due_on = coalesce(?5, due_on)
                 WHERE id = ?1",
                params![todo_id, item.title, item.address, item.label, item.due_on],
            )?,
            None => connection.execute(
                "INSERT INTO todos (id, title, due_on, connection_id, imported_id, imported_address, imported_label,
                                    created_at)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)",
                params![
                    Ulid::generate().to_string(),
                    item.title,
                    item.due_on,
                    connection_id,
                    item.imported_id,
                    item.address,
                    item.label,
                    now_seconds
                ],
            )?,
        };
    }
    for (imported_id, todo_id) in &todo_of_item {
        if !items.iter().any(|item| &item.imported_id == imported_id) {
            connection.execute(
                "UPDATE todos SET done_at = ?2 WHERE id = ?1 AND done_at IS NULL",
                params![todo_id, now_seconds],
            )?;
        }
    }
    Ok(())
}

/// The items open for the person in the service. A refused token fails.
pub async fn fetch_open_items(
    service: &str,
    server_address: &str,
    user_name: &str,
    token: &str,
    today: &str,
) -> Result<Vec<ImportedItem>> {
    let client = reqwest::Client::builder().user_agent("Scritto").build()?;
    match service {
        "github" => {
            let assigned = github_search(&client, server_address, token, "is:open assignee:@me archived:false").await?;
            let to_review = github_search(&client, server_address, token, "is:open is:pr review-requested:@me").await?;
            let mut items = assigned;
            for mut item in to_review {
                if !items.iter().any(|assigned| assigned.imported_id == item.imported_id) {
                    item.due_on = Some(today.to_owned());
                    items.push(item);
                }
            }
            Ok(items)
        }
        "jira" => {
            let request = client
                .get(format!("{server_address}/rest/api/3/search/jql"))
                .query(&[
                    (
                        "jql",
                        "assignee = currentUser() AND statusCategory != Done ORDER BY duedate",
                    ),
                    ("fields", "summary,duedate"),
                    ("maxResults", "100"),
                ])
                .basic_auth(user_name, Some(token));
            let answer = answer_of(request, "Jira").await?;
            Ok(list(&answer["issues"])
                .iter()
                .map(|issue| {
                    let key = text(&issue["key"]);
                    ImportedItem {
                        imported_id: text(&issue["id"]),
                        title: text(&issue["fields"]["summary"]),
                        address: format!("{server_address}/browse/{key}"),
                        label: key,
                        due_on: day(&issue["fields"]["duedate"]),
                    }
                })
                .collect())
        }
        "linear" => {
            let query = "query { viewer { assignedIssues(first: 100, filter: { state: { type: { nin: [\"completed\", \"canceled\"] } } }) { nodes { id identifier title url dueDate } } } }";
            let request = client
                .post(format!("{server_address}/graphql"))
                .header("Authorization", token)
                .json(&json!({ "query": query }));
            let answer = answer_of(request, "Linear").await?;
            // GraphQL says what went wrong in the answer; without this check every
            // imported issue would look closed and be ticked off.
            if let Some(error) = answer["errors"][0]["message"].as_str() {
                bail!("Linear refused the request: {error}");
            }
            Ok(list(&answer["data"]["viewer"]["assignedIssues"]["nodes"])
                .iter()
                .map(|issue| ImportedItem {
                    imported_id: text(&issue["id"]),
                    title: text(&issue["title"]),
                    address: text(&issue["url"]),
                    label: text(&issue["identifier"]),
                    due_on: day(&issue["dueDate"]),
                })
                .collect())
        }
        "todoist" => {
            let mut items = Vec::new();
            let mut cursor: Option<String> = None;
            loop {
                let mut request = client
                    .get(format!("{server_address}/api/v1/tasks"))
                    .query(&[("limit", "200")])
                    .bearer_auth(token);
                if let Some(cursor) = &cursor {
                    request = request.query(&[("cursor", cursor)]);
                }
                let answer = answer_of(request, "Todoist").await?;
                items.extend(list(&answer["results"]).iter().map(|task| {
                    let task_id = text(&task["id"]);
                    ImportedItem {
                        address: format!("https://app.todoist.com/app/task/{task_id}"),
                        imported_id: task_id,
                        title: text(&task["content"]),
                        label: "Todoist".to_owned(),
                        due_on: day(&task["due"]["date"]),
                    }
                }));
                match answer["next_cursor"].as_str() {
                    Some(next) if !next.is_empty() => cursor = Some(next.to_owned()),
                    _ => return Ok(items),
                }
            }
        }
        _ => bail!("There is no connection to {service}."),
    }
}

async fn github_search(
    client: &reqwest::Client,
    server_address: &str,
    token: &str,
    query: &str,
) -> Result<Vec<ImportedItem>> {
    let request = client
        .get(format!("{server_address}/search/issues"))
        .query(&[("q", query), ("per_page", "100")])
        .bearer_auth(token)
        .header("Accept", "application/vnd.github+json");
    let answer = answer_of(request, "GitHub").await?;
    Ok(list(&answer["items"])
        .iter()
        .map(|item| {
            let repository = text(&item["repository_url"])
                .rsplit('/')
                .next()
                .unwrap_or_default()
                .to_owned();
            ImportedItem {
                imported_id: item["id"].to_string(),
                title: text(&item["title"]),
                address: text(&item["html_url"]),
                label: format!("{repository}#{}", item["number"]),
                due_on: day(&item["milestone"]["due_on"]),
            }
        })
        .collect())
}

async fn answer_of(request: RequestBuilder, service_name: &str) -> Result<Value> {
    let response = request
        .send()
        .await
        .with_context(|| format!("{service_name} can't be reached."))?;
    let status = response.status().as_u16();
    if (200..=299).contains(&status) {
        return Ok(response.json().await?);
    }
    let answer: Value = response.json().await.unwrap_or_default();
    if status == 401 || status == 403 || is_refused_key(&answer) {
        bail!("{service_name} refused the token. Make a new one and connect again.");
    }
    match error_message(&answer) {
        Some(message) => bail!("{service_name} answered with an error ({status}): {message}"),
        None => bail!("{service_name} answered with an error ({status})."),
    }
}

/// Linear answers a wrong API key with 400 and an authentication error.
fn is_refused_key(answer: &Value) -> bool {
    answer["errors"][0]["extensions"]["code"] == "AUTHENTICATION_ERROR"
}

/// What the service says went wrong: GitHub's message, Jira's errorMessages, Linear's errors.
fn error_message(answer: &Value) -> Option<&str> {
    answer["message"]
        .as_str()
        .or(answer["errorMessages"][0].as_str())
        .or(answer["errors"][0]["message"].as_str())
}

fn list(value: &Value) -> &[Value] {
    value.as_array().map(Vec::as_slice).unwrap_or_default()
}

fn text(value: &Value) -> String {
    match value {
        Value::String(text) => text.clone(),
        Value::Null => String::new(),
        other => other.to_string(),
    }
}

/// The day of a date or a date and time: "2026-12-24".
fn day(value: &Value) -> Option<String> {
    value.as_str().and_then(|text| text.get(..10)).map(str::to_owned)
}
