package core

// Adds Scritto's MCP bridge to the Claude app and to Codex (whose app, CLI
// and IDE extension share one config), so no terminal is needed.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// mcpBridgePath: scritto-mcp is installed next to the app.
func mcpBridgePath() string {
	app, err := os.Executable()
	if err != nil {
		return "scritto-mcp"
	}
	return filepath.Join(filepath.Dir(app), "scritto-mcp")
}

func homeFolder() (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("Couldn't find your home folder.")
	}
	return home, nil
}

// claudeAppConfigLocations: the Claude app keeps its settings by edition (Claude, Claude-Personal, ...):
// every edition with a settings file, or the usual one when there is none.
func claudeAppConfigLocations() ([]string, error) {
	home, err := homeFolder()
	if err != nil {
		return nil, err
	}
	settingsFolder := filepath.Join(home, "Library/Application Support")
	if runtime.GOOS != "darwin" {
		settingsFolder = os.Getenv("XDG_CONFIG_HOME")
		if settingsFolder == "" {
			settingsFolder = filepath.Join(home, ".config")
		}
	}
	var locations []string
	folders, _ := os.ReadDir(settingsFolder)
	for _, folder := range folders {
		name := folder.Name()
		if name != "Claude" && !strings.HasPrefix(name, "Claude-") {
			continue
		}
		location := filepath.Join(settingsFolder, name, "claude_desktop_config.json")
		if info, err := os.Stat(location); err == nil && info.Mode().IsRegular() {
			locations = append(locations, location)
		}
	}
	if len(locations) == 0 {
		locations = append(locations, filepath.Join(settingsFolder, "Claude/claude_desktop_config.json"))
	}
	sort.Strings(locations)
	return locations, nil
}

func codexConfigLocation() (string, error) {
	codexFolder := os.Getenv("CODEX_HOME")
	if codexFolder == "" {
		home, err := homeFolder()
		if err != nil {
			return "", err
		}
		codexFolder = filepath.Join(home, ".codex")
	}
	return filepath.Join(codexFolder, "config.toml"), nil
}

// connectInstalledCLIs connects Claude Code and Codex when they are installed, so the person
// doesn't have to: Claude Code with "claude mcp add" for every folder, Codex
// in its config. One already pointing at this Scritto is left as it is.
// Runs programs and reads the login shell's PATH, so call it off the main thread.
func connectInstalledCLIs() {
	path := shellPath()
	bridge := mcpBridgePath()
	if claude, found := findProgram("claude", path); found {
		run := func(arguments ...string) ([]byte, error) {
			command := exec.Command(claude, arguments...)
			command.Env = append(os.Environ(), "PATH="+path)
			command.Dir = os.TempDir()
			return command.Output()
		}
		current, err := run("mcp", "get", "scritto")
		if err != nil || !bytes.Contains(current, []byte(bridge)) {
			if err == nil {
				run("mcp", "remove", "--scope", "user", "scritto")
			}
			run("mcp", "add", "--scope", "user", "scritto", "--", bridge)
		}
	}
	codexIsConnected := false
	if location, err := codexConfigLocation(); err == nil {
		if config, err := os.ReadFile(location); err == nil {
			codexIsConnected = strings.Contains(string(config), "[mcp_servers.scritto]") && strings.Contains(string(config), bridge)
		}
	}
	if _, found := findProgram("codex", path); !codexIsConnected && found {
		addToCodex()
	}
}

// addToClaudeApp puts Scritto among the Claude app's MCP servers, keeping the others.
func addToClaudeApp() error {
	bridge := mcpBridgePath()
	locations, err := claudeAppConfigLocations()
	if err != nil {
		return err
	}
	for _, location := range locations {
		existing, _ := os.ReadFile(location)
		config, err := withScrittoInClaudeAppConfig(string(existing), bridge)
		if err != nil {
			return err
		}
		if err := writeConfig(location, config); err != nil {
			return err
		}
	}
	return nil
}

// addToCodex puts Scritto among Codex's MCP servers, in place of an earlier entry for it.
func addToCodex() error {
	location, err := codexConfigLocation()
	if err != nil {
		return err
	}
	existing, _ := os.ReadFile(location)
	return writeConfig(location, withScrittoInCodexConfig(string(existing), mcpBridgePath()))
}

func writeConfig(location string, config string) error {
	if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(location, []byte(config), 0o644); err != nil {
		return fmt.Errorf("Couldn't write %s", location)
	}
	return nil
}

func withScrittoInClaudeAppConfig(existing string, bridge string) (string, error) {
	config := map[string]any{}
	if strings.TrimSpace(existing) != "" {
		var value any
		if err := json.Unmarshal([]byte(existing), &value); err != nil {
			return "", errors.New("The Claude app's settings file isn't valid JSON, so Scritto left it alone.")
		}
		object, isObject := value.(map[string]any)
		if !isObject {
			return "", errors.New("The Claude app's settings file isn't what Scritto expects, so it left it alone.")
		}
		config = object
	}
	if _, found := config["mcpServers"]; !found {
		config["mcpServers"] = map[string]any{}
	}
	servers, isObject := config["mcpServers"].(map[string]any)
	if !isObject {
		return "", errors.New("The Claude app's server list isn't what Scritto expects, so it left it alone.")
	}
	servers["scritto"] = map[string]any{"command": bridge}
	written, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	return string(written) + "\n", nil
}

func withScrittoInCodexConfig(existing string, bridge string) string {
	var kept strings.Builder
	isInScrittoTable := false
	for _, line := range textLines(existing) {
		header := strings.TrimSpace(line)
		if strings.HasPrefix(header, "[") {
			isInScrittoTable = header == "[mcp_servers.scritto]" || strings.HasPrefix(header, "[mcp_servers.scritto.")
		}
		if !isInScrittoTable {
			kept.WriteString(line + "\n")
		}
	}
	quotedBridge := strings.ReplaceAll(strings.ReplaceAll(bridge, `\`, `\\`), `"`, `\"`)
	separator := "\n\n"
	if strings.TrimSpace(kept.String()) == "" {
		separator = ""
	}
	return strings.TrimRight(kept.String(), " \t\r\n") + separator + "[mcp_servers.scritto]\ncommand = \"" + quotedBridge + "\"\n"
}
