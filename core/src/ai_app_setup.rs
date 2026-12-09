//! Adds Scritto's MCP bridge to the Claude app and to Codex (whose app, CLI
//! and IDE extension share one config), so no terminal is needed.

use std::fs;
use std::path::PathBuf;
use std::process::{Command, Stdio};

use anyhow::{Context, Result, anyhow};
use serde_json::{Value, json};

/// `scritto-mcp` is installed next to the app.
pub fn mcp_bridge_path() -> String {
    std::env::current_exe()
        .ok()
        .and_then(|app| Some(app.parent()?.join("scritto-mcp")))
        .map(|bridge| bridge.display().to_string())
        .unwrap_or_else(|| "scritto-mcp".to_owned())
}

fn home_folder() -> Result<PathBuf> {
    std::env::var_os("HOME").map(PathBuf::from).ok_or_else(|| anyhow!("Couldn't find your home folder."))
}

/// The Claude app keeps its settings by edition (Claude, Claude-Personal, ...):
/// every edition with a settings file, or the usual one when there is none.
fn claude_app_config_locations() -> Result<Vec<PathBuf>> {
    let home = home_folder()?;
    let settings_folder = if cfg!(target_os = "macos") {
        home.join("Library/Application Support")
    } else {
        std::env::var_os("XDG_CONFIG_HOME")
            .map(PathBuf::from)
            .unwrap_or_else(|| home.join(".config"))
    };
    let mut locations: Vec<PathBuf> = fs::read_dir(&settings_folder)
        .map(|folders| {
            folders
                .flatten()
                .filter(|folder| {
                    let name = folder.file_name().to_string_lossy().into_owned();
                    name == "Claude" || name.starts_with("Claude-")
                })
                .map(|folder| folder.path().join("claude_desktop_config.json"))
                .filter(|location| location.is_file())
                .collect()
        })
        .unwrap_or_default();
    if locations.is_empty() {
        locations.push(settings_folder.join("Claude/claude_desktop_config.json"));
    }
    locations.sort();
    Ok(locations)
}

fn codex_config_location() -> Result<PathBuf> {
    let codex_folder = match std::env::var_os("CODEX_HOME") {
        Some(folder) => PathBuf::from(folder),
        None => home_folder()?.join(".codex"),
    };
    Ok(codex_folder.join("config.toml"))
}

/// Connects Claude Code and Codex when they are installed, so the person
/// doesn't have to: Claude Code with `claude mcp add` for every folder, Codex
/// in its config. One already pointing at this Scritto is left as it is.
/// Runs programs and reads the login shell's PATH, so call it off the main thread.
pub fn connect_installed_clis() {
    let path = crate::ai_apps::shell_path();
    let bridge = mcp_bridge_path();
    if let Some(claude) = crate::ai_apps::find_program("claude", path) {
        let run = |arguments: &[&str]| {
            Command::new(&claude)
                .args(arguments)
                .env("PATH", path)
                .current_dir(std::env::temp_dir())
                .stdin(Stdio::null())
                .output()
                .ok()
        };
        let current = run(&["mcp", "get", "scritto"]);
        let is_connected = current
            .as_ref()
            .is_some_and(|output| output.status.success() && String::from_utf8_lossy(&output.stdout).contains(&bridge));
        if !is_connected {
            if current.is_some_and(|output| output.status.success()) {
                run(&["mcp", "remove", "--scope", "user", "scritto"]);
            }
            run(&["mcp", "add", "--scope", "user", "scritto", "--", &bridge]);
        }
    }
    let codex_is_connected = codex_config_location()
        .ok()
        .and_then(|location| fs::read_to_string(location).ok())
        .is_some_and(|config| config.contains("[mcp_servers.scritto]") && config.contains(&bridge));
    if !codex_is_connected && crate::ai_apps::find_program("codex", path).is_some() {
        let _ = add_to_codex();
    }
}

/// Puts Scritto among the Claude app's MCP servers, keeping the others.
pub fn add_to_claude_app() -> Result<()> {
    let bridge = mcp_bridge_path();
    for location in claude_app_config_locations()? {
        let existing = fs::read_to_string(&location).unwrap_or_default();
        let config = with_scritto_in_claude_app_config(&existing, &bridge)?;
        if let Some(folder) = location.parent() {
            fs::create_dir_all(folder)?;
        }
        fs::write(&location, config).with_context(|| format!("Couldn't write {}", location.display()))?;
    }
    Ok(())
}

/// Puts Scritto among Codex's MCP servers, in place of an earlier entry for it.
pub fn add_to_codex() -> Result<()> {
    let location = codex_config_location()?;
    let existing = fs::read_to_string(&location).unwrap_or_default();
    let config = with_scritto_in_codex_config(&existing, &mcp_bridge_path());
    if let Some(folder) = location.parent() {
        fs::create_dir_all(folder)?;
    }
    fs::write(&location, config).with_context(|| format!("Couldn't write {}", location.display()))
}

fn with_scritto_in_claude_app_config(existing: &str, bridge: &str) -> Result<String> {
    let mut config: Value = if existing.trim().is_empty() {
        json!({})
    } else {
        serde_json::from_str(existing).context("The Claude app's settings file isn't valid JSON, so Scritto left it alone.")?
    };
    let config_object = config
        .as_object_mut()
        .ok_or_else(|| anyhow!("The Claude app's settings file isn't what Scritto expects, so it left it alone."))?;
    let servers = config_object.entry("mcpServers").or_insert_with(|| json!({}));
    let servers = servers
        .as_object_mut()
        .ok_or_else(|| anyhow!("The Claude app's server list isn't what Scritto expects, so it left it alone."))?;
    servers.insert("scritto".to_owned(), json!({ "command": bridge }));
    Ok(serde_json::to_string_pretty(&config)? + "\n")
}

fn with_scritto_in_codex_config(existing: &str, bridge: &str) -> String {
    let mut kept = String::new();
    let mut is_in_scritto_table = false;
    for line in existing.lines() {
        let header = line.trim();
        if header.starts_with('[') {
            is_in_scritto_table = header == "[mcp_servers.scritto]" || header.starts_with("[mcp_servers.scritto.");
        }
        if !is_in_scritto_table {
            kept.push_str(line);
            kept.push('\n');
        }
    }
    let quoted_bridge = bridge.replace('\\', "\\\\").replace('"', "\\\"");
    let separator = if kept.trim().is_empty() { "" } else { "\n\n" };
    format!("{}{separator}[mcp_servers.scritto]\ncommand = \"{quoted_bridge}\"\n", kept.trim_end())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_claude_app_keeps_its_other_servers() {
        let existing = r#"{"mcpServers":{"files":{"command":"npx"}},"theme":"dark"}"#;
        let config: Value = serde_json::from_str(&with_scritto_in_claude_app_config(existing, "/Apps/scritto-mcp").unwrap()).unwrap();
        assert_eq!(config["mcpServers"]["files"]["command"], "npx");
        assert_eq!(config["mcpServers"]["scritto"]["command"], "/Apps/scritto-mcp");
        assert_eq!(config["theme"], "dark");
    }

    #[test]
    fn an_unreadable_claude_app_config_is_left_alone() {
        assert!(with_scritto_in_claude_app_config("{ not json", "/Apps/scritto-mcp").is_err());
    }

    #[test]
    fn codex_gets_one_scritto_table_and_keeps_the_rest() {
        let existing = "model = \"o4\"\n\n[mcp_servers.scritto]\ncommand = \"/old/scritto-mcp\"\n\n[mcp_servers.files]\ncommand = \"npx\"\n";
        assert_eq!(
            with_scritto_in_codex_config(existing, "/Apps/Scritto.app/scritto-mcp"),
            "model = \"o4\"\n\n[mcp_servers.files]\ncommand = \"npx\"\n\n[mcp_servers.scritto]\ncommand = \"/Apps/Scritto.app/scritto-mcp\"\n"
        );
        assert_eq!(with_scritto_in_codex_config("", "/b"), "[mcp_servers.scritto]\ncommand = \"/b\"\n");
    }
}
