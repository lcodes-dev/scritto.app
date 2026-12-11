package screens

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

type permissionColumn struct {
	permission core.AiPermission
	label      string
}

// The last column, Send, has no permission: it is off everywhere.
var permissionColumns = []permissionColumn{{"read", "Read"}, {"draft", "Drafts"}, {"plan", "To-dos, notes"}, {"", "Send"}}

func init() {
	pageViews[claudeCodeAndCodexPage] = aiAppsView
}

func afterAiAppsChange(err error) {
	reportProblem(err)
	readConnectionsAndAiApps()
}

// aiAppsView: Claude Code and Codex reach Scritto through scritto-mcp on this computer, do only what each
// account allows, and never send mail. What they made is listed for 30 days, to review or undo.
func aiAppsView() {
	screen := aiAppsScreen.Get
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Claude Code and Codex", nil, nil)
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			pageColumn(func() {
				ui.Text("Ask Claude Code or Codex to handle your mail from the terminal. What they make waits here for you to review.").Style(
					textStyle(13.5, colors.mutedForeground), s.Padding(0, 4, 4, 4))
				card(func() {
					ui.Row().Style(s.Gap(12), s.Padding(12, 16)).Children(func() {
						ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Background(colors.foreground)).Children(func() {
							icon("terminal", 18, colors.background)
						})
						ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Text("On this computer").Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
								ui.Show(func() bool { return screen().IsOn && screen().ServerProblem == "" }, func() {
									ui.Text("● Running").Style(textStyle(11.5, colors.mutedForeground), s.Radius(999), s.Background(colors.hover), s.Padding(1, 8))
								})
							})
							ui.Text(func() string {
								detail := "scritto-mcp · only this computer can reach it"
								if screen().OnSinceLabel != "" {
									detail += " · " + screen().OnSinceLabel
								}
								return detail
							}).Style(textStyle(12.5, colors.mutedForeground))
							ui.Show(func() bool { return screen().ServerProblem != "" }, func() {
								ui.Text(func() string { return screen().ServerProblem }).Style(textStyle(12.5, colors.destructive))
							})
						})
						settingSwitch(boundSignal(func() bool { return screen().IsOn }, func(on bool) {
							switchSetting("mcp", on)
							readConnectionsAndAiApps()
						}), "On this computer")
					})
					ui.For(func() []core.AiAppRow { return screen().Apps }, wholeKey[core.AiAppRow], aiAppRow)
					ui.Row().Style(rowBorder(), s.Gap(12), s.Padding(10, 16)).Children(func() {
						appBadge("sparkle")
						rowNameAndDetail("Claude app", "The desktop app, on its own settings")
						addToAppButton("Add to the Claude app", store.scritto.AddToClaudeApp,
							"Added. Quit and reopen the Claude app, then ask it: “Draft a reply to Marco about the Q4 budget”")
					})
				})
				sectionLabel("What they can do", nil, "")
				card(func() {
					ui.Row().Style(s.Gap(12), s.Padding(10, 16)).Children(func() {
						rowNameAndDetail("Same for every account", "Turn on to give all accounts one set of permissions")
						settingSwitch(boundSignal(func() bool { return screen().SameForEveryAccount }, func(on bool) {
							afterAiAppsChange(store.scritto.SetSameAiPermissionsForEveryAccount(on))
						}), "Same for every account")
					})
					ui.Row().Style(rowBorder(), s.Padding(8, 16)).Children(func() {
						ui.Text("Account").Style(textStyle(12.5, colors.mutedForeground), s.Grow(1))
						for _, column := range permissionColumns {
							ui.Text(column.label).Style(textStyle(12.5, colors.mutedForeground), s.Width(88), s.TextAlign(s.Center))
						}
					})
					ui.For(func() []core.AccountPermissions { return screen().Accounts }, wholeKey[core.AccountPermissions], accountPermissionsRow)
					ui.Text("Send is off everywhere, so nothing goes out until you press Send.").Style(rowBorder(), textStyle(12.5, colors.mutedForeground), s.Padding(10, 16))
					ui.Row().Style(rowBorder(), s.Gap(12), s.Padding(10, 16)).Children(func() {
						rowNameAndDetail("Read to-dos and notes", "Shared across all accounts, with the calendar")
						settingSwitch(boundSignal(func() bool { return screen().CanReadTodosAndNotes }, func(on bool) {
							switchSetting("ai_read_plans", on)
							readConnectionsAndAiApps()
						}), "Read to-dos and notes")
					})
				})
				ui.Dynamic(func() {
					count := 0
					for _, group := range screen().Activity {
						count += len(group.Rows)
					}
					sectionLabel("Activity", &count, "")
				})
				card(func() {
					ui.For(func() []core.ActivityGroup { return screen().Activity }, wholeKey[core.ActivityGroup], func(group core.ActivityGroup) {
						border := rowBorder()
						if group.Title == ui.Untrack(screen).Activity[0].Title {
							border = s.Of()
						}
						ui.Column().Style(border).Children(func() {
							ui.Text(group.Title).Style(textStyle(12.5, colors.mutedForeground), s.FontWeight(s.Semibold), s.Padding(10, 16, 4, 16))
							for _, row := range group.Rows {
								activityLine(row)
							}
						})
					})
					ui.Show(func() bool { return len(screen().Activity) == 0 }, func() {
						ui.Text("Nothing yet.").Style(textStyle(13, colors.mutedForeground), s.Padding(12, 16))
					})
					ui.Row().Style(rowBorder(), s.Gap(8), s.Align(s.Center), s.Background(colors.hover), s.Padding(10, 16)).Children(func() {
						icon("later", 14, colors.faint)
						ui.Text("Kept for 30 days on this computer.").Style(textStyle(12.5, colors.mutedForeground))
					})
				})
				ui.Box().Style(s.PaddingTop(24)).Children(func() {
					card(func() {
						ui.Row().Style(s.Gap(12), s.Padding(12, 16)).Children(func() {
							rowNameAndDetail("Disconnect Claude Code and Codex",
								"Stops the server and forgets both. Drafts, to-dos and notes they made stay. Set up again any time with the commands above.")
							button("Disconnect", func() { afterAiAppsChange(store.scritto.DisconnectAiApps()) }, buttonOptions{look: danger})
						})
					})
				})
			})
		})
	})
}

func appBadge(iconName string) {
	ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.BorderWidth(1), s.BorderColor(colors.border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		icon(iconName, 14, colors.foreground)
	})
}

// aiAppRow: Claude Code or Codex, when it was last used, and the command that sets it up. Codex's app, CLI
// and IDE extension share one setup, so Codex can also be added with one press.
func aiAppRow(app core.AiAppRow) {
	showsCommand := ui.NewSignal(false)
	name := app.Name
	if name == "Codex" {
		name = "Codex app, CLI and IDE"
	}
	ui.Column().Style(rowBorder(), s.Gap(8), s.Padding(10, 16)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			appBadge("terminal")
			rowNameAndDetail(name, app.Detail)
			button("Setup command for "+app.Name, func() { showsCommand.Set(!showsCommand.Peek()) }, buttonOptions{look: quiet, icon: "chevronDown", shortLabel: "Setup command"})
			if app.Name == "Codex" {
				addToAppButton("Add to Codex", store.scritto.AddToCodex, "Added. Reopen Codex to use it.")
			}
		})
		ui.Show(showsCommand.Get, func() {
			ui.Column().Style(s.MarginLeft(40), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.hover), s.Padding(4, 4, 4, 12)).Children(func() {
					ui.Text("$ "+app.SetupCommand).Selectable().Style(s.Grow(1), s.Font("monospace"), s.FontSize(12.5), s.TextColor(colors.foreground))
					copyButton(app.SetupCommand)
				})
				ui.Text("Run it in any terminal, then ask: “Draft a reply to Marco about the Q4 budget”").Style(textStyle(12.5, colors.mutedForeground))
			})
		})
	})
}

// addToAppButton adds Scritto to an app's settings, then says what to do next, or what went wrong.
func addToAppButton(label string, add func() error, addedNote string) {
	outcome := ui.NewSignal("")
	ui.Column().Style(s.Align(s.End), s.Gap(4)).Children(func() {
		button(label, func() {
			if err := add(); err != nil {
				outcome.Set(err.Error())
				return
			}
			outcome.Set(addedNote)
		}, buttonOptions{})
		ui.Show(func() bool { return outcome.Get() != "" }, func() {
			ui.Text(outcome.Get).Style(textStyle(12, colors.mutedForeground), s.MaxWidth(300), s.TextAlign(s.End))
		})
	})
}

// copyButton copies the text, and says so for two seconds.
func copyButton(text string) {
	isCopied := ui.NewSignal(false)
	ui.Dynamic(func() {
		label, iconName := "Copy", ""
		if isCopied.Get() {
			label, iconName = "Copied", "done"
		}
		button(label, func() {
			ui.Current().Clipboard().SetText(text)
			isCopied.Set(true)
			ui.Current().After(2*time.Second, func() { isCopied.Set(false) })
		}, buttonOptions{icon: iconName})
	})
}

func accountPermissionsRow(account core.AccountPermissions) {
	allowed := map[core.AiPermission]bool{"read": account.CanRead, "draft": account.CanDraft, "plan": account.CanPlan}
	nameColour := colors.foreground
	if account.IsArchived {
		nameColour = colors.mutedForeground
	}
	ui.Row().Style(rowBorder(), s.Align(s.Center), s.Padding(8, 16)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
			dot(8, s.Hex(account.Color))
			ui.Text(account.EmailAddress).Style(textStyle(13.5, nameColour), s.SingleLine(true))
		})
		for _, column := range permissionColumns {
			isAllowed := allowed[column.permission]
			isChecked := ui.NewSignal(isAllowed)
			permission := column.permission
			whenChanged(isChecked, func(checked bool) {
				afterAiAppsChange(store.scritto.SetAiPermission(account.AccountID, permission, checked))
			})
			ui.Box().Style(s.Width(88), s.Align(s.Center)).Children(func() {
				box := ui.CheckboxBase(isChecked).Label(column.label+" for "+account.EmailAddress).Disabled(permission == "").Style(
					s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center))
				box.Children(func() {
					mark := ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.BorderWidth(1.5), s.BorderColor(colors.border), s.Align(s.Center), s.Justify(s.Center))
					if permission == "" {
						mark.Style(s.Opacity(0.5))
					}
					if isAllowed {
						mark.Style(s.BorderColor(colors.primary), s.Background(colors.primary)).Children(func() { icon("done", 11, colors.primaryForeground) })
					}
				})
			})
		}
	})
}

// activityLine: "Drafted a reply to Marco Rossi", with Review and Undo while it is still there.
func activityLine(row core.ActivityRow) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			summary := ui.Text(row.Summary).Style(textStyle(13.5, colors.foreground))
			if row.IsUndone {
				summary.Style(s.TextColor(colors.faint), s.Strikethrough(true))
			}
			ui.Text(row.Detail).Style(textStyle(12.5, colors.mutedForeground), s.SingleLine(true))
		})
		if row.IsUndone || !row.StillExists {
			return
		}
		review := func() {
			switch {
			case row.MadeKind == "draft" && row.ConversationID != nil:
				store.showConversation(*row.ConversationID)
			case row.MadeKind == "todo":
				store.goToPage(todoPage)
				showTodo(row.MadeID)
			case row.MadeKind == "note":
				store.goToPage(notesPage)
				showNote(row.MadeID)
			}
		}
		if row.MadeKind == "draft" && row.ConversationID != nil {
			button("Review: "+row.Summary, review, buttonOptions{shortLabel: "Review"})
		}
		if row.MadeKind != "draft" {
			button("Open: "+row.Summary, review, buttonOptions{shortLabel: "Open", look: quiet})
		}
		button("Undo: "+row.Summary, func() { afterAiAppsChange(store.scritto.UndoAiActivity(row.ActivityID)) }, buttonOptions{shortLabel: "Undo", look: quiet})
	})
}
