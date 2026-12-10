package core

// What scritto-mcp does: Claude Code and Codex talk MCP over its stdin and stdout, one JSON-RPC
// message per line; each message goes on to Scritto's local MCP server with the key Scritto keeps for it.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

const scrittoNotReachable = "Scritto isn't open, or Claude Code and Codex are switched off in Scritto's Connections."

// mcpBridge remembers the session id Scritto gave, to send back with every message.
type mcpBridge struct {
	keyFile   string
	sessionID string
}

// RunMCPBridge passes every line of input on to Scritto and writes each answer as a line of output.
func RunMCPBridge(input io.Reader, output io.Writer) {
	keyFile, _ := mcpKeyFileLocation()
	bridge := &mcpBridge{keyFile: keyFile}
	lines := bufio.NewScanner(input)
	lines.Buffer(make([]byte, 64*1024), largestMCPRequest)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			continue
		}
		answer, err := bridge.passOn(line)
		if err != nil {
			answer = errorForMessage(line)
		}
		if answer != "" {
			fmt.Fprintln(output, answer)
		}
	}
}

// passOn gives Scritto's answer, empty for a notification.
func (bridge *mcpBridge) passOn(message string) (string, error) {
	keyFileContents, err := os.ReadFile(bridge.keyFile)
	if err != nil {
		return "", err
	}
	var server struct {
		Port int    `json:"port"`
		Key  string `json:"key"`
	}
	if err := json.Unmarshal(keyFileContents, &server); err != nil {
		return "", err
	}
	request, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/mcp", server.Port), strings.NewReader(message))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+server.Key)
	request.Header.Set("Content-Type", "application/json")
	if bridge.sessionID != "" {
		request.Header.Set("Mcp-Session-Id", bridge.sessionID)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if sessionID := response.Header.Get("Mcp-Session-Id"); sessionID != "" {
		bridge.sessionID = sessionID
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusAccepted {
		return "", errors.New("Scritto answered " + response.Status)
	}
	return string(bytes.TrimSpace(body)), nil
}

// errorForMessage gives a request an error it can show, and a notification nothing.
func errorForMessage(message string) string {
	var parsed map[string]any
	if json.Unmarshal([]byte(message), &parsed) != nil {
		return ""
	}
	id, hasID := parsed["id"]
	if !hasID {
		return ""
	}
	answer, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": -32000, "message": scrittoNotReachable}})
	return string(answer)
}
