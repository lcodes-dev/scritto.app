package core

import (
	"net/url"
	"regexp"
	"strings"
)

// Online meetings found in an event's place or notes, and its notes made calm to read.

var webAddress = regexp.MustCompile(`https?://[^\s<>"\[\]]+[^\s<>"\[\].,;:!?)']`)

type meetingService struct {
	name  string
	hosts []string
	// skippedPaths are addresses of the service that aren't the meeting, such as its options page.
	skippedPaths []string
}

var meetingServices = []meetingService{
	{"Microsoft Teams", []string{"teams.microsoft.com", "teams.live.com"}, []string{"/meetingOptions", "/meetingoptions"}},
	{"Zoom", []string{"zoom.us", "zoomgov.com"}, nil},
	{"Google Meet", []string{"meet.google.com"}, nil},
	{"Webex", []string{"webex.com"}, nil},
	{"Whereby", []string{"whereby.com"}, nil},
	{"Jitsi", []string{"meet.jit.si"}, nil},
	{"FaceTime", []string{"facetime.apple.com"}, nil},
	{"GoTo Meeting", []string{"gotomeeting.com", "meet.goto.com"}, nil},
	{"Amazon Chime", []string{"chime.aws"}, nil},
	{"Skype", []string{"join.skype.com"}, nil},
}

// findMeeting is the first address in the texts that joins an online meeting, and the service's name.
func findMeeting(texts ...string) (address string, service string) {
	for _, text := range texts {
		for _, found := range webAddress.FindAllString(text, -1) {
			parsed, err := url.Parse(found)
			if err != nil {
				continue
			}
			host := strings.ToLower(parsed.Hostname())
			for _, known := range meetingServices {
				if !hostIsOneOf(host, known.hosts) || pathIsOneOf(parsed.Path, known.skippedPaths) {
					continue
				}
				return found, known.name
			}
		}
	}
	return "", ""
}

func hostIsOneOf(host string, hosts []string) bool {
	for _, known := range hosts {
		if host == known || strings.HasSuffix(host, "."+known) {
			return true
		}
	}
	return false
}

func pathIsOneOf(path string, paths []string) bool {
	for _, known := range paths {
		if strings.HasPrefix(path, known) {
			return true
		}
	}
	return false
}

// NotePart is a piece of an event's notes: text, or a link when Address is set.
type NotePart struct {
	Text    string `json:"text"`
	Address string `json:"address"`
}

var (
	// separatorLine is a line drawn with dashes, underscores or Google's "-::~:~::~" pattern.
	separatorLine = regexp.MustCompile(`^[\s\-_=~*.:·•]{5,}$`)
	// pictureInBrackets is "[https://…/signature.jpg]", where a mail program left out a picture.
	pictureInBrackets = regexp.MustCompile(`\[\s*https?://[^\]\s]+\s*\]`)
	labelledAddress   = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	manyEmptyLines    = regexp.MustCompile(`\n{3,}`)
)

// TidyEventNotes drops separator lines and left-out pictures, shows "label<address>" as the label
// linked, and keeps other addresses as short links.
func TidyEventNotes(notes string) []NotePart {
	lines := strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n")
	kept := []string{}
	for _, line := range lines {
		if pictureInBrackets.MatchString(line) {
			line = strings.TrimSpace(pictureInBrackets.ReplaceAllString(line, ""))
		}
		line = strings.TrimRight(line, " \t")
		if separatorLine.MatchString(line) {
			line = ""
		}
		kept = append(kept, line)
	}
	text := strings.TrimSpace(manyEmptyLines.ReplaceAllString(strings.Join(kept, "\n"), "\n\n"))
	parts := []NotePart{}
	addText := func(piece string) { addTextAfter(&parts, piece) }
	rest := text
	for {
		place := labelledAddress.FindStringSubmatchIndex(rest)
		if place == nil {
			addText(rest)
			break
		}
		before := rest[:place[0]]
		address := rest[place[2]:place[3]]
		labelStart := 0
		for _, mark := range []string{"\n", "| ", ": "} {
			if place := strings.LastIndex(before, mark); place >= 0 {
				labelStart = max(labelStart, place+len(mark))
			}
		}
		label := strings.TrimSpace(before[labelStart:])
		if label == "" {
			addText(before)
			label = ShortAddress(address)
		} else {
			addText(before[:labelStart])
		}
		parts = append(parts, NotePart{Text: label, Address: address})
		rest = rest[place[1]:]
	}
	return parts
}

// addTextAfter adds the text, its addresses as links.
func addTextAfter(parts *[]NotePart, piece string) {
	for {
		place := webAddress.FindStringIndex(piece)
		if place == nil {
			*parts = appendText(*parts, piece)
			return
		}
		*parts = appendText(*parts, piece[:place[0]])
		address := piece[place[0]:place[1]]
		*parts = append(*parts, NotePart{Text: ShortAddress(address), Address: address})
		piece = piece[place[1]:]
	}
}

func appendText(parts []NotePart, text string) []NotePart {
	if text == "" {
		return parts
	}
	if last := len(parts) - 1; last >= 0 && parts[last].Address == "" {
		parts[last].Text += text
		return parts
	}
	return append(parts, NotePart{Text: text})
}

// shortAddress is "teams.microsoft.com/meet/3924…": the site and the start of the path.
func ShortAddress(address string) string {
	shown := strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "http://")
	shown = strings.TrimPrefix(shown, "www.")
	if cut := strings.IndexAny(shown, "?#"); cut >= 0 {
		shown = shown[:cut]
	}
	shown = strings.TrimSuffix(shown, "/")
	if runes := []rune(shown); len(runes) > 36 {
		shown = string(runes[:35]) + "…"
	}
	return shown
}
