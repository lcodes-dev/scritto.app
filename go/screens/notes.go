package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"scritto/core"
)

var (
	notesScreen     *ui.Signal[core.NotesScreen]
	typedNoteSearch *ui.Signal[string]
	shownNote       *ui.Signal[*core.NoteDetail]
	followUpsPutOff *ui.Signal[[]string]
)

func resetNotesState() {
	notesScreen = screenSignal(core.NotesScreen{})
	typedNoteSearch = screenSignal("")
	shownNote = screenSignal[*core.NoteDetail](nil)
	followUpsPutOff = screenSignal([]string{})
}

func readNotesPageAgain() {
	readNotesScreen()
	if note := shownNote.Peek(); note != nil {
		if detail, err := store.scritto.ReadNoteDetail(note.NoteID); err == nil && detail != nil {
			// The editor keeps its own text; only what is around it is read again.
			detail.Document = note.Document
			shownNote.Set(detail)
		} else {
			closeNote()
		}
	}
}

func readNotesScreen() {
	screen, err := store.scritto.ReadNotesScreen(typedNoteSearch.Peek())
	if err != nil {
		reportProblem(err)
		return
	}
	notesScreen.Set(screen)
}

func searchNotes(search string) {
	typedNoteSearch.Set(search)
	readNotesScreen()
}

// showNote shows the note in the editor of the Notes page.
func showNote(noteID string) {
	if store.page.Peek() != notesPage {
		store.goToPage(notesPage)
	}
	detail, err := store.scritto.ReadNoteDetail(noteID)
	reportProblem(err)
	shownNote.Set(detail)
	if detail == nil {
		store.shownNoteID.Set("")
	} else {
		store.shownNoteID.Set(detail.NoteID)
	}
}

func closeNote() {
	shownNote.Set(nil)
	store.shownNoteID.Set("")
}

func saveNote(noteID string, document string) {
	reportProblem(store.scritto.SaveNote(noteID, document))
	readNotesScreen()
}

// notesView is one centred list grouped by date, like To-do; a note opens in place in it.
// A note's checklist items and "TODO:" lines are to-dos, and a note about an email links back to it.
func notesView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Notes", func() string { return itoa(notesScreen.Get().NoteCount) }, func() {
			button("New note", func() { startNote(nil, "") }, buttonOptions{shortLabel: "Note", icon: "add"})
		})
		ui.ScrollView().TrackScroll(keptScroll("notes-list")).Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(columnWidth+48), s.AlignSelf(s.Center), s.Padding(16, 24, 40, 24)).Children(func() {
				noteSearchField()
				ui.For(func() []noteItem { return noteItems(notesScreen.Get().Groups, shownNoteIDOrEmpty()) }, noteItemKey, noteItemView)
				ui.Show(func() bool { return len(notesScreen.Get().Groups) == 0 }, func() {
					ui.Dynamic(func() {
						if typedNoteSearch.Get() != "" {
							emptyState("note", "No note has these words", "")
							return
						}
						emptyState("note", "No notes yet", "Start one with Note, or from an email or an event.")
					})
				})
			})
		})
	})
}

func shownNoteIDOrEmpty() string {
	if note := shownNote.Get(); note != nil {
		return note.NoteID
	}
	return ""
}

type noteItem struct {
	kind    string
	title   string
	count   int
	row     core.NoteRow
	isFirst bool
	isLast  bool
}

func noteItems(groups []core.NoteGroup, openNoteID string) []noteItem {
	var items []noteItem
	for _, group := range groups {
		items = append(items, noteItem{kind: "label", title: group.Title, count: len(group.Rows)})
		for index, row := range group.Rows {
			if row.NoteID == openNoteID {
				// Only the id: a row changed by the note's own saving would make the editor anew and lose what is typed.
				items = append(items, noteItem{kind: "open", row: core.NoteRow{NoteID: row.NoteID}})
				continue
			}
			isFirst := index == 0 || group.Rows[index-1].NoteID == openNoteID
			isLast := index == len(group.Rows)-1 || group.Rows[index+1].NoteID == openNoteID
			items = append(items, noteItem{kind: "row", row: row, isFirst: isFirst, isLast: isLast})
		}
	}
	return items
}

func noteItemKey(item noteItem) string {
	switch item.kind {
	case "open":
		return "open " + item.row.NoteID
	case "label":
		return "label " + item.title + " " + itoa(item.count)
	}
	return wholeKey(item)
}

func noteItemView(item noteItem) {
	switch item.kind {
	case "label":
		todoGroupLabel(item.title, item.count, false, "")
	case "open":
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				note := shownNote.Get()
				if note == nil || !note.CallHasEnded || note.Email == nil {
					return
				}
				for _, putOff := range followUpsPutOff.Get() {
					if putOff == note.NoteID {
						return
					}
				}
				draftFollowUpStrip(note.NoteID, *note.Email)
			})
			openItemCard(noteEditor)
		})
	default:
		noteRowView(item.row, item.isFirst, item.isLast)
	}
}

func noteSearchField() {
	typed := ui.NewSignal(typedNoteSearch.Peek())
	whenChanged(typed, searchNotes)
	ui.Row().Style(s.Height(44), s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.muted), s.Padding(0, 16)).Children(func() {
		icon("filter", 15, colors.faint)
		ui.TextInputBase(typed).Placeholder("Filter notes").Label("Filter notes").Style(s.Height(32), s.Grow(1), s.FontSize(13.5),
			s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
	})
}

// draftFollowUpStrip: once the call a note was taken in is over, draft the follow-up to the email it came from.
func draftFollowUpStrip(noteID string, email core.SourceEmail) {
	ui.Row().Style(s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card),
		s.Padding(10, 16)).Children(func() {
		icon("sparkle", 15, colors.foreground)
		ui.Row().Style(s.Grow(1), s.Wrap(true), s.GapX(4)).Children(func() {
			ui.Text("The call ended.").Style(textStyle(13, colors.foreground), s.FontWeight(s.Semibold))
			ui.Text("Draft the follow-up to " + strings.Split(email.SenderName, " ")[0] + " from this note?").Style(textStyle(13, colors.mutedForeground))
		})
		button("Not now", func() { followUpsPutOff.Set(append(append([]string{}, followUpsPutOff.Peek()...), noteID)) }, buttonOptions{look: quiet})
		button("Draft reply", func() {
			store.showConversation(email.ConversationID)
			draftReplyWithAiApp(email.ConversationID)
		}, buttonOptions{look: primary})
	})
}

func noteRowView(row core.NoteRow, isFirst bool, isLast bool) {
	bottom := float32(0)
	corners := []float32{0, 0, 0, 0}
	if isFirst {
		corners[0], corners[1] = 14, 14
	}
	if isLast {
		bottom = 1
		corners[2], corners[3] = 14, 14
	}
	ui.ButtonBase().Label(row.Title).OnClick(func() { showNote(row.NoteID) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(10, 16), s.MinHeight(60),
		s.BorderWidth(1, 1, bottom, 1), s.BorderColor(colors.border), s.Radius(corners[0], corners[1:]...), s.Background(colors.card),
		s.Hover(s.Background(colors.muted)), s.Dynamic(func() s.Attr {
			if shownNote.Get() != nil {
				return s.Opacity(0.6)
			}
			return s.Opacity(1)
		}),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Spans(titleSpans(row.Title)).Style(textStyle(14, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true))
			if row.Preview != "" {
				ui.Text(row.Preview).Style(textStyle(13, colors.mutedForeground), s.SingleLine(true))
			}
			if row.EmailSender != "" || row.TodosLabel != "" {
				ui.Row().Style(s.Gap(10), s.PaddingTop(2)).Children(func() {
					if row.EmailSender != "" {
						ui.Row().Style(s.Gap(4)).Children(func() {
							icon("mail", 12, colors.mutedForeground)
							ui.Text(row.EmailSender).Style(textStyle(12, colors.mutedForeground))
						})
					}
					if row.TodosLabel != "" {
						ui.Row().Style(s.Gap(4)).Children(func() {
							icon("todo", 12, colors.faint)
							ui.Text(row.TodosLabel).Style(textStyle(12, colors.mutedForeground))
						})
					}
				})
			}
		})
		ui.Text(row.TimeLabel).Style(textStyle(12.5, colors.mutedForeground))
	})
}

func noteEditorTheme() *richtext.Theme {
	theme := editorTheme()
	theme.Checkbox = colors.primary
	theme.Checkmark = colors.primaryForeground
	theme.QuoteBar = colors.primary
	theme.QuoteText = colors.foreground
	theme.Headings[0] = richtext.HeadingStyle{Size: 24.0 / 14.5, Weight: 600, Bottom: 0.5}
	theme.Headings[1] = richtext.HeadingStyle{Size: 17.0 / 14.5, Weight: 600, Top: 0.8, Bottom: 0.25}
	theme.Headings[2] = richtext.HeadingStyle{Size: 15.0 / 14.5, Weight: 600, Top: 0.5}
	return theme
}

// noteEditor is a note in the rich text editor: headings, bullets, checklists, bold, italic and highlight.
// It saves a moment after each change; its checklist and "TODO:" lines are to-dos.
func noteEditor() {
	first := shownNote.Peek()
	noteID := first.NoteID
	doc := richtext.NewDocument(noteEditorText(first.Document))
	saveSoon, saveNow := saveAfterTypingPauses(func() { saveNote(noteID, noteDocument(doc.Text())) })
	formatting := ui.NewMemoFunc(doc.Formatting, func(one, other richtext.Formatting) bool { return one == other })
	paragraph := func() richtext.ParagraphStyle { return formatting.Get().Paragraph }
	run := func(change func()) func() {
		return func() {
			change()
			saveSoon()
		}
	}
	toggleHighlight := func() {
		isOn := formatting.Peek().Attributes.Tag == highlightTag
		doc.Format(func(attributes *richtext.Attributes) {
			if isOn {
				attributes.Background, attributes.Tag = s.Color{}, ""
			} else {
				attributes.Background, attributes.Tag = highlightColour(), highlightTag
			}
		})
	}
	separator := func() { ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 4), s.Background(colors.border)) }
	ui.Column().Style(s.Gap(12), s.Padding(20, 24, 20, 32)).Children(func() {
		// The header: the formatting buttons in the middle, as in the email editor, and Close; below it, what the note is tied to.
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Basis(0))
			ui.Row().Style(s.Gap(2)).Children(func() {
				editorButton("Bold (⌘B)", "B", "", s.FontWeight(s.Bold), func() bool { return formatting.Get().Bold == richtext.FormatOn }, run(doc.ToggleBold))
				editorButton("Italic (⌘I)", "I", "", s.Italic(true), func() bool { return formatting.Get().Italic == richtext.FormatOn }, run(doc.ToggleItalic))
				editorButton("Highlight", "H", "", s.Of(s.FontWeight(s.Semibold), s.Background(colors.warnSoft), s.Radius(3), s.Padding(0, 4)),
					func() bool { return formatting.Get().Attributes.Tag == highlightTag }, run(toggleHighlight))
				separator()
				editorButton("Heading", "H", "", s.FontWeight(s.Semibold), func() bool { return paragraph().Heading == 2 }, run(func() {
					if paragraph().Heading == 2 {
						doc.SetHeading(0)
					} else {
						doc.SetHeading(2)
					}
				}))
				editorButton("Body text", "Aa", "", s.FontWeight(s.Semibold), func() bool { return paragraph().Heading == 0 && paragraph().List == richtext.NoList },
					run(func() {
						doc.SetHeading(0)
						if list := paragraph().List; list != richtext.NoList {
							doc.ToggleList(list)
						}
					}))
				separator()
				editorButton("Bullets", "", "list", s.Of(), func() bool { return paragraph().List == richtext.Bullets }, run(func() { doc.ToggleList(richtext.Bullets) }))
				editorButton("Checklist", "", "todo", s.Of(), func() bool { return paragraph().List == richtext.Tasks }, run(func() { doc.ToggleList(richtext.Tasks) }))
			})
			ui.Row().Style(s.Grow(1), s.Basis(0), s.Justify(s.End)).Children(func() {
				button("Close", closeNote, buttonOptions{icon: "close", look: quiet, hideLabel: true})
			})
		})
		ui.Dynamic(func() {
			note := shownNote.Get()
			if note == nil || (note.Email == nil && len(note.Events) == 0) {
				return
			}
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.GapY(6)).Children(func() {
				for _, event := range note.Events {
					linkedPart("calendar", event.Title+" "+event.Detail, func() { store.openLinked(func() { showEvent(event.ID) }) })
				}
				if email := note.Email; email != nil {
					linkedPart("mail", email.Subject, func() { store.openLinked(func() { store.showConversation(email.ConversationID) }) })
				}
			})
		})
		ui.Box().Style(s.MinHeight(160)).Children(func() {
			richtext.EditorBase(doc, richtext.EditorOptions{Label: "Note text", Placeholder: "Write, or start a line with “TODO:”", Font: sansFont,
				FontSize: 14.5, LineHeight: 22.0 / 14.5, Theme: noteEditorTheme(), OnChange: saveSoon,
				OnLink: func(address string) { ui.Current().OpenURL(address) }}).Style(s.PaddingBottom(24)).OnFocusLeave(saveNow)
		})
		ui.Row().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(colors.border), s.PaddingTop(10)).Children(func() {
			ui.Text(func() string {
				if note := shownNote.Get(); note != nil {
					return "Changed " + note.ChangedLabel
				}
				return ""
			}).Style(textStyle(12, colors.mutedForeground), s.Grow(1))
			button("Delete", func() { store.perform(core.UserAction{Type: "deleteNote", NoteID: noteID}) }, buttonOptions{icon: "trash", look: danger})
		})
	})
}

// linkedPart is one thing the note is tied to, on the line above it: a press opens it.
func linkedPart(iconName string, title string, onOpen func()) {
	ui.ButtonBase().Label(title).OnClick(onOpen).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Radius(14), s.Padding(0, 10),
		s.Background(colors.muted), s.Hover(s.Background(colors.selected))).Children(func() {
		icon(iconName, 13, colors.mutedForeground)
		ui.Text(title).Style(textStyle(12.5, colors.foreground), s.SingleLine(true))
	})
}
