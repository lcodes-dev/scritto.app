package screens

// The to-do panel: one linear column with the title, when it is due, its list, notes, steps and
// what it is linked to.

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func saveTodo(todoID string, changes core.TodoChanges) {
	reportProblem(store.scritto.SaveTodo(todoID, changes))
	readTodoScreen()
	readTodoDetail(todoID)
}

// todoPanel is one to-do, top to bottom: title, chips (when, list, Block time), notes, steps, a quiet
// line for each thing it is tied to, and once done, an offer to tell the email's sender. Typing is saved once it pauses, other changes at once.
func todoPanel() {
	todo := func() core.TodoDetail {
		if shown := shownTodo.Get(); shown != nil {
			return *shown
		}
		return core.TodoDetail{}
	}
	first := ui.Untrack(todo)
	todoID := first.TodoID
	title := ui.NewSignal(first.Title)
	notes := ui.NewSignal(first.Notes)
	changes := func() core.TodoChanges {
		current := shownTodo.Peek()
		return core.TodoChanges{Title: title.Peek(), Notes: notes.Peek(), DueOn: current.DueOn, RemindAt: current.RemindAt, ListID: current.ListID}
	}
	var typed core.TodoChanges
	saveTypedSoon, saveTypedNow := saveAfterTypingPauses(func() {
		reportProblem(store.scritto.SaveTodo(todoID, typed))
		readTodoScreen()
	})
	saveText := func() {
		typed = changes()
		saveTypedSoon()
	}
	change := func(edit func(*core.TodoChanges)) {
		saveTypedNow()
		changed := changes()
		edit(&changed)
		saveTodo(todoID, changed)
	}
	ui.Column().Style(s.Grow(1), s.Gap(14), s.Padding(18, 20, 20, 20)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(10)).Children(func() {
			ui.Box().Style(s.PaddingTop(6)).Children(func() {
				ui.Dynamic(func() {
					doneCheck(todo().IsDone, todo().Colour, title.Peek(), func(isDone bool) { markTodo(todoID, isDone) }, 22)
				})
			})
			ui.TextAreaBase(title).Lines(1, 6).TextRanges(func() []ui.TextRange { return addressRanges(title.Get()) }).OnChange(saveText).Label("Title").Style(s.Grow(1), s.Radius(6), s.Padding(2, 4), heading(nil, 22),
				s.Dynamic(func() s.Attr { return s.FontSize(titleSize(title.Get(), 22)) }), s.LineHeight(1.25), s.Hover(s.Background(colors.hover)), s.Focused(s.Background(colors.background)))
			button("Close", closeTodo, buttonOptions{icon: "close", look: quiet, hideLabel: true})
		})
		ui.Row().Style(s.MarginLeft(32), s.Wrap(true), s.Gap(6)).Children(func() {
			ui.Dynamic(func() { whenChip(todo(), change) })
			ui.Dynamic(func() { todoListChip(todo(), change) })
			ui.Dynamic(func() {
				if event := todo().BlockedTime; event != nil {
					chipButton(event.Label, "", event.Colour, chipSet, func() { showEvent(event.EventID) })
					return
				}
				chipButton("Block time", "later", "", chipUnset, func() {
					_, err := store.scritto.BlockTimeForTodo(todoID)
					reportProblem(err)
					readTodoDetail(todoID)
				}).Tooltip("Puts an hour for it in the calendar")
			})
		})
		ui.TextAreaBase(notes).Lines(2, 20).OnChange(saveText).Placeholder("Add notes").Label("To-do notes").Style(s.MarginLeft(32), s.MinHeight(44), s.Radius(8),
			s.Padding(6, 8), s.FontSize(14), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint),
			s.Hover(s.Background(colors.hover)), s.Focused(s.Background(colors.background)))
		ui.Box().Style(s.MarginLeft(32)).Children(func() { todoSteps(todo) })
		ui.Column().Style(s.MarginLeft(32), s.Gap(4)).Children(func() {
			ui.Dynamic(func() { todoLinks(todo()) })
		})
		ui.Dynamic(func() {
			if shown := todo(); shown.IsDone && shown.Imported == nil && shown.SourceEmail != nil {
				letThemKnow(*shown.SourceEmail)
			}
		})
		ui.Spacer()
		ui.Row().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.PaddingTop(10)).Children(func() {
			ui.Text(func() string {
				if todo().IsDone {
					return "Done"
				}
				return todo().CreatedLabel
			}).Style(textStyle(12, colors.mutedForeground), s.Grow(1))
			button("Delete", func() { store.perform(core.UserAction{Type: "deleteTodo", TodoID: todoID}) }, buttonOptions{icon: "trash", look: danger})
		})
	})
}

// whenChip is one chip for the day and the reminder: "Today · 11:30".
func whenChip(todo core.TodoDetail, change func(func(*core.TodoChanges))) {
	isOpen := ui.NewSignal(false)
	choose := func(edit func(*core.TodoChanges)) {
		isOpen.Set(false)
		change(edit)
	}
	parts := []string{}
	for _, part := range []string{todo.DueLabel, todo.RemindLabel} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	label := strings.Join(parts, " · ")
	look := chipUnset
	switch {
	case todo.IsOverdue:
		look = chipOverdue
	case todo.DueLabel == "Today":
		look = chipToday
	case label != "":
		look = chipSet
	}
	if label == "" {
		label = "Add a day"
	}
	iconName := "calendar"
	if todo.RemindAt != nil {
		iconName = "bell"
	}
	trigger := ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(chipBox(look)).Children(func() {
		chipContent(label, iconName, "", look)
	})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(300))
		for _, choice := range todoScreen.Peek().DayChoices {
			popoverRow(choice.Name, choice.Detail, "", func() { choose(func(c *core.TodoChanges) { c.DueOn = &choice.Day }) })
		}
		now := ui.Current().Now()
		calendarDay := ui.NewSignal(now)
		ui.Effect(func() {
			if day := calendarDay.Get(); day != now {
				dueOn := day.Format("2006-01-02")
				ui.Untrack(func() bool { choose(func(c *core.TodoChanges) { c.DueOn = &dueOn }); return true })
			}
		})
		ui.Calendar(calendarDay).Label("Pick a day")
		popoverDivider()
		ui.Text("Remind me").Style(textStyle(12, colors.faint), s.FontWeight(s.Semibold), s.Padding(4, 8, 2, 8))
		for _, choice := range todo.RemindChoices {
			popoverRow(choice.Name, choice.Detail, "", func() { choose(func(c *core.TodoChanges) { c.RemindAt = &choice.At }) })
		}
		pickedDayAndTime("Time of the reminder", func(choice core.LaterChoice) {
			choose(func(c *core.TodoChanges) { c.RemindAt = &choice.Until })
		})
		if todo.DueOn != nil || todo.RemindAt != nil {
			popoverDivider()
			popoverRow("No date or reminder", "", "", func() { choose(func(c *core.TodoChanges) { c.DueOn, c.RemindAt = nil, nil }) })
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func todoListChip(todo core.TodoDetail, change func(func(*core.TodoChanges))) {
	isOpen := ui.NewSignal(false)
	newName := ui.NewSignal("")
	choose := func(listID *string) {
		isOpen.Set(false)
		change(func(c *core.TodoChanges) { c.ListID = listID })
	}
	label, iconName, dotColour, look := "No list", "list", "", chipUnset
	if todo.ListID != nil {
		label, iconName, dotColour, look = todo.ListName, "", todo.Colour, chipSet
	}
	trigger := ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(chipBox(look)).Children(func() {
		chipContent(label, iconName, dotColour, look)
	})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(280))
		popoverRow("No list", "", "", func() { choose(nil) })
		for _, list := range todoScreen.Peek().Lists {
			popoverRow(list.Name, "", list.Colour, func() { choose(&list.ListID) })
		}
		newListInput(newName, "New list", func() {
			if strings.TrimSpace(newName.Peek()) == "" {
				return
			}
			listID := addTodoList(newName.Peek())
			newName.Set("")
			choose(&listID)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// todoLinks are where it came from and what it is tied to, a quiet line each: a press opens it.
func todoLinks(todo core.TodoDetail) {
	if todo.Note != nil {
		note := *todo.Note
		linkLine("note", "From note", note.Title, "", func() { store.openLinked(func() { showNote(note.NoteID) }) }, nil)
	}
	if todo.SourceEmail != nil {
		email := *todo.SourceEmail
		var unlink func()
		if todo.Imported != nil {
			unlink = func() {
				reportProblem(store.scritto.UnlinkIssueFromEmail(todo.TodoID))
				readTodoDetail(todo.TodoID)
			}
		}
		linkLine("mail", "Mail", email.SenderName, email.Subject+" · "+email.TimeLabel,
			func() { store.openLinked(func() { store.showConversation(email.ConversationID) }) }, unlink)
	}
	if todo.BlockedTime != nil {
		event := *todo.BlockedTime
		linkLine("calendar", "Event", event.Label, "", func() { store.openLinked(func() { showEvent(event.EventID) }) }, nil)
	}
	if todo.Imported != nil {
		imported := *todo.Imported
		linkLine("link", imported.ServiceName, imported.Description, "", func() { ui.Current().OpenURL(imported.Address) }, nil)
	}
}

func linkLine(iconName string, kind string, title string, detail string, onOpen func(), onUnlink func()) {
	ui.Row().Group().Style(s.Gap(8)).Children(func() {
		icon(iconName, 13, colors.faint)
		ui.Text(kind).Style(textStyle(12.5, colors.mutedForeground))
		ui.ButtonBase().Label(kind+" "+title).OnClick(onOpen).Style(s.Direction(s.Horizontal), s.MinWidth(0), s.Shrink(1), s.Gap(6)).Children(func() {
			ui.Text(title).Style(textStyle(12.5, colors.primary))
			if detail != "" {
				ui.Text("· "+detail).Style(textStyle(12.5, colors.mutedForeground), s.SingleLine(true), s.Shrink(1))
			}
		})
		if onUnlink != nil {
			ui.Box().Style(s.Opacity(0), s.GroupHover(s.Opacity(1))).Children(func() {
				button("Unlink from this email", onUnlink, buttonOptions{icon: "close", look: quiet, hideLabel: true})
			})
		}
	})
}

// letThemKnow: once a to-do made from an email is done, reply to say so, or have a reply drafted.
func letThemKnow(email core.SourceEmail) {
	firstName := strings.Split(email.SenderName, " ")[0]
	ui.Column().Style(s.MarginLeft(32), s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(14)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(10)).Children(func() {
			avatar(email.SenderName, 26, "")
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text("Let "+firstName+" know it's done?").Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium))
				ui.Text(email.Subject + " · " + email.TimeLabel).Style(textStyle(12.5, colors.mutedForeground))
			})
		})
		ui.Row().Style(s.MarginLeft(36), s.Gap(6)).Children(func() {
			button("Reply", func() { writeEmail(core.NewDraft{Type: "reply", MessageID: email.MessageID}) }, buttonOptions{look: primary})
			button("Draft reply", func() {
				store.showConversation(email.ConversationID)
				draftReplyWithAiApp(email.ConversationID)
			}, buttonOptions{icon: "sparkle", hint: "Claude Code or Codex writes a draft for you to check"})
		})
	})
}

func todoSteps(todo func() core.TodoDetail) {
	newStep := ui.NewSignal("")
	todoID := todo().TodoID
	add := func() {
		if strings.TrimSpace(newStep.Peek()) == "" {
			return
		}
		reportProblem(store.scritto.AddTodoStep(todoID, newStep.Peek()))
		newStep.Set("")
		readTodoDetail(todoID)
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Show(func() bool { return len(todo().Steps) > 0 }, func() {
			ui.Row().Style(s.Padding(0, 2)).Children(func() {
				ui.Text("Steps").Style(textStyle(12, colors.faint), s.FontWeight(s.Semibold), s.Grow(1))
				ui.Text(func() string { return itoa(todo().StepsDone) + "/" + itoa(len(todo().Steps)) }).Style(textStyle(12, colors.faint))
			})
		})
		ui.For(func() []core.TodoStep { return todo().Steps }, wholeKey[core.TodoStep], func(step core.TodoStep) {
			ui.Row().Group().Style(s.Height(32), s.Gap(10), s.Radius(6), s.Padding(0, 2), s.Hover(s.Background(colors.hover))).Children(func() {
				doneCheck(step.IsDone, todo().Colour, step.Title, func(isDone bool) {
					reportProblem(store.scritto.SetTodoStepDone(step.StepID, isDone))
					readTodoDetail(todoID)
				}, 15)
				titleStyle := s.TextColor(colors.foreground)
				if step.IsDone {
					titleStyle = s.Of(s.TextColor(colors.faint), s.Strikethrough(true))
				}
				ui.Text(step.Title).Style(s.FontSize(13.5), titleStyle, s.Grow(1))
				ui.ButtonBase().Label("Remove the step "+step.Title).OnClick(func() {
					reportProblem(store.scritto.RemoveTodoStep(step.StepID))
					readTodoDetail(todoID)
				}).Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Opacity(0),
					s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1))).Children(func() { icon("close", 12, colors.faint) })
			})
		})
		ui.Row().Style(s.Height(32), s.Gap(10), s.Padding(0, 2)).Children(func() {
			icon("add", 15, colors.faint)
			ui.TextInputBase(newStep).Placeholder("Add a step").OnSubmit(add).Label("Add a step").Style(s.Height(32), s.Grow(1), s.FontSize(13.5),
				s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
		})
	})
}
