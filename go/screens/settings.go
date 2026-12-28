package screens

import (
	"errors"
	"github.com/egoist/mygo"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

var (
	connectionsScreen *ui.Signal[core.ConnectionsScreen]
	aiAppsScreen      *ui.Signal[core.ClaudeCodeAndCodexScreen]
)

func resetSettingsState() {
	connectionsScreen = screenSignal(core.ConnectionsScreen{})
	aiAppsScreen = screenSignal(core.ClaudeCodeAndCodexScreen{})
}

func readConnectionsAndAiApps() {
	if screen, err := store.scritto.ReadConnectionsScreen(); err == nil {
		connectionsScreen.Set(screen)
	}
	if screen, err := store.scritto.ReadClaudeCodeAndCodexScreen(); err == nil {
		aiAppsScreen.Set(screen)
	}
}

func readSettings() {
	if settings, err := store.scritto.ReadSettingsScreen(); err == nil {
		store.settings.Set(settings)
	}
}

func chooseLook(theme string, appearance string) {
	reportProblem(store.scritto.ChooseLook(theme, appearance))
	readSettings()
}

func chooseAppIcon(appIcon string) {
	reportProblem(store.scritto.ChooseAppIcon(appIcon))
	readSettings()
}

// ShowChosenAppIcon shows the icon chosen in Settings in the Dock or the app list, the theme icon in the
// theme's light or dark; the app sets it, test runs leave the system alone.
var ShowChosenAppIcon func(appIcon string, themeID string, dark bool)

// showChosenAppIcon keeps the Dock's icon as chosen, again when the theme or light and dark change.
func showChosenAppIcon() {
	ui.Effect(func() {
		chosen := store.settings.Get()
		dark := ui.Current().Theme().Dark
		if ShowChosenAppIcon != nil && chosen.AppIcon != "" {
			ShowChosenAppIcon(chosen.AppIcon, chosen.Theme, dark)
		}
	})
}

func countLabel(count int, one string, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return itoa(count) + " " + many
}

// blockedSummary is "1 domain, 2 senders" or "None".
func blockedSummary(blocked []string) string {
	domains := 0
	for _, address := range blocked {
		if strings.HasPrefix(address, "@") {
			domains++
		}
	}
	parts := []string{}
	if domains > 0 {
		parts = append(parts, countLabel(domains, "domain", "domains"))
	}
	if senders := len(blocked) - domains; senders > 0 {
		parts = append(parts, countLabel(senders, "sender", "senders"))
	}
	if len(parts) == 0 {
		return "None"
	}
	return strings.Join(parts, ", ")
}

// aiAppsSummary is "Claude Code: last used 11:26 · Codex: not set up yet".
func aiAppsSummary(screen core.ClaudeCodeAndCodexScreen) string {
	parts := []string{}
	for _, app := range screen.Apps {
		detail := app.Detail
		if detail != "" {
			detail = strings.ToLower(detail[:1]) + detail[1:]
		}
		parts = append(parts, app.Name+": "+detail)
	}
	return strings.Join(parts, " · ")
}

// settingsView: accounts, connections, Claude Code and Codex, mail, new senders, and last the look.
func settingsView() {
	settings := store.settings.Get
	switchNamed := func(setting string) func() core.SettingSwitch {
		return func() core.SettingSwitch {
			for _, choice := range settings().Switches {
				if choice.Setting == setting {
					return choice
				}
			}
			return core.SettingSwitch{Setting: setting}
		}
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Settings", nil, nil)
		ui.ScrollView().TrackScroll(keptScroll("settings")).Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				ui.Text("Mail, to-dos, calendar and notes all live on this computer. Nothing here needs an internet connection.").Style(
					textStyle(13.5, colors.mutedForeground), s.LineHeight(1.5), s.Padding(0, 4, 4, 4))
				sectionLabel("Accounts", nil, "")
				card(func() {
					ui.For(func() []core.SidebarAccount { return store.sidebar.Get().Accounts }, wholeKey[core.SidebarAccount], accountRow)
					ui.Row().Style(rowBorder(), s.Padding(10, 16)).Children(func() {
						button("Add account", func() { store.goToPage(addAccountPage) }, buttonOptions{icon: "add"})
					})
				})
				sectionLabel("Connections", nil, "Imports become to-dos")
				card(func() {
					ui.For(func() []core.ConnectionRow { return connectionsScreen.Get().Connected }, wholeKey[core.ConnectionRow], func(connection core.ConnectionRow) {
						detail, summary := connection.Detail, "Connected"
						if connection.SyncProblem != "" {
							detail, summary = connection.SyncProblem, "Needs a look"
						}
						pageRow(connection.Name, detail, summary, connectionsPage, connection.ConnectionID == ui.Untrack(connectionsScreen.Get).Connected[0].ConnectionID)
					})
					ui.Dynamic(func() {
						name := "GitHub, Jira, Linear and Todoist"
						if len(connectionsScreen.Get().Connected) > 0 {
							name = "Add a connection"
						}
						pageRow(name, "Bring in issues and tasks assigned to you", "", connectionsPage, len(connectionsScreen.Get().Connected) == 0)
					})
				})
				sectionLabel("Claude Code and Codex", nil, "")
				card(func() {
					ui.Dynamic(func() {
						summary := "Off"
						if aiAppsScreen.Get().IsOn {
							summary = "On"
						}
						pageRow("Draft replies with your coding agent", aiAppsSummary(aiAppsScreen.Get()), summary, claudeCodeAndCodexPage, true)
					})
					switchRow(switchNamed("find_meetings_in_mail"), false)
					switchRow(switchNamed("meeting_notes_on_join"), false)
					ui.Row().Style(rowBorder(), s.Gap(12), s.Padding(10, 16)).Children(func() {
						rowNameAndDetail("Newsletters and notifications", "Sorted into bundles by a small model that runs on this computer, in most languages")
						ui.Text(func() string { return settings().BundleModelStatus }).Style(textStyle(12.5, colors.mutedForeground))
					})
				})
				sectionLabel("Mail", nil, "")
				card(func() {
					switchRow(switchNamed("notifications"), true)
					notificationTestRow()
					pageRow("Sender addresses and signatures", "The addresses you write from, each with its own signature", "", senderAddressesPage, false)
					ui.Dynamic(func() { pageRow("Rules", "", countLabel(settings().RuleCount, "rule", "rules"), rulesPage, false) })
				})
				sectionLabel("New senders", nil, "")
				card(func() {
					switchRow(switchNamed("hold_new_senders"), true)
					ui.Dynamic(func() { pageRow("Blocked", "", blockedSummary(settings().BlockedSenders), blockedSendersPage, false) })
				})
				sectionLabel("Appearance", nil, "")
				card(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(10), s.Padding(14)).Children(func() {
						for _, theme := range themes {
							themeCard(theme)
						}
					})
					ui.Row().Style(rowBorder(), s.Gap(12), s.Padding(10, 16)).Children(func() {
						rowNameAndDetail("Light or dark", "Match system follows your computer")
						ui.Row().Style(s.Radius(radius), s.Background(colors.muted), s.Padding(2)).Children(func() {
							appearanceToggle("Light", "light")
							appearanceToggle("Dark", "dark")
							appearanceToggle("Match system", "auto")
						})
					})
					ui.Row().Style(rowBorder(), s.Gap(12), s.Padding(10, 16)).Children(func() {
						rowNameAndDetail("App icon", "In the Dock or your app list. Your theme changes with the theme and with light or dark")
						ui.Dynamic(func() {
							chosen := store.settings.Get()
							appIconChoice("theme", "Your theme", ThemeAppIconDrawing(paperLogo, chosen.Theme, ui.Current().Theme().Dark))
						})
						appIconChoice("paper", "Paper", paperLogo)
						appIconChoice("plum", "Plum", plumLogo)
						appIconChoice("green", "Green", greenLogo)
					})
				})
			})
		})
	})
}

func rowBorder() s.Attr {
	return s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border))
}

func rowNameAndDetail(name string, detail string) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
		ui.Text(name).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium))
		if detail != "" {
			ui.Text(detail).Style(textStyle(12.5, colors.mutedForeground))
		}
	})
}

// boundSignal follows what read gives, and calls onChange when the person changes it.
func boundSignal[T comparable](read func() T, onChange func(T)) *ui.Signal[T] {
	value := ui.NewSignal(ui.Untrack(read))
	ui.Watch(read, func(latest T, _ T) { value.Set(latest) })
	whenChanged(value, func(changed T) {
		if changed != ui.Untrack(read) {
			onChange(changed)
		}
	})
	return value
}

func switchRow(choice func() core.SettingSwitch, isFirst bool) {
	first := ui.Untrack(choice)
	isOn := boundSignal(func() bool { return choice().IsOn }, func(on bool) { switchSetting(first.Setting, on) })
	border := rowBorder()
	if isFirst {
		border = s.Of()
	}
	ui.Row().Style(border, s.Gap(12), s.Padding(10, 16)).Children(func() {
		rowNameAndDetail(first.Name, first.Detail)
		settingSwitch(isOn, first.Name)
	})
}

func settingSwitch(isOn *ui.Signal[bool], label string) {
	ui.SwitchBase(isOn).Label(label).Style(s.Width(36), s.Height(20), s.Radius(999), s.Padding(0, 2), s.Align(s.Center),
		s.Background(colors.border), s.Checked(s.Background(colors.primary))).Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(s.RGB(255, 255, 255)),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.15)}),
			s.Dynamic(func() s.Attr {
				if isOn.Get() {
					return s.MarginLeft(16)
				}
				return s.MarginLeft(0)
			}))
	})
}

// pageRow is a row that opens a page of its own, with what it holds on the right.
func pageRow(name string, detail string, summary string, target page, isFirst bool) {
	label := name
	if summary != "" {
		label += ", " + summary
	}
	border := rowBorder()
	if isFirst {
		border = s.Of()
	}
	ui.ButtonBase().Label(label).OnClick(func() { store.goToPage(target) }).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
		border, s.Padding(10, 16), s.Hover(s.Background(colors.hover))).Children(func() {
		rowNameAndDetail(name, detail)
		if summary != "" {
			ui.Text(summary).Style(textStyle(12.5, colors.mutedForeground))
		}
		icon("next", 14, colors.faint)
	})
}

// themeCard is a theme to choose: a small picture of it (sidebar, accent and page), its name and what it is like.
func themeCard(theme themeChoice) {
	isChosen := func() bool { return store.settings.Get().Theme == theme.ID }
	page, accent, sidebar := s.Hex(theme.Swatches[0]), s.Hex(theme.Swatches[1]), s.Hex(theme.Swatches[2])
	grey := func(alpha float32) s.Color { return s.RGBA(140, 140, 140, alpha) }
	bar := func(width float32, height float32, colour s.Color) {
		ui.Box().Style(s.Width(s.Percent(width)), s.Height(height), s.Radius(999), s.Background(colour))
	}
	ui.ButtonBase().Label(theme.Name+" theme").AccessSelected(isChosen).OnClick(func() { chooseLook(theme.ID, store.settings.Peek().Appearance) }).Style(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(220), s.Grow(1), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Padding(8), s.Hover(s.Background(colors.hover)), s.When(isChosen, s.Of(s.BorderWidth(2), s.BorderColor(colors.primary), s.Padding(7))),
	).Children(func() {
		ui.Row().Style(s.Height(58), s.Align(s.Stretch), s.Overflow(s.Clip), s.Radius(8), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(page)).Children(func() {
			ui.Column().Style(s.Width(s.Percent(34)), s.Gap(4), s.Padding(6), s.Background(sidebar)).Children(func() {
				bar(80, 6, accent)
				bar(60, 6, grey(0.33))
				bar(75, 6, grey(0.33))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4), s.Padding(8)).Children(func() {
				bar(50, 8, grey(0.53))
				bar(80, 6, grey(0.33))
				bar(66, 6, grey(0.33))
			})
		})
		ui.Column().Style(s.Gap(1), s.Padding(0, 2)).Children(func() {
			ui.Text(theme.Name).Style(textStyle(13, colors.foreground), s.FontWeight(s.Semibold))
			ui.Text(theme.Description).Style(textStyle(11.5, colors.mutedForeground))
		})
	})
}

func appearanceToggle(label string, appearance string) {
	isChosen := func() bool { return store.settings.Get().Appearance == appearance }
	ui.ButtonBase().Label(label+" appearance").AccessSelected(isChosen).OnClick(func() { chooseLook(store.settings.Peek().Theme, appearance) }).Style(
		s.Height(24), s.Justify(s.Center), s.Radius(6), s.Padding(0, 10), s.Hover(s.Background(colors.hover)),
		s.When(isChosen, s.Of(s.Background(colors.card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.08)})))).Children(func() {
		ui.Text(label).Style(textStyle(12.5, colors.foreground), s.When(isChosen, s.FontWeight(s.Semibold)))
	})
}

func appIconChoice(appIcon string, name string, picture []byte) {
	isChosen := func() bool { return store.settings.Get().AppIcon == appIcon }
	ui.ButtonBase().Label(name+" app icon").AccessSelected(isChosen).OnClick(func() { chooseAppIcon(appIcon) }).Style(
		s.Direction(s.Vertical), s.Align(s.Center), s.Gap(3), s.Radius(12), s.BorderWidth(2), s.BorderColor(s.Transparent),
		s.Padding(4, 6), s.Hover(s.Background(colors.hover)), s.When(isChosen, s.BorderColor(colors.primary))).Children(func() {
		ui.Image(ui.MustParseSVG(picture)).Style(s.Width(40), s.Height(40))
		ui.Text(name).Style(textStyle(11.5, colors.mutedForeground))
	})
}

type accountDialog string

const (
	noAccountDialog      accountDialog = ""
	archiveAccountDialog accountDialog = "archive"
	removeAccountDialog  accountDialog = "remove"
	signInAgainDialog    accountDialog = "signIn"
)

// accountRow is an account in Settings, with what it is doing. Its menu signs in to it again, turns its
// notifications on or off, archives it, removes it with its mail, or, once archived, opens its mail and
// exports it as an mbox file.
func accountRow(account core.SidebarAccount) {
	openDialog := ui.NewSignal(noAccountDialog)
	isMenuOpen := ui.NewSignal(false)
	close := func() { openDialog.Set(noAccountDialog) }
	ui.Row().Style(rowBorder(), s.Gap(10), s.Padding(10, 16)).Children(func() {
		ui.Box().Style(s.Margin(0, 4)).Children(func() { dot(8, s.Hex(account.Color)) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(account.EmailAddress).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
			statusColour := colors.mutedForeground
			if account.HasSyncProblem {
				statusColour = colors.destructive
			}
			status := account.Name + " · " + account.SyncStatus
			if account.NotificationsOff && !account.IsArchived {
				status += " · Notifications off"
			}
			ui.Text(status).Style(textStyle(12.5, statusColour), s.MaxLines(2))
		})
		if account.HasSyncProblem && account.SignIn != "" {
			button("Sign in again", func() { openDialog.Set(signInAgainDialog) }, buttonOptions{})
		}
		if account.IsPaused {
			button("Resume syncing", func() { store.pauseSyncing(account.AccountID, false) }, buttonOptions{shortLabel: "Resume"})
		}
		trigger := popupTrigger("More for "+account.EmailAddress, "more", quiet, isMenuOpen, true)
		menuPopover(trigger, isMenuOpen, 220, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4}, func(closeMenu func()) {
			choose := func(onSelect func()) func() {
				return func() {
					closeMenu()
					onSelect()
				}
			}
			if account.SignIn != "" {
				menuRow("Sign in again…", choose(func() { openDialog.Set(signInAgainDialog) }))
			}
			if !account.IsArchived && account.SignIn != "" {
				label := "Pause syncing"
				if account.IsPaused {
					label = "Resume syncing"
				}
				menuRow(label, choose(func() { store.pauseSyncing(account.AccountID, !account.IsPaused) }))
			}
			if !account.IsArchived {
				label := "Turn off notifications"
				if account.NotificationsOff {
					label = "Turn on notifications"
				}
				menuRow(label, choose(func() { store.setAccountNotifications(account.AccountID, account.NotificationsOff) }))
			}
			if account.IsArchived {
				menuRow("Open its mail", choose(func() { store.showArchivedAccount(account.AccountID) }))
				menuRow("Export as mbox", choose(func() { exportAccountAsMbox(account.AccountID) }))
			} else {
				menuRow("Archive this account…", choose(func() { openDialog.Set(archiveAccountDialog) }))
			}
			menuRow("Remove this account…", choose(func() { openDialog.Set(removeAccountDialog) }))
		})
	})
	ui.DialogFor(openDialog, func(shown accountDialog, panel ui.Element) {
		dialogPanel(panel, 420)
		switch shown {
		case archiveAccountDialog:
			confirmDialog("Archive "+account.Name+"?",
				"Scritto stops syncing it and forgets its password. Its mail stays on this computer, read-only, and leaves the inbox and Today. Sign in again to sync it again.",
				"Archive", close, func() {
					reportProblem(store.scritto.ArchiveAccount(account.AccountID))
					store.showConfirmation("Account archived")
					store.readScreensOnDisplay()
				})
		case removeAccountDialog:
			confirmDialog("Remove "+account.EmailAddress+"?",
				"Scritto deletes its mail, drafts and folders from this computer and forgets its password. The mail on the server stays as it is, and the account can be added again.",
				"Remove", close, func() {
					if err := store.scritto.RemoveAccount(account.AccountID); err != nil {
						store.showConfirmation(err.Error())
						return
					}
					store.showConfirmation("Account removed")
					store.readScreensOnDisplay()
				})
		case signInAgainDialog:
			ui.Text("Sign in to "+account.EmailAddress+" again").Role(ui.RoleHeading).Style(textStyle(15, colors.foreground), s.FontWeight(s.Semibold))
			if account.SignIn == "browser" {
				browserSignInAgain(account, close)
			} else {
				passwordSignInAgain(account, close)
			}
		}
	})
}

// dialogPanel gives a dialog the app's look.
func dialogPanel(panel ui.Element, width float32) {
	panel.Style(s.Width(width), s.Gap(12), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(20),
		bigShadow(), s.Font(sansFont), s.FontSize(bodyFontSize), s.TextColor(colors.foreground))
}

func confirmDialog(title string, text string, confirmLabel string, onClose func(), onConfirm func()) {
	ui.Text(title).Role(ui.RoleHeading).Style(textStyle(15, colors.foreground), s.FontWeight(s.Semibold))
	ui.Text(text).Style(textStyle(13.5, colors.mutedForeground))
	dialogButtons(func() {
		button("Cancel", onClose, buttonOptions{})
		button(confirmLabel, func() {
			onClose()
			onConfirm()
		}, buttonOptions{look: confirm})
	})
}

func browserSignInAgain(account core.SidebarAccount, onDone func()) {
	isWaiting := ui.NewSignal(false)
	problem := ui.NewSignal("")
	signIn := func() {
		address, err := store.scritto.StartSigningInAgain(account.AccountID)
		if err != nil {
			problem.Set(err.Error())
			return
		}
		isWaiting.Set(true)
		problem.Set("")
		ui.Current().OpenURL(address)
		store.inBackground(func() error { return store.scritto.FinishBrowserSignIn(store.ctx) }, func(found string) {
			if found == core.ErrSignInReplaced.Error() {
				return
			}
			isWaiting.Set(false)
			problem.Set(found)
			if found == "" {
				store.showConfirmation("Signed in again")
				store.readScreensOnDisplay()
				onDone()
			}
		})
	}
	ui.Text(func() string {
		if isWaiting.Get() {
			return "Waiting for you to sign in in your browser…"
		}
		return "The sign-in page opens in your browser. Allow every permission Scritto asks for, or it can't read your mail."
	}).Style(textStyle(13.5, colors.mutedForeground))
	problemText(problem, s.Of())
	dialogButtons(func() {
		button("Cancel", onDone, buttonOptions{})
		ui.Show(func() bool { return !isWaiting.Get() }, func() {
			button("Continue in the browser", signIn, buttonOptions{look: confirm})
		})
	})
}

func passwordSignInAgain(account core.SidebarAccount, onDone func()) {
	password := ui.NewSignal("")
	isChecking := ui.NewSignal(false)
	problem := ui.NewSignal("")
	save := func() {
		if isChecking.Peek() {
			return
		}
		isChecking.Set(true)
		problem.Set("")
		typed := password.Peek()
		store.inBackground(func() error { return store.scritto.SignInAgainWithPassword(store.ctx, account.AccountID, typed) }, func(found string) {
			isChecking.Set(false)
			problem.Set(found)
			if found == "" {
				store.readScreensOnDisplay()
				onDone()
			}
		})
	}
	field("Password", password, "", true, save)
	ui.Text("For Gmail and iCloud, an app password. For Fastmail, an API token. For Proton Mail, the password Bridge shows.").Style(
		textStyle(12.5, colors.mutedForeground))
	problemText(problem, s.Of())
	dialogButtons(func() {
		button("Cancel", onDone, buttonOptions{})
		ui.Dynamic(func() {
			label := "Sign in"
			if isChecking.Get() {
				label = "Checking…"
			}
			button(label, save, buttonOptions{look: confirm})
		})
	})
}

func switchSetting(setting string, isOn bool) {
	reportProblem(store.scritto.SwitchSetting(setting, isOn))
	if settings, err := store.scritto.ReadSettingsScreen(); err == nil {
		store.settings.Set(settings)
	}
}

func settingIsOn(setting string) bool {
	for _, choice := range store.settings.Get().Switches {
		if choice.Setting == setting {
			return choice.IsOn
		}
	}
	return false
}

// notificationTestRow sends a notification to see that macOS lets them through, and says what to do when it doesn't.
func notificationTestRow() {
	answer := ui.NewSignal("")
	ui.Row().Style(rowBorder(), s.Gap(12), s.Padding(10, 16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text("Test notifications").Style(textStyle(13.5, colors.foreground))
			ui.Text(func() string {
				if answer.Get() != "" {
					return answer.Get()
				}
				return "Sends one now, to see that macOS shows them"
			}).Style(textStyle(12.5, colors.mutedForeground))
		})
		ui.Show(func() bool { return strings.HasPrefix(answer.Get(), "macOS") }, func() {
			button("Open System Settings", func() {
				ui.Current().OpenURL("x-apple.systempreferences:com.apple.Notifications-Settings.extension")
			}, buttonOptions{look: quiet})
		})
		button("Send", func() {
			context := ui.Current()
			go func() {
				err := showNotification("", "Scritto", "Notifications work. New mail and things that need you show like this.")
				context.Post(func() {
					switch {
					case errors.Is(err, mygo.ErrNotificationsDenied):
						answer.Set("macOS keeps Scritto's notifications off: turn them on in System Settings → Notifications → Scritto")
					case err != nil:
						answer.Set("It couldn't be sent: " + err.Error())
					default:
						answer.Set("Sent. If none showed, check Focus and System Settings → Notifications → Scritto")
					}
				})
			}()
		}, buttonOptions{})
	})
}
