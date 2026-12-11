package core

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const mcpTestPort = 47923

var mcpTestAddress = fmt.Sprintf("http://127.0.0.1:%d/mcp", mcpTestPort)

// testBridge is scritto-mcp as Claude Code runs it.
type testBridge struct {
	input  io.WriteCloser
	output *bufio.Scanner
	nextID int
}

func startTestBridge() *testBridge {
	inputReader, input := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	go RunMCPBridge(inputReader, outputWriter)
	return &testBridge{input: input, output: bufio.NewScanner(outputReader)}
}

func (bridge *testBridge) ask(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	bridge.nextID++
	request, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": bridge.nextID, "method": method, "params": params})
	fmt.Fprintln(bridge.input, string(request))
	if !bridge.output.Scan() {
		t.Fatal("no answer from the bridge")
	}
	var answer map[string]any
	if err := json.Unmarshal(bridge.output.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

func (bridge *testBridge) toolNames(t *testing.T) []string {
	names := []string{}
	for _, tool := range jsonList(jsonAt(bridge.ask(t, "tools/list", map[string]any{}), "result", "tools")) {
		names = append(names, jsonText(jsonAt(tool, "name")))
	}
	return names
}

func (bridge *testBridge) callTool(t *testing.T, name string, arguments map[string]any) (string, bool) {
	answer := bridge.ask(t, "tools/call", map[string]any{"name": name, "arguments": arguments})
	content := jsonList(jsonAt(answer, "result", "content"))
	isError, _ := jsonAt(answer, "result", "isError").(bool)
	return jsonText(jsonAt(content[0], "text")), isError
}

func postToMCPServer(key string) (*http.Response, error) {
	request, _ := http.NewRequest(http.MethodPost, mcpTestAddress, strings.NewReader("{}"))
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	return http.DefaultClient.Do(request)
}

func waitUntilMCPServerListens(t *testing.T) {
	for range 50 {
		if response, err := postToMCPServer(""); err == nil {
			response.Body.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the MCP server never started")
}

func setFirstAccountPermission(t *testing.T, scritto *Scritto, permission AiPermission, isAllowed bool) {
	screen := must[ClaudeCodeAndCodexScreen](t)(scritto.ReadClaudeCodeAndCodexScreen())
	if err := scritto.SetAiPermission(screen.Accounts[0].AccountID, permission, isAllowed); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeCodeDoesOnlyWhatEachAccountAllowsAndNeverSends(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(home, "profile")))
	scritto.KeepPasswordsInMemory()
	scritto.PretendTheTimeIs(thursdayMorning(t))
	keyFile, _ := MCPKeyFileLocation()
	scritto.KeepMCPKeyFileAt(keyFile)
	scritto.UseMCPPort(mcpTestPort)
	if err := scritto.AddDemoMailbox(30); err != nil {
		t.Fatal(err)
	}
	if err := scritto.SwitchSetting("mcp", true); err != nil {
		t.Fatal(err)
	}
	if err := scritto.SetSameAiPermissionsForEveryAccount(true); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := scritto.StartSyncing(ctx); err != nil {
		t.Fatal(err)
	}
	waitUntilMCPServerListens(t)

	wrongKey := must[*http.Response](t)(postToMCPServer("wrong key"))
	wrongKey.Body.Close()
	expectEqual(t, wrongKey.StatusCode, http.StatusUnauthorized)

	claudeCode := startTestBridge()
	initialize := claudeCode.ask(t, "initialize", map[string]any{"protocolVersion": "2025-06-18", "clientInfo": map[string]any{"name": "claude-code"}})
	expectEqual(t, jsonText(jsonAt(initialize, "result", "serverInfo", "name")), "Scritto")
	// Reading and drafting are allowed until the person says otherwise.
	expectEqual(t, strings.Join(claudeCode.toolNames(t), ","), "search_mail,read_conversation,write_reply,write_email")
	setFirstAccountPermission(t, scritto, "read", false)
	setFirstAccountPermission(t, scritto, "draft", false)
	expectEqual(t, len(claudeCode.toolNames(t)), 0)

	setFirstAccountPermission(t, scritto, "read", true)
	expectEqual(t, strings.Join(claudeCode.toolNames(t), ","), "search_mail,read_conversation")
	found, _ := claudeCode.callTool(t, "search_mail", map[string]any{"query": "dinner"})
	if !strings.Contains(found, "Dinner on Friday") {
		t.Fatalf("found %q", found)
	}
	firstLine, _, _ := strings.Cut(found, "\n")
	conversationID := strings.Fields(strings.TrimPrefix(firstLine, "conversation_id "))[0]

	reply := map[string]any{"conversation_id": conversationID, "text": "Count me in!"}
	refusal, isError := claudeCode.callTool(t, "write_reply", reply)
	expectEqual(t, isError, true)
	expectEqual(t, refusal, "The person switched this off in Scritto.")

	setFirstAccountPermission(t, scritto, "draft", true)
	answer, isError := claudeCode.callTool(t, "write_reply", reply)
	if isError {
		t.Fatal(answer)
	}
	conversation := must[*ConversationScreen](t)(scritto.ReadConversationScreen(conversationID, nil))
	expectEqual(t, conversation.SuggestedReply.Text, "Count me in!")
	expectEqual(t, conversation.SuggestedReply.SuggestedBy, "Claude Code")

	screen := must[ClaudeCodeAndCodexScreen](t)(scritto.ReadClaudeCodeAndCodexScreen())
	if !strings.HasPrefix(screen.Apps[0].Detail, "Last used 10:15 · 1 action today") {
		t.Fatalf("detail %q", screen.Apps[0].Detail)
	}
	expectEqual(t, screen.Apps[1].Detail, "Not set up yet")
	drafted := screen.Activity[0].Rows[0]
	if !strings.HasPrefix(drafted.Summary, "Drafted a reply to ") || !strings.HasPrefix(drafted.Detail, "Claude Code · 10:15 · Dinner") {
		t.Fatalf("activity %+v", drafted)
	}

	if err := scritto.UndoAiActivity(drafted.ActivityID); err != nil {
		t.Fatal(err)
	}
	conversation = must[*ConversationScreen](t)(scritto.ReadConversationScreen(conversationID, nil))
	expectEqual(t, conversation.SuggestedReply == nil, true)
	screen = must[ClaudeCodeAndCodexScreen](t)(scritto.ReadClaudeCodeAndCodexScreen())
	expectEqual(t, screen.Activity[0].Rows[0].IsUndone, true)

	if err := scritto.SwitchSetting("ai_read_plans", true); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, slices.Contains(claudeCode.toolNames(t), "list_todos"), true)

	if err := scritto.DisconnectAiApps(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if response, err := postToMCPServer(""); err == nil {
		response.Body.Close()
		t.Fatal("the MCP server still listens")
	}
	if _, err := os.Stat(keyFile); err == nil {
		t.Fatal("the key file is still there")
	}
	refused := claudeCode.ask(t, "tools/list", map[string]any{})
	expectEqual(t, strings.HasPrefix(jsonText(jsonAt(refused, "error", "message")), "Scritto isn't open"), true)
	screen = must[ClaudeCodeAndCodexScreen](t)(scritto.ReadClaudeCodeAndCodexScreen())
	expectEqual(t, screen.Apps[0].Detail, "Not set up yet")
}

func TestTheConnectionsScreenSaysWhenAnotherAppHasTheMCPPort(t *testing.T) {
	takenPort := must[net.Listener](t)(net.Listen("tcp", "127.0.0.1:0"))
	defer takenPort.Close()
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.UseMCPPort(takenPort.Addr().(*net.TCPAddr).Port)
	if err := scritto.SwitchSetting("mcp", true); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	seenChange := scritto.LatestChangeNumber()
	go scritto.keepMCPServerRunning(ctx)
	scritto.WaitUntilSomethingChanges(ctx, seenChange)

	screen := must[ClaudeCodeAndCodexScreen](t)(scritto.ReadClaudeCodeAndCodexScreen())
	expectEqual(t, strings.HasPrefix(screen.ServerProblem, "Another app uses port"), true)
}
