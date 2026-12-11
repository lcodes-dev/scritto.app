package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

var (
	todoScreen       *ui.Signal[core.TodoScreen]
	chosenTodoListID *ui.Signal[*string]
	shownTodo        *ui.Signal[*core.TodoDetail]
)

func resetTodoState() {
	todoScreen = screenSignal(core.TodoScreen{})
	chosenTodoListID = screenSignal[*string](nil)
	shownTodo = screenSignal[*core.TodoDetail](nil)
}

func readTodoPageAgain() {
	readTodoScreen()
	if todo := shownTodo.Peek(); todo != nil {
		readTodoDetail(todo.TodoID)
	}
}

func readTodoScreen() {
	screen, err := store.scritto.ReadTodoScreen(chosenTodoListID.Peek())
	if err != nil {
		store.showConfirmation(err.Error())
		return
	}
	todoScreen.Set(screen)
}

func readTodoDetail(todoID string) {
	detail, err := store.scritto.ReadTodoDetail(todoID)
	if err != nil {
		store.showConfirmation(err.Error())
	}
	shownTodo.Set(detail)
	if detail == nil {
		store.shownTodoID.Set("")
	} else {
		store.shownTodoID.Set(detail.TodoID)
	}
}

func chooseTodoList(listID *string) {
	chosenTodoListID.Set(listID)
	readTodoScreen()
}

// showTodo shows the to-do in the detail panel of the To-do page.
func showTodo(todoID string) {
	if store.page.Peek() != todoPage {
		store.goToPage(todoPage)
	}
	readTodoDetail(todoID)
}

func closeTodo() {
	shownTodo.Set(nil)
	store.shownTodoID.Set("")
}

func addTodoList(name string) string {
	listID, err := store.scritto.AddTodoList(name, nil)
	reportProblem(err)
	readTodoScreen()
	return listID
}

func removeTodoList(listID string) {
	if chosen := chosenTodoListID.Peek(); chosen != nil && *chosen == listID {
		chosenTodoListID.Set(nil)
	}
	reportProblem(store.scritto.RemoveTodoList(listID))
	readTodoScreen()
}

func markTodo(todoID string, isDone bool) {
	action := "markTodoNotDone"
	if isDone {
		action = "markTodoDone"
	}
	store.perform(core.UserAction{Type: action, TodoID: todoID})
}

// todoView is to-dos by when they are due, each group in its own card, then the sent emails waiting
// for a reply; the picked to-do's details beside them. Typing "Call Anna tomorrow #work" sets the day and list.
func todoView() {
	showsDone := ui.NewSignal(false)
	screen := todoScreen.Get
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("To-do", nil, func() {
			ui.Show(func() bool { return len(screen().Lists) > 0 }, func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					listChip("All", func() int { return screen().OpenCount }, nil, "")
					ui.For(func() []core.TodoList { return screen().Lists }, wholeKey[core.TodoList], func(list core.TodoList) {
						listChip(list.Name, func() int { return list.OpenCount }, &list.ListID, list.Colour)
					})
				})
			})
			listsPopover()
			ui.Show(func() bool { return len(screen().Done) > 0 }, func() {
				ui.Dynamic(func() {
					label := "Show done to-dos"
					if showsDone.Get() {
						label = "Hide done to-dos"
					}
					button(label, func() { showsDone.Set(!showsDone.Peek()) }, buttonOptions{shortLabel: "Done " + itoa(len(screen().Done)), icon: "done"})
				})
			})
		})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			ui.ScrollView().TrackScroll(keptScroll("todo")).Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(664), s.AlignSelf(s.Center), s.Padding(24, 28, 40, 28)).Children(func() {
					addTodoField()
					ui.For(func() []core.TodoGroup { return screen().Groups }, wholeKey[core.TodoGroup], func(group core.TodoGroup) {
						todoGroupLabel(group.Title, len(group.Rows), group.IsOverdue, "")
						card(func() {
							for index, row := range group.Rows {
								todoRowView(row, group.Title, index == len(group.Rows)-1)
							}
						})
					})
					ui.Show(func() bool { return len(screen().Waiting) > 0 }, func() {
						todoGroupLabel("Waiting", len(screen().Waiting), false, "Comes back when they reply")
						card(func() {
							ui.For(func() []core.NoReplyYet { return screen().Waiting }, wholeKey[core.NoReplyYet], waitingRow)
						})
					})
					ui.Show(func() bool { return len(screen().Groups) == 0 && len(screen().Waiting) == 0 }, func() {
						ui.Text("Nothing open here. All clear.").Style(textStyle(13, colors.mutedForeground), s.TextAlign(s.Center), s.Padding(40, 0))
					})
					ui.Show(func() bool { return showsDone.Get() && len(screen().Done) > 0 }, func() {
						ui.Dynamic(func() {
							todoGroupLabel("Done", len(screen().Done), false, "")
						})
						card(func() {
							ui.Dynamic(func() {
								done := screen().Done
								for index, row := range done {
									todoRowView(row, "Done", index == len(done)-1)
								}
							})
						})
					})
				})
			})
			windowSize := ui.Current().Size()
			ui.Show(func() bool { return windowSize.Get().Width >= 820 }, func() {
				ui.Column().Style(s.Width(380), s.NoShrink(true), s.BorderWidth(0, 0, 0, 1), s.BorderColor(colors.border), s.Background(colors.card)).Children(func() {
					ui.DynamicOn(func() string {
						if todo := shownTodo.Get(); todo != nil {
							return todo.TodoID
						}
						return ""
					}, func(todoID string) {
						if todoID == "" {
							ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(0, 40)).Children(func() {
								icon("todo", 26, colors.faint)
								ui.Text("Pick a to-do").Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
								ui.Text("Its day, reminder, notes, steps and email show here.").Style(textStyle(13, colors.mutedForeground), s.TextAlign(s.Center))
							})
							return
						}
						todoPanel()
					})
				})
			})
		})
	})
}

// waitingRow is a sent email nobody answered yet: it leaves on its own when they reply.
func waitingRow(sent core.NoReplyYet) {
	ui.Row().Style(s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border), s.Padding(10, 16), s.Hover(s.Background(colors.hover))).Children(func() {
		ui.Box().Style(s.Width(18), s.Align(s.Center)).Children(func() { icon("later", 15, colors.warn) })
		ui.ButtonBase().Label(sent.Subject+", waiting on "+sent.Recipients).OnClick(func() { store.showConversation(sent.ConversationID) }).
			Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(sent.Subject).Style(textStyle(13.5, colors.foreground), s.SingleLine(true))
			ui.Text("Waiting on "+sent.Recipients+" · sent "+sent.TimeLabel).Style(textStyle(12, colors.warn), s.SingleLine(true))
		})
		button("Follow up", func() { writeEmail(core.NewDraft{Type: "reply", MessageID: sent.MessageID}) }, buttonOptions{icon: "reply"})
	})
}

func listChip(name string, count func() int, listID *string, colour string) {
	selected := func() bool {
		chosen := chosenTodoListID.Get()
		return (chosen == nil && listID == nil) || (chosen != nil && listID != nil && *chosen == *listID)
	}
	ui.ButtonBase().Label(func() string { return name + ", " + itoa(count()) }).AccessSelected(selected).OnClick(func() { chooseTodoList(listID) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Radius(999), s.Padding(0, 10),
		s.Hover(s.Background(colors.hover)), s.When(selected, s.Background(colors.selected)),
	).Children(func() {
		if colour != "" {
			dot(8, s.Hex(colour))
		}
		ui.Text(name).Style(textStyle(12.5, colors.foreground), s.When(selected, s.FontWeight(s.Semibold)))
		ui.Text(func() string { return itoa(count()) }).Style(textStyle(11.5, colors.faint))
	})
}

func newListInput(name *ui.Signal[string], placeholder string, onSubmit func()) {
	ui.TextInput(name).Placeholder(placeholder).OnSubmit(onSubmit).Label("New list name").Style(s.MarginTop(4), s.Height(32), s.Radius(radius),
		s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.background), s.Padding(0, 8), s.FontSize(13),
		s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
}

// listsPopover: lists are only made when the person wants them, to-dos work fine without.
func listsPopover() {
	isOpen := ui.NewSignal(false)
	newName := ui.NewSignal("")
	add := func() {
		if strings.TrimSpace(newName.Peek()) == "" {
			return
		}
		addTodoList(newName.Peek())
		newName.Set("")
	}
	trigger := popupTrigger("List", "add", bordered, isOpen, false)
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(280), s.Gap(4), s.Padding(8))
		ui.For(func() []core.TodoList { return todoScreen.Get().Lists }, wholeKey[core.TodoList], func(list core.TodoList) {
			ui.Row().Style(s.Height(32), s.Gap(8), s.Radius(6), s.Padding(0, 6)).Children(func() {
				dot(8, s.Hex(list.Colour))
				ui.Text(list.Name).Style(textStyle(13, colors.foreground), s.Grow(1))
				ui.ButtonBase().Label("Delete the list "+list.Name).OnClick(func() { removeTodoList(list.ListID) }).Style(
					s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Hover(s.Background(colors.hover)),
				).Children(func() { icon("close", 13, colors.foreground) })
			})
		})
		ui.Show(func() bool { return len(todoScreen.Get().Lists) == 0 }, func() {
			ui.Text("No lists yet. To-dos work fine without them; add one to group things.").Style(textStyle(12.5, colors.mutedForeground), s.Padding(0, 4, 4, 4))
		})
		newListInput(newName, "New list name", add)
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

// addTodoField: the day and list the typed words name show beside the field before Return adds it.
func addTodoField() {
	typed := ui.NewSignal("")
	preview := func() core.TypedTodo {
		found, _ := store.scritto.ReadTypedTodo(typed.Get())
		return found
	}
	add := func() {
		if preview().Title == "" {
			return
		}
		todoID, err := store.scritto.AddTodo(core.NewTodo{Typed: typed.Peek(), ListID: chosenTodoListID.Peek()})
		reportProblem(err)
		typed.Set("")
		readTodoScreen()
		showTodo(todoID)
	}
	ui.Row().Style(s.Height(44), s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card),
		s.Padding(0, 16), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)})).Children(func() {
		icon("add", 16, colors.faint)
		ui.TextInputBase(typed).Placeholder("Add a to-do… try “Call Anna tomorrow #work”").OnSubmit(add).Label("Add a to-do").Style(
			s.Height(32), s.Grow(1), s.FontSize(13.5), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
		ui.Dynamic(func() {
			found := preview()
			if found.DueLabel != "" {
				previewChip("calendar", found.DueLabel)
			}
			if found.ListName != "" {
				label := found.ListName
				if found.ListIsNew {
					label = "New list: " + label
				}
				previewChip("list", label)
			}
		})
	})
}

func previewChip(iconName string, label string) {
	ui.Row().Style(s.Gap(4), s.Radius(6), s.Background(colors.primarySoft), s.Padding(2, 6)).Children(func() {
		icon(iconName, 12, colors.primary)
		ui.Text(label).Style(textStyle(12, colors.primarySoftForeground), s.FontWeight(s.Medium))
	})
}

func todoGroupLabel(text string, count int, isOverdue bool, note string) {
	ui.Row().Role(ui.RoleHeading).Style(s.Gap(8), s.Padding(24, 4, 8, 4)).Children(func() {
		colour := colors.foreground
		if isOverdue {
			colour = colors.destructive
		}
		ui.Text(text).Style(textStyle(14, colour), s.FontWeight(s.Semibold))
		ui.Text(itoa(count)).Style(textStyle(13, colors.faint), s.Grow(1))
		if note != "" {
			ui.Text(note).Style(textStyle(12, colors.faint))
		}
	})
}

// todoRowView: under the title, where it came from (its email, its note or the issue it was imported from);
// its time or day (unless the group says it) on the right.
func todoRowView(row core.TodoRow, groupTitle string, isLast bool) {
	when := []string{}
	if groupTitle != row.DueLabel && row.DueLabel != "" {
		when = append(when, row.DueLabel)
	}
	if row.RemindLabel != "" {
		when = append(when, row.RemindLabel)
	}
	whenLabel := strings.Join(when, " · ")
	selected := func() bool { todo := shownTodo.Get(); return todo != nil && todo.TodoID == row.TodoID }
	border := float32(1)
	if isLast {
		border = 0
	}
	ui.Row().Style(s.Gap(12), s.BorderWidth(0, 0, border, 0), s.BorderColor(colors.border), s.Padding(10, 16),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(colors.selected)
			}
			return s.Hover(s.Background(colors.hover))
		})).Children(func() {
		doneCheck(row.IsDone, row.Colour, row.Title, func(isDone bool) { markTodo(row.TodoID, isDone) }, 18)
		ui.ButtonBase().Label(row.Title).OnClick(func() { showTodo(row.TodoID) }).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Grow(1), s.Gap(2)).Children(func() {
			titleStyle := s.TextColor(colors.foreground)
			if row.IsDone {
				titleStyle = s.Of(s.TextColor(colors.faint), s.Strikethrough(true))
			}
			ui.Text(row.Title).Style(s.FontSize(13.5), titleStyle)
			if row.FromSender != "" || row.Note != nil || row.Imported != nil {
				ui.Row().Style(s.Wrap(true), s.GapX(8)).Children(func() {
					if row.Imported != nil {
						sourcePart("link", row.Imported.ServiceName+" "+row.Imported.Label, false)
					}
					if row.FromSender != "" {
						sourcePart("mail", row.FromSender, true)
					}
					if row.Note != nil {
						sourcePart("note", row.Note.Title, true)
					}
				})
			}
		})
		if whenLabel != "" {
			colour := colors.mutedForeground
			if row.IsOverdue {
				colour = colors.destructive
			}
			ui.Text(whenLabel).Style(textStyle(12, colour), s.Font("monospace"))
		}
	})
}

func sourcePart(iconName string, text string, isLink bool) {
	colour, iconColour := colors.mutedForeground, colors.faint
	if isLink {
		colour, iconColour = colors.primary, colors.primary
	}
	ui.Row().Style(s.Gap(4)).Children(func() {
		icon(iconName, 12, iconColour)
		ui.Text(text).Style(textStyle(12, colour))
	})
}
