package screens

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

var unreadTag = core.FilterTag{Key: "is", Value: "unread", Shown: "unread"}

func hasTag(tags []core.FilterTag, key string, value string) bool {
	return slices.ContainsFunc(tags, func(tag core.FilterTag) bool { return tag.Key == key && tag.Value == value })
}

func addFilterTag(tag core.FilterTag) {
	changeFilters(func(filters *core.InboxFilters) {
		if !hasTag(filters.Tags, tag.Key, tag.Value) {
			filters.Tags = append(slices.Clone(filters.Tags), tag)
		}
		filters.SearchText = ""
	})
}

func removeFilterTag(index int) {
	changeFilters(func(filters *core.InboxFilters) {
		if index >= 0 && index < len(filters.Tags) {
			filters.Tags = slices.Delete(slices.Clone(filters.Tags), index, index+1)
		}
	})
}

func toggleUnread() {
	changeFilters(func(filters *core.InboxFilters) {
		if index := slices.IndexFunc(filters.Tags, func(tag core.FilterTag) bool { return tag == unreadTag || (tag.Key == "is" && tag.Value == "unread") }); index >= 0 {
			filters.Tags = slices.Delete(slices.Clone(filters.Tags), index, index+1)
		} else {
			filters.Tags = append(slices.Clone(filters.Tags), unreadTag)
		}
	})
}

// isTypingAKey: "from:an" is a filter being typed, not words to look for.
func isTypingAKey(typed string) bool {
	key, _, found := strings.Cut(strings.TrimSpace(typed), ":")
	if !found || strings.Contains(key, " ") {
		return false
	}
	return slices.ContainsFunc(core.FilterKeys, func(known core.FilterSuggestion) bool { return known.Key == strings.ToLower(key) })
}

// tagForTyped is the filter a typed "key:value" makes when no suggestion is picked.
func tagForTyped(typed string) (core.FilterTag, bool) {
	if !isTypingAKey(typed) {
		return core.FilterTag{}, false
	}
	key, value, _ := strings.Cut(strings.TrimSpace(typed), ":")
	value = strings.TrimSpace(value)
	return core.FilterTag{Key: strings.ToLower(key), Value: value, Shown: value}, value != ""
}

func filterPlaceholder() string {
	filters := store.filters.Get()
	switch {
	case filters.ShowsSpam:
		return "Filter spam…"
	case filters.Bundle != nil:
		return "Filter " + strings.ToLower(inboxScreen.Get().Title) + "…"
	case filters.AccountID != nil:
		return "Filter this account…"
	}
	return "Filter inbox… try from:anna or is:unread"
}

// filterBar is under a mail list's title: the filter field, then toggles for unread mail only,
// done mail too, and spam instead.
func filterBar() {
	ui.Row().Style(s.Height(64), s.NoShrink(true), s.Justify(s.Center), s.BorderWidth(1, 0, 1, 0), s.BorderColor(colors.input)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MaxWidth(columnWidth+48), s.Padding(0, 24), s.Align(s.Center), s.Gap(8)).Children(func() {
			filterField()
			unreadToggle()
			doneToggle()
			spamToggle()
		})
	})
}

func unreadToggle() {
	isOn := func() bool { return hasTag(store.filters.Get().Tags, "is", "unread") }
	count := func() int { return inboxScreen.Get().UnreadConversationCount }
	ui.ButtonBase().Label("Show unread only").Tooltip("Show unread only").AccessSelected(isOn).OnClick(toggleUnread).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.Gap(6), s.Padding(0, 10), s.NoShrink(true), s.Radius(radius),
		s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control), s.Hover(s.Background(colors.muted)),
		s.When(isOn, s.Background(colors.primarySoft)),
	).Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16)).Children(func() {
			icon("mail", 16, colors.mutedForeground)
			ui.Show(func() bool { return count() > 0 }, func() {
				dot(7, colors.primary).Style(s.Position(s.Absolute), s.Top(-2), s.Right(-3))
			})
		})
		ui.Text(func() string { return itoa(count()) }).Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium))
	})
}

// doneToggle shows the done mail too, in the inbox, its bundles and searches alike; the choice is kept.
func doneToggle() {
	// A search finds the done mail too, so Done shows on while something is typed.
	isOn := func() bool {
		filters := store.filters.Get()
		return (filters.ShowsDone || isSearching(filters)) && !filters.ShowsSpam
	}
	filterToggle("Done", "done", "Show done mail too", isOn, func() { showDoneMail(!store.filters.Peek().ShowsDone) })
}

func isSearching(filters core.InboxFilters) bool {
	if filters.SearchText != "" {
		return true
	}
	for _, tag := range filters.Tags {
		switch tag.Key {
		case "from", "to", "before", "after", "on":
			return true
		}
	}
	return false
}

func showDoneMail(showsDone bool) {
	reportProblem(store.scritto.KeepInboxShowsDone(showsDone))
	changeFilters(func(filters *core.InboxFilters) { filters.ShowsDone, filters.ShowsSpam = showsDone, false })
}

// spamToggle lists the spam instead of the rest.
func spamToggle() {
	isOn := func() bool { return store.filters.Get().ShowsSpam }
	filterToggle("Spam", "spam", "Show spam instead", isOn, func() {
		changeFilters(func(filters *core.InboxFilters) { filters.ShowsSpam = !filters.ShowsSpam })
	})
}

func filterToggle(label string, iconName string, hint string, isOn func() bool, onPress func()) {
	ui.ButtonBase().Label(hint).Tooltip(hint).AccessSelected(isOn).OnClick(onPress).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.Gap(6), s.Padding(0, 11), s.NoShrink(true), s.Radius(radius),
		s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control), s.Hover(s.Background(colors.muted)),
		s.When(isOn, s.Of(s.Background(colors.primarySoft), s.BorderColor(colors.primary.Alpha(0.55)))),
	).Children(func() {
		ui.Dynamic(func() {
			colour := colors.mutedForeground
			if isOn() {
				colour = colors.primary
			}
			icon(iconName, 15, colour)
		})
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(colors.mutedForeground),
			s.When(isOn, s.Of(s.FontWeight(s.Semibold), s.TextColor(colors.foreground))))
	})
}

// filterField holds the applied filters as tags, then what is being typed. Plain words filter
// the list as they are typed; "key:" words and dates offer suggestions, picked with ↑ ↓ and ↵.
func filterField() {
	tags := newSuggestedTags(store.filters.Peek().SearchText)
	typed := tags.typed
	keysOpen := ui.NewSignal(false)
	var waitingToSearch *time.Timer
	ui.OnCleanup(func() {
		if waitingToSearch != nil {
			waitingToSearch.Stop()
		}
	})
	context := ui.Current()
	ui.Effect(func() {
		text := typed.Get()
		found, err := store.scritto.SuggestFilters(text)
		reportProblem(err)
		tags.show(found)
		if waitingToSearch != nil {
			waitingToSearch.Stop()
		}
		searchText := text
		if _, isADate := core.ReadFilterDate(text, time.Now()); isTypingAKey(text) || isADate {
			searchText = ""
		}
		if searchText == store.filters.Peek().SearchText {
			return
		}
		waitingToSearch = time.AfterFunc(searchAfterTypingPauses, func() {
			context.Post(func() {
				if text == typed.Peek() && searchText != store.filters.Peek().SearchText {
					changeFilters(func(filters *core.InboxFilters) { filters.SearchText = searchText })
				}
			})
		})
	})
	tags.apply = func(suggestion core.FilterSuggestion) {
		if suggestion.Value == "" {
			typed.Set(suggestion.Key + ":")
			return
		}
		typed.Set("")
		tags.isOpen.Set(false)
		addFilterTag(suggestion.Tag())
	}
	var input ui.Element
	field := ui.Row().Style(s.Height(36), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(0, 8, 0, 4), s.Radius(radius),
		s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control), s.Overflow(s.Clip)).Children(func() {
		keysButton := ui.ButtonBase().Label("Filters you can use").Tooltip("Filters you can use").OnClick(func() { keysOpen.Set(!keysOpen.Peek()) }).Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(1), s.Padding(0, 4, 0, 6), s.Radius(6), s.NoShrink(true),
			s.Hover(s.Background(colors.muted)),
		).Children(func() {
			icon("filter", 15, colors.mutedForeground)
			icon("chevronDown", 10, colors.mutedForeground)
		})
		menuPopover(keysButton, keysOpen, 300, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 8}, func(close func()) {
			ui.Text("Filters you can type").Style(s.Padding(6, 8, 4, 8), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colors.mutedForeground))
			for _, known := range core.FilterKeys {
				suggestionRow(known, func() bool { return false }, func() {
					close()
					tags.apply(known)
					input.Focus()
				})
			}
		})
		ui.For(func() []core.FilterTag { return store.filters.Get().Tags }, tagKey, func(tag core.FilterTag) {
			tagChip(tag, func() {
				removeFilterTag(slices.IndexFunc(store.filters.Peek().Tags, func(other core.FilterTag) bool { return sameTag(other, tag) }))
			})
		})
		input = ui.TextInputBase(typed).Placeholder(func() string {
			if len(store.filters.Get().Tags) > 0 {
				return ""
			}
			return filterPlaceholder()
		}).Label("Filter").Style(s.Height(28), s.Grow(1), s.MinWidth(60), s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
		input.OnKey(func(key ui.KeyEvent) bool {
			return tags.onKey(key, func(tag core.FilterTag) {
				typed.Set("")
				addFilterTag(tag)
			}, func() bool {
				if len(store.filters.Peek().Tags) == 0 {
					return false
				}
				removeFilterTag(len(store.filters.Peek().Tags) - 1)
				return true
			})
		})
		ui.Box().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Show(isReadingInbox.Get, func() {
				ui.Spinner().Label("Searching").Style(s.FontSize(11))
			}, func() {
				ui.Show(func() bool { return typed.Get() != "" || len(store.filters.Get().Tags) > 0 }, func() {
					ui.ButtonBase().Label("Clear filters").OnClick(func() {
						typed.Set("")
						clearFilters()
					}).Style(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(colors.muted))).Children(func() {
						icon("close", 12, colors.mutedForeground)
					})
				})
			})
		})
	})
	tags.popover(field, 440, &input, func(shown []core.FilterSuggestion) string {
		if slices.ContainsFunc(shown, func(suggestion core.FilterSuggestion) bool { return suggestion.Group == "Dates" }) {
			return core.FilterDateHint
		}
		return "Filters you can type: is:unread · has:attachment · before: · after:"
	})
}

// suggestedTags is a field where typed filters become tags, with suggestions under it.
type suggestedTags struct {
	typed       *ui.Signal[string]
	suggestions *ui.Signal[[]core.FilterSuggestion]
	highlighted *ui.Signal[int]
	isOpen      *ui.Signal[bool]
	apply       func(core.FilterSuggestion)
}

func newSuggestedTags(typed string) *suggestedTags {
	return &suggestedTags{typed: ui.NewSignal(typed), suggestions: ui.NewSignalFunc([]core.FilterSuggestion(nil), slices.Equal[[]core.FilterSuggestion]),
		highlighted: ui.NewSignal(0), isOpen: ui.NewSignal(false)}
}

func (field *suggestedTags) show(found []core.FilterSuggestion) {
	field.suggestions.Set(found)
	field.highlighted.Set(0)
	field.isOpen.Set(len(found) > 0)
}

// onKey: the arrows move through the suggestions and Enter takes one; otherwise Enter makes what was
// typed a tag with addTyped, and Backspace in an empty field calls removeLast, false when there's no tag.
func (field *suggestedTags) onKey(key ui.KeyEvent, addTyped func(core.FilterTag), removeLast func() bool) bool {
	shown := field.suggestions.Peek()
	isOpen := field.isOpen.Peek()
	switch {
	case key.Key == ui.KeyDown && key.Mods == 0 && isOpen && len(shown) > 0:
		field.highlighted.Set((field.highlighted.Peek() + 1) % len(shown))
	case key.Key == ui.KeyUp && key.Mods == 0 && isOpen && len(shown) > 0:
		field.highlighted.Set((field.highlighted.Peek() - 1 + len(shown)) % len(shown))
	case key.Key == ui.KeyEnter && key.Mods == 0 && isOpen && field.highlighted.Peek() < len(shown):
		field.apply(shown[field.highlighted.Peek()])
	case key.Key == ui.KeyEnter && key.Mods == 0:
		tag, ok := tagForTyped(field.typed.Peek())
		if !ok {
			return false
		}
		addTyped(tag)
	case key.Key == ui.KeyBackspace && key.Mods == 0 && field.typed.Peek() == "" && removeLast():
	case key.Key == ui.KeyEscape && isOpen:
		field.isOpen.Set(false)
	default:
		return false
	}
	return true
}

// popover lists the suggestions under anchor, in groups; footer, if any, is the line under them.
func (field *suggestedTags) popover(anchor ui.Element, width float32, input *ui.Element, footer func(shown []core.FilterSuggestion) string) {
	ui.PopoverBase(anchor, field.isOpen, func(panel ui.Element) {
		panel.Style(s.Width(width), s.Gap(1), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.popover), s.Padding(6),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.08)}), s.Font(sansFont), s.TextColor(colors.foreground))
		ui.Dynamic(func() {
			shown := field.suggestions.Get()
			group := ""
			for index, suggestion := range shown {
				if suggestion.Group != group {
					group = suggestion.Group
					ui.Text(group).Style(s.Padding(6, 8, 4, 8), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colors.mutedForeground))
				}
				suggestionRow(suggestion, func() bool { return field.highlighted.Get() == index }, func() {
					field.apply(suggestion)
					input.Focus()
				})
			}
			if footer != nil {
				ui.Text(footer(shown)).Style(s.MarginTop(4), s.Padding(8, 8, 4, 8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border),
					s.FontSize(12), s.TextColor(colors.mutedForeground), s.SingleLine(true))
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

func tagKey(tag core.FilterTag) string { return tag.Key + ":" + tag.Value }

func sameTag(one core.FilterTag, other core.FilterTag) bool {
	return one.Key == other.Key && one.Value == other.Value
}

func tagChip(tag core.FilterTag, remove func()) {
	shown := tag.Shown
	if shown == "" {
		shown = tag.Value
	}
	ui.Row().Style(s.Height(24), s.Align(s.Center), s.Gap(4), s.Padding(0, 3, 0, 8), s.Radius(6), s.Background(colors.muted), s.NoShrink(true)).Children(func() {
		ui.Spans([]ui.Span{
			{Text: tag.Key + ": ", Style: s.Of(s.FontWeight(s.Regular), s.TextColor(colors.mutedForeground))},
			{Text: shown},
		}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colors.foreground), s.NoWrap(true))
		ui.ButtonBase().Label("Remove "+tag.Key+": "+shown).OnClick(remove).Style(
			s.Width(18), s.Height(18), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(colors.hover)),
		).Children(func() { icon("close", 11, colors.mutedForeground) })
	})
}

func suggestionRow(suggestion core.FilterSuggestion, isHighlighted func() bool, onPress func()) {
	ui.ButtonBase().Label(suggestion.Title).OnClick(onPress).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Height(34), s.Gap(10), s.Radius(7), s.Padding(0, 8),
		s.Hover(s.Background(colors.hover)), s.When(isHighlighted, s.Background(colors.muted)),
	).Children(func() {
		switch suggestion.Group {
		case "People":
			avatar(suggestion.Title, 22, "")
		case "Dates":
			name := "calendar"
			if suggestion.Key == "after" {
				name = "next"
			} else if suggestion.Key == "before" {
				name = "back"
			}
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(6), s.Background(colors.muted), s.Align(s.Center), s.Justify(s.Center)).
				Children(func() { icon(name, 13, colors.mutedForeground) })
		default:
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(6), s.Background(colors.muted), s.Align(s.Center), s.Justify(s.Center)).
				Children(func() { icon("filter", 12, colors.mutedForeground) })
		}
		ui.Text(suggestion.Title).Style(textStyle(13, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
		if suggestion.Detail != "" {
			ui.Text("· "+suggestion.Detail).Style(textStyle(13, colors.mutedForeground), s.SingleLine(true), s.Grow(1))
		} else {
			ui.Spacer()
		}
		ui.Show(isHighlighted, func() { ui.Text("↵").Style(textStyle(12, colors.mutedForeground)) })
	})
}
