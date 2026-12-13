package screens

// The calendar's grids: a week of hours with timed events, all-day events and the meetings found
// in emails, or a month of days.

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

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
				todayTint := s.Of()
				if day.IsToday {
					todayTint = s.Background(colors.muted)
				}
				ui.Column().Style(s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(1), s.BorderWidth(0, 0, 0, 1), s.BorderColor(colors.border), s.Padding(6, 0), todayTint).Children(func() {
					weekdayColour := colors.mutedForeground
					if day.IsToday {
						weekdayColour = colors.foreground
					}
					ui.Text(day.WeekdayLabel).Style(textStyle(11, weekdayColour), s.When(func() bool { return day.IsToday }, s.FontWeight(s.Semibold)))
					numberColour := colors.foreground
					circle := s.Of()
					if day.IsToday {
						numberColour = colors.primaryForeground
						circle = s.Background(colors.primary)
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
	if day.IsToday {
		background = s.Background(colors.muted)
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
				ui.Text(reminder.TimeLabel+" "+shownTitle(reminder.Title)).Style(textStyle(10.5, colors.warn), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1))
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
	if day.IsToday {
		background = s.Background(colors.muted)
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
				ui.Text(shownTitle(todo.Title)).Style(textStyle(11, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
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
