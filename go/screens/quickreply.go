package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// followUpChoices are when Today reminds the person of an email nobody replied to.
var followUpChoices = []struct {
	days       int
	label      string
	shortLabel string
}{
	{0, "No reminder", "No follow-up"},
	{1, "Remind me tomorrow if nobody replies", "Follow up tomorrow"},
	{2, "Remind me in 2 days if nobody replies", "Follow up in 2 days"},
	{3, "Remind me in 3 days if nobody replies", "Follow up in 3 days"},
	{7, "Remind me in a week if nobody replies", "Follow up in a week"},
	{14, "Remind me in 2 weeks if nobody replies", "Follow up in 2 weeks"},
}

func followUpShortLabel(days int) string {
	for _, choice := range followUpChoices {
		if choice.days == days {
			return choice.shortLabel
		}
	}
	return ""
}

// dockedReply is a reply moved from its window back under its conversation: the draft and what was written so far.
type dockedReply struct {
	draftID string
	html    string
}

var dockedReplies = map[string]dockedReply{}

// dockReply puts the reply back in its conversation's quick reply, and shows the conversation.
func dockReply(conversationID string, reply dockedReply) {
	dockedReplies[conversationID] = reply
	store.showConversation(conversationID)
}

// quickReply replies to one email without leaving the conversation: who it goes out from, the text
// with its styling and pictures, and files. The draft is only made once there is something to keep
// (a file, or sending). A reply moved here from its window carries on where it was.
func quickReply(messageID string) {
	conversation := shown()
	conversationID := conversation.ConversationID
	editor := newEmailEditor("", false)
	senders, _ := store.scritto.ReadReplySenders(messageID)
	senderID := ui.NewSignal(senders.SenderAddressID)
	attachments := screenSignal([]core.DraftAttachment{})
	draftID := ""
	includesBelow := ui.NewSignal(true)
	isOpen := ui.NewSignal(false)
	followUpAfterDays := ui.NewSignal(0)
	theDraft := func() string {
		if draftID == "" {
			id, err := store.scritto.StartDraft(core.NewDraft{Type: "reply", MessageID: messageID})
			if err != nil {
				store.showConfirmation(err.Error())
			}
			draftID = id
		}
		return draftID
	}
	senderLabel := func() string {
		for _, choice := range senders.SenderChoices {
			if choice.SenderAddressID == senderID.Get() {
				return choice.Label
			}
		}
		return conversation.AccountName
	}
	if docked, ok := dockedReplies[conversationID]; ok {
		delete(dockedReplies, conversationID)
		if draft := readDraftScreen(docked.draftID); draft != nil {
			draftID = docked.draftID
			includesBelow.Set(strings.HasSuffix(draft.Body, "\n"+draft.Below))
			senderID.Set(draft.SenderAddressID)
			attachments.Set(draft.Attachments)
			editor.setHTML(docked.html)
			isOpen.Set(true)
		}
	}
	suggested := func() *core.SuggestedReply { return shown().SuggestedReply }
	isBeingDrafted := func() bool {
		drafting := replyBeingDrafted.Get()
		return drafting != nil && drafting.conversationID == conversationID && drafting.problem == ""
	}
	draftProblem := func() string {
		if drafting := replyBeingDrafted.Get(); drafting != nil && drafting.conversationID == conversationID {
			return drafting.problem
		}
		return ""
	}
	useSuggestedReply := func() {
		if suggestion := suggested(); suggestion != nil {
			editor.setText(suggestion.Text)
		}
	}
	// A draft asked for with Draft reply opens the box with its text in it.
	ui.Effect(func() {
		if suggested() == nil || !isBeingDrafted() {
			return
		}
		ui.Untrack(func() bool {
			replyBeingDrafted.Set(nil)
			isOpen.Set(true)
			useSuggestedReply()
			return true
		})
	})
	// writeDraft puts the text, its styled version and the sender in the draft, the signature
	// (for the chosen sender) and quote below them.
	writeDraft := func() string {
		id := theDraft()
		draft := readDraftScreen(id)
		if draft == nil {
			return ""
		}
		written := editor.plainText()
		below := ""
		if includesBelow.Peek() {
			below = draft.Below
		}
		body := written
		if below != "" {
			body = written + "\n" + below
		}
		if err := store.scritto.SaveDraft(id, core.DraftChanges{SenderAddressID: senderID.Peek(), To: draft.To, Cc: draft.Cc, Bcc: draft.Bcc,
			Subject: draft.Subject, Body: body, FollowUpAfterDays: followUpAfterDays.Peek()}); err != nil {
			store.showConfirmation(err.Error())
		}
		belowNow := ""
		if includesBelow.Peek() {
			if saved := readDraftScreen(id); saved != nil {
				belowNow = saved.Below
			}
		}
		store.scritto.SaveDraftHTML(id, editor.asHTML()+belowAsHTML(belowNow))
		return id
	}
	clear := func() {
		draftID = ""
		isOpen.Set(false)
		followUpAfterDays.Set(0)
		includesBelow.Set(true)
		attachments.Set([]core.DraftAttachment{})
		editor.setText("")
	}
	send := func() {
		if editor.isEmpty() && len(attachments.Peek()) == 0 {
			return
		}
		if suggestion := suggested(); suggestion != nil {
			store.scritto.DiscardDraft(suggestion.DraftID)
		}
		id := writeDraft()
		if id == "" {
			return
		}
		store.perform(core.UserAction{Type: "sendDraft", DraftID: id})
		clear()
	}
	openInWindow := func() {
		if editor.isEmpty() && len(attachments.Peek()) == 0 && draftID == "" {
			writeEmail(core.NewDraft{Type: "reply", MessageID: messageID})
			return
		}
		id := writeDraft()
		if id == "" {
			return
		}
		openComposer(id)
		clear()
	}
	readAttachments := func() {
		if draft := readDraftScreen(theDraft()); draft != nil {
			attachments.Set(draft.Attachments)
		}
	}
	attachFiles := func(files []emailFile) {
		addFilesToDraft(theDraft(), files)
		readAttachments()
	}
	quotePreview := func() string {
		if !includesBelow.Get() {
			return ""
		}
		if draftID != "" {
			if draft := readDraftScreen(draftID); draft != nil && draft.Below != "" {
				return draft.Below
			}
		}
		return senders.Below
	}
	replyTo := func() string {
		if shown().ShownMessage.SenderName == "Me" {
			return "Write a reply…"
		}
		return "Reply to " + shown().ShownMessage.SenderName + "…"
	}
	placeholder := func() string {
		if suggestion := suggested(); suggestion != nil {
			return suggestion.Text
		}
		return replyTo()
	}
	open := func() { isOpen.Set(true) }
	closeWithEscape(isOpen.Peek, func() { isOpen.Set(false) })

	ui.DynamicOn(isOpen.Get, func(isWriting bool) {
		if !isWriting {
			ui.Column().Style(cardStyle()).Children(func() {
				ui.Row().Style(s.Gap(8), s.Padding(8, 8, 8, 12)).Children(func() {
					ui.ButtonBase().Label(replyTo).OnClick(open).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Grow(1), s.Gap(10), s.Padding(4, 0)).Children(func() {
						avatar(shown().ShownMessage.SenderName, 22, "")
						ui.Text(replyTo).Style(textStyle(13.5, colors.faint))
					})
					ui.Dynamic(func() {
						label := "Draft reply"
						if drafting := replyBeingDrafted.Get(); isBeingDrafted() {
							label = drafting.appName + " is drafting…"
						}
						button(label, func() { draftReplyWithAiApp(conversationID) }, buttonOptions{icon: "sparkle", hint: "Claude Code or Codex writes a draft for you to check"})
					})
					button("Reply", open, buttonOptions{look: primary})
				})
				ui.Show(func() bool { return draftProblem() != "" }, func() {
					ui.Text(draftProblem).Style(textStyle(13, colors.destructive), s.Padding(0, 16, 10, 16))
				})
				ui.Show(func() bool { return len(shown().Linked) > 0 }, func() {
					ui.Row().Style(s.Gap(6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.Padding(8, 16)).Children(func() {
						icon("link", 13, colors.faint)
						ui.Text(func() string {
							if count := len(shown().Linked); count > 1 {
								return "Draft reply also reads the " + itoa(count) + " items linked above"
							}
							return "Draft reply also reads the item linked above"
						}).Style(textStyle(12, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
					})
				})
			})
			return
		}
		drag := newDragState()
		ui.Column().Style(cardStyle()).OnFileDragOver(drag.over).OnFileDrop(func(paths []string) {
			drag.end()
			attachFiles(readEmailFiles(paths))
		}).Children(func() {
			ui.Row().Style(s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(8, 12)).Children(func() {
				ui.Text("From").Style(textStyle(12.5, colors.mutedForeground))
				senderPicker(senderLabel, senders.SenderChoices, senderID.Set)
				ui.Spacer()
				editorButton("Open in a window", "", "popOut", s.Of(), nil, openInWindow)
			})
			ui.Box().Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(4, 8)).Children(func() {
				formattingButtons(editor, func() { pickFiles(false, attachFiles) })
			})
			ui.Column().Style(s.Padding(8, 12, 0, 12)).Children(func() {
				emailTextEditor(editor, drag, "Reply", placeholder, true, 72, nil, attachFiles)
				quotedBelow(quotePreview, func() { includesBelow.Set(false) })
			})
			ui.Box().Style(s.Padding(4, 12, 0, 12)).Children(func() { attachDropZone(drag, attachFiles) })
			ui.Show(func() bool { return suggested() != nil && editor.isEmpty() }, func() {
				ui.Row().Style(s.Gap(6), s.Padding(0, 12, 4, 12)).Children(func() {
					ui.Text(func() string {
						if suggestion := suggested(); suggestion != nil {
							return "Draft from " + suggestion.SuggestedBy
						}
						return ""
					}).Style(textStyle(12.5, colors.mutedForeground), s.Grow(1))
					button("Use the draft", useSuggestedReply, buttonOptions{shortLabel: "Use", look: quiet})
					button("Drop the draft", func() {
						if suggestion := suggested(); suggestion != nil {
							store.scritto.DiscardDraft(suggestion.DraftID)
						}
					}, buttonOptions{shortLabel: "Drop", look: quiet})
				})
			})
			ui.Row().Style(s.Align(s.End), s.Gap(8), s.Padding(4, 12, 8, 12)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					draftAttachmentChips(attachments, func(attachment core.DraftAttachment) {
						store.scritto.RemoveAttachmentFromDraft(attachment.AttachmentID)
						kept := []core.DraftAttachment{}
						for _, other := range attachments.Peek() {
							if other.AttachmentID != attachment.AttachmentID {
								kept = append(kept, other)
							}
						}
						attachments.Set(kept)
					})
				})
				followUpMenu(followUpAfterDays)
				button("Send", send, buttonOptions{look: confirm, hint: "Undo is possible for a few seconds"})
			})
		})
	})
}

// followUpMenu chooses when Today reminds the person if nobody replies.
func followUpMenu(followUpAfterDays *ui.Signal[int]) {
	isOpen := ui.NewSignal(false)
	ui.DynamicOn(followUpAfterDays.Get, func(days int) {
		trigger := popupTrigger(followUpShortLabel(days), "later", quiet, isOpen, false)
		menuPopover(trigger, isOpen, 300, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 4}, func(close func()) {
			for _, choice := range followUpChoices {
				menuRow(choice.label, func() {
					close()
					followUpAfterDays.Set(choice.days)
				})
			}
		})
	})
}

// senderPicker is the address a reply goes out from, drawn as a field so it reads as a choice.
func senderPicker(label func() string, choices []core.SenderChoice, onChoose func(senderAddressID string)) {
	isOpen := ui.NewSignal(false)
	field := ui.ButtonBase().Label(func() string { return "From " + label() }).OnClick(func() { isOpen.Set(len(choices) > 1 && !isOpen.Peek()) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Radius(6), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(0, 8), s.Shrink(1), s.MinWidth(0), s.Hover(s.Background(colors.hover)),
	).Children(func() {
		ui.Text(label).Style(textStyle(12.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true), s.Shrink(1))
		if len(choices) > 1 {
			icon("chevronDown", 13, colors.mutedForeground)
		}
	})
	menuPopover(field, isOpen, 280, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}, func(close func()) {
		for _, choice := range choices {
			menuRow(choice.Label, func() {
				close()
				onChoose(choice.SenderAddressID)
			})
		}
	})
}
