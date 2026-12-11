package screens

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// addFromEmailPopover is + Add on an email: a to-do, an event, a reminder or a note, each starting
// with the email's subject and linked to it, or an imported issue to link.
func addFromEmailPopover(label string, messageID func() string, subject func() string, issuesToLink func() []core.LinkedItem, onNote func()) {
	making := ui.NewSignal("choice")
	isOpen := ui.NewSignal(false)
	close := func() { isOpen.Set(false) }
	ui.Watch(isOpen.Get, func(open bool, _ bool) {
		if !open {
			making.Set("choice")
			unmarkPickedPassage()
			return
		}
		selectionWhenAddOpened.Set(selectedInEmail.Peek())
		markPickedPassage()
	})
	trigger := popupTrigger(label, "add", quiet, isOpen, false)
	trigger.Style(s.When(func() bool { return selectedInEmail.Get().text != "" }, s.Of(s.Background(colors.primarySoft))))
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(300))
		ui.DynamicOn(making.Get, func(shownPart string) {
			switch shownPart {
			case "choice":
				if selected := selectionWhenAddOpened.Peek().text; selected != "" {
					ui.Row().Style(s.Gap(6), s.Padding(4, 8, 6, 8), s.Align(s.Start)).Children(func() {
						icon("quote", 13, colors.faint)
						ui.Text("“"+selected+"”").Style(textStyle(12.5, colors.mutedForeground), s.MaxLines(2), s.Grow(1), s.MinWidth(0))
					})
					popoverDivider()
				}
				popoverRow("To-do", "with a day", "", func() { making.Set("todo") })
				popoverRow("Event", "in the calendar", "", func() { making.Set("event") })
				popoverRow("Reminder", "at a time", "", func() { making.Set("reminder") })
				popoverRow("Note", "quotes what you selected", "", func() {
					onNote()
					close()
				})
				if len(issuesToLink()) > 0 {
					popoverDivider()
					popoverRow("Link an issue", "from your connections", "", func() { making.Set("issue") })
				}
			case "issue":
				issuePicker(issuesToLink(), func(todoID string) {
					if err := store.scritto.LinkIssueToEmail(todoID, messageID()); err != nil {
						store.showConfirmation(err.Error())
					}
					close()
				})
			case "todo":
				todoForm(messageID(), subject(), close)
			case "event":
				eventForm(messageID(), subject(), close)
			case "reminder":
				typedTimeChoices("Type when to remind you", func(choice core.LaterChoice) {
					id := messageID()
					todoID, err := store.scritto.AddTodoWithTime(subject(), choice.Until, &id)
					if err != nil {
						store.showConfirmation(err.Error())
					}
					linkPickedPassageTo("todo", todoID)
					close()
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func titleInput(value *ui.Signal[string], label string, placeholder string, onSubmit func()) {
	input := ui.TextInput(value).Placeholder(placeholder)
	if onSubmit != nil {
		input.OnSubmit(onSubmit)
	}
	input.Label(label).AutoFocus().Style(s.MarginBottom(4), s.Height(32), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(0, 8), s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
}

func todoForm(messageID string, subject string, onDone func()) {
	title := ui.NewSignal(subject)
	add := func(dueOn *string) {
		todoID, err := store.scritto.AddTodo(core.NewTodo{Typed: title.Peek(), FromMessageID: &messageID, DueOn: dueOn})
		if err != nil {
			store.showConfirmation(err.Error())
		}
		linkPickedPassageTo("todo", todoID)
		onDone()
	}
	titleInput(title, "To-do title", "", func() { add(nil) })
	todos, _ := store.scritto.ReadTodoScreen(nil)
	for _, choice := range todos.DayChoices {
		popoverRow(choice.Name, choice.Detail, "", func() { add(&choice.Day) })
	}
	popoverDivider()
	popoverRow("No date", "", "", func() { add(nil) })
}

func issuePicker(issues []core.LinkedItem, onPick func(todoID string)) {
	typed := ui.NewSignal("")
	matching := func() []core.LinkedItem {
		words := strings.ToLower(strings.TrimSpace(typed.Get()))
		found := []core.LinkedItem{}
		for _, issue := range issues {
			if strings.Contains(strings.ToLower(issue.Title+" "+issue.Detail), words) && len(found) < 8 {
				found = append(found, issue)
			}
		}
		return found
	}
	titleInput(typed, "Find an issue", "Find an issue", func() {
		if found := matching(); len(found) > 0 {
			onPick(found[0].ID)
		}
	})
	ui.For(matching, func(issue core.LinkedItem) string { return issue.ID }, func(issue core.LinkedItem) {
		popoverRow(issue.Title, issue.Detail, "", func() { onPick(issue.ID) })
	})
	ui.Show(func() bool { return len(matching()) == 0 }, func() {
		ui.Text("No open issue matches").Style(textStyle(13, colors.mutedForeground), s.Padding(6, 8))
	})
}

func eventForm(messageID string, subject string, onDone func()) {
	title := ui.NewSignal(subject)
	now := ui.Current().Now()
	pickedDay := ui.NewSignal(time.Time{})
	calendarDay := ui.NewSignal(now)
	pickedTime := ui.NewSignal(time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location()))
	ui.Effect(func() {
		day := calendarDay.Get()
		if day != now {
			pickedDay.Set(day)
		}
	})
	add := func() {
		day := pickedDay.Peek()
		if day.IsZero() {
			return
		}
		onDone()
		eventID, err := store.scritto.AddEvent(core.NewEvent{Title: title.Peek(), Day: day.Format("2006-01-02"),
			Starts: pickedTime.Peek().Format("15:04"), FromMessageID: &messageID})
		if err != nil {
			store.showConfirmation(err.Error())
		}
		linkPickedPassageTo("event", eventID)
	}
	titleInput(title, "Event title", "", nil)
	ui.Calendar(calendarDay).Label("Pick a day")
	ui.Row().Style(s.Gap(8), s.Padding(4, 4, 0, 4)).Children(func() {
		ui.Text("At").Style(textStyle(13, colors.mutedForeground))
		ui.TimeInput(pickedTime).Label("Starts at")
		ui.Spacer()
		ui.Show(func() bool { return !pickedDay.Get().IsZero() }, func() {
			button("Add event", add, buttonOptions{look: confirm})
		})
	})
}
