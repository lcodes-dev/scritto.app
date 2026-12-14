package screens

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// MainWindow is the app's window, which the app sets once it is open: emails' bodies show in its
// web views. Without it, as in tests, an email shows as the editor reads its HTML.
var MainWindow *mygo.Window

// emailTextSize is the size of every email's text, open or folded.
const emailTextSize = 13.5

// readingWidth is a little wider than the lists, for reading.
const readingWidth = columnWidth

var bundleNames = map[string]string{"newsletters": "Newsletters", "notifications": "Notifications"}

// draftingReply is the conversation Claude Code or Codex is drafting a reply for, and which of
// them does; problem is why it couldn't.
type draftingReply struct {
	conversationID string
	appName        string
	problem        string
}

var (
	openConversation      *ui.Signal[*core.ConversationScreen]
	readMessages          *ui.Signal[map[string]core.ShownMessage]
	openMessageIDs        *ui.Signal[[]string]
	bodiesWithImages      *ui.Signal[map[string]string]
	imagesBeingLoaded     *ui.Signal[[]string]
	imagesThatFailed      *ui.Signal[[]string]
	messagesWithAddresses *ui.Signal[[]string]
	replyBeingDrafted     *ui.Signal[*draftingReply]
)

func resetConversationState() {
	openConversation = screenSignal[*core.ConversationScreen](nil)
	readMessages = screenSignal(map[string]core.ShownMessage{})
	openMessageIDs = screenSignal([]string{})
	bodiesWithImages = screenSignal(map[string]string{})
	imagesBeingLoaded = screenSignal([]string{})
	imagesThatFailed = screenSignal([]string{})
	messagesWithAddresses = screenSignal([]string{})
	replyBeingDrafted = screenSignal[*draftingReply](nil)
	resetConversationFind()
}

func shownConversation() *core.ConversationScreen {
	if store.conversationID.Peek() == "" {
		return nil
	}
	return openConversation.Peek()
}

func readConversationScreen(conversationID string) *core.ConversationScreen {
	screen, err := store.scritto.ReadConversationScreen(conversationID, nil)
	if err != nil {
		store.showConfirmation(err.Error())
		return nil
	}
	return screen
}

// showConversation opens the conversation with its newest email and the unread ones open.
func (store *appStore) showConversation(conversationID string) {
	screen := readConversationScreen(conversationID)
	readMessages.Set(map[string]core.ShownMessage{})
	conversationFind.Set(conversationFinding{})
	foundMessageIDs.Set([]string{})
	bodiesWithImages.Set(map[string]string{})
	openMessageIDs.Set([]string{})
	openConversation.Set(screen)
	if screen == nil {
		return
	}
	store.conversationID.Set(conversationID)
	store.conversationName.Set(screen.Subject)
	toOpen := []string{}
	for _, message := range screen.Messages {
		if message.IsUnread || message.MessageID == screen.ShownMessage.MessageID {
			readMessage(message.MessageID)
			toOpen = append(toOpen, message.MessageID)
		}
	}
	openMessageIDs.Set(toOpen)
	store.perform(core.UserAction{Type: "openConversation", ConversationID: conversationID})
}

func readOpenConversationAgain() {
	shown := shownConversation()
	if shown == nil {
		return
	}
	screen := readConversationScreen(shown.ConversationID)
	openConversation.Set(screen)
	if screen != nil {
		// A new email in the open conversation shows open.
		newest := screen.ShownMessage.MessageID
		if newest != shown.ShownMessage.MessageID && !messageIsOpen(newest) {
			toggleMessage(newest)
		}
	}
}

func openMessage(messageID string) *core.ShownMessage {
	if message, ok := readMessages.Get()[messageID]; ok {
		return &message
	}
	return nil
}

func messageIsOpen(messageID string) bool {
	return slices.Contains(openMessageIDs.Get(), messageID)
}

func readMessage(messageID string) {
	if _, ok := readMessages.Peek()[messageID]; ok {
		return
	}
	message, err := store.scritto.ReadMessage(messageID)
	if err != nil || message == nil {
		return
	}
	read := map[string]core.ShownMessage{}
	for id, other := range readMessages.Peek() {
		read[id] = other
	}
	read[messageID] = *message
	readMessages.Set(read)
	showLinkedPassages(messageID, message.LinkedPassages)
	if message.HasRemoteImages && message.AlwaysLoadImagesFromSender {
		loadImagesIn(messageID)
	}
}

// readMessageAgain reads an open email again, as after something on it changed.
func readMessageAgain(messageID string) {
	read := map[string]core.ShownMessage{}
	for id, other := range readMessages.Peek() {
		if id != messageID {
			read[id] = other
		}
	}
	readMessages.Set(read)
	readMessage(messageID)
}

// toggleMessage opens an email of the conversation, or folds it again; the others stay as they are.
func toggleMessage(messageID string) {
	ids := openMessageIDs.Peek()
	if slices.Contains(ids, messageID) {
		openMessageIDs.Set(without(ids, messageID))
		return
	}
	readMessage(messageID)
	openMessageIDs.Set(append(slices.Clone(ids), messageID))
}

// openAllMessages opens every email of the conversation, or folds all but the newest.
func openAllMessages(open bool) {
	shown := openConversation.Peek()
	if shown == nil {
		return
	}
	ids := []string{shown.ShownMessage.MessageID}
	if open {
		ids = []string{}
		for _, message := range shown.Messages {
			ids = append(ids, message.MessageID)
		}
	}
	for _, id := range ids {
		readMessage(id)
	}
	openMessageIDs.Set(ids)
}

func without(ids []string, id string) []string {
	kept := []string{}
	for _, other := range ids {
		if other != id {
			kept = append(kept, other)
		}
	}
	return kept
}

func unsubscribe(conversationID string) {
	var result core.UnsubscribeResult
	store.inBackground(func() error {
		var err error
		result, err = store.scritto.Unsubscribe(store.ctx, conversationID)
		return err
	}, func(problem string) {
		if problem != "" {
			store.showConfirmation(problem)
			return
		}
		if result.WebPageToOpen != nil {
			ui.Current().OpenURL(*result.WebPageToOpen)
		}
		store.showConfirmation(result.Confirmation)
	})
}

// draftReplyWithAiApp: the AI app used last writes the draft in the background; it shows in the reply box.
func draftReplyWithAiApp(conversationID string) {
	var appName string
	store.inBackground(func() error {
		var err error
		appName, err = store.scritto.AiAppToDraftReply(conversationID)
		return err
	}, func(problem string) {
		if problem != "" || appName == "" {
			store.showConfirmation("To draft replies, connect Claude Code or Codex in Settings › Connections")
			return
		}
		replyBeingDrafted.Set(&draftingReply{conversationID: conversationID, appName: appName})
		store.inBackground(func() error {
			return store.scritto.DraftReplyWithAiApp(store.ctx, conversationID, appName)
		}, func(problem string) {
			if drafting := replyBeingDrafted.Peek(); drafting != nil && drafting.conversationID == conversationID {
				replyBeingDrafted.Set(&draftingReply{conversationID: conversationID, appName: appName, problem: problem})
			}
		})
	})
}

func startNote(fromMessageID *string, passage string) string {
	noteID, err := store.scritto.StartNote(fromMessageID, passage)
	if err != nil {
		store.showConfirmation(err.Error())
		return ""
	}
	showNote(noteID)
	return noteID
}

// conversationView is one conversation, drawn over the list it was opened from. One scroll holds it
// all: the subject, each email in its own box (oldest first, each opening and folding on its own),
// then the reply box.
func conversationView() {
	ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(colors.background)).Children(func() {
		ui.DynamicOn(func() string { return store.conversationID.Get() }, func(string) {
			if openConversation.Peek() == nil {
				return
			}
			conversationHeader()
			ui.ScrollView().TrackScroll(keptScroll("conversation")).Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(readingWidth+64), s.AlignSelf(s.Center), s.Gap(12), s.Padding(24, 32, 40, 32)).Children(conversationContent)
			})
		})
	})
}

func shown() *core.ConversationScreen {
	if conversation := openConversation.Get(); conversation != nil {
		return conversation
	}
	return &core.ConversationScreen{}
}

func conversationHeader() {
	conversationID := ui.Untrack(shown).ConversationID
	ui.Row().DragWindow().Style(s.Height(56), s.Gap(2), s.Padding(0, 16), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border)).Children(func() {
		ui.Dynamic(func() {
			if previous := store.previousPlace(); previous != nil {
				button("Back to "+previous.name, store.goBackToPreviousPlace, buttonOptions{icon: "back", look: quiet})
				return
			}
			label := partsOf(store.page.Get()).name
			if label == "" {
				label = "Back"
			}
			button(label, store.closeConversation, buttonOptions{icon: "back", look: quiet, hint: "Back to the list (Esc)"})
		})
		toolbarDivider()
		ui.Box().Style(s.Width(8))
		conversationFindField()
		ui.Spacer()
		ui.Show(func() bool { return shown().IsInInbox }, func() {
			button("Done", func() {
				store.performAndClose(core.UserAction{Type: "archiveConversation", ConversationID: conversationID})
			}, buttonOptions{icon: "done", look: quiet, hint: "Archive (E)"})
		})
		ui.Show(func() bool { return shown().IsInInbox && store.page.Get() != laterPage }, func() {
			laterPopover(conversationID, quiet)
		})
		ui.Show(func() bool { return store.page.Get() == laterPage }, func() {
			button("Bring back", func() {
				store.performAndClose(core.UserAction{Type: "bringConversationBackFromLater", ConversationID: conversationID})
			}, buttonOptions{icon: "inbox", look: quiet, hint: "Back to the inbox now"})
		})
		addFromEmailPopover("Add", func() string {
			if selection := selectionWhenAddOpened.Peek(); selection.text != "" {
				return selection.messageID
			}
			return shown().ShownMessage.MessageID
		}, func() string {
			if selection := selectionWhenAddOpened.Peek(); selection.text != "" {
				return core.TitleFromPassage(selection.text)
			}
			return shown().Subject
		}, func() []core.LinkedItem { return shown().IssuesToLink }, func() {
			selection := selectionWhenAddOpened.Peek()
			messageID := shown().ShownMessage.MessageID
			if selection.text != "" {
				messageID = selection.messageID
			}
			linkPickedPassageTo("note", startNote(&messageID, selection.text))
		})
		ui.Show(func() bool {
			chosen := store.filters.Get()
			return len(inboxSearchWords()) > 0 || len(chosen.People) > 0 || chosen.OnlyWithAttachments
		}, func() {
			ui.Text(func() string {
				matching := 0
				for _, message := range shown().Messages {
					if matchesFilters(message) {
						matching++
					}
				}
				return fmt.Sprintf("%d of %d messages match", matching, len(shown().Messages))
			}).Style(textStyle(12.5, colors.mutedForeground), s.Padding(0, 8))
		})
		moreMenu()
	})
}

func conversationContent() {
	ui.Column().Style(s.Gap(6), s.PaddingBottom(4)).Children(func() {
		ui.Show(func() bool { return len(store.sidebar.Get().Accounts) > 1 }, func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Dynamic(func() s.Attr { return s.Background(s.Hex(shown().AccountColor)) }))
				ui.Text(func() string { return shown().AccountName }).Style(textStyle(12, colors.mutedForeground))
			})
		})
		ui.Row().Style(s.Align(s.End), s.Gap(12)).Children(func() {
			ui.Text(func() string { return shown().Subject }).Role(ui.RoleHeading).Style(heading(nil, 28), s.LineHeight(1.25), s.Grow(1), s.Shrink(1),
				s.Dynamic(func() s.Attr { return s.FontSize(titleSize(shown().Subject, 28)) }))
			ui.Show(func() bool { return len(shown().Messages) > 1 }, func() {
				ui.Dynamic(func() {
					allOpen := true
					for _, message := range shown().Messages {
						allOpen = allOpen && messageIsOpen(message.MessageID)
					}
					label := "Open all"
					if allOpen {
						label = "Fold all"
					}
					button(label, func() { openAllMessages(!allOpen) }, buttonOptions{look: quiet, hint: itoa(len(shown().Messages)) + " emails"})
				})
			})
		})
		ui.Show(func() bool { return len(shown().Linked) > 0 }, func() {
			linkedLine(func() []core.LinkedItem { return shown().Linked })
		})
	})
	ui.Show(func() bool {
		message := shown().ShownMessage
		return message.Bundle != nil || message.CanUnsubscribe || message.IsUnsubscribed
	}, bundleBar)
	ui.For(func() []core.ConversationMessage { return shown().Messages }, func(message core.ConversationMessage) string { return wholeKey(message) }, messageBox)
	ui.For(func() []core.OutgoingReply { return shown().Outgoing }, wholeKey[core.OutgoingReply], outgoingBox)
	ui.DynamicOn(func() string { return shown().ShownMessage.MessageID }, quickReply)
}

var linkedKindIcons = map[string]string{"issue": "link", "todo": "todo", "event": "calendar", "note": "note"}

// linkedLine is what is tied to a conversation, on one quiet line under its subject: a press opens it,
// a to-do's box ticks it off, and an issue's × unlinks it.
func linkedLine(items func() []core.LinkedItem) {
	ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		ui.For(func() []core.LinkedItem {
			return items()
		}, wholeKey[core.LinkedItem], func(item core.LinkedItem) {
			open := func() {
				store.openLinked(func() {
					switch item.Kind {
					case "todo", "issue":
						showTodo(item.ID)
					case "event":
						showEvent(item.ID)
					case "note":
						showNote(item.ID)
					}
				})
			}
			label := shownTitle(item.Title)
			if item.Detail != "" {
				label += ", " + item.Detail
			}
			ui.Row().Group().Style(s.Align(s.Center), s.Gap(6), s.Height(26), s.MaxWidth(340), s.Radius(13), s.BorderWidth(1), s.BorderColor(colors.border),
				s.Background(colors.card), s.Padding(0, 10, 0, 8), s.Hover(s.Background(colors.muted))).Children(func() {
				if item.Kind == "todo" || item.Kind == "issue" {
					doneCheck(item.IsDone, "#9aa0aa", item.Title, func(isDone bool) {
						action := "markTodoNotDone"
						if isDone {
							action = "markTodoDone"
						}
						store.perform(core.UserAction{Type: action, TodoID: item.ID})
					}, 12)
				} else {
					iconName := linkedKindIcons[item.Kind]
					if iconName == "" {
						iconName = "link"
					}
					icon(iconName, 12, colors.mutedForeground)
				}
				element := ui.ButtonBase().Label(label).OnClick(open).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))
				element.Tooltip(item.Title)
				element.Children(func() {
					titleStyle := s.TextColor(colors.foreground)
					if item.IsDone {
						titleStyle = s.Of(s.TextColor(colors.faint), s.Strikethrough(true))
					}
					ui.Text(item.Title).Style(s.FontSize(12.5), titleStyle, s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
					if item.Detail != "" && (item.Kind == "event" || item.IsDue) {
						detailColour := colors.mutedForeground
						if item.IsDue {
							detailColour = colors.warn
						}
						ui.Text(item.Detail).Style(s.FontSize(12), s.TextColor(detailColour), s.NoWrap(true), s.NoShrink(true))
					}
				})
				if item.Kind == "issue" {
					ui.ButtonBase().Label("Unlink "+item.Title).Tooltip("Unlink from this email").OnClick(func() {
						if err := store.scritto.UnlinkIssueFromEmail(item.ID); err != nil {
							store.showConfirmation(err.Error())
						}
					}).Style(s.Radius(6), s.Padding(2), s.Opacity(0), s.Hover(s.Background(colors.hover)), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1))).
						Children(func() { icon("close", 11, colors.faint) })
				}
			})
		})
	})
}

// menuPopover is a menu of plain one-line rows under its trigger.
func menuPopover(trigger ui.Element, isOpen *ui.Signal[bool], width float32, placement ui.Placement, rows func(close func())) {
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(width))
		rows(func() { isOpen.Set(false) })
	}, placement)
}

func menuRow(label string, onSelect func()) {
	ui.ButtonBase().Label(label).OnClick(onSelect).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Height(32), s.Radius(6), s.Padding(0, 8),
		s.Hover(s.Background(colors.hover)), s.FocusVisible(s.Background(colors.hover)),
	).Children(func() {
		ui.Text(label).Style(textStyle(13, colors.foreground))
	})
}

// bundleBar is above a newsletter or notification: which bundle its sender is in,
// moving them to another bundle or back to the inbox, and unsubscribing.
func bundleBar() {
	message := func() core.ShownMessage { return shown().ShownMessage }
	ui.Row().Style(s.Gap(8), s.Radius(radius), s.Background(colors.background), s.Padding(6, 12)).Children(func() {
		ui.Dynamic(func() {
			iconName := "newsletter"
			if bundle := message().Bundle; bundle != nil && *bundle == "notifications" {
				iconName = "bell"
			}
			icon(iconName, 15, colors.foreground)
		})
		ui.Text(func() string {
			where := "In the inbox"
			if bundle := message().Bundle; bundle != nil {
				where = "In " + bundleNames[*bundle]
			}
			if message().IsUnsubscribed {
				return where + " · Unsubscribed"
			}
			return where
		}).Style(textStyle(12.5, colors.mutedForeground), s.Grow(1))
		isOpen := ui.NewSignal(false)
		trigger := ui.ButtonBase().Label("Move this sender").OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(4), s.Radius(radius), s.Padding(0, 8), s.Hover(s.Background(colors.hover)),
		).Children(func() {
			ui.Text("Move sender").Style(textStyle(13, colors.mutedForeground), s.FontWeight(s.Medium))
			icon("chevronDown", 13, colors.faint)
		})
		menuPopover(trigger, isOpen, 220, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}, func(close func()) {
			for _, bundle := range []string{"newsletters", "notifications"} {
				menuRow("To "+bundleNames[bundle], func() {
					close()
					store.perform(core.UserAction{Type: "putSenderInBundle", SenderAddress: message().SenderAddress, Bundle: bundle})
				})
			}
			menuRow("Keep in the inbox", func() {
				close()
				store.perform(core.UserAction{Type: "allowSender", SenderAddress: message().SenderAddress})
			})
		})
		ui.Show(func() bool { return message().CanUnsubscribe }, func() {
			button("Unsubscribe", func() { unsubscribe(shown().ConversationID) }, buttonOptions{icon: "leave"})
		})
	})
}

// moreMenu is what is used less: reply to everyone, forward, unread and trash.
func moreMenu() {
	isOpen := ui.NewSignal(false)
	trigger := popupTrigger("More", "more", quiet, isOpen, true)
	menuPopover(trigger, isOpen, 200, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4}, func(close func()) {
		conversationID := shown().ConversationID
		messageID := shown().ShownMessage.MessageID
		menuRow("Reply to everyone", func() {
			close()
			writeEmail(core.NewDraft{Type: "reply", MessageID: messageID, ToEveryone: true})
		})
		menuRow("Forward", func() {
			close()
			writeEmail(core.NewDraft{Type: "forward", MessageID: messageID})
		})
		menuRow("Mark as unread", func() {
			close()
			store.performAndClose(core.UserAction{Type: "markConversationAsUnread", ConversationID: conversationID})
		})
		menuRow("Move to Trash", func() {
			close()
			store.performAndClose(core.UserAction{Type: "moveConversationToTrash", ConversationID: conversationID})
		})
	})
}
