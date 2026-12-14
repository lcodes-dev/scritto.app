package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// sendersDecided is how many senders were let in or blocked since the page opened, for "2 of 4".
var sendersDecided *ui.Signal[int]

// newSenderToShowFirst is the sender a pressed notification is about.
var newSenderToShowFirst *ui.Signal[string]

// newSendersInOrder puts the sender a notification is about first.
func newSendersInOrder() []core.NewSender {
	senders := store.today.Get().NewSenders
	wanted := strings.ToLower(newSenderToShowFirst.Get())
	for index, sender := range senders {
		if index > 0 && strings.ToLower(sender.SenderAddress) == wanted {
			return append([]core.NewSender{sender}, append(senders[:index:index], senders[index+1:]...)...)
		}
	}
	return senders
}

func decideFirstNewSender(actionType string) {
	senders := newSendersInOrder()
	if len(senders) == 0 {
		return
	}
	store.perform(core.UserAction{Type: actionType, SenderAddress: senders[0].SenderAddress})
	sendersDecided.Set(sendersDecided.Peek() + 1)
}

func allowFirstNewSender() { decideFirstNewSender("allowSender") }

func blockFirstNewSender() { decideFirstNewSender("blockSender") }

// newSendersView shows new senders one at a time: who they are, their first email, and Block (B) or Allow (A).
// The rest wait below; ⌘Z takes the last choice back.
func newSendersView() {
	sendersDecided.Set(0)
	senders := newSendersInOrder
	total := func() int { return sendersDecided.Get() + len(senders()) }
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("New senders", func() string {
			if len(senders()) == 0 {
				return ""
			}
			return itoa(sendersDecided.Get()+1) + " of " + itoa(total())
		}, nil)
		ui.ScrollView().TrackScroll(keptScroll("newsenders")).Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				ui.DynamicOn(func() string {
					if found := senders(); len(found) > 0 {
						return found[0].SenderAddress
					}
					return ""
				}, func(address string) {
					if address == "" {
						ui.Text("Nobody new is waiting. All clear.").Style(textStyle(bodyFontSize, colors.mutedForeground), s.TextAlign(s.Center), s.Padding(32))
						return
					}
					ui.Box().Style(s.MarginBottom(16), s.Height(4), s.Overflow(s.Clip), s.Radius(999), s.Background(colors.border)).Children(func() {
						ui.Box().Style(s.Height(4), s.Radius(999), s.Background(colors.primary),
							s.Width(func() s.Length { return s.Percent(100 * float32(sendersDecided.Get()) / float32(max(total(), 1))) }))
					})
					senderToDecide(senders()[0])
				})
				ui.Show(func() bool { return len(senders()) > 1 }, func() {
					ui.Text("Up next").Role(ui.RoleHeading).Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold), s.Padding(24, 4, 8, 4))
					card(func() {
						ui.For(func() []core.NewSender { return senders()[1:] }, wholeKey[core.NewSender], func(sender core.NewSender) {
							ui.Row().Style(s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(10, 16)).Children(func() {
								avatar(sender.SenderName, 24, "")
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
									ui.Text(sender.SenderName).Style(textStyle(13, colors.foreground), s.SingleLine(true))
									ui.Text(sender.Subject).Style(textStyle(13, colors.mutedForeground), s.SingleLine(true), s.Shrink(1))
								})
								ui.Text(sender.TimeLabel).Style(textStyle(12, colors.faint))
							})
						})
					})
				})
			})
		})
	})
}

func senderToDecide(sender core.NewSender) {
	domain := sender.SenderAddress[strings.LastIndex(sender.SenderAddress, "@")+1:]
	card(func() {
		ui.Row().Style(s.Gap(14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(16, 20)).Children(func() {
			avatar(sender.SenderName, 40, "")
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(sender.SenderName).Style(textStyle(17, colors.foreground), s.FontWeight(s.Semibold))
				ui.Text(sender.SenderAddress).Style(textStyle(12.5, colors.mutedForeground))
			})
			if sender.Tag != "" {
				ui.Text(sender.Tag).Style(textStyle(12, colors.ok), s.Radius(5), s.Background(colors.okSoft), s.Padding(2, 8))
			}
		})
		ui.ButtonBase().Label("Read "+sender.Subject).OnClick(func() { store.showConversation(sender.ConversationID) }).Style(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4), s.Padding(16, 20), s.Hover(s.Background(colors.hover))).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(sender.Subject).Style(textStyle(14, colors.foreground), s.FontWeight(s.Medium), s.Grow(1))
				ui.Text(sender.TimeLabel).Style(textStyle(12, colors.faint))
			})
			ui.Text(sender.Preview).Style(textStyle(13, colors.mutedForeground), s.LineHeight(20.0/13), s.MaxLines(3))
		})
		ui.Row().Style(s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.Padding(12, 20)).Children(func() {
			button("Block everyone at "+domain, func() {
				store.perform(core.UserAction{Type: "blockSendersDomain", SenderAddress: sender.SenderAddress})
				sendersDecided.Set(sendersDecided.Peek() + 1)
			}, buttonOptions{shortLabel: "Block @" + domain, look: quiet})
			ui.Spacer()
			button("Block", blockFirstNewSender, buttonOptions{icon: "block", hint: "B · hides all their mail"})
			button("Allow", allowFirstNewSender, buttonOptions{icon: "done", look: primary, hint: "A · their mail goes to the inbox"})
		})
	})
}
