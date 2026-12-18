package screens

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

var serviceColours = map[string]string{
	"github":  "#24292f",
	"jira":    "#1868db",
	"linear":  "#5e6ad2",
	"todoist": "#e44332",
}

// connectionsView: Claude Code and Codex, and GitHub, Jira, Linear and Todoist, whose open work comes into
// To-do, one line each. Imports go one way; each to-do opens its item in its own app.
func connectionsView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Connections", nil, nil)
		ui.ScrollView().TrackScroll(keptScroll("connections")).Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				ui.Text("Let Claude Code and Codex help with your mail, and bring work from the tools you use into To-do. Ticking off a Todoist task ticks it off in Todoist; GitHub, Jira and Linear items open on their own page, where you can comment, close, merge or complete them.").Style(
					textStyle(13.5, colors.mutedForeground), s.LineHeight(1.5), s.Padding(0, 4, 4, 4))
				ui.Dynamic(func() {
					count := len(connectionsScreen.Get().Connected) + 1
					sectionLabel("Connected", &count, "")
				})
				card(func() {
					aiAppsRow()
					ui.For(func() []core.ConnectionRow { return connectionsScreen.Get().Connected }, wholeKey[core.ConnectionRow], connectedService)
				})
				ui.Show(func() bool { return len(connectionsScreen.Get().ServicesToAdd) > 0 }, func() {
					sectionLabel("Add a connection", nil, "")
					ui.Row().Style(s.Wrap(true), s.Gap(12), s.Align(s.Start)).Children(func() {
						ui.For(func() []core.ServiceToAdd { return connectionsScreen.Get().ServicesToAdd }, wholeKey[core.ServiceToAdd], serviceToConnect)
					})
				})
			})
		})
	})
}

func serviceTile(service string, name string) {
	colour, found := serviceColours[service]
	if !found {
		colour = "#888888"
	}
	ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex(colour))).Children(func() {
		ui.Text(name[:1]).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)))
	})
}

// serviceBadge is the service's colour with its first letter, small, beside an imported to-do.
func serviceBadge(service string, side float32) {
	colour, found := serviceColours[service]
	if !found {
		colour = "#888888"
	}
	name := service
	if found, err := serviceNamed(service); err == nil {
		name = found
	}
	background, letter := s.Hex(colour), s.RGB(255, 255, 255)
	if service == "github" {
		// GitHub's near-black disappears on the dark theme.
		background, letter = colors.foreground, colors.background
	}
	ui.Box().Style(s.Width(side), s.Height(side), s.Radius(side/4), s.Align(s.Center), s.Justify(s.Center), s.Background(background)).Children(func() {
		ui.Text(name[:1]).Style(s.FontSize(side*0.62), s.FontWeight(s.Bold), s.TextColor(letter))
	})
}

func serviceNamed(service string) (string, error) {
	for _, known := range core.Services {
		if known.ID == service {
			return known.Name, nil
		}
	}
	return "", errors.New("no such service")
}

func nameAndDetailLine(name string, detail string) {
	ui.Spans([]ui.Span{
		{Text: name, Style: s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colors.foreground))},
		{Text: "  " + detail},
	}).Style(
		textStyle(13, colors.mutedForeground), s.SingleLine(true))
}

// aiAppsRow: Claude Code and Codex, whose page has the setup, the permissions and what they made.
func aiAppsRow() {
	status := func() string {
		if aiAppsScreen.Get().IsOn {
			return "on this computer"
		}
		return "off"
	}
	ui.ButtonBase().Label(func() string { return "Claude Code and Codex, " + status() }).OnClick(func() { store.goToPage(claudeCodeAndCodexPage) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(12, 16), s.Hover(s.Background(colors.hover))).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Background(colors.foreground)).Children(func() {
			icon("terminal", 18, colors.background)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Dynamic(func() { nameAndDetailLine("Claude Code and Codex", status()) })
			ui.Text("Reply drafts → Inbox, to-dos and notes → To-do, Notes · never sends mail").Style(textStyle(12.5, colors.mutedForeground), s.SingleLine(true))
		})
		icon("next", 14, colors.faint)
	})
}

// connectedService: one line on what it is and where its items go, with Sync now, Reconnect and Disconnect
// in its menu. When the sign-in ended or the token was refused, Reconnect shows beside the menu too.
func connectedService(row core.ConnectionRow) {
	isMenuOpen := ui.NewSignal(false)
	isSigningIn := ui.NewSignal(false)
	userCode := ui.NewSignal("")
	signInProblem := ui.NewSignal("")
	isTokenOpen := ui.NewSignal(false)
	token := ui.NewSignal("")
	isChecking := ui.NewSignal(false)
	tokenProblem := ui.NewSignal("")
	afterChange := func() {
		readConnectionsAndAiApps()
		store.readScreensOnDisplay()
	}
	reconnect := func() {
		if row.CanSignIn {
			signInInBrowser(row.Service, row.ConnectionID, isSigningIn, userCode, signInProblem, func() {})
		} else {
			isTokenOpen.Set(true)
		}
	}
	reconnectWithToken := func() {
		if isChecking.Peek() {
			return
		}
		isChecking.Set(true)
		typed := token.Peek()
		store.inBackground(func() error { return store.scritto.ReconnectWithToken(store.ctx, row.ConnectionID, typed) }, func(found string) {
			isChecking.Set(false)
			tokenProblem.Set(found)
			if found == "" {
				isTokenOpen.Set(false)
				token.Set("")
			}
			afterChange()
		})
	}
	ui.Column().Style(rowBorder()).Children(func() {
		ui.Row().Style(s.Gap(12), s.Padding(12, 16)).Children(func() {
			serviceTile(row.Service, row.Name)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				nameAndDetailLine(row.Name, row.Detail)
				ui.Text(row.Imports+" → To-do").Style(textStyle(12.5, colors.mutedForeground), s.SingleLine(true))
				if row.SyncProblem != "" {
					ui.Text(row.SyncProblem).Style(textStyle(12.5, colors.destructive))
				}
				if row.NeedsSignIn {
					ui.Text("Sign in again to let Scritto tick off, comment and complete items in " + row.Name + ".").Style(textStyle(12.5, colors.warn))
				}
				problemText(signInProblem, s.Of())
			})
			if row.NeedsSignIn || row.NeedsReconnecting {
				ui.Dynamic(func() {
					label, hint := "Reconnect", "Sign in with "+row.Name+" in your browser again"
					if row.NeedsSignIn {
						label, hint = "Sign in again", "Sign in with "+row.Name+" in your browser, allowing Scritto to write"
					}
					if !row.CanSignIn {
						hint = "Paste a new " + row.Name + " token"
					}
					if isSigningIn.Get() {
						label = "Waiting…"
					}
					button(label, reconnect, buttonOptions{look: primary, hint: hint})
				})
			}
			trigger := popupTrigger("More for "+row.Name, "more", bordered, isMenuOpen, true)
			menuPopover(trigger, isMenuOpen, 280, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4}, func(close func()) {
				menuRow("Sync now", func() {
					close()
					store.inBackground(func() error { return store.scritto.SyncConnection(store.ctx, row.ConnectionID) }, func(string) { afterChange() })
				})
				if !row.IsDemo {
					menuRow("Reconnect", func() {
						close()
						reconnect()
					})
				}
				if row.Service == "jira" {
					menuRow("Ask again which step completes issues", func() {
						close()
						reportProblem(store.scritto.ForgetJiraSteps())
					})
				}
				menuRow("Disconnect", func() {
					close()
					reportProblem(store.scritto.RemoveConnection(row.ConnectionID))
					afterChange()
				})
			})
		})
		ui.Show(func() bool { return userCode.Get() != "" }, func() {
			ui.Column().Style(rowBorder(), s.Gap(4), s.Padding(12, 16)).Children(func() {
				ui.Text("Type this code on GitHub's page. It's copied, so you can paste it.").Style(textStyle(12.5, colors.mutedForeground))
				ui.Text(userCode.Get).Style(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(colors.foreground), s.LetterSpacing(2))
			})
		})
		ui.Show(isTokenOpen.Get, func() {
			ui.Column().Style(rowBorder(), s.Gap(12), s.Padding(12, 16)).Children(func() {
				field("New "+row.Name+" token", token, "", true, reconnectWithToken)
				if service, found := serviceToAddFor(row.Service); found {
					ui.Row().Children(func() {
						button("Make a token in your "+row.Name+" settings", func() { ui.Current().OpenURL(service.TokenPage) }, buttonOptions{look: quiet, icon: "arrow"})
					})
				}
				problemText(tokenProblem, s.Of())
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					button("Cancel", func() { isTokenOpen.Set(false); tokenProblem.Set("") }, buttonOptions{})
					ui.Dynamic(func() {
						label := "Reconnect"
						if isChecking.Get() {
							label = "Checking…"
						}
						button(label, reconnectWithToken, buttonOptions{look: confirm})
					})
				})
			})
		})
	})
}

// serviceToAddFor is the service's token page and the rest, for a token asked again.
func serviceToAddFor(service string) (core.Service, bool) {
	for _, known := range core.Services {
		if known.ID == service {
			return known, true
		}
	}
	return core.Service{}, false
}

// signInInBrowser signs in to the service in the browser: a new connection, or the connection again
// for permission to write. GitHub's code is copied for pasting on its page.
func signInInBrowser(service string, connectionID string, isWaiting *ui.Signal[bool], userCode *ui.Signal[string], problem *ui.Signal[string], afterwards func()) {
	if isWaiting.Peek() {
		return
	}
	isWaiting.Set(true)
	problem.Set("")
	context := ui.Current()
	go func() {
		started, err := store.scritto.StartConnectionSignIn(store.ctx, service, connectionID)
		if err != nil {
			context.Post(func() { isWaiting.Set(false); problem.Set(err.Error()) })
			return
		}
		context.Post(func() {
			userCode.Set(started.UserCode)
			if started.UserCode != "" {
				context.Clipboard().SetText(started.UserCode)
			}
			context.OpenURL(started.Page)
		})
		err = store.scritto.FinishConnectionSignIn(store.ctx, started)
		context.Post(func() {
			isWaiting.Set(false)
			userCode.Set("")
			if err != nil {
				problem.Set(err.Error())
			}
			readConnectionsAndAiApps()
			store.readScreensOnDisplay()
			afterwards()
		})
	}()
}

// serviceToConnect: a service not connected yet; Connect opens the token form in its card.
func serviceToConnect(service core.ServiceToAdd) {
	isOpen := ui.NewSignal(false)
	token := ui.NewSignal("")
	site := ui.NewSignal("")
	email := ui.NewSignal("")
	isChecking := ui.NewSignal(false)
	problem := ui.NewSignal("")
	connect := func() {
		if isChecking.Peek() {
			return
		}
		isChecking.Set(true)
		newConnection := core.NewConnection{Service: service.Service, Token: token.Peek(), ServerAddress: site.Peek(), UserName: email.Peek()}
		store.inBackground(func() error { return store.scritto.AddConnection(store.ctx, newConnection) }, func(found string) {
			isChecking.Set(false)
			problem.Set(found)
			readConnectionsAndAiApps()
			store.readScreensOnDisplay()
		})
	}
	userCode := ui.NewSignal("")
	isWaiting := ui.NewSignal(false)
	signIn := func() { signInInBrowser(service.Service, "", isWaiting, userCode, problem, func() {}) }
	ui.Column().Style(s.MinWidth(300), s.Grow(1), s.Basis(0), s.Overflow(s.Clip), s.Radius(16), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.card)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Padding(12, 16)).Children(func() {
			serviceTile(service.Service, service.Name)
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				ui.Text(service.Name).Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
				ui.Text(service.Imports).Style(textStyle(12.5, colors.mutedForeground))
				if service.CanSignIn {
					ui.Show(func() bool { return !isOpen.Get() }, func() {
						ui.ButtonBase().Label("Use a token instead").OnClick(func() { isOpen.Set(true) }).Style(s.AlignSelf(s.Start), s.MarginTop(2)).Children(func() {
							ui.Text("Use a token instead").Style(textStyle(12.5, colors.faint), s.Underline(true))
						})
					})
				}
			})
			ui.Show(func() bool { return !isOpen.Get() }, func() {
				if !service.CanSignIn {
					button("Connect "+service.Name, func() { isOpen.Set(true) }, buttonOptions{shortLabel: "Connect"})
					return
				}
				ui.Dynamic(func() {
					label := "Sign in"
					if isWaiting.Get() {
						label = "Waiting…"
					}
					button(label, signIn, buttonOptions{hint: "Sign in with " + service.Name + " in your browser"})
				})
			})
		})
		ui.Show(func() bool { return userCode.Get() != "" && !isOpen.Get() }, func() {
			ui.Column().Style(rowBorder(), s.Gap(4), s.Padding(12, 16)).Children(func() {
				ui.Text("Type this code on GitHub's page. It's copied, so you can paste it.").Style(textStyle(12.5, colors.mutedForeground))
				ui.Text(userCode.Get).Style(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(colors.foreground), s.LetterSpacing(2))
			})
		})
		ui.Show(func() bool { return problem.Get() != "" && !isOpen.Get() }, func() {
			ui.Column().Style(rowBorder(), s.Padding(12, 16)).Children(func() { problemText(problem, s.Of()) })
		})
		ui.Show(isOpen.Get, func() {
			ui.Column().Style(rowBorder(), s.Gap(12), s.Padding(12, 16)).Children(func() {
				if service.NeedsSite {
					field("Jira site", site, "studio.atlassian.net", false, nil)
					field("Email address", email, "you@example.com", false, nil)
				}
				field(service.Name+" token", token, "", true, connect)
				ui.Row().Children(func() {
					button("Make a token in your "+service.Name+" settings", func() { ui.Current().OpenURL(service.TokenPage) }, buttonOptions{look: quiet, icon: "arrow"})
				})
				problemText(problem, s.Of())
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					button("Cancel", func() { isOpen.Set(false) }, buttonOptions{})
					ui.Dynamic(func() {
						label := "Connect"
						if isChecking.Get() {
							label = "Checking…"
						}
						button(label, connect, buttonOptions{look: confirm})
					})
				})
			})
		})
	})
}
