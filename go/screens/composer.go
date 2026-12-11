package screens

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// composerWindows are the emails being written in windows of their own, by draft.
var composerWindows = map[string]*mygo.Window{}

// untouchedNewDrafts are drafts started in a composer that nobody has typed in yet:
// closing the composer discards them.
var untouchedNewDrafts = map[string]bool{}

func writeEmail(newDraft core.NewDraft) {
	draftID, err := store.scritto.StartDraft(newDraft)
	if err != nil {
		store.showConfirmation(err.Error())
		return
	}
	untouchedNewDrafts[draftID] = true
	openComposer(draftID)
}

// openComposer shows the email being written in a window of its own, or brings its window forward.
func openComposer(draftID string) {
	if window, ok := composerWindows[draftID]; ok {
		window.Focus()
		return
	}
	if MainWindow == nil {
		return
	}
	window := mygo.NewWindow(mygo.WindowOptions{
		Title: "New email", Width: 680, Height: 620, MinWidth: 420, MinHeight: 360,
		Content: ui.View(func() { themedWindow(func() s.Color { return colors.card }, func() { composerView(draftID) }) }),
	})
	composerWindows[draftID] = window
	window.OnClosed(func() {
		delete(composerWindows, draftID)
		if untouchedNewDrafts[draftID] {
			delete(untouchedNewDrafts, draftID)
			store.scritto.DiscardDraft(draftID)
		}
	})
}

func closeComposer(draftID string) {
	if window, ok := composerWindows[draftID]; ok {
		window.Close()
	}
}

// undoLastAction also brings back the composer of an email whose Send was undone.
func undoLastAction() {
	result := store.perform(core.UserAction{Type: "undoLastAction"})
	if result.DraftToReopen != "" {
		openComposer(result.DraftToReopen)
	}
}

// composerView is writing an email. What is typed is saved to the draft once typing pauses;
// Send puts it in the outbox, where Undo can still take it back.
func composerView(draftID string) {
	draft := readDraftScreen(draftID)
	if draft == nil {
		ui.Text("This email was sent or discarded.").Style(textStyle(14, colors.mutedForeground), s.Padding(24))
		return
	}
	fields := core.DraftChanges{SenderAddressID: draft.SenderAddressID, To: draft.To, Cc: draft.Cc, Bcc: draft.Bcc,
		Subject: draft.Subject, Body: draft.Body, FollowUpAfterDays: draft.FollowUpAfterDays}
	senderID := ui.NewSignal(fields.SenderAddressID)
	to, cc, bcc, subject := ui.NewSignal(fields.To), ui.NewSignal(fields.Cc), ui.NewSignal(fields.Bcc), ui.NewSignal(fields.Subject)
	followUpAfterDays := ui.NewSignal(fields.FollowUpAfterDays)
	attachments := screenSignal(draft.Attachments)
	showsCcAndBcc := ui.NewSignal(draft.Cc != "" || draft.Bcc != "")
	save := func() {
		fields.SenderAddressID, fields.FollowUpAfterDays = senderID.Peek(), followUpAfterDays.Peek()
		fields.To, fields.Cc, fields.Bcc, fields.Subject = to.Peek(), cc.Peek(), bcc.Peek(), subject.Peek()
		if err := store.scritto.SaveDraft(draftID, fields); err != nil {
			store.showConfirmation(err.Error())
		}
	}
	// A reply's signature and quote stay out of the text, folded below it.
	below := ui.NewSignal(draft.Below)
	belowHTML := belowAsHTML(draft.Below)
	var editor *emailEditor
	if draft.BodyHTML != "" && len(draft.BodyHTML) >= len(belowHTML) && draft.BodyHTML[len(draft.BodyHTML)-len(belowHTML):] == belowHTML {
		editor = newEmailEditor(draft.BodyHTML[:len(draft.BodyHTML)-len(belowHTML)], true)
	} else {
		editor = newEmailEditor(writtenPart(*draft), false)
	}
	withBelow := func(written string) string {
		if below.Peek() != "" {
			return written + "\n" + below.Peek()
		}
		return written
	}
	saveTypedSoon, saveTypedNow := saveAfterTypingPauses(func() {
		fields.Body = withBelow(editor.plainText())
		save()
		store.scritto.SaveDraftHTML(draftID, editor.asHTML()+belowAsHTML(below.Peek()))
	})
	changeText := func() {
		delete(untouchedNewDrafts, draftID)
		saveTypedSoon()
	}
	isFirstRead := true
	ui.Effect(func() {
		to.Get()
		cc.Get()
		bcc.Get()
		subject.Get()
		followUpAfterDays.Get()
		if isFirstRead {
			isFirstRead = false
			return
		}
		ui.Untrack(func() bool { changeText(); return true })
	})
	chooseSender := func(chosen string) {
		delete(untouchedNewDrafts, draftID)
		saveTypedNow()
		bodyBefore := fields.Body
		senderID.Set(chosen)
		save()
		// The core swaps the signature, in the text or in a reply's folded part.
		saved := readDraftScreen(draftID)
		if saved == nil || saved.Body == bodyBefore {
			return
		}
		fields.Body = saved.Body
		if below.Peek() != "" {
			below.Set(saved.Below)
		} else {
			editor.setText(saved.Body)
		}
		store.scritto.SaveDraftHTML(draftID, editor.asHTML()+belowAsHTML(below.Peek()))
	}
	backToQuickReply := func() {
		delete(untouchedNewDrafts, draftID)
		saveTypedNow()
		dockReply(draft.ReplyingToConversationID, dockedReply{draftID: draftID, html: editor.asHTML()})
		if MainWindow != nil {
			MainWindow.Focus()
		}
		closeComposer(draftID)
	}
	attachFiles := func(files []emailFile) {
		delete(untouchedNewDrafts, draftID)
		addFilesToDraft(draftID, files)
		if saved := readDraftScreen(draftID); saved != nil {
			attachments.Set(saved.Attachments)
		}
	}
	senderLabel := func() string {
		for _, choice := range draft.SenderChoices {
			if choice.SenderAddressID == senderID.Get() {
				return choice.Label
			}
		}
		return ""
	}
	drag := newDragState()
	ui.Column().Style(s.Grow(1)).OnFileDragOver(drag.over).OnFileDrop(func(paths []string) {
		drag.end()
		attachFiles(readEmailFiles(paths))
	}).Children(func() {
		windowTitleBar()
		if draft.SendProblem != "" {
			ui.Row().Role(ui.RoleAlert).Style(s.Gap(8), s.Background(colors.warnSoft), s.Padding(8, 16)).Children(func() {
				icon("warning", 15, colors.warn)
				ui.Text("Not sent: "+draft.SendProblem).Style(textStyle(12.5, colors.foreground), s.Grow(1))
			})
		}
		fieldRow("From", func() {
			isOpen := ui.NewSignal(false)
			trigger := ui.ButtonBase().Label(func() string { return "From " + senderLabel() }).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(4), s.Radius(6), s.Padding(0, 4),
			).Children(func() {
				ui.Text(senderLabel).Style(textStyle(13.5, colors.foreground))
				icon("chevronDown", 13, colors.faint)
			})
			menuPopover(trigger, isOpen, 280, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}, func(close func()) {
				for _, choice := range draft.SenderChoices {
					menuRow(choice.Label, func() {
						close()
						chooseSender(choice.SenderAddressID)
					})
				}
			})
		})
		fieldRow("To", func() {
			addressInput("To", to, draft.To == "")
			ui.Show(func() bool { return !showsCcAndBcc.Get() }, func() {
				ui.ButtonBase().Label("Cc Bcc").OnClick(func() { showsCcAndBcc.Set(true) }).Style(s.Radius(6), s.Padding(2, 6), s.Hover(s.Background(colors.hover))).
					Children(func() { ui.Text("Cc Bcc").Style(textStyle(12.5, colors.mutedForeground)) })
			})
		})
		ui.Show(showsCcAndBcc.Get, func() {
			fieldRow("Cc", func() { addressInput("Cc", cc, false) })
			fieldRow("Bcc", func() { addressInput("Bcc", bcc, false) })
		})
		fieldRow("Subject", func() {
			ui.TextInputBase(subject).Label("Subject").Style(s.Height(32), s.Grow(1), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(colors.foreground))
		})
		ui.Row().Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(4, 12)).Children(func() {
			formattingButtons(editor, func() { pickFiles(false, attachFiles) })
			ui.Spacer()
			if draft.ReplyingToConversationID != "" {
				button("Back to quick reply", backToQuickReply, buttonOptions{icon: "back", look: quiet})
			}
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Padding(12, 16)).Children(func() {
				emailTextEditor(editor, drag, "Message", func() string { return "" }, draft.To != "", 300, changeText, attachFiles)
				quotedBelow(below.Get, func() {
					below.Set("")
					changeText()
				})
			})
		})
		ui.Box().Style(s.Padding(0, 16, 8, 16)).Children(func() { attachDropZone(drag, attachFiles) })
		ui.Show(func() bool { return len(attachments.Get()) > 0 }, func() {
			ui.Box().Style(s.Padding(0, 16, 8, 16)).Children(func() {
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
		})
		sendProblem := ui.NewSignal("")
		ui.Show(func() bool { return sendProblem.Get() != "" }, func() {
			ui.Text(sendProblem.Get).Style(textStyle(13, colors.destructive), s.Padding(0, 16, 8, 16))
		})
		ui.Row().Style(s.Height(52), s.Gap(6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
			button("Send", func() {
				delete(untouchedNewDrafts, draftID)
				saveTypedNow()
				result, err := store.scritto.PerformUserAction(core.UserAction{Type: "sendDraft", DraftID: draftID})
				if err != nil {
					sendProblem.Set(err.Error())
					return
				}
				store.confirmation.Set(&result)
				closeComposer(draftID)
			}, buttonOptions{look: confirm, hint: "Undo is possible for a few seconds"})
			isOpen := ui.NewSignal(false)
			ui.DynamicOn(followUpAfterDays.Get, func(days int) {
				label := ""
				for _, choice := range followUpChoices {
					if choice.days == days {
						label = choice.label
					}
				}
				trigger := popupTrigger(label, "later", quiet, isOpen, false)
				menuPopover(trigger, isOpen, 300, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 4}, func(close func()) {
					for _, choice := range followUpChoices {
						menuRow(choice.label, func() {
							close()
							followUpAfterDays.Set(choice.days)
						})
					}
				})
			})
			ui.Spacer()
			button("Discard", func() {
				delete(untouchedNewDrafts, draftID)
				saveTypedNow()
				store.scritto.DiscardDraft(draftID)
				closeComposer(draftID)
			}, buttonOptions{icon: "trash", look: quiet})
		})
	})
}

func fieldRow(label string, content func()) {
	ui.Row().Style(s.MinHeight(40), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
		ui.Text(label).Style(textStyle(13, colors.faint), s.Width(56))
		content()
	})
}

func addressInput(label string, value *ui.Signal[string], autoFocus bool) {
	element := ui.TextInputBase(value).Placeholder("Name <address>, …").Label(label).Style(s.Height(32), s.Grow(1), s.FontSize(13.5),
		s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
	if autoFocus {
		element.AutoFocus()
	}
}
