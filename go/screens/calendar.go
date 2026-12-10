package screens

import (
	"fmt"
	"time"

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

func init() {
	pageViews[calendarPage] = calendarView
	pageRefreshers = append(pageRefreshers, func(shown page) {
		if shown == calendarPage {
			readCalendarScreen()
		}
	})
	itemNames = append(itemNames, func(shown page) string {
		if event := shownEvent.Get(); shown == calendarPage && event != nil {
			return event.Title
		}
		return ""
	})
	placeOpeners = append(placeOpeners, func(target place) {
		if target.eventID != "" {
			showEvent(target.eventID)
		}
	})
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
	store.shownEventID.Set(eventID)
}

func closeEvent() {
	shownEvent.Set(nil)
	store.shownEventID.Set("")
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
	_, err := store.scritto.AddInvitationToCalendar(invitationID)
	reportProblem(err)
	store.readScreensOnDisplay()
}

func ignoreInvitation(invitationID string) {
	reportProblem(store.scritto.IgnoreInvitation(invitationID))
	readCalendarScreen()
}

func switchSetting(setting string, isOn bool) {
	reportProblem(store.scritto.SwitchSetting(setting, isOn))
	if settings, err := store.scritto.ReadSettingsScreen(); err == nil {
		store.settings.Set(settings)
	}
}

func settingIsOn(setting string) bool {
	for _, choice := range store.settings.Get().Switches {
		if choice.Setting == setting {
			return choice.IsOn
		}
	}
	return false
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
					return s.MarginLeft(12)
				}
				return s.MarginLeft(0)
			}))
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

func weekGrid() {
	days := func() []core.CalendarDay { return calendarScreen.Get().Days }
	hasAllDayItems := func() bool {
		for _, day := range days() {
			if len(day.AllDayEvents) > 0 || len(day.Todos) > 0 {
				return true
			}
		}
		return false
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Align(s.Stretch), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Background(colors.card), s.PaddingLeft(48)).Children(func() {
			ui.For(days, wholeKey[core.CalendarDay], func(day core.CalendarDay) {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(1), s.BorderWidth(0, 0, 0, 1), s.BorderColor(colors.border), s.Padding(6, 0)).Children(func() {
					weekdayColour := colors.faint
					if day.IsToday {
						weekdayColour = colors.primary
					}
					ui.Text(day.WeekdayLabel).Style(textStyle(11, weekdayColour), s.When(func() bool { return day.IsToday }, s.FontWeight(s.Semibold)))
					numberColour := colors.foreground
					circle := s.Of()
					if day.IsToday {
						numberColour = colors.primaryForeground
						circle = s.Background(colors.primary)
					} else if day.IsPast {
						numberColour = colors.faint
					}
					ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), circle).Children(func() {
						ui.Text(day.NumberLabel).Style(textStyle(15, numberColour), s.FontWeight(s.Semibold))
					})
				})
			})
		})
		ui.Show(hasAllDayItems, func() {
			ui.Row().Style(s.Align(s.Stretch), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.PaddingLeft(48)).Children(func() {
				ui.For(days, wholeKey[core.CalendarDay], func(day core.CalendarDay) {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Start), s.Gap(2), s.BorderWidth(0, 0, 0, 1), s.BorderColor(colors.border), s.Padding(2)).Children(func() {
						for _, event := range day.AllDayEvents {
							allDayEvent(event)
						}
						if len(day.Todos) > 0 {
							label := todosLabel(len(day.Todos))
							ui.ButtonBase().Label(label+" on "+day.WeekdayLabel+" "+day.NumberLabel).OnClick(func() { store.goToPage(todoPage) }).Style(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Radius(4), s.Padding(2, 4), s.Hover(s.Background(colors.hover))).Children(func() {
								ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(1.5), s.BorderColor(colors.faint))
								ui.Text(label).Style(textStyle(11.5, colors.mutedForeground))
							})
						}
					})
				})
			})
		})
		hoursScroll := ui.NewScrollState()
		hoursScroll.ScrollTo(0, firstHourShown*hourHeight)
		ui.ScrollView().TrackScroll(hoursScroll).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Height(24*hourHeight), s.Align(s.Stretch)).Children(func() {
				ui.Column().Style(s.Width(48), s.NoShrink(true)).Children(func() {
					for hour := 0; hour < 24; hour++ {
						ui.Column().Style(s.Height(hourHeight), s.Align(s.End), s.PaddingRight(6)).Children(func() {
							if hour > 0 {
								ui.Text(twoDigits(hour)+":00").Style(textStyle(10.5, colors.faint), s.MarginTop(-7))
							}
						})
					}
				})
				ui.For(days, wholeKey[core.CalendarDay], dayColumn)
			})
		})
	})
}

// dayColumn is one day of the week: an empty hour adds an event there when pressed.
func dayColumn(day core.CalendarDay) {
	background := s.Of()
	if day.IsPast {
		background = s.Background(colors.sidebar)
	}
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.BorderWidth(0, 0, 0, 1), s.BorderColor(colors.border), background).Children(func() {
		for hour := 0; hour < 24; hour++ {
			starts := twoDigits(hour) + ":00"
			ui.ButtonBase().Label(fmt.Sprintf("Add an event on %s %s at %d:00", day.WeekdayLabel, day.NumberLabel, hour)).
				OnClick(func() { addEventAt(day.Day, starts) }).
				Style(s.Height(hourHeight), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.Hover(s.Background(colors.hover)))
		}
		for _, event := range day.TimedEvents {
			timedEvent(event)
		}
		for _, meeting := range day.FoundInMail {
			foundMeetingBlock(meeting)
		}
		for _, reminder := range day.Reminders {
			ui.ButtonBase().Label("Reminder: "+reminder.Title+", "+reminder.TimeLabel).OnClick(func() { showTodo(reminder.TodoID) }).Style(
				s.Position(s.Absolute), s.Left(2), s.Right(2), s.Top(float32(reminder.Minute)*minuteHeight-8), s.Direction(s.Horizontal),
				s.Align(s.Center), s.Gap(4), s.Radius(999), s.Background(colors.warnSoft), s.Padding(1, 6)).Children(func() {
				icon("bell", 11, colors.warn)
				ui.Text(reminder.TimeLabel+" "+reminder.Title).Style(textStyle(10.5, colors.warn), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1))
			})
		}
		if day.NowMinute != nil {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(float32(*day.NowMinute)*minuteHeight), s.Height(2),
				s.Background(colors.destructive)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(colors.destructive), s.MarginLeft(-4), s.MarginTop(-3))
			})
		}
	})
}

func timedEvent(event core.ShownEvent) {
	isPicked := func() bool { shown := shownEvent.Get(); return shown != nil && shown.EventID == event.EventID }
	height := max(float32(event.BottomMinute-event.TopMinute)*minuteHeight-2, 16)
	width := 100 / float32(max(event.LaneCount, 1))
	colour := s.Hex(event.Colour)
	label := event.Title + ", " + event.TimeLabel
	if event.Location != "" {
		label += ", " + event.Location
	}
	ui.ButtonBase().Label(label).OnClick(func() { showEvent(event.EventID) }).Style(
		s.Position(s.Absolute), s.Top(float32(event.TopMinute)*minuteHeight+1), s.Height(height), s.Left(s.Percent(float32(event.Lane)*width)),
		s.Width(s.Percent(width-1)), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start), s.Overflow(s.Clip), s.Radius(6), s.Padding(2, 6),
		s.Background(colour.Alpha(0.13)), s.When(isPicked, s.Background(colour.Alpha(0.25))), s.Hover(s.Opacity(0.9)),
	).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(colour))
		ui.Row().Style(s.Gap(4)).Children(func() {
			ui.Text(event.Title).Style(textStyle(11.5, colors.foreground), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1))
			if event.IsFromEmail {
				icon("mail", 10, colors.mutedForeground)
			}
			if event.Repeats {
				icon("repeat", 10, colors.mutedForeground)
			}
		})
		if height > 30 {
			ui.Row().Style(s.Gap(4)).Children(func() {
				detail := event.TimeLabel
				if event.Location != "" {
					detail += " · " + event.Location
				}
				ui.Text(detail).Style(textStyle(10.5, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
				if event.IsStarting && event.JoinAddress != nil {
					ui.ButtonBase().Label("Join "+event.Title).OnClick(func() { join(event) }).Style(s.Radius(5), s.Background(colors.primary),
						s.Padding(1, 6), s.Hover(s.Opacity(0.9))).Children(func() {
						ui.Text("Join").Style(textStyle(10.5, colors.primaryForeground), s.FontWeight(s.Semibold))
					})
				}
			})
		}
	})
}

// foundMeetingBlock is a meeting an email invites to, drawn dashed where it would go: Add or Ignore.
func foundMeetingBlock(meeting core.FoundMeeting) {
	height := max(float32(meeting.BottomMinute-meeting.TopMinute)*minuteHeight-2, 52)
	ui.Column().Style(s.Position(s.Absolute), s.Left(2), s.Right(2), s.Top(float32(meeting.TopMinute)*minuteHeight+1), s.Height(height), s.Gap(2),
		s.Overflow(s.Clip), s.Radius(6), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(colors.primary.Alpha(0.6)), s.Background(colors.card),
		s.Padding(4, 6)).Children(func() {
		ui.Row().Style(s.Gap(4)).Children(func() {
			icon("mail", 10, colors.primary)
			ui.Text("From "+meeting.SenderName).Style(textStyle(10.5, colors.primary), s.SingleLine(true))
		})
		ui.Text(meeting.Title).Style(textStyle(11.5, colors.foreground), s.FontWeight(s.Semibold), s.SingleLine(true))
		detail := meeting.TimeLabel
		if meeting.Location != "" {
			detail += " · " + meeting.Location
		}
		ui.Text(detail).Style(textStyle(10.5, colors.mutedForeground), s.SingleLine(true))
		ui.Spacer()
		ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
			button("Add "+meeting.Title+" to the calendar", func() { addInvitationToCalendar(meeting.InvitationID) }, buttonOptions{shortLabel: "Add", look: primary})
			button("Ignore", func() { ignoreInvitation(meeting.InvitationID) }, buttonOptions{look: quiet})
		})
	})
}

func allDayEvent(event core.ShownEvent) {
	ui.ButtonBase().Label(event.Title+", all day").OnClick(func() { showEvent(event.EventID) }).Style(s.Radius(4), s.Padding(2, 6),
		s.Background(s.Hex(event.Colour).Alpha(0.2))).Children(func() {
		ui.Text(event.Title).Style(textStyle(11.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
	})
}

func monthGrid() {
	weeks := func() [][]core.CalendarDay {
		days := calendarScreen.Get().Days
		found := [][]core.CalendarDay{}
		for start := 0; start+7 <= len(days); start += 7 {
			found = append(found, days[start:start+7])
		}
		return found
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Background(colors.card)).Children(func() {
			ui.Dynamic(func() {
				days := calendarScreen.Get().Days
				for index := 0; index < 7 && index < len(days); index++ {
					ui.Text(days[index].WeekdayLabel).Style(textStyle(11, colors.faint), s.Grow(1), s.Basis(0), s.TextAlign(s.Center), s.Padding(6, 0))
				}
			})
		})
		ui.Dynamic(func() {
			for _, week := range weeks() {
				ui.Row().Style(s.Grow(1), s.Basis(0), s.Align(s.Stretch), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border)).Children(func() {
					for index, day := range week {
						monthDay(day, index == 0)
					}
				})
			}
		})
	})
}

func monthDay(day core.CalendarDay, isFirst bool) {
	events := append(append([]core.ShownEvent{}, day.AllDayEvents...), day.TimedEvents...)
	hiddenCount := len(events) + len(day.Todos) - eventsShownInMonthDay
	border := float32(1)
	if isFirst {
		border = 0
	}
	background := s.Of()
	if !day.IsInMonth {
		background = s.Background(colors.sidebar)
	}
	view := core.CalendarView{Kind: "week", Day: day.Day}
	ui.ButtonBase().Label(fmt.Sprintf("%s %s, %d events", day.WeekdayLabel, day.NumberLabel, len(events))).Description("Opens its week").
		OnClick(func() { changeCalendarView(view) }).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Stretch),
		s.Gap(2), s.BorderWidth(0, 0, 0, border), s.BorderColor(colors.border), s.Padding(4), background, s.Hover(s.Background(colors.hover))).Children(func() {
		numberColour := colors.foreground
		circle := s.Of()
		if day.IsToday {
			numberColour, circle = colors.primaryForeground, s.Background(colors.primary)
		} else if !day.IsInMonth {
			numberColour = colors.faint
		}
		ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), circle).Children(func() {
			ui.Text(day.NumberLabel).Style(textStyle(12, numberColour), s.FontWeight(s.Medium))
		})
		for index, event := range events {
			if index == eventsShownInMonthDay {
				break
			}
			ui.Row().Style(s.Gap(4)).Children(func() {
				dot(6, s.Hex(event.Colour))
				ui.Text(event.Title).Style(textStyle(11, colors.foreground), s.SingleLine(true), s.Grow(1))
			})
		}
		for index, todo := range day.Todos {
			if index >= eventsShownInMonthDay-len(events) {
				break
			}
			ui.Row().Style(s.Gap(4)).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.BorderWidth(1), s.BorderColor(s.Hex(todo.Colour)))
				ui.Text(todo.Title).Style(textStyle(11, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
			})
		}
		if hiddenCount > 0 {
			ui.Text(itoa(hiddenCount) + " more").Style(textStyle(10.5, colors.faint))
		}
	})
}

// clockOn turns "09:30" into a time, for the time fields.
func clockOn(clock string) time.Time {
	parsed, err := time.Parse(timeLayout, clock)
	if err != nil {
		return time.Date(2000, 1, 1, 9, 0, 0, 0, time.Local)
	}
	return time.Date(2000, 1, 1, parsed.Hour(), parsed.Minute(), 0, 0, time.Local)
}
