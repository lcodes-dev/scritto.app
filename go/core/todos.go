package core

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// todoColours are the colours lists and calendars can have, in the order new ones get them.
var todoColours = []string{"#2f6bff", "#16a34a", "#e08a00", "#8e4ec6", "#e5484d", "#0c8599"}

// noListColour is the grey of to-dos without a list.
const noListColour = "#9aa0aa"

type TodoScreen struct {
	Lists     []TodoList `json:"lists"`
	OpenCount int        `json:"openCount"`
	// Groups are open to-dos by when they are due: Overdue, Today, Tomorrow, This week, Later, No date.
	Groups []TodoGroup `json:"groups"`
	Done   []TodoRow   `json:"done"`
	// Waiting are sent emails waiting for a reply, with a reminder to follow up.
	Waiting    []NoReplyYet `json:"waiting"`
	DayChoices []DayChoice  `json:"dayChoices"`
	Colours    []string     `json:"colours"`
}

type TodoList struct {
	ListID    string `json:"listId"`
	Name      string `json:"name"`
	Colour    string `json:"colour"`
	OpenCount int    `json:"openCount"`
}

type TodoGroup struct {
	Title     string    `json:"title"`
	IsOverdue bool      `json:"isOverdue"`
	Rows      []TodoRow `json:"rows"`
}

type TodoRow struct {
	TodoID      string `json:"todoId"`
	Title       string `json:"title"`
	DueLabel    string `json:"dueLabel"`
	IsOverdue   bool   `json:"isOverdue"`
	RemindLabel string `json:"remindLabel"`
	// FromSender is who sent the email it was made from.
	FromSender string `json:"fromSender"`
	Colour     string `json:"colour"`
	IsDone     bool   `json:"isDone"`
	// Note is the note whose line it is.
	Note *NoteLink `json:"note"`
	// Imported is the item it was imported from.
	Imported *ImportedLink `json:"imported"`
}

type NoteLink struct {
	NoteID string `json:"noteId"`
	Title  string `json:"title"`
}

type ImportedLink struct {
	// Service is "github".
	Service string `json:"service"`
	// ServiceName is "GitHub".
	ServiceName string `json:"serviceName"`
	// Description is "GitHub issue · kiko-shop#231".
	Description string `json:"description"`
	// Label is "kiko-shop#231".
	Label string `json:"label"`
	// Address is where it opens in its own app.
	Address string `json:"address"`
}

// The note and imported item of a to-do: todoOrigin reads these columns.
const originColumns = "notes.id, notes.title, connections.service, todos.imported_label, todos.imported_address, todos.imported_kind"
const originJoins = `LEFT JOIN notes ON notes.id = todos.note_id
         LEFT JOIN connections ON connections.id = todos.connection_id`

type todoOrigin struct {
	noteID, noteTitle, service, importedLabel, importedAddress, importedKind sql.NullString
}

func (origin *todoOrigin) targets() []any {
	return []any{&origin.noteID, &origin.noteTitle, &origin.service, &origin.importedLabel, &origin.importedAddress, &origin.importedKind}
}

func (origin todoOrigin) links() (*NoteLink, *ImportedLink) {
	var note *NoteLink
	var imported *ImportedLink
	if origin.noteID.Valid {
		note = &NoteLink{NoteID: origin.noteID.String, Title: origin.noteTitle.String}
	}
	if origin.service.Valid {
		serviceName := origin.service.String
		if service, err := serviceWithID(serviceName); err == nil {
			serviceName = service.Name
		}
		imported = &ImportedLink{Service: origin.service.String, ServiceName: serviceName, Label: origin.importedLabel.String,
			Address:     origin.importedAddress.String,
			Description: importedDescription(origin.service.String, origin.importedKind.String, origin.importedLabel.String)}
	}
	return note, imported
}

type DayChoice struct {
	Name string `json:"name"`
	// Detail is "Thu".
	Detail string `json:"detail"`
	// Day is 2026-12-03.
	Day string `json:"day"`
}

type TodoDetail struct {
	TodoID        string       `json:"todoId"`
	Title         string       `json:"title"`
	Notes         string       `json:"notes"`
	DueOn         *string      `json:"dueOn"`
	DueLabel      string       `json:"dueLabel"`
	IsOverdue     bool         `json:"isOverdue"`
	RemindAt      *int64       `json:"remindAt"`
	RemindLabel   string       `json:"remindLabel"`
	RemindChoices []TimeChoice `json:"remindChoices"`
	ListID        *string      `json:"listId"`
	ListName      string       `json:"listName"`
	Colour        string       `json:"colour"`
	Steps         []TodoStep   `json:"steps"`
	StepsDone     int          `json:"stepsDone"`
	SourceEmail   *SourceEmail `json:"sourceEmail"`
	// BlockedTime is the event made with Block time.
	BlockedTime  *LinkedEvent  `json:"blockedTime"`
	IsDone       bool          `json:"isDone"`
	CreatedLabel string        `json:"createdLabel"`
	Note         *NoteLink     `json:"note"`
	Imported     *ImportedLink `json:"imported"`
}

type TimeChoice struct {
	Name string `json:"name"`
	// Detail is "09:00".
	Detail string `json:"detail"`
	At     int64  `json:"at"`
}

type TodoStep struct {
	StepID string `json:"stepId"`
	Title  string `json:"title"`
	IsDone bool   `json:"isDone"`
}

// SourceEmail is the email a to-do, event or reminder was made from.
type SourceEmail struct {
	ConversationID string `json:"conversationId"`
	MessageID      string `json:"messageId"`
	SenderName     string `json:"senderName"`
	Subject        string `json:"subject"`
	TimeLabel      string `json:"timeLabel"`
	Preview        string `json:"preview"`
}

type LinkedEvent struct {
	EventID string `json:"eventId"`
	// Label is "Fri 10:00".
	Label  string `json:"label"`
	Colour string `json:"colour"`
}

type TodoChanges struct {
	Title    string  `json:"title"`
	Notes    string  `json:"notes"`
	DueOn    *string `json:"dueOn"`
	RemindAt *int64  `json:"remindAt"`
	ListID   *string `json:"listId"`
}

// TypedTodo is what a typed to-do means, shown while typing: "Call Anna tomorrow #work".
type TypedTodo struct {
	Title     string  `json:"title"`
	DueOn     *string `json:"dueOn"`
	DueLabel  string  `json:"dueLabel"`
	ListName  string  `json:"listName"`
	ListIsNew bool    `json:"listIsNew"`
}

type NewTodo struct {
	Typed string `json:"typed"`
	// ListID is the list shown when it was typed, unless the typed words name one.
	ListID        *string `json:"listId"`
	FromMessageID *string `json:"fromMessageId"`
	DueOn         *string `json:"dueOn"`
}

// datedTodoRow is a to-do row with its due day, for grouping.
type datedTodoRow struct {
	row   TodoRow
	dueOn *Date
}

func readTodoScreen(runner sqlRunner, listID *string, now time.Time) (TodoScreen, error) {
	var screen TodoScreen
	today := dateOf(now)
	rows, err := readTodoRows(runner, listID, now)
	if err != nil {
		return screen, err
	}
	sunday := today.addDays(6 - mondayZeroOffset(today.weekday()))
	groupOf := func(dueOn *Date) string {
		switch {
		case dueOn == nil:
			return "No date"
		case dueOn.before(today):
			return "Overdue"
		case *dueOn == today:
			return "Today"
		case daysBetween(today, *dueOn) == 1:
			return "Tomorrow"
		case !sunday.before(*dueOn):
			return "This week"
		}
		return "Later"
	}
	groups := []TodoGroup{}
	for _, title := range []string{"Overdue", "Today", "Tomorrow", "This week", "Later", "No date"} {
		groups = append(groups, TodoGroup{Title: title, IsOverdue: title == "Overdue", Rows: []TodoRow{}})
	}
	screen.Done = []TodoRow{}
	for _, dated := range rows {
		if dated.row.IsDone {
			screen.Done = append(screen.Done, dated.row)
			continue
		}
		screen.OpenCount++
		title := groupOf(dated.dueOn)
		for index := range groups {
			if groups[index].Title == title {
				groups[index].Rows = append(groups[index].Rows, dated.row)
			}
		}
	}
	screen.Groups = keepRows(groups, func(group TodoGroup) bool { return len(group.Rows) > 0 })
	if screen.Lists, err = readTodoLists(runner); err != nil {
		return screen, err
	}
	if screen.Waiting, err = readNoReplyYet(runner, 1<<63-1, now); err != nil {
		return screen, err
	}
	screen.DayChoices = dayChoices(today)
	screen.Colours = append([]string{}, todoColours...)
	return screen, nil
}

// dayChoices are Today, Tomorrow and next Monday.
func dayChoices(today Date) []DayChoice {
	nextMonday := today.addDays(7 - mondayZeroOffset(today.weekday()))
	choices := []DayChoice{}
	for _, choice := range []struct {
		name string
		day  Date
	}{{"Today", today}, {"Tomorrow", today.addDays(1)}, {"Next week", nextMonday}} {
		choices = append(choices, DayChoice{Name: choice.name, Detail: choice.day.asTime().Format("Mon"), Day: choice.day.String()})
	}
	return choices
}

func readTodoLists(runner sqlRunner) ([]TodoList, error) {
	return queryAll(runner, func(rows *sql.Rows) (TodoList, error) {
		var list TodoList
		return list, rows.Scan(&list.ListID, &list.Name, &list.Colour, &list.OpenCount)
	}, `SELECT id, name, colour,
                (SELECT count(*) FROM todos WHERE list_id = todo_lists.id AND done_at IS NULL AND deleted_at IS NULL)
         FROM todo_lists ORDER BY created_at`)
}

func parseOptionalDate(text sql.NullString) *Date {
	if !text.Valid {
		return nil
	}
	day, isDate := parseDate(text.String)
	if !isDate {
		return nil
	}
	return &day
}

// readTodoRows are every to-do of the list (or of all lists), with its due day.
func readTodoRows(runner sqlRunner, listID *string, now time.Time) ([]datedTodoRow, error) {
	today := dateOf(now)
	return queryAll(runner, func(rows *sql.Rows) (datedTodoRow, error) {
		var row TodoRow
		var dueOnText, colour sql.NullString
		var remindAt sql.NullInt64
		var origin todoOrigin
		targets := append([]any{&row.TodoID, &row.Title, &dueOnText, &remindAt, &row.FromSender, &colour, &row.IsDone}, origin.targets()...)
		if err := rows.Scan(targets...); err != nil {
			return datedTodoRow{}, err
		}
		dueOn := parseOptionalDate(dueOnText)
		if dueOn != nil {
			row.DueLabel = dayLabel(*dueOn, today)
			row.IsOverdue = !row.IsDone && dueOn.before(today)
		}
		if remindAt.Valid {
			row.RemindLabel = remindLabel(remindAt.Int64, dueOn, now)
		}
		row.Colour = noListColour
		if colour.Valid {
			row.Colour = colour.String
		}
		row.Note, row.Imported = origin.links()
		return datedTodoRow{row: row, dueOn: dueOn}, nil
	}, fmt.Sprintf(`SELECT todos.id, todos.title, todos.due_on, todos.remind_at, coalesce(messages.sender_name, ''),
                todo_lists.colour, todos.done_at IS NOT NULL, %s
         FROM todos
         LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
         LEFT JOIN messages ON messages.id = todos.from_message_id
         %s
         WHERE todos.deleted_at IS NULL AND (?1 IS NULL OR todos.list_id = ?1)
         ORDER BY todos.done_at IS NOT NULL, coalesce(todos.due_on, '9999'), todos.done_at DESC, todos.created_at`,
		originColumns, originJoins), listID)
}

// remindLabel is "11:30" on the day it's due, "Fri 09:00" otherwise.
func remindLabel(remindAt int64, dueOn *Date, now time.Time) string {
	today := dateOf(now)
	moment := localTime(remindAt, now)
	day := dateOf(moment)
	if (dueOn != nil && *dueOn == day) || (dueOn == nil && day == today) {
		return moment.Format("15:04")
	}
	return dayLabel(day, today) + " " + moment.Format("15:04")
}

func readTodoDetail(runner sqlRunner, todoID string, now time.Time) (*TodoDetail, error) {
	today := dateOf(now)
	detail := TodoDetail{TodoID: todoID}
	var dueOnText, colour, fromMessageID sql.NullString
	var remindAt sql.NullInt64
	var createdAt int64
	var origin todoOrigin
	targets := append([]any{&detail.Title, &detail.Notes, &dueOnText, &remindAt, &detail.ListID, &detail.ListName,
		&colour, &fromMessageID, &detail.IsDone, &createdAt}, origin.targets()...)
	found, err := queryOptional(runner, fmt.Sprintf(`SELECT todos.title, todos.notes, todos.due_on, todos.remind_at, todos.list_id,
                        coalesce(todo_lists.name, ''), todo_lists.colour, todos.from_message_id,
                        todos.done_at IS NOT NULL, todos.created_at, %s
                 FROM todos LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
                 %s
                 WHERE todos.id = ?1 AND todos.deleted_at IS NULL`, originColumns, originJoins), []any{todoID}, targets...)
	if err != nil || !found {
		return nil, err
	}
	detail.Note, detail.Imported = origin.links()
	madeFrom := "Added"
	switch {
	case detail.Note != nil:
		madeFrom = "Made from a note"
	case detail.Imported != nil:
		madeFrom = "Imported from " + detail.Imported.ServiceName
	case fromMessageID.Valid:
		madeFrom = "Made from an email"
	}
	if madeFrom == "Added" {
		detail.CreatedLabel = "Added " + shortTimeLabel(createdAt, now)
	} else {
		detail.CreatedLabel = madeFrom + ", " + shortTimeLabel(createdAt, now)
	}
	detail.Colour = noListColour
	if colour.Valid {
		detail.Colour = colour.String
	}
	if dueOnText.Valid {
		detail.DueOn = &dueOnText.String
	}
	if remindAt.Valid {
		detail.RemindAt = &remindAt.Int64
	}

	dueOn := parseOptionalDate(dueOnText)
	reminderDay := today
	if dueOn != nil {
		detail.DueLabel = dayLabel(*dueOn, today)
		detail.IsOverdue = !detail.IsDone && dueOn.before(today)
		reminderDay = *dueOn
	}
	if remindAt.Valid {
		detail.RemindLabel = remindLabel(remindAt.Int64, dueOn, now)
	}
	detail.RemindChoices = remindChoices(reminderDay, now)

	detail.Steps, err = queryAll(runner, func(rows *sql.Rows) (TodoStep, error) {
		var step TodoStep
		return step, rows.Scan(&step.StepID, &step.Title, &step.IsDone)
	}, "SELECT id, title, is_done FROM todo_steps WHERE todo_id = ?1 ORDER BY position", todoID)
	if err != nil {
		return nil, err
	}
	for _, step := range detail.Steps {
		if step.IsDone {
			detail.StepsDone++
		}
	}
	if fromMessageID.Valid {
		if detail.SourceEmail, err = readSourceEmail(runner, fromMessageID.String, now); err != nil {
			return nil, err
		}
	}
	var blocked LinkedEvent
	var startsAt int64
	found, err = queryOptional(runner, `SELECT events.id, events.starts_at, calendars.colour FROM events
             JOIN calendars ON calendars.id = events.calendar_id
             WHERE events.todo_id = ?1 AND events.deleted_at IS NULL ORDER BY events.starts_at LIMIT 1`,
		[]any{todoID}, &blocked.EventID, &startsAt, &blocked.Colour)
	if err != nil {
		return nil, err
	}
	if found {
		start := localTime(startsAt, now)
		blocked.Label = dayLabel(dateOf(start), today) + " " + start.Format("15:04")
		detail.BlockedTime = &blocked
	}
	return &detail, nil
}

// remindChoices are the morning, afternoon and evening of day.
func remindChoices(day Date, now time.Time) []TimeChoice {
	choices := []TimeChoice{}
	for _, choice := range []struct {
		name string
		hour int
	}{{"Morning", 9}, {"Afternoon", 13}, {"Evening", 18}} {
		at := time.Date(day.Year, day.Month, day.Day, choice.hour, 0, 0, 0, now.Location())
		choices = append(choices, TimeChoice{Name: choice.name, Detail: at.Format("15:04"), At: at.Unix()})
	}
	return choices
}

func readSourceEmail(runner sqlRunner, messageID string, now time.Time) (*SourceEmail, error) {
	email := SourceEmail{MessageID: messageID}
	var subject string
	var receivedAt int64
	found, err := queryOptional(runner, "SELECT conversation_id, sender_name, subject, received_at, preview FROM messages WHERE id = ?1",
		[]any{messageID}, &email.ConversationID, &email.SenderName, &subject, &receivedAt, &email.Preview)
	if err != nil || !found {
		return nil, err
	}
	email.Subject = shownSubject(subject)
	email.TimeLabel = shortTimeLabel(receivedAt, now)
	return &email, nil
}

// addTodo adds the typed to-do; a list the words name that doesn't exist yet is made.
func addTodo(runner sqlRunner, newTodo NewTodo, now time.Time) (string, error) {
	typed, err := readTypedTodo(runner, newTodo.Typed, now)
	if err != nil {
		return "", err
	}
	listID := newTodo.ListID
	switch {
	case typed.ListName == "":
	case typed.ListIsNew:
		newListID, err := addTodoList(runner, typed.ListName, nil)
		if err != nil {
			return "", err
		}
		listID = &newListID
	default:
		if listID, err = listNamed(runner, typed.ListName); err != nil {
			return "", err
		}
	}
	dueOn := typed.DueOn
	if dueOn == nil {
		dueOn = newTodo.DueOn
	}
	todoID := newUlid()
	_, err = runner.Exec(`INSERT INTO todos (id, title, due_on, list_id, from_message_id, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6)`, todoID, typed.Title, dueOn, listID, newTodo.FromMessageID, now.Unix())
	return todoID, err
}

// readTypedTodo finds a day ("today", "tomorrow", "fri", "next week") and a "#list" in the words.
func readTypedTodo(runner sqlRunner, typed string, now time.Time) (TypedTodo, error) {
	today := dateOf(now)
	wordsWithoutDay, dueOn := takeTypedDay(typed, now)
	words := strings.Fields(wordsWithoutDay)

	var todo TypedTodo
	for position, word := range words {
		if len(word) <= 1 || !strings.HasPrefix(word, "#") {
			continue
		}
		typedName := word[1:]
		lists, err := readTodoLists(runner)
		if err != nil {
			return todo, err
		}
		todo.ListIsNew = true
		for _, list := range lists {
			if strings.HasPrefix(strings.ToLower(list.Name), strings.ToLower(typedName)) {
				todo.ListName = list.Name
				todo.ListIsNew = false
				break
			}
		}
		if todo.ListIsNew {
			first, size := utf8.DecodeRuneInString(typedName)
			todo.ListName = string(unicode.ToUpper(first)) + typedName[size:]
		}
		words = append(words[:position], words[position+1:]...)
		break
	}
	todo.Title = strings.Join(words, " ")
	if dueOn != nil {
		todo.DueLabel = dayLabel(*dueOn, today)
		day := dueOn.String()
		todo.DueOn = &day
	}
	return todo, nil
}

func listNamed(runner sqlRunner, name string) (*string, error) {
	var listID string
	found, err := queryOptional(runner, "SELECT id FROM todo_lists WHERE name = ?1", []any{name}, &listID)
	if err != nil || !found {
		return nil, err
	}
	return &listID, nil
}

// addTodoWithTime adds a reminder: a to-do with a time, due on that time's day.
func addTodoWithTime(runner sqlRunner, title string, remindAt int64, fromMessageID *string, now time.Time) (string, error) {
	todoID := newUlid()
	_, err := runner.Exec(`INSERT INTO todos (id, title, due_on, remind_at, from_message_id, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6)`,
		todoID, strings.TrimSpace(title), dateOf(localTime(remindAt, now)).String(), remindAt, fromMessageID, now.Unix())
	return todoID, err
}

// tickOffTodosForReply: replying ticks off the open to-dos made from the conversation the reply is in.
// The to-dos of a note's lines stay: the note's lines say when they are done.
// So do linked issues: they are done when they are closed in their own app.
func tickOffTodosForReply(runner sqlRunner, replyMessageID string, now time.Time) error {
	_, err := runner.Exec(`UPDATE todos SET done_at = ?2
         WHERE done_at IS NULL AND note_id IS NULL AND connection_id IS NULL AND from_message_id IN (
             SELECT id FROM messages WHERE conversation_id =
                 (SELECT conversation_id FROM messages WHERE id = ?1))`, replyMessageID, now.Unix())
	return err
}

// linkIssueToEmail ties an imported issue to an email, or unties it with nil. An issue is tied to one email at most.
func linkIssueToEmail(runner sqlRunner, todoID string, messageID *string) error {
	_, err := runner.Exec("UPDATE todos SET from_message_id = ?2 WHERE id = ?1 AND connection_id IS NOT NULL", todoID, messageID)
	return err
}

func saveTodo(runner sqlRunner, todoID string, changes TodoChanges) error {
	_, err := runner.Exec("UPDATE todos SET title = ?2, notes = ?3, due_on = ?4, remind_at = ?5, list_id = ?6 WHERE id = ?1",
		todoID, strings.TrimSpace(changes.Title), changes.Notes, changes.DueOn, changes.RemindAt, changes.ListID)
	return err
}

func addStep(runner sqlRunner, todoID string, title string) error {
	_, err := runner.Exec(`INSERT INTO todo_steps (id, todo_id, title, position)
         VALUES (?1, ?2, ?3, (SELECT coalesce(max(position), 0) + 1 FROM todo_steps WHERE todo_id = ?2))`,
		newUlid(), todoID, strings.TrimSpace(title))
	return err
}

func setStepDone(runner sqlRunner, stepID string, isDone bool) error {
	_, err := runner.Exec("UPDATE todo_steps SET is_done = ?2 WHERE id = ?1", stepID, isDone)
	return err
}

func removeStep(runner sqlRunner, stepID string) error {
	_, err := runner.Exec("DELETE FROM todo_steps WHERE id = ?1", stepID)
	return err
}

// unusedColour is the first colour no list (or calendar) has yet; once all are taken, they go round again.
func unusedColour(runner sqlRunner, table string) (string, error) {
	used, err := queryStrings(runner, "SELECT lower(colour) FROM "+table)
	if err != nil {
		return "", err
	}
	for _, colour := range todoColours {
		isUsed := false
		for _, usedColour := range used {
			isUsed = isUsed || strings.HasPrefix(usedColour, colour)
		}
		if !isUsed {
			return colour, nil
		}
	}
	return todoColours[len(used)%len(todoColours)], nil
}

// addTodoList adds a list with the next unused colour unless one is chosen. Returns its id.
func addTodoList(runner sqlRunner, name string, colour *string) (string, error) {
	chosen := ""
	if colour != nil {
		chosen = *colour
	} else {
		var err error
		if chosen, err = unusedColour(runner, "todo_lists"); err != nil {
			return "", err
		}
	}
	listID := newUlid()
	_, err := runner.Exec("INSERT INTO todo_lists (id, name, colour, created_at) VALUES (?1, ?2, ?3, unixepoch())",
		listID, strings.TrimSpace(name), chosen)
	return listID, err
}

// removeTodoList removes the list; its to-dos stay, without a list.
func removeTodoList(runner sqlRunner, listID string) error {
	_, err := runner.Exec("DELETE FROM todo_lists WHERE id = ?1", listID)
	return err
}
