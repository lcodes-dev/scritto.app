package screens

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

const (
	hourHeight            = 48
	minuteHeight          = float32(hourHeight) / 60
	firstHourShown        = 7
	eventsShownInMonthDay = 3
	meetingNotesOnJoin    = "meeting_notes_on_join"
	timeLayout            = "15:04"
	calendarDayLayout     = "2006-01-02"
)

var (
	calendarScreen     *ui.Signal[core.CalendarScreen]
	chosenCalendarView *ui.Signal[core.CalendarView]
	shownEvent         *ui.Signal[*core.EventDetail]
	// joinedEvent is the call just joined, while Scritto asks whether to take notes for it.
	joinedEvent *ui.Signal[*core.ShownEvent]
)

func resetCalendarState() {
	calendarScreen = screenSignal(core.CalendarScreen{})
	chosenCalendarView = screenSignal(core.CalendarView{Kind: "week"})
	shownEvent = screenSignal[*core.EventDetail](nil)
	joinedEvent = screenSignal[*core.ShownEvent](nil)
}

func readCalendarScreen() {
	screen, err := store.scritto.ReadCalendarScreen(chosenCalendarView.Peek())
	if err != nil {
		store.showConfirmation(err.Error())
		return
	}
	calendarScreen.Set(screen)
}

func changeCalendarView(view core.CalendarView) {
	chosenCalendarView.Set(view)
	readCalendarScreen()
}

// showEvent shows the event in the panel of the Calendar page, on its week.
func showEvent(eventID string) {
	detail, err := store.scritto.ReadEventDetail(eventID)
	if err != nil || detail == nil {
		reportProblem(err)
		return
	}
	if store.page.Peek() != calendarPage {
		store.goToPage(calendarPage)
	}
	view := chosenCalendarView.Peek()
	view.Day = detail.Day
	changeCalendarView(view)
	shownEvent.Set(detail)
}

func closeEvent() {
	shownEvent.Set(nil)
}

func shownEventIDOrEmpty() string {
	if event := shownEvent.Get(); event != nil {
		return event.EventID
	}
	return ""
}

func addEvent(newEvent core.NewEvent) {
	eventID, err := store.scritto.AddEvent(newEvent)
	if err != nil {
		reportProblem(err)
		return
	}
	showEvent(eventID)
}

func addEventAt(day string, starts string) {
	if day == "" {
		day = calendarScreen.Peek().Today
	}
	addEvent(core.NewEvent{Title: "New event", Day: day, Starts: starts})
}

// addInvitationToCalendar puts an event invited to by email in the calendar.
func addInvitationToCalendar(invitationID string) {
	eventID, err := store.scritto.AddInvitationToCalendar(invitationID)
	reportProblem(err)
	if err == nil {
		if event, _ := store.scritto.ReadEventDetail(eventID); event != nil {
			store.showConfirmation("Added to " + event.CalendarName)
		}
	}
	store.readScreensOnDisplay()
}

func ignoreInvitation(invitationID string) {
	reportProblem(store.scritto.IgnoreInvitation(invitationID))
	readCalendarScreen()
}

// startMeetingNote starts (or opens again) the notes for a call, and shows them.
func startMeetingNote(eventID string) {
	noteID, err := store.scritto.StartMeetingNote(eventID)
	if err != nil {
		reportProblem(err)
		return
	}
	showNote(noteID)
}

func join(event core.ShownEvent) {
	ui.Current().OpenURL(*event.JoinAddress)
	if settingIsOn(meetingNotesOnJoin) {
		startMeetingNote(event.EventID)
		return
	}
	joinedEvent.Set(&event)
}

func twoDigits(number int) string { return fmt.Sprintf("%02d", number) }

func todosLabel(count int) string {
	if count == 1 {
		return "1 to-do"
	}
	return itoa(count) + " to-dos"
}

// calendarView is a week of hours or a month of days over the whole width, the calendars to show in a menu,
// meetings found in mail to add, and Join with an offer to take notes for the call. The picked event opens on the right.
func calendarView() {
	isAddingCalendar := ui.NewSignal(false)
	screen := calendarScreen.Get
	isWeek := func() bool { return chosenCalendarView.Get().Kind == "week" }
	moveTo := func(day func() string) func() {
		return func() {
			view := chosenCalendarView.Peek()
			view.Day = day()
			changeCalendarView(view)
		}
	}
	showKind := func(kind string) func() {
		return func() {
			view := chosenCalendarView.Peek()
			view.Kind = kind
			changeCalendarView(view)
		}
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader(func() string { return screen().Title }, nil, func() {
			button("Today", moveTo(func() string { return calendarScreen.Peek().Today }), buttonOptions{})
			button("Previous", moveTo(func() string { return calendarScreen.Peek().PreviousDay }), buttonOptions{icon: "back", look: quiet, hideLabel: true})
			button("Next", moveTo(func() string { return calendarScreen.Peek().NextDay }), buttonOptions{icon: "next", look: quiet, hideLabel: true})
			ui.Row().Style(s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(2)).Children(func() {
				viewToggle("Week", isWeek, showKind("week"))
				viewToggle("Month", func() bool { return !isWeek() }, showKind("month"))
			})
			calendarsMenu(func() { isAddingCalendar.Set(true) })
			button("Event", func() { addEventAt(chosenCalendarView.Peek().Day, "09:00") }, buttonOptions{icon: "add", look: primary})
		})
		ui.For(func() []core.CalendarOffer { return screen().CalendarOffers }, wholeKey[core.CalendarOffer], calendarOfferRow)
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Background(colors.card)).Children(func() {
			ui.DynamicOn(isWeek, func(week bool) {
				if week {
					weekGrid()
				} else {
					monthGrid()
				}
			})
			ui.For(func() []core.CalendarAccountRow {
				withProblems := []core.CalendarAccountRow{}
				for _, account := range screen().CalendarAccounts {
					if account.SyncProblem != nil {
						withProblems = append(withProblems, account)
					}
				}
				return withProblems
			}, wholeKey[core.CalendarAccountRow], func(account core.CalendarAccountRow) {
				ui.Text(account.UserName+": "+*account.SyncProblem).Style(textStyle(11.5, colors.destructive), s.BorderWidth(1, 0, 0, 0),
					s.BorderColor(colors.border), s.Padding(6, 16))
			})
			ui.DynamicOn(func() string {
				if event := joinedEvent.Get(); event != nil {
					return event.EventID
				}
				return ""
			}, func(eventID string) {
				if eventID != "" {
					takeNotesCard(eventID)
				}
			})
			ui.DynamicOn(func() string {
				if event := shownEvent.Get(); event != nil {
					return event.EventID
				}
				return ""
			}, func(eventID string) {
				if eventID == "" {
					return
				}
				ui.Column().Style(s.Position(s.Absolute), s.Top(10), s.Bottom(10), s.Right(10), s.Width(360), s.MaxWidth(s.Percent(94)),
					s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), bigShadow()).Children(eventPanel)
			})
		})
		addCalendarDialog(isAddingCalendar)
	})
}

func bigShadow() s.Attr {
	return s.Shadow(s.BoxShadow{Y: 12, Blur: 28, Color: s.RGBA(0, 0, 0, 0.18)})
}

// takeNotesCard: after Join, start the call's notes, linked to it and its email, or not now.
func takeNotesCard(eventID string) {
	alwaysTakesNotes := ui.NewSignal(settingIsOn(meetingNotesOnJoin))
	ui.Effect(func() {
		isOn := alwaysTakesNotes.Get()
		ui.Untrack(func() bool {
			if isOn != settingIsOn(meetingNotesOnJoin) {
				switchSetting(meetingNotesOnJoin, isOn)
			}
			return true
		})
	})
	ui.Column().Style(s.Position(s.Absolute), s.Bottom(20), s.Right(20), s.Width(340), s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1),
		s.BorderColor(colors.border), s.Background(colors.card), s.Padding(16), bigShadow()).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			icon("note", 15, colors.foreground)
			ui.Text("Take notes for this call?").Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
		})
		ui.Text("Starts a note with the agenda from the invite, linked to the call and its email.").Style(textStyle(12.5, colors.mutedForeground))
		ui.Row().Style(s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.PaddingTop(10)).Children(func() {
			smallSwitch(alwaysTakesNotes, "Always for calls I join")
			ui.Text("Always for calls I join").Style(textStyle(12, colors.mutedForeground), s.Grow(1))
			button("Not now", func() { joinedEvent.Set(nil) }, buttonOptions{look: quiet})
			button("Start note", func() {
				joinedEvent.Set(nil)
				startMeetingNote(eventID)
			}, buttonOptions{look: primary})
		})
	})
}

func smallSwitch(isOn *ui.Signal[bool], label string) {
	ui.SwitchBase(isOn).Label(label).Style(s.Width(28), s.Height(16), s.Radius(999), s.Padding(0, 2), s.Align(s.Center),
		s.Background(colors.border), s.Checked(s.Background(colors.primary))).Children(func() {
		ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.15)}),
			s.Dynamic(func() s.Attr {
				if isOn.Get() {
					return s.Of(s.MarginLeft(12), s.Background(colors.primaryForeground))
				}
				return s.MarginLeft(0)
			}))
	})
}

// calendarOfferRow offers the calendar of a mail account added before calendars came in with the mail.
func calendarOfferRow(offer core.CalendarOffer) {
	isAdding := ui.NewSignal(false)
	problem := ui.NewSignal("")
	company := "Google"
	if offer.Provider == "icloud" {
		company = "iCloud"
	}
	finished := func(found string) {
		isAdding.Set(false)
		problem.Set(found)
		readCalendarScreen()
	}
	add := func() {
		if isAdding.Peek() {
			return
		}
		isAdding.Set(true)
		problem.Set("")
		if offer.Provider == "icloud" {
			store.inBackground(func() error { return store.scritto.AcceptICloudCalendarOffer(store.ctx, offer.AccountID) }, finished)
			return
		}
		address, err := store.scritto.StartGoogleCalendarSignInFor(offer.EmailAddress)
		if err != nil {
			finished(err.Error())
			return
		}
		ui.Current().OpenURL(address)
		store.inBackground(func() error { return store.scritto.FinishBrowserSignIn(store.ctx) }, func(found string) {
			if found != core.ErrSignInReplaced.Error() {
				finished(found)
			}
		})
	}
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 16), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.Background(colors.card)).Children(func() {
		icon("calendar", 15, colors.mutedForeground)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text("Bring in the "+company+" calendar of "+offer.EmailAddress+"?").Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
			ui.Text(func() string {
				switch {
				case problem.Get() != "":
					return problem.Get()
				case isAdding.Get() && offer.Provider == "gmail":
					return "Waiting for you to allow calendar access in your browser…"
				case isAdding.Get():
					return "Adding the calendar…"
				case offer.Provider == "gmail":
					return "Google asks once to let Scritto see your calendar. Your mail stays as it is."
				}
				return "It uses the password your mail already has."
			}).Style(textStyle(12, colors.mutedForeground), s.Dynamic(func() s.Attr {
				if problem.Get() != "" {
					return s.TextColor(colors.destructive)
				}
				return s.Of()
			}))
		})
		button("Not now", func() { reportProblem(store.scritto.DeclineCalendarOffer(offer.AccountID)); readCalendarScreen() }, buttonOptions{look: quiet})
		ui.Dynamic(func() {
			label := "Add calendar"
			if isAdding.Get() {
				label = "Adding…"
			}
			button(label, add, buttonOptions{look: primary})
		})
	})
}

func viewToggle(label string, isChosen func() bool, onPress func()) {
	ui.ButtonBase().Label(label+" view").AccessSelected(isChosen).OnClick(onPress).Style(s.Height(24), s.Justify(s.Center), s.Radius(6),
		s.Padding(0, 10), s.Hover(s.Background(colors.hover)), s.When(isChosen, s.Background(colors.selected))).Children(func() {
		ui.Text(label).Style(textStyle(12.5, colors.foreground), s.When(isChosen, s.FontWeight(s.Semibold)))
	})
}

// calendarsMenu: which calendars show, what else the calendar shows, and adding a calendar.
func calendarsMenu(onAddCalendar func()) {
	isOpen := ui.NewSignal(false)
	trigger := ui.ButtonBase().Label("Calendars").OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(s.Direction(s.Horizontal), s.Align(s.Center),
		s.Height(28), s.Gap(6), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(0, 10),
		s.Hover(s.Background(colors.hover))).Children(func() {
		ui.Row().Children(func() {
			ui.Dynamic(func() {
				shown := 0
				for _, choice := range calendarScreen.Get().Calendars {
					if !choice.IsShown || shown == 4 {
						continue
					}
					overlap := float32(0)
					if shown > 0 {
						overlap = -4
					}
					ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(1), s.BorderColor(colors.card), s.Background(s.Hex(choice.Colour)), s.MarginLeft(overlap))
					shown++
				}
			})
		})
		ui.Text("Calendars").Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium))
		icon("chevronDown", 13, colors.foreground)
	})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(280), s.Gap(2))
		ui.For(func() []core.CalendarChoice { return calendarScreen.Get().Calendars }, wholeKey[core.CalendarChoice], calendarToggle)
		popoverDivider()
		ui.Dynamic(func() {
			screen := calendarScreen.Get()
			viewMenuItem("To-dos with a date", "calendar_todos", screen.ShowsTodos)
			viewMenuItem("Reminders", "calendar_reminders", screen.ShowsReminders)
		})
		popoverDivider()
		ui.ButtonBase().Label("Add a calendar").OnClick(func() {
			isOpen.Set(false)
			onAddCalendar()
		}).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(8), s.Radius(6), s.Padding(0, 8), s.Hover(s.Background(colors.hover))).Children(func() {
			icon("add", 14, colors.foreground)
			ui.Text("Add a calendar…").Style(textStyle(13, colors.foreground))
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

func viewMenuItem(label string, setting string, isOn bool) {
	ui.ButtonBase().Label(label).AccessSelected(func() bool { return isOn }).OnClick(func() {
		switchSetting(setting, !isOn)
		readCalendarScreen()
	}).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(8), s.Radius(6), s.Padding(0, 8),
		s.Hover(s.Background(colors.hover)), s.Focused(s.Background(colors.hover))).Children(func() {
		ui.Box().Style(s.Width(16)).Children(func() {
			if isOn {
				icon("done", 14, colors.foreground)
			}
		})
		ui.Text(label).Style(textStyle(13, colors.foreground))
	})
}

func calendarToggle(choice core.CalendarChoice) {
	isShown := ui.NewSignal(choice.IsShown)
	ui.Effect(func() {
		shown := isShown.Get()
		if shown != choice.IsShown {
			ui.Untrack(func() bool {
				reportProblem(store.scritto.ShowCalendar(choice.CalendarID, shown))
				readCalendarScreen()
				return true
			})
		}
	})
	colour := s.Hex(choice.Colour)
	ui.Row().Style(s.Gap(8), s.Padding(4)).Children(func() {
		box := ui.CheckboxBase(isShown).Label("Show "+choice.Name).Style(s.Width(14), s.Height(14), s.Radius(4), s.BorderWidth(1.5), s.BorderColor(colour),
			s.Align(s.Center), s.Justify(s.Center))
		if choice.IsShown {
			box.Style(s.Background(colour)).Children(func() { icon("done", 10, colors.primaryForeground) })
		}
		ui.Column().Style(s.Grow(1)).Children(func() {
			ui.Text(choice.Name).Style(textStyle(12.5, colors.foreground), s.SingleLine(true))
			ui.Text(choice.Detail).Style(textStyle(11, colors.faint), s.SingleLine(true))
		})
	})
}
