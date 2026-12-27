package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
)

// What saving, sorting and answering made-up emails gives, for the tests of the Blood port.

var senderHeaders = []string{
	"Anna Ferri <anna@example.com>", "\"Rossi, Marco\" <Marco@Example.com>", "GitHub <notifications@github.com>", "no-reply@shop.example",
	"Shop <news@mail.shop.example>", "LinkedIn <messages-noreply@linkedin.com>", "The Weekly Desk <letters@news.example>",
	"Bank <noreply+alerts@bank.example>", "=?utf-8?q?Andr=C3=A9?= <andre@example.fr>", "Undisclosed", "",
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
	raw.WriteString(pick(random, "", "", "Cc: work@example.com, Luca <luca@example.net>\r\n", "Reply-To: Desk <desk@news.example>\r\n"))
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
			"\r\n--b\r\nContent-Type: application/pdf; name=\"a/b: plan.pdf\"\r\nContent-Disposition: attachment\r\n\r\npdf",
			"\r\n--b\r\nContent-Type: image/png\r\nContent-ID: <logo>\r\nContent-Disposition: inline; filename=logo.png\r\n\r\npng") + "\r\n--b--\r\n")
	}
	return raw.String()
}

// Each email is saved in the same mailbox, so the answers also depend on the ones before.
func TestBloodAnswersMailStore(t *testing.T) {
	database, vault, now := newTestDatabase(t), t.TempDir(), thursdayMorning(t)
	mustExec(t, database, `INSERT INTO accounts (id, email_address, display_name, provider, color, created_at) VALUES ('me', 'me@example.com', 'Me', 'imap', '', 0)`)
	mustExec(t, database, `INSERT INTO sender_addresses (id, account_id, email_address, display_name, signature)
		VALUES ('me', 'me', 'me@example.com', 'Me', 'Me, Milan'), ('work', 'me', 'work@example.com', '', '')`)
	mustExec(t, database, `INSERT INTO rules (id, field, contains, action, created_at) VALUES ('1', 'subject', 'invoice', 'mark_as_read', 1), ('2', 'sender', 'linkedin', 'archive', 2)`)
	answers := newAnswers(30)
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
		answers.cases[len(answers.cases)-1].Answer = textsOf(answer)
	}
	bloodanswers.Check(t, "core/mail_store", answers.cases)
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
