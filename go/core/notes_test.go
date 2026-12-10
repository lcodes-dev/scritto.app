package core

import (
	"database/sql"
	"strings"
	"testing"
)

func checklistBlock(items ...todoLine) map[string]any {
	var content []any
	for _, item := range items {
		content = append(content, map[string]any{
			"type":    "taskItem",
			"attrs":   map[string]any{"checked": *item.isTicked},
			"content": []any{textBlock("paragraph", nil, item.title)},
		})
	}
	return map[string]any{"type": "taskList", "content": content}
}

func checklistItem(title string, isTicked bool) todoLine {
	return todoLine{title: title, isTicked: &isTicked}
}

func noteDocument(blocks ...any) string {
	return encodeJSON(map[string]any{"type": "doc", "content": blocks})
}

func paragraphBlock(text string) map[string]any {
	return textBlock("paragraph", nil, text)
}

func noteTodoTitles(t *testing.T, database *sql.DB) []string {
	t.Helper()
	titles, err := queryStrings(database, `SELECT title || CASE WHEN done_at IS NOT NULL THEN ' (done)' ELSE '' END
        FROM todos WHERE deleted_at IS NULL ORDER BY note_line`)
	if err != nil {
		t.Fatal(err)
	}
	return titles
}

func TestChecklistItemsAndTodoLinesBecomeTodosThatFollowTheirLines(t *testing.T) {
	database := newTestDatabase(t)
	now := zoned(t, "2026-12-03T09:00:00")
	noteID := must[string](t)(startNote(database, nil, "", now))
	first := noteDocument(
		paragraphBlock("Call with Kiko"),
		checklistBlock(checklistItem("Ask Paolo about the test window", false), checklistItem("Send the timeline", false)),
		paragraphBlock("TODO: confirm the launch date"),
		paragraphBlock("Not a todo: this line"),
	)
	if err := saveNote(database, noteID, first, now); err != nil {
		t.Fatal(err)
	}
	expectStrings(t, noteTodoTitles(t, database),
		"Ask Paolo about the test window", "Send the timeline", "confirm the launch date")
	todoIDs := must[[]string](t)(queryStrings(database, "SELECT id FROM todos ORDER BY note_line"))

	edited := noteDocument(
		paragraphBlock("Call with Kiko"),
		checklistBlock(checklistItem("Ask Paolo about the test window", true), checklistItem("Send the revised timeline", false)),
	)
	if err := saveNote(database, noteID, edited, now); err != nil {
		t.Fatal(err)
	}
	expectStrings(t, noteTodoTitles(t, database),
		"Ask Paolo about the test window (done)", "Send the revised timeline")
	keptIDs := must[[]string](t)(queryStrings(database, "SELECT id FROM todos ORDER BY note_line"))
	expectStrings(t, keptIDs, todoIDs[:2]...)
}

func TestATodoTickedInTodoShowsTickedInItsNote(t *testing.T) {
	database := newTestDatabase(t)
	now := zoned(t, "2026-12-03T09:00:00")
	noteID := must[string](t)(startNote(database, nil, "", now))
	note := noteDocument(paragraphBlock("Plans"), checklistBlock(checklistItem("Book the hall", false)))
	if err := saveNote(database, noteID, note, now); err != nil {
		t.Fatal(err)
	}
	mustExec(t, database, "UPDATE todos SET done_at = 1")

	detail := must[*NoteDetail](t)(readNoteDetail(database, noteID, now))
	expectEqual(t, strings.Contains(detail.Document, `"checked":true`), true)
	expectEqual(t, detail.Title, "Plans")
}
