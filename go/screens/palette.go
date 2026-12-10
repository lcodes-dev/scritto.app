package screens

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// paletteCommand is a row of the palette: a command, something found, or what the typed words would add.
type paletteCommand struct {
	id        string
	label     string
	keywords  []string
	group     string
	shortcut  string
	detail    string
	timeLabel string
	icon      string
	person    string
	run       func()
}

type captureKind struct {
	kind  string
	label string
	icon  string
}

var captureKinds = []captureKind{{"todo", "To-do", "todo"}, {"event", "Event", "calendar"}, {"note", "Note", "note"}}

const (
	searchAfterAPause = 200 * time.Millisecond
	captureRowID      = "capture"
	seeMoreMailRowID  = "mail-see-more"
)

var (
	paletteTyped              *ui.Signal[string]
	paletteTypedWhenPaused    *ui.Signal[string]
	moreFoundMail             *ui.Signal[[]core.InboxRow]
	chosenCaptureKind         *ui.Signal[string]
	chosenPaletteRowID        *ui.Signal[string]
	stopWaitingForTypingPause func()
)

func resetPaletteState() {
	paletteTyped = ui.NewSignal("")
	paletteTypedWhenPaused = ui.NewSignal("")
	moreFoundMail = screenSignal[[]core.InboxRow](nil)
	chosenCaptureKind = ui.NewSignal("todo")
	chosenPaletteRowID = ui.NewSignal("")
	stopWaitingForTypingPause = nil
}

func closePalette() {
	if stopWaitingForTypingPause != nil {
		stopWaitingForTypingPause()
	}
	paletteTyped.Set("")
	paletteTypedWhenPaused.Set("")
	moreFoundMail.Set(nil)
	chosenCaptureKind.Set("todo")
	store.closeCommandPalette()
}

// rememberTyped searches once typing pauses, never on every key.
func rememberTyped(typed string) {
	if stopWaitingForTypingPause != nil {
		stopWaitingForTypingPause()
	}
	stopWaitingForTypingPause = ui.Current().After(searchAfterAPause, func() {
		moreFoundMail.Set(nil)
		paletteTypedWhenPaused.Set(typed)
	})
}

func readQuickCapture(typed string) *core.QuickCapture {
	if strings.TrimSpace(typed) == "" {
		return nil
	}
	capture, err := store.scritto.ReadQuickCapture(typed)
	if err != nil {
		return nil
	}
	return &capture
}

// addCapture adds what was typed as the chosen kind, and returns how to open it.
func addCapture(capture core.QuickCapture) func() {
	switch chosenCaptureKind.Peek() {
	case "event":
		day := calendarScreen.Peek().Today
		if capture.Day != nil {
			day = *capture.Day
		}
		starts := ""
		if capture.Time != nil {
			starts = *capture.Time
		}
		newEvent := core.NewEvent{Title: capture.Title, Day: day, Starts: starts}
		eventID, err := store.scritto.AddEvent(newEvent)
		reportProblem(err)
		return func() {
			store.goToPage(calendarPage)
			showEvent(eventID)
		}
	case "note":
		noteID, err := store.scritto.StartTitledNote(capture.Title)
		reportProblem(err)
		return func() { showNote(noteID) }
	}
	var todoID string
	var err error
	if capture.StartsAt != nil {
		todoID, err = store.scritto.AddTodoWithTime(capture.Title, *capture.StartsAt, nil)
	} else {
		todoID, err = store.scritto.AddTodo(core.NewTodo{Typed: paletteTyped.Peek()})
	}
	reportProblem(err)
	return func() { showTodo(todoID) }
}

func addTypedAndClose(thenOpen bool) {
	capture := readQuickCapture(paletteTyped.Peek())
	if capture == nil || capture.Title == "" {
		return
	}
	open := addCapture(*capture)
	closePalette()
	store.readScreensOnDisplay()
	if thenOpen {
		open()
	}
}

func capturedFinds(capture core.QuickCapture) []paletteCommand {
	finds := []paletteCommand{}
	mail := append(append([]core.InboxRow{}, capture.Mail...), moreFoundMail.Get()...)
	mailGroup := "Mail  " + itoa(capture.MailCount)
	for _, row := range mail {
		conversationID := row.ConversationID
		finds = append(finds, paletteCommand{id: "mail-" + conversationID, label: row.SenderNames, detail: row.Subject + " · " + row.Preview,
			timeLabel: row.TimeLabel, person: row.SenderNames, group: mailGroup, run: func() { store.showConversation(conversationID) }})
	}
	if notShown := capture.MailCount - len(mail); notShown > 0 {
		finds = append(finds, paletteCommand{id: seeMoreMailRowID, label: "See more", detail: itoa(notShown) + " more", icon: "chevronDown", group: mailGroup,
			run: func() {
				more, err := store.scritto.ReadMoreFoundMail(paletteTypedWhenPaused.Peek(), len(mail))
				reportProblem(err)
				moreFoundMail.Set(append(append([]core.InboxRow{}, moreFoundMail.Peek()...), more...))
			}})
	}
	for _, todo := range capture.Todos {
		todoID := todo.TodoID
		finds = append(finds, paletteCommand{id: "todo-" + todoID, label: todo.Title, timeLabel: todo.DueLabel, icon: "todo",
			group: "To-do  " + itoa(len(capture.Todos)), run: func() { showTodo(todoID) }})
	}
	for _, note := range capture.Notes {
		noteID := note.NoteID
		finds = append(finds, paletteCommand{id: "note-" + noteID, label: note.Title, detail: note.Preview, timeLabel: note.TimeLabel, icon: "note",
			group: "Notes  " + itoa(len(capture.Notes)), run: func() { showNote(noteID) }})
	}
	return finds
}

func matchesTyped(command paletteCommand, words string) bool {
	lowered := strings.ToLower(strings.TrimSpace(words))
	for _, text := range append([]string{command.label}, command.keywords...) {
		if strings.Contains(strings.ToLower(text), lowered) {
			return true
		}
	}
	return false
}

func addEventInTheNextHour() {
	nextHour := min(time.Now().Hour()+1, 23)
	store.goToPage(calendarPage)
	addEventAt("", twoDigits(nextHour)+":00")
}

func goTo(target page) func() { return func() { store.goToPage(target) } }

func paletteCommands() []paletteCommand {
	commands := []paletteCommand{
		{id: "today", label: "Go to Today", group: "Go to", shortcut: ui.ShortcutText(ui.Cmd, ui.Key1), run: goTo(todayPage)},
		{id: "inbox", label: "Go to Inbox", group: "Go to", shortcut: ui.ShortcutText(ui.Cmd, ui.Key2), run: func() { store.showInboxOf(nil) }},
		{id: "allMail", label: "Go to All mail", group: "Go to", run: func() { store.showAllMail(nil) }},
		{id: "todo", label: "Go to To-do", group: "Go to", shortcut: ui.ShortcutText(ui.Cmd, ui.Key3), run: goTo(todoPage)},
		{id: "calendar", label: "Go to Calendar", group: "Go to", shortcut: ui.ShortcutText(ui.Cmd, ui.Key4), run: goTo(calendarPage)},
		{id: "notes", label: "Go to Notes", group: "Go to", shortcut: ui.ShortcutText(ui.Cmd, ui.Key5), run: goTo(notesPage)},
		{id: "new-note", label: "New note", keywords: []string{"write", "notes"}, group: "Go to", run: func() { startNote(nil, "") }},
		{id: "connections", label: "Connections", keywords: []string{"github", "jira", "linear", "todoist", "import"}, group: "Go to", run: goTo(connectionsPage)},
		{id: "later", label: "Go to Later", keywords: []string{"snoozed", "put off"}, group: "Go to", shortcut: ui.ShortcutText(ui.Cmd, ui.Key6), run: goTo(laterPage)},
		{id: "add-account", label: "Add an account", group: "Go to", run: goTo(addAccountPage)},
		{id: "rules", label: "Rules", keywords: []string{"filter", "automatic"}, group: "Go to", run: goTo(rulesPage)},
		{id: "claudeCode", label: "Claude Code and Codex", keywords: []string{"mcp", "ai", "codex"}, group: "Go to", run: goTo(claudeCodeAndCodexPage)},
		{id: "blocked", label: "Blocked senders", keywords: []string{"unblock", "filter"}, group: "Go to", run: goTo(blockedSendersPage)},
		{id: "settings", label: "Settings", keywords: []string{"preferences", "mcp", "ai", "notifications"}, group: "Go to", run: goTo(settingsPage)},
		{id: "sender-addresses", label: "Sender addresses and signatures", keywords: []string{"alias", "signature", "from"}, group: "Go to", run: goTo(senderAddressesPage)},
		{id: "write", label: "New message", keywords: []string{"write", "compose"}, group: "Mail", shortcut: "C", run: func() { writeEmail(core.NewDraft{Type: "new"}) }},
		{id: "undo", label: "Undo", group: "Mail", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyZ), run: undoLastAction},
		{id: "new-todo", label: "New to-do", keywords: []string{"task"}, group: "Plan", run: goTo(todoPage)},
		{id: "new-event", label: "New event", keywords: []string{"meeting", "calendar"}, group: "Plan", run: addEventInTheNextHour},
	}
	shown := shownConversation()
	if shown == nil {
		return commands
	}
	conversationID := shown.ConversationID
	messageID := shown.ShownMessage.MessageID
	senderAddress := shown.ShownMessage.SenderAddress
	const here = "This conversation"
	about := []paletteCommand{
		{id: "reply", label: "Reply", group: here, shortcut: "R", run: func() { writeEmail(core.NewDraft{Type: "reply", MessageID: messageID}) }},
		{id: "reply-all", label: "Reply all", group: here, shortcut: "A", run: func() { writeEmail(core.NewDraft{Type: "reply", MessageID: messageID, ToEveryone: true}) }},
		{id: "forward", label: "Forward", group: here, shortcut: "F", run: func() { writeEmail(core.NewDraft{Type: "forward", MessageID: messageID}) }},
	}
	if shown.IsInInbox {
		about = append(about, paletteCommand{id: "archive", label: "Done (archive)", group: here, shortcut: "E",
			run: func() {
				store.performAndClose(core.UserAction{Type: "archiveConversation", ConversationID: conversationID})
			}})
		for _, choice := range store.scritto.ReadLaterChoices("") {
			about = append(about, paletteCommand{id: "later-" + choice.Name, label: "Later: " + choice.Name, keywords: []string{choice.TimeLabel, "snooze", "remind"},
				group: here, run: func() { store.putConversationOff(conversationID, choice) }})
		}
	}
	about = append(about,
		paletteCommand{id: "unread", label: "Mark as unread", group: here, shortcut: "U",
			run: func() {
				store.performAndClose(core.UserAction{Type: "markConversationAsUnread", ConversationID: conversationID})
			}},
		paletteCommand{id: "trash", label: "Move to Trash", group: here,
			run: func() {
				store.performAndClose(core.UserAction{Type: "moveConversationToTrash", ConversationID: conversationID})
			}},
		paletteCommand{id: "rule-archive-sender", label: "Always archive mail from " + senderAddress, keywords: []string{"rule", "filter"}, group: here,
			run: func() {
				_, err := store.scritto.AddRule(core.NewRule{Field: "sender", Contains: senderAddress, Action: "archive"})
				if err != nil {
					store.showConfirmation(err.Error())
					return
				}
				store.showConfirmation("Rule added")
				store.readScreensOnDisplay()
			}},
		paletteCommand{id: "block-sender", label: "Block " + senderAddress, group: here,
			run: func() { store.performAndClose(core.UserAction{Type: "blockSender", SenderAddress: senderAddress}) }},
	)
	return append(about, commands...)
}

// commandPalette is ⌘K: quick capture and search. Typed words become a to-do, event or note ("call Anna
// tomorrow 10"), and find mail, to-dos and notes; the app's commands show below them.
func commandPalette() {
	resetPaletteState()
	capture := ui.NewMemoFunc(func() *core.QuickCapture { return readQuickCapture(paletteTypedWhenPaused.Get()) },
		func(a, b *core.QuickCapture) bool { return false })
	rows := ui.NewMemoFunc(func() []paletteCommand {
		shown := capture.Get()
		if shown == nil {
			return paletteCommands()
		}
		rows := []paletteCommand{}
		if shown.Title != "" {
			rows = append(rows, paletteCommand{id: captureRowID, label: shown.Title, run: func() { addTypedAndClose(false) }})
		}
		rows = append(rows, capturedFinds(*shown)...)
		for _, command := range paletteCommands() {
			if matchesTyped(command, ui.Untrack(paletteTyped.Get)) {
				command.group = "Commands"
				rows = append(rows, command)
			}
		}
		return rows
	}, func(a, b []paletteCommand) bool { return false })
	ui.WatchFunc(rows.Get, func(shown []paletteCommand, _ []paletteCommand) {
		first := ""
		if len(shown) > 0 {
			first = shown[0].id
		}
		chosenPaletteRowID.Set(first)
	}, nil)
	choose := func(row paletteCommand) {
		if row.id != captureRowID && row.id != seeMoreMailRowID {
			closePalette()
		}
		row.run()
	}
	step := func(by int) {
		shown := rows.Peek()
		for index, row := range shown {
			if row.id == chosenPaletteRowID.Peek() {
				chosenPaletteRowID.Set(shown[(index+by+len(shown))%len(shown)].id)
				return
			}
		}
	}
	isOpen := ui.NewSignal(false)
	ui.Watch(store.paletteIsOpen.Get, func(open bool, _ bool) { isOpen.Set(open) })
	whenChanged(isOpen, func(open bool) {
		if !open && store.paletteIsOpen.Peek() {
			closePalette()
		}
	})
	whenChanged(paletteTyped, rememberTyped)
	ui.DialogBase(isOpen, func(backdrop ui.Element, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.25)))
		panel.Label("Search and add").Style(s.Position(s.Absolute), s.Top(72), s.Left(s.Percent(50)), s.MarginLeft(-330), s.Width(660), s.MaxHeight(s.Percent(90)), s.Overflow(s.Clip), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), bigShadow(), s.Font(sansFont), s.FontSize(bodyFontSize), s.TextColor(colors.foreground))
		panel.OnKey(func(key ui.KeyEvent) bool {
			switch {
			case key.Key == ui.KeyDown && key.Mods == 0:
				step(1)
			case key.Key == ui.KeyUp && key.Mods == 0:
				step(-1)
			case key.Key == ui.KeyTab && key.Mods == 0 && chosenPaletteRowID.Peek() == captureRowID:
				for index, choice := range captureKinds {
					if choice.kind == chosenCaptureKind.Peek() {
						chosenCaptureKind.Set(captureKinds[(index+1)%len(captureKinds)].kind)
						break
					}
				}
			case key.Key == ui.KeyEnter && key.Mods == ui.Cmd:
				addTypedAndClose(true)
			case key.Key == ui.KeyEnter && key.Mods == 0:
				for _, row := range rows.Peek() {
					if row.id == chosenPaletteRowID.Peek() {
						choose(row)
						break
					}
				}
			default:
				return false
			}
			return true
		})
		ui.Row().Style(s.Height(56), s.Gap(12), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(0, 20)).Children(func() {
			icon("search", 17, colors.faint)
			search := ui.TextInputBase(paletteTyped).Placeholder("Search, or type a to-do like “call Anna tomorrow 10”").Label("Search or add").
				Style(s.Grow(1), s.FontSize(16), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
			search.Focus()
			keyCap("esc")
		})
		ui.ScrollView().Style(s.MaxHeight(480), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Padding(8)).Children(func() {
				ui.For(func() []paletteCommand { return rows.Get() }, func(row paletteCommand) string { return row.id + "\x00" + row.group }, func(row paletteCommand) {
					paletteRow(row, rows.Get, capture, choose)
				})
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
					ui.Text("Nothing matches.").Style(textStyle(13, colors.mutedForeground), s.TextAlign(s.Center), s.Padding(20))
				})
			})
		})
		paletteFooter()
	})
}

func paletteRow(row paletteCommand, rows func() []paletteCommand, capture *ui.Memo[*core.QuickCapture], choose func(paletteCommand)) {
	isFirstOfGroup := func() bool {
		shown := rows()
		for index, other := range shown {
			if other.id == row.id {
				return row.group != "" && (index == 0 || shown[index-1].group != row.group)
			}
		}
		return false
	}
	if ui.Untrack(isFirstOfGroup) {
		ui.Text(row.group).Style(textStyle(12.5, colors.mutedForeground), s.FontWeight(s.Semibold), s.Padding(12, 12, 6, 12))
	}
	isChosen := func() bool { return chosenPaletteRowID.Get() == row.id }
	if row.id == captureRowID {
		ui.Dynamic(func() {
			if shown := capture.Get(); shown != nil {
				captureCard(*shown)
			}
		})
		return
	}
	element := ui.ButtonBase().Label(row.label).OnClick(func() { choose(row) }).AccessSelected(isChosen).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.MinHeight(40), s.Radius(8), s.Padding(6, 12),
		s.Hover(s.Background(colors.hover)), s.When(isChosen, s.Background(colors.hover))).Children(func() {
		if row.person != "" {
			avatar(row.person, 24, "")
		}
		if row.icon != "" {
			ui.Box().Style(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Background(colors.muted)).Children(func() {
				icon(row.icon, 14, colors.mutedForeground)
			})
		}
		ui.Text(row.label).Style(textStyle(14, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true), s.Shrink(0), s.MaxWidth(s.Percent(60)))
		ui.Text(row.detail).Style(textStyle(13.5, colors.mutedForeground), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		label := row.timeLabel
		if label == "" {
			label = row.shortcut
		}
		if label != "" {
			ui.Text(label).Style(s.Font("monospace"), textStyle(12, colors.faint))
		}
	})
	ui.Effect(func() {
		if isChosen() {
			element.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// captureCard is what the typed words would add: a to-do, an event or a note, with when it is.
func captureCard(capture core.QuickCapture) {
	chosen := func() captureKind {
		for _, choice := range captureKinds {
			if choice.kind == chosenCaptureKind.Get() {
				return choice
			}
		}
		return captureKinds[0]
	}
	ui.Column().Style(s.Margin(4, 0), s.Gap(12), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.muted.Alpha(0.4)), s.Padding(16)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Width(36), s.Height(36), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(colors.primarySoft)).Children(func() {
				ui.Dynamic(func() { icon(chosen().icon, 17, colors.primarySoftForeground) })
			})
			ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
				ui.Text(sentenceCase(capture.Title)).Style(textStyle(16, colors.foreground), s.FontWeight(s.Semibold))
				if capture.WhenLabel != "" {
					ui.Row().Style(s.AlignSelf(s.Start), s.Gap(6), s.Align(s.Center), s.Radius(6), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(2, 8)).Children(func() {
						icon("calendar", 13, colors.mutedForeground)
						ui.Text(capture.WhenLabel).Style(textStyle(12.5, colors.foreground))
					})
				}
				if capture.CalendarLabel != "" {
					ui.Text(capture.CalendarLabel).Style(textStyle(12.5, colors.mutedForeground))
				}
			})
			ui.Row().Style(s.Radius(8), s.Background(colors.muted), s.Padding(2)).Children(func() {
				for _, choice := range captureKinds {
					isChosen := func() bool { return chosenCaptureKind.Get() == choice.kind }
					ui.ButtonBase().Label(choice.label).AccessSelected(isChosen).OnClick(func() { chosenCaptureKind.Set(choice.kind) }).Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Radius(6), s.Padding(0, 10),
						s.When(isChosen, s.Of(s.Background(colors.card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.08)})))).Children(func() {
						ui.Dynamic(func() {
							colour := colors.mutedForeground
							if isChosen() {
								colour = colors.foreground
							}
							icon(choice.icon, 13, colour)
						})
						ui.Text(choice.label).Style(textStyle(12.5, colors.mutedForeground), s.When(isChosen, s.Of(s.TextColor(colors.foreground), s.FontWeight(s.Medium))))
					})
				}
			})
		})
		ui.Row().Style(rowBorder(), s.Gap(8), s.Align(s.Center), s.PaddingTop(12)).Children(func() {
			ui.Text("Keep typing to change it, like “at 15”, “in 3 days” or “next week”").Style(textStyle(12.5, colors.mutedForeground), s.Grow(1))
			ui.ButtonBase().Label("Add and open").OnClick(func() { addTypedAndClose(true) }).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(8),
				s.Radius(6), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(0, 10), s.Hover(s.Background(colors.hover))).Children(func() {
				ui.Text("Add and open").Style(textStyle(12.5, colors.foreground), s.FontWeight(s.Medium))
				keyCap(ui.ShortcutText(ui.Cmd, ui.KeyEnter))
			})
			ui.ButtonBase().Label(func() string { return "Add " + strings.ToLower(chosen().label) }).OnClick(func() { addTypedAndClose(false) }).Style(
				s.Height(28), s.Justify(s.Center), s.Radius(6), s.Background(colors.primary), s.Padding(0, 10), s.Hover(s.Opacity(0.9))).Children(func() {
				ui.Text(func() string { return "Add " + strings.ToLower(chosen().label) }).Style(textStyle(12.5, colors.primaryForeground), s.FontWeight(s.Semibold))
			})
		})
	})
}

func paletteFooter() {
	ui.Row().Style(s.Height(40), s.Gap(16), s.Align(s.Center), rowBorder(), s.Background(colors.muted.Alpha(0.4)), s.Padding(0, 16)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Gap(6), s.Align(s.Center)).Children(func() {
			dot(6, colors.ok)
			ui.Text("Searched on this computer").Style(textStyle(12, colors.mutedForeground))
		})
		keyHint("↑↓", "Results")
		keyHint("Tab", "Type")
		keyHint("↵", "Add")
		keyHint("esc", "Close")
	})
}

func keyHint(keys string, label string) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		keyCap(keys)
		ui.Text(label).Style(textStyle(12, colors.mutedForeground))
	})
}

func keyCap(label string) {
	ui.Box().Style(s.Radius(4), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(1, 6)).Children(func() {
		ui.Text(label).Style(s.Font("monospace"), textStyle(11, colors.mutedForeground))
	})
}

func sentenceCase(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}
