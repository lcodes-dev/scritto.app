// Package mailmessage reads email messages (RFC 5322 and MIME) as found in
// the wild: lenient about broken headers, charsets and encodings.
package mailmessage

import (
	"bytes"
	"strings"
	"time"
)

// Message is a parsed email.
type Message struct {
	Headers Headers
	// Parts are the leaf parts in order, nested multiparts flattened.
	Parts []*Part
	// textBodies and htmlBodies index Parts, as the message would be shown.
	textBodies []int
	htmlBodies []int
	// attachments index Parts that are neither shown body.
	attachments []int
}

// Part is one leaf of the message's MIME tree.
type Part struct {
	Headers     Headers
	ContentType ContentType
	// Disposition is "inline", "attachment" or "".
	Disposition string
	// FileName is the filename or name parameter, decoded.
	FileName  string
	ContentID string
	// Contents are the decoded bytes (transfer encoding undone).
	Contents []byte
	// IsMessage is set for a message/rfc822 part.
	IsMessage bool
}

// Parse reads a raw message. It never fails on a message with headers.
func Parse(raw []byte) (*Message, bool) {
	headers, body := splitHeaders(raw)
	if len(headers) == 0 {
		return nil, false
	}
	message := &Message{Headers: headers}
	message.readPart(headers, body, false)
	return message, true
}

// Header returns the first header of that name, unfolded and decoded.
func (message *Message) Header(name string) (string, bool) {
	return message.Headers.Get(name)
}

func (message *Message) Subject() (string, bool) {
	return message.Headers.Get("Subject")
}

func (message *Message) From() []Address    { return message.addresses("From") }
func (message *Message) To() []Address      { return message.addresses("To") }
func (message *Message) Cc() []Address      { return message.addresses("Cc") }
func (message *Message) Bcc() []Address     { return message.addresses("Bcc") }
func (message *Message) ReplyTo() []Address { return message.addresses("Reply-To") }

func (message *Message) addresses(name string) []Address {
	raw, found := message.Headers.GetRaw(name)
	if !found {
		return nil
	}
	return ParseAddressList(raw)
}

// MessageID is the Message-ID without angle brackets.
func (message *Message) MessageID() string {
	ids := message.ids("Message-ID")
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func (message *Message) InReplyTo() []string  { return message.ids("In-Reply-To") }
func (message *Message) References() []string { return message.ids("References") }

func (message *Message) ids(name string) []string {
	raw, found := message.Headers.GetRaw(name)
	if !found {
		return nil
	}
	return parseMessageIDs(raw)
}

// Date is the Date header, if it can be read.
func (message *Message) Date() (time.Time, bool) {
	raw, found := message.Headers.GetRaw("Date")
	if !found {
		return time.Time{}, false
	}
	return ParseDate(raw)
}

// BodyText is the index-th text body; an HTML-only message gives its text.
func (message *Message) BodyText(index int) (string, bool) {
	if index >= len(message.textBodies) {
		return "", false
	}
	part := message.Parts[message.textBodies[index]]
	if part.ContentType.Is("text", "html") {
		return HTMLToText(part.Text()), true
	}
	return part.Text(), true
}

// BodyHTML is the index-th HTML body; a text-only message gives it as HTML.
func (message *Message) BodyHTML(index int) (string, bool) {
	if index >= len(message.htmlBodies) {
		return "", false
	}
	part := message.Parts[message.htmlBodies[index]]
	if part.ContentType.Is("text", "html") {
		return part.Text(), true
	}
	return TextToHTML(part.Text()), true
}

// HTMLBodyParts are the parts shown as the HTML body.
func (message *Message) HTMLBodyParts() []*Part {
	parts := make([]*Part, 0, len(message.htmlBodies))
	for _, index := range message.htmlBodies {
		parts = append(parts, message.Parts[index])
	}
	return parts
}

// Attachments are the parts that are not a shown body, in order.
func (message *Message) Attachments() []*Part {
	parts := make([]*Part, 0, len(message.attachments))
	for _, index := range message.attachments {
		parts = append(parts, message.Parts[index])
	}
	return parts
}

func (message *Message) HasAttachments() bool {
	return len(message.attachments) > 0
}

// Text is the part's contents decoded from its charset.
func (part *Part) Text() string {
	return DecodeCharset(part.Contents, part.ContentType.Parameters["charset"])
}

// AttachmentName is the part's file name, if it has one.
func (part *Part) AttachmentName() (string, bool) {
	return part.FileName, part.FileName != ""
}

func (message *Message) readPart(headers Headers, body []byte, inAlternative bool) {
	contentTypeText, _ := headers.GetRaw("Content-Type")
	contentType := ParseContentType(contentTypeText)
	if contentType.Type == "multipart" {
		boundary := contentType.Parameters["boundary"]
		children := splitMultipart(body, boundary)
		if boundary == "" || children == nil {
			message.addLeaf(headers, ContentType{Type: "text", Subtype: "plain", Parameters: map[string]string{}}, body, inAlternative)
			return
		}
		if contentType.Subtype == "alternative" {
			message.readAlternative(children)
			return
		}
		for _, child := range children {
			childHeaders, childBody := splitHeaders(child)
			message.readPart(childHeaders, childBody, inAlternative)
		}
		return
	}
	message.addLeaf(headers, contentType, body, inAlternative)
}

// readAlternative shows the last text and the last HTML alternative, as the
// best of each kind comes last.
func (message *Message) readAlternative(children [][]byte) {
	textCountBefore := len(message.textBodies)
	htmlCountBefore := len(message.htmlBodies)
	var textChoice, htmlChoice []int
	for _, child := range children {
		childHeaders, childBody := splitHeaders(child)
		partsBefore := len(message.Parts)
		textBefore := len(message.textBodies)
		htmlBefore := len(message.htmlBodies)
		message.readPart(childHeaders, childBody, true)
		addedText := append([]int(nil), message.textBodies[textBefore:]...)
		addedHTML := append([]int(nil), message.htmlBodies[htmlBefore:]...)
		message.textBodies = message.textBodies[:textBefore]
		message.htmlBodies = message.htmlBodies[:htmlBefore]
		hasHTML := false
		hasPlain := false
		for _, index := range addedHTML {
			if message.Parts[index].ContentType.Is("text", "html") {
				hasHTML = true
			}
		}
		for _, index := range addedText {
			if !message.Parts[index].ContentType.Is("text", "html") {
				hasPlain = true
			}
		}
		if hasHTML {
			htmlChoice = addedHTML
		}
		if hasPlain {
			textChoice = addedText
		}
		if !hasHTML && !hasPlain && len(message.Parts) > partsBefore {
			if htmlChoice == nil {
				htmlChoice = addedHTML
			}
			if textChoice == nil {
				textChoice = addedText
			}
		}
	}
	if textChoice == nil {
		textChoice = htmlChoice
	}
	if htmlChoice == nil {
		htmlChoice = textChoice
	}
	message.textBodies = append(message.textBodies[:textCountBefore], textChoice...)
	message.htmlBodies = append(message.htmlBodies[:htmlCountBefore], htmlChoice...)
}

func (message *Message) addLeaf(headers Headers, contentType ContentType, body []byte, inAlternative bool) {
	transferEncoding, _ := headers.GetRaw("Content-Transfer-Encoding")
	part := &Part{
		Headers:     headers,
		ContentType: contentType,
		Contents:    decodeTransferEncoding(body, transferEncoding),
	}
	dispositionText, hasDisposition := headers.GetRaw("Content-Disposition")
	if hasDisposition {
		part.Disposition = strings.TrimSpace(strings.SplitN(strings.ToLower(dispositionText), ";", 2)[0])
		part.FileName = parseParameters(dispositionText)["filename"]
	}
	if part.FileName == "" {
		part.FileName = contentType.Parameters["name"]
	}
	part.FileName = decodeWords(part.FileName)
	if contentID, found := headers.GetRaw("Content-ID"); found {
		part.ContentID = strings.Trim(strings.TrimSpace(contentID), "<>")
	}
	part.IsMessage = contentType.Is("message", "rfc822")
	index := len(message.Parts)
	message.Parts = append(message.Parts, part)

	isText := contentType.Type == "text" && (contentType.Subtype == "plain" || contentType.Subtype == "html" || contentType.Subtype == "")
	isShownBody := isText && part.Disposition != "attachment" && !(part.FileName != "" && part.Disposition != "inline")
	if isShownBody {
		if contentType.Is("text", "html") {
			message.htmlBodies = append(message.htmlBodies, index)
			if !inAlternative {
				message.textBodies = append(message.textBodies, index)
			}
		} else {
			message.textBodies = append(message.textBodies, index)
			if !inAlternative {
				message.htmlBodies = append(message.htmlBodies, index)
			}
		}
		return
	}
	if inAlternative && contentType.Type == "text" {
		return
	}
	message.attachments = append(message.attachments, index)
}

// splitHeaders splits a message or part at its first empty line.
func splitHeaders(raw []byte) (Headers, []byte) {
	position := 0
	var lines [][]byte
	for position < len(raw) {
		end := bytes.IndexByte(raw[position:], '\n')
		var line []byte
		next := len(raw)
		if end >= 0 {
			line = raw[position : position+end]
			next = position + end + 1
		} else {
			line = raw[position:]
		}
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 {
			return parseHeaderLines(lines), raw[next:]
		}
		lines = append(lines, line)
		position = next
	}
	return parseHeaderLines(lines), nil
}

// splitMultipart returns the bodies between boundaries, or nil without any.
func splitMultipart(body []byte, boundary string) [][]byte {
	delimiter := []byte("--" + boundary)
	var parts [][]byte
	position := 0
	partStart := -1
	for position <= len(body) {
		end := bytes.IndexByte(body[position:], '\n')
		lineEnd := len(body)
		next := len(body) + 1
		if end >= 0 {
			lineEnd = position + end
			next = lineEnd + 1
		}
		line := bytes.TrimRight(body[position:lineEnd], "\r \t")
		if bytes.HasPrefix(line, delimiter) {
			rest := line[len(delimiter):]
			isClosing := bytes.HasPrefix(rest, []byte("--"))
			if len(rest) == 0 || isClosing {
				if partStart >= 0 {
					partEnd := position
					partEnd = trimLineBreakBefore(body, partStart, partEnd)
					parts = append(parts, body[partStart:partEnd])
				}
				if isClosing {
					return parts
				}
				partStart = next
				if partStart > len(body) {
					partStart = len(body)
				}
			}
		}
		position = next
	}
	if partStart >= 0 && partStart < len(body) {
		parts = append(parts, body[partStart:])
	}
	if parts == nil && partStart < 0 {
		return nil
	}
	return parts
}

func trimLineBreakBefore(body []byte, start int, end int) int {
	if end > start && body[end-1] == '\n' {
		end--
		if end > start && body[end-1] == '\r' {
			end--
		}
	}
	return end
}
