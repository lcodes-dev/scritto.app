package core

import (
	"database/sql"
	"fmt"
	"time"
)

type SidebarScreen struct {
	ThingsNeedingYou           int              `json:"thingsNeedingYou"`
	UnreadConversationsInInbox int              `json:"unreadConversationsInInbox"`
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
	unreadInInboxOfAccount := func(accountID *string) (int, error) {
		var count int
		err := runner.QueryRow(fmt.Sprintf(`SELECT count(*) FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
                 WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND conversations.unread_count > 0
                   AND %s AND %s IS NULL
                   AND %s AND (?2 IS NULL OR conversations.account_id = ?2)`,
			notFromABlockedSender, bundleOfNewest, notInAnArchivedAccount), now.Unix(), accountID).Scan(&count)
		return count, err
	}
	if screen.UnreadConversationsInInbox, err = unreadInInboxOfAccount(nil); err != nil {
		return screen, err
	}
	err = runner.QueryRow("SELECT count(*) FROM conversations WHERE is_in_inbox = 1 AND later_until > ?1", now.Unix()).
		Scan(&screen.ConversationsInLater)
	if err != nil {
		return screen, err
	}
	screen.Accounts, err = queryAll(runner, func(rows *sql.Rows) (SidebarAccount, error) {
		var account SidebarAccount
		var syncProblem, provider string
		var lastSyncedAt sql.NullInt64
		err := rows.Scan(&account.AccountID, &account.Name, &account.EmailAddress, &account.Color, &syncProblem,
			&lastSyncedAt, &provider, &account.IsArchived, &account.IsPaused)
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
                sync_paused
         FROM accounts ORDER BY archived_at IS NOT NULL, created_at, display_name`)
	if err != nil {
		return screen, err
	}
	for index := range screen.Accounts {
		count, err := unreadInInboxOfAccount(&screen.Accounts[index].AccountID)
		if err != nil {
			return screen, err
		}
		screen.Accounts[index].UnreadConversationsInInbox = count
	}
	return screen, nil
}
