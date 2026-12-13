package core

import (
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// LinkedPassage is a passage of an email a to-do, note or event was made from.
type LinkedPassage struct {
	Passage string `json:"passage"`
	// Kind is "todo", "note" or "event".
	Kind   string `json:"kind"`
	ItemID string `json:"itemId"`
	Title  string `json:"title"`
}

func linkPassage(runner sqlRunner, messageID string, passage string, kind string, itemID string, now time.Time) error {
	_, err := runner.Exec("INSERT INTO linked_passages (id, message_id, passage, kind, item_id, created_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6)",
		newUlid(), messageID, passage, kind, itemID, now.Unix())
	return err
}

// readLinkedPassages leaves out those whose to-do, note or event was deleted.
func readLinkedPassages(runner sqlRunner, messageID string) ([]LinkedPassage, error) {
	rows, err := runner.Query(`SELECT linked_passages.passage, linked_passages.kind, linked_passages.item_id,
             COALESCE(todos.title, notes.title, events.title, '')
         FROM linked_passages
         LEFT JOIN todos ON linked_passages.kind = 'todo' AND todos.id = linked_passages.item_id AND todos.deleted_at IS NULL
         LEFT JOIN notes ON linked_passages.kind = 'note' AND notes.id = linked_passages.item_id AND notes.deleted_at IS NULL
         LEFT JOIN events ON linked_passages.kind = 'event' AND events.id = linked_passages.item_id AND events.deleted_at IS NULL
         WHERE linked_passages.message_id = ?1 AND COALESCE(todos.id, notes.id, events.id) IS NOT NULL
         ORDER BY linked_passages.created_at`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	passages := []LinkedPassage{}
	for rows.Next() {
		var passage LinkedPassage
		if err := rows.Scan(&passage.Passage, &passage.Kind, &passage.ItemID, &passage.Title); err != nil {
			return nil, err
		}
		passages = append(passages, passage)
	}
	return passages, rows.Err()
}

var addressInText = regexp.MustCompile(`https?://\S+|www\.\S+`)

// TitleFromPassage is a short title for what is made from a passage: its words without web
// addresses, and the site an address goes to: "Prenota qui · prenota.zerocoda.it".
func TitleFromPassage(passage string) string {
	text, site := TitleAndSite(passage)
	if text != "" && site != "" {
		return text + " · " + site
	}
	return text + site
}

// TitleAndSite are a passage's words without web addresses, shortened, and the site its first address goes to.
func TitleAndSite(passage string) (string, string) {
	site := ""
	for _, address := range addressInText.FindAllString(passage, -1) {
		if host := siteOf(address); host != "" && site == "" {
			site = host
		}
	}
	words := strings.Fields(addressInText.ReplaceAllString(passage, " "))
	text := strings.TrimRight(strings.Join(words, " "), ":;,.-–— ")
	return shortenedAtAWord(text, 60), site
}

// AddressPlaces are where the web addresses in a text start and end, counted in letters.
func AddressPlaces(text string) [][2]int {
	places := [][2]int{}
	for _, place := range addressInText.FindAllStringIndex(text, -1) {
		end := place[1]
		for end > place[0] && strings.ContainsRune(".,;:!?)]", rune(text[end-1])) {
			end--
		}
		places = append(places, [2]int{utf8.RuneCountInString(text[:place[0]]), utf8.RuneCountInString(text[:end])})
	}
	return places
}

// siteOf is where an address goes, without "www.", looking through Google's redirects.
func siteOf(address string) string {
	if !strings.HasPrefix(address, "http") {
		address = "https://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	if strings.Contains(parsed.Host, "google.") && parsed.Path == "/url" {
		if target := parsed.Query().Get("q"); target != "" {
			if inner := siteOf(target); inner != "" {
				return inner
			}
		}
	}
	return strings.TrimPrefix(parsed.Hostname(), "www.")
}

func shortenedAtAWord(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most {
		return text
	}
	cut := string(runes[:most])
	if space := strings.LastIndex(cut, " "); space > most/2 {
		cut = cut[:space]
	}
	return strings.TrimRight(cut, ":;,.-–— ") + "…"
}
