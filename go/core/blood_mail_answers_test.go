package core

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
	"scritto/mailmessage"
)

// What saving, sorting and answering made-up emails gives, for the tests of the Blood port.

var senderHeaders = []string{
	"Anna Ferri <anna@example.com>", "\"Rossi, Marco\" <Marco@Example.com>", "GitHub <notifications@github.com>", "no-reply@shop.example",
	"Shop <news@mail.shop.example>", "LinkedIn <messages-noreply@linkedin.com>", "The Weekly Desk <letters@news.example>",
	"Bank <noreply+alerts@bank.example>", "PayPal Support <help@paypa1.com>", "\"info@bank.example\" <x@evil.example>", "=?utf-8?q?Andr=C3=A9?= <andre@example.fr>", "Undisclosed", "",
}

var sortingHeaders = []string{
	"", "", "", "List-Unsubscribe: <https://news.example/u>\r\n", "List-Id: Team <team.example.com>\r\n", "Precedence: bulk\r\n", "Auto-Submitted: auto-generated\r\n",
	"List-Unsubscribe: <mailto:u@news.example>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n", "X-Spam-Flag: YES\r\n", "X-Spam-Status: Yes, score=8\r\n",
	"Authentication-Results: mx.example; dkim=pass; dmarc=pass header.from=example.com\r\n",
	"Authentication-Results: mx.example; dmarc=fail (p=REJECT sp=REJECT dis=NONE) header.from=bank.example\r\n",
	"Authentication-Results: mx.example; dmarc=fail (p=QUARANTINE) header.from=bank.example\r\n", "Feedback-ID: 12:shop\r\n",
}

var bodyLines = []string{
	"Hello Marco,", "See you &amp; Anna at 5 &lt;sharp&gt;", "> an old line", "  > another", "", "", "\u200b\u200c\u034f \u00ad\u2007padding\u2007", "Straße café 日本語 😀",
	"On Thu, 3 Dec 2026 at 09:00, Anna Ferri <anna@example.com> wrote:", "Il giorno gio 3 dic 2026 Anna ha scritto:", "Le 3 décembre 2026, Anna a écrit :",
	"-----Original Message-----", "---- Messaggio originale ----", "Only then we go on: not a quote", "https://example.com/a?b=1&copy=2",
	strings.Repeat("A long line that goes on. ", 20), "a\tb\u00a0c", "\u0301accent", "Am Montag schrieb:", "Best,\nAnna",
}

func (answers *answersIn) text() string {
	var lines []string
	for range answers.random.IntN(8) {
		lines = append(lines, pick(answers.random, bodyLines...))
	}
	return strings.Join(lines, pick(answers.random, "\n", "\r\n"))
}

func (answers *answersIn) email(number int) string {
	random := answers.random
	var raw strings.Builder
	fmt.Fprintf(&raw, "From: %s\r\nTo: %s\r\n", pick(random, senderHeaders...), pick(random, "me@example.com", "Me <me@example.com>, \"Ferri; Anna\" <anna@example.com>", "team@example.com, Marco <marco@example.net>", ""))
	raw.WriteString(pick(random, "", "", "Cc: work@example.com, Luca <luca@example.net>\r\n", "Reply-To: Desk <desk@news.example>\r\n", "Bcc: hidden@example.org\r\n"))
	raw.WriteString(pick(random, "", "Subject: \r\n", "Subject: Re: Plans\r\n", "Subject:   R: I: Dinner \r\n", "Subject: =?utf-8?b?Q2Fmw6k=?= tomorrow\r\n", "Subject: Fwd: AW: Invoice 12\r\n"))
	fmt.Fprintf(&raw, "Message-ID: <%d@x>\r\nDate: Thu, %02d Dec 2026 09:%02d:00 +0100\r\n", number, 1+random.IntN(9), random.IntN(60))
	if random.IntN(3) == 0 {
		fmt.Fprintf(&raw, "In-Reply-To: <%d@x>\r\n", random.IntN(160))
	}
	if random.IntN(5) == 0 {
		fmt.Fprintf(&raw, "References: <%d@x> <%d@x>\r\n", random.IntN(160), random.IntN(160))
	}
	raw.WriteString(pick(random, sortingHeaders...))
	text := answers.text()
	picture := pick(random, "", "<img src=\"https://shop.example/a.png\">", "<img src='cid:logo'>", "<td background=\"http://shop.example/b.png\">", "<img\nsrc=https://shop.example/c.gif width=1>", "<div style=\"background:url(https://shop.example/d.png)\">x</div>")
	switch random.IntN(3) {
	case 0:
		raw.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n" + text)
	case 1:
		raw.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n<p>" + text + "</p>" + picture)
	default:
		raw.WriteString("Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text +
			"\r\n--b\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + picture + pick(random, "",
			"\r\n--b\r\nContent-Type: text/calendar; method=REQUEST\r\n\r\n"+strings.ReplaceAll(sampleMeeting, "\n", "\r\n"),
			"\r\n--b\r\nContent-Type: application/pdf; name=\"a/b: plan.pdf\"\r\nContent-Disposition: attachment\r\n\r\npdf",
			"\r\n--b\r\nContent-Type: image/png\r\nContent-ID: <logo>\r\nContent-Disposition: inline; filename=logo.png\r\n\r\npng") + "\r\n--b--\r\n")
	}
	return raw.String()
}

const sampleMeeting = `BEGIN:VCALENDAR
METHOD:REQUEST
BEGIN:VEVENT
UID:review@example.com
SUMMARY:Review
LOCATION:Room 2
DTSTART:20261210T140000Z
DTEND:20261210T150000Z
ORGANIZER:mailto:anna@example.com
ATTENDEE;RSVP=TRUE:mailto:me@example.com
END:VEVENT
END:VCALENDAR`

// changesToSavedMail are run after some emails, as ?newest is the last one saved.
var changesToSavedMail = []string{
	"INSERT INTO linked_passages (id, message_id, passage, kind, item_id, created_at) SELECT 'p' || rowid, id, 'Hello', 'todo', 'todo', rowid FROM messages ORDER BY rowid DESC LIMIT 1",
	"INSERT OR IGNORE INTO unsubscribed_senders (sender_address, unsubscribed_at) SELECT lower(sender_address), 0 FROM messages ORDER BY rowid DESC LIMIT 1",
	"INSERT OR IGNORE INTO senders_with_images_allowed (sender_address) SELECT sender_address FROM messages ORDER BY rowid DESC LIMIT 1",
	"INSERT OR IGNORE INTO brand_logos (domain, logo_data_address) VALUES ('example.com', 'data:image/png;base64,x')",
	"INSERT OR IGNORE INTO sender_decisions (sender_or_domain, decision) VALUES ('help@paypa1.com', 'allowed')",
	"INSERT OR IGNORE INTO drafts (id, sender_address_id, replying_to_message_id, suggested_text, suggested_by, updated_at) SELECT 's' || rowid, 'me', id, 'Sure!', 'Claude Code', rowid FROM messages ORDER BY rowid DESC LIMIT 1",
	"INSERT OR IGNORE INTO drafts (id, sender_address_id, replying_to_message_id, to_addresses, body, below, send_problem, updated_at) SELECT 'o' || rowid, 'me', id, 'anna@example.com', 'Yes,\nI will come\n\nMe', '\n\nMe', 'No connection', 1796289000 FROM messages ORDER BY rowid DESC LIMIT 1",
	"INSERT OR IGNORE INTO events (id, calendar_id, uid, title, starts_at, ends_at, updated_at) SELECT 'event', min(id), 'review@example.com', 'Review', 1796911200, 1796914800, 0 FROM calendars",
}

// Each email is saved in the same mailbox, so the answers also depend on the ones before.
func TestBloodAnswersMailStore(t *testing.T) {
	database, vault, now := newTestDatabase(t), t.TempDir(), thursdayMorning(t)
	mustExec(t, database, `INSERT INTO accounts (id, email_address, display_name, provider, color, created_at) VALUES ('me', 'me@example.com', 'Me', 'imap', '', 0)`)
	mustExec(t, database, `INSERT INTO sender_addresses (id, account_id, email_address, display_name, signature)
		VALUES ('me', 'me', 'me@example.com', 'Me', 'Me, Milan'), ('work', 'me', 'work@example.com', '', '')`)
	mustExec(t, database, "INSERT INTO todos (id, title, created_at) VALUES ('todo', 'Call Anna', 0)")
	mustExec(t, database, `INSERT INTO rules (id, field, contains, action, created_at) VALUES ('1', 'subject', 'invoice', 'mark_as_read', 1), ('2', 'sender', 'linkedin', 'archive', 2)`)
	answers := newAnswers(30)
	savedMessages := newSavedMessageFiles(vault)
	for number := range 160 {
		mailbox, raw := pick(answers.random, "inbox", "inbox", "inbox", "sent", "archive"), answers.email(number)
		messageID := must[string](t)(saveNewMessage(database, vault, newMessage{accountID: "me", mailbox: mailbox, rawMessage: []byte(raw)}))
		var saved [15]string
		var places []any
		for index := range saved {
			places = append(places, &saved[index])
		}
		if err := database.QueryRow(`SELECT mailbox, is_read, sender_name, sender_address, recipients, recipient_addresses, subject, preview, received_at,
				messages.has_attachments, messages.has_remote_images, coalesce(bundle_guess, '-'), sender_is_verified, coalesce(bundle, '-'), message_count
			FROM messages JOIN conversations ON conversations.id = conversation_id WHERE messages.id = ?1`, messageID).Scan(places...); err != nil {
			t.Fatal(err)
		}
		answer := make([]any, 0, 30)
		for _, value := range saved {
			answer = append(answer, value)
		}
		for _, draft := range []NewDraft{{Type: "reply", MessageID: messageID, ToEveryone: answers.random.IntN(2) == 0}, {Type: "forward", MessageID: messageID}} {
			screen := must[*DraftScreen](t)(readDraftScreen(database, must[string](t)(startDraft(database, vault, draft, now))))
			attachments := ""
			for _, attachment := range screen.Attachments {
				attachments += attachment.FileName + " " + attachment.SizeLabel + "\n"
			}
			answer = append(answer, screen.SenderAddressID, screen.To, screen.Cc, screen.Subject, screen.Body, screen.Below, attachments)
			if draft.Type == "reply" {
				answers.add([]string{mailbox, raw, fmt.Sprint(draft.ToEveryone)})
			}
		}
		change := ""
		if answers.random.IntN(3) == 0 {
			change = pick(answers.random, changesToSavedMail...)
			mustExec(t, database, change)
		}
		answer = append(answer, conversationText(t, database, savedMessages, messageID, now))
		saving := &answers.cases[len(answers.cases)-1]
		saving.Ask, saving.Answer = append(saving.Ask, change), textsOf(answer)
	}
	bloodanswers.Check(t, "core/mail_store", answers.cases)
}

// conversationText is the message's conversation as the app shows it, with ids that are the same each time.
func conversationText(t *testing.T, database *sql.DB, savedMessages *savedMessageFiles, messageID string, now time.Time) string {
	conversationID := must[[]string](t)(queryStrings(database, "SELECT conversation_id FROM messages WHERE id = ?1", messageID))[0]
	text := screenText(t, must[*ConversationScreen](t)(readConversationScreen(database, savedMessages, conversationID, &messageID, now)))
	ids := must[[]string](t)(queryStrings(database, "SELECT id FROM messages WHERE conversation_id = ?1 UNION ALL SELECT id FROM invitations", conversationID))
	for _, id := range append(ids, conversationID) {
		text = strings.ReplaceAll(text, id, "id")
	}
	return text
}

func textsOf(values []any) []string {
	var texts []string
	for _, value := range values {
		texts = append(texts, fmt.Sprint(value))
	}
	return texts
}

func TestBloodAnswersMailTexts(t *testing.T) {
	answers := newAnswers(31)
	random := answers.random
	for range 200 {
		text := answers.text()
		answers.add([]string{"before quote", text}, beforeQuotedMail(text))
		answers.add([]string{"preview", text}, previewOf(text))
	}
	people := []string{"anna@example.com", "Anna Ferri <anna@example.com>", "\"Ferri, Anna\" <anna@example.com>", "Ferri, Anna <anna@example.com>", "anna", "anna@", "@example.com", "",
		"André <andre@example.fr>", "Team: a@example.com, b@example.com;", "a b@example.com", "<x@example.com>", "a@example.com (Anna)", "a.@example.com", "a@localhost", "a@exa mple.com", "Dr. Who <who@example.com>"}
	for range 300 {
		var typed []string
		for range 1 + random.IntN(3) {
			typed = append(typed, pick(random, people...))
		}
		text := strings.Join(typed, pick(random, ", ", ",", " , "))
		found, err := peopleToSendTo(text)
		problem := ""
		if err != nil {
			problem, found = err.Error(), nil
		}
		answers.add([]string{"people", text}, problem, addressList(found))
	}
	for _, name := range []string{"a.pdf", "a/b.pdf", "../../etc/passwd", "", ".", "..", ".hidden", "a:b\\c.txt", " spaced .txt ", "a\x00b\n.txt", strings.Repeat("é", 300) + ".pdf", "CON", "a.tar.gz", "\u202egpj.exe", "/", "日本語.png"} {
		answers.add([]string{"file name", name}, safeFileName(name), numberedName(safeFileName(name), 2))
	}
	for _, bytes := range []int64{0, 1, 999, 1000, 1023, 1024, 1500, 99_999, 999_499, 999_500, 1_000_000, 1_048_576, 15_728_640, 2_000_000_000} {
		answers.add([]string{"size", fmt.Sprint(bytes)}, sizeLabel(bytes))
	}
	for _, link := range []string{"mailto:anna@example.com", "mailto:?subject=Hi%20you&body=a%0D%0Ab", "MAILTO:a@example.com,b@example.com?cc=c@example.com&cc=d@example.com", "mailto:a%2Cb@example.com?subject=a+b", "mailto:a@example.com?subject=100%", "mailto:a@example.com?attach=/etc/passwd&bcc=x@example.com", "https://example.com", "mailto:"} {
		database := newTestDatabase(t)
		mustExec(t, database, `INSERT INTO accounts (id, email_address, display_name, provider, color, created_at) VALUES ('me', 'me@example.com', 'Me', 'imap', '', 0)`)
		mustExec(t, database, `INSERT INTO sender_addresses (id, account_id, email_address, display_name) VALUES ('me', 'me', 'me@example.com', 'Me')`)
		draftID, err := startDraft(database, "", NewDraft{Type: "mailto", Link: link}, thursdayMorning(t))
		if err != nil {
			answers.add([]string{"mailto", link}, "problem")
			continue
		}
		screen := must[*DraftScreen](t)(readDraftScreen(database, draftID))
		answers.add([]string{"mailto", link}, screen.To, screen.Cc, screen.Bcc, screen.Subject, screen.Body)
	}
	for _, asked := range [][2]string{{"Ti mando la lettera", "lettera"}, {"Conferma presenza", "confer pres"}, {"La città è bella", "citta"}, {"La citta e bella", "CITTÀ"}, {"lettera", "ettera"}, {"", ""}, {"x", "-"},
		{"Ordine n.4521/b", "4521 b"}, {"l'altro", "altro"}, {"СЧЁТ за май", "счёт"}, {"日本語 x²", "日 x²"}, {"a\u00a0b_c", "b c"}, {"Straße ÆON", "strasse aeon"}, {"cafe\u0301 noir", "café"}, {"Ⅷ ½", "Ⅷ"}} {
		answers.add([]string{"every word", asked[0], asked[1]}, HasEveryWord(asked[0], asked[1]))
	}
	addWarningsAndLinks(answers)
	bloodanswers.Check(t, "core/mail_texts", answers.cases)
}

// Dates as people type them, made of the words the filter field knows, in any order.
func TestBloodAnswersFilterDates(t *testing.T) {
	answers := newAnswers(32)
	random := answers.random
	words := []string{"last", "this", "next", "week", "month", "year", "scorsa", "settimana", "mese", "anno", "quest'anno", "il", "la", "l'altro", "ieri", "yesterday", "today", "avant-hier", "monday", "lunedì", "ven", "friday",
		"scorso", "3", "days", "ago", "fa", "giorni", "vor", "2", "Wochen", "il", "y", "a", "jours", "hace", "un", "mes", "dic", "dec", "décembre", "Dezember", "1st", "1er", "31", "of", "di", "2024", "2017", "march", "marzo", "mar", "m", "ju", "giu",
		"sett", "set", "29", "feb", "30.", "12/25", "1/12", "1.12.2026", "01-12-26", "2026-12-01", "12/2025", "2026-11", "31/2", "2/3/99", "5/5/2", "99", "prossimo", "prossima", "que", "viene", "letzte", "Woche", "mois", "dernier", "w", "ten", "years"}
	for index := range 2500 {
		zone := answers.zone(t)
		now := time.Unix(answers.moment(), 0).In(zone)
		typed := pick(random, words...)
		if index >= len(words) {
			for range random.IntN(4) {
				typed += pick(random, " ", " ", " ", ", ") + pick(random, words...)
			}
		} else {
			typed = words[index]
		}
		date, found := ReadFilterDate(typed, now)
		if !found {
			if random.IntN(4) == 0 {
				answers.add([]string{zone.String(), fmt.Sprint(now.Unix()), typed}, "nothing")
			}
			continue
		}
		answers.add([]string{zone.String(), fmt.Sprint(now.Unix()), typed}, date.First, date.AfterLast, date.Label, date.IsPeriod)
	}
	bloodanswers.Check(t, "core/filter_dates", answers.cases)
}

func TestBloodAnswersMailLists(t *testing.T) {
	database := sampleMailbox(t)
	start := thursdayMorning(t)
	answers := newAnswers(33)
	random := answers.random
	mustExec(t, database, sampleMailChanges)
	answers.add([]string{"change", sampleMailChanges})
	accountIDs := must[[]string](t)(queryStrings(database, "SELECT id FROM accounts ORDER BY id"))
	senders := must[[]string](t)(queryStrings(database, "SELECT DISTINCT sender_address FROM messages ORDER BY 1"))
	flag := func(oneIn int) bool { return random.IntN(oneIn) == 0 }
	for range 250 {
		now := start.Add(time.Duration(random.IntN(10*24)-48) * time.Hour)
		filters := InboxFilters{View: InboxView(pick(random, "inbox", "inbox", "inbox", "inbox", "later", "archivedAccount")), OnlyUnread: flag(5), OnlyWithAttachments: flag(8), ShowsSpam: flag(8), ShowsDone: flag(3)}
		if flag(4) {
			filters.SearchText = pick(random, "an", "invoice", "re \"plan\"", "the me", "zzz", "ferri")
		}
		if flag(5) {
			filters.AccountID = &accountIDs[random.IntN(len(accountIDs))]
		}
		for flag(5) {
			filters.People = append(filters.People, pick(random, senders...))
		}
		if flag(6) {
			year := 2025 + random.IntN(3)
			filters.Year = &year
			if month := random.IntN(14); flag(2) {
				filters.Month = &month
			}
		}
		if flag(6) {
			bundle := pick(random, "newsletters", "notifications")
			filters.Bundle = &bundle
		}
		for flag(4) {
			filters.Tags = append(filters.Tags, FilterTag{Key: pick(random, "from", "to", "is", "has", "before", "after", "on"), Value: pick(random, "an", "me@", "Unread", "read", "attachments", "files", "last week", "1 dec", "november", "2026", senders[0], "")})
		}
		text := func(value *string) string {
			if value == nil {
				return "-"
			}
			return *value
		}
		number := func(value *int) string {
			if value == nil {
				return "-"
			}
			return fmt.Sprint(*value)
		}
		var tags []string
		for _, tag := range filters.Tags {
			tags = append(tags, tag.Key+":"+tag.Value)
		}
		first := random.IntN(2) * 5
		answers.add([]string{"inbox", fmt.Sprint(now.Unix()), string(filters.View), filters.SearchText, fmt.Sprint(filters.OnlyUnread), fmt.Sprint(filters.OnlyWithAttachments), text(filters.AccountID),
			strings.Join(filters.People, "\n"), number(filters.Year), number(filters.Month), text(filters.Bundle), fmt.Sprint(filters.ShowsSpam), fmt.Sprint(filters.ShowsDone), strings.Join(tags, "\n"), fmt.Sprint(first)},
			screenText(t, must[InboxScreen](t)(readInboxScreen(database, filters, first, 25, now))))
	}
	for _, typed := range []string{"", "a", "an", "fr", "from:", "from:an", "To: me", "is:", "is:r", "is:u", "has:", "has:x", "last w", "last week", "before:last", "on: 2017", "after:1 dec", "before:31/12/2025", "ques", "oggi", "nothing:here", "Marco Ferri", "no", "to:github", "yesterday"} {
		answers.add([]string{"suggestions", fmt.Sprint(start.Unix()), typed}, screenText(t, must[[]FilterSuggestion](t)(filterSuggestions(database, typed, start))))
		answers.add([]string{"choices", fmt.Sprint(start.Unix()), typed}, screenText(t, must[FilterChoices](t)(readFilterChoices(database, typed, start))))
	}
	for _, change := range []string{
		"", "UPDATE accounts SET provider = 'imap', last_synced_at = 1796289300 - rowid * 90000", "UPDATE accounts SET sync_problem = 'No answer.', notifications_off = 1 WHERE rowid = 1",
		"UPDATE accounts SET sync_paused = 1, provider = 'gmail' WHERE rowid = 1", "UPDATE accounts SET archived_at = 1, last_synced_at = NULL WHERE rowid = 1",
		"UPDATE accounts SET archived_at = NULL, sync_paused = 0, sync_problem = ''",
	} {
		mustExec(t, database, change)
		answers.add([]string{"change", change})
		for _, hours := range []int{-48, 0, 100} {
			now := start.Add(time.Duration(hours) * time.Hour)
			answers.add([]string{"sidebar", fmt.Sprint(now.Unix())}, screenText(t, must[SidebarScreen](t)(readSidebarScreen(database, now))))
		}
	}
	bloodanswers.Check(t, "core/mail_lists", answers.cases)
}

// sampleMailChanges puts mail of the made-up mailbox in every state the lists tell apart.
const sampleMailChanges = `
UPDATE messages SET mailbox = 'spam' WHERE rowid % 11 = 3;
UPDATE messages SET mailbox = 'archive' WHERE rowid % 7 = 2;
UPDATE messages SET later_until = 1796400000 + rowid * 3600 WHERE rowid % 9 = 1;
UPDATE messages SET is_read = 1 - is_read WHERE rowid % 5 = 0;
UPDATE messages SET received_at = received_at - 86400 * 400 WHERE rowid % 13 = 5;
UPDATE messages SET subject = 'Re: ' || subject, sender_is_verified = 1 WHERE rowid % 4 = 1;
INSERT OR IGNORE INTO brand_logos (domain, logo_data_address) SELECT DISTINCT substr(sender_address, instr(sender_address, '@') + 1), 'data:image/png;base64,x' FROM messages WHERE rowid % 3 = 0;
INSERT OR REPLACE INTO settings (name, value) VALUES ('hold_new_senders', 'on');
`

// addWarningsAndLinks asks about senders that pretend to be someone else, ways to unsubscribe and titles made from passages.
func addWarningsAndLinks(answers *answersIn) {
	random := answers.random
	names := []string{"PayPal", "paypal support", "Apple Pay", "Anna Ferri", "info@bank.com", "<info@bank.com>", "UPS", "Upset Joe", "Poste Italiane S.p.A.", "poste-italiane", "Google", "me@GMAIL.com (work)", "", "Agenzia delle Entrate", "a@b"}
	domains := []string{"paypal.com", "paypa1.com", "paypal-login.com", "mail.paypal.com", "paypal.co.uk", "amazon.it", "amazon.co.uk", "amazon.evil.uk", "amazonn.com", "ups.it", "upsx.com", "gmail.com", "Gmai1.com", "news.bbc.co.uk", "poste.it", "poster.it", "example.com", "google.example", "apple", "dhl-parcel.info"}
	for range 400 {
		sender := senderToCheck{displayName: pick(random, names...), address: pick(random, "info@", "me@", "Info@") + pick(random, domains...), isKnown: random.IntN(4) == 0}
		replyTo, results := "", pick(random, "", "mx; dmarc=pass", "mx; DMARC=fail (p=none)")
		if random.IntN(2) == 0 {
			replyTo = "x@" + strings.ToLower(pick(random, domains...))
			sender.replyToAddress = &replyTo
		}
		if results != "" {
			sender.authenticationResults = &results
		}
		answers.add([]string{"phishing", sender.displayName, sender.address, replyTo, results, fmt.Sprint(sender.isKnown)}, strings.Join(phishingHints(sender), "\n"))
	}
	ways := []string{"<https://news.example/u?a=1>", "<mailto:u@news.example>", "<mailto:u@news.example?subject=Leave%20me&body=x>", "<http://news.example/u>", "https://bare.example", "<>", "<https://News.example/U>", "< https://spaced.example/u >"}
	for range 80 {
		header := pick(random, ways...) + pick(random, "", ", "+pick(random, ways...), ","+pick(random, ways...))
		post := pick(random, "", "List-Unsubscribe=One-Click", " List-Unsubscribe=One-Click ", "other")
		parsed, _ := mailmessage.Parse([]byte("List-Unsubscribe: " + header + "\r\nList-Unsubscribe-Post: " + post + "\r\n\r\n"))
		way := findUnsubscribeWay(parsed)
		if way == nil {
			answers.add([]string{"unsubscribe", header, post}, "nothing")
			continue
		}
		answers.add([]string{"unsubscribe", header, post}, way.kind, way.address, way.to, way.subject, way.body)
	}
	pieces := []string{"Prenota qui", "https://www.prenota.example/a?b=1", "www.example.com/x.", "http://", "www.", "(https://example.org)", "https://www.google.com/url?q=https://target.example/a&x=1", "Tickets:", "one more – ", "word", "and a much longer line of words", "perché", "\n", "see:https://a.example:8080/x", "."}
	for range 200 {
		var passage []string
		for range 1 + random.IntN(6) {
			passage = append(passage, pick(random, pieces...))
		}
		text := strings.Join(passage, " ")
		title, site := TitleAndSite(text)
		answers.add([]string{"title", text}, title, site, TitleFromPassage(text))
	}
}
