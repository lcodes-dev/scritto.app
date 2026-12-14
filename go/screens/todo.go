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
		pageHeader("To-do", func() string {
			overdue := 0
			for _, group := range screen().Groups {
				if group.IsOverdue {
					overdue += len(group.Rows)
				}
			}
			text := itoa(screen().OpenCount) + " open"
			if overdue > 0 {
				text += " · " + itoa(overdue) + " overdue"
			}
			return text
		}, func() {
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
		ui.ScrollView().TrackScroll(keptScroll("todo")).Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(columnWidth+48), s.AlignSelf(s.Center), s.Padding(16, 24, 40, 24)).Children(func() {
				addTodoField()
				ui.For(func() []todoItem { return todoItems(screen().Groups, shownTodoIDOrEmpty()) }, todoItemKey, todoItemView)
				ui.Show(func() bool { return len(screen().Waiting) > 0 }, func() {
					todoGroupLabel("Waiting", len(screen().Waiting), false, "Comes back when they reply")
					card(func() {
						ui.For(func() []core.NoReplyYet { return screen().Waiting }, wholeKey[core.NoReplyYet], waitingRow)
					}).Style(dimmedWhileAnItemIsOpen())
				})
				ui.Show(func() bool { return len(screen().Groups) == 0 && len(screen().Waiting) == 0 }, func() {
					emptyState("todo", "Nothing to do", "Add one above, or turn an email into a to-do.")
				})
				ui.Show(func() bool { return showsDone.Get() && len(screen().Done) > 0 }, func() {
					ui.Dynamic(func() {
						todoGroupLabel("Done", len(screen().Done), false, "")
					})
					ui.For(func() []todoItem {
						return todoItems([]core.TodoGroup{{Title: "Done", Rows: screen().Done}}, shownTodoIDOrEmpty())[1:]
					}, todoItemKey, todoItemView)
				})
			})
		})
	})
}

func shownTodoIDOrEmpty() string {
	if todo := shownTodo.Get(); todo != nil {
		return todo.TodoID
	}
	return ""
}

// dimmedWhileAnItemIsOpen quiets the rest of a list while one of its items is open in it.
func dimmedWhileAnItemIsOpen() s.Attr {
	return s.Dynamic(func() s.Attr {
		if shownTodo.Get() != nil {
			return s.Opacity(0.6)
		}
		return s.Opacity(1)
	})
}

// todoItem is one line of the To-do list: a group's label, a row in its card, or the to-do open in place.
type todoItem struct {
	kind       string
	group      core.TodoGroup
	row        core.TodoRow
	isFirst    bool
	isLast     bool
	groupTitle string
}

// todoItems lays out the groups; the to-do open is cut out of its group's card and shown open in its place.
func todoItems(groups []core.TodoGroup, openTodoID string) []todoItem {
	var items []todoItem
	for _, group := range groups {
		items = append(items, todoItem{kind: "label", group: group})
		for index, row := range group.Rows {
			if row.TodoID == openTodoID {
				// Only the id: a row changed by the to-do's own saving would make the panel anew and lose what is typed.
				items = append(items, todoItem{kind: "open", row: core.TodoRow{TodoID: row.TodoID}})
				continue
			}
			isFirst := index == 0 || group.Rows[index-1].TodoID == openTodoID
			isLast := index == len(group.Rows)-1 || group.Rows[index+1].TodoID == openTodoID
			items = append(items, todoItem{kind: "row", row: row, isFirst: isFirst, isLast: isLast, groupTitle: group.Title})
		}
	}
	return items
}

func todoItemKey(item todoItem) string {
	switch item.kind {
	case "open":
		return "open " + item.row.TodoID
	case "label":
		return "label " + item.group.Title + " " + itoa(len(item.group.Rows)) + " " + boolText(item.group.IsOverdue)
	}
	return wholeKey(item)
}

func boolText(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func todoItemView(item todoItem) {
	switch item.kind {
	case "label":
		todoGroupLabel(item.group.Title, len(item.group.Rows), item.group.IsOverdue, "")
	case "open":
		openItemCard(todoPanel)
	default:
		todoRowView(item.row, item.groupTitle, item.isFirst, item.isLast)
	}
}

// openItemCard is a to-do or note opened in place in its list, a little wider than the list's cards.
func openItemCard(content func()) ui.Element {
	return ui.Column().Style(s.Margin(0, -8, 12, -8), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.input),
		s.Background(colors.control), s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.05)})).Children(content)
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
	ui.Row().Style(s.Height(44), s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.muted),
		s.Padding(0, 16)).Children(func() {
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
	ui.Row().Role(ui.RoleHeading).Style(s.Gap(6), s.Padding(24, 4, 8, 4)).Children(func() {
		colour := colors.mutedForeground
		if isOverdue {
			colour = colors.destructive
		}
		ui.Text(text).Style(textStyle(13, colour), s.FontWeight(s.Medium))
		ui.Text(itoa(count)).Style(textStyle(13, colors.faint), s.Grow(1))
		if note != "" {
			ui.Text(note).Style(textStyle(12, colors.faint))
		}
	})
}

// todoRowView: under the title, where it came from (its email, its note or the issue it was imported from);
// its time or day (unless the group says it) on the right.
func todoRowView(row core.TodoRow, groupTitle string, isFirst bool, isLast bool) {
	when := []string{}
	if groupTitle != row.DueLabel && row.DueLabel != "" {
		when = append(when, row.DueLabel)
	}
	if row.RemindLabel != "" {
		when = append(when, row.RemindLabel)
	}
	whenLabel := strings.Join(when, " · ")
	top, bottom := float32(1), float32(0)
	corners := []float32{0, 0, 0, 0}
	if isFirst {
		corners[0], corners[1] = 14, 14
	}
	if isLast {
		bottom = 1
		corners[2], corners[3] = 14, 14
	}
	ui.Row().Group().Style(s.Gap(12), s.MinHeight(56), s.BorderWidth(top, 1, bottom, 1), s.BorderColor(colors.border), s.Radius(corners[0], corners[1:]...),
		s.Background(colors.card), s.Padding(8, 16), s.Hover(s.Background(colors.muted)), s.Dynamic(func() s.Attr {
			if shownTodo.Get() != nil {
				return s.Opacity(0.6)
			}
			return s.Opacity(1)
		})).Children(func() {
		hasItsOwnPage := row.Imported != nil && opensOnItsOwnPage(row.Imported.Service)
		open := func() { showTodo(row.TodoID) }
		if hasItsOwnPage {
			// Done in its own app, from its page: the badge says where it lives.
			ui.Box().Style(s.Width(18), s.Align(s.Center)).Children(func() { serviceBadge(row.Imported.Service, 20) })
			open = func() { showWorkItem(row.TodoID) }
		} else {
			doneCheck(row.IsDone, row.Colour, row.Title, func(isDone bool) { markTodo(row.TodoID, isDone) }, 18)
		}
		ui.ButtonBase().Label(row.Title).OnClick(open).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			titleStyle := s.TextColor(colors.foreground)
			if row.IsDone {
				titleStyle = s.Of(s.TextColor(colors.faint), s.Strikethrough(true))
			}
			ui.Spans(titleSpans(row.Title)).Style(s.FontSize(13.5), titleStyle, s.MaxLines(2))
			if row.FromSender != "" || row.Note != nil || row.Imported != nil {
				ui.Row().Style(s.Wrap(true), s.GapX(8)).Children(func() {
					if row.Imported != nil {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							if !hasItsOwnPage {
								serviceBadge(row.Imported.Service, 16)
							}
							ui.Text(row.Imported.Description).Style(textStyle(12, colors.mutedForeground))
						})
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
			ui.Text(whenLabel).Style(textStyle(12.5, colour))
		}
		ui.Row().Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
			deleteTodoButton(row.TodoID, row.Title)
		})
		if hasItsOwnPage {
			icon("next", 14, colors.faint)
		}
	})
}

// deleteTodoButton deletes a to-do or reminder; Undo brings it back.
func deleteTodoButton(todoID string, title string) {
	button("Delete "+title, func() { store.perform(core.UserAction{Type: "deleteTodo", TodoID: todoID}) },
		buttonOptions{icon: "trash", look: quiet, hideLabel: true})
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
