package screens

import (
	"errors"
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// inBackground runs work away from the window, then done with what went wrong, or "".
func (store *appStore) inBackground(work func() error, done func(problem string)) {
	c := ui.Current()
	go func() {
		err := work()
		c.Post(func() {
			if err != nil {
				done(err.Error())
			} else {
				done("")
			}
		})
	}()
}

func (store *appStore) accountsAdded() {
	store.hasAccounts.Set(true)
	store.goToPage(todayPage)
}

func (store *appStore) tryWithDemoMail() {
	if err := store.scritto.AddDemoMailbox(2000); err != nil {
		store.showConfirmation(err.Error())
		return
	}
	store.accountsAdded()
}

// welcomeHeading is the brand, a big greeting, what it says under it, and what Scritto promises.
func welcomeHeading(title string, intro string) {
	ui.Column().Style(s.Gap(16), s.Padding(40, 0, 16, 0)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Image(appLogo()).Style(s.Width(24), s.Height(24))
			ui.Text("Scritto").Style(heading(nil, 19))
		})
		ui.Text(title).Role(ui.RoleHeading).Style(heading(nil, 44), s.PaddingTop(16), s.LineHeight(1.1))
		ui.Text(intro).Style(s.MaxWidth(470), textStyle(15, colors.mutedForeground), s.LineHeight(1.5))
		ui.Row().Style(s.Gap(20)).Children(func() {
			welcomePromise("key", "Stays on this computer")
			welcomePromise("sync", "Works offline")
			welcomePromise("verified", "No account with us")
		})
	})
}

func welcomePromise(iconName string, text string) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		icon(iconName, 13, colors.ok)
		ui.Text(text).Style(textStyle(12.5, colors.ok), s.FontWeight(s.Medium))
	})
}

// welcomeColumn is the narrow centered column of the first screens.
func welcomeColumn(content func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(548), s.AlignSelf(s.Center), s.Padding(0, 24, 48, 24)).Children(content)
}

func problemText(problem *ui.Signal[string], extra s.Attr) {
	ui.Show(func() bool { return problem.Get() != "" }, func() {
		ui.Text(problem.Get).Role(ui.RoleAlert).Style(textStyle(13, colors.destructive), extra)
	})
}

// licenceView is the 7-day trial, or the licence key from buying. Also opened from the sidebar
// during the trial, to type the key.
func licenceView() {
	code := ui.NewSignal("")
	problem := ui.NewSignal("")
	isWaiting := ui.NewSignal(false)
	whileWaiting := func(work func() error) {
		if isWaiting.Peek() {
			return
		}
		isWaiting.Set(true)
		store.inBackground(work, func(found string) {
			problem.Set(found)
			isWaiting.Set(false)
			store.readLicence()
		})
	}
	enter := func() { whileWaiting(func() error { return store.scritto.EnterLicence(store.ctx, code.Peek()) }) }
	ui.DynamicOn(func() string {
		licence := store.licence.Get()
		switch {
		case licence.TrialDaysLeft != nil:
			return "trial"
		case licence.HasTrialEnded:
			return "ended"
		}
		return "first"
	}, func(state string) {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			if state == "trial" {
				pageHeader("Licence", nil, nil)
			}
			column := pageColumn
			if state == "first" {
				column = welcomeColumn
			}
			column(func() {
				if state == "first" {
					welcomeHeading("Welcome to Scritto", "Try everything free for 7 days. No account and no card: your mail stays on this computer.")
					ui.Row().Style(s.PaddingBottom(8)).Children(func() {
						ui.Dynamic(func() {
							label := "Start the free trial"
							if isWaiting.Get() {
								label = "Starting…"
							}
							button(label, func() { whileWaiting(func() error { return store.scritto.StartTrial(store.ctx) }) }, buttonOptions{look: confirm})
						})
					})
					sectionLabel("Bought Scritto already?", nil, "")
				}
				if state == "ended" {
					ui.Text("Your trial has ended").Role(ui.RoleHeading).Style(heading(nil, 28), s.Padding(40, 0, 4, 0))
					ui.Text("Thanks for trying Scritto. Buy a licence to keep using it: one payment, yours to keep. Your mail and everything else stay on this computer.").
						Style(textStyle(15, colors.mutedForeground), s.PaddingBottom(16))
				}
				if state == "trial" {
					ui.Text(func() string {
						days := 0
						if left := store.licence.Get().TrialDaysLeft; left != nil {
							days = *left
						}
						return daysLeftText(days) + " in your free trial. Bought a licence? Type the key from the email you got after buying, to keep Scritto."
					}).Style(textStyle(15, colors.mutedForeground), s.PaddingBottom(16))
				} else {
					ui.Text("Type the licence key from the email you got after buying Scritto.").Style(textStyle(13, colors.mutedForeground), s.PaddingBottom(12))
				}
				field("Licence key", code, "", false, enter)
				problemText(problem, s.PaddingTop(8))
				ui.Row().Style(s.Gap(8), s.PaddingTop(16)).Children(func() {
					ui.Spacer()
					button("Buy a licence", func() { ui.Current().OpenURL(store.licence.Peek().BuyAddress) }, buttonOptions{})
					look := confirm
					if state == "first" {
						look = bordered
					}
					ui.Dynamic(func() {
						label := "Use this key"
						if isWaiting.Get() {
							label = "Checking…"
						}
						button(label, enter, buttonOptions{look: look})
					})
				})
			})
		})
	})
}

type provider struct {
	id, name, detail, colour string
}

var providers = []provider{
	{"gmail", "Gmail", "Uses an app password", "#D2504A"},
	{"outlook", "Outlook", "Sign in with Microsoft in your browser", "#3E6EE8"},
	{"icloud", "iCloud", "Uses an app-specific password", "#8A8C96"},
	{"fastmail", "Fastmail", "Uses an API token", "#6B4FD8"},
	{"proton", "Proton Mail", "Through Proton Mail Bridge on this computer", "#5B4A9E"},
	{"imap", "Other mail account", "Any provider with IMAP and SMTP", ""},
}

var passwordHints = map[string]string{
	"gmail":    "Make an app password for Scritto in your Google account and paste its 16 letters here. Google asks you to turn on 2-Step Verification first. Some work and school accounts don't allow app passwords. Your Google calendar can be added on the Calendar page afterwards.",
	"icloud":   "Type your iCloud Mail address (…@icloud.com or @me.com). Make an app-specific password at account.apple.com, under Sign-In and Security.",
	"fastmail": "Make an API token in Fastmail under Settings, Privacy & Security, API tokens. Give it access to mail and to sending email.",
	"proton":   "Open Proton Mail Bridge, pick your account and copy the password it shows for mail apps. Bridge must keep running for Scritto to get your mail.",
}

func providerNamed(id string) provider {
	for _, choice := range providers {
		if choice.id == id {
			return choice
		}
	}
	return provider{}
}

// addAccountView is adding a mail account: pick the provider, then sign in. On the first start it
// greets the person and also offers demo mail.
func addAccountView(isWelcome bool) {
	chosen := ui.NewSignal("")
	chosenOrList := func() {
		ui.DynamicOn(chosen.Get, func(id string) {
			switch id {
			case "":
				providerList(func(id string) { chosen.Set(id) }, isWelcome)
			case "outlook":
				outlookSignIn(func() { chosen.Set("") })
			case "imap":
				otherAccountForm(func() { chosen.Set("") })
			default:
				passwordForm(id, func() { chosen.Set("") })
			}
		})
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		if isWelcome {
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				welcomeColumn(func() {
					welcomeHeading("Welcome to Scritto", "Add your mail to begin. It's downloaded to this computer and never leaves it, so you can read, search and write with no connection.")
					chosenOrList()
				})
			})
			return
		}
		pageHeader("Add an account", nil, nil)
		ui.ScrollView().Style(s.Grow(1)).Children(func() { pageColumn(chosenOrList) })
	})
}

func providerList(onChoose func(string), isWelcome bool) {
	isImporting := ui.NewSignal(false)
	importProblem := ui.NewSignal("")
	bringInThunderbirdMail := func() {
		if isImporting.Peek() {
			return
		}
		isImporting.Set(true)
		home, _ := os.UserHomeDir()
		addedCount := 0
		store.inBackground(func() error {
			count, err := store.scritto.ImportFromThunderbird(home)
			addedCount = count
			return err
		}, func(problem string) {
			isImporting.Set(false)
			importProblem.Set(problem)
			if problem == "" {
				added := itoa(addedCount) + " emails"
				if addedCount == 1 {
					added = "1 email"
				}
				store.showConfirmation("Brought in " + added + " from Thunderbird")
				store.accountsAdded()
			}
		})
	}
	ui.Column().Children(func() {
		sectionLabel("Where's your mail?", nil, "")
		card(func() {
			for index, choice := range providers {
				choiceRow(choice.name, func() string { return choice.detail }, func() { providerBadge(choice.name, choice.colour, "") }, func() { onChoose(choice.id) }, index == 0)
			}
			choiceRow("Mail from Thunderbird", func() string {
				if isImporting.Get() {
					return "Bringing in its mail…"
				}
				return "Its Local Folders, kept as an archived account"
			}, func() { providerBadge("Thunderbird", "", "archive") }, bringInThunderbirdMail, false)
		})
		problemText(importProblem, s.Padding(8, 4, 0, 4))
		if isWelcome {
			ui.Row().Style(s.MarginTop(14), s.Gap(12), s.Radius(cardRadius), s.BorderWidth(1), s.BorderStyle(s.Dashed),
				s.BorderColor(colors.border), s.Background(colors.muted.Alpha(0.4)), s.Padding(12, 16)).Children(func() {
				ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.BorderWidth(1), s.BorderColor(colors.border),
					s.Background(colors.card), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					icon("sparkle", 14, colors.mutedForeground)
				})
				ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
					ui.Text("Just looking around?").Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium))
					ui.Text("Made-up mail you can remove anytime").Style(textStyle(12.5, colors.mutedForeground))
				})
				button("Try with demo mail", store.tryWithDemoMail, buttonOptions{})
			})
		}
	})
}

// providerBadge is a provider's letter on its colour, or an icon for the others.
func providerBadge(name string, colour string, iconName string) {
	if colour == "" {
		if iconName == "" {
			iconName = "mail"
		}
		ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.BorderWidth(1), s.BorderColor(colors.border),
			s.Background(colors.muted), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
			icon(iconName, 14, colors.mutedForeground)
		})
		return
	}
	ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.Background(s.Hex(colour)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
		Children(func() {
			ui.Text(name[:1]).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
		})
}

func choiceRow(name string, detail func() string, badge func(), onPress func(), isFirst bool) {
	border := float32(1)
	if isFirst {
		border = 0
	}
	ui.ButtonBase().Label(func() string { return name + ", " + detail() }).OnClick(onPress).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(12), s.Padding(10, 16),
		s.BorderWidth(border, 0, 0, 0), s.BorderColor(colors.border),
		s.Hover(s.Background(colors.hover)), s.FocusVisible(s.Background(colors.selected)),
	).Children(func() {
		badge()
		ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
			ui.Text(name).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium))
			ui.Text(detail).Style(textStyle(12.5, colors.mutedForeground))
		})
		icon("next", 14, colors.faint)
	})
}

func passwordForm(providerID string, onBack func()) {
	emailAddress := ui.NewSignal("")
	password := ui.NewSignal("")
	isChecking := ui.NewSignal(false)
	problem := ui.NewSignal("")
	withCalendar := ui.NewSignal(true)
	addAccount := func() {
		if isChecking.Peek() {
			return
		}
		isChecking.Set(true)
		problem.Set("")
		newAccount := core.NewPasswordAccount{
			Provider: providerID, EmailAddress: emailAddress.Peek(), Password: password.Peek(),
			AddCalendar: providerID == "icloud" && withCalendar.Peek(),
		}
		store.inBackground(func() error { return store.scritto.AddPasswordAccount(store.ctx, newAccount) }, func(found string) {
			isChecking.Set(false)
			problem.Set(found)
			if found == "" {
				store.accountsAdded()
			}
		})
	}
	passwordLabel := "Password"
	switch providerID {
	case "gmail":
		passwordLabel = "App password"
	case "fastmail":
		passwordLabel = "API token"
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		sectionLabel(providerNamed(providerID).name, nil, "")
		field("Email address", emailAddress, "you@example.com", false, nil)
		field(passwordLabel, password, "", true, addAccount)
		ui.Text(passwordHints[providerID]).Style(textStyle(12.5, colors.mutedForeground))
		if providerID == "gmail" {
			appPasswordButton()
		}
		if providerID == "icloud" {
			calendarTooRow(withCalendar, "Also add the iCloud calendar")
		}
		problemText(problem, s.Of())
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.PaddingTop(8)).Children(func() {
			button("Back", onBack, buttonOptions{})
			ui.Dynamic(func() {
				label := "Add account"
				if isChecking.Get() {
					label = "Checking…"
				}
				button(label, addAccount, buttonOptions{look: confirm})
			})
		})
	})
}

// appPasswordButton opens the page where Google makes app passwords.
func appPasswordButton() {
	ui.Row().Children(func() {
		button("Make an app password", func() { ui.Current().OpenURL("https://myaccount.google.com/apppasswords") }, buttonOptions{look: quiet, icon: "arrow"})
	})
}

// otherAccountForm asks for the address and password first and looks up the servers itself. The
// server fields show when it found none, when signing in failed, or when the person asks for them;
// nothing is saved until Scritto has signed in to both servers.
func otherAccountForm(onBack func()) {
	emailAddress := ui.NewSignal("")
	password := ui.NewSignal("")
	signInName := ui.NewSignal("")
	imapHost := ui.NewSignal("")
	imapPort := ui.NewSignal("993")
	smtpHost := ui.NewSignal("")
	smtpPort := ui.NewSignal("465")
	showsServers := ui.NewSignal(false)
	working := ui.NewSignal("")
	problem := ui.NewSignal("")
	imapProblem := ui.NewSignal("")
	smtpProblem := ui.NewSignal("")
	hasChecked := ui.NewSignal(false)
	domainOf := func(address string) string {
		_, domain, _ := strings.Cut(strings.TrimSpace(address), "@")
		return domain
	}
	showProblems := func(err error) {
		var problems *core.MailServerProblems
		if errors.As(err, &problems) {
			imapProblem.Set(problems.IMAP)
			smtpProblem.Set(problems.SMTP)
			hasChecked.Set(true)
			showsServers.Set(true)
			return
		}
		problem.Set(err.Error())
	}
	newAccount := func() core.NewPasswordAccount {
		return core.NewPasswordAccount{
			Provider: "imap", EmailAddress: emailAddress.Peek(), Password: password.Peek(), SignInName: signInName.Peek(),
			IMAPHost: imapHost.Peek(), IMAPPort: portOr(imapPort.Peek(), 993),
			SMTPHost: smtpHost.Peek(), SMTPPort: portOr(smtpPort.Peek(), 465),
		}
	}
	isReady := func() bool {
		switch {
		case !strings.Contains(strings.TrimSpace(emailAddress.Peek()), "@") || domainOf(emailAddress.Peek()) == "":
			problem.Set("Please type the whole email address.")
		case password.Peek() == "":
			problem.Set("Please type the password.")
		case showsServers.Peek() && strings.TrimSpace(imapHost.Peek()) == "":
			problem.Set("Please type the IMAP server.")
		case showsServers.Peek() && strings.TrimSpace(smtpHost.Peek()) == "":
			problem.Set("Please type the SMTP server.")
		default:
			return true
		}
		return false
	}
	c := ui.Current()
	start := func() {
		if working.Peek() != "" {
			return
		}
		problem.Set("")
		imapProblem.Set("")
		smtpProblem.Set("")
		hasChecked.Set(false)
		if !isReady() {
			return
		}
		account := newAccount()
		lookUp := !showsServers.Peek()
		domain := domainOf(account.EmailAddress)
		if lookUp {
			working.Set("Looking up the settings for " + domain + "…")
		} else {
			working.Set("Signing in to " + strings.TrimSpace(account.IMAPHost) + " and " + strings.TrimSpace(account.SMTPHost) + "…")
		}
		go func() {
			if lookUp {
				settings, found := core.FindMailSettings(store.ctx, account.EmailAddress)
				c.Post(func() {
					if !found {
						working.Set("")
						showsServers.Set(true)
						problem.Set("Scritto couldn't find the settings for " + domain + ". Type them below: your mail provider's help pages have them.")
						return
					}
					imapHost.Set(settings.IMAPHost)
					imapPort.Set(itoa(settings.IMAPPort))
					smtpHost.Set(settings.SMTPHost)
					smtpPort.Set(itoa(settings.SMTPPort))
					if signInName.Peek() == "" {
						signInName.Set(settings.SignInName)
					}
					working.Set("Signing in to " + settings.IMAPHost + " and " + settings.SMTPHost + "…")
				})
				if !found {
					return
				}
				account.IMAPHost, account.IMAPPort, account.SMTPHost, account.SMTPPort = settings.IMAPHost, settings.IMAPPort, settings.SMTPHost, settings.SMTPPort
				if account.SignInName == "" {
					account.SignInName = settings.SignInName
				}
			}
			err := store.scritto.AddPasswordAccount(store.ctx, account)
			c.Post(func() {
				working.Set("")
				if err != nil {
					showProblems(err)
					return
				}
				store.accountsAdded()
			})
		}()
	}
	securityChoice := func(port *ui.Signal[string], startTLSPort string, tlsPort string) {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("Security").Style(textStyle(12, colors.mutedForeground), s.FontWeight(s.Semibold))
			ui.Row().Style(s.Gap(4), s.Height(32), s.Align(s.Center)).Children(func() {
				ui.Dynamic(func() {
					usesStartTLS := port.Get() == startTLSPort || (startTLSPort == "587" && port.Get() != tlsPort)
					look := func(isChosen bool) buttonLook {
						if isChosen {
							return soft
						}
						return quiet
					}
					button("SSL/TLS", func() { port.Set(tlsPort) }, buttonOptions{look: look(!usesStartTLS)})
					button("STARTTLS", func() { port.Set(startTLSPort) }, buttonOptions{look: look(usesStartTLS)})
				})
			})
		})
	}
	serverSection := func(title string, host *ui.Signal[string], placeholder string, port *ui.Signal[string],
		startTLSPort string, tlsPort string, serverProblem *ui.Signal[string]) {
		ui.Column().Style(s.Gap(8), s.PaddingTop(8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(textStyle(13, colors.foreground), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return hasChecked.Get() && serverProblem.Get() == "" }, func() {
					icon("done", 13, colors.ok)
					ui.Text("Signed in").Style(textStyle(12.5, colors.ok))
				})
			})
			ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1)).Children(func() { field("Server", host, placeholder, false, start) })
				ui.Column().Style(s.Width(80)).Children(func() { field("Port", port, "", false, start) })
				securityChoice(port, startTLSPort, tlsPort)
			})
			problemText(serverProblem, s.Of())
		})
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		sectionLabel(providerNamed("imap").name, nil, "")
		field("Email address", emailAddress, "you@example.com", false, start)
		field("Password", password, "", true, start)
		ui.Show(showsServers.Get, func() {
			field("User name", signInName, "The email address, unless your provider says otherwise", false, start)
			serverSection("Incoming mail (IMAP)", imapHost, "imap.example.com", imapPort, "143", "993", imapProblem)
			serverSection("Outgoing mail (SMTP)", smtpHost, "smtp.example.com", smtpPort, "587", "465", smtpProblem)
		})
		ui.Text(func() string {
			if showsServers.Get() {
				return "Scritto signs in to both servers before adding the account, and always connects securely."
			}
			return "Scritto finds your provider's servers and signs in to check them before adding the account. Your password stays in this computer's keychain."
		}).Style(textStyle(12.5, colors.mutedForeground))
		problemText(problem, s.Of())
		ui.Show(func() bool { return working.Get() != "" }, func() {
			ui.Text(working.Get).Style(textStyle(13, colors.mutedForeground))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.PaddingTop(8)).Children(func() {
			ui.Show(func() bool { return !showsServers.Get() }, func() {
				button("Set up manually", func() { showsServers.Set(true) }, buttonOptions{look: quiet})
			})
			ui.Spacer()
			button("Back", onBack, buttonOptions{})
			ui.Dynamic(func() {
				label := "Continue"
				switch {
				case working.Get() != "":
					label = "Checking…"
				case showsServers.Get():
					label = "Check and add"
				}
				button(label, start, buttonOptions{look: confirm})
			})
		})
	})
}

// calendarTooRow is the switch that brings in the account's calendar with its mail. The calendar can
// be hidden or removed later on the Calendar page, and the mail stays.
func calendarTooRow(isOn *ui.Signal[bool], label string) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.PaddingTop(4)).Children(func() {
		smallSwitch(isOn, label)
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(label).Style(textStyle(13, colors.foreground))
			ui.Text("You can hide or remove it later on the Calendar page; the mail stays.").Style(textStyle(12, colors.mutedForeground))
		})
	})
}

func portOr(typed string, otherwise int) int {
	port := 0
	for _, character := range typed {
		if character < '0' || character > '9' {
			return otherwise
		}
		port = port*10 + int(character-'0')
	}
	if port == 0 {
		return otherwise
	}
	return port
}

// signInInBrowser opens the provider's sign-in page and waits for the browser to come back.
func (store *appStore) signInInBrowser(providerID string, done func(problem string)) {
	address, err := store.scritto.StartBrowserSignIn(providerID)
	if err != nil {
		done(err.Error())
		return
	}
	ui.Current().OpenURL(address)
	store.inBackground(func() error { return store.scritto.FinishBrowserSignIn(store.ctx) }, func(problem string) {
		if problem == core.ErrSignInReplaced.Error() {
			return
		}
		if problem == "" {
			store.accountsAdded()
		}
		done(problem)
	})
}

func outlookSignIn(onBack func()) {
	isWaiting := ui.NewSignal(false)
	problem := ui.NewSignal("")
	signIn := func() {
		isWaiting.Set(true)
		store.signInInBrowser("outlook", func(found string) {
			problem.Set(found)
			isWaiting.Set(false)
		})
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		sectionLabel(providerNamed("outlook").name, nil, "")
		ui.Text(func() string {
			if isWaiting.Get() {
				return "Waiting for you to sign in to Microsoft in your browser…"
			}
			return "Microsoft's sign-in page opens in your browser. Scritto never sees your password."
		}).Style(textStyle(13.5, colors.foreground))
		problemText(problem, s.Of())
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.PaddingTop(8)).Children(func() {
			button("Back", onBack, buttonOptions{})
			ui.Show(func() bool { return !isWaiting.Get() }, func() {
				button("Continue in the browser", signIn, buttonOptions{look: confirm})
			})
		})
	})
}
