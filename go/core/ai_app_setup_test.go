package core

import (
	"encoding/json"
	"testing"
)

func TestTheClaudeAppKeepsItsOtherServers(t *testing.T) {
	existing := `{"mcpServers":{"files":{"command":"npx"}},"theme":"dark"}`
	written := must[string](t)(withScrittoInClaudeAppConfig(existing, "/Apps/scritto-mcp"))
	var config map[string]any
	if err := json.Unmarshal([]byte(written), &config); err != nil {
		t.Fatal(err)
	}
	servers := config["mcpServers"].(map[string]any)
	expectEqual(t, servers["files"].(map[string]any)["command"], "npx")
	expectEqual(t, servers["scritto"].(map[string]any)["command"], "/Apps/scritto-mcp")
	expectEqual(t, config["theme"], "dark")
}

func TestAnUnreadableClaudeAppConfigIsLeftAlone(t *testing.T) {
	if _, err := withScrittoInClaudeAppConfig("{ not json", "/Apps/scritto-mcp"); err == nil {
		t.Error("expected an error")
	}
}

func TestCodexGetsOneScrittoTableAndKeepsTheRest(t *testing.T) {
	existing := "model = \"o4\"\n\n[mcp_servers.scritto]\ncommand = \"/old/scritto-mcp\"\n\n[mcp_servers.files]\ncommand = \"npx\"\n"
	expectEqual(t, withScrittoInCodexConfig(existing, "/Apps/Scritto.app/scritto-mcp"),
		"model = \"o4\"\n\n[mcp_servers.files]\ncommand = \"npx\"\n\n[mcp_servers.scritto]\ncommand = \"/Apps/Scritto.app/scritto-mcp\"\n")
	expectEqual(t, withScrittoInCodexConfig("", "/b"), "[mcp_servers.scritto]\ncommand = \"/b\"\n")
}
