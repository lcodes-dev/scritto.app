package core

import "time"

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
