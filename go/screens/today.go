package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// agendaLength is how many events the agenda shows before "Open the calendar".
const agendaLength = 8

func sectionsForNow(today core.TodayScreen) []core.TodaySection {
	sections := []core.TodaySection{}
	for _, section := range today.NeedsYou {
		if section.Title != "To read" {
			sections = append(sections, section)
		}
	}
	return sections
}

func mailToRead(today core.TodayScreen) []core.TodayRow {
	for _, section := range today.NeedsYou {
		if section.Title == "To read" {
			return section.Rows
		}
	}
	return nil
}

func countForNow(today core.TodayScreen) int {
	count := len(today.NotSent) + len(today.SignedOut) + len(today.NoReplyYet) + len(today.TodosAndReminders) + min(len(today.NewSenders), newSendersInUpNext+1)
	for _, section := range sectionsForNow(today) {
		count += len(section.Rows)
	}
	return count
}

// todayView is the date in the header, then one "Up next" queue beside a column with the
// agenda, the new senders and the bundles.
func todayView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader(func() string { return store.today.Get().DateTitle },
			func() string { return store.today.Get().Greeting + " · " + store.today.Get().Summary }, nil)
		size := ui.Current().Size()
		ui.ScrollView().TrackScroll(keptScroll("today")).Style(s.Grow(1)).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Align(s.Start), s.Gap(16), s.Padding(20, 20, 40, 20)).Children(func() {
				ui.Column().Style(s.MinWidth(380), s.MaxWidth(680), s.Grow(1), s.Basis(460)).Children(upNext)
				ui.Column().Style(s.MinWidth(280), s.Grow(1), s.Basis(280), s.Gap(16), s.Dynamic(func() s.Attr {
					if size.Get().Width >= 1000 {
						return s.MaxWidth(320)
					}
					return s.MaxWidth(680)
				})).Children(func() {
					agenda()
					ui.Show(func() bool { return len(store.today.Get().Bundles) > 0 }, func() {
						titledCard("Bundles", nil, nil, func() {
							ui.For(func() []core.BundleCard { return store.today.Get().Bundles }, wholeKey[core.BundleCard], bundleItem)
						})
					})
				})
			})
		})
	})
}

func upNext() {
	titledCard("Up next", nil, nil, func() {
		ui.Dynamic(func() {
			today := store.today.Get()
			if count := countForNow(today); count > 0 {
				groupLabel("Now", count)
				for _, email := range today.NotSent {
					draftID := email.DraftID
					upNextItem(upNextRow{
						lead:            func() { kindMark("warning", colors.destructive.Alpha(0.1), colors.destructive) },
						title:           email.Subject,
						detail:          email.SendProblem,
						detailIsProblem: true,
						onOpen:          func() { openComposer(draftID) },
						actions: func() {
							button("Open", func() { openComposer(draftID) }, buttonOptions{look: primary})
						},
					})
				}
				for _, connection := range today.SignedOut {
					upNextItem(upNextRow{
						lead:            func() { kindMark("warning", colors.destructive.Alpha(0.1), colors.destructive) },
						title:           connection.Name + " is disconnected",
						detail:          connection.Problem,
						detailIsProblem: true,
						onOpen:          func() { store.goToPage(connectionsPage) },
						actions: func() {
							button("Reconnect", func() { store.goToPage(connectionsPage) }, buttonOptions{look: primary,
								hint: "Open Connections to connect " + connection.Name + " again"})
						},
					})
				}
				for index, sender := range today.NewSenders {
					if index == newSendersInUpNext {
						more := len(today.NewSenders) - index
						upNextItem(upNextRow{
							lead:   func() { kindMark("people", colors.warnSoft, colors.warn) },
							title:  itoa(more) + " more new senders",
							detail: "Waiting to be let in",
							onOpen: func() { store.goToPage(newSendersPage) },
							actions: func() {
								button("Review", func() { store.goToPage(newSendersPage) }, buttonOptions{look: primary})
							},
						})
						break
					}
					newSenderItem(sender)
				}
				for _, section := range sectionsForNow(today) {
					for _, row := range section.Rows {
						mailItem(row, "reply")
					}
				}
				for _, sent := range today.NoReplyYet {
					sent := sent
					upNextItem(upNextRow{
						lead:            func() { kindMark("later", colors.warnSoft, colors.warn) },
						title:           sent.Recipients,
						titleNote:       sent.Subject,
						detail:          "No reply yet",
						detailIsWaiting: true,
						timeLabel:       sent.TimeLabel,
						onOpen:          func() { store.showConversation(sent.ConversationID) },
						actions: func() {
							button("Done", func() { store.perform(core.UserAction{Type: "stopFollowingUp", MessageID: sent.MessageID}) },
								buttonOptions{hint: "No more reminders for this email"})
							button("Follow up", func() { writeEmail(core.NewDraft{Type: "reply", MessageID: sent.MessageID}) },
								buttonOptions{look: primary})
						},
					})
				}
				for _, plan := range today.TodosAndReminders {
					planItem(plan, today)
				}
			}
			for _, day := range today.ComingDays {
				groupLabel(day.Heading, len(day.Plans))
				for _, plan := range day.Plans {
					planItem(plan, today)
				}
			}
			if len(today.WithoutADate) > 0 {
				groupLabel("No date", len(today.WithoutADate))
				for _, plan := range today.WithoutADate {
					planItem(plan, today)
				}
			}
			if rows := mailToRead(today); len(rows) > 0 {
				groupLabel("Unread", len(rows))
				for _, row := range rows {
					mailItem(row, "read")
				}
				if len(rows) == core.MostRowsPerSection {
					ui.ButtonBase().Label("Open the inbox").OnClick(func() { store.goToPage(inboxPage) }).Style(s.Padding(10, 16),
						s.Hover(s.Background(colors.hover))).Children(func() {
						ui.Text("Open the inbox for the rest").Style(textStyle(13, colors.mutedForeground))
					})
				}
			}

			if today.Summary == "Nothing needs you right now" && len(today.ComingDays) == 0 && len(today.WithoutADate) == 0 {
				ui.Text("All done. Enjoy the quiet.").Style(s.Padding(32), s.TextAlign(s.Center), s.TextColor(colors.mutedForeground))
			}
		})
	})
}

func groupLabel(text string, count int) {
	ui.Row().Style(s.Gap(8), s.Padding(12, 16, 6, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border)).Children(func() {
		ui.Text(text).Style(textStyle(12.5, colors.mutedForeground), s.FontWeight(s.Medium))
		ui.Text(itoa(count)).Style(textStyle(12.5, colors.faint))
	})
}

type upNextRow struct {
	lead            func()
	title           string
	titleNote       string
	detail          string
	detailIsProblem bool
	detailIsWaiting bool
	// source is the service an imported to-do came from, shown as its badge before the detail.
	source        string
	timeLabel     string
	timeIsOverdue bool
	onOpen        func()
	actions       func()
}

// upNextItem is a row of Up next. Its buttons show while the pointer is over it, in place of its time.
func upNextItem(row upNextRow) {
	detailColor := colors.mutedForeground
	if row.detailIsProblem {
		detailColor = colors.destructive
	} else if row.detailIsWaiting {
		detailColor = colors.warn
	}
	label := row.title + ", " + row.titleNote + " " + row.detail
	if row.timeLabel != "" {
		label += ", " + row.timeLabel
	}
	ui.Row().Group().Style(s.Gap(12), s.Padding(8, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border),
		s.Hover(s.Background(colors.hover))).Children(func() {
		ui.Column().Style(s.Width(28), s.Align(s.Center)).Children(row.lead)
		ui.ButtonBase().Label(label).OnClick(row.onOpen).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Radius(6)).Children(func() {
			ui.Spans(append(titleSpans(row.title),
				ui.Span{Text: noteText(row.titleNote), Style: s.Of(s.FontWeight(s.Regular), s.TextColor(colors.mutedForeground))})).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(colors.foreground), s.SingleLine(true))
			if row.source == "" {
				ui.Text(row.detail).Style(textStyle(12.5, detailColor), s.SingleLine(true))
			} else {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					serviceBadge(row.source, 16)
					ui.Text(row.detail).Style(textStyle(12.5, detailColor), s.SingleLine(true))
				})
			}
		})
		if row.timeLabel != "" {
			timeColor := colors.faint
			if row.timeIsOverdue {
				timeColor = colors.destructive
			}
			ui.Text(row.timeLabel).Style(s.Font("monospace"), textStyle(12, timeColor), s.NoWrap(true), s.GroupHover(s.Opacity(0)))
		}
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(12), s.Opacity(0),
			s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
			ui.Row().Style(s.Gap(4), s.Radius(10), s.Background(colors.card), s.Padding(4)).Children(row.actions)
		})
	})
}

func noteText(note string) string {
	if note == "" {
		return ""
	}
	return "  " + note
}

// kindMark is the round coloured mark in front of a reminder, a sent email waiting for a reply,
// or one that wasn't sent.
func kindMark(iconName string, background s.Color, color s.Color) {
	ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.Background(background), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() { icon(iconName, 15, color) })
}

func optionalText(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

func mailItem(row core.TodayRow, mainAction string) {
	conversationID := row.ConversationID
	mainLabel := "Reply"
	if mainAction == "read" {
		mainLabel = "Read"
	}
	upNextItem(upNextRow{
		lead:      func() { avatar(row.Title, 28, optionalText(row.SenderLogo)) },
		title:     row.Title,
		detail:    row.Detail,
		timeLabel: row.TimeLabel,
		onOpen:    func() { store.showConversation(conversationID) },
		actions: func() {
			laterPopover(conversationID, quiet)
			button("Done", func() { store.perform(core.UserAction{Type: "archiveConversation", ConversationID: conversationID}) },
				buttonOptions{look: quiet, hint: "Archive"})
			button(mainLabel, func() { store.showConversation(conversationID) }, buttonOptions{look: primary})
		},
	})
}

// planItem is a to-do due today or before, or one of today's reminders: tick it off or move it on.
func planItem(plan core.PlanRow, today core.TodayScreen) {
	markDone := func() { store.perform(core.UserAction{Type: "markTodoDone", TodoID: plan.ID}) }
	moveOn := func() {
		if plan.IsReminder {
			store.perform(core.UserAction{Type: "remindAgainAt", TodoID: plan.ID, At: today.InAnHour, TimeLabel: today.InAnHourLabel})
		} else {
			store.perform(core.UserAction{Type: "moveTodoToDay", TodoID: plan.ID, Day: today.Tomorrow, DayLabel: "Tomorrow"})
		}
	}
	detail := plan.Detail
	timeLabel := plan.TimeLabel
	if plan.IsOverdue {
		detail = "Overdue · " + plan.Detail
		timeLabel = ""
	}
	moveLabel := "Tomorrow"
	if plan.IsReminder {
		moveLabel = "In 1 hour"
	}
	if opensOnItsOwnPage(plan.Source) {
		// Done in its own app, from its page: the badge says where it lives.
		upNextItem(upNextRow{
			lead:            func() { serviceBadge(plan.Source, 28) },
			title:           plan.Title,
			detail:          detail,
			detailIsProblem: plan.IsOverdue,
			timeLabel:       timeLabel,
			onOpen:          func() { showWorkItem(plan.ID) },
			actions: func() {
				button(moveLabel, moveOn, buttonOptions{look: quiet})
				button("Open", func() { showWorkItem(plan.ID) }, buttonOptions{look: primary})
			},
		})
		return
	}
	upNextItem(upNextRow{
		lead: func() {
			if plan.IsReminder {
				kindMark("bell", colors.warnSoft, colors.warn)
			} else {
				doneCheck(false, "#a59d91", "Tick off "+plan.Title, func(bool) { markDone() }, 18)
			}
		},
		title:           plan.Title,
		detail:          detail,
		source:          plan.Source,
		detailIsProblem: plan.IsOverdue,
		timeLabel:       timeLabel,
		onOpen:          func() { showTodo(plan.ID) },
		actions: func() {
			deleteTodoButton(plan.ID, plan.Title)
			button(moveLabel, moveOn, buttonOptions{look: quiet})
			button("Done", markDone, buttonOptions{look: primary})
		},
	})
}

func agenda() {
	titledCard("Agenda", nil, func() {
		button("Open the calendar", func() { store.goToPage(calendarPage) }, buttonOptions{look: quiet, shortLabel: "Week"})
	}, func() {
		ui.Column().Style(s.Padding(6, 0)).Children(func() {
			ui.Dynamic(func() {
				events := store.today.Get().ComingUp
				if len(events) > agendaLength {
					events = events[:agendaLength]
				}
				for index, event := range events {
					showHeading := event.DayHeading != "Today"
					if index > 0 {
						showHeading = events[index-1].DayHeading != event.DayHeading
					}
					if showHeading {
						ui.Text(event.DayHeading).Style(s.Padding(12, 16, 4, 16), textStyle(12, colors.mutedForeground))
					}
					agendaItem(event)
				}
				if len(events) == 0 {
					ui.Text("Nothing in the next two weeks.").Style(s.Padding(12, 16), textStyle(12.5, colors.mutedForeground))
				}
			})
		})
	})
}

// agendaItem is an event, or one found in an email that Add puts in the calendar.
func agendaItem(event core.ComingUpEvent) {
	ui.Row().Style(s.Align(s.Start), s.Gap(12), s.Padding(6, 16)).Children(func() {
		ui.ButtonBase().Label(event.Title+", "+event.DayHeading+" "+event.TimeLabel).OnClick(func() {
			if event.InvitationID == nil {
				showEvent(event.EventID)
			}
		}).Style(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.Gap(12), s.Radius(6)).Children(func() {
			ui.Text(event.TimeLabel).Style(s.Width(44), s.PaddingTop(1), s.TextAlign(s.End), s.Font("monospace"),
				textStyle(12, colors.mutedForeground), s.NoShrink(true))
			if event.InvitationID != nil {
				ui.Box().Style(s.Width(3), s.BorderWidth(0, 0, 0, 3), s.BorderStyle(s.Dashed), s.BorderColor(s.Hex(event.Colour)))
			} else {
				ui.Box().Style(s.Width(3), s.Radius(2), s.Background(s.Hex(event.Colour)))
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(event.Title).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
				detail := event.Detail
				if event.MeetingService != "" && !strings.Contains(detail, event.MeetingService) {
					detail = strings.TrimPrefix(detail+" · "+event.MeetingService, " · ")
				}
				ui.Text(detail).Style(textStyle(12, colors.mutedForeground), s.SingleLine(true))
				if event.InvitationID != nil {
					invitationID := *event.InvitationID
					ui.Row().Style(s.PaddingTop(6)).Children(func() {
						button("Add "+event.Title+" to the calendar", func() { addInvitationToCalendar(invitationID) },
							buttonOptions{look: soft, shortLabel: "Add"})
					})
				}
			})
		})
		if event.JoinAddress != nil && event.DayHeading == "Today" {
			look := soft
			if event.IsStarting {
				look = primary
			}
			shown := core.ShownEvent{EventID: event.EventID, Title: event.Title, JoinAddress: event.JoinAddress}
			button("Join "+event.Title, func() { join(shown) }, buttonOptions{look: look, shortLabel: "Join"})
		}
	})
}

// newSendersCard is who wrote for the first time, in one line, and Review to let them in or block them.
// newSendersInUpNext: more new senders than this show as one row that opens New senders.
const newSendersInUpNext = 3

// newSenderItem is someone writing for the first time, to let in or block; opening it shows them in New senders.
func newSenderItem(sender core.NewSender) {
	address := sender.SenderAddress
	upNextItem(upNextRow{
		lead:            func() { avatar(sender.SenderName, 28, "") },
		title:           sender.SenderName,
		titleNote:       sender.Subject,
		detail:          "New sender, waiting to be let in",
		detailIsWaiting: true,
		timeLabel:       sender.TimeLabel,
		onOpen: func() {
			newSenderToShowFirst.Set(address)
			store.goToPage(newSendersPage)
		},
		actions: func() {
			button("Block", func() { store.perform(core.UserAction{Type: "blockSender", SenderAddress: address}) },
				buttonOptions{look: quiet, hint: "Hides all their mail"})
			button("Allow", func() { store.perform(core.UserAction{Type: "allowSender", SenderAddress: address}) },
				buttonOptions{look: primary, hint: "Their mail goes to the inbox"})
		},
	})
}

// bundleItem is a bundle as one row: how many, from whom; it opens the bundle, Clear archives it.
func bundleItem(bundle core.BundleCard) {
	iconName := "newsletter"
	if bundle.Bundle == "notifications" {
		iconName = "bell"
	}
	ui.Row().Group().Style(s.Gap(12), s.Padding(10, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border),
		s.Hover(s.Background(colors.hover))).Children(func() {
		ui.ButtonBase().Label("Open "+bundle.Name).Description(itoa(bundle.ConversationCount)+" from "+bundle.Senders).
			OnClick(func() { showBundle(&bundle.Bundle) }).
			Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Grow(1), s.Gap(12)).Children(func() {
			icon(iconName, 15, colors.mutedForeground)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(itoa(bundle.ConversationCount)+" "+strings.ToLower(bundle.Name)).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium))
				ui.Text(bundle.Senders).Style(textStyle(12, colors.mutedForeground), s.SingleLine(true))
			})
		})
		ui.Box().Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
			button("Clear", func() { store.perform(core.UserAction{Type: "archiveBundle", Bundle: bundle.Bundle}) },
				buttonOptions{look: quiet, hint: "Archive every " + strings.ToLower(bundle.Name) + " email in the inbox"})
		})
	})
}

// doneCheck is the round box that ticks off a to-do, a step or a reminder, in its list's colour.
func doneCheck(isDone bool, colour string, label string, onChange func(bool), size float32) ui.Element {
	if isDone {
		label += ", done"
	}
	background := s.Transparent
	if isDone {
		background = s.Hex(colour)
	}
	return ui.ButtonBase().Label(label).Checked(isDone).OnClick(func() { onChange(!isDone) }).Style(
		s.Width(size), s.Height(size), s.Radius(size/2), s.BorderWidth(1.6), s.BorderColor(s.Hex(colour)),
		s.Background(background), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		if isDone {
			icon("done", size-6, colors.primaryForeground)
		}
	})
}
