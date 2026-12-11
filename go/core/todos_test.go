package core

import (
	"database/sql"
	"testing"
)

func addTypedTodo(t *testing.T, database *sql.DB, typed string) string {
	t.Helper()
	return must[string](t)(addTodo(database, NewTodo{Typed: typed}, thursdayMorning(t)))
}

func TestTypedDaysAndListsAreTakenOutOfTheTitle(t *testing.T) {
	database := newTestDatabase(t)
	must[string](t)(addTodoList(database, "Work", nil))
	typed := func(words string) TypedTodo {
		return must[TypedTodo](t)(readTypedTodo(database, words, thursdayMorning(t)))
	}
	dueOn := func(todo TypedTodo) string {
		if todo.DueOn == nil {
			return ""
		}
		return *todo.DueOn
	}

	call := typed("Call Anna tomorrow #wo")
	expectEqual(t, call.Title, "Call Anna")
	expectEqual(t, dueOn(call), "2026-12-04")
	expectEqual(t, call.ListName, "Work")
	expectEqual(t, call.ListIsNew, false)

	rope := typed("Buy a rope saturday #climbing")
	expectEqual(t, rope.Title, "Buy a rope")
	expectEqual(t, rope.DueLabel, "Sat")
	expectEqual(t, rope.ListName, "Climbing")
	expectEqual(t, rope.ListIsNew, true)

	expectEqual(t, dueOn(typed("Plan the trip next week")), "2026-12-07")
	expectEqual(t, dueOn(typed("Thursday notes")), "2026-12-10")
	expectEqual(t, dueOn(typed("Read the manual")), "")
}

func TestOpenTodosAreGroupedByWhenTheyAreDue(t *testing.T) {
	database := newTestDatabase(t)
	addTypedTodo(t, database, "Renew the domain today")
	addTypedTodo(t, database, "Send the invoices tomorrow")
	addTypedTodo(t, database, "Book the hotel")
	estimate := addTypedTodo(t, database, "Estimate the B2B area next week")
	mustExec(t, database, "UPDATE todos SET due_on = '2026-12-01' WHERE title = 'Book the hotel'")
	mustExec(t, database, "UPDATE todos SET done_at = 1 WHERE id = ?1", estimate)

	screen := must[TodoScreen](t)(readTodoScreen(database, nil, thursdayMorning(t)))
	var groups []string
	for _, group := range screen.Groups {
		for _, row := range group.Rows {
			groups = append(groups, group.Title+": "+row.Title)
		}
	}
	expectStrings(t, groups, "Overdue: Book the hotel", "Today: Renew the domain", "Tomorrow: Send the invoices")
	expectEqual(t, screen.OpenCount, 3)
	expectEqual(t, screen.Done[0].Title, "Estimate the B2B area")
}

func TestATodoShowsItsStepsListAndReminder(t *testing.T) {
	database := newTestDatabase(t)
	todoID := addTypedTodo(t, database, "Send the invoices tomorrow #studio")
	if err := addStep(database, todoID, "Download the Hetzner invoice"); err != nil {
		t.Fatal(err)
	}
	if err := addStep(database, todoID, "Zip and send"); err != nil {
		t.Fatal(err)
	}
	detail := must[*TodoDetail](t)(readTodoDetail(database, todoID, thursdayMorning(t)))
	if err := setStepDone(database, detail.Steps[0].StepID, true); err != nil {
		t.Fatal(err)
	}
	morning := detail.RemindChoices[0].At
	err := saveTodo(database, todoID, TodoChanges{
		Title:    "Send the November invoices",
		Notes:    "Figma is missing",
		DueOn:    detail.DueOn,
		RemindAt: &morning,
		ListID:   detail.ListID,
	})
	if err != nil {
		t.Fatal(err)
	}

	detail = must[*TodoDetail](t)(readTodoDetail(database, todoID, thursdayMorning(t)))
	expectEqual(t, detail.Title, "Send the November invoices")
	expectEqual(t, detail.ListName, "Studio")
	expectEqual(t, detail.DueLabel, "Tomorrow")
	expectEqual(t, detail.RemindLabel, "09:00")
	expectEqual(t, detail.StepsDone, 1)
}
