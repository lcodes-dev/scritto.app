package screens

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"scritto/core"
)

// The Blood port shows the same demo mail as the reference pictures. With SCRITTO_BLOOD_DEMO set to a folder,
// TestTakeReferenceScreenshots also writes, for each light picture, what the app was showing in it as JSON:
//
//	SCRITTO_REFERENCE=/tmp/reference SCRITTO_BLOOD_DEMO=/tmp/demo SCRITTO_BLOOD_NOW=2026-12-23T12:01:00Z \
//	  go test ./screens -run 'TestTakeReferenceScreenshots/02-overview'
//
// SCRITTO_BLOOD_NOW is the time the app then believes it is.

// pretendTime sets the core's clock, which only its own tests can reach.
func pretendTime(t *testing.T, scritto *core.Scritto) time.Time {
	wanted := os.Getenv("SCRITTO_BLOOD_NOW")
	if wanted == "" {
		return time.Now()
	}
	now, err := time.Parse(time.RFC3339, wanted)
	if err != nil {
		t.Fatal(err)
	}
	now = now.In(time.Local)
	field := reflect.ValueOf(scritto).Elem().FieldByName("fixedTime")
	*(**time.Time)(unsafe.Pointer(field.UnsafeAddr())) = &now
	return now
}

// saveDemoData writes the values the picture called name shows.
func (camera *referenceCamera) saveDemoData(name string) {
	folder := os.Getenv("SCRITTO_BLOOD_DEMO")
	if folder == "" || camera.look != "light" {
		return
	}
	filters := store.filters.Peek()
	// The Blood app reads the view as a choice, which has to be a known one.
	filters.View = core.InboxViewInbox
	shown := map[string]any{
		"page": store.page.Peek(), "licence": store.licence.Peek(), "sidebar": store.sidebar.Peek(),
		"filters": filters, "confirmation": store.confirmation.Peek(),
	}
	if camera.typed != "" {
		suggestions, err := camera.scritto.SuggestFilters(camera.typed)
		camera.try(err)
		shown["typed"], shown["suggestions"] = camera.typed, suggestions
	}
	if account := store.archivedAccount.Peek(); account != nil {
		shown["archivedAccount"] = *account
	}
	if place := store.previousPlace(); place != nil {
		shown["previousPlace"] = place.name
	}
	if conversation := shownConversation(); conversation != nil {
		shown["conversation"] = camera.demoConversation(conversation)
	}
	switch store.page.Peek() {
	case newSendersPage:
		today := store.today.Peek()
		today.NewSenders = newSendersInOrder()
		shown["today"], shown["sendersDecided"] = today, sendersDecided.Peek()
	case todayPage:
		shown["today"] = store.today.Peek()
	case inboxPage, laterPage, archivedAccountPage:
		shown["inbox"] = inboxScreen.Peek()
	case todoPage:
		// The greeting has the name for the comment box.
		shown["today"] = store.today.Peek()
		shown["todo"], shown["openTodo"], shown["todoListId"], shown["workItem"] = todoScreen.Peek(), shownTodo.Peek(), chosenTodoListID.Peek(), shownWorkItem.Peek()
		typedTodo, err := camera.scritto.ReadTypedTodo(camera.typed)
		camera.try(err)
		shown["typedTodo"] = typedTodo
	case calendarPage:
		shown["calendar"], shown["openEvent"], shown["joinedEvent"], shown["calendarView"] = calendarScreen.Peek(), shownEvent.Peek(), joinedEvent.Peek(), chosenCalendarView.Peek()
	case notesPage:
		shown["notes"], shown["note"] = notesScreen.Peek(), shownNote.Peek()
	case settingsPage, blockedSendersPage, connectionsPage, claudeCodeAndCodexPage:
		shown["settings"], shown["connections"], shown["aiApps"] = store.settings.Peek(), connectionsScreen.Peek(), aiAppsScreen.Peek()
	case rulesPage:
		rules, err := camera.scritto.ReadRulesScreen()
		camera.try(err)
		shown["rules"] = rules.Rules
	case senderAddressesPage:
		addresses, err := camera.scritto.ReadSenderAddressesScreen()
		camera.try(err)
		shown["senderAddresses"] = addresses.Accounts
	}
	if store.paletteIsOpen.Peek() {
		capture, err := camera.scritto.ReadQuickCapture(paletteTyped.Peek())
		camera.try(err)
		shown["capture"] = capture
	}
	camera.writeDemoData(folder, name, shown)
}

// saveDraftDemo writes the email the composer in the picture called name is writing.
func (camera *referenceCamera) saveDraftDemo(name string, draftID string) {
	folder := os.Getenv("SCRITTO_BLOOD_DEMO")
	if folder == "" || camera.look != "light" {
		return
	}
	camera.writeDemoData(folder, name, map[string]any{"draft": readDraftScreen(draftID)})
}

func (camera *referenceCamera) writeDemoData(folder string, name string, shown map[string]any) {
	data, err := json.MarshalIndent(withEmptyLists(reflect.ValueOf(shown)), "", " ")
	if err != nil {
		camera.t.Fatal(err)
	}
	area := filepath.Join(folder, filepath.Base(camera.folder))
	if err := os.MkdirAll(area, 0o755); err != nil {
		camera.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(area, name+".json"), append(data, '\n'), 0o644); err != nil {
		camera.t.Fatal(err)
	}
}

// demoConversation is an open conversation: what the core gives for it, and what is open and found in it.
func (camera *referenceCamera) demoConversation(conversation *core.ConversationScreen) map[string]any {
	read := []core.ShownMessage{}
	dimmed := []string{}
	for _, message := range conversation.Messages {
		if shownMessage, ok := readMessages.Peek()[message.MessageID]; ok {
			shownMessage.LinkedPassages = linkedPassages.Peek()[message.MessageID]
			read = append(read, shownMessage)
		}
		if !matchesFilters(message) {
			dimmed = append(dimmed, message.MessageID)
		}
	}
	senders, err := camera.scritto.ReadReplySenders(conversation.ShownMessage.MessageID)
	camera.try(err)
	todos, err := camera.scritto.ReadTodoScreen(nil)
	camera.try(err)
	return map[string]any{
		"screen": *conversation, "read": read, "openIds": openMessageIDs.Peek(), "withAddresses": messagesWithAddresses.Peek(), "dimmed": dimmed,
		"findText": conversationFind.Peek().text, "findTags": conversationFind.Peek().tags, "suggestions": conversationFindSuggestions(camera.typed),
		"replySenders": senders, "dayChoices": todos.DayChoices,
		"laterChoices": camera.scritto.ReadLaterChoices(""), "typedLaterChoices": camera.scritto.ReadLaterChoices(camera.typed),
	}
}

// withEmptyLists is value as JSON's own kinds, with [] for a list that was never made, which JSON would write as null.
func withEmptyLists(value reflect.Value) any {
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			return nil
		}
		return withEmptyLists(value.Elem())
	case reflect.Slice, reflect.Array:
		list := make([]any, value.Len())
		for index := range list {
			list[index] = withEmptyLists(value.Index(index))
		}
		return list
	case reflect.Map:
		made := map[string]any{}
		for _, key := range value.MapKeys() {
			made[key.String()] = withEmptyLists(value.MapIndex(key))
		}
		return made
	case reflect.Struct:
		made := map[string]any{}
		for index := range value.NumField() {
			field := value.Type().Field(index)
			if field.Anonymous {
				if inside, ok := withEmptyLists(value.Field(index)).(map[string]any); ok {
					for key, one := range inside {
						made[key] = one
					}
				}
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if !field.IsExported() || name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			made[name] = withEmptyLists(value.Field(index))
		}
		return made
	}
	return value.Interface()
}
