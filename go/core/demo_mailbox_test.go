package core

import (
	"testing"
)

func TestTheDemoMailboxDrawsTheSameMessagesAsTheRustApp(t *testing.T) {
	random := wyRandom{state: 7}
	var drawn [][5]uint64
	for range 4 {
		drawn = append(drawn, [5]uint64{random.below(2), random.below(12), random.below(16), uint64(random.belowSmall(10)), 20 + random.below(100)})
	}
	expectEqual(t, [4][5]uint64(drawn), [4][5]uint64{{1, 2, 11, 6, 31}, {0, 9, 1, 2, 64}, {1, 0, 15, 0, 69}, {0, 9, 6, 3, 62}})
}

func TestTheDemoMailboxFillsTheInboxAndThePlans(t *testing.T) {
	database := newTestDatabase(t)
	if err := createDemoMailbox(database, t.TempDir(), 300, thursdayMorning(t)); err != nil {
		t.Fatal(err)
	}
	var messages, todos, events, notes int
	database.QueryRow("SELECT count(*) FROM messages").Scan(&messages)
	database.QueryRow("SELECT count(*) FROM todos").Scan(&todos)
	database.QueryRow("SELECT count(*) FROM events").Scan(&events)
	database.QueryRow("SELECT count(*) FROM notes").Scan(&notes)
	expectEqual(t, [4]int{messages, todos, events, notes}, [4]int{300 + 5 + 1 + 2, 17, 8, 2})
}

func TestTheDemoInboxShowsTheSameNewestConversationsAsTheRustApp(t *testing.T) {
	database := newTestDatabase(t)
	now := thursdayMorning(t)
	if err := createDemoMailbox(database, t.TempDir(), 30, now); err != nil {
		t.Fatal(err)
	}
	screen := must[InboxScreen](t)(readInboxScreen(database, InboxFilters{}, 0, 10, now))
	expectEqual(t, screen.ConversationCount, 26)
	type shown struct {
		senderNames, subject, preview, timeLabel string
		messageCount                             int
		isUnread, hasAttachments                 bool
	}
	var newest []shown
	for _, row := range screen.Rows[:4] {
		newest = append(newest, shown{row.SenderNames, row.Subject, row.Preview, row.TimeLabel, row.MessageCount, row.IsUnread, row.HasAttachments})
	}
	expectEqual(t, [4]shown(newest), [4]shown{
		{"Sara Monti", "Quick question about the B2B area", "Hi Lorenzo, Should resellers see the prices with or without VAT? See you soon, Sara", "10:15", 1, true, false},
		{"Anna Ferri", "Plans for January", "Hi Lorenzo, Shall we sit down next week and plan January? See you soon, Anna", "08:40", 1, true, true},
		{"Me, Anna", "Website quote, phase 2", "Thanks! Two questions: does the B2B area include price lists per customer? And can invoices be sent from it? Anna", "07:15", 2, false, false},
		{"Tommaso Gallo", "Invoice for November", "Hi Lorenzo, Attached you will find the invoice for November. See you soon, Tommaso", "06:29", 1, true, false},
	})
}
