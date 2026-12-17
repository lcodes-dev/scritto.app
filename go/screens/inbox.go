package screens

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// searchAfterTypingPauses: the list is searched once typing pauses this long, not for every letter.
const searchAfterTypingPauses = 180 * time.Millisecond

var inboxScreen *ui.Signal[core.InboxScreen]

// readInboxRowsAgain reads as many rows as are loaded, so the list doesn't jump back.
func readInboxRowsAgain() {
	rowsOnScreen := max(len(inboxScreen.Peek().Rows), inboxRowsPerRead)
	inboxScreen.Set(readInboxScreen(0, rowsOnScreen))
}

func readInboxScreen(firstRowNumber int, rowCount int) core.InboxScreen {
	screen, err := store.scritto.ReadInboxScreen(filtersToRead(), firstRowNumber, rowCount)
	reportProblem(err)
	return screen
}

// filtersToRead are the filters of the page on display.
func filtersToRead() core.InboxFilters {
	filters := store.filters.Peek()
	filters.View = core.InboxViewInbox
	switch store.page.Peek() {
	case laterPage:
		filters = core.InboxFilters{View: core.InboxViewLater}
	case archivedAccountPage:
		filters = core.InboxFilters{View: core.InboxViewArchivedAccount, AccountID: store.archivedAccount.Peek()}
	}
	return filters
}

// inboxReadNumber counts the reads of the list after a filter change: only the latest one is shown.
var inboxReadNumber int

// isReadingInbox shows the filter box's spinner while the list is read for new filters.
var isReadingInbox *ui.Signal[bool]

// changeFilters shows the new filters right away and reads the list for them in the background,
// so typing never waits for the search.
func changeFilters(change func(filters *core.InboxFilters)) {
	filters := store.filters.Peek()
	change(&filters)
	store.filters.Set(filters)
	readInboxInBackground()
}

func readInboxInBackground() {
	inboxReadNumber++
	readNumber := inboxReadNumber
	filters := filtersToRead()
	context := ui.Current()
	isReadingInbox.Set(true)
	go func() {
		screen, err := store.scritto.ReadInboxScreen(filters, 0, inboxRowsPerRead)
		context.Post(func() {
			if readNumber != inboxReadNumber {
				return
			}
			isReadingInbox.Set(false)
			reportProblem(err)
			inboxScreen.Set(screen)
		})
	}()
}

// clearFilters clears the search and the filter chips; the account and bundle shown stay.
func clearFilters() {
	changeFilters(func(filters *core.InboxFilters) {
		*filters = core.InboxFilters{Bundle: filters.Bundle, AccountID: filters.AccountID, ShowsSpam: filters.ShowsSpam,
			ShowsDone: filters.ShowsDone}
	})
}

func showBundle(bundle *string) {
	if store.page.Peek() != inboxPage {
		store.goToPage(inboxPage)
	}
	changeFilters(func(filters *core.InboxFilters) { filters.Bundle = bundle })
}

func loadMoreInboxRows() {
	loaded := inboxScreen.Peek()
	if len(loaded.Rows) >= loaded.ConversationCount {
		return
	}
	more := readInboxScreen(len(loaded.Rows), inboxRowsPerRead)
	more.FirstRowNumber = 0
	more.Rows = append(append([]core.InboxRow{}, loaded.Rows...), more.Rows...)
	inboxScreen.Set(more)
}

func exportAccountAsMbox(accountID string) {
	home, _ := os.UserHomeDir()
	var mboxFile string
	store.showConfirmation("Exporting…")
	store.inBackground(func() error {
		var err error
		mboxFile, err = store.scritto.ExportAccountAsMbox(accountID, filepath.Join(home, "Downloads"))
		return err
	}, func(problem string) {
		if problem != "" {
			store.showConfirmation(problem)
			return
		}
		store.showConfirmation("Saved to " + mboxFile)
	})
}

func accountWithID(id *string) *core.SidebarAccount {
	if id == nil {
		return nil
	}
	for _, account := range store.sidebar.Get().Accounts {
		if account.AccountID == *id {
			return &account
		}
	}
	return nil
}

// inboxItem is one line of the Inbox's list: what is above the mail, a day's label, a row, or what is below.
type inboxItem struct {
	kind    string
	row     core.InboxRow
	label   string
	isFirst bool
	isLast  bool
}

func inboxItems(screen core.InboxScreen) []inboxItem {
	items := []inboxItem{{kind: "top"}}
	for index, row := range screen.Rows {
		startsSection := index == 0 || screen.Rows[index-1].DaySectionLabel != row.DaySectionLabel
		endsSection := index == len(screen.Rows)-1 || screen.Rows[index+1].DaySectionLabel != row.DaySectionLabel
		if startsSection {
			items = append(items, inboxItem{kind: "label", label: row.DaySectionLabel})
		}
		items = append(items, inboxItem{kind: "row", row: row, isFirst: startsSection, isLast: endsSection})
	}
	if len(screen.Rows) == 0 {
		filters := store.filters.Peek()
		items = append(items, inboxItem{kind: "empty", label: screen.Title + "|" + filters.SearchText + "|" + itoa(len(filters.Tags)) + boolText(filters.ShowsDone) + boolText(filters.ShowsSpam)})
	}
	return append(items, inboxItem{kind: "bottom"})
}

func inboxItemKey(item inboxItem) string {
	if item.kind == "row" {
		return wholeKey(item)
	}
	return item.kind + item.label
}

func inboxTitle() string {
	screen := inboxScreen.Get()
	filters := store.filters.Get()
	if store.page.Get() == archivedAccountPage {
		if account := accountWithID(store.archivedAccount.Get()); account != nil && !account.IsArchived {
			return "All mail · " + account.EmailAddress
		}
		return screen.Title
	}
	if account := accountWithID(filters.AccountID); store.page.Get() == inboxPage && account != nil && filters.Bundle == nil {
		return account.EmailAddress
	}
	return screen.Title
}

// bundleHeaderActions switch between the bundles, go back to the inbox, and read or clear the bundle.
func bundleHeaderActions() {
	bundle := func() string {
		if chosen := store.filters.Get().Bundle; chosen != nil {
			return *chosen
		}
		return ""
	}
	ui.Row().Style(s.Height(32), s.Radius(radius), s.Background(colors.muted), s.Padding(2), s.MarginRight(6)).Children(func() {
		for _, choice := range []struct{ id, name string }{{"newsletters", "Newsletters"}, {"notifications", "Notifications"}} {
			isChosen := func() bool { return bundle() == choice.id }
			ui.ButtonBase().Label(choice.name).AccessSelected(isChosen).OnClick(func() { id := choice.id; showBundle(&id) }).Style(
				s.Height(28), s.Padding(0, 10), s.Radius(6), s.Justify(s.Center), s.Hover(s.Background(colors.hover)),
				s.When(isChosen, s.Of(s.Background(colors.control), s.BorderWidth(1), s.BorderColor(colors.input))),
			).Children(func() {
				ui.Text(choice.name).Style(textStyle(13, colors.mutedForeground), s.When(isChosen, s.Of(s.TextColor(colors.foreground), s.FontWeight(s.Medium))))
			})
		}
	})
	button("Back to the inbox", func() { showBundle(nil) }, buttonOptions{icon: "back", shortLabel: "Inbox"})
	button("Mark all read", func() { store.perform(core.UserAction{Type: "markBundleAsRead", Bundle: bundle()}) }, buttonOptions{icon: "done"})
	button("Clear all", func() {
		store.perform(core.UserAction{Type: "archiveBundle", Bundle: bundle()})
		showBundle(nil)
	}, buttonOptions{icon: "archive", look: primary, hint: "Marks everything in it as done"})
}

// inboxCounts is "37 · 12 unread" under a mail list's title.
func inboxCounts() string {
	screen := inboxScreen.Get()
	if store.page.Get() != inboxPage || screen.ConversationCount == 0 {
		return ""
	}
	if screen.UnreadConversationCount == 0 {
		return itoa(screen.ConversationCount)
	}
	return itoa(screen.ConversationCount) + " · " + itoa(screen.UnreadConversationCount) + " unread"
}

func inboxColumn(content func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(columnWidth+48), s.AlignSelf(s.Center), s.Padding(0, 24)).Children(content)
}

// inboxView is Inbox and Later: new senders first, then the mail in cards by day, then the bundles.
func inboxView() {
	var list ui.Element
	ui.Column().Ref(&list).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		isBundle := func() bool { return store.page.Get() == inboxPage && store.filters.Get().Bundle != nil }
		pageHeader(inboxTitle, inboxCounts, func() {
			ui.Show(isBundle, bundleHeaderActions)
		})
		ui.Show(func() bool { return store.page.Get() == inboxPage && !isBundle() }, filterBar)
		ui.List(func() []inboxItem { return inboxItems(inboxScreen.Get()) }, inboxItemKey, func(item inboxItem, _ ui.ListRow) {
			switch item.kind {
			case "top":
				inboxColumn(inboxTop).Style(s.PaddingTop(8))
			case "label":
				inboxColumn(func() { sectionLabel(item.label, nil, "") })
			case "row":
				inboxColumn(func() { inboxRowButton(item.row, item.isFirst, item.isLast) })
			case "empty":
				filters := store.filters.Peek()
				isFiltered := filters.SearchText != "" || len(filters.Tags) > 0
				switch {
				case store.page.Peek() == laterPage:
					emptyState("later", "Nothing put off for later", "Put an email off with Later and it comes back to the inbox when you said.")
				case isFiltered:
					emptyState("filter", "Nothing matches", "Remove a filter to widen the search.")
				case filters.ShowsSpam:
					emptyState("spam", "No spam", "Mail Scritto or your provider thinks is spam lands here for 30 days.")
				case filters.Bundle != nil:
					emptyState("inbox", "Nothing here", "")
				default:
					emptyState("inbox", "Inbox zero", "Nothing waiting for you. New mail shows up here.")
				}
			case "bottom":
				inboxColumn(inboxBottom).Style(s.PaddingBottom(40))
			}
		}).EstimatedRowHeight(50).NearEnd(20).EndReached(func(int) { loadMoreInboxRows() }).Style(s.Grow(1)).TrackScroll(keptScroll("inbox"))
	})
	followPointer(&list)
}

func inboxTop() {
	ui.Dynamic(func() {
		if store.page.Get() == archivedAccountPage {
			if account := accountWithID(store.archivedAccount.Get()); account != nil && account.IsArchived {
				archiveNote(account.AccountID)
			}
		}
		if bundles := inboxScreen.Get().Bundles; len(bundles) > 0 {
			ui.Row().Style(s.Gap(12), s.MarginTop(16)).Children(func() {
				for _, bundle := range bundles {
					bundleCard(bundle)
				}
				if len(bundles) == 1 {
					ui.Box().Style(s.Grow(1), s.Basis(0))
				}
			})
		}
		if len(inboxScreen.Get().NewSenders) > 0 {
			newSendersLine(inboxScreen.Get().NewSenders)
		}
	})
}

func inboxBottom() {
	ui.Dynamic(func() {
		screen := inboxScreen.Get()
		filters := store.filters.Get()
		offersDoneMail := store.page.Get() == inboxPage && !filters.ShowsSpam && !filters.ShowsDone && !isSearching(filters) &&
			screen.FirstRowNumber+len(screen.Rows) >= screen.ConversationCount
		if offersDoneMail {
			ui.Row().Style(s.Gap(12), s.Justify(s.Center), s.PaddingTop(24)).Children(func() {
				ui.Text("Done mail is hidden.").Style(textStyle(13, colors.mutedForeground))
				button("Show done mail too", func() { showDoneMail(true) }, buttonOptions{icon: "done", shortLabel: "Show done"})
			})
		}
	})
}

func sendersNames(senders []core.NewSender) string {
	shown := []string{}
	for index, sender := range senders {
		if index == 2 {
			break
		}
		shown = append(shown, sender.SenderName)
	}
	if more := len(senders) - len(shown); more > 0 {
		return strings.Join(shown, ", ") + " and " + itoa(more) + " more"
	}
	return strings.Join(shown, " and ")
}

// newSendersLine is who wrote for the first time, in one line; Review lets them in or blocks them.
func newSendersLine(senders []core.NewSender) {
	names := sendersNames(senders)
	count := itoa(len(senders)) + " new senders"
	if len(senders) == 1 {
		count = "1 new sender"
	}
	ui.ButtonBase().Label(count+": "+names+". Review").OnClick(func() { store.goToPage(newSendersPage) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.MarginTop(16), s.Height(48), s.Gap(12), s.Radius(14),
		s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.muted), s.Padding(0, 10, 0, 14),
		s.Hover(s.Background(colors.card)),
	).Children(func() {
		ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.BorderWidth(1), s.BorderColor(colors.input), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() { icon("people", 15, colors.mutedForeground) })
		ui.Spans([]ui.Span{
			{Text: count, Style: s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.foreground))},
			{Text: " · " + names + " waiting to be let in"},
		}).Style(textStyle(13.5, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
		ui.Row().Style(s.Height(30), s.Gap(4), s.Padding(0, 10), s.Align(s.Center), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.input),
			s.Background(colors.control)).Children(func() {
			ui.Text("Review").Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium))
			icon("next", 12, colors.mutedForeground)
		})
	})
}

// archiveNote says what an archived account is, above its mail.
func archiveNote(accountID string) {
	ui.Row().Style(s.Align(s.Start), s.MarginTop(16), s.Gap(12), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.card), s.Padding(12, 14)).Children(func() {
		ui.Box().Style(s.Width(32), s.Height(32), s.Radius(9), s.Background(colors.selected), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() { icon("archive", 17, colors.mutedForeground) })
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			ui.Text("Saved archive · read-only").Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Semibold))
			ui.Text("Scritto no longer syncs this account. All its mail and attachments stay on this computer, so you can still read, search and forward them. Nothing syncs and nothing can be sent from it.").
				Style(textStyle(12.5, colors.mutedForeground))
			ui.Row().Style(s.PaddingTop(6)).Children(func() {
				button("Export as mbox", func() { exportAccountAsMbox(accountID) }, buttonOptions{hint: "Saves all its mail in one file in Downloads"})
			})
		})
	})
}

// inboxRowButton is a row of a day's card: unread mail has a dot and dark bold text; read mail is quieter.
func inboxRowButton(row core.InboxRow, isFirst bool, isLast bool) {
	unread := row.IsUnread
	label := row.SenderNames + ", " + row.Subject + ", " + row.TimeLabel
	if unread {
		label = "Unread. " + label
	}
	top, bottom := float32(1), float32(0)
	corners := []float32{0, 0, 0, 0}
	if isFirst && isLast {
		bottom = 1
		corners = []float32{14, 14, 14, 14}
	} else if isFirst {
		corners = []float32{14, 14, 0, 0}
	} else if isLast {
		bottom = 1
		corners = []float32{0, 0, 14, 14}
	}
	shown := &shownRow{row: row}
	shownRows[shown] = struct{}{}
	ui.OnCleanup(func() { delete(shownRows, shown) })
	ui.Row().Group().Ref(&shown.element).Style(s.BorderWidth(top, 1, bottom, 1), s.BorderColor(colors.border), s.Radius(corners[0], corners[1:]...),
		s.Background(colors.card), s.Hover(s.Background(colors.hover))).Children(func() {
		inboxRowContent(row, label, unread)
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(10), s.Align(s.Center), s.Opacity(0),
			s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
			ui.Row().Style(s.Gap(2), s.Radius(10), s.Background(colors.card), s.Padding(3), s.BorderWidth(1), s.BorderColor(colors.border)).
				Children(func() { inboxRowActions(row) })
		})
	})
}

// rowAction is one of the actions shown over a mail row, with the letter that does it while the pointer is on the row.
type rowAction struct {
	label  string
	icon   string
	hint   string
	key    ui.Key
	action core.UserAction
}

// rowActionsOf are Done (or Back to the inbox), Spam (or Not spam) and Delete.
func rowActionsOf(row core.InboxRow) []rowAction {
	conversation := row.ConversationID
	var actions []rowAction
	if row.IsInInbox && !row.IsSpam {
		actions = append(actions, rowAction{"Done", "done", "Done", ui.KeyE,
			core.UserAction{Type: "archiveConversation", ConversationID: conversation}})
	} else if !row.IsSpam {
		actions = append(actions, rowAction{"Back to the inbox", "inbox", "Not done: back to the inbox", ui.KeyE,
			core.UserAction{Type: "moveConversationToInbox", ConversationID: conversation}})
	}
	if row.IsSpam {
		actions = append(actions, rowAction{"Not spam", "inbox", "Not spam: back to the inbox, and this sender's mail stays out of spam", ui.KeyS,
			core.UserAction{Type: "markConversationNotSpam", ConversationID: conversation, SenderAddress: row.SenderAddress}})
	} else {
		actions = append(actions, rowAction{"Spam", "spam", "Spam", ui.KeyS,
			core.UserAction{Type: "moveConversationToSpam", ConversationID: conversation}})
	}
	return append(actions, rowAction{"Delete", "trash", "Delete: moves it to the trash", ui.KeyD,
		core.UserAction{Type: "moveConversationToTrash", ConversationID: conversation}})
}

// The letters E, S and D act on the mail row under the pointer. Rows are found by where the pointer
// is, not by hover events: those don't come when a row slides under a pointer that stays still.
type shownRow struct {
	row     core.InboxRow
	element ui.Element
}

var (
	shownRows = map[*shownRow]struct{}{}
	// pointerOverList is where the pointer is in the window, while it is over the mail list.
	pointerOverList *ui.Point
)

func rowUnderPointer() *core.InboxRow {
	if pointerOverList == nil {
		return nil
	}
	for shown := range shownRows {
		if shown.element.Bounds().Contains(*pointerOverList) {
			return &shown.row
		}
	}
	return nil
}

// performOnHoveredRow does the action for key of the row under the pointer, and says whether there was one.
func performOnHoveredRow(key ui.Key) bool {
	row := rowUnderPointer()
	if row == nil {
		return false
	}
	for _, action := range rowActionsOf(*row) {
		if action.key == key {
			store.perform(action.action)
			return true
		}
	}
	return false
}

// followPointer keeps pointerOverList while the pointer is over list.
func followPointer(list *ui.Element) {
	list.OnPointerMove(func(x, y float32) {
		box := list.Bounds()
		pointerOverList = &ui.Point{X: box.X + x, Y: box.Y + y}
	}).OnHover(func(in bool) {
		if !in {
			pointerOverList = nil
		}
	})
	ui.OnCleanup(func() { pointerOverList = nil })
}

func inboxRowActions(row core.InboxRow) {
	for _, action := range rowActionsOf(row) {
		button(action.label, func() { store.perform(action.action) },
			buttonOptions{icon: action.icon, look: quiet, hideLabel: true, hint: action.hint, key: action.key})
	}
}

func inboxRowContent(row core.InboxRow, label string, unread bool) {
	ui.ButtonBase().Label(label).OnClick(func() { store.showConversation(row.ConversationID) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Grow(1), s.MinWidth(0), s.Gap(10), s.Radius(14),
		s.Padding(7, 16, 7, 8), s.FocusVisible(s.Background(colors.selected)),
	).Children(func() {
		// Which account it came to, as a bar in the account's colour, when there is more than one.
		ui.Show(func() bool { return store.filters.Get().AccountID == nil && len(store.sidebar.Get().Accounts) > 1 }, func() {
			ui.Box().Style(s.Width(2), s.Height(24), s.Radius(1), s.Background(s.Hex(row.AccountColor).Alpha(0.85)))
		})
		ui.Box().Style(s.Width(8), s.Align(s.Center)).Children(func() {
			if unread {
				dot(8, colors.primary)
			}
		})
		avatar(row.SenderNames, 28, optionalText(row.SenderLogo))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				nameStyle := s.Of(s.FontWeight(s.Regular), s.TextColor(colors.mutedForeground))
				if unread {
					nameStyle = s.Of(s.FontWeight(s.Bold), s.TextColor(colors.foreground))
				}
				count := ""
				if row.MessageCount > 1 {
					count = "  " + itoa(row.MessageCount)
				}
				ui.Spans([]ui.Span{
					{Text: row.SenderNames},
					{Text: count, Style: s.Of(s.FontWeight(s.Regular), s.TextColor(colors.faint))},
				}).Style(s.FontSize(13.5), nameStyle, s.SingleLine(true), s.Grow(1))
				if row.HasAttachments {
					icon("attachment", 13, colors.faint)
				}
				if !row.IsInInbox && !row.IsSpam {
					ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Radius(6), s.Padding(1, 6), s.Background(colors.selected)).Children(func() {
						icon("done", 11, colors.mutedForeground)
						ui.Text("Done").Style(textStyle(11.5, colors.mutedForeground))
					})
				}
				timeStyle := s.TextColor(colors.faint)
				if unread {
					timeStyle = s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.primary))
				}
				ui.Text(row.TimeLabel).Style(s.FontSize(12), timeStyle, s.NoWrap(true), s.GroupHover(s.Opacity(0)))
			})
			subjectStyle := s.TextColor(colors.mutedForeground)
			if unread {
				subjectStyle = s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.foreground))
			}
			ui.Spans([]ui.Span{
				{Text: row.Subject, Style: subjectStyle},
				{Text: " · " + row.Preview},
			}).Style(textStyle(12.5, colors.faint), s.SingleLine(true))
		})
	})
}

// bundleCard is a bundle at the top of a mail list: its name, how much is new, and its latest mail.
func bundleCard(bundle core.BundleCard) {
	iconName := "newsletter"
	if bundle.Bundle == "notifications" {
		iconName = "bell"
	}
	newLabel := "All read"
	if bundle.UnreadCount > 0 {
		newLabel = itoa(bundle.UnreadCount) + " new"
	}
	ui.ButtonBase().Label(bundle.Name+", "+itoa(bundle.ConversationCount)+", "+newLabel).OnClick(func() { showBundle(&bundle.Bundle) }).Style(
		s.Direction(s.Vertical), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(124), s.Gap(6), s.Align(s.Stretch), s.Justify(s.Start), s.Overflow(s.Clip),
		s.Padding(14, 16), s.Radius(14), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card),
		s.Hover(s.Background(colors.control)), s.FocusVisible(s.BorderColor(colors.ring)),
	).Children(func() {
		ui.Row().Style(s.Height(22), s.Gap(8), s.MarginBottom(2), s.Align(s.Center)).Children(func() {
			icon(iconName, 16, colors.mutedForeground)
			ui.Text(bundle.Name).Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
			ui.Text(itoa(bundle.ConversationCount)).Style(textStyle(13, colors.mutedForeground), s.Grow(1))
			if bundle.UnreadCount > 0 {
				ui.Text(newLabel).Style(s.Padding(2, 8), s.Radius(10), s.Background(colors.primary), s.NoWrap(true), s.NoShrink(true),
					s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colors.primaryForeground))
			} else {
				ui.Text(newLabel).Style(textStyle(12.5, colors.mutedForeground))
			}
		})
		for _, line := range bundle.Latest {
			ui.Spans([]ui.Span{
				{Text: line.Sender, Style: s.Of(s.FontWeight(s.Medium), s.TextColor(colors.foreground))},
				{Text: " · " + line.Subject},
			}).Style(textStyle(13, colors.mutedForeground), s.SingleLine(true))
		}
	})
}

func chipFaceStyle(isOn func() bool) s.Attr {
	return s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(6), s.Radius(radius), s.BorderWidth(1), s.Padding(0, 10),
		s.Background(colors.card),
		s.Dynamic(func() s.Attr {
			if isOn() {
				return s.BorderColor(colors.ring.Alpha(0.4))
			}
			return s.Of(s.BorderColor(colors.border), s.Hover(s.Background(colors.hover)))
		}))
}

func chipFaceText(label func() string, isOn func() bool) {
	ui.Text(label).Style(s.FontSize(12.5), s.MaxWidth(180), s.SingleLine(true), s.Dynamic(func() s.Attr {
		if isOn() {
			return s.Of(s.FontWeight(s.Medium), s.TextColor(colors.foreground))
		}
		return s.Of(s.FontWeight(s.Regular), s.TextColor(colors.mutedForeground))
	}))
}

func chipIcon(name string, isOn func() bool) {
	ui.Icon(iconSVG(name)).Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
		if isOn() {
			return s.TextColor(colors.foreground)
		}
		return s.TextColor(colors.mutedForeground)
	}))
}

// chipFace opens its choices; once something is chosen it shows it, in place of its name.
func chipFace(label func() string, iconName string, isOn func() bool, isOpen *ui.Signal[bool]) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(chipFaceStyle(isOn)).Children(func() {
		chipIcon(iconName, isOn)
		chipFaceText(label, isOn)
		icon("chevronDown", 13, colors.mutedForeground)
	})
}
