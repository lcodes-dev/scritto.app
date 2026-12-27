package mailmessage

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
)

// Header is one header line, unfolded, its value as written.
type Header struct {
	Name     string
	RawValue string
}

// Headers keep the message's order.
type Headers []Header

func parseHeaderLines(lines [][]byte) Headers {
	var headers Headers
	for _, line := range lines {
		if (line[0] == ' ' || line[0] == '\t') && len(headers) > 0 {
			last := &headers[len(headers)-1]
			last.RawValue += " " + strings.TrimSpace(decodeLineBytes(line))
			continue
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		headers = append(headers, Header{
			Name:     strings.TrimSpace(string(line[:colon])),
			RawValue: strings.TrimSpace(decodeLineBytes(line[colon+1:])),
		})
	}
	return headers
}

// decodeLineBytes reads 8-bit header bytes as UTF-8, or Latin-1 if they aren't.
func decodeLineBytes(line []byte) string {
	if utf8.Valid(line) {
		return string(line)
	}
	runes := make([]rune, len(line))
	for index, value := range line {
		runes[index] = rune(value)
	}
	return string(runes)
}

// GetRaw is the first header of that name as written.
func (headers Headers) GetRaw(name string) (string, bool) {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header.RawValue, true
		}
	}
	return "", false
}

// Get is the first header of that name with encoded words decoded.
func (headers Headers) Get(name string) (string, bool) {
	raw, found := headers.GetRaw(name)
	if !found {
		return "", false
	}
	return decodeWords(raw), true
}

var wordDecoder = &mime.WordDecoder{CharsetReader: charsetReader}

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	encoding, err := htmlindex.Get(charset)
	if err != nil {
		return input, nil
	}
	return encoding.NewDecoder().Reader(input), nil
}

// decodeWords decodes RFC 2047 encoded words, leaving broken ones as written.
func decodeWords(text string) string {
	if !strings.Contains(text, "=?") {
		return text
	}
	decoded, err := wordDecoder.DecodeHeader(text)
	if err != nil {
		return text
	}
	return decoded
}

// ContentType is a Content-Type header: lowercase type and subtype.
type ContentType struct {
	Type       string
	Subtype    string
	Parameters map[string]string
}

func (contentType ContentType) Is(kind string, subtype string) bool {
	return contentType.Type == kind && contentType.Subtype == subtype
}

// ParseContentType reads "type/subtype; name=value"; no header means text/plain.
func ParseContentType(text string) ContentType {
	contentType := ContentType{Type: "text", Subtype: "plain", Parameters: parseParameters(text)}
	value := strings.ToLower(strings.TrimSpace(strings.SplitN(text, ";", 2)[0]))
	if kind, subtype, found := strings.Cut(value, "/"); found && kind != "" {
		contentType.Type = strings.TrimSpace(kind)
		contentType.Subtype = strings.TrimSpace(subtype)
	} else if value != "" {
		contentType.Type = value
		contentType.Subtype = ""
	}
	return contentType
}

// parseParameters reads the "; name=value" list after a header's value,
// with RFC 2231 continuations and charsets.
func parseParameters(text string) map[string]string {
	parameters := map[string]string{}
	continued := map[string][]string{}
	continuedEncoded := map[string]bool{}
	_, rest, found := strings.Cut(text, ";")
	if !found {
		return parameters
	}
	for _, item := range splitOutsideQuotes(rest, ';') {
		name, value, found := strings.Cut(item, "=")
		if !found {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = unquote(strings.TrimSpace(value))
		if base, number, isContinued := strings.Cut(name, "*"); isContinued {
			encoded := strings.HasSuffix(number, "*") || number == ""
			number = strings.TrimSuffix(number, "*")
			index := 0
			for _, digit := range number {
				index = index*10 + int(digit-'0')
			}
			for len(continued[base]) <= index {
				continued[base] = append(continued[base], "")
			}
			continued[base][index] = value
			if encoded && index == 0 {
				continuedEncoded[base] = true
			}
			continue
		}
		parameters[name] = value
	}
	for name, pieces := range continued {
		joined := strings.Join(pieces, "")
		if continuedEncoded[name] {
			joined = decodeExtendedValue(joined)
		}
		parameters[name] = joined
	}
	return parameters
}

// decodeExtendedValue reads RFC 2231's charset'language'percent-encoded.
func decodeExtendedValue(value string) string {
	parts := strings.SplitN(value, "'", 3)
	if len(parts) != 3 {
		return value
	}
	unescaped, err := url.PathUnescape(parts[2])
	if err != nil {
		return value
	}
	return DecodeCharset([]byte(unescaped), parts[0])
}

func splitOutsideQuotes(text string, separator byte) []string {
	var items []string
	inQuotes := false
	start := 0
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case '"':
			inQuotes = !inQuotes
		case separator:
			if !inQuotes {
				items = append(items, text[start:index])
				start = index + 1
			}
		}
	}
	return append(items, text[start:])
}

func unquote(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
		value = strings.ReplaceAll(value, `\"`, `"`)
		value = strings.ReplaceAll(value, `\\`, `\`)
	}
	return value
}

func decodeTransferEncoding(body []byte, encoding string) []byte {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		cleaned := make([]byte, 0, len(body))
		for _, value := range body {
			if value != '\r' && value != '\n' && value != ' ' && value != '\t' {
				cleaned = append(cleaned, value)
			}
		}
		// Room for data whose final "=" signs are missing, too.
		decoded := make([]byte, base64.RawStdEncoding.DecodedLen(len(cleaned)))
		count, err := base64.StdEncoding.Decode(decoded, cleaned)
		if err != nil {
			count, _ = base64.RawStdEncoding.Decode(decoded, bytes.TrimRight(cleaned, "="))
		}
		return decoded[:count]
	case "quoted-printable":
		decoded, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body)))
		if err != nil && len(decoded) == 0 {
			return body
		}
		return decoded
	}
	return body
}

// DecodeCharset turns text in the named charset into UTF-8; unknown
// charsets are read as UTF-8, or Latin-1 when that isn't valid.
func DecodeCharset(contents []byte, charset string) string {
	charset = strings.ToLower(strings.TrimSpace(charset))
	if charset == "" || charset == "utf-8" || charset == "us-ascii" || charset == "utf8" {
		if utf8.Valid(contents) {
			return string(contents)
		}
		charset = "windows-1252"
	}
	if charset == "utf-16" {
		decoded, err := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(contents)
		if err == nil {
			return string(decoded)
		}
	}
	encoding, err := htmlindex.Get(charset)
	if err != nil {
		return decodeLineBytes(contents)
	}
	decoded, err := encoding.NewDecoder().Bytes(contents)
	if err != nil {
		return decodeLineBytes(contents)
	}
	return string(decoded)
}

func parseMessageIDs(text string) []string {
	var ids []string
	for {
		start := strings.IndexByte(text, '<')
		if start < 0 {
			break
		}
		end := strings.IndexByte(text[start:], '>')
		if end < 0 {
			break
		}
		if id := strings.TrimSpace(text[start+1 : start+end]); id != "" {
			ids = append(ids, id)
		}
		text = text[start+end+1:]
	}
	if ids == nil {
		for _, word := range strings.Fields(text) {
			if strings.Contains(word, "@") {
				ids = append(ids, word)
			}
		}
	}
	return ids
}
