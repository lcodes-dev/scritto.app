package core

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type InboxView string

const (
	InboxViewInbox InboxView = "inbox"
	// InboxViewLater is conversations put off until later, soonest first.
	InboxViewLater InboxView = "later"
	// InboxViewArchivedAccount is all the mail (but the trash and spam) of the account in AccountID,
	// or of every account, newest first, by year: also what was archived
	// and what an archived account kept.
	InboxViewArchivedAccount InboxView = "archivedAccount"
)

// InboxFilters are what the list shows. The filter chips narrow it down.
type InboxFilters struct {
	View InboxView `json:"view"`
	// SearchText searches all mail but the trash.
	SearchText          string  `json:"searchText"`
	OnlyUnread          bool    `json:"onlyUnread"`
	OnlyWithAttachments bool    `json:"onlyWithAttachments"`
	AccountID           *string `json:"accountId"`
	// People are conversations with mail from or to any of these addresses.
	People []string `json:"people"`
	Year   *int     `json:"year"`
	// Month is 1 to 12, with Year.
	Month *int `json:"month"`
	// Bundle is only the inbox's mail in this bundle; without it the inbox leaves bundled mail out.
	Bundle *string `json:"bundle"`
}

type InboxScreen struct {
	Title                   string     `json:"title"`
	ConversationCount       int        `json:"conversationCount"`
	UnreadConversationCount int        `json:"unreadConversationCount"`
	FirstRowNumber          int        `json:"firstRowNumber"`
	Rows                    []InboxRow `json:"rows"`
	// NewSenders are shown above the inbox's own mail, which leaves their mail out.
	NewSenders []NewSender `json:"newSenders"`
	// Bundles are shown below the inbox's own mail.
	Bundles []BundleCard `json:"bundles"`
}

type InboxRow struct {
	ConversationID string `json:"conversationId"`
	// SenderNames is "Anna", or "Anna, Me" when several people wrote.
	SenderNames     string `json:"senderNames"`
	MessageCount    int    `json:"messageCount"`
	Subject         string `json:"subject"`
	Preview         string `json:"preview"`
	TimeLabel       string `json:"timeLabel"`
	DaySectionLabel string `json:"daySectionLabel"`
	IsUnread        bool   `json:"isUnread"`
	HasAttachments  bool   `json:"hasAttachments"`
	AccountColor    string `json:"accountColor"`
	// SenderLogo is the brand logo of a verified sender.
	SenderLogo *string `json:"senderLogo"`
}

// readInboxScreen lists conversations, newest first. A conversation shows up when any of its
// messages is in the inbox (or matches the search), unless all are in the
// trash, it is put off until later, or it comes from a blocked sender.
func readInboxScreen(runner sqlRunner, filters InboxFilters, firstRowNumber int, rowCount int, now time.Time) (InboxScreen, error) {
	screen := InboxScreen{FirstRowNumber: firstRowNumber, NewSenders: []NewSender{}, Bundles: []BundleCard{}}
	view := filters.View
	if view == "" {
		view = InboxViewInbox
	}
	searchQuery := fullTextSearchQuery(filters.SearchText)
	// Picking a year or a person looks through all mail, not only what is still in the inbox.
	searchesAllMail := searchQuery == nil && view == InboxViewInbox && filters.Bundle == nil &&
		(filters.Year != nil || len(filters.People) > 0)
	isWholeInbox := searchQuery == nil && view == InboxViewInbox && filters.Bundle == nil && !searchesAllMail
	nowInSeconds := now.Unix()
	conditions := []string{notFromABlockedSender}
	var values []any
	addCondition := func(condition string, conditionValues ...any) {
		conditions = append(conditions, condition)
		values = append(values, conditionValues...)
	}

	order := "conversations.shown_at DESC"
	switch {
	case searchQuery != nil:
		addCondition(`conversations.id IN (SELECT conversation_id FROM messages WHERE id IN (
                     SELECT message_id FROM message_search WHERE message_search MATCH ?))`, *searchQuery)
		screen.Title = "Search"
	case view == InboxViewInbox && searchesAllMail:
		addCondition(fmt.Sprintf(`EXISTS (SELECT 1 FROM messages WHERE conversation_id = conversations.id
                                 AND mailbox NOT IN ('trash', 'spam'))
                     AND %s`, notInAnArchivedAccount))
		screen.Title = "All mail"
		order = "conversations.newest_received_at DESC"
	case view == InboxViewInbox:
		addCondition("conversations.is_in_inbox = 1 AND conversations.shown_at <= ? AND "+notInAnArchivedAccount, nowInSeconds)
		if filters.Bundle != nil {
			addCondition(bundleOfNewest+" = ?", *filters.Bundle)
			screen.Title = bundleName(*filters.Bundle)
		} else {
			addCondition(bundleOfNewest + " IS NULL")
			screen.Title = "Inbox"
		}
	case view == InboxViewLater:
		addCondition("conversations.is_in_inbox = 1 AND conversations.later_until > ? AND "+notInAnArchivedAccount, nowInSeconds)
		screen.Title = "Later"
		order = "conversations.later_until"
	case view == InboxViewArchivedAccount:
		addCondition(`EXISTS (SELECT 1 FROM messages WHERE conversation_id = conversations.id
                             AND mailbox NOT IN ('trash', 'spam'))`)
		screen.Title = "All mail"
		found, err := queryOptional(runner, "SELECT display_name FROM accounts WHERE id = ?1 AND archived_at IS NOT NULL",
			[]any{filters.AccountID}, &screen.Title)
		if err != nil {
			return screen, err
		}
		if !found {
			screen.Title = "All mail"
		}
		order = "conversations.newest_received_at DESC"
	default:
		return screen, fmt.Errorf("unknown view %q", view)
	}
	if filters.AccountID != nil {
		addCondition("conversations.account_id = ?", *filters.AccountID)
	}
	if len(filters.People) > 0 {
		var matchesSomeone []string
		var peopleValues []any
		for _, person := range filters.People {
			person = strings.ToLower(person)
			matchesSomeone = append(matchesSomeone, "sender_address = ? OR instr(recipient_addresses, ?)")
			peopleValues = append(peopleValues, person, " "+person+" ")
		}
		addCondition("conversations.id IN (SELECT conversation_id FROM messages WHERE "+strings.Join(matchesSomeone, " OR ")+")",
			peopleValues...)
	}
	if start, end, isRange := dateRange(filters.Year, filters.Month, now); isRange {
		addCondition("conversations.newest_received_at >= ? AND conversations.newest_received_at < ?", start, end)
	}
	if filters.OnlyUnread {
		addCondition("conversations.unread_count > 0")
	}
	if filters.OnlyWithAttachments {
		addCondition("conversations.has_attachments")
	}
	if isWholeInbox {
		isHolding, err := isSettingOn(runner, "hold_new_senders")
		if err != nil {
			return screen, err
		}
		if isHolding {
			addCondition("NOT (" + fromANewSender(now) + ")")
		}
	}

	fromAndWhere := `FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE ` + strings.Join(conditions, " AND ")
	err := runner.QueryRow("SELECT count(*), coalesce(sum(unread_count > 0), 0) "+fromAndWhere, values...).
		Scan(&screen.ConversationCount, &screen.UnreadConversationCount)
	if err != nil {
		return screen, err
	}

	screen.Rows, err = queryAll(runner, func(rows *sql.Rows) (InboxRow, error) {
		var row InboxRow
		var shownAt int64
		var unreadCount int
		var laterUntil sql.NullInt64
		if err := rows.Scan(&row.ConversationID, &row.SenderNames, &row.MessageCount, &row.Subject, &row.Preview,
			&shownAt, &unreadCount, &row.HasAttachments, &row.AccountColor, &laterUntil, &row.SenderLogo); err != nil {
			return row, err
		}
		if laterUntil.Valid && laterUntil.Int64 > nowInSeconds {
			row.TimeLabel = laterLabel(localTime(laterUntil.Int64, now), now)
		} else {
			row.TimeLabel = shortTimeLabel(shownAt, now)
		}
		row.Subject = shownSubject(row.Subject)
		switch view {
		case InboxViewLater:
			row.DaySectionLabel = "Coming back"
		case InboxViewInbox:
			row.DaySectionLabel = daySectionLabel(shownAt, now)
		case InboxViewArchivedAccount:
			row.DaySectionLabel = strconv.Itoa(localTime(shownAt, now).Year())
		}
		row.IsUnread = unreadCount > 0
		return row, nil
	}, fmt.Sprintf(`SELECT conversations.id, newest.sender_name, message_count, newest.subject, newest.preview,
                conversations.shown_at, unread_count, conversations.has_attachments,
                (SELECT color FROM accounts WHERE accounts.id = conversations.account_id), conversations.later_until,
                %s
         %s
         ORDER BY %s
         LIMIT %d OFFSET %d`, logoOfVerifiedSender, fromAndWhere, order, rowCount, firstRowNumber), values...)
	if err != nil {
		return screen, err
	}
	for index, row := range screen.Rows {
		if row.MessageCount > 1 {
			if screen.Rows[index].SenderNames, err = senderNamesOfConversation(runner, row.ConversationID); err != nil {
				return screen, err
			}
		}
	}
	if isWholeInbox {
		if screen.NewSenders, err = readNewSenders(runner, now); err != nil {
			return screen, err
		}
		if screen.Bundles, err = readBundleCards(runner, now); err != nil {
			return screen, err
		}
	}
	return screen, nil
}

func senderNamesOfConversation(runner sqlRunner, conversationID string) (string, error) {
	names, err := queryStrings(runner, `SELECT CASE WHEN sender_address = accounts.email_address THEN 'Me' ELSE sender_name END AS name
         FROM messages JOIN accounts ON accounts.id = messages.account_id
         WHERE conversation_id = ?1 AND mailbox != 'trash'
         GROUP BY name ORDER BY min(received_at)`, conversationID)
	if err != nil || len(names) == 1 {
		return strings.Join(names, ""), err
	}
	var firstNames []string
	for _, name := range names {
		if words := strings.Fields(name); len(words) > 0 {
			firstNames = append(firstNames, words[0])
		}
	}
	return strings.Join(firstNames, ", "), nil
}

// FilterChoices are the years and people the filter chips offer; the accounts are the sidebar's.
type FilterChoices struct {
	// Years are newest first.
	Years []int `json:"years"`
	// People match the typed name or address, those with most mail first.
	People []FilterPerson `json:"people"`
}

type FilterPerson struct {
	Name         string `json:"name"`
	EmailAddress string `json:"emailAddress"`
}

const mostPeopleToChooseFrom = 8

func readFilterChoices(runner sqlRunner, typedPerson string, now time.Time) (FilterChoices, error) {
	var choices FilterChoices
	// Only years that have mail; a message without a usable date (1970) doesn't count.
	_, utcOffset := now.Zone()
	var err error
	choices.Years, err = queryAll(runner, func(rows *sql.Rows) (int, error) {
		var year int
		return year, rows.Scan(&year)
	}, `SELECT DISTINCT CAST(strftime('%Y', received_at + ?1, 'unixepoch') AS INTEGER) AS year
         FROM messages WHERE received_at > 0 AND mailbox NOT IN ('trash', 'spam')
         ORDER BY year DESC`, utcOffset)
	if err != nil {
		return choices, err
	}
	choices.People, err = queryAll(runner, func(rows *sql.Rows) (FilterPerson, error) {
		var person FilterPerson
		return person, rows.Scan(&person.Name, &person.EmailAddress)
	}, `SELECT sender_name, sender_address FROM messages
         WHERE sender_address != '' AND (sender_name LIKE ?1 OR sender_address LIKE ?1)
         GROUP BY sender_address ORDER BY count(*) DESC LIMIT ?2`, "%"+strings.TrimSpace(typedPerson)+"%", mostPeopleToChooseFrom)
	return choices, err
}

// dateRange is the start and end (Unix seconds) of a year, or of one month in it.
func dateRange(year *int, month *int, now time.Time) (start int64, end int64, isRange bool) {
	if year == nil {
		return 0, 0, false
	}
	first := time.Date(*year, time.January, 1, 0, 0, 0, 0, now.Location())
	afterLast := time.Date(*year+1, time.January, 1, 0, 0, 0, 0, now.Location())
	if month != nil {
		if *month < 1 || *month > 12 {
			return 0, 0, false
		}
		first = time.Date(*year, time.Month(*month), 1, 0, 0, 0, 0, now.Location())
		afterLast = time.Date(*year, time.Month(*month)+1, 1, 0, 0, 0, 0, now.Location())
	}
	return first.Unix(), afterLast.Unix(), true
}

// fullTextSearchQuery: every typed word must appear, as a word or the start of one: "ann quot"
// finds "Anna" and "quote".
func fullTextSearchQuery(searchText string) *string {
	var words []string
	for _, word := range strings.Fields(searchText) {
		if word = strings.ReplaceAll(word, `"`, ""); word != "" {
			words = append(words, `"`+word+`"*`)
		}
	}
	if len(words) == 0 {
		return nil
	}
	query := strings.Join(words, " ")
	return &query
}
