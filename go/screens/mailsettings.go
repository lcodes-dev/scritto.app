package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func init() {
	pageViews[blockedSendersPage] = blockedSendersView
	pageViews[rulesPage] = rulesView
	pageViews[senderAddressesPage] = senderAddressesView
}

func inputLook() s.Attr {
	return s.Of(s.Height(32), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.background), s.Padding(0, 8),
		s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
}

// blockedSendersView: the senders and domains the person blocked, whose mail stays hidden until unblocked.
func blockedSendersView() {
	blocked := func() []string { return store.settings.Get().BlockedSenders }
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Blocked senders", nil, nil)
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				card(func() {
					ui.For(blocked, func(address string) string { return address }, func(address string) {
						isDomain := strings.HasPrefix(address, "@")
						border := rowBorder()
						if address == ui.Untrack(blocked)[0] {
							border = s.Of()
						}
						ui.Row().Style(border, s.Gap(10), s.Padding(10, 16)).Children(func() {
							ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(colors.selected)).Children(func() {
								icon("block", 15, colors.foreground)
							})
							name, kind := address, "One sender"
							if isDomain {
								name, kind = "Everyone at "+address, "Whole domain"
							}
							rowNameAndDetail(name, kind)
							button("Unblock", func() {
								store.perform(core.UserAction{Type: "unblockSender", SenderOrDomain: address})
								readSettings()
							}, buttonOptions{})
						})
					})
					ui.Show(func() bool { return len(blocked()) == 0 }, func() {
						ui.Text("Nobody blocked.").Style(textStyle(bodyFontSize, colors.mutedForeground), s.TextAlign(s.Center), s.Padding(20))
					})
				})
			})
		})
	})
}

// rulesView: what happens to new mail on its own. A rule reads like a sentence, "When the sender contains
// “figma.com”, archive it", and also runs on the inbox when it is added.
func rulesView() {
	rules := screenSignal(core.RulesScreen{})
	readRules := func() {
		if screen, err := store.scritto.ReadRulesScreen(); err == nil {
			rules.Set(screen)
		}
	}
	readRules()
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Rules", nil, nil)
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				ui.Text("Rules run on new mail as soon as Scritto downloads it, while the app is open.").Style(textStyle(13, colors.mutedForeground), s.Padding(8, 4, 0, 4))
				sectionLabel("New rule", nil, "")
				newRuleForm(rules, readRules)
				ui.Show(func() bool { return len(rules.Get().Rules) > 0 }, func() {
					ui.Dynamic(func() {
						count := len(rules.Get().Rules)
						sectionLabel("Your rules", &count, "")
					})
					card(func() {
						ui.For(func() []core.RuleRow { return rules.Get().Rules }, wholeKey[core.RuleRow], func(rule core.RuleRow) {
							border := rowBorder()
							if rule.RuleID == ui.Untrack(rules.Get).Rules[0].RuleID {
								border = s.Of()
							}
							ui.Row().Style(border, s.Gap(12), s.Padding(10, 16)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
									ui.Text(rule.When).Style(textStyle(13.5, colors.foreground))
									ui.Text(rule.Then).Style(textStyle(12.5, colors.mutedForeground))
								})
								button("Delete", func() {
									reportProblem(store.scritto.RemoveRule(rule.RuleID))
									readRules()
									readSettings()
								}, buttonOptions{look: quiet, hint: "What the rule already did stays"})
							})
						})
					})
				})
			})
		})
	})
}

func newRuleForm(rules *ui.Signal[core.RulesScreen], readRules func()) {
	chosenField := ui.NewSignal("sender")
	contains := ui.NewSignal("")
	chosenAction := ui.NewSignal("archive")
	problem := ui.NewSignal("")
	ruleAdded := func(changed int) {
		contains.Set("")
		switch changed {
		case 0:
			store.showConfirmation("Rule added")
		case 1:
			store.showConfirmation("Rule added, it changed 1 email")
		default:
			store.showConfirmation("Rule added, it changed " + itoa(changed) + " emails")
		}
		readRules()
		readSettings()
		store.readScreensOnDisplay()
	}
	add := func() {
		newRule := core.NewRule{Field: chosenField.Peek(), Contains: contains.Peek(), Action: chosenAction.Peek()}
		var changed int
		store.inBackground(func() error {
			var err error
			changed, err = store.scritto.AddRule(newRule)
			return err
		}, func(addProblem string) {
			problem.Set(addProblem)
			if addProblem == "" {
				ruleAdded(changed)
			}
		})
	}
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(12)).Children(func() {
			ui.Text("When the").Style(textStyle(13.5, colors.foreground))
			ruleChoiceMenu("Part of the email", func() []core.RuleChoice { return rules.Get().Fields }, chosenField)
			ui.Text("contains").Style(textStyle(13.5, colors.foreground))
			ui.TextInputBase(contains).Placeholder("figma.com").OnSubmit(add).Label("Words the email contains").Style(inputLook(), s.Width(192), s.FontSize(13.5))
			ruleChoiceMenu("What happens", func() []core.RuleChoice { return rules.Get().Actions }, chosenAction)
			ui.Spacer()
			button("Add rule", add, buttonOptions{look: confirm})
		})
		problemText(problem, s.Padding(0, 4))
	})
}

func ruleChoiceMenu(label string, choices func() []core.RuleChoice, chosen *ui.Signal[string]) {
	isOpen := ui.NewSignal(false)
	chosenName := func() string {
		for _, choice := range choices() {
			if choice.ID == chosen.Get() {
				return choice.Name
			}
		}
		return ""
	}
	trigger := ui.ButtonBase().Label(func() string { return label + ": " + chosenName() }).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(4), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(0, 10), s.Hover(s.Background(colors.hover))).Children(func() {
		ui.Text(func() string { return strings.ToLower(chosenName()) }).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium))
		icon("chevronDown", 13, colors.faint)
	})
	menuPopover(trigger, isOpen, 200, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}, func(close func()) {
		for _, choice := range choices() {
			menuRow(choice.Name, func() {
				close()
				chosen.Set(choice.ID)
			})
		}
	})
}

// senderAddressesView: the addresses each account sends from, with the name people see and the signature
// that goes under every email from that address.
func senderAddressesView() {
	addresses := screenSignal(core.SenderAddressesScreen{})
	readAddresses := func() {
		if screen, err := store.scritto.ReadSenderAddressesScreen(); err == nil {
			addresses.Set(screen)
		}
	}
	readAddresses()
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Addresses and signatures", nil, nil)
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				ui.For(func() []core.AccountSenderAddresses { return addresses.Get().Accounts }, wholeKey[core.AccountSenderAddresses], func(account core.AccountSenderAddresses) {
					accountAddresses(account, readAddresses)
				})
			})
		})
	})
}

func accountAddresses(account core.AccountSenderAddresses, readAddresses func()) {
	newAddress := ui.NewSignal("")
	problem := ui.NewSignal("")
	add := func() {
		if err := store.scritto.AddSenderAddress(account.AccountID, newAddress.Peek()); err != nil {
			problem.Set(err.Error())
			return
		}
		problem.Set("")
		newAddress.Set("")
		readAddresses()
	}
	sectionLabel(account.AccountName, nil, "")
	card(func() {
		for index, address := range account.SenderAddresses {
			senderAddressForm(address, index == 0, readAddresses)
		}
		ui.Row().Style(rowBorder(), s.Gap(8), s.Padding(10, 16)).Children(func() {
			ui.TextInputBase(newAddress).Placeholder("Another address this account can send from").OnSubmit(add).
				Label("New sender address for "+account.AccountName).Style(inputLook(), s.Grow(1))
			button("Add address", add, buttonOptions{})
		})
		problemText(problem, s.Padding(0, 16, 10, 16))
	})
}

// senderAddressForm: the account's own address can't be removed.
func senderAddressForm(address core.SenderAddress, isAccountsOwn bool, readAddresses func()) {
	displayName := ui.NewSignal(address.DisplayName)
	signature := ui.NewSignal(address.Signature)
	hasChanges := func() bool { return displayName.Get() != address.DisplayName || signature.Get() != address.Signature }
	border := rowBorder()
	if isAccountsOwn {
		border = s.Of()
	}
	ui.Column().Style(border, s.Gap(8), s.Padding(12, 16)).Children(func() {
		ui.Text(address.EmailAddress).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Semibold))
		ui.TextInputBase(displayName).Placeholder("Your name, as people see it").Label("Name for " + address.EmailAddress).Style(inputLook())
		ui.TextAreaBase(signature).Lines(3, 12).Placeholder("Signature").Label("Signature for "+address.EmailAddress).Style(inputLook(),
			s.Height(s.Auto), s.MinHeight(64), s.Padding(6, 8))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			if !isAccountsOwn {
				button("Remove", func() {
					reportProblem(store.scritto.RemoveSenderAddress(address.ID))
					readAddresses()
				}, buttonOptions{look: quiet})
			}
			ui.Show(hasChanges, func() {
				button("Save", func() {
					changed := address
					changed.DisplayName, changed.Signature = displayName.Peek(), signature.Peek()
					reportProblem(store.scritto.SaveSenderAddress(changed))
					readAddresses()
				}, buttonOptions{look: confirm})
			})
		})
	})
}
