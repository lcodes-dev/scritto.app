package screens

import (
	"time"

	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// popupTrigger looks like a button and opens a popover, which handles the press.
func popupTrigger(label string, iconName string, look buttonLook, isOpen *ui.Signal[bool], hideLabel bool) ui.Element {
	element := ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Padding(0, 10), s.Radius(radius),
		buttonBox(look), s.When(isOpen.Get, s.Background(colors.selected)),
	).Children(func() {
		if iconName != "" {
			icon(iconName, 16, colors.mutedForeground)
		}
		if !hideLabel {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(buttonLabelColor(look)), s.NoWrap(true))
		}
	})
	if hideLabel {
		element.Tooltip(label)
	}
	return element
}

func popoverPanelStyle(width float32) s.Attr {
	return s.Of(s.Width(width), s.Gap(2), s.Radius(12), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.card), s.Padding(6), s.Shadow(s.BoxShadow{Y: 10, Blur: 15, Spread: -3, Color: s.RGBA(0, 0, 0, 0.1)},
			s.BoxShadow{Y: 4, Blur: 6, Spread: -4, Color: s.RGBA(0, 0, 0, 0.1)}))
}

func popoverRow(name string, detail string, dotColour string, onPress func()) {
	label := name
	if detail != "" {
		label = name + ", " + detail
	}
	ui.ButtonBase().Label(label).OnClick(onPress).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Gap(8), s.Radius(6), s.Padding(0, 8),
		s.Hover(s.Background(colors.hover)), s.FocusVisible(s.Background(colors.hover)),
	).Children(func() {
		if dotColour != "" {
			dot(8, s.Hex(dotColour))
		}
		ui.Text(name).Style(textStyle(13, colors.foreground), s.Grow(1))
		ui.Text(detail).Style(textStyle(12, colors.faint))
	})
}

func popoverDivider() {
	ui.Box().Style(s.Margin(4), s.Height(1), s.Background(colors.border))
}

// typedChoice is the time the typed words mean, if any: the core names it after the words.
func typedChoice(words string) *core.LaterChoice {
	name := strings.ToLower(strings.TrimSpace(words))
	for _, choice := range store.scritto.ReadLaterChoices(words) {
		if choice.Name == name {
			return &choice
		}
	}
	return nil
}

// typedTimeChoices is typing a time ("fri 9am", "in 2 days") above the ready-made choices.
func typedTimeChoices(label string, onChoose func(core.LaterChoice)) {
	typed := ui.NewSignal("")
	ui.TextInput(typed).Placeholder("Type a time: fri 9am, in 2 days").
		OnSubmit(func() {
			if choice := typedChoice(typed.Peek()); choice != nil {
				onChoose(*choice)
			}
		}).Label(label).AutoFocus().Style(s.MarginBottom(4), s.Height(32), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(0, 8), s.FontSize(13), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
	ui.For(func() []core.LaterChoice { return store.scritto.ReadLaterChoices(typed.Get()) }, wholeKey[core.LaterChoice], func(choice core.LaterChoice) {
		popoverRow(choice.Name, choice.TimeLabel, "", func() { onChoose(choice) })
	})
}

// laterPopover puts the conversation off until a preset time, a typed one, or a picked day and time.
func laterPopover(conversationID string, look buttonLook) {
	isOpen := ui.NewSignal(false)
	choose := func(choice core.LaterChoice) {
		isOpen.Set(false)
		store.putConversationOff(conversationID, choice)
	}
	trigger := popupTrigger("Later", "later", look, isOpen, false)
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(280))
		typed := ui.NewSignal("")
		ui.TextInput(typed).Placeholder("tomorrow 3pm, in 2 hours, tra 2 minuti").
			OnSubmit(func() {
				if choice := typedChoice(typed.Peek()); choice != nil {
					choose(*choice)
				}
			}).Label("Type when it comes back").AutoFocus().Style(s.MarginBottom(4), s.Height(32), s.Radius(radius), s.BorderWidth(1),
			s.BorderColor(colors.border), s.Background(colors.background), s.Padding(0, 8), s.FontSize(13), s.TextColor(colors.foreground),
			s.PlaceholderColor(colors.faint))
		ui.For(func() []core.LaterChoice { return laterMenuChoices(typed.Get()) }, wholeKey[core.LaterChoice], func(choice core.LaterChoice) {
			popoverRow(choice.Name, choice.TimeLabel, "", func() { choose(choice) })
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// laterMenuChoices: the typed time when the words make one, otherwise Later today and Tomorrow.
func laterMenuChoices(typed string) []core.LaterChoice {
	choices := store.scritto.ReadLaterChoices(typed)
	if strings.TrimSpace(typed) != "" {
		if choice := typedChoice(typed); choice != nil {
			return []core.LaterChoice{*choice}
		}
		return nil
	}
	return choices[:min(2, len(choices))]
}

func (store *appStore) putConversationOff(conversationID string, choice core.LaterChoice) {
	store.performAndClose(core.UserAction{Type: "putConversationOffUntil", ConversationID: conversationID, Until: choice.Until, TimeLabel: choice.TimeLabel})
}

// pickedDayAndTime is a day on a month calendar plus a time, as the other way to pick a time.
func pickedDayAndTime(timeLabel string, onChoose func(core.LaterChoice)) {
	now := ui.Current().Now()
	calendarDay := ui.NewSignal(now)
	pickedDay := ui.NewSignal("")
	pickedTime := ui.NewSignal(time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location()))
	ui.Effect(func() {
		if day := calendarDay.Get(); day != now {
			pickedDay.Set(day.Format("2006-01-02"))
		}
	})
	pickedChoice := func() *core.LaterChoice {
		if pickedDay.Get() == "" {
			return nil
		}
		return typedChoice(pickedDay.Get() + " " + pickedTime.Get().Format("15:04"))
	}
	ui.Calendar(calendarDay).Label("Pick a day")
	ui.Row().Style(s.Gap(8), s.Padding(4, 4, 0, 4)).Children(func() {
		ui.Text("At").Style(textStyle(13, colors.mutedForeground))
		ui.TimeInput(pickedTime).Label(timeLabel)
		ui.Spacer()
		ui.Dynamic(func() {
			if choice := pickedChoice(); choice != nil {
				button(choice.TimeLabel, func() { onChoose(*choice) }, buttonOptions{look: confirm})
			}
		})
	})
}
