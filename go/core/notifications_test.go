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
