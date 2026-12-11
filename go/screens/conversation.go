package screens

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"scritto/core"
)

// MainWindow is the app's window, which the app sets once it is open: emails' bodies show in its
// web views. Without it, as in tests, an email shows as the editor reads its HTML.
var MainWindow *mygo.Window

// emailTextSize is the size of every email's text, open or folded.
const emailTextSize = 13.5

// readingWidth is a little wider than the lists, for reading.
const readingWidth = columnWidth + 160

var backLabels = map[page]string{
	todayPage: "Today", newSendersPage: "New senders", inboxPage: "Inbox", laterPage: "Later", todoPage: "To-do",
	calendarPage: "Calendar", notesPage: "Notes", rulesPage: "Rules",
}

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
}

func init() {
	conversationOpener = showConversationNow
	pageRefreshers = append(pageRefreshers, func(page) { readOpenConversationAgain() })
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

// showConversationNow opens the conversation with its newest email and the unread ones open.
func showConversationNow(conversationID string) {
	screen := readConversationScreen(conversationID)
	readMessages.Set(map[string]core.ShownMessage{})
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
	if message.HasRemoteImages && message.AlwaysLoadImagesFromSender {
		loadImagesIn(messageID)
	}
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

func bodyHTMLOf(message core.ShownMessage) string {
	if body, ok := bodiesWithImages.Get()[message.MessageID]; ok {
		return body
	}
	return message.BodyHTML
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

func startNote(fromMessageID *string, passage string) {
	noteID, err := store.scritto.StartNote(fromMessageID, passage)
	if err != nil {
		store.showConfirmation(err.Error())
		return
	}
	showNote(noteID)
}

// searchWords are the words the Inbox was filtered by, which are marked in the emails that have them.
func searchWords() []string {
	words := []string{}
	for _, word := range strings.Fields(store.filters.Get().SearchText) {
		if len([]rune(word)) > 1 {
			words = append(words, strings.ToLower(word))
		}
	}
	return words
}

func hasSearchWords(message core.ConversationMessage) bool {
	text := message.Preview
	if open := openMessage(message.MessageID); open != nil {
		text += " " + open.BodyHTML
	}
	text = strings.ToLower(text)
	for _, word := range searchWords() {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

var tagText = regexp.MustCompile(`>([^<]+)`)

// withSearchWordsMarked marks the searched words in the email's text, leaving its tags alone.
func withSearchWordsMarked(bodyHTML string) string {
	words := searchWords()
	if len(words) == 0 {
		return bodyHTML
	}
	escaped := []string{}
	for _, word := range words {
		escaped = append(escaped, regexp.QuoteMeta(word))
	}
	wordPattern := regexp.MustCompile("(?i)(" + strings.Join(escaped, "|") + ")")
	return tagText.ReplaceAllStringFunc(bodyHTML, func(text string) string {
		return wordPattern.ReplaceAllString(text, `<mark style="background:#f6dfa0;color:inherit;border-radius:3px">$1</mark>`)
	})
}

// matchesFilters: the emails that don't match what the list was narrowed by show greyed.
func matchesFilters(message core.ConversationMessage) bool {
	chosen := store.filters.Get()
	if len(searchWords()) > 0 && !hasSearchWords(message) {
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

func pageForEmailBody(bodyHTML string) string {
	return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
  :root { color-scheme: light dark; }
  html, body { margin: 0; padding: 0; background: transparent; overflow: hidden; }
  #scritto-email { display: flow-root; padding: 2px 0 6px; font: ` + fmt.Sprint(emailTextSize) + `px/1.6 -apple-system, system-ui, sans-serif; overflow-wrap: anywhere; }
  #scritto-email :is(p, div, span, font, td, th, li, dd, dt, blockquote, a, b, i, u, em, strong, small, center, pre, code) {
    font-family: inherit !important; font-size: inherit !important; line-height: inherit !important;
  }
  #scritto-email :is(h1, h2, h3, h4, h5, h6) { font-family: inherit !important; line-height: 1.3 !important; }
  #scritto-email h1 { font-size: 1.45em !important; }
  #scritto-email h2 { font-size: 1.3em !important; }
  #scritto-email :is(h3, h4, h5, h6) { font-size: 1.1em !important; }
  #scritto-email :is(pre, code) { font-family: ui-monospace, Menlo, monospace !important; }
  #scritto-email blockquote { margin: 6px 0 6px 2px; padding-left: 12px; border-left: 2px solid rgba(128,128,128,.35); color: #777; }
  #scritto-email p { margin: 0 0 0.7em; }
  img { max-width: 100%; height: auto; }
  table { max-width: 100%; }
  a { color: #2f6bff; }
</style></head><body><div id="scritto-email">` + bodyHTML + `</div></body></html>`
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
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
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
			label := backLabels[store.page.Get()]
			if label == "" {
				label = "Back"
			}
			button(label, store.closeConversation, buttonOptions{icon: "back", look: quiet, hint: "Back to the list (Esc)"})
		})
		toolbarDivider()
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
		addFromEmailPopover("Add", func() string { return shown().ShownMessage.MessageID }, func() string { return shown().Subject },
			func() []core.LinkedItem { return shown().IssuesToLink }, func() {
				messageID := shown().ShownMessage.MessageID
				startNote(&messageID, "")
			})
		ui.Spacer()
		ui.Show(func() bool {
			chosen := store.filters.Get()
			return len(searchWords()) > 0 || len(chosen.People) > 0 || chosen.OnlyWithAttachments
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
			ui.Text(func() string { return shown().Subject }).Role(ui.RoleHeading).Style(heading(nil, 28), s.LineHeight(1.25), s.Grow(1), s.Shrink(1))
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
	ui.Row().Style(s.Wrap(true), s.GapY(2), s.GapX(4)).Children(func() {
		ui.For(func() []core.LinkedItem {
			return items()
		}, wholeKey[core.LinkedItem], func(item core.LinkedItem) {
			ui.Row().Group().Style(s.Gap(4)).Children(func() {
				ui.Show(func() bool { return len(items()) > 0 && items()[0] != item }, func() {
					ui.Text("·").Style(textStyle(12, colors.faint))
				})
				if item.Kind == "todo" || item.Kind == "issue" {
					doneCheck(item.IsDone, "#9aa0aa", item.Title, func(isDone bool) {
						action := "markTodoNotDone"
						if isDone {
							action = "markTodoDone"
						}
						store.perform(core.UserAction{Type: action, TodoID: item.ID})
					}, 13)
				}
				label := item.Title
				if item.Detail != "" {
					label += ", " + item.Detail
				}
				element := ui.ButtonBase().Label(label).OnClick(func() {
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
				}).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Radius(6), s.Padding(2, 4), s.Hover(s.Background(colors.hover)))
				if item.Detail != "" {
					element.Tooltip(item.Detail)
				}
				element.Children(func() {
					if item.Kind != "todo" {
						iconName := linkedKindIcons[item.Kind]
						if iconName == "" {
							iconName = "link"
						}
						icon(iconName, 13, colors.faint)
					}
					titleStyle := s.TextColor(colors.mutedForeground)
					if item.IsDone {
						titleStyle = s.Of(s.TextColor(colors.faint), s.Strikethrough(true))
					}
					ui.Text(item.Title).Style(s.FontSize(12.5), titleStyle)
					if item.Kind == "event" || item.IsDue {
						detailColour := colors.faint
						if item.IsDue {
							detailColour = colors.warn
						}
						ui.Text(item.Detail).Style(textStyle(12.5, detailColour))
					}
				})
				if item.Kind == "issue" {
					ui.ButtonBase().Label("Unlink "+item.Title).Tooltip("Unlink from this email").OnClick(func() {
						if err := store.scritto.UnlinkIssueFromEmail(item.ID); err != nil {
							store.showConfirmation(err.Error())
						}
					}).Style(s.Radius(6), s.Padding(2), s.Opacity(0), s.Hover(s.Background(colors.hover)), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1))).
						Children(func() { icon("close", 12, colors.faint) })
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
	isSearchMatch := func() bool { return len(searchWords()) > 0 && !dimmed() }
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
	ui.Column().Style(cardStyle(), s.Align(s.Stretch), s.When(dimmed, s.Opacity(0.4))).Children(func() {
		ui.Show(isSearchMatch, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(colors.warn))
		})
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
		ui.DynamicOn(func() string { return withSearchWordsMarked(bodyHTMLOf(message)) }, emailBody)
		if message.Meeting != nil {
			meetingCard(*message.Meeting)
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

// meetingCard is a meeting the email invites to, found on this computer: Add puts it in the calendar.
func meetingCard(meeting core.MeetingInEmail) {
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
		if meeting.IsInCalendar {
			ui.Text("In your calendar").Style(textStyle(12, colors.ok), s.Padding(0, 8))
			return
		}
		button("Add to calendar", func() { addInvitationToCalendar(meeting.InvitationID) }, buttonOptions{shortLabel: "Add", icon: "add", look: primary})
		button("Ignore", func() {
			if err := store.scritto.IgnoreInvitation(meeting.InvitationID); err != nil {
				store.showConfirmation(err.Error())
			}
		}, buttonOptions{look: quiet})
	})
}

const measureEmailHeight = "Math.ceil(document.getElementById('scritto-email').getBoundingClientRect().bottom)"

// emailBody is the email's own page, as tall as the email: it does not scroll by itself.
func emailBody(bodyHTML string) {
	if MainWindow == nil {
		emailBodyAsText(bodyHTML)
		return
	}
	view, err := MainWindow.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true}, ScrollToContainer: true})
	if err != nil {
		emailBodyAsText(bodyHTML)
		return
	}
	ui.OnCleanup(view.Destroy)
	context := ui.Current()
	// The page is told the card's color and whether the app shows dark: on Linux it sits under the native
	// UI, so a transparent page shows the GTK window's gray, and WebKit follows the system's look, not the app's.
	showAppLook := func(theme *ui.Theme) {
		card := theme.Resolve(colors.card)
		cardColor := fmt.Sprintf("#%02x%02x%02x", card.R, card.G, card.B)
		view.SetBackgroundColor(cardColor)
		colorScheme := "light"
		if theme.Dark {
			colorScheme = "dark"
		}
		go view.Page().Eval(`document.documentElement.style.colorScheme = "` + colorScheme + `"; document.documentElement.style.background = "` + cardColor + `"`)
	}
	ui.Effect(func() { showAppLook(context.Theme()) })
	height := ui.NewSignal(float32(48))
	measure := func() {
		go func() {
			answer, err := view.Page().Eval(measureEmailHeight)
			value, ok := answer.(float64)
			if err != nil || !ok || value <= 0 {
				return
			}
			context.Post(func() {
				if view.IsDestroyed() {
					return
				}
				if difference := float32(value) - height.Peek(); difference > 1 || difference < -1 {
					height.Set(float32(value))
				}
			})
		}()
	}
	view.Page().OnWillNavigate(func(event *mygo.NavigateEvent) {
		if strings.HasPrefix(event.URL, "about:") || strings.HasPrefix(event.URL, "data:") {
			return
		}
		// A click on a link opens it in the browser instead.
		event.PreventDefault()
		if !event.UserInitiated {
			return
		}
		if strings.HasPrefix(event.URL, "mailto:") {
			context.Post(func() { writeEmail(core.NewDraft{Type: "mailto", Link: event.URL}) })
		}
		if strings.HasPrefix(event.URL, "http:") || strings.HasPrefix(event.URL, "https:") {
			context.Post(func() { context.OpenURL(event.URL) })
		}
	})
	view.Page().OnDidFinishLoad(func() {
		context.Post(func() {
			showAppLook(context.Theme())
			measure()
			// Fonts and images can still change its height just after.
			context.After(300*time.Millisecond, measure)
			context.After(1200*time.Millisecond, measure)
		})
	})
	view.Page().LoadHTML(pageForEmailBody(bodyHTML), "")
	element := ui.WebView(view).Style(s.Dynamic(func() s.Attr { return s.Height(height.Get()) }))
	width := float32(0)
	ui.Effect(func() {
		if shownWidth := element.Size().Get().Width; shownWidth-width > 1 || width-shownWidth > 1 {
			width = shownWidth
			measure()
		}
	})
}

// emailBodyAsText shows the email as the editor reads its HTML, where no web view can be made.
func emailBodyAsText(bodyHTML string) {
	theme := editorTheme()
	theme.Link = s.Hex("#2f6bff")
	lineBreaks := regexp.MustCompile(`(?i)<br\s*/?>`)
	richtext.EditorBase(richtext.NewDocument(richtext.ParseHTML(lineBreaks.ReplaceAllString(bodyHTML, "</p><p>"))), richtext.EditorOptions{
		Label: "Email", ReadOnly: true, Font: sansFont, FontSize: emailTextSize, LineHeight: 1.6, NoScrollbar: true, Theme: theme,
		OnLink: func(url string) { ui.Current().OpenURL(url) },
	}).Style(s.Width(s.Fill), s.Padding(2, 0, 6, 0))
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
