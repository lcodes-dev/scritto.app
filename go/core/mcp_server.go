package core

// A local MCP server (Model Context Protocol, streamable HTTP with plain JSON answers) for
// Claude Code and Codex on this computer, which reach it through scritto-mcp. It listens on
// 127.0.0.1 only, needs the key, and does only what the person allowed for each account.
// Nothing is ever sent from here: emails and replies the apps write wait in Scritto for the person.

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	largestMCPRequest  = 1_000_000
	mcpProtocolVersion = "2025-06-18"
	appVersion         = "1.0.0"
)

// mcpNeeds is what a tool needs the person to have allowed.
type mcpNeeds int

const (
	needsReadMail mcpNeeds = iota
	needsWriteDrafts
	needsMakeTodosAndNotes
	needsReadTodosAndNotes
)

type mcpTool struct {
	name        string
	needs       mcpNeeds
	description string
	inputSchema map[string]any
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func stringSchema(description string) map[string]any {
	property := map[string]any{"type": "string"}
	if description != "" {
		property["description"] = description
	}
	return property
}

func mcpTools() []mcpTool {
	conversationID := stringSchema("From search_mail")
	return []mcpTool{
		{"search_mail", needsReadMail,
			"Searches the person's mail. Returns conversations, newest first, with their ids.",
			objectSchema(map[string]any{
				"query": stringSchema("Words to find in senders, subjects and text"),
				"limit": map[string]any{"type": "integer", "description": "At most this many conversations (20 if left out)"},
			}, "query")},
		{"read_conversation", needsReadMail,
			"Reads every email of a conversation as plain text, with the to-dos, events and notes made from it.",
			objectSchema(map[string]any{"conversation_id": conversationID}, "conversation_id")},
		{"write_reply", needsWriteDrafts,
			"Drafts a reply to the newest email of a conversation. It waits in the conversation for the person to use, change or drop. It is never sent by this tool.",
			objectSchema(map[string]any{
				"conversation_id": conversationID,
				"text":            stringSchema("The reply, plain text, without the quoted email or a signature"),
			}, "conversation_id", "text")},
		{"write_email", needsWriteDrafts,
			"Writes a new email and opens it in Scritto for the person to check and send. It is never sent by this tool.",
			objectSchema(map[string]any{
				"to":      stringSchema("Addresses, separated by commas"),
				"cc":      stringSchema(""),
				"subject": stringSchema(""),
				"body":    stringSchema("Plain text"),
			}, "to", "subject", "body")},
		{"add_todo", needsMakeTodosAndNotes,
			"Adds a to-do, made from a conversation when given one.",
			objectSchema(map[string]any{
				"title":           stringSchema(""),
				"due_on":          stringSchema("A day as YYYY-MM-DD"),
				"conversation_id": conversationID,
			}, "title")},
		{"write_note", needsMakeTodosAndNotes,
			"Writes a note, about a conversation when given one. Lines starting with TODO: become to-dos.",
			objectSchema(map[string]any{
				"title":           stringSchema(""),
				"text":            stringSchema("Plain text, one paragraph per line"),
				"conversation_id": conversationID,
			}, "title", "text")},
		{"list_todos", needsReadTodosAndNotes,
			"Lists the open to-dos with when they are due.",
			objectSchema(map[string]any{})},
		{"read_note", needsReadTodosAndNotes,
			"Reads a note as plain text.",
			objectSchema(map[string]any{"note_id": stringSchema("From read_conversation")}, "note_id")},
		{"list_events", needsReadTodosAndNotes,
			"Lists the calendar's events from one day to another.",
			objectSchema(map[string]any{
				"from":  stringSchema("First day, YYYY-MM-DD"),
				"until": stringSchema("Last day, YYYY-MM-DD"),
			}, "from", "until")},
	}
}

// isAllowedForSomeAccount: the person allowed it for at least one account.
func isAllowedForSomeAccount(runner sqlRunner, needs mcpNeeds) (bool, error) {
	var permission AiPermission
	switch needs {
	case needsReadMail:
		permission = "read"
	case needsWriteDrafts:
		permission = "draft"
	case needsMakeTodosAndNotes:
		permission = "plan"
	default:
		return isSettingOn(runner, "ai_read_plans")
	}
	accountIDs, err := accountsThatAllow(runner, permission)
	return len(accountIDs) > 0, err
}

// keepMCPServerRunning listens while the person has the MCP server switched on.
func (scritto *Scritto) keepMCPServerRunning(ctx context.Context) {
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		if !scritto.mcpServerIsOn() {
			scritto.userChangeNumber.waitPast(ctx, seenUserChange)
			continue
		}
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", scritto.mcpPort))
		if err == nil {
			scritto.showMCPServerProblem("")
			scritto.serveMCPUntilSwitchedOff(ctx, listener)
			continue
		}
		scritto.showMCPServerProblem(fmt.Sprintf("Another app uses port %d, so Claude Code and Codex can't reach Scritto. Tries again every minute.", scritto.mcpPort))
		scritto.waitForUserChangeOr(ctx, seenUserChange, time.Minute)
	}
}

func (scritto *Scritto) showMCPServerProblem(problem string) {
	scritto.lock.Lock()
	isNew := scritto.mcpServerProblem != problem
	scritto.mcpServerProblem = problem
	scritto.lock.Unlock()
	if isNew {
		scritto.announceChange()
	}
}

func (scritto *Scritto) serveMCPUntilSwitchedOff(ctx context.Context, listener net.Listener) {
	since := scritto.now().Unix()
	scritto.lock.Lock()
	scritto.mcpListeningSince = &since
	scritto.lock.Unlock()
	scritto.writeMCPKeyFile()
	if scritto.connectsInstalledApps {
		go connectInstalledCLIs()
	}
	server := &http.Server{Handler: http.HandlerFunc(scritto.answerMCPRequest), ReadHeaderTimeout: 10 * time.Second}
	go server.Serve(listener)
	for ctx.Err() == nil && scritto.mcpServerIsOn() {
		scritto.userChangeNumber.waitPast(ctx, scritto.userChangeNumber.current())
	}
	server.Close()
	scritto.lock.Lock()
	scritto.mcpListeningSince = nil
	scritto.lock.Unlock()
	if scritto.mcpKeyFile != "" {
		removeFileQuietly(scritto.mcpKeyFile)
	}
}

func (scritto *Scritto) answerMCPRequest(writer http.ResponseWriter, request *http.Request) {
	// A web page in the browser could otherwise reach this server.
	origin := request.Header.Get("Origin")
	fromThisComputer := origin == "" || strings.HasPrefix(origin, "http://127.0.0.1") || strings.HasPrefix(origin, "http://localhost")
	if !fromThisComputer {
		writer.WriteHeader(http.StatusForbidden)
		return
	}
	if request.URL.Path != "/mcp" {
		writer.WriteHeader(http.StatusNotFound)
		return
	}
	if request.Method != http.MethodPost {
		writer.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	key, _, _ := readSettingText(scritto.screens, "mcp_key")
	if key == "" || subtle.ConstantTimeCompare([]byte(request.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
		writer.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, largestMCPRequest+1))
	if err != nil || len(body) > largestMCPRequest {
		writer.WriteHeader(http.StatusBadRequest)
		return
	}
	answer, sessionID, ok := scritto.answerMCPMessage(body, request.Header.Get("Mcp-Session-Id"))
	if !ok {
		writer.WriteHeader(http.StatusBadRequest)
		return
	}
	if answer == nil {
		writer.WriteHeader(http.StatusAccepted)
		return
	}
	if sessionID != "" {
		writer.Header().Set("Mcp-Session-Id", sessionID)
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Write(answer)
}

// answerMCPMessage gives nil for a notification, and ok false for a message that isn't JSON.
func (scritto *Scritto) answerMCPMessage(body []byte, sessionID string) (answer []byte, newSessionID string, ok bool) {
	var message map[string]any
	if json.Unmarshal(body, &message) != nil {
		return nil, "", false
	}
	id, hasID := message["id"]
	if !hasID {
		return nil, "", true
	}
	var result any
	switch jsonText(message["method"]) {
	case "initialize":
		clientName := jsonText(jsonAt(message, "params", "clientInfo", "name"))
		recordAppUsed(scritto.changes, clientName, scritto.now())
		scritto.announceChange()
		newSessionID = sessionIDFor(clientName)
		protocolVersion := jsonText(jsonAt(message, "params", "protocolVersion"))
		if protocolVersion == "" {
			protocolVersion = mcpProtocolVersion
		}
		result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "Scritto", "version": appVersion},
			"instructions":    "The person's mail, to-dos, notes and calendar in Scritto, as far as they allowed. Nothing you write is sent: it waits in Scritto for the person.",
		}
	case "ping":
		result = map[string]any{}
	case "tools/list":
		result = map[string]any{"tools": scritto.allowedTools()}
	case "tools/call":
		clientName := clientNameIn(sessionID)
		recordAppUsed(scritto.changes, clientName, scritto.now())
		params, _ := message["params"].(map[string]any)
		result = scritto.callTool(appLabel(clientName), params)
	default:
		answer, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id,
			"error": map[string]any{"code": -32601, "message": "Unknown method"}})
		return answer, "", true
	}
	answer, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	return answer, newSessionID, true
}

// sessionIDFor carries the app's own name, so every call says which app made it.
func sessionIDFor(clientName string) string {
	var name strings.Builder
	for _, character := range clientName {
		if character < 128 && (character == '-' || character >= '0' && character <= '9' ||
			character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z') {
			name.WriteRune(character)
		}
	}
	return name.String() + "." + newUlid()
}

func clientNameIn(sessionID string) string {
	if dot := strings.LastIndex(sessionID, "."); dot >= 0 {
		return sessionID[:dot]
	}
	return ""
}

func (scritto *Scritto) allowedTools() []map[string]any {
	tools := []map[string]any{}
	for _, tool := range mcpTools() {
		if allowed, err := isAllowedForSomeAccount(scritto.screens, tool.needs); err == nil && allowed {
			tools = append(tools, map[string]any{"name": tool.name, "description": tool.description, "inputSchema": tool.inputSchema})
		}
	}
	return tools
}

func (scritto *Scritto) callTool(appName string, params map[string]any) map[string]any {
	name := jsonText(params["name"])
	arguments, _ := params["arguments"].(map[string]any)
	var text string
	var err error
	known := false
	for _, tool := range mcpTools() {
		if tool.name != name {
			continue
		}
		known = true
		if allowed, _ := isAllowedForSomeAccount(scritto.screens, tool.needs); !allowed {
			err = errors.New("The person switched this off in Scritto.")
		} else {
			text, err = scritto.runTool(appName, name, arguments)
		}
	}
	if !known {
		err = fmt.Errorf("There is no tool called %s.", name)
	}
	if err != nil {
		text = err.Error()
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": err != nil}
}

func (scritto *Scritto) runTool(appName string, name string, arguments map[string]any) (string, error) {
	text := func(name string) string { return jsonText(arguments[name]) }
	var conversationID *string
	if id := text("conversation_id"); id != "" {
		conversationID = &id
	}
	defer scritto.announceChange()
	switch name {
	case "search_mail":
		limit := 20
		if number, isNumber := arguments["limit"].(float64); isNumber && number >= 0 {
			limit = int(number)
		}
		return scritto.searchMailForApp(text("query"), limit)
	case "read_conversation":
		return scritto.readConversationForApp(text("conversation_id"))
	case "write_reply":
		return scritto.writeReplyForApp(appName, text("conversation_id"), text("text"))
	case "write_email":
		return scritto.writeEmailForApp(text("to"), text("cc"), text("subject"), text("body"))
	case "add_todo":
		return scritto.addTodoForApp(appName, text("title"), text("due_on"), conversationID)
	case "write_note":
		return scritto.writeNoteForApp(appName, text("title"), text("text"), conversationID)
	case "list_todos":
		return scritto.listTodosForApp()
	case "read_note":
		return scritto.readNoteForApp(text("note_id"))
	case "list_events":
		return scritto.listEventsForApp(text("from"), text("until"))
	}
	return "", fmt.Errorf("There is no tool called %s.", name)
}

type conversationFacts struct {
	accountID        string
	subject          string
	newestMessageID  string
	newestSenderName string
}

// conversationAllowing fails unless the conversation's account allows permission.
func (scritto *Scritto) conversationAllowing(conversationID string, permission AiPermission) (conversationFacts, error) {
	var facts conversationFacts
	err := scritto.screens.QueryRow(`SELECT account_id, subject, id, sender_name FROM messages
         WHERE conversation_id = ?1 ORDER BY received_at DESC LIMIT 1`, conversationID).
		Scan(&facts.accountID, &facts.subject, &facts.newestMessageID, &facts.newestSenderName)
	if errors.Is(err, sql.ErrNoRows) {
		return facts, errors.New("There is no conversation with this id.")
	}
	if err != nil {
		return facts, err
	}
	allows, err := accountAllows(scritto.screens, facts.accountID, permission)
	if err != nil {
		return facts, err
	}
	if !allows {
		return facts, errors.New("The person switched this off in Scritto for this account.")
	}
	return facts, nil
}

func (scritto *Scritto) searchMailForApp(query string, limit int) (string, error) {
	accountIDs, err := accountsThatAllow(scritto.screens, "read")
	if err != nil {
		return "", err
	}
	var lines []string
	for _, accountID := range accountIDs {
		filters := InboxFilters{SearchText: query, AccountID: &accountID}
		results, err := scritto.ReadInboxScreen(filters, 0, min(max(limit, 1), 100))
		if err != nil {
			return "", err
		}
		for _, row := range results.Rows {
			lines = append(lines, fmt.Sprintf("conversation_id %s · %s · %s · %s · %s",
				row.ConversationID, row.TimeLabel, row.SenderNames, row.Subject, row.Preview))
		}
	}
	if len(lines) == 0 {
		return "Nothing found.", nil
	}
	return strings.Join(lines, "\n"), nil
}

func (scritto *Scritto) readConversationForApp(conversationID string) (string, error) {
	if _, err := scritto.conversationAllowing(conversationID, "read"); err != nil {
		return "", err
	}
	now := scritto.now()
	emails, err := queryAll(scritto.screens, func(rows *sql.Rows) (string, error) {
		var senderName, senderAddress, recipients, subject, bodyText string
		var receivedAt int64
		err := rows.Scan(&senderName, &senderAddress, &recipients, &receivedAt, &subject, &bodyText)
		return fmt.Sprintf("From: %s <%s>\nTo: %s\nDate: %s\nSubject: %s\n\n%s",
			senderName, senderAddress, recipients, fullTimeLabel(receivedAt, now), subject, bodyText), err
	}, `SELECT messages.sender_name, messages.sender_address, messages.recipients, messages.received_at,
                messages.subject, message_search.body_text
         FROM messages JOIN message_search ON message_search.message_id = messages.id
         WHERE messages.conversation_id = ?1 ORDER BY messages.received_at`, conversationID)
	if err != nil {
		return "", err
	}
	text := strings.Join(emails, "\n\n----------\n\n")
	readsPlans, err := isSettingOn(scritto.screens, "ai_read_plans")
	if err != nil {
		return "", err
	}
	if readsPlans {
		linked, err := readLinkedToConversation(scritto.screens, conversationID, now)
		if err != nil {
			return "", err
		}
		if len(linked) > 0 {
			text += "\n\n----------\n\nMade from this conversation:"
			for _, item := range linked {
				done := ""
				if item.IsDone {
					done = " (done)"
				}
				text += fmt.Sprintf("\n%s %s · %s%s · %s", item.Kind, item.ID, item.Title, done, item.Detail)
			}
		}
	}
	return text, nil
}

// writeReplyForApp replaces the reply the apps drafted before in the same conversation.
func (scritto *Scritto) writeReplyForApp(appName string, conversationID string, text string) (string, error) {
	facts, err := scritto.conversationAllowing(conversationID, "draft")
	if err != nil {
		return "", err
	}
	draftID, err := scritto.StartDraft(NewDraft{Type: "reply", MessageID: facts.newestMessageID})
	if err != nil {
		return "", err
	}
	if _, err := scritto.changes.Exec(`DELETE FROM drafts WHERE suggested_by != '' AND id != ?1 AND replying_to_message_id IN
             (SELECT id FROM messages WHERE conversation_id = ?2)`, draftID, conversationID); err != nil {
		return "", err
	}
	if _, err := scritto.changes.Exec("UPDATE drafts SET body = ?2 || body, suggested_by = ?3, suggested_text = ?2 WHERE id = ?1",
		draftID, strings.TrimSpace(text), appName); err != nil {
		return "", err
	}
	err = logActivity(scritto.changes, madeByAnApp{
		appName: appName, summary: "Drafted a reply to " + facts.newestSenderName, about: facts.subject,
		madeKind: "draft", madeID: draftID, conversationID: &conversationID,
	}, scritto.now())
	return "The reply waits in the conversation for the person to use. It has not been sent.", err
}

// writeEmailForApp writes from the first address of an account that allows drafts.
func (scritto *Scritto) writeEmailForApp(to string, cc string, subject string, body string) (string, error) {
	accountIDs, err := accountsThatAllow(scritto.screens, "draft")
	if err != nil {
		return "", err
	}
	if len(accountIDs) == 0 {
		return "", errors.New("The person switched this off in Scritto.")
	}
	var senderAddressID string
	if err := scritto.screens.QueryRow("SELECT id FROM sender_addresses WHERE account_id = ?1 ORDER BY id = account_id DESC LIMIT 1",
		accountIDs[0]).Scan(&senderAddressID); err != nil {
		return "", err
	}
	draftID, err := scritto.StartDraft(NewDraft{Type: "new"})
	if err != nil {
		return "", err
	}
	draft, err := scritto.ReadDraftScreen(draftID)
	if err != nil {
		return "", err
	}
	if draft == nil {
		return "", errors.New("The email couldn't be started.")
	}
	if err := scritto.SaveDraft(draftID, DraftChanges{
		SenderAddressID: senderAddressID, To: to, Cc: cc, Subject: subject, Body: body + draft.Body,
	}); err != nil {
		return "", err
	}
	scritto.showDraftToThePerson(draftID)
	return "The email is open in Scritto for the person to check and send. It has not been sent.", nil
}

func (scritto *Scritto) factsAllowingPlans(conversationID *string) (*conversationFacts, error) {
	if conversationID == nil {
		return nil, nil
	}
	facts, err := scritto.conversationAllowing(*conversationID, "plan")
	return &facts, err
}

func (scritto *Scritto) addTodoForApp(appName string, title string, dueOn string, conversationID *string) (string, error) {
	facts, err := scritto.factsAllowingPlans(conversationID)
	if err != nil {
		return "", err
	}
	newTodo := NewTodo{Typed: title}
	about := ""
	if facts != nil {
		newTodo.FromMessageID = &facts.newestMessageID
		about = facts.subject
	}
	if dueOn != "" {
		newTodo.DueOn = &dueOn
	}
	todoID, err := scritto.AddTodo(newTodo)
	if err != nil {
		return "", err
	}
	err = logActivity(scritto.changes, madeByAnApp{
		appName: appName, summary: "Added a to-do, " + title, about: about,
		madeKind: "todo", madeID: todoID, conversationID: conversationID,
	}, scritto.now())
	return "Added.", err
}

func (scritto *Scritto) writeNoteForApp(appName string, title string, text string, conversationID *string) (string, error) {
	facts, err := scritto.factsAllowingPlans(conversationID)
	if err != nil {
		return "", err
	}
	var fromMessageID *string
	about := ""
	if facts != nil {
		fromMessageID = &facts.newestMessageID
		about = facts.subject
	}
	noteID, err := writeNote(scritto.changes, fromMessageID, title, text, scritto.now())
	if err != nil {
		return "", err
	}
	err = logActivity(scritto.changes, madeByAnApp{
		appName: appName, summary: "Wrote a note, " + title, about: about,
		madeKind: "note", madeID: noteID, conversationID: conversationID,
	}, scritto.now())
	return fmt.Sprintf("Written, as note %s.", noteID), err
}

func (scritto *Scritto) listTodosForApp() (string, error) {
	screen, err := scritto.ReadTodoScreen(nil)
	if err != nil {
		return "", err
	}
	var lines []string
	for _, group := range screen.Groups {
		for _, row := range group.Rows {
			lines = append(lines, fmt.Sprintf("%s · %s · %s", group.Title, row.Title, row.DueLabel))
		}
	}
	if len(lines) == 0 {
		return "No open to-dos.", nil
	}
	return strings.Join(lines, "\n"), nil
}

func (scritto *Scritto) readNoteForApp(noteID string) (string, error) {
	var text string
	err := scritto.screens.QueryRow("SELECT text FROM notes WHERE id = ?1 AND deleted_at IS NULL", noteID).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("There is no note with this id.")
	}
	return text, err
}

func (scritto *Scritto) listEventsForApp(from string, until string) (string, error) {
	now := scritto.now()
	startOf := func(text string) (int64, error) {
		day, isDay := parseDate(text)
		if !isDay {
			return 0, fmt.Errorf("%s is not a day as YYYY-MM-DD.", text)
		}
		return dayStart(day, now.Location()), nil
	}
	fromSeconds, err := startOf(from)
	if err != nil {
		return "", err
	}
	untilSeconds, err := startOf(until)
	if err != nil {
		return "", err
	}
	occurrences, err := readOccurrences(scritto.screens, fromSeconds, untilSeconds+86_400, now)
	if err != nil {
		return "", err
	}
	if len(occurrences) == 0 {
		return "No events.", nil
	}
	lines := make([]string, 0, len(occurrences))
	for _, item := range occurrences {
		place := ""
		if item.location != "" {
			place = " · " + item.location
		}
		lines = append(lines, fmt.Sprintf("%s · %s%s", fullTimeLabel(item.startsAt, now), item.title, place))
	}
	return strings.Join(lines, "\n"), nil
}

func removeFileQuietly(path string) {
	_ = os.Remove(path)
}

// UseMCPPort is for tests: the MCP server listens on this port instead.
func (scritto *Scritto) UseMCPPort(port int) {
	scritto.mcpPort = port
}
