package mailmessage

import (
	"strings"
	"testing"
	"time"
)

func TestAComposedEmailReadsBackTheSame(t *testing.T) {
	email := OutgoingEmail{
		From:      Address{Name: "Lorenzo Cattaneo", Address: "me@example.com"},
		To:        []Address{{Name: "Anna Ferri", Address: "anna@example.com"}},
		Bcc:       []Address{{Address: "hidden@example.com"}},
		Subject:   "Preventivo è pronto",
		Date:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC),
		MessageID: "<abc@example.com>",
		Body: OutgoingPart{Multipart: "mixed", Parts: []OutgoingPart{
			PlainText("Ciao Anna,\necco il preventivo. Più tardi ti chiamo."),
			{ContentType: "application/pdf", FileName: "preventivo.pdf", Body: []byte("%PDF-1.4")},
		}},
	}
	raw := email.Formatted()
	if strings.Contains(string(raw), "hidden@example.com") {
		t.Error("the Bcc shows in the email")
	}
	parsed, isParsed := Parse(raw)
	if !isParsed {
		t.Fatal("not parsed")
	}
	subject, _ := parsed.Subject()
	body, _ := parsed.BodyText(0)
	if subject != "Preventivo è pronto" {
		t.Errorf("subject %q", subject)
	}
	if strings.TrimSpace(body) != "Ciao Anna,\r\necco il preventivo. Più tardi ti chiamo." && strings.TrimSpace(body) != "Ciao Anna,\necco il preventivo. Più tardi ti chiamo." {
		t.Errorf("body %q", body)
	}
	attachments := parsed.Attachments()
	if len(attachments) != 1 || attachments[0].FileName != "preventivo.pdf" || string(attachments[0].Contents) != "%PDF-1.4" {
		t.Errorf("attachments %+v", attachments)
	}
	if from := parsed.From(); len(from) != 1 || from[0].Name != "Lorenzo Cattaneo" {
		t.Errorf("from %+v", from)
	}
	if len(email.EnvelopeRecipients()) != 2 {
		t.Errorf("recipients %v", email.EnvelopeRecipients())
	}
}
