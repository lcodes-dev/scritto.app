package mailmessage

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// OutgoingPart is a leaf with a body, or a multipart with parts.
type OutgoingPart struct {
	// Multipart is "mixed", "alternative" or "related"; empty for a leaf.
	Multipart string
	Parts     []OutgoingPart
	// ContentType is the leaf's type, as "text/plain".
	ContentType string
	Body        []byte
	// FileName makes the leaf an attachment, or an inline picture with ContentID.
	FileName  string
	ContentID string
}

// OutgoingEmail is an email being sent.
type OutgoingEmail struct {
	From       Address
	To         []Address
	Cc         []Address
	Bcc        []Address
	Subject    string
	Date       time.Time
	MessageID  string
	InReplyTo  string
	References string
	Body       OutgoingPart
}

func PlainText(text string) OutgoingPart {
	return OutgoingPart{ContentType: "text/plain", Body: []byte(text)}
}

func HTMLText(html string) OutgoingPart {
	return OutgoingPart{ContentType: "text/html", Body: []byte(html)}
}

// EnvelopeRecipients are every address it goes to, Bcc included.
func (email OutgoingEmail) EnvelopeRecipients() []string {
	var recipients []string
	for _, list := range [][]Address{email.To, email.Cc, email.Bcc} {
		for _, person := range list {
			recipients = append(recipients, person.Address)
		}
	}
	return recipients
}

// Formatted is the email as sent and kept in Sent; Bcc is left out, so nobody sees it.
func (email OutgoingEmail) Formatted() []byte {
	var written bytes.Buffer
	writeHeader := func(name string, value string) {
		if value != "" {
			written.WriteString(name + ": " + value + "\r\n")
		}
	}
	writeHeader("From", formatAddresses([]Address{email.From}))
	writeHeader("To", formatAddresses(email.To))
	writeHeader("Cc", formatAddresses(email.Cc))
	writeHeader("Subject", encodeHeaderText(email.Subject))
	writeHeader("Date", email.Date.UTC().Format(time.RFC1123Z))
	writeHeader("Message-ID", email.MessageID)
	writeHeader("In-Reply-To", email.InReplyTo)
	writeHeader("References", email.References)
	writeHeader("MIME-Version", "1.0")
	writePart(&written, email.Body)
	return written.Bytes()
}

func formatAddresses(people []Address) string {
	var written []string
	for _, person := range people {
		written = append(written, (&mail.Address{Name: person.Name, Address: person.Address}).String())
	}
	return strings.Join(written, ", ")
}

// encodeHeaderText encodes non-ASCII text as encoded words, one per folded line.
func encodeHeaderText(text string) string {
	encoded := mime.BEncoding.Encode("utf-8", text)
	if encoded == text {
		return text
	}
	return strings.ReplaceAll(encoded, "?= =?", "?=\r\n =?")
}

func writePart(written *bytes.Buffer, part OutgoingPart) {
	if part.Multipart != "" {
		boundary := newBoundary()
		written.WriteString(`Content-Type: multipart/` + part.Multipart + `; boundary="` + boundary + "\"\r\n\r\n")
		for _, child := range part.Parts {
			written.WriteString("--" + boundary + "\r\n")
			writePart(written, child)
			written.WriteString("\r\n")
		}
		written.WriteString("--" + boundary + "--\r\n")
		return
	}
	contentType := part.ContentType
	if strings.HasPrefix(contentType, "text/") {
		contentType += "; charset=utf-8"
	}
	written.WriteString("Content-Type: " + contentType + "\r\n")
	switch {
	case part.ContentID != "":
		written.WriteString("Content-ID: <" + part.ContentID + ">\r\n")
		written.WriteString("Content-Disposition: inline\r\n")
	case part.FileName != "":
		written.WriteString("Content-Disposition: " + mime.FormatMediaType("attachment", map[string]string{"filename": part.FileName}) + "\r\n")
	}
	if strings.HasPrefix(part.ContentType, "text/") && part.FileName == "" && part.ContentID == "" {
		writeText(written, part.Body)
		return
	}
	written.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	encoded := base64.StdEncoding.EncodeToString(part.Body)
	for len(encoded) > 76 {
		written.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	written.WriteString(encoded + "\r\n")
}

// writeText writes text as it is when it is short-lined ASCII, else as quoted-printable.
func writeText(written *bytes.Buffer, body []byte) {
	text := strings.ReplaceAll(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n", "\r\n")
	isPlainASCII := utf8.ValidString(text)
	for _, line := range strings.Split(text, "\r\n") {
		if len(line) > 78 {
			isPlainASCII = false
		}
	}
	for _, character := range text {
		if character > 126 || (character < 32 && character != '\r' && character != '\n' && character != '\t') {
			isPlainASCII = false
		}
	}
	if isPlainASCII {
		written.WriteString("Content-Transfer-Encoding: 7bit\r\n\r\n" + text + "\r\n")
		return
	}
	written.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	encoder := quotedprintable.NewWriter(written)
	encoder.Write([]byte(text))
	encoder.Close()
	written.WriteString("\r\n")
}

func newBoundary() string {
	random := make([]byte, 16)
	rand.Read(random)
	return hex.EncodeToString(random)
}
