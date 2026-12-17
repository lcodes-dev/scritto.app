package core

import (
	"database/sql"
	"fmt"
	"time"
)

type SidebarScreen struct {
	ThingsNeedingYou           int              `json:"thingsNeedingYou"`
	UnreadConversationsInInbox int              `json:"unreadConversationsInInbox"`
	TodosDueByToday            int              `json:"todosDueByToday"`
	OpenTodos                  int              `json:"openTodos"`
	ConversationsInLater       int              `json:"conversationsInLater"`
	Accounts                   []SidebarAccount `json:"accounts"`
}

type SidebarAccount struct {
	AccountID    string `json:"accountId"`
	Name         string `json:"name"`
	EmailAddress string `json:"emailAddress"`
	Color        string `json:"color"`
	// SyncStatus is "Up to date, 09:41", or what went wrong the last time.
	SyncStatus     string `json:"syncStatus"`
	HasSyncProblem bool   `json:"hasSyncProblem"`
	// IsSyncing: Scritto is talking to its server right now, getting or sending changes.
	IsSyncing bool `json:"isSyncing"`
	// IsPaused: the person paused syncing it.
	IsPaused   bool `json:"isPaused"`
	IsArchived bool `json:"isArchived"`
	// NotificationsOff: its mail, and what came of it, shows no notifications.
	NotificationsOff bool `json:"notificationsOff"`
	// SignIn is "browser", "password", or "" when it doesn't sign in (demo mail).
	SignIn                     string `json:"signIn"`
	UnreadConversationsInInbox int    `json:"unreadConversationsInInbox"`
}

func readSidebarScreen(runner sqlRunner, now time.Time) (SidebarScreen, error) {
	var screen SidebarScreen
	today, err := readTodayScreen(runner, now)
	if err != nil {
		return screen, err
	}
	screen.ThingsNeedingYou = today.thingsNeedingYou()
	screen.TodosDueByToday = len(today.TodosAndReminders)
	if err := runner.QueryRow("SELECT count(*) FROM todos WHERE done_at IS NULL AND deleted_at IS NULL").Scan(&screen.OpenTodos); err != nil {
		return screen, err
	}
	unreadInInboxByAccount := map[string]int{}
	rows, err := runner.Query(fmt.Sprintf(`SELECT account_id, count(*) FROM conversations
         WHERE is_in_inbox = 1 AND shown_at <= ?1 AND unread_count > 0 AND NOT is_from_blocked_sender AND %s
         GROUP BY account_id`, notInAnArchivedAccount), now.Unix())
	if err != nil {
		return screen, err
	}
	for rows.Next() {
		var accountID string
		var count int
		if err := rows.Scan(&accountID, &count); err != nil {
			rows.Close()
			return screen, err
		}
		unreadInInboxByAccount[accountID] = count
		screen.UnreadConversationsInInbox += count
	}
	rows.Close()
	err = runner.QueryRow("SELECT count(*) FROM conversations WHERE is_in_inbox = 1 AND shown_at > ?1 AND later_until > ?1", now.Unix()).
		Scan(&screen.ConversationsInLater)
	if err != nil {
		return screen, err
	}
	screen.Accounts, err = queryAll(runner, func(rows *sql.Rows) (SidebarAccount, error) {
		var account SidebarAccount
		var syncProblem, provider string
		var lastSyncedAt sql.NullInt64
		err := rows.Scan(&account.AccountID, &account.Name, &account.EmailAddress, &account.Color, &syncProblem,
			&lastSyncedAt, &provider, &account.IsArchived, &account.IsPaused, &account.NotificationsOff)
		switch {
		case account.IsArchived:
			account.SyncStatus = "Archived, kept on this computer"
		case account.IsPaused:
			account.SyncStatus = "Syncing paused"
		case syncProblem != "":
			account.SyncStatus = syncProblem
		case provider == "demo":
			account.SyncStatus = "Demo mail, not synced"
		case lastSyncedAt.Valid:
			account.SyncStatus = "Up to date, " + shortTimeLabel(lastSyncedAt.Int64, now)
		default:
			account.SyncStatus = "Getting your mail…"
		}
		account.HasSyncProblem = syncProblem != "" && !account.IsArchived && !account.IsPaused
		account.SignIn = signInKind(provider)
		return account, err
	}, `SELECT id, display_name, email_address, color, sync_problem, last_synced_at, provider, archived_at IS NOT NULL,
                sync_paused, notifications_off
         FROM accounts ORDER BY archived_at IS NOT NULL, created_at, display_name`)
	if err != nil {
		return screen, err
	}
	for index := range screen.Accounts {
		screen.Accounts[index].UnreadConversationsInInbox = unreadInInboxByAccount[screen.Accounts[index].AccountID]
	}
	return screen, nil
}
