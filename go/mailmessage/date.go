package mailmessage

import (
	"regexp"
	"strings"
	"time"
)

var dateLayouts = []string{
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"Mon, 2 Jan 2006 15:04 -0700",
	"2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04 -0700",
	"Mon, 2 Jan 06 15:04:05 -0700",
	"2 Jan 06 15:04:05 -0700",
	"Mon, 2 January 2006 15:04:05 -0700",
	"Mon Jan 2 15:04:05 2006",
	"Mon, 2 Jan 2006 15:04:05",
	"2 Jan 2006 15:04:05",
	time.RFC3339,
}

var (
	dateComment     = regexp.MustCompile(`\([^)]*\)`)
	repeatedSpaces  = regexp.MustCompile(`\s+`)
	zoneAfterOffset = regexp.MustCompile(`([+-]\d{4})\s+\S+$`)
)

// ParseDate reads a Date header as mail really writes it.
func ParseDate(text string) (time.Time, bool) {
	text = dateComment.ReplaceAllString(text, "")
	text = repeatedSpaces.ReplaceAllString(strings.TrimSpace(text), " ")
	text = zoneAfterOffset.ReplaceAllString(text, "$1")
	text = strings.Replace(text, " GMT", " +0000", 1)
	text = strings.Replace(text, " UT", " +0000", 1)
	text = strings.Replace(text, " UTC", " +0000", 1)
	text = strings.Replace(text, "+0000C", "+0000", 1)
	for _, layout := range dateLayouts {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
