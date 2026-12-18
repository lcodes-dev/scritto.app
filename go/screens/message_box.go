package screens

// One email in a conversation: folded to a line, or open with its warnings, attachments,
// meeting, body and what to do with it.

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// messageBox is one email of the conversation in its own box: folded, its sender and first words;
// open, all of it with its own Reply and Forward. Pressing the names shows everyone's address
// in their place (or hides it); the rest of the header folds it.
func messageBox(message core.ConversationMessage) {
	open := func() *core.ShownMessage {
		if messageIsOpen(message.MessageID) {
			return openMessage(message.MessageID)
		}
		return nil
	}
	dimmed := func() bool { return !matchesFilters(message) }
	showsAddresses := func() bool { return open() != nil && slices.Contains(messagesWithAddresses.Get(), message.MessageID) }
	sender := func() string {
		if shownMessage := open(); shownMessage != nil {
			for _, line := range shownMessage.AddressLines {
				if line.Label == "From" {
					return strings.Join(line.People, ", ")
				}
			}
		}
		return message.SenderName
	}
	toggleAddresses := func() {
		id := message.MessageID
		if showsAddresses() {
			messagesWithAddresses.Set(without(messagesWithAddresses.Peek(), id))
			return
		}
		if !messageIsOpen(id) {
			toggleMessage(id)
		}
		messagesWithAddresses.Set(append(slices.Clone(messagesWithAddresses.Peek()), id))
	}
	fold := func() { toggleMessage(message.MessageID) }
	ui.Column().Style(cardStyle(), s.Align(s.Stretch), s.When(dimmed, s.Opacity(0.35))).Children(func() {
		ui.Row().Style(s.Align(s.Stretch)).Children(func() {
			ui.ButtonBase().Label(func() string {
				label := message.SenderName + ", " + message.TimeLabel
				if message.IsUnread {
					label = "Unread. " + label
				}
				if open() != nil {
					label += ", open"
				}
				return label
			}).OnClick(fold).Style(s.Justify(s.Start), s.Padding(14, 12, 12, 20)).Children(func() {
				ui.Dynamic(func() {
					logo := ""
					if shownMessage := open(); shownMessage != nil {
						logo = optionalText(shownMessage.BrandLogo)
					}
					avatar(message.SenderName, 34, logo)
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.PaddingTop(14)).Children(func() {
				ui.Row().Style(s.Align(s.Stretch)).Children(func() {
					ui.ButtonBase().Label(func() string {
						if showsAddresses() {
							return "Hide the addresses"
						}
						return "Show the addresses"
					}).OnClick(toggleAddresses).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.MinWidth(0), s.Shrink(1), s.Gap(6),
						s.Margin(0, -4), s.Padding(0, 4), s.Radius(6), s.Hover(s.Background(colors.hover))).Children(func() {
						if message.IsUnread {
							dot(8, colors.primary)
						}
						ui.Text(func() string {
							if showsAddresses() {
								return sender()
							}
							return message.SenderName
						}).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Semibold), s.SingleLine(true), s.Shrink(1))
					})
					ui.ButtonBase().Label(func() string {
						if open() != nil {
							return "Fold"
						}
						return "Open"
					}).OnClick(fold).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Grow(1), s.Gap(6), s.Padding(0, 20, 0, 12)).Children(func() {
						ui.Show(func() bool { return open() != nil && open().SenderIsVerified }, func() {
							ui.Box().Role(ui.RoleImage).Label("Verified sender").Children(func() { icon("verified", 14, colors.primary) })
						})
						if len(message.AttachmentNames) > 0 {
							icon("attachment", 13, colors.faint)
						}
						ui.Text(func() string {
							if open() != nil {
								return message.DateLabel
							}
							return message.TimeLabel
						}).Style(textStyle(12, colors.faint))
					})
				})
				ui.Dynamic(func() {
					shownMessage := open()
					if shownMessage == nil {
						ui.ButtonBase().Label(message.Preview).OnClick(fold).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4), s.Padding(2, 20, 12, 0)).Children(func() {
							ui.Text(message.Preview).Style(textStyle(emailTextSize, colors.mutedForeground), s.SingleLine(true))
							if len(message.AttachmentNames) > 0 {
								ui.Box().Style(s.PaddingTop(4)).Children(func() { attachmentPills(message.AttachmentNames, message.MessageID) })
							}
						})
						return
					}
					ui.Row().Style(s.Align(s.Stretch)).Children(func() {
						ui.ButtonBase().Label(func() string {
							if showsAddresses() {
								return "Hide the addresses"
							}
							return "Show the addresses"
						}).OnClick(toggleAddresses).Style(s.Direction(s.Vertical), s.Align(s.Start), s.MinWidth(0), s.Shrink(1), s.Gap(2),
							s.Margin(2, -4, 12, -4), s.Padding(0, 4), s.Radius(6), s.Hover(s.Background(colors.hover))).Children(func() {
							ui.Dynamic(func() {
								if !showsAddresses() {
									ui.Text("to "+message.Recipients).Style(textStyle(emailTextSize, colors.mutedForeground), s.SingleLine(true))
									return
								}
								for _, line := range shownMessage.AddressLines {
									if line.Label != "From" {
										ui.Text(strings.ToLower(line.Label) + " " + strings.Join(line.People, ", ")).Style(textStyle(13, colors.mutedForeground))
									}
								}
							})
						})
						ui.ButtonBase().Label("Fold").OnClick(fold).Style(s.MinHeight(12), s.Grow(1))
					})
				})
			})
		})
		ui.Dynamic(func() {
			if shownMessage := open(); shownMessage != nil {
				openMessageView(*shownMessage)
			}
		})
	})
}

// matchesFilters: the emails that don't match what the list was narrowed by show greyed.
func matchesFilters(message core.ConversationMessage) bool {
	if !matchesConversationFind(message) {
		return false
	}
	chosen := store.filters.Get()
	if words := inboxSearchWords(); len(words) > 0 && !hasSearchWords(message, words) {
		return false
	}
	if chosen.OnlyWithAttachments && len(message.AttachmentNames) == 0 {
		return false
	}
	if chosen.OnlyUnread && !message.IsUnread {
		return false
	}
	if len(chosen.People) > 0 {
		for _, person := range chosen.People {
			if slices.Contains(message.Addresses, strings.ToLower(person)) {
				return true
			}
		}
		return false
	}
	return true
}

// openMessageView is the open email: warnings, attachments, the body, and what to do with it.
func openMessageView(message core.ShownMessage) {
	ui.Column().Style(s.Gap(12), s.Padding(0, 20, 14, 20)).Children(func() {
		if len(message.PhishingHints) > 0 {
			ui.Column().Role(ui.RoleAlert).Style(s.Gap(4), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.warn.Alpha(0.4)),
				s.Background(colors.warnSoft), s.Padding(8, 12)).Children(func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					icon("warning", 15, colors.warn)
					ui.Text("This email may not be from who it says").Style(textStyle(13, colors.foreground), s.FontWeight(s.Semibold))
				})
				for _, hint := range message.PhishingHints {
					ui.Text(hint).Style(textStyle(12.5, colors.mutedForeground), s.PaddingLeft(23))
				}
			})
		}
		if len(message.AttachmentNames) > 0 {
			ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
				for index, name := range message.AttachmentNames {
					attachmentCard(name, message.MessageID, index)
				}
				if len(message.AttachmentNames) > 1 {
					button("Download all as a zip file", func() { saveAttachmentsAsZip(message.MessageID) },
						buttonOptions{shortLabel: "Download all", look: quiet, hint: "Saves them in one zip file in Downloads"})
				}
			})
		}
		ui.Show(func() bool { return message.HasRemoteImages && !imagesAreLoadedIn(message.MessageID) }, func() { remoteImagesBar(message) })
		ui.DynamicOn(func() string { return withSearchWordsMarked(bodyHTMLOf(message)) }, func(bodyHTML string) { emailBody(message.MessageID, bodyHTML) })
		if message.Meeting != nil {
			meetingCard(message.MessageID, *message.Meeting)
		}
		ui.Row().Style(s.Gap(4), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.PaddingTop(10)).Children(func() {
			button("Reply to this email", func() { writeEmail(core.NewDraft{Type: "reply", MessageID: message.MessageID}) },
				buttonOptions{shortLabel: "Reply", icon: "reply", look: quiet})
			button("Reply to everyone on this email", func() {
				writeEmail(core.NewDraft{Type: "reply", MessageID: message.MessageID, ToEveryone: true})
			}, buttonOptions{shortLabel: "Reply all", look: quiet})
			button("Forward this email", func() { writeEmail(core.NewDraft{Type: "forward", MessageID: message.MessageID}) },
				buttonOptions{shortLabel: "Forward", icon: "forward", look: quiet})
		})
	})
}

// remoteImagesBar: images from other websites wait until asked for, as they can tell the sender the email was read.
func remoteImagesBar(message core.ShownMessage) {
	messageID := message.MessageID
	isLoading := func() bool { return slices.Contains(imagesBeingLoaded.Get(), messageID) }
	hasFailed := func() bool { return slices.Contains(imagesThatFailed.Get(), messageID) }
	ui.Row().Style(s.Gap(10), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.background), s.Padding(8, 12)).Children(func() {
		ui.Dynamic(func() {
			if isLoading() {
				icon("sync", 15, colors.primary)
			} else {
				icon("image", 15, colors.mutedForeground)
			}
		})
		ui.Text(func() string {
			if isLoading() {
				return "Loading images…"
			}
			if hasFailed() {
				return "Couldn't load the images. Check the connection and try again."
			}
			return "Images are hidden, so the sender can't tell you opened this."
		}).Style(s.FontSize(12.5), s.Grow(1), s.Dynamic(func() s.Attr {
			if hasFailed() {
				return s.TextColor(colors.destructive)
			}
			return s.TextColor(colors.mutedForeground)
		}))
		ui.Show(func() bool { return !isLoading() }, func() {
			ui.Dynamic(func() {
				label := "Load images"
				if hasFailed() {
					label = "Try again"
				}
				button(label, func() { loadImagesIn(messageID) }, buttonOptions{icon: "image"})
			})
			button("Always for "+message.SenderName, func() {
				store.perform(core.UserAction{Type: "alwaysLoadImagesFromSender", SenderAddress: message.SenderAddress})
				loadImagesIn(messageID)
			}, buttonOptions{look: quiet})
		})
	})
}

func imagesAreLoadedIn(messageID string) bool {
	_, ok := bodiesWithImages.Get()[messageID]
	return ok
}

func loadImagesIn(messageID string) {
	if slices.Contains(imagesBeingLoaded.Peek(), messageID) {
		return
	}
	imagesBeingLoaded.Set(append(slices.Clone(imagesBeingLoaded.Peek()), messageID))
	imagesThatFailed.Set(without(imagesThatFailed.Peek(), messageID))
	body := ""
	store.inBackground(func() error {
		var err error
		body, err = store.scritto.ReadMessageBodyWithImages(messageID)
		return err
	}, func(problem string) {
		if problem != "" {
			imagesThatFailed.Set(append(slices.Clone(imagesThatFailed.Peek()), messageID))
		} else {
			bodies := map[string]string{}
			for id, other := range bodiesWithImages.Peek() {
				bodies[id] = other
			}
			bodies[messageID] = body
			bodiesWithImages.Set(bodies)
		}
		imagesBeingLoaded.Set(without(imagesBeingLoaded.Peek(), messageID))
	})
}

// meetingCard is a meeting the email invites to, found on this computer. When the person is among
// the attendees it is answered with Accept, Maybe or Decline; otherwise Add puts it in the calendar.
func meetingCard(messageID string, meeting core.MeetingInEmail) {
	ui.Row().Style(s.AlignSelf(s.Start), s.Gap(12), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(8, 8, 8, 12)).Children(func() {
		icon("calendar", 15, colors.primary)
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(meeting.Title).Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium))
			detail := meeting.WhenLabel
			if meeting.Location != "" {
				detail += " · " + meeting.Location
			}
			ui.Text(detail).Style(textStyle(12, colors.mutedForeground))
		})
		switch {
		case meeting.IsCancelled:
			ui.Text("Cancelled").Style(textStyle(12.5, colors.destructive), s.SingleLine(true), s.Padding(0, 4, 0, 8))
			if meeting.EventID != "" {
				button("Remove from calendar", func() {
					store.perform(core.UserAction{Type: "deleteEvent", EventID: meeting.EventID})
					readMessageAgain(messageID)
				}, buttonOptions{look: quiet})
			}
		case meeting.CanAnswer:
			answers := []struct{ label, answer string }{{"Accept", "accepted"}, {"Maybe", "tentative"}, {"Decline", "declined"}}
			for _, choice := range answers {
				options := buttonOptions{}
				if choice.answer == meeting.Answer {
					options = buttonOptions{look: soft, icon: "done"}
				}
				button(choice.label, func() { answerInvitation(messageID, meeting.InvitationID, choice.answer) }, options)
			}
			if meeting.IsInCalendar && meeting.EventID != "" {
				button("Open", func() { store.openLinked(func() { showEvent(meeting.EventID) }) }, buttonOptions{look: quiet})
			}
		case meeting.IsInCalendar:
			ui.Row().Style(s.Gap(6), s.Padding(0, 4, 0, 8)).Children(func() {
				icon("done", 14, colors.ok)
				label := "In your calendar"
				if meeting.CalendarName != "" {
					label = "In " + meeting.CalendarName
				}
				ui.Text(label).Style(textStyle(12.5, colors.ok), s.SingleLine(true))
			})
			if meeting.EventID != "" {
				button("Open", func() { store.openLinked(func() { showEvent(meeting.EventID) }) }, buttonOptions{look: quiet})
			}
		default:
			button("Add to calendar", func() {
				addInvitationToCalendar(meeting.InvitationID)
				readMessageAgain(messageID)
			}, buttonOptions{shortLabel: "Add", icon: "add", look: primary})
			button("Ignore", func() {
				reportProblem(store.scritto.IgnoreInvitation(meeting.InvitationID))
			}, buttonOptions{look: quiet})
		}
	})
}

// answerInvitation sends the answer to the organizer, when the invitation asks for one.
func answerInvitation(messageID string, invitationID string, answer string) {
	confirmation, err := store.scritto.AnswerInvitation(invitationID, answer)
	reportProblem(err)
	if err == nil {
		store.showConfirmation(confirmation)
	}
	readMessageAgain(messageID)
}

// outgoingBox is a reply whose Send was pressed, shown in the conversation right away:
// sending, or not sent with what went wrong and a way to try again.
func outgoingBox(reply core.OutgoingReply) {
	failed := reply.Problem != ""
	label := "Sending"
	border := colors.border
	if failed {
		label = "Not sent: " + reply.Problem
		border = colors.destructive
	}
	ui.Column().Label(label).Style(cardStyle(), s.BorderColor(border)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(12), s.Padding(14, 20, 12, 20)).Children(func() {
			avatar("Me", 34, "")
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Text("Me").Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Semibold), s.Grow(1))
					if failed {
						icon("warning", 13, colors.destructive)
						ui.Text("Not sent").Style(textStyle(12, colors.destructive))
					} else {
						icon("sync", 13, colors.faint)
						ui.Text("Sending…").Style(textStyle(12, colors.faint))
					}
				})
				preview := reply.Preview
				if preview == "" {
					preview = "to " + reply.Recipients
				}
				ui.Text(preview).Style(textStyle(13.5, colors.mutedForeground), s.MaxLines(2))
				if failed {
					ui.Column().Style(s.Gap(8), s.PaddingTop(6)).Children(func() {
						ui.Text(reply.Problem).Style(textStyle(12.5, colors.destructive))
						ui.Row().Style(s.Gap(8)).Children(func() {
							button("Try again", func() { store.perform(core.UserAction{Type: "sendDraft", DraftID: reply.DraftID}) }, buttonOptions{look: confirm})
							button("Edit", func() { openComposer(reply.DraftID) }, buttonOptions{look: quiet})
						})
					})
				}
			})
		})
	})
}
