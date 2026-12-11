package core

// Rules the person makes: "when the sender contains 'figma.com', archive it".
// They run on every new message in the inbox, right after it is downloaded,
// and on the inbox's mail when a rule is added. A rule's changes sync to the
// mail server like the person's own.

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type choicePair struct{ id, name string }

var ruleFields = []choicePair{{"sender", "Sender"}, {"subject", "Subject"}, {"recipients", "To"}}
var ruleActions = []choicePair{
	{"archive", "Archive it"},
	{"mark_as_read", "Mark it as read"},
	{"trash", "Move it to the trash"},
	{"newsletters", "Put it in Newsletters"},
	{"notifications", "Put it in Notifications"},
}

type RulesScreen struct {
	Rules   []RuleRow    `json:"rules"`
	Fields  []RuleChoice `json:"fields"`
	Actions []RuleChoice `json:"actions"`
}

type RuleRow struct {
	RuleID string `json:"ruleId"`
	// When is "When the sender contains “figma.com”".
	When string `json:"when"`
	// Then is "Archive it".
	Then string `json:"then"`
}

type RuleChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type NewRule struct {
	Field    string `json:"field"`
	Contains string `json:"contains"`
	Action   string `json:"action"`
}

type rule struct{ field, contains, action string }

func nameOf(pairs []choicePair, id string) string {
	for _, pair := range pairs {
		if pair.id == id {
			return pair.name
		}
	}
	return ""
}

func choicesOf(pairs []choicePair) []RuleChoice {
	choices := make([]RuleChoice, 0, len(pairs))
	for _, pair := range pairs {
		choices = append(choices, RuleChoice{ID: pair.id, Name: pair.name})
	}
	return choices
}

func readRulesScreen(runner sqlRunner) (RulesScreen, error) {
	screen := RulesScreen{Rules: []RuleRow{}, Fields: choicesOf(ruleFields), Actions: choicesOf(ruleActions)}
	rows, err := runner.Query("SELECT id, field, contains, action FROM rules ORDER BY created_at, id")
	if err != nil {
		return screen, err
	}
	defer rows.Close()
	for rows.Next() {
		var ruleID, field, contains, action string
		if err := rows.Scan(&ruleID, &field, &contains, &action); err != nil {
			return screen, err
		}
		screen.Rules = append(screen.Rules, RuleRow{
			RuleID: ruleID,
			When:   fmt.Sprintf("When the %s contains “%s”", strings.ToLower(nameOf(ruleFields, field)), contains),
			Then:   nameOf(ruleActions, action),
		})
	}
	return screen, rows.Err()
}

// addRule adds the rule and runs it on the inbox. Returns how many emails it changed.
func addRule(runner sqlRunner, newRule NewRule) (int, error) {
	contains := strings.ToLower(strings.TrimSpace(newRule.Contains))
	if contains == "" {
		return 0, fmt.Errorf("Type what the %s should contain.", strings.ToLower(nameOf(ruleFields, newRule.Field)))
	}
	if nameOf(ruleFields, newRule.Field) == "" || nameOf(ruleActions, newRule.Action) == "" {
		return 0, errors.New("This rule can't be made.")
	}
	if _, err := runner.Exec("INSERT INTO rules (id, field, contains, action, created_at) VALUES (?1, ?2, ?3, ?4, unixepoch())",
		newUlid(), newRule.Field, contains, newRule.Action); err != nil {
		return 0, err
	}
	added := rule{field: newRule.Field, contains: contains, action: newRule.Action}
	inbox, err := queryStrings(runner, `SELECT id FROM messages
         WHERE mailbox = 'inbox' AND account_id NOT IN (SELECT id FROM accounts WHERE archived_at IS NOT NULL)`)
	if err != nil {
		return 0, err
	}
	changedCount := 0
	for _, messageID := range inbox {
		matches, err := ruleMatches(runner, added, messageID)
		if err != nil {
			return changedCount, err
		}
		if matches {
			if err := applyRule(runner, added, messageID); err != nil {
				return changedCount, err
			}
			changedCount++
		}
	}
	return changedCount, nil
}

func removeRule(runner sqlRunner, ruleID string) error {
	_, err := runner.Exec("DELETE FROM rules WHERE id = ?1", ruleID)
	return err
}

// runRulesOnNewMessage runs every rule on a message that just arrived in the inbox.
func runRulesOnNewMessage(runner sqlRunner, messageID string) error {
	rows, err := runner.Query("SELECT field, contains, action FROM rules ORDER BY created_at, id")
	if err != nil {
		return err
	}
	var rules []rule
	for rows.Next() {
		var item rule
		if err := rows.Scan(&item.field, &item.contains, &item.action); err != nil {
			rows.Close()
			return err
		}
		rules = append(rules, item)
	}
	rows.Close()
	for _, item := range rules {
		matches, err := ruleMatches(runner, item, messageID)
		if err != nil {
			return err
		}
		if matches {
			if err := applyRule(runner, item, messageID); err != nil {
				return err
			}
		}
	}
	return nil
}

func ruleMatches(runner sqlRunner, item rule, messageID string) (bool, error) {
	fieldText := "recipients || ' ' || recipient_addresses"
	switch item.field {
	case "sender":
		fieldText = "sender_name || ' ' || sender_address"
	case "subject":
		fieldText = "subject"
	}
	var matches bool
	err := runner.QueryRow("SELECT instr(lower("+fieldText+"), ?2) > 0 FROM messages WHERE id = ?1", messageID, item.contains).Scan(&matches)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return matches, err
}

func applyRule(runner sqlRunner, item rule, messageID string) error {
	switch item.action {
	case "archive":
		return changeByRule(runner, messageID, MoveToMailbox, "archive")
	case "trash":
		return changeByRule(runner, messageID, MoveToMailbox, "trash")
	case "mark_as_read":
		return changeByRule(runner, messageID, SetRead, "true")
	}
	_, err := runner.Exec("UPDATE messages SET bundle_guess = ?2 WHERE id = ?1", messageID, item.action)
	return err
}
