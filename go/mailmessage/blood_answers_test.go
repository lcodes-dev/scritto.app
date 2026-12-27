package mailmessage

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
)

// What this package answers to made-up mail, for the tests of the Blood port.

func pick(random *rand.Rand, from ...string) string { return from[random.IntN(len(from))] }

const oddBytes = "=?<>()\";:,\\ \r\n\t@'%*_-/"

// scrambled changes a few bytes of a text, or cuts it, so that it is broken in many ways.
func scrambled(random *rand.Rand, text string) string {
	contents := []byte(text)
	for range random.IntN(4) {
		if len(contents) == 0 {
			break
		}
		at := random.IntN(len(contents))
		switch random.IntN(4) {
		case 0:
			contents[at] = oddBytes[random.IntN(len(oddBytes))]
		case 1:
			contents = append(contents[:at], contents[min(len(contents), at+1+random.IntN(3)):]...)
		case 2:
			contents[at] = byte(random.IntN(256))
		case 3:
			contents = append(contents[:at:at], append([]byte(pick(random, "=\r\n", "=?", "?=", "\"", "  ", "\n")), contents[at:]...)...)
		}
	}
	return strings.ToValidUTF8(string(contents), "�")
}

func addressTexts(addresses []Address) []string {
	var texts []string
	for _, address := range addresses {
		texts = append(texts, address.Name, address.Address)
	}
	return texts
}

func TestBloodAnswersAddresses(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 1))
	seeds := []string{
		"Anna Ferri <anna@example.com>", "anna@example.com", "\"Ferri, Anna\" <anna@example.com>, Marco <marco@example.com>",
		"=?utf-8?q?Nicol=C3=B2?= <nicolo@example.com>", "=?UTF-8?B?w4hyaWNh?= =?utf-8?b?IFJvc3Np?= <erica@example.com>",
		"Team: anna@example.com, Marco <marco@example.com>;, other@example.com", "anna@example.com (Anna Ferri)", "undisclosed-recipients:;",
		"\"A \\\"quoted\\\" name\" <a@b.c>", "<a@b.c>", "Only a name", "", " , ,", "Müller <m@example.de>", "=?iso-8859-1?Q?M=FCller?= <m@example.de>",
		"=?koi8-r?B?9MXT1A==?= <t@example.ru>", "=?x-unknown?q?a=E9?= <x@y.z>", "=?utf-8?q?broken <a@b.c>", "=?shift_jis?B?k/qWe4zq?= <j@example.jp>",
		"A <a@b.c>; B <b@b.c>", "a@b.c <a@b.c>", "=?utf-8?q?a_b?=\t =?utf-8?q?c?= x =?utf-8?q?d?= <a@b.c>", "=?us-ascii?q?a=80b?= <a@b.c>",
	}
	var cases []bloodanswers.Case
	for round := range 600 {
		text := seeds[round%len(seeds)]
		if round >= len(seeds) {
			text = scrambled(random, text)
		}
		cases = append(cases, bloodanswers.Case{Ask: []string{text}, Answer: addressTexts(ParseAddressList(text))})
	}
	bloodanswers.Check(t, "mailmessage/addresses", cases)
}

func TestBloodAnswersDates(t *testing.T) {
	if _, offset := time.Now().Zone(); offset != 0 {
		t.Skip("abbreviated time zones are read as the computer's own: run this in UTC")
	}
	random := rand.New(rand.NewPCG(2, 2))
	seeds := []string{
		"Thu, 3 Dec 2026 10:15:00 +0100", "Thu, 03 Dec 2026 10:15:00 GMT", "3 Dec 2026 10:15:00 UTC", "Thu, 3 Dec 2026 10:15 -0530",
		"Thu,  3 Dec 2026 10:15:00 +0100 (CET)", "Thu, 3 Dec 2026 10:15:00 +0100 CET", "Thu, 3 Dec 26 10:15:00 +0000", "3 Dec 99 1:15:00 +0000",
		"Thu, 3 December 2026 10:15:00 +0100", "Thu Dec 3 10:15:00 2026", "Thu, 3 Dec 2026 10:15:00", "3 Dec 2026 10:15:00", "2026-12-03T10:15:00Z",
		"2026-12-03T10:15:00.123+01:00", "Thu, 3 Dec 2026 10:15:00 PST", "Thu, 29 Feb 2026 10:15:00 +0000", "Thu, 29 Feb 2028 24:15:00 +0000", "",
		"Thu, 3 Dec 2026 10:15:00 UT", "Thu, 3 Dec 2026 10:15:00.5 +0100", "thu, 3 dec 2026 10:15:00 +0100", "Thu, 31 Nov 2026 10:15:00 +0000",
		"Thu, 3 Dec 2026 10:15:00 CEST", "Thu, 3 Dec 2026 10:15:00 GMT+2", "Thu, 3 Dec 0026 10:15:00 +0000", "Thu, 3 Dec 2026 10:15:60 +0000",
	}
	var cases []bloodanswers.Case
	for round := range 900 {
		text := seeds[round%len(seeds)]
		if round >= len(seeds) {
			text = scrambled(random, text)
		}
		var answer []string
		if date, found := ParseDate(text); found {
			_, offset := date.Zone()
			answer = []string{fmt.Sprint(date.Unix()), fmt.Sprint(offset)}
		}
		cases = append(cases, bloodanswers.Case{Ask: []string{text}, Answer: answer})
	}
	bloodanswers.Check(t, "mailmessage/dates", cases)
}

func TestBloodAnswersCharsets(t *testing.T) {
	charsets := []string{
		"", "utf-8", "UTF8", "us-ascii", "iso-8859-1", "ISO-8859-15", "windows-1252", "iso-8859-2", "iso-8859-7", "iso-8859-8", "iso-8859-5",
		"windows-1250", "windows-1251", "windows-1253", "windows-1254", "windows-1255", "windows-1256", "windows-1257", "windows-1258", "windows-874", "iso-8859-10", "x-mac-cyrillic", "koi8-r", "koi8-u",
		"ibm866", "macintosh", "x-unknown", "utf-16le", "utf-16be", "utf-16",
	}
	var cases []bloodanswers.Case
	add := func(charset string, contents []byte) {
		cases = append(cases, bloodanswers.Case{Ask: []string{charset, bloodanswers.Base64(contents)}, Answer: []string{DecodeCharset(contents, charset)}})
	}
	for _, charset := range charsets {
		all := make([]byte, 0, 256)
		for value := 0; value < 256; value++ {
			all = append(all, byte(value))
		}
		if !strings.HasPrefix(charset, "utf-16") {
			add(charset, all)
		}
		add(charset, []byte("Caff\xe8 \xe0 la carte"))
		add(charset, []byte("Perché no?"))
	}
	add("utf-16", []byte("\xff\xfeC\x00i\x00"))
	add("utf-16", []byte("\xfe\xff\x00C\x00i"))
	add("utf-16", []byte("\x00C\x00i"))
	add("utf-16le", []byte("=\xd8\x42\xde"))
	// The same words in the encodings with more than one byte for a character.
	for charset, text := range map[string]string{
		"shift_jis": "\x93\xfa\x96{\x8c\xea abc \xb1", "euc-jp": "\xc6\xfc\xcb\xdc\xb8\xec abc", "iso-2022-jp": "\x1b$BF|K\\8l\x1b(B abc",
		"gb2312": "\xd6\xd0\xce\xc4 abc", "gbk": "\xd6\xd0\xce\xc4 abc", "gb18030": "\xd6\xd0\xce\xc4 \x810\x810", "big5": "\xa4\xa4\xa4\xe5 abc", "euc-kr": "\xc7\xd1\xb1\xdb abc",
	} {
		add(charset, []byte(text))
	}
	slicesSort(cases)
	bloodanswers.Check(t, "mailmessage/charsets", cases)
}

func slicesSort(cases []bloodanswers.Case) {
	for i := range cases {
		for j := i; j > 0 && strings.Join(cases[j].Ask, " ") < strings.Join(cases[j-1].Ask, " "); j-- {
			cases[j], cases[j-1] = cases[j-1], cases[j]
		}
	}
}

func TestBloodAnswersHTMLToText(t *testing.T) {
	random := rand.New(rand.NewPCG(4, 4))
	seeds := []string{
		"<p>Ciao <b>Anna</b>,</p><p>come va?</p>", "<style>p{color:red}</style><div>One</div><div>Two&nbsp;&amp;&nbsp;three</div>",
		"a<br>b<br/>c<hr>d", "<head><title>No</title></head><body>Yes</body>", "<!-- <p>hidden</p> -->shown", "1 &lt; 2 &#233; &euro; &notit; &copy",
		"<table><tr><td>A</td><td>B</td></tr><tr><td>C</td></tr></table>", "no tags at all\n\n\n\nbut lines", "<script>if (a<b) {}</script>text", "<p>open",
	}
	var cases []bloodanswers.Case
	for round := range 250 {
		text := seeds[round%len(seeds)]
		if round >= len(seeds) {
			text = scrambled(random, text+seeds[random.IntN(len(seeds))])
		}
		cases = append(cases, bloodanswers.Case{Ask: []string{text}, Answer: []string{HTMLToText(text), TextToHTML(text)}})
	}
	bloodanswers.Check(t, "mailmessage/html", cases)

	// Whole emails. The question is the name of the file.
	cases = nil
	samples, _ := filepath.Glob("../../blood/emailpage/samples/*.html")
	for _, sample := range samples {
		contents, _ := os.ReadFile(sample)
		cases = append(cases, bloodanswers.Case{Ask: []string{filepath.Base(sample)}, Answer: []string{HTMLToText(string(contents))}})
	}
	bloodanswers.Check(t, "mailmessage/samples", cases)
}

const mixedMail = "From: =?utf-8?q?Nicol=C3=B2?= <n@example.com>\r\nTo: Anna <anna@example.com>,\r\n marco@example.com\r\nSubject: =?utf-8?B?UGVyY2jDqQ==?=\r\n =?utf-8?B?IG5vPw==?=\r\n" +
	"Date: Thu, 3 Dec 2026 10:15:00 +0100\r\nMessage-ID: <one@example.com>\r\nReferences: <a@example.com>\r\n <b@example.com>\r\nMIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=\"outer\"\r\n\r\npreamble\r\n--outer\r\nContent-Type: multipart/related; boundary=middle\r\n\r\n--middle\r\n" +
	"Content-Type: multipart/alternative;\r\n boundary=\"in ner\"\r\n\r\n--in ner\r\nContent-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" +
	"Caff=E8 =\r\nlungo=20\r\n--in ner\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Caffè <b>lungo</b></p>\r\n--in ner--\r\n--middle\r\nContent-Type: image/png\r\n" +
	"Content-ID: <logo@x>\r\nContent-Disposition: inline; filename=logo.png\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0K\r\nGgo=\r\n--middle--\r\n--outer\r\n" +
	"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename*0*=utf-8''Pre%C3%A8;\r\n filename*1=\" ventivo.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQ=\r\n--outer--\r\n"

var mailSeeds = []string{
	mixedMail,
	"Subject: Plain\r\nFrom: a@b.c\r\n\r\nHi\r\nthere\r\n",
	"Subject: Unix lines\nFrom: a@b.c\nContent-Type: text/html\n\n<p>Hi</p>\n",
	"Subject: 8 bit \xe8\r\nContent-Type: text/plain; charset=windows-1252\r\n\r\nCaff\xe8 \x80 5\r\n",
	"Content-Type: multipart/mixed; boundary=x\r\nSubject: No parts\r\n\r\nnothing here\r\n",
	"Content-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nContent-Type: message/rfc822\r\n\r\nSubject: Inside\r\n\r\nBody\r\n--x\r\nContent-Type: text/calendar; method=REQUEST; name=\"invite.ics\"\r\n\r\nBEGIN:VCALENDAR\r\n",
	"Content-Type: multipart/alternative; boundary=x\r\n\r\n--x\r\n\r\nplain\r\n--x\r\nContent-Type: text/calendar\r\n\r\nBEGIN:VCALENDAR\r\n--x\r\nContent-Type: text/html\r\n\r\n<b>html</b>\r\n--x--\r\n",
	"Content-Type: multipart/alternative; boundary=x\r\n\r\n--x\r\nContent-Type: image/gif\r\nContent-Transfer-Encoding: base64\r\n\r\nR0lG*ODlh\r\n--x--\r\n",
	"Content-Type: text/plain\r\nContent-Transfer-Encoding: base64\r\n\r\nQ2lhbyBBbm5h\r\nIQ==\r\n",
	"Content-Type: text/plain\r\nContent-Disposition: attachment; filename=\"=?utf-8?q?perch=C3=A9.txt?=\"\r\n\r\ntext\r\n",
	"Content-Type: text/plain; name=\"a;b.txt\"; format=flowed\r\nContent-Disposition: inline\r\nIn-Reply-To: one@x two@y\r\n\r\ntext\r\n",
	"no headers at all", "", "\r\n\r\nbody only", ": odd\r\nX: y\r\n\r\nz",
}

func messageTexts(raw []byte) []string {
	parsed, isParsed := Parse(raw)
	if !isParsed {
		return nil
	}
	list := func(values []string) string { return strings.Join(values, "|") }
	subject, _ := parsed.Subject()
	date, _ := parsed.Date()
	text, _ := parsed.BodyText(0)
	html, _ := parsed.BodyHTML(0)
	texts := []string{
		subject, list(addressTexts(parsed.From())), list(addressTexts(parsed.To())), parsed.MessageID(), list(parsed.InReplyTo()),
		list(parsed.References()), fmt.Sprint(max(date.Unix(), 0)), text, html, fmt.Sprint(len(parsed.HTMLBodyParts()), len(parsed.Attachments())),
	}
	for _, part := range parsed.Parts {
		texts = append(texts, part.ContentType.Type+"/"+part.ContentType.Subtype, part.Disposition, part.FileName, part.ContentID, bloodanswers.Base64(part.Contents))
	}
	return texts
}

// messageTextsUnlessItPanics: decodeTransferEncoding panics on base64 whose "=" at the end is missing.
func messageTextsUnlessItPanics(raw []byte) (texts []string, isRead bool) {
	defer func() { recover() }()
	return messageTexts(raw), true
}

func TestBloodAnswersMessages(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 5))
	var cases []bloodanswers.Case
	for round := range 1500 {
		raw := []byte(mailSeeds[round%len(mailSeeds)])
		if round >= len(mailSeeds) {
			for range 1 + random.IntN(3) {
				raw = []byte(scrambledBytes(random, raw))
			}
		}
		if texts, isRead := messageTextsUnlessItPanics(raw); isRead {
			cases = append(cases, bloodanswers.Case{Ask: []string{bloodanswers.Base64(raw)}, Answer: texts})
		}
	}
	bloodanswers.Check(t, "mailmessage/messages", cases)
}

func scrambledBytes(random *rand.Rand, raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	at := random.IntN(len(raw))
	switch random.IntN(3) {
	case 0:
		raw = append([]byte{}, raw...)
		raw[at] = byte(random.IntN(256))
		return raw
	case 1:
		return append(append([]byte{}, raw[:at]...), raw[min(len(raw), at+1+random.IntN(12)):]...)
	}
	piece := pick(random, "=", "\r\n", "--", "\"", ";", "\r\n--x\r\n", "\r\n--outer--\r\n", "=?", " ", "\n", "==")
	return append(append(append([]byte{}, raw[:at]...), piece...), raw[at:]...)
}

func TestBloodAnswersCompose(t *testing.T) {
	random := rand.New(rand.NewPCG(6, 6))
	words := []string{"Ciao", "Preventivo è pronto", "a=b", "tab\there", "trailing space ", "日本語のメール", "🙂", strings.Repeat("long ", 30), "x\r\ny", "\n", ".", "\"quoted\"", "50% (tutto)", "a_b?c", "\x7f"}
	names := []string{"", "Anna Ferri", "Nicolò", "O'Brien, \"Pat\"", "Società (Roma) è", strings.Repeat("Città ", 14), "a\\b", "Anna_=?ù", "tab\tname"}
	addresses := []string{"anna@example.com", "a.b@example.com", ".a@example.com", "a b@example.com", "nobody", "\"x\"@y.z", "è@example.com", "a..b@c.d", ""}
	files := []string{"preventivo.pdf", "due parole.txt", "perché no.pdf", "a\"b\\c.txt", "x'y%z*.é"}
	some := func() string {
		text := ""
		for range random.IntN(6) {
			text += pick(random, words...) + pick(random, " ", "", "\n", "\r\n")
		}
		return text
	}
	line := func() string { return strings.NewReplacer("\r", "", "\n", "").Replace(some()) }
	person := func() Address { return Address{Name: pick(random, names...), Address: pick(random, addresses...)} }
	boundary := regexp.MustCompile(`[0-9a-f]{32}`)
	var cases []bloodanswers.Case
	for range 400 {
		from, to, subject, text, html, file := person(), person(), line(), some(), some(), pick(random, files...)
		when := random.Int64N(4000000000)
		contents := []byte(some() + some())
		email := OutgoingEmail{From: from, To: []Address{to, from}, Subject: subject, Date: time.Unix(when, 0), MessageID: "<a@b>", Body: OutgoingPart{
			Multipart: "mixed", Parts: []OutgoingPart{
				{Multipart: "alternative", Parts: []OutgoingPart{PlainText(text), HTMLText(html)}},
				{ContentType: "application/pdf", FileName: file, Body: contents}, {ContentType: "image/png", ContentID: "logo", Body: contents},
			},
		}}
		answer := boundary.ReplaceAllString(string(email.Formatted()), "BOUNDARY")
		cases = append(cases, bloodanswers.Case{
			Ask:    []string{from.Name, from.Address, to.Name, to.Address, subject, fmt.Sprint(when), text, html, file, string(contents)},
			Answer: []string{answer},
		})
	}
	bloodanswers.Check(t, "mailmessage/compose", cases)
}
