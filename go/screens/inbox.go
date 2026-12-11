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

var monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// mostYearRowsShown is how many rows of years show before the year grid scrolls.
const mostYearRowsShown = 6

// searchAfterTypingPauses: the list is searched once typing pauses this long, not for every letter.
const searchAfterTypingPauses = 180 * time.Millisecond

var inboxScreen *ui.Signal[core.InboxScreen]

// chosenPeopleNames are the names of the people chosen, by address, for the People chip.
var chosenPeopleNames = map[string]string{}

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
			ShowsDone: filters.ShowsDone, HidesDone: filters.HidesDone}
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
		items = append(items, inboxItem{kind: "empty"})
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

func inboxColumn(content func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(columnWidth+48), s.AlignSelf(s.Center), s.Padding(0, 24)).Children(content)
}

// inboxView is Inbox and Later: new senders first, then the mail in cards by day, then the bundles.
func inboxView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader(inboxTitle, nil, func() {
			ui.Show(func() bool { return store.page.Get() == inboxPage && store.filters.Get().Bundle != nil }, func() {
				button("Back to the inbox", func() { showBundle(nil) }, buttonOptions{icon: "back", look: quiet})
			})
		})
		ui.Show(func() bool { return store.page.Get() == inboxPage }, filterBar)
		ui.List(func() []inboxItem { return inboxItems(inboxScreen.Get()) }, inboxItemKey, func(item inboxItem, _ ui.ListRow) {
			switch item.kind {
			case "top":
				inboxColumn(inboxTop).Style(s.PaddingTop(8))
			case "label":
				inboxColumn(func() { sectionLabel(item.label, nil, "") })
			case "row":
				inboxColumn(func() { inboxRowButton(item.row, item.isFirst, item.isLast) })
			case "empty":
				text := "Nothing matches. Remove a filter to widen the search."
				if store.page.Peek() == laterPage {
					text = "Nothing put off for later."
				} else if store.filters.Peek().ShowsSpam && store.filters.Peek().SearchText == "" {
					text = "No spam."
				} else if store.filters.Peek().ShowsDone && store.filters.Peek().SearchText == "" {
					text = "Nothing done yet."
				}
				ui.Text(text).Style(s.Padding(32), s.TextAlign(s.Center), s.TextColor(colors.mutedForeground))
			case "bottom":
				inboxColumn(inboxBottom).Style(s.PaddingBottom(40))
			}
		}).EstimatedRowHeight(50).NearEnd(20).EndReached(func(int) { loadMoreInboxRows() }).Style(s.Grow(1)).TrackScroll(keptScroll("inbox"))
	})
}

func inboxTop() {
	ui.Dynamic(func() {
		if store.page.Get() == archivedAccountPage {
			if account := accountWithID(store.archivedAccount.Get()); account != nil && account.IsArchived {
				archiveNote(account.AccountID)
			}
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
		showsAllMailLink := store.page.Get() == inboxPage && filters.Bundle == nil && filters.SearchText == "" && !filters.ShowsSpam && !filters.ShowsDone &&
			filters.Year == nil && len(filters.People) == 0 && screen.FirstRowNumber+len(screen.Rows) >= screen.ConversationCount
		if showsAllMailLink {
			ui.Row().Style(s.Gap(12), s.Justify(s.Center), s.PaddingTop(24)).Children(func() {
				ui.Text("That's all of your inbox. What you archived is in All mail.").Style(textStyle(13, colors.mutedForeground))
				button("All mail", func() { store.showAllMail(store.filters.Peek().AccountID) }, buttonOptions{icon: "archive"})
			})
		}
		if len(screen.Bundles) > 0 {
			ui.Box().Style(s.Height(16))
			card(func() {
				for index, bundle := range screen.Bundles {
					bundleRow(bundle, index == 0)
				}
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
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.MarginTop(16), s.Gap(12), s.Radius(cardRadius),
		s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(12, 16),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)}), s.Hover(s.Background(colors.hover)),
	).Children(func() {
		ui.Box().Style(s.Width(28), s.Height(28), s.Radius(14), s.BorderWidth(1), s.BorderColor(colors.border), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() { icon("people", 14, colors.mutedForeground) })
		ui.Spans([]ui.Span{
			{Text: count, Style: s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.foreground))},
			{Text: " · " + names + " waiting to be let in"},
		}).Style(textStyle(13, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
		ui.Text("Review").Style(textStyle(13, colors.primary), s.FontWeight(s.Medium))
		icon("next", 14, colors.primary)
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
	ui.Row().Group().Style(s.BorderWidth(top, 1, bottom, 1), s.BorderColor(colors.border), s.Radius(corners[0], corners[1:]...),
		s.Background(colors.card), s.Hover(s.Background(colors.hover))).Children(func() {
		inboxRowContent(row, label, unread)
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(10), s.Align(s.Center), s.Opacity(0),
			s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
			ui.Row().Style(s.Gap(2), s.Radius(10), s.Background(colors.card), s.Padding(3), s.BorderWidth(1), s.BorderColor(colors.border)).
				Children(func() { inboxRowActions(row) })
		})
	})
}

// inboxRowActions are Done, Spam (or Not spam) and Delete, shown over a row while the pointer is on it.
func inboxRowActions(row core.InboxRow) {
	conversation := row.ConversationID
	if row.IsInInbox && !row.IsSpam {
		button("Done", func() { store.perform(core.UserAction{Type: "archiveConversation", ConversationID: conversation}) },
			buttonOptions{icon: "done", look: quiet, hideLabel: true, hint: "Done"})
	} else if !row.IsSpam {
		button("Back to the inbox", func() { store.perform(core.UserAction{Type: "moveConversationToInbox", ConversationID: conversation}) },
			buttonOptions{icon: "inbox", look: quiet, hideLabel: true, hint: "Not done: back to the inbox"})
	}
	if row.IsSpam {
		button("Not spam", func() {
			store.perform(core.UserAction{Type: "markConversationNotSpam", ConversationID: conversation, SenderAddress: row.SenderAddress})
		}, buttonOptions{icon: "inbox", look: quiet, hideLabel: true, hint: "Not spam: back to the inbox, and this sender's mail stays out of spam"})
	} else {
		button("Spam", func() { store.perform(core.UserAction{Type: "moveConversationToSpam", ConversationID: conversation}) },
			buttonOptions{icon: "spam", look: quiet, hideLabel: true, hint: "Spam"})
	}
	button("Delete", func() { store.perform(core.UserAction{Type: "moveConversationToTrash", ConversationID: conversation}) },
		buttonOptions{icon: "trash", look: quiet, hideLabel: true, hint: "Delete: moves it to the trash"})
}

func inboxRowContent(row core.InboxRow, label string, unread bool) {
	ui.ButtonBase().Label(label).OnClick(func() { store.showConversation(row.ConversationID) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Grow(1), s.MinWidth(0), s.Gap(10), s.Radius(14),
		s.Padding(7, 16, 7, 8), s.FocusVisible(s.Background(colors.selected)),
	).Children(func() {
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
				ui.Show(func() bool { return store.filters.Get().AccountID == nil && len(store.sidebar.Get().Accounts) > 1 }, func() {
					dot(6, s.Hex(row.AccountColor))
				})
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

// bundleRow is one bundle as a row of a card: its name, the newest senders and how much is new.
func bundleRow(bundle core.BundleCard, isFirst bool) {
	countLabel := itoa(bundle.ConversationCount)
	if bundle.UnreadCount > 0 {
		countLabel = itoa(bundle.UnreadCount) + " new"
	}
	iconName := "newsletter"
	if bundle.Bundle == "notifications" {
		iconName = "bell"
	}
	border := float32(1)
	if isFirst {
		border = 0
	}
	ui.ButtonBase().Label(bundle.Name+", "+countLabel+", from "+bundle.Senders).OnClick(func() { showBundle(&bundle.Bundle) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.BorderWidth(border, 0, 0, 0), s.BorderColor(colors.border),
		s.Padding(7, 16), s.Hover(s.Background(colors.hover)), s.FocusVisible(s.Background(colors.selected)),
	).Children(func() {
		ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.Background(colors.primarySoft), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() { icon(iconName, 15, colors.primarySoftForeground) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(bundle.Name+" · "+itoa(bundle.ConversationCount)).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Semibold))
			ui.Text(bundle.Senders).Style(textStyle(12.5, colors.mutedForeground), s.SingleLine(true))
		})
		ui.Column().Style(s.Align(s.End), s.Gap(1)).Children(func() {
			ui.Text(bundle.TimeLabel).Style(textStyle(12, colors.faint))
			countStyle := s.TextColor(colors.faint)
			if bundle.UnreadCount > 0 {
				countStyle = s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.primary))
			}
			ui.Text(countLabel).Style(s.FontSize(12), countStyle)
		})
	})
}

func chipFaceStyle(isOn func() bool) s.Attr {
	return s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(6), s.Radius(radius), s.BorderWidth(1), s.Padding(0, 10),
		s.Background(colors.card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)}),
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

// filterBar is under the Inbox header: the filter box and the chips that narrow the list down
// together (words, any number of people, a year and a month, only mail with attachments, no done
// mail), and on the right the switch between the mail and the spam, which is otherwise left out.
func filterBar() {
	searchText := ui.NewSignal(store.filters.Peek().SearchText)
	var waitingToSearch *time.Timer
	ui.OnCleanup(func() {
		if waitingToSearch != nil {
			waitingToSearch.Stop()
		}
	})
	context := ui.Current()
	ui.Effect(func() {
		typed := searchText.Get()
		if waitingToSearch != nil {
			waitingToSearch.Stop()
		}
		if typed == store.filters.Peek().SearchText {
			return
		}
		waitingToSearch = time.AfterFunc(searchAfterTypingPauses, func() {
			context.Post(func() {
				if typed == searchText.Peek() && typed != store.filters.Peek().SearchText {
					changeFilters(func(filters *core.InboxFilters) { filters.SearchText = typed })
				}
			})
		})
	})
	anyFilterIsOn := func() bool {
		chosen := store.filters.Get()
		return chosen.OnlyWithAttachments || len(chosen.People) > 0 || chosen.Year != nil || chosen.SearchText != "" || searchText.Get() != ""
	}
	ui.Row().Style(s.Height(52), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 20), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colors.border)).Children(func() {
		filterBox(searchText, anyFilterIsOn)
		peopleChip()
		dateChip()
		filterToggleChip("Attachment", "attachment", "Only with attachments",
			func() bool { return store.filters.Get().OnlyWithAttachments },
			func(filters *core.InboxFilters) { filters.OnlyWithAttachments = !filters.OnlyWithAttachments })
		ui.Spacer()
		ui.Row().Style(s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card), s.Padding(2)).Children(func() {
			isSpam := func() bool { return store.filters.Get().ShowsSpam }
			isDone := func() bool { return store.filters.Get().ShowsDone }
			show := func(done bool, spam bool) func() {
				return func() {
					changeFilters(func(filters *core.InboxFilters) { filters.ShowsDone, filters.ShowsSpam = done, spam })
				}
			}
			mailToggle("Mail", func() bool { return !isSpam() && !isDone() }, show(false, false))
			mailToggle("Done", isDone, show(true, false))
			mailToggle("Spam", isSpam, show(false, true))
		})
	})
}

func mailToggle(label string, isChosen func() bool, onPress func()) {
	ui.ButtonBase().Label("Show "+strings.ToLower(label)).AccessSelected(isChosen).OnClick(onPress).Style(s.Height(26), s.Justify(s.Center), s.Radius(6),
		s.Padding(0, 12), s.Hover(s.Background(colors.hover)), s.When(isChosen, s.Background(colors.selected))).Children(func() {
		ui.Text(label).Style(textStyle(12.5, colors.foreground), s.When(isChosen, s.FontWeight(s.Semibold)))
	})
}

// filterToggleChip is a chip that turns a filter on and off.
func filterToggleChip(label string, iconName string, accessLabel string, isOn func() bool, toggle func(filters *core.InboxFilters)) {
	ui.ButtonBase().Label(accessLabel).AccessSelected(isOn).OnClick(func() { changeFilters(toggle) }).Style(chipFaceStyle(isOn)).Children(func() {
		chipIcon(iconName, isOn)
		chipFaceText(func() string { return label }, isOn)
		ui.Show(isOn, func() { icon("close", 12, colors.mutedForeground) })
	})
}

func filterBox(searchText *ui.Signal[string], anyFilterIsOn func() bool) {
	ui.Row().Style(s.Height(32), s.Width(320), s.Shrink(1), s.Align(s.Center), s.Gap(8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.card), s.Padding(0, 4, 0, 10), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)})).Children(func() {
		icon("filter", 14, colors.mutedForeground)
		ui.TextInputBase(searchText).Placeholder(func() string {
			if store.filters.Get().ShowsSpam {
				return "Filter spam"
			}
			if store.filters.Get().ShowsDone {
				return "Filter done mail"
			}
			return "Filter inbox"
		}).Label("Filter by words").Style(s.Height(28), s.Grow(1),
			s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
		ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Show(isReadingInbox.Get, func() {
				ui.Spinner().Label("Searching").Style(s.FontSize(11))
			}, func() {
				ui.Show(anyFilterIsOn, func() {
					ui.ButtonBase().Label("Clear filters").OnClick(func() {
						searchText.Set("")
						clearFilters()
					}).Style(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(colors.hover))).Children(func() {
						icon("close", 12, colors.mutedForeground)
					})
				})
			})
		})
	})
}

func filterPopupStyle(width float32) s.Attr {
	return s.Of(popoverPanelStyle(width), s.MinWidth(200))
}

// dateChip is a year, then a month of it, as small grids of buttons.
func dateChip() {
	isOpen := ui.NewSignal(false)
	isOn := func() bool { return store.filters.Get().Year != nil }
	label := func() string {
		chosen := store.filters.Get()
		if chosen.Year == nil {
			return "Date"
		}
		if chosen.Month != nil {
			return monthNames[*chosen.Month-1][:3] + " " + itoa(*chosen.Year)
		}
		return itoa(*chosen.Year)
	}
	trigger := chipFace(label, "calendar", isOn, isOpen)
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(filterPopupStyle(260), s.Gap(4))
		choices, _ := store.scritto.ReadFilterChoices("")
		years := choices.Years
		gridLabel("Year")
		yearGrid := ui.ScrollView()
		if len(years) > mostYearRowsShown*4-1 {
			yearGrid.Style(s.Height(170))
		}
		yearGrid.Children(func() {
			ui.Row().Style(s.Wrap(true), s.Gap(3), s.Padding(0, 4)).Children(func() {
				gridChoice("Any", func() bool { return store.filters.Get().Year == nil }, func() {
					changeFilters(func(filters *core.InboxFilters) { filters.Year, filters.Month = nil, nil })
				})
				for _, year := range years {
					gridChoice(itoa(year), func() bool {
						chosen := store.filters.Get().Year
						return chosen != nil && *chosen == year
					}, func() {
						changeFilters(func(filters *core.InboxFilters) { filters.Year, filters.Month = &year, nil })
					})
				}
			})
		})
		ui.Show(isOn, func() {
			gridLabel("Month")
			ui.Row().Style(s.Wrap(true), s.Gap(3), s.Padding(0, 4, 4, 4)).Children(func() {
				gridChoice("Any", func() bool { return store.filters.Get().Month == nil }, func() {
					changeFilters(func(filters *core.InboxFilters) { filters.Month = nil })
				})
				for index, name := range monthNames {
					month := index + 1
					gridChoice(name[:3], func() bool {
						chosen := store.filters.Get().Month
						return chosen != nil && *chosen == month
					}, func() {
						changeFilters(func(filters *core.InboxFilters) { filters.Month = &month })
					})
				}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

func gridLabel(text string) {
	ui.Text(text).Style(s.Padding(6, 6, 2, 6), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colors.faint))
}

func gridChoice(label string, isChosen func() bool, onPress func()) {
	ui.ButtonBase().Label(label).AccessSelected(isChosen).OnClick(onPress).Style(
		s.Height(26), s.Width(56), s.Align(s.Center), s.Justify(s.Center), s.Radius(7), s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if isChosen() {
				return s.Of(s.BorderColor(colors.foreground), s.Background(colors.foreground), s.TextColor(colors.background))
			}
			return s.Of(s.BorderColor(colors.border), s.TextColor(colors.foreground), s.Hover(s.Background(colors.hover)))
		}),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12))
	})
}

// peopleChip finds people by name or address as they are typed; each one picked is added, or taken off again.
func peopleChip() {
	isOpen := ui.NewSignal(false)
	typed := ui.NewSignal("")
	people := func() []string { return store.filters.Get().People }
	isOn := func() bool { return len(people()) > 0 }
	label := func() string {
		if len(people()) == 0 {
			return "People"
		}
		names := []string{}
		for _, address := range people() {
			if name, ok := chosenPeopleNames[address]; ok {
				names = append(names, name)
			} else {
				names = append(names, address)
			}
		}
		return strings.Join(names, ", ")
	}
	toggle := func(name string, address string) {
		chosenPeopleNames[address] = name
		changeFilters(func(filters *core.InboxFilters) {
			kept := []string{}
			found := false
			for _, chosen := range filters.People {
				if chosen == address {
					found = true
				} else {
					kept = append(kept, chosen)
				}
			}
			if !found {
				kept = append(kept, address)
			}
			filters.People = kept
		})
	}
	ui.Watch(isOpen.Get, func(open bool, _ bool) {
		if open {
			typed.Set("")
		}
	})
	trigger := chipFace(label, "people", isOn, isOpen)
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(filterPopupStyle(280), s.MaxHeight(360))
		ui.TextInput(typed).Placeholder("Name or address").Label("Find a person").AutoFocus().Style(s.MarginBottom(4), s.Height(32),
			s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.background), s.Padding(0, 8), s.FontSize(13),
			s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Show(isOn, func() {
				personRow("Anyone", "", func() bool { return false }, func() {
					changeFilters(func(filters *core.InboxFilters) { filters.People = nil })
				})
			})
			ui.For(func() []core.FilterPerson {
				choices, _ := store.scritto.ReadFilterChoices(typed.Get())
				return choices.People
			}, func(person core.FilterPerson) string { return person.EmailAddress }, func(person core.FilterPerson) {
				personRow(person.Name, person.EmailAddress, func() bool {
					for _, chosen := range people() {
						if chosen == person.EmailAddress {
							return true
						}
					}
					return false
				}, func() { toggle(person.Name, person.EmailAddress) })
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
}

func personRow(name string, detail string, isChosen func() bool, onPress func()) {
	ui.ButtonBase().Label(name).AccessSelected(isChosen).OnClick(onPress).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Height(32), s.Gap(8), s.Radius(6), s.Padding(0, 8),
		s.Hover(s.Background(colors.hover)), s.Focused(s.Background(colors.hover)),
	).Children(func() {
		ui.Box().Style(s.Width(16)).Children(func() {
			ui.Show(isChosen, func() { icon("done", 14, colors.foreground) })
		})
		ui.Text(name).Style(textStyle(13, colors.foreground), s.SingleLine(true))
		ui.Text(detail).Style(textStyle(12, colors.faint), s.SingleLine(true), s.Grow(1))
	})
}
