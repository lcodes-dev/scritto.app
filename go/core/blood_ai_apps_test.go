package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
)

// What Claude Code and Codex get from the made-up mailbox, and what they leave in it. The cases run in order on one mailbox.
func TestBloodAnswersAiApps(t *testing.T) {
	sampleMailbox(t)
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "scritto.sqlite"), must[[]byte](t)(os.ReadFile(sampleMailboxFile(t))), 0o600); err != nil {
		t.Fatal(err)
	}
	scritto := must[*Scritto](t)(OpenScritto(folder))
	now := thursdayMorning(t)
	scritto.PretendTheTimeIs(now)
	answers := newAnswers(9)

	change := func(sql string) {
		mustExec(t, scritto.changes, sql)
		answers.add([]string{"change", sql})
	}
	screen := func() {
		read := must[ClaudeCodeAndCodexScreen](t)(scritto.ReadClaudeCodeAndCodexScreen())
		for index := range read.Apps {
			read.Apps[index].SetupCommand = ""
		}
		answers.add([]string{"screen"}, screenText(t, read))
	}
	call := func(tool string, arguments map[string]any) {
		written := string(must[[]byte](t)(json.Marshal(arguments)))
		var read map[string]any
		if err := json.Unmarshal([]byte(written), &read); err != nil {
			t.Fatal(err)
		}
		result := scritto.callTool("Claude Code", map[string]any{"name": tool, "arguments": read})
		text := result["content"].([]any)[0].(map[string]any)["text"].(string)
		if tool == "write_note" && result["isError"] == false {
			text = text[:16]
		}
		answers.add([]string{"call", tool, written}, text, fmt.Sprint(result["isError"]))
	}
	tools := func() {
		answers.add([]string{"tools"}, string(must[[]byte](t)(json.Marshal(scritto.allowedTools()))))
	}
	saved := func(sql string) {
		answers.add([]string{"saved", sql}, strings.Join(must[[]string](t)(queryStrings(scritto.screens, sql)), "\n"))
	}
	permit := func(accountID string, permission AiPermission, isAllowed bool) {
		if err := scritto.SetAiPermission(accountID, permission, isAllowed); err != nil {
			t.Fatal(err)
		}
		answers.add([]string{"permit", accountID, string(permission), fmt.Sprint(isAllowed)})
	}
	same := func(isOn bool) {
		if err := scritto.SetSameAiPermissionsForEveryAccount(isOn); err != nil {
			t.Fatal(err)
		}
		answers.add([]string{"same", fmt.Sprint(isOn)})
	}

	saveEmail := func(file string, email string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(email), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	accounts := must[[]string](t)(queryStrings(scritto.screens, "SELECT id FROM accounts ORDER BY created_at"))
	conversations := must[[]string](t)(queryStrings(scritto.screens, "SELECT id FROM conversations ORDER BY id"))
	todo := must[[]string](t)(queryStrings(scritto.screens, "SELECT id FROM todos WHERE deleted_at IS NULL ORDER BY id LIMIT 1"))[0]
	notes := must[[]string](t)(queryStrings(scritto.screens, "SELECT id FROM notes ORDER BY id"))

	tools()
	screen()
	call("search_mail", map[string]any{"query": "the"})
	call("search_mail", map[string]any{"query": "a", "limit": 2})
	call("search_mail", map[string]any{"query": "nothing has this"})
	for _, id := range conversations {
		call("read_conversation", map[string]any{"conversation_id": id})
	}
	call("read_conversation", map[string]any{"conversation_id": "unknown"})
	call("list_todos", map[string]any{})
	call("send_everything", map[string]any{})
	change("INSERT OR REPLACE INTO settings (name, value) VALUES ('ai_read_plans', 'on'), ('mcp', 'on')")
	tools()
	for _, id := range conversations {
		call("read_conversation", map[string]any{"conversation_id": id})
	}
	call("list_todos", map[string]any{})
	for _, id := range append(notes, "unknown") {
		call("read_note", map[string]any{"note_id": id})
	}
	call("list_events", map[string]any{"from": "2026-11-20", "until": "2026-12-31"})
	call("list_events", map[string]any{"from": "2020-01-01", "until": "2020-01-02"})
	call("list_events", map[string]any{"from": "2026-11-20", "until": "soon"})

	call("add_todo", map[string]any{"title": "Buy paint"})
	permit(accounts[0], "plan", true)
	permit(accounts[0], "read", false)
	tools()
	saved("SELECT account_id || can_read || can_draft || can_plan FROM ai_permissions ORDER BY account_id")
	for _, id := range conversations[:12] {
		file := must[[]string](t)(queryStrings(scritto.screens, "SELECT raw_message_file FROM messages WHERE conversation_id = ?1 ORDER BY received_at DESC LIMIT 1", id))[0]
		email := "From: Anna Ferri <anna@example.com>\r\nTo: me@example.com\r\nSubject: Lunch " + id[20:] + "\r\nDate: Wed, 2 Dec 2026 10:00:00 +0100\r\n\r\nWill you come?\r\n"
		saveEmail(filepath.Join(folder, "messages", file), email)
		answers.add([]string{"email", file, email})
		call("add_todo", map[string]any{"title": "Ask about it", "conversation_id": id, "due_on": "2026-12-08"})
		call("write_note", map[string]any{"title": "About it", "text": "One\n\nTODO: two", "conversation_id": id})
		call("write_reply", map[string]any{"conversation_id": id, "text": "  Count me in! "})
	}
	call("add_todo", map[string]any{"title": "Buy paint tomorrow"})
	call("write_note", map[string]any{"title": "Paint", "text": "Blue\nTODO: buy it"})
	call("write_email", map[string]any{"to": "anna@example.com, Bo <bo@example.com>", "subject": "Paint", "body": "Which blue?"})
	same(true)
	permit(accounts[0], "draft", false)
	saved("SELECT account_id || can_read || can_draft || can_plan FROM ai_permissions ORDER BY account_id")
	call("write_email", map[string]any{"to": "anna@example.com", "subject": "Paint", "body": "Which blue?"})
	saved("SELECT app_name || '|' || summary || '|' || about || '|' || made_kind || '|' || coalesce(conversation_id, '') || '|' || happened_at FROM ai_activity ORDER BY made_kind, summary, about, conversation_id")
	saved("SELECT title || '|' || coalesce(due_on, '') || '|' || coalesce(from_message_id, '') FROM todos ORDER BY title, from_message_id, due_on")
	saved("SELECT title || '|' || text || '|' || coalesce(message_id, '') FROM notes ORDER BY title, message_id")
	saved("SELECT sender_address_id || '|' || to_addresses || '|' || subject || '|' || body || '|' || suggested_by || '|' || suggested_text || '|' || coalesce(replying_to_message_id, '') FROM drafts ORDER BY subject, body, replying_to_message_id")

	at := now.Unix()
	var rows []string
	for index, made := range [][3]string{{"todo", todo, "Added a to-do"}, {"todo", "gone", "Added another"}, {"note", notes[0], "Wrote a note"}, {"draft", "gone", "Drafted a reply"}} {
		for days := range 4 {
			moment := at - int64(time.Duration(days*days*3+index)*24*time.Hour/time.Second) - int64(index)
			rows = append(rows, fmt.Sprintf("('%d-%d', '%s', %d, '%s', '%s', '%s', '%s', %s, %s)", index, days, []string{"Claude Code", "Codex"}[days%2], moment,
				made[2], []string{"", "Re: Q4 budget"}[days/2], made[0], made[1], []string{"NULL", "'" + conversations[0] + "'"}[index%2], []string{"NULL", fmt.Sprint(at)}[days/3]))
		}
	}
	change("DELETE FROM ai_activity")
	change("INSERT INTO ai_activity (id, app_name, happened_at, summary, about, made_kind, made_id, conversation_id, undone_at) VALUES " + strings.Join(rows, ", "))
	change(fmt.Sprintf("INSERT INTO ai_apps (name, last_used_at) VALUES ('claude-code', %d), ('codex-mcp-client', %d)", at-60, at-86_400*3))
	screen()
	bloodanswers.Check(t, "core/ai_apps", answers.cases)
}
