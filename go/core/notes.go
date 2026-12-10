package core

// Notes are rich text documents from the editor (ProseMirror JSON). Their
// checklist items and "TODO:" lines are to-dos: saving a note adds, renames
// and removes them to match its lines, and a ticked box ticks its to-do. The
// to-do is where "done" is kept, so a note is shown with each box as its
// to-do is.

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"
)

type NotesScreen struct {
	// Groups are by when they last changed: Today, Yesterday, Earlier this week, then by month.
	Groups    []NoteGroup `json:"groups"`
	NoteCount int         `json:"noteCount"`
}

type NoteGroup struct {
	Title string    `json:"title"`
	Rows  []NoteRow `json:"rows"`
}

type NoteRow struct {
	NoteID string `json:"noteId"`
	Title  string `json:"title"`
	// Preview is the lines after the title.
	Preview string `json:"preview"`
	// EmailSender is who sent the email the note is about.
	EmailSender string `json:"emailSender"`
	// TodosLabel is "1/3" when it has to-dos.
	TodosLabel string `json:"todosLabel"`
	TimeLabel  string `json:"timeLabel"`
}

type NoteDetail struct {
	NoteID string `json:"noteId"`
	Title  string `json:"title"`
	// Document is the editor's document as JSON, each box ticked as its to-do is.
	Document string       `json:"document"`
	Email    *SourceEmail `json:"email"`
	// Events are made from the email the note is about.
	Events []LinkedItem `json:"events"`
	// CallHasEnded: the call it was started for is over, time to draft the follow-up.
	CallHasEnded bool   `json:"callHasEnded"`
	ChangedLabel string `json:"changedLabel"`
}

// todoLine is a to-do line of a note: a checklist item, or a line starting with "TODO:".
type todoLine struct {
	title string
	// isTicked is whether its box is ticked; nil for a "TODO:" line, which has no box.
	isTicked *bool
}

func readNotesScreen(runner sqlRunner, search string, now time.Time) (NotesScreen, error) {
	type datedNoteRow struct {
		groupTitle string
		row        NoteRow
	}
	rows, err := queryAll(runner, func(rows *sql.Rows) (datedNoteRow, error) {
		var row NoteRow
		var text string
		var updatedAt int64
		var todosDone, todos int
		if err := rows.Scan(&row.NoteID, &row.Title, &text, &row.EmailSender, &updatedAt, &todosDone, &todos); err != nil {
			return datedNoteRow{}, err
		}
		var previewLines []string
		for index, line := range textLines(text) {
			if index > 0 && strings.TrimSpace(line) != "" {
				previewLines = append(previewLines, line)
			}
		}
		row.Preview = strings.Join(previewLines, " · ")
		if todos > 0 {
			row.TodosLabel = fmt.Sprintf("%d/%d", todosDone, todos)
		}
		row.TimeLabel = shortTimeLabel(updatedAt, now)
		return datedNoteRow{groupTitle: daySectionLabel(updatedAt, now), row: row}, nil
	}, `SELECT notes.id, notes.title, notes.text, coalesce(messages.sender_name, ''), notes.updated_at,
                (SELECT count(*) FROM todos WHERE note_id = notes.id AND deleted_at IS NULL AND done_at IS NOT NULL),
                (SELECT count(*) FROM todos WHERE note_id = notes.id AND deleted_at IS NULL)
         FROM notes LEFT JOIN messages ON messages.id = notes.message_id
         WHERE notes.deleted_at IS NULL AND notes.text LIKE '%' || ?1 || '%'
         ORDER BY notes.updated_at DESC`, strings.TrimSpace(search))
	if err != nil {
		return NotesScreen{}, err
	}
	screen := NotesScreen{Groups: []NoteGroup{}, NoteCount: len(rows)}
	for _, dated := range rows {
		last := len(screen.Groups) - 1
		if last >= 0 && screen.Groups[last].Title == dated.groupTitle {
			screen.Groups[last].Rows = append(screen.Groups[last].Rows, dated.row)
		} else {
			screen.Groups = append(screen.Groups, NoteGroup{Title: dated.groupTitle, Rows: []NoteRow{dated.row}})
		}
	}
	return screen, nil
}

func readNoteDetail(runner sqlRunner, noteID string, now time.Time) (*NoteDetail, error) {
	detail := NoteDetail{NoteID: noteID}
	var documentText string
	var messageID sql.NullString
	var updatedAt int64
	found, err := queryOptional(runner,
		"SELECT document, title, message_id, updated_at FROM notes WHERE id = ?1 AND deleted_at IS NULL",
		[]any{noteID}, &documentText, &detail.Title, &messageID, &updatedAt)
	if err != nil || !found {
		return nil, err
	}
	todos, err := readNoteTodos(runner, noteID)
	if err != nil {
		return nil, err
	}
	document, err := decodeJSONKeepingNumbers(strings.NewReader(documentText))
	if err != nil {
		return nil, err
	}
	lineIndex := 0
	visitTodoLines(document, func(node map[string]any, line todoLine) {
		for _, todo := range todos {
			if todo.noteLine == lineIndex && line.isTicked != nil {
				attributes, _ := node["attrs"].(map[string]any)
				if attributes == nil {
					attributes = map[string]any{}
					node["attrs"] = attributes
				}
				attributes["checked"] = todo.isDone
				break
			}
		}
		lineIndex++
	})
	detail.Document = encodeJSON(document)
	if messageID.Valid {
		if detail.Email, err = readSourceEmail(runner, messageID.String, now); err != nil {
			return nil, err
		}
	}
	if detail.Events, err = readEventsOfTheNotesEmail(runner, noteID, now); err != nil {
		return nil, err
	}
	err = runner.QueryRow(`SELECT EXISTS (SELECT 1 FROM notes JOIN events ON events.id = notes.event_id
                            WHERE notes.id = ?1 AND events.ends_at <= ?2)`, noteID, now.Unix()).Scan(&detail.CallHasEnded)
	if err != nil {
		return nil, err
	}
	detail.ChangedLabel = shortTimeLabel(updatedAt, now)
	return &detail, nil
}

type noteTodo struct {
	noteLine int
	isDone   bool
}

// readNoteTodos are the note's to-dos in line order.
func readNoteTodos(runner sqlRunner, noteID string) ([]noteTodo, error) {
	return queryAll(runner, func(rows *sql.Rows) (noteTodo, error) {
		var todo noteTodo
		return todo, rows.Scan(&todo.noteLine, &todo.isDone)
	}, "SELECT note_line, done_at IS NOT NULL FROM todos WHERE note_id = ?1 AND deleted_at IS NULL ORDER BY note_line", noteID)
}

// startNote starts a note, about an email when given one: its subject is the title,
// and a passage of it the person picked is quoted under it.
func startNote(runner sqlRunner, fromMessageID *string, passage string, now time.Time) (string, error) {
	subject := ""
	if fromMessageID != nil {
		if err := runner.QueryRow("SELECT subject FROM messages WHERE id = ?1", *fromMessageID).Scan(&subject); err != nil {
			return "", err
		}
	}
	blocks := []any{textBlock("heading", map[string]any{"level": 1}, strings.TrimSpace(subject))}
	for _, paragraph := range strings.Split(passage, "\n\n") {
		if paragraph = strings.TrimSpace(paragraph); paragraph != "" {
			blocks = append(blocks, map[string]any{"type": "blockquote", "content": []any{textBlock("paragraph", nil, paragraph)}})
		}
	}
	blocks = append(blocks, textBlock("paragraph", nil, ""))
	return insertNote(runner, fromMessageID, blocks, now)
}

// startTitledNote starts a note with a title, from ⌘K.
func startTitledNote(runner sqlRunner, title string, now time.Time) (string, error) {
	blocks := []any{
		textBlock("heading", map[string]any{"level": 1}, strings.TrimSpace(title)),
		textBlock("paragraph", nil, ""),
	}
	return insertNote(runner, nil, blocks, now)
}

// startMeetingNote starts notes for a call, linked to its event and the email it came from: its title, then its
// agenda from the invite's notes, then a checklist to fill in. An earlier note for it is reused.
func startMeetingNote(runner sqlRunner, eventID string, now time.Time) (string, error) {
	var earlierNoteID string
	found, err := queryOptional(runner, "SELECT id FROM notes WHERE event_id = ?1 AND deleted_at IS NULL", []any{eventID}, &earlierNoteID)
	if err != nil || found {
		return earlierNoteID, err
	}
	var title, inviteNotes string
	var fromMessageID *string
	err = runner.QueryRow("SELECT title, notes, from_message_id FROM events WHERE id = ?1", eventID).Scan(&title, &inviteNotes, &fromMessageID)
	if err != nil {
		return "", err
	}
	blocks := []any{textBlock("heading", map[string]any{"level": 1}, strings.TrimSpace(title))}
	var agenda []string
	for _, line := range textLines(inviteNotes) {
		if line = strings.TrimSpace(line); line != "" {
			agenda = append(agenda, line)
		}
	}
	if len(agenda) > 0 {
		blocks = append(blocks, textBlock("heading", map[string]any{"level": 2}, "Agenda"))
		for _, line := range agenda {
			blocks = append(blocks, textBlock("paragraph", nil, line))
		}
	}
	blocks = append(blocks, textBlock("heading", map[string]any{"level": 2}, "To do"))
	blocks = append(blocks, map[string]any{
		"type": "taskList",
		"content": []any{map[string]any{
			"type":    "taskItem",
			"attrs":   map[string]any{"checked": false},
			"content": []any{textBlock("paragraph", nil, "")},
		}},
	})
	noteID, err := insertNote(runner, fromMessageID, blocks, now)
	if err != nil {
		return "", err
	}
	_, err = runner.Exec("UPDATE notes SET event_id = ?2 WHERE id = ?1", noteID, eventID)
	return noteID, err
}

// writeNote adds a note an AI app wrote: its title, then one paragraph per line of text.
func writeNote(runner sqlRunner, fromMessageID *string, title string, text string, now time.Time) (string, error) {
	blocks := []any{textBlock("heading", map[string]any{"level": 1}, strings.TrimSpace(title))}
	for _, line := range textLines(text) {
		blocks = append(blocks, textBlock("paragraph", nil, strings.TrimRightFunc(line, unicode.IsSpace)))
	}
	return insertNote(runner, fromMessageID, blocks, now)
}

func insertNote(runner sqlRunner, fromMessageID *string, blocks []any, now time.Time) (string, error) {
	noteID := newUlid()
	_, err := runner.Exec("INSERT INTO notes (id, document, message_id, created_at, updated_at) VALUES (?1, '{}', ?2, ?3, ?3)",
		noteID, fromMessageID, now.Unix())
	if err != nil {
		return "", err
	}
	return noteID, saveNote(runner, noteID, encodeJSON(map[string]any{"type": "doc", "content": blocks}), now)
}

func textBlock(kind string, attributes map[string]any, text string) map[string]any {
	block := map[string]any{"type": kind}
	if attributes != nil {
		block["attrs"] = attributes
	}
	if text != "" {
		block["content"] = []any{map[string]any{"type": "text", "text": text}}
	}
	return block
}

// saveNote keeps the document, and makes the note's to-dos match its to-do lines.
func saveNote(runner sqlRunner, noteID string, document string, now time.Time) error {
	parsed, err := decodeJSONKeepingNumbers(strings.NewReader(document))
	if err != nil {
		return err
	}
	lines := linesOfText(parsed)
	title := "New note"
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			title = strings.TrimSpace(line)
			break
		}
	}
	var todoLines []todoLine
	visitTodoLines(parsed, func(_ map[string]any, line todoLine) { todoLines = append(todoLines, line) })
	_, err = runner.Exec("UPDATE notes SET document = ?2, title = ?3, text = ?4, updated_at = ?5 WHERE id = ?1",
		noteID, document, title, strings.Join(lines, "\n"), now.Unix())
	if err != nil {
		return err
	}
	return makeTodosMatchLines(runner, noteID, todoLines, now)
}

// makeTodosMatchLines: each line keeps its to-do, first the to-do with the same title, then, for
// a line that changed, the next to-do no line kept, which it renames. To-dos
// left over lost their line and go; lines left over get a new to-do.
func makeTodosMatchLines(runner sqlRunner, noteID string, lines []todoLine, now time.Time) error {
	type existingTodo struct {
		todoID, title string
		isDone        bool
	}
	todos, err := queryAll(runner, func(rows *sql.Rows) (existingTodo, error) {
		var todo existingTodo
		return todo, rows.Scan(&todo.todoID, &todo.title, &todo.isDone)
	}, "SELECT id, title, done_at IS NOT NULL FROM todos WHERE note_id = ?1 ORDER BY note_line", noteID)
	if err != nil {
		return err
	}
	isKept := make([]bool, len(todos))
	todoOfLine := make([]int, len(lines))
	for lineIndex, line := range lines {
		todoOfLine[lineIndex] = -1
		for todoIndex, todo := range todos {
			if !isKept[todoIndex] && todo.title == line.title {
				isKept[todoIndex] = true
				todoOfLine[lineIndex] = todoIndex
				break
			}
		}
	}
	for lineIndex := range lines {
		if todoOfLine[lineIndex] != -1 {
			continue
		}
		for todoIndex := range todos {
			if !isKept[todoIndex] {
				isKept[todoIndex] = true
				todoOfLine[lineIndex] = todoIndex
				break
			}
		}
	}

	var messageID *string
	if err := runner.QueryRow("SELECT message_id FROM notes WHERE id = ?1", noteID).Scan(&messageID); err != nil {
		return err
	}
	for lineIndex, line := range lines {
		if todoIndex := todoOfLine[lineIndex]; todoIndex != -1 {
			todo := todos[todoIndex]
			if _, err := runner.Exec("UPDATE todos SET title = ?2, note_line = ?3 WHERE id = ?1", todo.todoID, line.title, lineIndex); err != nil {
				return err
			}
			if line.isTicked != nil && *line.isTicked != todo.isDone {
				var doneAt *int64
				if *line.isTicked {
					seconds := now.Unix()
					doneAt = &seconds
				}
				if _, err := runner.Exec("UPDATE todos SET done_at = ?2 WHERE id = ?1", todo.todoID, doneAt); err != nil {
					return err
				}
			}
			continue
		}
		var doneAt *int64
		if line.isTicked != nil && *line.isTicked {
			seconds := now.Unix()
			doneAt = &seconds
		}
		_, err := runner.Exec(`INSERT INTO todos (id, title, from_message_id, note_id, note_line, done_at, created_at)
                     VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7)`, newUlid(), line.title, messageID, noteID, lineIndex, doneAt, now.Unix())
		if err != nil {
			return err
		}
	}
	for todoIndex, todo := range todos {
		if !isKept[todoIndex] {
			if _, err := runner.Exec("DELETE FROM todos WHERE id = ?1", todo.todoID); err != nil {
				return err
			}
		}
	}
	return nil
}

// visitTodoLines calls visit with each to-do line and its node, in the order they come.
func visitTodoLines(node any, visit func(node map[string]any, line todoLine)) {
	object, isObject := node.(map[string]any)
	if !isObject {
		return
	}
	children := jsonList(object["content"])
	switch object["type"] {
	case "taskItem":
		title := ""
		if len(children) > 0 {
			title = textOfNode(children[0])
		}
		checked, _ := jsonAt(object, "attrs", "checked").(bool)
		if strings.TrimSpace(title) != "" {
			visit(object, todoLine{title: strings.TrimSpace(title), isTicked: &checked})
		}
		for index, child := range children {
			if index > 0 {
				visitTodoLines(child, visit)
			}
		}
	case "paragraph", "heading":
		text := strings.TrimSpace(textOfNode(object))
		if len(text) >= 5 && strings.EqualFold(text[:5], "todo:") && strings.TrimSpace(text[5:]) != "" {
			visit(object, todoLine{title: strings.TrimSpace(text[5:])})
		}
	default:
		for _, child := range children {
			visitTodoLines(child, visit)
		}
	}
}

func textOfNode(node any) string {
	switch jsonAt(node, "type") {
	case "text":
		text, _ := jsonAt(node, "text").(string)
		return text
	case "hardBreak":
		return " "
	}
	var text strings.Builder
	for _, child := range jsonList(jsonAt(node, "content")) {
		text.WriteString(textOfNode(child))
	}
	return text.String()
}

// linesOfText is the text of every paragraph, heading and item, one per line.
func linesOfText(node any) []string {
	switch jsonAt(node, "type") {
	case "paragraph", "heading", "codeBlock":
		return []string{textOfNode(node)}
	}
	var lines []string
	for _, child := range jsonList(jsonAt(node, "content")) {
		lines = append(lines, linesOfText(child)...)
	}
	return lines
}
