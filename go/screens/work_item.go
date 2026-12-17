package screens

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"

	"scritto/core"
)

// A GitHub, Jira or Linear item opens on its own page over the list, laid out like a conversation:
// what it is, its description and comments, and a box to comment. Close, Merge and Complete go to
// its service; while the service can't be reached the saved copy shows and comments wait.

var (
	shownWorkItemTodoID *ui.Signal[string]
	shownWorkItem       *ui.Signal[*core.WorkItem]
	workItemProblem     *ui.Signal[string]
	isActingOnWorkItem  *ui.Signal[bool]
)

func resetWorkItemState() {
	shownWorkItemTodoID = screenSignal("")
	shownWorkItem = screenSignal[*core.WorkItem](nil)
	workItemProblem = screenSignal("")
	isActingOnWorkItem = screenSignal(false)
}

// opensOnItsOwnPage: an imported item from GitHub, Jira or Linear, which shows its badge in place of the tick.
func opensOnItsOwnPage(service string) bool {
	return core.HasItsOwnPage(service)
}

func showWorkItem(todoID string) {
	store.closeConversation()
	shownWorkItemTodoID.Set(todoID)
	shownWorkItem.Set(nil)
	workItemProblem.Set("")
	readWorkItem()
}

func closeWorkItem() {
	shownWorkItemTodoID.Set("")
	shownWorkItem.Set(nil)
}

func readWorkItem() {
	todoID := shownWorkItemTodoID.Peek()
	if todoID == "" {
		return
	}
	context := ui.Current()
	go func() {
		item, err := store.scritto.ReadWorkItem(store.ctx, todoID)
		context.Post(func() {
			if shownWorkItemTodoID.Peek() != todoID {
				return
			}
			if err != nil {
				workItemProblem.Set(err.Error())
				return
			}
			workItemProblem.Set("")
			shownWorkItem.Set(item)
		})
	}()
}

// actOnWorkItem runs a change in the background; done closes the page, else it's read again.
func actOnWorkItem(work func() error, closesThePage bool, confirmation string) {
	if isActingOnWorkItem.Peek() {
		return
	}
	isActingOnWorkItem.Set(true)
	store.inBackground(work, func(problem string) {
		isActingOnWorkItem.Set(false)
		if problem != "" {
			store.showConfirmation(problem)
			readWorkItem()
			return
		}
		store.readScreensOnDisplay()
		if closesThePage {
			closeWorkItem()
			store.confirmation.Set(&core.ActionResult{Confirmation: confirmation})
			return
		}
		readWorkItem()
	})
}

func workItemView() {
	ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(colors.background)).Children(func() {
		workItemHeader()
		ui.ScrollView().TrackScroll(keptScroll("work item")).Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(readingWidth-80), s.AlignSelf(s.Center), s.Gap(12), s.Padding(24, 32, 40, 32)).Children(func() {
				ui.DynamicOn(shownWorkItem.Get, func(item *core.WorkItem) {
					if item == nil {
						ui.Show(func() bool { return workItemProblem.Get() == "" }, func() {
							ui.Text("Reading it…").Style(textStyle(13, colors.faint), s.Padding(24, 0))
						})
						problemText(workItemProblem, s.Padding(24, 0))
						return
					}
					workItemContent(*item)
				})
			})
		})
	})
}

func workItemHeader() {
	ui.Row().DragWindow().Style(s.Height(56), s.Gap(8), s.Padding(0, 16), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border)).Children(func() {
		label := partsOf(store.page.Peek()).name
		if label == "" {
			label = "Back"
		}
		button(label, closeWorkItem, buttonOptions{icon: "back", look: quiet, hint: "Back to the list (Esc)"})
		ui.Spacer()
		ui.DynamicOn(shownWorkItem.Get, func(item *core.WorkItem) {
			if item == nil {
				return
			}
			address := item.Address
			button("Open in "+item.ServiceName, func() { ui.Current().OpenURL(address) }, buttonOptions{icon: "arrow"})
			if !item.IsOpen {
				return
			}
			canAct := !item.NeedsSignIn && !item.IsSavedCopy
			if item.CanClose {
				closeButton(*item, canAct)
			}
			if item.Merge != nil && canAct {
				mergePopover(*item)
			}
			if item.CanComplete {
				if canAct {
					completePopover(*item)
				} else {
					disabledButton("Complete", "done", cantActBecause(*item))
				}
			}
		})
	})
}

func cantActBecause(item core.WorkItem) string {
	if item.IsSavedCopy {
		return "Can't do this while " + item.ServiceName + " can't be reached"
	}
	return "Sign in to " + item.ServiceName + " again to do this from Scritto"
}

func disabledButton(label string, iconName string, reason string) {
	ui.Row().Style(s.Height(28), s.Gap(6), s.Padding(0, 10), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Opacity(0.55)).Children(func() {
		icon(iconName, 16, colors.mutedForeground)
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colors.mutedForeground), s.NoWrap(true))
	}).Tooltip(reason)
}

func closeButton(item core.WorkItem, canAct bool) {
	if !canAct {
		disabledButton("Close", "failed", cantActBecause(item))
		return
	}
	todoID := item.TodoID
	label := item.Label
	button("Close", func() {
		actOnWorkItem(func() error { return store.scritto.CloseWorkItem(store.ctx, todoID) }, true, "Closed "+label)
	}, buttonOptions{icon: "failed", hint: "Close it on " + item.ServiceName})
}

func workItemContent(item core.WorkItem) {
	if item.IsSavedCopy {
		ui.Row().Style(s.Gap(8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.warn.Alpha(0.3)), s.Background(colors.warnSoft), s.Padding(8, 12)).Children(func() {
			icon("offline", 15, colors.warn)
			ui.Text("Can't reach "+item.ServiceName+" · showing what was saved at "+item.SavedAtLabel).Style(textStyle(13, colors.warn), s.Grow(1))
			button("Try again", readWorkItem, buttonOptions{look: quiet})
		})
	}
	ui.Column().Style(s.Gap(6), s.PaddingTop(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			serviceBadge(item.Service, 20)
			ui.Text(item.Heading).Style(textStyle(13, colors.mutedForeground))
		})
		ui.Text(item.Title).Style(heading(nil, 28), s.LineHeight(1.2))
	})
	ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		for _, fact := range item.Facts {
			factChip(fact)
		}
	})
	if item.Problem != "" {
		ui.Text(item.Problem).Style(textStyle(13, colors.mutedForeground))
	}
	ui.Column().Style(s.Gap(12), s.PaddingTop(8)).Children(func() {
		markdownLook := workItemMarkdownLook(item)
		for _, entry := range item.Entries {
			workItemEntry(entry, markdownLook)
		}
		if len(item.Entries) <= 1 {
			ui.Text("No comments yet").Style(textStyle(13, colors.mutedForeground), s.AlignSelf(s.Center), s.Padding(8, 0))
		}
	})
	if item.Changes != nil {
		changes := *item.Changes
		ui.Row().Style(s.Gap(10), s.Radius(cardRadius-4), s.Background(colors.muted), s.Padding(12, 16)).Children(func() {
			icon("code", 15, colors.mutedForeground)
			ui.Spans([]ui.Span{
				{Text: plural(changes.Files, "file", "files") + " changed · "},
				{Text: "+" + itoa(changes.Added), Style: s.TextColor(colors.ok)},
				{Text: " −" + itoa(changes.Removed), Style: s.TextColor(colors.destructive)},
				{Text: " · " + plural(changes.CodeComments, "comment", "comments") + " on the code"},
			}).Style(textStyle(13, colors.mutedForeground), s.Grow(1))
			address := changes.Address
			ui.ButtonBase().Label("See the changes on GitHub").OnClick(func() { ui.Current().OpenURL(address) }).Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Text("See the changes on GitHub").Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium))
				icon("arrow", 13, colors.foreground)
			})
		})
	}
	if item.NeedsSignIn {
		signInAgainCard(item)
	} else {
		commentBox(item)
	}
	ui.Text(item.SyncedLabel).Style(textStyle(12, colors.faint), s.AlignSelf(s.Center), s.PaddingTop(8))
}

func plural(count int, one string, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return itoa(count) + " " + many
}

func factChip(fact core.WorkItemFact) {
	colour := colors.foreground
	iconColour := colors.mutedForeground
	switch fact.Tone {
	case "good":
		iconColour = colors.ok
	case "bad":
		colour, iconColour = colors.destructive, colors.destructive
	case "warn":
		iconColour = colors.warn
	}
	ui.Row().Style(s.Height(26), s.Gap(6), s.Radius(999), s.Background(colors.muted), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
		if fact.Icon == "dot" {
			dot(7, iconColour)
		} else {
			icon(fact.Icon, 13, iconColour)
		}
		ui.Text(fact.Text).Style(textStyle(12.5, colour), s.NoWrap(true))
	})
}

func workItemEntry(entry core.WorkItemEntry, markdownLook *markdown.Options) {
	ui.Column().Style(cardStyle(), s.Gap(10), s.Padding(16, 20), s.When(func() bool { return entry.IsWaiting }, s.Opacity(0.7))).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			avatar(avatarNameOf(entry.Author), 32, "")
			ui.Spans([]ui.Span{
				{Text: entry.Author, Style: s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.foreground))},
				{Text: "  " + entry.Verb},
			}).Style(textStyle(13.5, colors.mutedForeground))
			if entry.Review != "" {
				colour, background := colors.ok, colors.okSoft
				if entry.ReviewTone == "bad" {
					colour, background = colors.destructive, colors.destructive.Alpha(0.1)
				}
				ui.Text(entry.Review).Style(textStyle(12, colour), s.FontWeight(s.Medium), s.Radius(6), s.Background(background), s.Padding(2, 8))
			}
			ui.Spacer()
			when := entry.WhenLabel
			if entry.IsWaiting {
				when = "Waits to be sent"
			}
			ui.Text(when).Style(textStyle(12, colors.faint), s.NoWrap(true))
		})
		body := entry.Body
		if body == "" {
			ui.Text("No description.").Style(textStyle(13.5, colors.faint), s.MarginLeft(44))
			return
		}
		ui.Column().Style(s.MarginLeft(44)).Children(func() {
			markdown.View(withoutHTMLComments(body), markdownLook)
		})
	})
}

// workItemMarkdownLook shows descriptions and comments in the page's fonts and colours. On GitHub,
// @someone and #12 link to that person and that issue or pull request.
func workItemMarkdownLook(item core.WorkItem) *markdown.Options {
	look := &markdown.Options{
		Theme: &markdown.Theme{
			FontSize: 13.5, Font: sansFont, LineHeight: 1.55, Text: colors.foreground, Muted: colors.mutedForeground,
			Strong: colors.foreground, Link: colors.link, Code: colors.foreground, CodeBackground: colors.muted,
			QuoteBar: colors.border, QuoteText: colors.mutedForeground, Rule: colors.border,
			CodeBlockBackground: colors.muted, CodeBlockBorder: colors.border, TableBorder: colors.border, TableHeader: colors.muted,
			Checkbox: colors.primary,
			Headings: [6]markdown.HeadingStyle{
				{Size: 1.3, Weight: s.Semibold, Top: 1, Bottom: 0.4}, {Size: 1.15, Weight: s.Semibold, Top: 1, Bottom: 0.4},
				{Size: 1.05, Weight: s.Semibold, Top: 1, Bottom: 0.4}, {Size: 1, Weight: s.Semibold, Top: 1, Bottom: 0.4},
				{Size: 1, Weight: s.Semibold, Top: 1, Bottom: 0.4}, {Size: 1, Weight: s.Semibold, Top: 1, Bottom: 0.4},
			},
		},
		HTML: func(html string) {
			if text := textOfHTML(html); text != "" {
				ui.Text(text).Style(textStyle(13.5, colors.foreground), s.LineHeight(1.55))
			}
		},
	}
	repository, isGitHubItem := gitHubRepositoryAddress(item)
	if isGitHubItem {
		look.Resolve = func(inline parser.Inline) (string, bool) {
			if login := inline.Login(); login != "" {
				return "https://github.com/" + login, true
			}
			otherRepository, number := inline.Ref()
			if number == 0 {
				return "", false
			}
			if otherRepository != "" {
				return "https://github.com/" + otherRepository + "/issues/" + itoa(number), true
			}
			return repository + "/issues/" + itoa(number), true
		}
	}
	return look
}

// gitHubRepositoryAddress: https://github.com/owner/name/pull/7 is in https://github.com/owner/name.
func gitHubRepositoryAddress(item core.WorkItem) (string, bool) {
	if item.Service != "github" {
		return "", false
	}
	parts := strings.SplitN(strings.TrimPrefix(item.Address, "https://github.com/"), "/", 3)
	if len(parts) < 2 {
		return "", false
	}
	return "https://github.com/" + parts[0] + "/" + parts[1], true
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// withoutHTMLComments: notes left for tools, as a pull request template's, aren't shown on GitHub either.
func withoutHTMLComments(markdownText string) string {
	return strings.TrimSpace(htmlComment.ReplaceAllString(markdownText, ""))
}

// textOfHTML is the words of an HTML block, as <details> and <summary>; an image alone has none.
func textOfHTML(fragment string) string {
	words := strings.Builder{}
	tokens := html.NewTokenizer(strings.NewReader(fragment))
	for tokens.Next() != html.ErrorToken {
		if token := tokens.Token(); token.Type == html.TextToken {
			words.WriteString(token.Data)
		}
	}
	return strings.TrimSpace(words.String())
}

// avatarNameOf: "You" shows the person's own initial, from the greeting.
func avatarNameOf(author string) string {
	if author != "You" {
		return author
	}
	if _, name, found := strings.Cut(store.today.Peek().Greeting, ", "); found {
		return name
	}
	return author
}

func commentBox(item core.WorkItem) {
	typed := ui.NewSignal("")
	todoID := item.TodoID
	send := func() {
		text := typed.Peek()
		if strings.TrimSpace(text) == "" {
			return
		}
		typed.Set("")
		actOnWorkItem(func() error { return store.scritto.CommentOnWorkItem(store.ctx, todoID, text) }, false, "")
	}
	label := "Comment"
	if item.IsSavedCopy {
		label = "Comment when online"
	}
	ui.Column().Style(cardStyle(), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Padding(12, 12, 12, 16), s.Align(s.Start)).Children(func() {
			avatar(avatarNameOf("You"), 28, "")
			ui.TextAreaBase(typed).Lines(1, 12).Placeholder("Comment on "+item.Label+"…").Label("Comment on "+item.Label).Style(
				s.Grow(1), s.MinHeight(28), s.Padding(4, 0), s.FontSize(13.5), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
			ui.Dynamic(func() {
				look := primary
				if strings.TrimSpace(typed.Get()) == "" || isActingOnWorkItem.Get() {
					look = bordered
				}
				button(label, send, buttonOptions{look: look})
			})
		})
		if item.IsSavedCopy {
			ui.Row().Style(rowBorder(), s.Gap(8), s.Padding(10, 16)).Children(func() {
				icon("later", 13, colors.faint)
				ui.Text("Your comment waits here and is sent as soon as " + item.ServiceName + " can be reached.").Style(textStyle(12.5, colors.mutedForeground))
			})
		}
	})
}

// signInAgainCard: the first Linear and Todoist sign-ins could only read.
func signInAgainCard(item core.WorkItem) {
	isWaiting := ui.NewSignal(false)
	userCode := ui.NewSignal("")
	problem := ui.NewSignal("")
	connectionID := item.ConnectionID
	ui.Column().Style(s.Gap(8), s.Radius(cardRadius-4), s.Background(colors.muted), s.Padding(14, 16)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Spans([]ui.Span{
				{Text: "To comment and complete issues from Scritto, sign in to " + item.ServiceName + " again. ", Style: s.TextColor(colors.foreground)},
				{Text: "It asks for permission to write."},
			}).Style(textStyle(13, colors.mutedForeground), s.LineHeight(1.5), s.Grow(1))
			ui.Dynamic(func() {
				label := "Sign in to " + item.ServiceName
				if isWaiting.Get() {
					label = "Waiting…"
				}
				button(label, func() {
					signInInBrowser(item.Service, connectionID, isWaiting, userCode, problem, readWorkItem)
				}, buttonOptions{})
			})
		})
		problemText(problem, s.Of())
	})
}

// mergePopover asks how to merge, and confirms: a merge can't be undone from Scritto.
func mergePopover(item core.WorkItem) {
	merge := *item.Merge
	isOpen := ui.NewSignal(false)
	method := ui.NewSignal(merge.Methods[0])
	for _, offered := range merge.Methods {
		if offered == "squash" {
			method.Set("squash")
		}
	}
	deleteBranch := ui.NewSignal(merge.CanDeleteBranch && !merge.DeletesBranchItself)
	todoID := item.TodoID
	label := item.Label
	trigger := popupTrigger("Merge", "merge", bordered, isOpen, false)
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(380), s.Gap(12), s.Padding(16))
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(merge.Question).Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
			ui.Spans([]ui.Span{
				{Text: plural(merge.Commits, "commit", "commits") + " from "},
				{Text: merge.Branch, Style: s.Of(s.FontWeight(s.Medium), s.TextColor(colors.foreground))},
				{Text: "."},
			}).Style(textStyle(12.5, colors.mutedForeground))
			if merge.Summary != "" {
				ui.Text(merge.Summary).Style(textStyle(12.5, colors.mutedForeground))
			}
		})
		if len(merge.Methods) > 1 {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("How").Style(textStyle(12, colors.mutedForeground))
				ui.Row().Style(s.Gap(2), s.Radius(radius), s.Background(colors.muted), s.Padding(3)).Children(func() {
					for _, offered := range merge.Methods {
						mergeMethodButton(offered, method)
					}
				})
			})
		}
		if merge.CanDeleteBranch && !merge.DeletesBranchItself {
			checkLine(deleteBranch, "Delete the branch after merging")
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.PaddingTop(12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border)).Children(func() {
			button("Cancel", func() { isOpen.Set(false) }, buttonOptions{})
			button("Merge", func() {
				isOpen.Set(false)
				chosen, deletes := method.Peek(), deleteBranch.Peek()
				actOnWorkItem(func() error { return store.scritto.MergePullRequest(store.ctx, todoID, chosen, deletes) }, true, "Merged "+label)
			}, buttonOptions{look: primary})
		})
		ui.Text("This can't be undone from Scritto.").Style(textStyle(12, colors.faint), s.AlignSelf(s.End))
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

var mergeMethodNames = map[string]string{"merge": "Merge commit", "squash": "Squash", "rebase": "Rebase"}

func mergeMethodButton(method string, chosen *ui.Signal[string]) {
	isChosen := func() bool { return chosen.Get() == method }
	ui.ButtonBase().Label(mergeMethodNames[method]).AccessSelected(isChosen).OnClick(func() { chosen.Set(method) }).Style(
		s.Grow(1), s.Basis(0), s.Height(28), s.Radius(6), s.Justify(s.Center), s.Align(s.Center),
		s.When(isChosen, s.Of(s.Background(colors.control), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.08)})))).Children(func() {
		ui.Text(mergeMethodNames[method]).Style(textStyle(13, colors.mutedForeground), s.When(isChosen, s.Of(s.TextColor(colors.foreground), s.FontWeight(s.Medium))))
	})
}

// completePopover completes a Linear or Jira issue; a Jira workflow with more than one way to Done asks which, once per project.
func completePopover(item core.WorkItem) {
	isOpen := ui.NewSignal(false)
	choice := ui.NewSignal[*core.JiraStepChoice](nil)
	chosenStep := ui.NewSignal("")
	remember := ui.NewSignal(true)
	todoID := item.TodoID
	label := item.Label
	project := item.Heading
	if _, name, found := strings.Cut(item.Heading, " · "); found {
		project = name
	}
	complete := func(stepID string, rememberStep bool) {
		if isActingOnWorkItem.Peek() {
			return
		}
		isActingOnWorkItem.Set(true)
		context := ui.Current()
		go func() {
			asked, err := store.scritto.CompleteWorkItem(store.ctx, todoID, stepID, rememberStep)
			context.Post(func() {
				isActingOnWorkItem.Set(false)
				switch {
				case err != nil:
					store.showConfirmation(err.Error())
				case asked != nil:
					choice.Set(asked)
					chosenStep.Set(asked.Steps[0].ID)
					isOpen.Set(true)
				default:
					isOpen.Set(false)
					store.readScreensOnDisplay()
					closeWorkItem()
					store.confirmation.Set(&core.ActionResult{Confirmation: "Completed " + label})
				}
			})
		}()
	}
	trigger := button("Complete", func() { complete("", false) }, buttonOptions{icon: "done", hint: "Complete it on " + item.ServiceName})
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(330), s.Gap(12), s.Padding(16))
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("Which step completes issues in "+project+"?").Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
			ui.Text("This workflow has more than one way to Done.").Style(textStyle(12.5, colors.mutedForeground))
		})
		ui.Column().Style(s.Gap(2), s.Radius(radius), s.Background(colors.muted), s.Padding(4)).Children(func() {
			ui.For(func() []core.JiraStep {
				if asked := choice.Get(); asked != nil {
					return asked.Steps
				}
				return nil
			}, wholeKey[core.JiraStep], func(step core.JiraStep) {
				isChosen := func() bool { return chosenStep.Get() == step.ID }
				ui.ButtonBase().Label(step.Name).AccessSelected(isChosen).OnClick(func() { chosenStep.Set(step.ID) }).Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Height(34), s.Radius(6), s.Padding(0, 10),
					s.When(isChosen, s.Background(colors.control))).Children(func() {
					ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.BorderWidth(1.5), s.BorderColor(colors.faint), s.Align(s.Center), s.Justify(s.Center),
						s.When(isChosen, s.BorderColor(colors.foreground))).Children(func() {
						ui.Show(isChosen, func() { dot(8, colors.foreground) })
					})
					ui.Text(step.Name).Style(textStyle(13, colors.foreground))
				})
			})
		})
		ui.Column().Style(s.Gap(2)).Children(func() {
			checkLine(remember, "Remember for "+project)
			ui.Text("You can change it in Settings › Connections").Style(textStyle(12, colors.mutedForeground), s.MarginLeft(26))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			button("Cancel", func() { isOpen.Set(false) }, buttonOptions{})
			button("Complete", func() { complete(chosenStep.Peek(), remember.Peek()) }, buttonOptions{look: primary})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

func checkLine(isChecked *ui.Signal[bool], label string) {
	ui.CheckboxBase(isChecked).Label(label).Style(s.Height(26), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.BorderWidth(1.5), s.BorderColor(colors.faint), s.Align(s.Center), s.Justify(s.Center),
			s.When(isChecked.Get, s.Of(s.Background(colors.foreground), s.BorderColor(colors.foreground)))).Children(func() {
			ui.Show(isChecked.Get, func() { icon("done", 12, colors.background) })
		})
		ui.Text(label).Style(textStyle(13, colors.foreground))
	})
}
