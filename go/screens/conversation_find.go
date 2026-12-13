package screens

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// conversationFinding is what the find field of an open conversation looks for: words, and typed
// filters like the inbox's (from:, to:, is:unread, has:attachment, on:, after:, before:).
// Emails that don't match are greyed out.
type conversationFinding struct {
	text string
	tags []core.FilterTag
}

func (finding conversationFinding) isOn() bool {
	return finding.text != "" || len(finding.tags) > 0
}

var conversationFind *ui.Signal[conversationFinding]

// foundMessageIDs are the conversation's emails with the find field's words in their own text, not in what they quote.
var foundMessageIDs *ui.Signal[[]string]

// conversationFindInput is the find field, which Cmd+F focuses.
var conversationFindInput ui.Element

func resetConversationFind() {
	conversationFind = screenSignal(conversationFinding{})
	foundMessageIDs = screenSignal([]string{})
	conversationFindInput = ui.Element{}
}

func focusConversationFind() {
	if shownConversation() != nil && conversationFindInput != (ui.Element{}) {
		conversationFindInput.Focus()
	}
}

// matchesConversationFind: the email has the words and is what each typed filter asks for.
func matchesConversationFind(message core.ConversationMessage) bool {
	finding := conversationFind.Get()
	for _, tag := range finding.tags {
		if !message.MatchesFilter(tag, time.Now()) {
			return false
		}
	}
	if strings.TrimSpace(finding.text) != "" {
		return slices.Contains(foundMessageIDs.Get(), message.MessageID)
	}
	return true
}

func changeConversationFind(change func(finding *conversationFinding)) {
	finding := conversationFind.Peek()
	finding.tags = slices.Clone(finding.tags)
	change(&finding)
	conversationFind.Set(finding)
}

// conversationFindSuggestions are offered under the find field: the conversation's own people for
// from: and to:, and the inbox's keys and dates for the rest.
func conversationFindSuggestions(typed string) []core.FilterSuggestion {
	key, value, hasKey := strings.Cut(strings.TrimSpace(typed), ":")
	key = strings.ToLower(key)
	if hasKey && (key == "from" || key == "to") {
		suggestions := []core.FilterSuggestion{}
		seen := []string{}
		add := func(name string, address string) {
			address = strings.ToLower(address)
			wanted := strings.ToLower(value)
			if slices.Contains(seen, address) || !strings.Contains(strings.ToLower(name+" "+address), wanted) {
				return
			}
			seen = append(seen, address)
			suggestions = append(suggestions, core.FilterSuggestion{Group: "People in this conversation", Key: key, Value: address,
				Shown: name, Title: name, Detail: address})
		}
		for _, message := range shown().Messages {
			if key == "from" {
				add(message.SenderName, message.SenderAddress)
			} else {
				for _, address := range message.Addresses[1:] {
					add(address, address)
				}
			}
		}
		return suggestions
	}
	found, err := store.scritto.SuggestFilters(typed)
	reportProblem(err)
	kept := []core.FilterSuggestion{}
	for _, suggestion := range found {
		if (suggestion.Key == "from" || suggestion.Key == "to") && suggestion.Value != "" {
			continue
		}
		kept = append(kept, suggestion)
	}
	return kept
}

// conversationFindField is in the conversation's header, like the inbox's filter field: words to find,
// and typed filters that become chips.
func conversationFindField() {
	typed := ui.NewSignal("")
	suggestions := ui.NewSignalFunc([]core.FilterSuggestion{}, func(one, other []core.FilterSuggestion) bool { return slices.Equal(one, other) })
	highlighted := ui.NewSignal(0)
	suggestionsOpen := ui.NewSignal(false)
	ui.Effect(func() {
		text := typed.Get()
		found := []core.FilterSuggestion{}
		if strings.TrimSpace(text) != "" {
			found = ui.Untrack(func() []core.FilterSuggestion { return conversationFindSuggestions(text) })
		}
		suggestions.Set(found)
		highlighted.Set(0)
		suggestionsOpen.Set(len(found) > 0)
		words := text
		if isTypingAKey(text) {
			words = ""
		}
		changeConversationFind(func(finding *conversationFinding) { finding.text = words })
		foundIDs, err := store.scritto.FindInConversation(shown().ConversationID, words)
		reportProblem(err)
		foundMessageIDs.Set(append([]string{}, foundIDs...))
		ui.Untrack(func() bool { openFoundMessages(foundIDs); return true })
	})
	ui.Effect(func() {
		if !conversationFind.Get().isOn() && typed.Peek() != "" {
			typed.Set("")
		}
	})
	closeWithEscape(func() bool { return conversationFind.Peek().isOn() }, func() { conversationFind.Set(conversationFinding{}) })
	addTag := func(tag core.FilterTag) {
		typed.Set("")
		suggestionsOpen.Set(false)
		changeConversationFind(func(finding *conversationFinding) {
			if !slices.ContainsFunc(finding.tags, func(other core.FilterTag) bool { return other.Key == tag.Key && other.Value == tag.Value }) {
				finding.tags = append(finding.tags, tag)
			}
		})
	}
	apply := func(suggestion core.FilterSuggestion) {
		if suggestion.Value == "" {
			typed.Set(suggestion.Key + ":")
			return
		}
		addTag(suggestion.Tag())
	}
	var input ui.Element
	field := ui.Row().Style(s.Height(34), s.Grow(1), s.MinWidth(160), s.MaxWidth(520), s.Align(s.Center), s.Gap(6), s.Padding(0, 6, 0, 10),
		s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control), s.Overflow(s.Clip)).Children(func() {
		icon("search", 14, colors.mutedForeground)
		ui.For(func() []core.FilterTag { return conversationFind.Get().tags }, func(tag core.FilterTag) string { return tag.Key + ":" + tag.Value }, func(tag core.FilterTag) {
			shownValue := tag.Shown
			if shownValue == "" {
				shownValue = tag.Value
			}
			ui.Row().Style(s.Height(24), s.Align(s.Center), s.Gap(4), s.Padding(0, 3, 0, 8), s.Radius(6), s.Background(colors.muted), s.NoShrink(true)).Children(func() {
				ui.Spans([]ui.Span{
					{Text: tag.Key + ": ", Style: s.Of(s.FontWeight(s.Regular), s.TextColor(colors.mutedForeground))},
					{Text: shownValue},
				}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colors.foreground), s.NoWrap(true))
				ui.ButtonBase().Label("Remove "+tag.Key+": "+shownValue).OnClick(func() {
					changeConversationFind(func(finding *conversationFinding) {
						finding.tags = slices.DeleteFunc(finding.tags, func(other core.FilterTag) bool { return other.Key == tag.Key && other.Value == tag.Value })
					})
				}).Style(s.Width(18), s.Height(18), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(colors.hover))).Children(func() {
					icon("close", 11, colors.mutedForeground)
				})
			})
		})
		input = ui.TextInputBase(typed).Placeholder(func() string {
			if len(conversationFind.Get().tags) > 0 {
				return ""
			}
			return "Find in this conversation… try has:attachment"
		}).Label("Find in this conversation").Style(s.Height(28), s.Grow(1), s.MinWidth(60), s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
		conversationFindInput = input
		input.OnKey(func(key ui.KeyEvent) bool {
			shownSuggestions := suggestions.Peek()
			switch {
			case key.Key == ui.KeyDown && key.Mods == 0 && suggestionsOpen.Peek() && len(shownSuggestions) > 0:
				highlighted.Set((highlighted.Peek() + 1) % len(shownSuggestions))
			case key.Key == ui.KeyUp && key.Mods == 0 && suggestionsOpen.Peek() && len(shownSuggestions) > 0:
				highlighted.Set((highlighted.Peek() - 1 + len(shownSuggestions)) % len(shownSuggestions))
			case key.Key == ui.KeyEnter && key.Mods == 0 && suggestionsOpen.Peek() && highlighted.Peek() < len(shownSuggestions):
				apply(shownSuggestions[highlighted.Peek()])
			case key.Key == ui.KeyEnter && key.Mods == 0:
				tag, ok := tagForTyped(typed.Peek())
				if !ok {
					return false
				}
				addTag(tag)
			case key.Key == ui.KeyBackspace && key.Mods == 0 && typed.Peek() == "" && len(conversationFind.Peek().tags) > 0:
				changeConversationFind(func(finding *conversationFinding) { finding.tags = finding.tags[:len(finding.tags)-1] })
			case key.Key == ui.KeyEscape && suggestionsOpen.Peek():
				suggestionsOpen.Set(false)
			default:
				return false
			}
			return true
		})
		ui.Show(func() bool { return conversationFind.Get().isOn() }, func() {
			ui.Text(func() string {
				matching := 0
				for _, message := range shown().Messages {
					if matchesFilters(message) {
						matching++
					}
				}
				return itoa(matching) + " of " + itoa(len(shown().Messages))
			}).Style(textStyle(12.5, colors.faint), s.NoWrap(true))
			ui.ButtonBase().Label("Clear the find").OnClick(func() {
				typed.Set("")
				conversationFind.Set(conversationFinding{})
			}).Style(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Hover(s.Background(colors.muted))).Children(func() {
				icon("close", 12, colors.mutedForeground)
			})
		})
	})
	ui.PopoverBase(field, suggestionsOpen, func(panel ui.Element) {
		panel.Style(s.Width(400), s.Gap(1), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.popover), s.Padding(6),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.08)}), s.Font(sansFont), s.TextColor(colors.foreground))
		ui.Dynamic(func() {
			group := ""
			for index, suggestion := range suggestions.Get() {
				if suggestion.Group != group {
					group = suggestion.Group
					ui.Text(group).Style(s.Padding(6, 8, 4, 8), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colors.mutedForeground))
				}
				suggestionRow(suggestion, func() bool { return highlighted.Get() == index }, func() {
					apply(suggestion)
					input.Focus()
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// openFoundMessages opens the emails the find field's words are in, so the words show.
func openFoundMessages(found []string) {
	if len(found) == 0 {
		return
	}
	ids := slices.Clone(openMessageIDs.Peek())
	for _, id := range found {
		if !slices.Contains(ids, id) {
			readMessage(id)
			ids = append(ids, id)
		}
	}
	openMessageIDs.Set(ids)
}
