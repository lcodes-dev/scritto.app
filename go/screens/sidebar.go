package screens

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// wholeKey keys a row by all it shows, so a row is made again when anything in it changes.
func wholeKey[T any](item T) string {
	return fmt.Sprintf("%+v", item)
}

func sidebarItem(label string, iconName string, isSelected func() bool, count func() int, countIsStrong bool, onPress func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(onPress).AccessSelected(isSelected).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(10), s.Padding(0, 11, 0, 10), s.Radius(radius),
		s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.Hover(s.Background(colors.sidebarHover)), s.FocusVisible(s.Background(colors.sidebarHover)),
		s.When(isSelected, s.BorderColor(colors.sidebarBorder), s.Background(colors.sidebarSelected), s.Hover(s.Background(colors.sidebarSelected))),
	).Children(func() {
		ui.Icon(iconSVG(iconName)).Style(s.Width(16), s.Height(16), s.Dynamic(func() s.Attr {
			if isSelected() {
				return s.TextColor(colors.sidebarForeground)
			}
			return s.TextColor(colors.sidebarMuted)
		}))
		ui.Text(label).Style(s.FontSize(13.5), s.Grow(1), s.SingleLine(true), s.Dynamic(func() s.Attr {
			if isSelected() {
				return s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.sidebarSelectedForeground))
			}
			return s.Of(s.FontWeight(s.Regular), s.TextColor(colors.sidebarForeground))
		}))
		ui.Show(func() bool { return count() > 0 }, func() {
			sidebarCount(func() string { return itoa(count()) }, countIsStrong)
		})
	})
}

// sidebarCount is a plain number on the right edge of a sidebar row; Today's is in the accent.
func sidebarCount(text func() string, isStrong bool) ui.Element {
	if isStrong {
		return ui.Text(text).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colors.primary))
	}
	return ui.Text(text).Style(s.FontSize(13), s.TextColor(colors.sidebarMuted))
}

func pageItem(label string, iconName string, target page, count func() int, countIsStrong bool) ui.Element {
	if count == nil {
		count = func() int { return 0 }
	}
	return sidebarItem(label, iconName, func() bool { return store.page.Get() == target }, count, countIsStrong,
		func() { store.goToPage(target) })
}

func sidebarTag(text string) {
	ui.Text(text).Style(s.Radius(5), s.Background(colors.sidebarSelected), s.Padding(1, 6), s.FontSize(10.5),
		s.FontWeight(s.Semibold), s.TextColor(colors.sidebarMuted))
}

// accountItem opens the account's inbox; a right click pauses or resumes its syncing.
func accountItem(account core.SidebarAccount) {
	isSelected := func() bool {
		if account.IsArchived {
			chosen := store.archivedAccount.Get()
			return store.page.Get() == archivedAccountPage && chosen != nil && *chosen == account.AccountID
		}
		chosen := store.filters.Get().AccountID
		return store.page.Get() == inboxPage && chosen != nil && *chosen == account.AccountID
	}
	open := func() {
		if account.IsArchived {
			store.showArchivedAccount(account.AccountID)
		} else {
			id := account.AccountID
			store.showInboxOf(&id)
		}
	}
	element := ui.ButtonBase().Label(account.EmailAddress+", "+account.SyncStatus).Tooltip(account.SyncStatus).
		OnClick(open).AccessSelected(isSelected).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(8), s.Padding(0, 11, 0, 10), s.Radius(radius),
		s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(colors.sidebarHover)),
		s.When(isSelected, s.BorderColor(colors.sidebarBorder), s.Background(colors.sidebarSelected), s.Hover(s.Background(colors.sidebarSelected))),
	).Children(func() {
		opacity := float32(1)
		if account.IsPaused {
			opacity = 0.35
		}
		dot(7, s.Hex(account.Color)).Style(s.Margin(0, 4, 0, 4), s.Opacity(opacity))
		ui.Text(account.EmailAddress).Style(s.FontSize(12.5), s.Grow(1), s.SingleLine(true), s.Dynamic(func() s.Attr {
			if isSelected() {
				return s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.sidebarSelectedForeground))
			}
			return s.Of(s.FontWeight(s.Regular), s.TextColor(colors.sidebarForeground))
		}))
		if account.IsSyncing {
			icon("sync", 13, colors.faint).Label("Syncing now")
		}
		switch {
		case account.IsArchived:
			sidebarTag("Archive")
		case account.IsPaused:
			sidebarTag("Paused")
		case account.UnreadConversationsInInbox > 0:
			sidebarCount(func() string { return itoa(account.UnreadConversationsInInbox) }, false)
		}
	})
	if !account.IsArchived && account.SignIn != "" {
		element.ContextMenu(func(menu *ui.Menu) {
			menu.Item("All mail").OnClick(func() {
				id := account.AccountID
				store.showAllMail(&id)
			})
			menu.Item("Check for new mail").OnClick(store.checkForNewMail)
			pauseLabel := "Pause syncing"
			if account.IsPaused {
				pauseLabel = "Resume syncing"
			}
			menu.Item(pauseLabel).OnClick(func() { store.pauseSyncing(account.AccountID, !account.IsPaused) })
			notificationsLabel := "Turn off notifications"
			if account.NotificationsOff {
				notificationsLabel = "Turn on notifications"
			}
			menu.Item(notificationsLabel).OnClick(func() { store.setAccountNotifications(account.AccountID, account.NotificationsOff) })
		})
	}
}

func composeButton() {
	ui.ButtonBase().Label("New message").Tooltip("New message (C)").OnClick(func() { writeEmail(core.NewDraft{Type: "new"}) }).Style(
		s.Height(34), s.Width(34), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.BorderWidth(1),
		s.BorderColor(colors.sidebarBorder), s.Background(colors.sidebarControl), s.Hover(s.Background(colors.sidebarHover)),
	).Children(func() { icon("write", 16, colors.sidebarForeground) })
}

// syncStatus is how syncing goes, at the foot of the sidebar. A problem is named, and opens Settings.
func syncStatus() {
	accountWithProblem := func() *core.SidebarAccount {
		for _, account := range store.sidebar.Get().Accounts {
			if account.HasSyncProblem {
				return &account
			}
		}
		return nil
	}
	isSyncing := func() bool {
		for _, account := range store.sidebar.Get().Accounts {
			if account.IsSyncing {
				return true
			}
		}
		return false
	}
	footStyle := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Radius(radius), s.Padding(8, 6, 8, 10),
		s.Hover(s.Background(colors.sidebarHover)))
	ui.Show(func() bool { return accountWithProblem() == nil }, func() {
		ui.ButtonBase().Label("Check for new mail").Tooltip("Check for new mail (" + ui.ShortcutText(ui.Cmd, ui.KeyR) + " where you are, " + ui.ShortcutText(ui.Shift|ui.Cmd, ui.KeyN) + " everywhere)").OnClick(store.checkForNewMail).
			Style(footStyle).Children(func() {
			ui.Show(isSyncing, func() {
				icon("sync", 12, colors.sidebarMuted)
			}, func() {
				dot(7, colors.ok)
			})
			ui.Text(func() string {
				if isSyncing() {
					return "Checking for new mail…"
				}
				return "On this computer · works offline"
			}).Style(s.FontSize(11.5), s.TextColor(colors.sidebarMuted), s.SingleLine(true), s.Grow(1))
		})
	}, func() {
		problem := func() string {
			if account := accountWithProblem(); account != nil {
				return account.EmailAddress + ": " + account.SyncStatus
			}
			return ""
		}
		ui.ButtonBase().Label(problem).OnClick(func() { store.goToPage(settingsPage) }).Style(footStyle).Children(func() {
			dot(8, colors.destructive)
			ui.Text(problem).Style(s.FontSize(12), s.TextColor(colors.destructive), s.MaxLines(2), s.Grow(1))
		})
	})
}

func trialStatus() {
	ui.Show(func() bool { return store.licence.Get().TrialDaysLeft != nil }, func() {
		label := func() string {
			if days := store.licence.Get().TrialDaysLeft; days != nil {
				return daysLeftText(*days) + " in your trial"
			}
			return ""
		}
		ui.ButtonBase().Label(label).OnClick(func() { store.goToPage(licencePage) }).
			AccessSelected(func() bool { return store.page.Get() == licencePage }).Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(10), s.Padding(0, 10), s.Radius(radius),
			s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(colors.sidebarHover)),
			s.When(func() bool { return store.page.Get() == licencePage }, s.BorderColor(colors.sidebarBorder), s.Background(colors.sidebarSelected)),
		).Children(func() {
			icon("key", 16, colors.sidebarMuted)
			ui.Text(label).Style(s.FontSize(13.5), s.Grow(1), s.TextColor(colors.sidebarForeground), s.SingleLine(true))
		})
	})
}

func daysLeftText(days int) string {
	if days == 1 {
		return "1 day left"
	}
	return itoa(days) + " days left"
}

func sidebarView() {
	bar := ui.Current().TitleBar()
	ui.Column().Style(
		s.Width(220), s.NoShrink(true), s.Gap(2), s.BorderWidth(0, 1, 0, 0), s.BorderColor(colors.sidebarBorder),
		s.Background(colors.sidebar), s.Padding(0, 10, 12, 10),
	).Children(func() {
		ui.Box().DragWindow().Style(s.Margin(0, -10, 0, -10), s.Height(52), s.NoShrink(true), s.Dynamic(func() s.Attr {
			return s.MinHeight(bar.Get().Bottom)
		}))
		ui.Row().Style(s.Gap(6), s.MarginBottom(10)).Children(func() {
			ui.ButtonBase().Label("Capture or go to…").Tooltip("Capture or go to… ("+ui.ShortcutText(ui.Cmd, ui.KeyK)+")").OnClick(store.openCommandPalette).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Height(34), s.Grow(1), s.Gap(5), s.Padding(0, 4, 0, 8),
				s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.sidebarBorder), s.Background(colors.sidebarControl),
				s.Hover(s.Background(colors.muted)),
			).Children(func() {
				icon("command", 13, colors.sidebarForeground)
				ui.Text("Capture or go to…").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colors.sidebarMuted), s.Grow(1), s.SingleLine(true))
				ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyK)).Style(s.Radius(5), s.Background(colors.muted), s.Padding(1, 3),
					s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(colors.sidebarMuted), s.NoShrink(true))
			})
			composeButton()
		})
		pageItem("Overview", "today", todayPage, func() int { return store.sidebar.Get().ThingsNeedingYou }, true)
		sidebarItem("Inbox", "inbox", func() bool { return store.page.Get() == inboxPage && store.filters.Get().AccountID == nil },
			func() int { return store.sidebar.Get().UnreadConversationsInInbox }, false, func() { store.showInboxOf(nil) })
		pageItem("To-do", "todo", todoPage, func() int { return store.sidebar.Get().OpenTodos }, false)
		pageItem("Calendar", "calendar", calendarPage, nil, false)
		pageItem("Notes", "note", notesPage, nil, false)
		ui.Text("Accounts").Style(s.Padding(24, 10, 4, 10), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colors.sidebarMuted))
		ui.For(func() []core.SidebarAccount { return store.sidebar.Get().Accounts }, wholeKey[core.SidebarAccount], accountItem)
		ui.Spacer()
		ui.Box().Style(s.Margin(0, -10, 8, -10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.sidebarBorder))
		trialStatus()
		pageItem("Settings", "settings", settingsPage, nil, false)
		syncStatus()
	})
}
