package core

import (
	"testing"
	"time"
)

func TestRemindersAndEventAlertsAreShownOnceWhenDue(t *testing.T) {
	database := newTestDatabase(t)
	at := func(clock string) time.Time { return zoned(t, "2026-12-03T"+clock+":00") }
	must[string](t)(addTodoWithTime(database, "Call mum", at("11:30").Unix(), nil, at("10:00")))
	eventID := must[string](t)(addEvent(database, NewEvent{Title: "Call with Kiko", Day: "2026-12-03", Starts: "15:00"}, at("10:15")))
	mustExec(t, database, "UPDATE events SET alert_minutes_before = 10 WHERE id = ?1", eventID)

	expectEqual(t, len(must[[]DueNotification](t)(takeDueNotifications(database, at("10:15")))), 0)
	expectEqual(t, *must[*int64](t)(nextNotificationAt(database, at("10:15"))), at("11:30").Unix())
	due := must[[]DueNotification](t)(takeDueNotifications(database, at("11:31")))
	expectEqual(t, due[0].Title, "Call mum")
	expectEqual(t, len(must[[]DueNotification](t)(takeDueNotifications(database, at("11:32")))), 0)

	due = must[[]DueNotification](t)(takeDueNotifications(database, at("14:50")))
	expectEqual(t, due[0].Title, "Call with Kiko")
	expectEqual(t, due[0].Body, "Starts at 15:00")
	expectEqual(t, due[0].Opens, "event:"+eventID)
}

func TestNewMailOfTheInboxIsNotifiedButNotBundledMail(t *testing.T) {
	database := newMailStoreDatabase(t)
	justAfter := time.Date(2026, 12, 3, 10, 2, 0, 0, time.UTC)
	anna := saveSortingTestEmail(t, database, "inbox", "From: Anna Ferri <anna@kiko.example>\r\nSubject: Plans for January\r\n")
	mustExec(t, database, "INSERT INTO people_i_wrote_to (email_address) VALUES ('letters@news.example')")
	newsletter := saveSortingTestEmail(t, database, "inbox", newsletterHeaders)
	mustExec(t, database, "UPDATE conversations SET bundle = 'newsletters' WHERE id = ?1", newsletter)
	expectEqual(t, decideAboutSender(database, "anna@kiko.example", "allowed"), error(nil))
	due := must[[]DueNotification](t)(takeDueNotifications(database, justAfter))
	expectEqual(t, len(due), 1)
	expectEqual(t, due[0].Title, "Anna Ferri")
	expectEqual(t, due[0].Opens, "inbox:"+anna)
	expectEqual(t, len(must[[]DueNotification](t)(takeDueNotifications(database, justAfter.Add(time.Minute)))), 0)
	later := time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC)
	saveSortingTestEmail(t, database, "inbox", "From: Anna Ferri <anna@kiko.example>\r\nSubject: Again\r\n")
	expectEqual(t, len(must[[]DueNotification](t)(takeDueNotifications(database, later))), 0)
}

func TestMailBackFromLaterAndDueFollowUpsAreNotified(t *testing.T) {
	database := newMailStoreDatabase(t)
	conversation := saveSortingTestEmail(t, database, "inbox", "From: Anna Ferri <anna@kiko.example>\r\nSubject: Plans\r\n")
	backAt := time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC)
	mustExec(t, database, "UPDATE messages SET later_until = ?2 WHERE conversation_id = ?1", conversation, backAt.Unix())
	before := must[[]DueNotification](t)(takeDueNotifications(database, backAt.Add(-time.Minute)))
	for _, notification := range before {
		if notification.Opens == "conversation:"+conversation && notification.Body != "" && notification.NotificationID == "later:"+conversation {
			t.Fatal("notified before it came back")
		}
	}
	due := must[[]DueNotification](t)(takeDueNotifications(database, backAt.Add(time.Minute)))
	expectEqual(t, len(due), 1)
	expectEqual(t, due[0].Body, "Back from Later · Plans")
}

func TestANewSendersNotificationOpensNewSenders(t *testing.T) {
	database := newMailStoreDatabase(t)
	mustExec(t, database, "INSERT OR REPLACE INTO settings (name, value) VALUES ('hold_new_senders', 'on')")
	saveSortingTestEmail(t, database, "inbox", "From: Nuovo Mittente <Nuovo@Example.org>\r\nSubject: Hello\r\n")
	due := must[[]DueNotification](t)(takeDueNotifications(database, time.Date(2026, 12, 3, 10, 1, 0, 0, time.UTC)))
	expectEqual(t, len(due), 1)
	expectEqual(t, due[0].Opens, "newsender:nuovo@example.org")
}

func TestABundledNewSenderIsStillANewSender(t *testing.T) {
	database := newMailStoreDatabase(t)
	mustExec(t, database, "INSERT OR REPLACE INTO settings (name, value) VALUES ('hold_new_senders', 'on')")
	saveSortingTestEmail(t, database, "inbox", newsletterHeaders)
	now := time.Date(2026, 12, 3, 10, 1, 0, 0, time.UTC)
	senders := must[[]NewSender](t)(readNewSenders(database, now))
	expectEqual(t, len(senders), 1)
	due := must[[]DueNotification](t)(takeDueNotifications(database, now))
	expectEqual(t, len(due), 1)
	expectEqual(t, due[0].Opens, "newsender:letters@news.example")
}

func TestAnAccountWithNotificationsOffBringsNoneForItsMailOrItsToDos(t *testing.T) {
	database := newMailStoreDatabase(t)
	expectEqual(t, setAccountNotifications(database, "account", false), error(nil))
	conversation := saveSortingTestEmail(t, database, "inbox", "From: Anna Ferri <anna@kiko.example>\r\nSubject: Plans\r\n")
	expectEqual(t, decideAboutSender(database, "anna@kiko.example", "allowed"), error(nil))
	var messageID string
	if err := database.QueryRow("SELECT id FROM messages WHERE conversation_id = ?1", conversation).Scan(&messageID); err != nil {
		t.Fatal(err)
	}
	justAfter := time.Date(2026, 12, 3, 10, 2, 0, 0, time.UTC)
	must[string](t)(addTodoWithTime(database, "Answer Anna", justAfter.Unix(), &messageID, justAfter))
	expectEqual(t, len(must[[]DueNotification](t)(takeDueNotifications(database, justAfter))), 0)

	expectEqual(t, setAccountNotifications(database, "account", true), error(nil))
	expectEqual(t, len(must[[]DueNotification](t)(takeDueNotifications(database, justAfter.Add(time.Minute)))), 2)
}
