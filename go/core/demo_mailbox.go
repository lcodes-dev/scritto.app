package core

// A made-up mailbox, used to try the app without an account and to measure
// it with tens of thousands of messages.

import (
	"database/sql"
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"time"
)

type demoAccount struct {
	id, emailAddress, displayName, colour string
}

var demoAccounts = []demoAccount{
	{"demo-personal", "lorenzo@example.com", "Personal", "#E5484D"},
	{"demo-work", "hello@studio.example", "Studio", "#2F6BFF"},
}

type demoPerson struct {
	name, address string
}

var demoPeople = []demoPerson{
	{"Anna Ferri", "anna@kiko.example"},
	{"Marco Bassi", "marco.b@example.net"},
	{"Sara Monti", "sara.m@example.org"},
	{"Studio Verdi", "studio@verdi.example"},
	{"Elena Costa", "elena@kiko.example"},
	{"Paolo Riva", "paolo@studio.example"},
	{"Giulia Rinaldi", "giulia@rinaldi.example"},
	{"Davide Russo", "d.russo@acme.example"},
	{"Chiara Lodi", "chiara@lodi.example"},
	{"Tommaso Gallo", "tommaso@gallo.example"},
	{"Francesca Neri", "f.neri@example.com"},
	{"Luca Bianchi", "luca@bianchi.example"},
}

// demoNewSenders are people writing for the first time; the person already let the others in.
var demoNewSenders = []string{"Elena Costa", "Luca Bianchi"}

// demoSubjectsAndOpenings are subjects with the first line of their email.
var demoSubjectsAndOpenings = [][2]string{
	{"Website quote, phase 2", "Here is the quote for phase 2, can we move the launch to January?"},
	{"Saturday climbing?", "Weather looks fine, 8:30 at the usual place?"},
	{"Documents for the December tax payment", "I need the supplier invoices by Friday to prepare the payment."},
	{"Dinner on Friday", "Booked a table for four at eight, tell me if you can make it."},
	{"Invoice for November", "Attached you will find the invoice for November."},
	{"Photos from the weekend", "A few good ones from the weekend, you on the last climb!"},
	{"Flights to Lisbon", "Found two good flights for the 14th, which one do you prefer?"},
	{"Draft contract, please check", "Could you have a look at the draft before Monday? Nothing urgent."},
	{"Meeting notes", "Thanks for the call today, here is a short summary of what we decided."},
	{"Can we move our call?", "Something came up on Thursday, would Friday morning work for you?"},
	{"New logo files", "Attached are the new logo files in all the sizes we talked about."},
	{"Quick question about the B2B area", "Should resellers see the prices with or without VAT?"},
	{"Your booking is confirmed", "Your room is booked for two nights. We look forward to seeing you."},
	{"Payout on its way", "Your payout of 1,240.00 EUR is on its way and arrives in 2 days."},
	{"Feedback on the prototype", "I tried the prototype on my phone, a few notes below."},
	{"Plans for January", "Shall we sit down next week and plan January?"},
}

type demoMessage struct {
	accountIndex      int
	person            demoPerson
	subjectAndOpening [2]string
	sentAt            int64
	attachment        string
}

// createDemoMailbox fills a new database with demo accounts and messageCount messages,
// newest first in time from now backwards. Messages older than two days
// are read. Every seventh message is my reply to the message before it.
// createDemoMailbox keeps the range of ids its sample items got, so removing the demo mail removes them.
func createDemoMailbox(database *sql.DB, vaultFolder string, messageCount int, now time.Time) error {
	firstID := newUlid()
	if err := fillDemoMailbox(database, vaultFolder, messageCount, now); err != nil {
		return err
	}
	// Ids start with the moment they were made, so whole moments are kept: from the first to the last.
	if err := saveSettingText(database, "demo_first_id", firstID[:10]); err != nil {
		return err
	}
	return saveSettingText(database, "demo_last_id", newUlid()[:10]+"~")
}

func fillDemoMailbox(database *sql.DB, vaultFolder string, messageCount int, now time.Time) error {
	return inTransaction(database, func(transaction *sql.Tx) error {
		for _, account := range demoAccounts {
			if _, err := transaction.Exec(`INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
	             VALUES (?1, ?2, ?3, 'demo', ?4, unixepoch())`, account.id, account.emailAddress, account.displayName, account.colour); err != nil {
				return err
			}
			if err := addOwnSenderAddress(transaction, account.id); err != nil {
				return err
			}
			if _, err := transaction.Exec("UPDATE sender_addresses SET display_name = 'Lorenzo', signature = 'Lorenzo' WHERE id = ?1", account.id); err != nil {
				return err
			}
		}
		for _, person := range demoPeople {
			if slices.Contains(demoNewSenders, person.name) {
				continue
			}
			if err := decideAboutSender(transaction, person.address, "allowed"); err != nil {
				return err
			}
		}

		save := func(accountID string, mailbox string, rawMessage string, isRead bool) error {
			_, err := saveNewMessage(transaction, vaultFolder, newMessage{accountID: accountID, mailbox: mailbox, rawMessage: []byte(rawMessage), isRead: isRead})
			return err
		}
		messages := randomDemoMessages(messageCount, now)
		twoDaysAgo := now.AddDate(0, 0, -2).Unix()
		for number, message := range messages {
			var repliedMessage *demoMessage
			if number%7 == 5 && number+1 < len(messages) {
				repliedMessage = &messages[number+1]
			}
			mailbox, rawMessage := "inbox", ""
			switch {
			case number == 1:
				rawMessage = pretendBankEmail(message.sentAt)
			case number == 3:
				rawMessage = newsletterEmail(message.sentAt)
			case repliedMessage != nil:
				mailbox, rawMessage = "sent", myDemoReply(number, message, number+1, *repliedMessage)
			default:
				rawMessage = personEmail(number, message)
			}
			accountIndex := message.accountIndex
			if repliedMessage != nil {
				accountIndex = repliedMessage.accountIndex
			}
			if err := save(demoAccounts[accountIndex].id, mailbox, rawMessage, mailbox == "sent" || message.sentAt < twoDaysAgo); err != nil {
				return err
			}
		}
		for _, bundled := range bundledEmails(now.Unix()) {
			if err := save(demoAccounts[0].id, "inbox", bundled.rawMessage, bundled.hoursAgo > 48); err != nil {
				return err
			}
		}
		if err := save(demoAccounts[0].id, "inbox", dinnerInvitationEmail(now), true); err != nil {
			return err
		}
		for _, sent := range websiteQuoteThread(now.Unix()) {
			if err := save(demoAccounts[1].id, sent[0], sent[1], true); err != nil {
				return err
			}
		}
		if err := saveBrandLogo(transaction, "weeklydesk.example", weeklyDeskLogo); err != nil {
			return err
		}
		return addDemoPlans(transaction, now)
	})
}

// addDemoPlans adds to-dos, reminders and two calendars on this computer around now, some made from the newest email.
func addDemoPlans(runner sqlRunner, now time.Time) error {
	var newestEmail string
	if err := runner.QueryRow("SELECT id FROM messages WHERE mailbox = 'inbox' ORDER BY received_at DESC LIMIT 1").Scan(&newestEmail); err != nil {
		return err
	}
	today := dateOf(now)
	day := func(days int) Date { return today.addDays(days) }
	at := func(days int, hour int, minute int) int64 {
		moment := day(days)
		return time.Date(moment.Year, moment.Month, moment.Day, hour, minute, 0, 0, now.Location()).Unix()
	}

	studio, err := addTodoList(runner, "Studio", nil)
	if err != nil {
		return err
	}
	type demoTodo struct {
		title         string
		dueOn         *Date
		fromMessageID *string
		listID        *string
	}
	dayPointer := func(days int) *Date { moment := day(days); return &moment }
	todos := []demoTodo{
		{"Answer Anna about the launch date", dayPointer(0), &newestEmail, nil},
		{"Send the Q3 report", dayPointer(-2), nil, &studio},
		{"Renew the domain", dayPointer(0), nil, &studio},
		{"Send the November invoices to the accountant", dayPointer(1), nil, &studio},
		{"Estimate the B2B area", dayPointer(5), nil, &studio},
		{"Book the Lisbon hotel", nil, nil, nil},
	}
	for _, todo := range todos {
		var dueOn *string
		if todo.dueOn != nil {
			text := todo.dueOn.String()
			dueOn = &text
		}
		if _, err := runner.Exec(`INSERT INTO todos (id, title, due_on, from_message_id, list_id, created_at)
             VALUES (?1, ?2, ?3, ?4, ?5, ?6)`, newUlid(), todo.title, dueOn, todo.fromMessageID, todo.listID, at(-1, 9, 0)); err != nil {
			return err
		}
	}
	var answerAnna string
	if err := runner.QueryRow("SELECT id FROM todos WHERE from_message_id = ?1", newestEmail).Scan(&answerAnna); err != nil {
		return err
	}
	for _, step := range []string{"Ask Paolo about the test window", "Propose a date in January"} {
		if err := addStep(runner, answerAnna, step); err != nil {
			return err
		}
	}
	if _, err := runner.Exec("UPDATE todos SET notes = 'Two weeks of testing before the launch.', remind_at = ?2 WHERE id = ?1",
		answerAnna, at(0, 11, 30)); err != nil {
		return err
	}
	if _, err := addTodoWithTime(runner, "Call mum", at(0, 18, 0), nil, now); err != nil {
		return err
	}
	if _, err := addTodoWithTime(runner, "Water the plants", at(2, 10, 0), nil, now); err != nil {
		return err
	}

	work, err := addCalendarOnThisComputer(runner, "Work", "#2f6bff")
	if err != nil {
		return err
	}
	personal, err := addCalendarOnThisComputer(runner, "Personal", "#16a34a")
	if err != nil {
		return err
	}
	mondayOffset := -mondayZeroOffset(today.weekday())
	type demoEvent struct {
		calendarID    string
		title         string
		startsAt      int64
		minutes       int64
		location      string
		fromMessageID *string
		repeatRule    string
	}
	events := []demoEvent{
		{work, "Call with Kiko", at(0, 15, 0), 45, "Google Meet", &newestEmail, ""},
		{personal, "Lunch with Marco", at(0, 12, 30), 60, "Pescaria", nil, ""},
		{work, "Design review", at(-1, 10, 0), 60, "", nil, ""},
		{work, "Focus: B2B area", at(2, 14, 0), 150, "", nil, ""},
		{personal, "Lunch with parents", at(3, 12, 30), 120, "Monza", nil, ""},
		{personal, "Dentist", at(6, 10, 30), 45, "Via Tortona 12", nil, ""},
		{personal, "Gym", at(mondayOffset, 19, 0), 60, "", nil, "FREQ=WEEKLY;BYDAY=MO,TH"},
	}
	for _, event := range events {
		if _, err := runner.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, time_zone, location, repeat_rule,
                                 from_message_id, alert_minutes_before, updated_at)
             VALUES (?1, ?2, 'demo-' || ?1, ?3, ?4, ?5, ?6, ?7, ?8, ?9, 10, unixepoch())`,
			newUlid(), event.calendarID, event.title, event.startsAt, event.startsAt+event.minutes*60, zoneName(now),
			event.location, event.repeatRule, event.fromMessageID); err != nil {
			return err
		}
	}
	if _, err := runner.Exec(`UPDATE events SET notes = 'Launch date: Anna wants January
B2B price lists per customer
https://meet.google.com/kfr-wqzt-bnd'
         WHERE title = 'Call with Kiko'`); err != nil {
		return err
	}
	if _, err := runner.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, updated_at)
         VALUES ('demo-holiday', ?1, 'demo-holiday', 'Holiday', ?2, ?3, 1, unixepoch())`,
		personal, allDaySeconds(day(5)), allDaySeconds(day(6))); err != nil {
		return err
	}
	if err := addDemoImports(runner, newestEmail, now); err != nil {
		return err
	}
	return addDemoNotes(runner, newestEmail, now)
}

// demoServerAddress marks the demo's connections, which never sync and have no sign-in.
const demoServerAddress = "demo"

// addDemoImports adds open work from GitHub, Linear and Todoist; the launch checklist is linked to the newest email.
// The GitHub and Linear items keep a saved copy of their page, which the demo shows.
func addDemoImports(runner sqlRunner, newestEmail string, now time.Time) error {
	type demoImport struct {
		service, serverAddress, itemAddresses string
		items                                 [][3]string
	}
	imports := []demoImport{
		{"github", demoServerAddress, "https://github.com/studio/kiko-shop/issues", [][3]string{
			{"234", "Review: faster checkout on Safari", "kiko-shop#234"},
			{"231", "Safari: payment page stays blank", "kiko-shop#231"},
			{"228", "Import B2B price lists from CSV", "kiko-shop#228"},
		}},
		{"linear", demoServerAddress, "https://linear.app/studio/issue", [][3]string{
			{"ENG-219", "Launch checklist for January", "ENG-219"},
		}},
		{"todoist", demoServerAddress, "https://app.todoist.com/app/task", [][3]string{
			{"8812", "Pay the gym membership", "Personal"},
		}},
	}
	pages := demoWorkItemPages(now)
	for _, imported := range imports {
		connectionID := newUlid()
		if _, err := runner.Exec(`INSERT INTO connections (id, service, server_address, synced_at, created_at)
             VALUES (?1, ?2, ?3, ?4, ?4)`, connectionID, imported.service, imported.serverAddress, now.Unix()); err != nil {
			return err
		}
		for _, item := range imported.items {
			var fromMessageID *string
			if item[0] == "ENG-219" {
				fromMessageID = &newestEmail
			}
			kind, title, address, dueOn := "issue", item[1], imported.itemAddresses+"/"+item[0], (*string)(nil)
			if imported.service == "github" && strings.HasPrefix(item[1], "Review: ") {
				kind, title = "review requested", "Faster checkout on Safari"
				address = "https://github.com/studio/kiko-shop/pull/" + item[0]
			}
			if imported.service == "todoist" {
				today := dateOf(now).String()
				kind, dueOn = "task", &today
			}
			todoID := newUlid()
			if _, err := runner.Exec(`INSERT INTO todos (id, title, due_on, connection_id, imported_id, imported_address, imported_label,
                                    imported_kind, from_message_id, created_at)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)`,
				todoID, title, dueOn, connectionID, item[0], address, item[2], kind, fromMessageID, now.Unix()); err != nil {
				return err
			}
			if page, found := pages[item[0]]; found {
				page.Address = address
				page.SavedAt = now.Unix() - 120
				if _, err := runner.Exec("INSERT INTO work_item_copies (todo_id, item, saved_at) VALUES (?1, ?2, ?3)",
					todoID, encodeJSON(page), page.SavedAt); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func addDemoNotes(runner sqlRunner, newestEmail string, now time.Time) error {
	type node = map[string]any
	paragraph := func(text string) node {
		return node{"type": "paragraph", "content": []any{node{"type": "text", "text": text}}}
	}
	heading := func(level int, text string) node {
		return node{"type": "heading", "attrs": node{"level": level}, "content": []any{node{"type": "text", "text": text}}}
	}
	bullets := func(items ...string) node {
		var content []any
		for _, item := range items {
			content = append(content, node{"type": "listItem", "content": []any{paragraph(item)}})
		}
		return node{"type": "bulletList", "content": content}
	}
	checklist := func(items ...any) node {
		var content []any
		for index := 0; index < len(items); index += 2 {
			content = append(content, node{"type": "taskItem", "attrs": node{"checked": items[index+1]}, "content": []any{paragraph(items[index].(string))}})
		}
		return node{"type": "taskList", "content": content}
	}
	callWithKiko := node{"type": "doc", "content": []any{
		heading(1, "Call with Kiko"),
		heading(2, "Agenda"),
		bullets("Launch date: Anna wants January", "B2B price lists per customer, imported from their ERP as CSV"),
		node{"type": "blockquote", "content": []any{paragraph("Can we move the launch to January? Our warehouse closes for inventory in December.")}},
		checklist("Ask Paolo about the test window", true, "Send the revised timeline after the call", false),
		heading(2, "Decisions"),
		paragraph("TODO: confirm the new launch date to Anna in writing"),
	}}
	noteID, err := startNote(runner, &newestEmail, "", now)
	if err != nil {
		return err
	}
	if err := saveNote(runner, noteID, encodeJSON(callWithKiko), now); err != nil {
		return err
	}
	lisbon := node{"type": "doc", "content": []any{
		heading(1, "Lisbon in May"),
		paragraph("Flights from Bergamo, 9 May. Areas: Principe Real or Alfama."),
		checklist("Compare two hotels", false),
	}}
	if noteID, err = startNote(runner, nil, "", now); err != nil {
		return err
	}
	return saveNote(runner, noteID, encodeJSON(lisbon), now)
}

// wyRandom is the same generator as the Rust fastrand crate, so the demo mailbox
// has the same messages in both.
type wyRandom struct{ state uint64 }

func (random *wyRandom) next() uint64 {
	random.state += 0x2d358dccaa6c78a5
	high, low := bits.Mul64(random.state, random.state^0x8bb84b93962eacc9)
	return low ^ high
}

// below is a number from 0 up to, not including, limit.
func (random *wyRandom) below(limit uint64) uint64 {
	value := random.next()
	high, low := bits.Mul64(value, limit)
	if low < limit {
		threshold := -limit % limit
		for low < threshold {
			value = random.next()
			high, low = bits.Mul64(value, limit)
		}
	}
	return high
}

// belowSmall is fastrand's draw for 8 to 32-bit numbers.
func (random *wyRandom) belowSmall(limit uint32) uint32 {
	value := uint32(random.next())
	product := uint64(value) * uint64(limit)
	if uint32(product) < limit {
		threshold := -limit % limit
		for uint32(product) < threshold {
			value = uint32(random.next())
			product = uint64(value) * uint64(limit)
		}
	}
	return uint32(product >> 32)
}

func randomDemoMessages(messageCount int, now time.Time) []demoMessage {
	random := wyRandom{state: 7}
	sentAt := now.Unix()
	messages := make([]demoMessage, 0, messageCount)
	for number := range messageCount {
		message := demoMessage{
			accountIndex:      int(random.below(uint64(len(demoAccounts)))),
			person:            demoPeople[random.below(uint64(len(demoPeople)))],
			subjectAndOpening: demoSubjectsAndOpenings[random.below(uint64(len(demoSubjectsAndOpenings)))],
			sentAt:            sentAt,
		}
		if random.belowSmall(10) == 0 {
			message.attachment = "notes.pdf"
		}
		messages = append(messages, message)
		// Recent mail is dense, older mail thins out: about 10 a day at first.
		gapInMinutes := 20 + int64(random.below(100)) + int64(number/200)
		sentAt -= gapInMinutes * 60
	}
	return messages
}

func mailDate(sentAt int64) string {
	return time.Unix(sentAt, 0).UTC().Format("Mon, 02 Jan 2006 15:04:05 +0000")
}

func demoMessageIDHeader(number int) string {
	return fmt.Sprintf("<demo-%d@scritto.example>", number)
}

func firstNameOf(name string) string {
	first, _, _ := strings.Cut(name, " ")
	return first
}

func personEmail(number int, message demoMessage) string {
	person := message.person
	body := "Hi Lorenzo,\r\n\r\n" + message.subjectAndOpening[1] + "\r\n\r\nSee you soon,\r\n" + firstNameOf(person.name) + "\r\n"
	headers := fmt.Sprintf("From: %s <%s>\r\nTo: Lorenzo <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: %s\r\nMIME-Version: 1.0\r\n",
		person.name, person.address, demoAccounts[message.accountIndex].emailAddress, message.subjectAndOpening[0],
		mailDate(message.sentAt), demoMessageIDHeader(number))
	if message.attachment == "" {
		return headers + "Content-Type: text/plain; charset=utf-8\r\n\r\n" + body
	}
	return headers + "Content-Type: multipart/mixed; boundary=\"part\"\r\n\r\n" +
		"--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n" +
		"--part\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"" + message.attachment + "\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQKJcfsj6IK\r\n--part--\r\n"
}

func myDemoReply(number int, message demoMessage, repliedNumber int, repliedMessage demoMessage) string {
	person := repliedMessage.person
	return fmt.Sprintf("From: Lorenzo <%s>\r\nTo: %s <%s>\r\nSubject: Re: %s\r\nDate: %s\r\nMessage-ID: %s\r\n"+
		"In-Reply-To: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+
		"Hi %s,\r\n\r\nSounds good, thank you!\r\n\r\nLorenzo\r\n\r\n> %s\r\n",
		demoAccounts[repliedMessage.accountIndex].emailAddress, person.name, person.address, repliedMessage.subjectAndOpening[0],
		mailDate(message.sentAt), demoMessageIDHeader(number), demoMessageIDHeader(repliedNumber), firstNameOf(person.name),
		repliedMessage.subjectAndOpening[1])
}

func newsletterEmail(sentAt int64) string {
	return "From: The Weekly Desk <letters@weeklydesk.example>\r\nTo: lorenzo@example.com\r\n" +
		"Message-ID: <weekly-desk-112@weeklydesk.example>\r\n" +
		"Authentication-Results: mx.example.com; dkim=pass; spf=pass; dmarc=pass header.from=weeklydesk.example\r\n" +
		"Subject: Issue 112: working offline, on purpose\r\nDate: " + mailDate(sentAt) + "\r\nMIME-Version: 1.0\r\n" +
		"List-Unsubscribe: <https://weeklydesk.example/unsubscribe>\r\n" +
		"Content-Type: multipart/alternative; boundary=\"alt\"\r\n\r\n" +
		"--alt\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		"This week: why more people keep their mail on their own computer.\r\n" +
		"--alt\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + newsletterHTML + "\r\n--alt--\r\n"
}

// websiteQuoteThread is my quote to Anna and her answer, which waits for mine.
func websiteQuoteThread(now int64) [][2]string {
	quote := "From: Lorenzo <" + demoAccounts[1].emailAddress + ">\r\nTo: Anna Ferri <anna@kiko.example>\r\nSubject: Website quote, phase 2\r\n" +
		"Date: " + mailDate(now-40*3600) + "\r\nMessage-ID: <quote-phase-2@studio.example>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Hi Anna,\r\n\r\nattached the quote for phase 2: catalogue, search and the B2B area. Timeline is 6 weeks.\r\n\r\nLorenzo\r\n"
	answer := "From: Anna Ferri <anna@kiko.example>\r\nTo: Lorenzo <" + demoAccounts[1].emailAddress + ">\r\nSubject: Re: Website quote, phase 2\r\n" +
		"Date: " + mailDate(now-3*3600) + "\r\nMessage-ID: <quote-phase-2-answer@kiko.example>\r\n" +
		"In-Reply-To: <quote-phase-2@studio.example>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Thanks! Two questions: does the B2B area include price lists per customer? And can invoices be sent from it?\r\n\r\nAnna\r\n"
	return [][2]string{{"sent", quote}, {"inbox", answer}}
}

// dinnerInvitationEmail is Sara's invitation to dinner tomorrow at 20:00, sent yesterday.
func dinnerInvitationEmail(now time.Time) string {
	tomorrow := dateOf(now).addDays(1)
	dinner := time.Date(tomorrow.Year, tomorrow.Month, tomorrow.Day, 20, 0, 0, 0, now.Location())
	icalTime := func(moment time.Time) string { return moment.UTC().Format("20060102T150405Z") }
	return "From: Sara Monti <sara.m@example.org>\r\nTo: lorenzo@example.com\r\n" +
		"Message-ID: <dinner-isola@example.org>\r\n" +
		"Subject: Dinner in Isola\r\nDate: " + mailDate(now.Unix()-20*3600) + "\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"mixed\"\r\n\r\n" +
		"--mixed\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Booked the place in Isola for four. Tell me if Marco comes.\r\n" +
		"--mixed\r\nContent-Type: text/calendar; charset=utf-8; method=REQUEST\r\n\r\n" +
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\n" +
		"UID:dinner-isola@example.org\r\nSEQUENCE:0\r\nSUMMARY:Dinner in Isola\r\nLOCATION:Via Borsieri\r\n" +
		"ORGANIZER;CN=Sara Monti:mailto:sara.m@example.org\r\n" +
		"ATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE;CN=Lorenzo:mailto:lorenzo@example.com\r\n" +
		"DTSTART:" + icalTime(dinner) + "\r\nDTEND:" + icalTime(dinner.Add(2*time.Hour)) + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n" +
		"--mixed--\r\n"
}

type bundledEmail struct {
	hoursAgo   int64
	rawMessage string
}

// bundledEmails are newsletters and notifications for the bundles, with how many hours ago they came.
func bundledEmails(now int64) []bundledEmail {
	type email struct {
		hoursAgo                     int64
		from, headers, subject, body string
	}
	emails := []email{
		{1, "Studio CI <builds@ci.example>", "Auto-Submitted: auto-generated\r\n", "Build passed: scritto main", "All 184 checks passed in 6 minutes."},
		{5, "Stripe <notifications@stripe.example>", "", "Your payout of €1,240.00 is on the way", "It should reach your bank account by Monday."},
		{20, "Figma <news@figma.example>", "List-Unsubscribe: <https://figma.example/unsubscribe/42>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n",
			"What's new in December", "Variables in prototypes, faster files and a new plugin API."},
		{30, "Linear <changelog@linear.example>", "List-Unsubscribe: <mailto:leave@linear.example?subject=unsubscribe>\r\n",
			"Changelog: triage rules", "Route new issues to the right team automatically."},
		{70, "GitHub <notifications@github.example>", "", "[scritto] A new comment on issue 12", "Kiko: I can reproduce it on Hyprland too."},
	}
	var bundled []bundledEmail
	for number, email := range emails {
		rawMessage := fmt.Sprintf("From: %s\r\nTo: lorenzo@example.com\r\nMessage-ID: <bundled-%d@scritto.example>\r\n"+
			"%sSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n"+
			"Content-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
			email.from, number, email.headers, email.subject, mailDate(now-email.hoursAgo*3600), email.body)
		bundled = append(bundled, bundledEmail{hoursAgo: email.hoursAgo, rawMessage: rawMessage})
	}
	return bundled
}

// pretendBankEmail pretends to come from PayPal, to show the phishing hints.
func pretendBankEmail(sentAt int64) string {
	return "From: PayPal <service@paypal-accounts.example>\r\nTo: lorenzo@example.com\r\n" +
		"Reply-To: help@account-review.example\r\n" +
		"Authentication-Results: mx.example.com; dkim=fail; spf=softfail; dmarc=fail header.from=paypal-accounts.example\r\n" +
		"Message-ID: <review-0042@paypal-accounts.example>\r\n" +
		"Subject: Your account is on hold\r\nDate: " + mailDate(sentAt) + "\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"We noticed unusual activity. Confirm your details within 24 hours to keep your account.\r\n"
}

const weeklyDeskLogo = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCA2NCA2NCI+PHJlY3Qgd2lkdGg9IjY0IiBoZWlnaHQ9IjY0IiByeD0iMzIiIGZpbGw9IiMxZjNhMmUiLz48cGF0aCBkPSJNMTQgMjBsNiAyNCA2LTE2IDYgMTYgNi0yNCIgZmlsbD0ibm9uZSIgc3Ryb2tlPSIjZjVlNmMwIiBzdHJva2Utd2lkdGg9IjUiIHN0cm9rZS1saW5lam9pbj0icm91bmQiLz48Y2lyY2xlIGN4PSI0OSIgY3k9IjQ0IiByPSI0IiBmaWxsPSIjZjVlNmMwIi8+PC9zdmc+"

const newsletterHTML = `<html><head><style>
.issue { font-family: Georgia, serif; color: #1d1d1f; }
.button { background: #2f6bff; color: #ffffff; padding: 10px 18px; border-radius: 6px; text-decoration: none; }
@media (max-width: 600px) { .column { display: block; width: 100% !important; } }
</style></head><body>
<table width="100%" cellpadding="0" cellspacing="0" bgcolor="#f4f1ea"><tr><td align="center">
<table class="issue" width="600" cellpadding="24" cellspacing="0" bgcolor="#ffffff">
<tr><td><img src="https://weeklydesk.example/112/cover.jpg" width="552" alt="A desk by a window">
<h1 style="margin:0">The Weekly Desk</h1><p style="color:#6e6e73">Issue 112 &middot; working offline, on purpose</p></td></tr>
<tr><td><h2>Mail that stays with you</h2>
<p>More people keep a full copy of their mail on their own computer. Search is instant, nothing is lost when a provider deletes old messages, and a train without signal is no longer a problem.</p>
<p><a class="button" href="https://weeklydesk.example/112">Read the issue</a></p></td></tr>
<tr><td><table width="100%"><tr>
<td class="column" width="50%" valign="top"><h3>Three habits</h3><p>Archive what is done, keep the inbox for what still needs you, and read newsletters in one sitting.</p></td>
<td class="column" width="50%" valign="top"><h3>One tool</h3><p>A calm daily page that gathers replies, to-dos and new senders in one place.</p></td>
</tr></table></td></tr>
<tr><td style="font-size:12px;color:#6e6e73">You get this because you subscribed. <a href="https://weeklydesk.example/unsubscribe">Unsubscribe</a></td></tr>
</table></td></tr></table></body></html>`

// demoWorkItemPages are the saved pages of the demo's GitHub and Linear items, by their id.
func demoWorkItemPages(now time.Time) map[string]*WorkItem {
	at := func(daysAgo int, hour int, minute int) int64 {
		day := now.AddDate(0, 0, -daysAgo)
		return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, now.Location()).Unix()
	}
	return map[string]*WorkItem{
		"234": {Heading: "kiko-shop#234", Label: "kiko-shop#234", Title: "Faster checkout on Safari", IsOpen: true, CanClose: true,
			Facts: []WorkItemFact{{Icon: "dot", Text: "Open", Tone: "good"}, {Icon: "eye", Text: "Review requested from you"},
				{Icon: "done", Text: "Checks passed"}, {Icon: "branch", Text: "Marco Bassi wants to merge 3 commits into main"}},
			Entries: []WorkItemEntry{
				{Author: "Marco Bassi", Verb: "opened this pull request", At: at(3, 10, 12),
					Body: "Moves the payment iframe out of the shadow root so Safari draws it. Fixes #231. Tested on Safari 18 and iOS."},
				{Author: "Elena Costa", Verb: "commented", At: at(3, 16, 40), Body: "Works for me on the staging site."},
				{Author: "Tommaso Gallo", Verb: "reviewed", Review: "Approved", ReviewTone: "good", At: at(0, 9, 5), Body: "Looks good, one nit on the CSS, see the code."},
			},
			Changes: &PullRequestChanges{Files: 4, Added: 120, Removed: 38, CodeComments: 2, Address: "https://github.com/studio/kiko-shop/pull/234/files"},
			Merge: &MergeChoice{Question: "Merge kiko-shop#234 into main?", Branch: "marco/safari-checkout", Commits: 3,
				Summary: "Checks passed · Approved by Tommaso Gallo.", Methods: []string{"merge", "squash", "rebase"}, CanDeleteBranch: true}},
		"231": {Heading: "kiko-shop#231", Label: "kiko-shop#231", Title: "Safari: payment page stays blank", IsOpen: true, CanClose: true,
			Facts:   []WorkItemFact{{Icon: "dot", Text: "Open", Tone: "good"}, {Icon: "person", Text: "Assigned to you"}, {Icon: "tag", Text: "bug"}},
			Entries: []WorkItemEntry{{Author: "You", Verb: "opened this issue", At: at(4, 17, 48)}}},
		"228": {Heading: "kiko-shop#228", Label: "kiko-shop#228", Title: "Import B2B price lists from CSV", IsOpen: true, CanClose: true,
			Facts: []WorkItemFact{{Icon: "dot", Text: "Open", Tone: "good"}, {Icon: "person", Text: "Assigned to you"}, {Icon: "tag", Text: "feature"}},
			Entries: []WorkItemEntry{{Author: "Sara Monti", Verb: "opened this issue", At: at(6, 11, 20),
				Body: "Resellers send their price lists from their ERP as CSV. One file per customer, columns for SKU, price and VAT."}}},
		"ENG-219": {Heading: "ENG-219 · Studio team", Label: "ENG-219", Title: "Launch checklist for January", IsOpen: true, CanComplete: true,
			Facts: []WorkItemFact{{Icon: "dot", Text: "In progress", Tone: "warn"}, {Icon: "priority", Text: "High priority"}},
			Entries: []WorkItemEntry{
				{Author: "Sara Monti", Verb: "created this issue", At: at(4, 9, 30),
					Body: "Everything that has to be ready before the January launch: price lists, VAT for resellers, the Safari fix, the newsletter."},
				{Author: "Marco Bassi", Verb: "commented", At: at(3, 15, 20), Body: "Safari fix is in review, kiko-shop#234."},
			}},
	}
}
