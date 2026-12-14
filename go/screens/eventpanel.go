package screens

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

type alertChoice struct {
	minutes *int64
	name    string
}

func minutesBefore(minutes int64) *int64 { return &minutes }

var alertChoices = []alertChoice{
	{nil, "No alert"},
	{minutesBefore(0), "At the start"},
	{minutesBefore(5), "5 minutes before"},
	{minutesBefore(10), "10 minutes before"},
	{minutesBefore(15), "15 minutes before"},
	{minutesBefore(30), "30 minutes before"},
	{minutesBefore(60), "1 hour before"},
	{minutesBefore(24 * 60), "1 day before"},
}

func sameMinutes(one *int64, other *int64) bool {
	return (one == nil && other == nil) || (one != nil && other != nil && *one == *other)
}

func saveEvent(eventID string, changes core.EventChanges) {
	reportProblem(store.scritto.SaveEvent(eventID, changes))
	readCalendarScreen()
	if detail, err := store.scritto.ReadEventDetail(eventID); err == nil && detail != nil {
		shownEvent.Set(detail)
	}
}

// eventPanel is one event, laid out like a to-do: title, chips (day, time, calendar, alert), place, notes,
// its to-do and the email it came from. Typing is saved once it pauses, other changes at once. Read-only calendars and repeating events are only shown.
func eventPanel() {
	event := func() core.EventDetail {
		if shown := shownEvent.Get(); shown != nil {
			return *shown
		}
		return core.EventDetail{}
	}
	first := event()
	eventID := first.EventID
	fields := core.EventChanges{CalendarID: first.CalendarID, Title: first.Title, Day: first.Day, Starts: first.Starts, Ends: first.Ends,
		IsAllDay: first.IsAllDay, Location: first.Location, Notes: first.Notes, AlertMinutesBefore: first.AlertMinutesBefore}
	saveTypedSoon, saveTypedNow := saveAfterTypingPauses(func() { saveEvent(eventID, fields) })
	typeInto := func(edit func(*core.EventChanges)) {
		edit(&fields)
		saveTypedSoon()
	}
	change := func(edit func(*core.EventChanges)) {
		saveTypedNow()
		edit(&fields)
		saveEvent(eventID, fields)
	}
	title := ui.NewSignal(first.Title)
	location := ui.NewSignal(first.Location)
	notes := ui.NewSignal(first.Notes)
	starts := ui.NewSignal(clockOn(first.Starts))
	ends := ui.NewSignal(clockOn(first.Ends))
	isAllDay := ui.NewSignal(first.IsAllDay)
	whenChanged(starts, func(at time.Time) { change(func(f *core.EventChanges) { f.Starts = at.Format(timeLayout) }) })
	whenChanged(ends, func(at time.Time) { change(func(f *core.EventChanges) { f.Ends = at.Format(timeLayout) }) })
	whenChanged(isAllDay, func(allDay bool) { change(func(f *core.EventChanges) { f.IsAllDay = allDay }) })

	ui.Column().Style(s.Grow(1), s.Gap(12), s.Padding(14, 16, 16, 16)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
			ui.Box().Style(s.Width(12), s.Height(12), s.Radius(4), s.MarginTop(9), s.Background(s.Hex(first.Colour)))
			if first.CanBeChanged {
				titleInput := ui.TextAreaBase(title).Lines(1, 6).TextRanges(func() []ui.TextRange { return addressRanges(title.Get()) }).OnChange(func() { typeInto(func(f *core.EventChanges) { f.Title = title.Peek() }) }).Label("Title").Style(
					s.Grow(1), s.Radius(6), s.Padding(2, 4), s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colors.foreground),
					s.Hover(s.Background(colors.hover)), s.Focused(s.Background(colors.background)))
				if first.Title == "New event" {
					titleInput.Focus()
				}
			} else {
				ui.Text(first.Title).Style(textStyle(18, colors.foreground), s.FontWeight(s.Semibold), s.Grow(1), s.Padding(2, 4))
			}
			button("Close", closeEvent, buttonOptions{icon: "close", look: quiet, hideLabel: true})
		})
		ui.Dynamic(func() {
			if problem := event().UploadProblem; problem != "" {
				ui.Text("Not saved on the server. "+problem).Style(textStyle(13, colors.destructive), s.MarginLeft(22))
			}
		})
		if !first.CanBeChanged {
			readOnlyEvent(first)
		} else {
			ui.Row().Style(s.MarginLeft(22), s.Wrap(true), s.Gap(6)).Children(func() {
				ui.Dynamic(func() { eventDayChip(event(), func(day string) { change(func(f *core.EventChanges) { f.Day = day }) }) })
				ui.Show(func() bool { return !isAllDay.Get() }, func() {
					eventTimeField(starts, "Starts at")
					ui.Text("to").Style(textStyle(12.5, colors.faint))
					eventTimeField(ends, "Ends at")
				})
				ui.CheckboxBase(isAllDay).Label("All day").Style(s.Height(28), s.Gap(6), s.Padding(0, 4), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(14), s.Radius(4), s.BorderWidth(1.5), s.BorderColor(colors.border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Show(isAllDay.Get, func() { icon("done", 11, colors.foreground) })
					})
					ui.Text("All day").Style(textStyle(12.5, colors.mutedForeground))
				})
				ui.Dynamic(func() {
					eventCalendarChip(event(), func(calendarID string) { change(func(f *core.EventChanges) { f.CalendarID = calendarID }) })
				})
				ui.Dynamic(func() {
					alertChip(event().AlertMinutesBefore, func(minutes *int64) { change(func(f *core.EventChanges) { f.AlertMinutesBefore = minutes }) })
				})
			})
			ui.Row().Style(s.MarginLeft(22), s.Height(32), s.Gap(8), s.Radius(8), s.Padding(0, 8), s.Hover(s.Background(colors.hover))).Children(func() {
				icon("place", 15, colors.faint)
				ui.TextInputBase(location).OnChange(func() { typeInto(func(f *core.EventChanges) { f.Location = location.Peek() }) }).
					Placeholder("Add a place or video link").Label("Place").Style(s.Height(28), s.Grow(1), s.FontSize(14),
					s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
			})
			ui.Dynamic(func() { meetingRow(event(), s.MarginLeft(22)) })
			ui.TextAreaBase(notes).Lines(2, 20).TextRanges(func() []ui.TextRange { return addressRanges(notes.Get()) }).OnChange(func() { typeInto(func(f *core.EventChanges) { f.Notes = notes.Peek() }) }).Placeholder("Add notes").Label("Notes").Style(
				s.MarginLeft(22), s.MinHeight(44), s.Radius(8), s.Padding(6, 8), s.FontSize(14), s.TextColor(colors.foreground),
				s.PlaceholderColor(colors.faint), s.Hover(s.Background(colors.hover)), s.Focused(s.Background(colors.background)))
		}
		if todo := first.Todo; todo != nil {
			ui.Row().Style(s.MarginLeft(22)).Children(func() {
				iconName := "todo"
				if todo.IsDone {
					iconName = "done"
				}
				chipButton("To-do: "+todo.Title, iconName, "", chipSet, func() { showTodo(todo.TodoID) })
			})
		}
		if email := first.SourceEmail; email != nil {
			ui.Box().Style(s.MarginLeft(22)).Children(func() { sourceEmailCard(*email) })
		}
		ui.Spacer()
		if first.CanBeChanged {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.PaddingTop(10)).Children(func() {
				button("Delete", func() { store.perform(core.UserAction{Type: "deleteEvent", EventID: eventID}) }, buttonOptions{icon: "trash", look: danger})
				button("Done", closeEvent, buttonOptions{look: confirm})
			})
		}
	})
}

// whenChanged calls onChange with each new value the person gives, not the first one.
func whenChanged[T comparable](value *ui.Signal[T], onChange func(T)) {
	last := value.Peek()
	ui.Effect(func() {
		current := value.Get()
		if current == last {
			return
		}
		last = current
		ui.Untrack(func() bool { onChange(current); return true })
	})
}

func eventTimeField(at *ui.Signal[time.Time], label string) {
	ui.TimeInput(at).Label(label).Style(s.Height(28), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card),
		s.Padding(0, 10), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colors.foreground))
}

func readOnlyEvent(event core.EventDetail) {
	timeLabel := event.Starts + "–" + event.Ends
	if event.IsAllDay {
		timeLabel = "All day"
	}
	ui.Column().Style(s.MarginLeft(22), s.Gap(12)).Children(func() {
		ui.Text(event.DayLabel + ", " + timeLabel).Style(textStyle(13.5, colors.foreground))
		if event.RepeatLabel != "" {
			ui.Row().Style(s.Gap(6)).Children(func() {
				icon("repeat", 14, colors.faint)
				ui.Text(event.RepeatLabel).Style(textStyle(13, colors.mutedForeground))
			})
		}
		if event.Location != "" {
			ui.Row().Style(s.Gap(6)).Children(func() {
				icon("place", 14, colors.faint)
				ui.Text(event.Location).Style(textStyle(13, colors.foreground))
			})
		}
		meetingRow(event, s.Of())
		if len(event.TidyNotes) > 0 {
			eventNotesText(event.TidyNotes)
		}
		note := "This calendar can only be read."
		if event.RepeatLabel != "" {
			note = "Repeating events are changed in the calendar app they come from."
		}
		ui.Text(note).Style(textStyle(12, colors.faint))
	})
}

// meetingRow is the online meeting the event has, with Join.
func meetingRow(event core.EventDetail, extra s.Attr) {
	if event.JoinAddress == nil {
		return
	}
	shown := core.ShownEvent{EventID: event.EventID, Title: event.Title, JoinAddress: event.JoinAddress}
	ui.Row().Style(extra, s.Gap(10), s.Align(s.Center), s.Radius(10), s.Padding(8, 8, 8, 12), s.Background(colors.primary.Alpha(0.07)),
		s.BorderWidth(1), s.BorderColor(colors.primary.Alpha(0.14))).Children(func() {
		icon("join", 15, colors.primary)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(event.MeetingService+" meeting").Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
			ui.Text(core.ShortAddress(*event.JoinAddress)).Style(textStyle(11.5, colors.mutedForeground), s.SingleLine(true))
		})
		button("Join "+event.Title, func() { join(shown) }, buttonOptions{look: primary, shortLabel: "Join"})
	})
}

// eventNotesText is an event's notes, tidied, with their links in the theme's link colour.
func eventNotesText(parts []core.NotePart) {
	ui.RichText(func() {
		for _, part := range parts {
			if part.Address == "" {
				ui.Text(part.Text)
			} else {
				ui.Link(part.Text, part.Address).Style(linkStyle())
			}
		}
	}).Style(textStyle(13, colors.foreground), s.LineHeight(1.45))
}

func eventDayChip(event core.EventDetail, onChange func(day string)) {
	isOpen := ui.NewSignal(false)
	trigger := ui.ButtonBase().Label(event.DayLabel).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(chipBox(chipSet)).Children(func() {
		chipContent(event.DayLabel, "calendar", "", chipSet)
	})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(300))
		shownDay, err := time.ParseInLocation(calendarDayLayout, event.Day, time.Local)
		if err != nil {
			shownDay = ui.Current().Now()
		}
		calendarDay := ui.NewSignal(shownDay)
		whenChanged(calendarDay, func(day time.Time) {
			isOpen.Set(false)
			onChange(day.Format(calendarDayLayout))
		})
		ui.Calendar(calendarDay).Label("Pick a day")
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func eventCalendarChip(event core.EventDetail, onChange func(calendarID string)) {
	isOpen := ui.NewSignal(false)
	trigger := ui.ButtonBase().Label(event.CalendarName).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(chipBox(chipSet)).Children(func() {
		chipContent(event.CalendarName, "", event.Colour, chipSet)
	})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(280))
		for _, choice := range event.Calendars {
			if choice.IsReadOnly {
				continue
			}
			popoverRow(choice.Name, choice.Detail, choice.Colour, func() {
				isOpen.Set(false)
				onChange(choice.CalendarID)
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func alertChip(minutes *int64, onChange func(*int64)) {
	isOpen := ui.NewSignal(false)
	label, look := "Add an alert", chipUnset
	if minutes != nil {
		look = chipSet
		label = itoa(int(*minutes)) + " minutes before"
		for _, choice := range alertChoices {
			if sameMinutes(choice.minutes, minutes) {
				label = choice.name
			}
		}
	}
	trigger := ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(chipBox(look)).Children(func() {
		chipContent(label, "bell", "", look)
	})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(240))
		for _, choice := range alertChoices {
			if choice.minutes != nil && *choice.minutes == 0 {
				popoverDivider()
			}
			popoverRow(choice.name, "", "", func() {
				isOpen.Set(false)
				onChange(choice.minutes)
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// sourceEmailCard is the email a to-do or event was made from, as a small card that opens it.
func sourceEmailCard(email core.SourceEmail) {
	ui.ButtonBase().Label("Email from "+email.SenderName+": "+email.Subject).Description("Opens the email").
		OnClick(func() { store.openLinked(func() { store.showConversation(email.ConversationID) }) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), s.Radius(8), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(10), s.Hover(s.Background(colors.hover))).Children(func() {
		avatar(email.SenderName, 28, "")
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(email.SenderName).Style(textStyle(13, colors.foreground), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1))
				ui.Text(email.TimeLabel).Style(textStyle(12, colors.faint))
			})
			ui.Text(email.Subject).Style(textStyle(13, colors.foreground), s.SingleLine(true))
			ui.Text(email.Preview).Style(textStyle(12, colors.mutedForeground), s.MaxLines(2))
		})
	})
}

type calendarProvider struct {
	provider string
	name     string
	detail   string
}

var calendarProviders = []calendarProvider{
	{"google", "Google Calendar", "Sign in with Google in your browser"},
	{"icloud", "iCloud", "With an app-specific password"},
	{"fastmail", "Fastmail", "With an app password"},
	{"caldav", "Other CalDAV calendar", "Nextcloud, Synology, your own server…"},
	{"local", "On this computer", "Kept only here, never synced"},
}

var calendarPasswordHints = map[string]string{
	"icloud":   "Make an app-specific password at account.apple.com, under Sign-In and Security.",
	"fastmail": "Make an app password in Fastmail under Settings, Privacy & Security, Manage app passwords, with calendar access.",
	"caldav":   "Your calendar server's address is often shown in its settings, under CalDAV.",
}

// addCalendarDialog adds calendars, all from one dialog: Google in the browser, iCloud, Fastmail and any CalDAV
// server with a password, or a calendar that stays on this computer. The calendars already added can be removed here too.
func addCalendarDialog(isOpen *ui.Signal[bool]) {
	ui.DialogBase(isOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.3)))
		panel.Label("Add a calendar").Style(s.Width(460), s.Gap(12), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.border),
			s.Background(colors.card), s.Padding(20), bigShadow(), s.Font(sansFont), s.FontSize(bodyFontSize), s.TextColor(colors.foreground))
		chosen := ui.NewSignal("")
		done := func() { isOpen.Set(false) }
		back := func() { chosen.Set("") }
		ui.Text("Add a calendar").Role(ui.RoleHeading).Style(textStyle(15, colors.foreground), s.FontWeight(s.Semibold))
		ui.DynamicOn(chosen.Get, func(provider string) {
			switch provider {
			case "":
				calendarProviderList(func(choice string) { chosen.Set(choice) }, done)
			case "google":
				googleCalendarSignIn(back, done)
			case "local":
				localCalendarForm(back, done)
			default:
				calendarPasswordForm(provider, back, done)
			}
		})
	})
}

func calendarProviderList(onChoose func(string), onClose func()) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Column().Style(s.Overflow(s.Clip), s.Radius(8), s.BorderWidth(1), s.BorderColor(colors.border)).Children(func() {
			for index, choice := range calendarProviders {
				border := float32(1)
				if index == 0 {
					border = 0
				}
				ui.ButtonBase().Label(choice.name+", "+choice.detail).OnClick(func() { onChoose(choice.provider) }).Style(s.Direction(s.Horizontal),
					s.Align(s.Center), s.Gap(12), s.BorderWidth(border, 0, 0, 0), s.BorderColor(colors.border), s.Padding(8, 12),
					s.Hover(s.Background(colors.hover)), s.FocusVisible(s.Background(colors.selected))).Children(func() {
					icon("calendar", 16, colors.foreground)
					ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
						ui.Text(choice.name).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Semibold))
						ui.Text(choice.detail).Style(textStyle(12, colors.mutedForeground))
					})
				})
			}
		})
		ui.Dynamic(func() {
			screen := calendarScreen.Get()
			local := []core.CalendarChoice{}
			for _, choice := range screen.Calendars {
				if choice.IsOnThisComputer {
					local = append(local, choice)
				}
			}
			if len(screen.CalendarAccounts) == 0 && len(local) == 0 {
				return
			}
			ui.Text("Added").Style(textStyle(12, colors.faint), s.FontWeight(s.Semibold), s.Padding(12, 4, 0, 4))
			for _, account := range screen.CalendarAccounts {
				addedRow(account.UserName, "Remove "+account.UserName+" and its calendars", func() {
					reportProblem(store.scritto.RemoveCalendarAccount(account.CalendarAccountID))
					readCalendarScreen()
				})
			}
			for _, choice := range local {
				addedRow(choice.Name+" · On this computer", "Delete "+choice.Name+" and its events", func() {
					reportProblem(store.scritto.RemoveCalendarOnThisComputer(choice.CalendarID))
					readCalendarScreen()
				})
			}
		})
		ui.Row().Style(s.Justify(s.End), s.PaddingTop(8)).Children(func() { button("Done", onClose, buttonOptions{}) })
	})
}

func addedRow(name string, removeLabel string, onRemove func()) {
	ui.Row().Style(s.Height(32), s.Gap(8), s.Padding(0, 4)).Children(func() {
		ui.Text(name).Style(textStyle(13, colors.foreground), s.SingleLine(true), s.Grow(1))
		button("Remove", onRemove, buttonOptions{look: quiet, hint: removeLabel})
	})
}

func dialogButtons(content func()) {
	ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(8)).Children(content)
}

func googleCalendarSignIn(onBack func(), onDone func()) {
	isWaiting := ui.NewSignal(false)
	problem := ui.NewSignal("")
	signIn := func() {
		isWaiting.Set(true)
		store.signInInBrowser("google-calendar", func(found string) {
			isWaiting.Set(false)
			problem.Set(found)
			if found == "" {
				readCalendarScreen()
				onDone()
			}
		})
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.Text(func() string {
			if isWaiting.Get() {
				return "Waiting for you to sign in to Google in your browser…"
			}
			return "Google's sign-in page opens in your browser. Scritto never sees your password."
		}).Style(textStyle(13.5, colors.foreground))
		problemText(problem, s.Of())
		dialogButtons(func() {
			button("Back", onBack, buttonOptions{})
			ui.Show(func() bool { return !isWaiting.Get() }, func() {
				button("Continue in the browser", signIn, buttonOptions{look: confirm})
			})
		})
	})
}

func calendarPasswordForm(provider string, onBack func(), onDone func()) {
	userName := ui.NewSignal("")
	password := ui.NewSignal("")
	serverAddress := ui.NewSignal("")
	isChecking := ui.NewSignal(false)
	problem := ui.NewSignal("")
	add := func() {
		if isChecking.Peek() {
			return
		}
		isChecking.Set(true)
		newAccount := core.NewCalendarAccount{Provider: provider, UserName: userName.Peek(), Password: password.Peek(), ServerAddress: serverAddress.Peek()}
		store.inBackground(func() error { return store.scritto.AddCalendarAccount(store.ctx, newAccount) }, func(found string) {
			isChecking.Set(false)
			problem.Set(found)
			if found == "" {
				readCalendarScreen()
				onDone()
			}
		})
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		if provider == "caldav" {
			field("Server address", serverAddress, "https://cloud.example.com", false, nil)
			field("User name", userName, "", false, nil)
		} else {
			field("Email address", userName, "you@example.com", false, nil)
		}
		field("Password", password, "", true, add)
		ui.Text(calendarPasswordHints[provider]).Style(textStyle(12.5, colors.mutedForeground))
		problemText(problem, s.Of())
		dialogButtons(func() {
			button("Back", onBack, buttonOptions{})
			ui.Dynamic(func() {
				label := "Add calendars"
				if isChecking.Get() {
					label = "Checking…"
				}
				button(label, add, buttonOptions{look: confirm})
			})
		})
	})
}

func localCalendarForm(onBack func(), onDone func()) {
	name := ui.NewSignal("")
	add := func() {
		if strings.TrimSpace(name.Peek()) == "" {
			return
		}
		_, err := store.scritto.AddCalendarOnThisComputer(name.Peek(), "")
		reportProblem(err)
		readCalendarScreen()
		onDone()
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		field("Name", name, "Personal", false, add)
		dialogButtons(func() {
			button("Back", onBack, buttonOptions{})
			button("Add calendar", add, buttonOptions{look: confirm})
		})
	})
}
