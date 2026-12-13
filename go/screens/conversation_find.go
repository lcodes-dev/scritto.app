package screens

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// conversationFinding is what the find bar of an open conversation looks for: words, only emails
// with attachments, and only emails from one sender. Emails that don't match are greyed out.
type conversationFinding struct {
	text                string
	onlyWithAttachments bool
	senderAddress       string
}

func (finding conversationFinding) isOn() bool {
	return finding.text != "" || finding.onlyWithAttachments || finding.senderAddress != ""
}

var conversationFind *ui.Signal[conversationFinding]

// foundMessageIDs are the conversation's emails with the find bar's words in their own text, not in what they quote.
var foundMessageIDs *ui.Signal[[]string]

// conversationFindInput is the find bar's field, which Cmd+F focuses.
var conversationFindInput ui.Element

func resetConversationFind() {
	conversationFind = screenSignal(conversationFinding{})
	foundMessageIDs = screenSignal([]string{})
	conversationFindInput = ui.Element{}
}

func focusConversationFind() {
	if shownConversation() != nil && conversationFindInput != (ui.Element{}) {
		conversationFindInput.Focus()
	}
}

// matchesConversationFind: the email has the words, an attachment and the sender the find bar asks for.
func matchesConversationFind(message core.ConversationMessage) bool {
	finding := conversationFind.Get()
	if finding.onlyWithAttachments && len(message.AttachmentNames) == 0 {
		return false
	}
	if finding.senderAddress != "" && !strings.EqualFold(message.SenderAddress, finding.senderAddress) {
		return false
	}
	if strings.TrimSpace(finding.text) != "" {
		return slices.Contains(foundMessageIDs.Get(), message.MessageID)
	}
	return true
}

// conversationFindBar is above a conversation's emails: a field for words, Attachment, and From.
func conversationFindBar() {
	typed := ui.NewSignal("")
	ui.Effect(func() {
		text := typed.Get()
		finding := conversationFind.Peek()
		finding.text = text
		conversationFind.Set(finding)
		found, err := store.scritto.FindInConversation(shown().ConversationID, text)
		reportProblem(err)
		foundMessageIDs.Set(append([]string{}, found...))
		ui.Untrack(func() bool { openFoundMessages(found); return true })
	})
	ui.Effect(func() {
		if !conversationFind.Get().isOn() && typed.Peek() != "" {
			typed.Set("")
		}
	})
	closeWithEscape(func() bool { return conversationFind.Peek().isOn() }, func() { conversationFind.Set(conversationFinding{}) })
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Height(36), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(0, 8, 0, 10), s.Radius(radius),
			s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control), s.Overflow(s.Clip)).Children(func() {
			icon("search", 14, colors.mutedForeground)
			conversationFindInput = ui.TextInputBase(typed).Placeholder("Find in this conversation").Label("Find in this conversation").
				Style(s.Height(28), s.Grow(1), s.MinWidth(60), s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
			ui.Show(func() bool { return conversationFind.Get().isOn() }, func() {
				ui.Text(func() string {
					matching := 0
					for _, message := range shown().Messages {
						if matchesFilters(message) {
							matching++
						}
					}
					return itoa(matching) + " of " + itoa(len(shown().Messages))
				}).Style(textStyle(12.5, colors.faint), s.NoWrap(true))
				ui.ButtonBase().Label("Clear the find").OnClick(func() { conversationFind.Set(conversationFinding{}) }).Style(s.Width(22), s.Height(22),
					s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Hover(s.Background(colors.muted))).Children(func() {
					icon("close", 12, colors.mutedForeground)
				})
			})
		})
		attachmentsOn := func() bool { return conversationFind.Get().onlyWithAttachments }
		ui.ButtonBase().Label("Only emails with attachments").AccessSelected(attachmentsOn).OnClick(func() {
			finding := conversationFind.Peek()
			finding.onlyWithAttachments = !finding.onlyWithAttachments
			conversationFind.Set(finding)
		}).Style(findChipStyle(attachmentsOn)).Children(func() {
			chipIcon("attachment", attachmentsOn)
			chipFaceText(func() string { return "Attachment" }, attachmentsOn)
		})
		senderChip()
	})
}

// findChipStyle is the inbox's filter field look, for the toggles beside the find field.
func findChipStyle(isOn func() bool) s.Attr {
	return s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.Gap(6), s.Radius(radius), s.BorderWidth(1), s.Padding(0, 12),
		s.NoShrink(true), s.Dynamic(func() s.Attr {
			if isOn() {
				return s.Of(s.Background(colors.selected), s.BorderColor(colors.input))
			}
			return s.Of(s.Background(colors.control), s.BorderColor(colors.input), s.Hover(s.Background(colors.hover)))
		}))
}

// openFoundMessages opens the emails the find bar's words are in, so the words show.
func openFoundMessages(found []string) {
	if len(found) == 0 {
		return
	}
	ids := slices.Clone(openMessageIDs.Peek())
	for _, id := range found {
		if !slices.Contains(ids, id) {
			readMessage(id)
			ids = append(ids, id)
		}
	}
	openMessageIDs.Set(ids)
}

// senderChip picks one of the conversation's senders.
func senderChip() {
	isOpen := ui.NewSignal(false)
	isOn := func() bool { return conversationFind.Get().senderAddress != "" }
	label := func() string {
		chosen := conversationFind.Get().senderAddress
		for _, message := range shown().Messages {
			if strings.EqualFold(message.SenderAddress, chosen) {
				return message.SenderName
			}
		}
		return "From"
	}
	trigger := ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(findChipStyle(isOn)).Children(func() {
		chipIcon("people", isOn)
		chipFaceText(label, isOn)
		icon("chevronDown", 13, colors.mutedForeground)
	})
	menuPopover(trigger, isOpen, 240, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}, func(close func()) {
		choose := func(address string) func() {
			return func() {
				close()
				finding := conversationFind.Peek()
				finding.senderAddress = address
				conversationFind.Set(finding)
			}
		}
		menuRow("Anyone", choose(""))
		var seen []string
		for _, message := range shown().Messages {
			address := strings.ToLower(message.SenderAddress)
			if !slices.Contains(seen, address) {
				seen = append(seen, address)
				menuRow(message.SenderName, choose(address))
			}
		}
	})
}
