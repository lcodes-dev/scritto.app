package screens

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"scritto/core"
)

const saveNoteAfter = 400 * time.Millisecond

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

func init() {
	pageViews[notesPage] = notesView
	pageRefreshers = append(pageRefreshers, func(shown page) {
		if shown != notesPage {
			return
		}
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
	})
	itemNames = append(itemNames, func(shown page) string {
		if note := shownNote.Get(); shown == notesPage && note != nil {
			return note.Title
		}
		return ""
	})
	placeOpeners = append(placeOpeners, func(target place) {
		if target.noteID != "" {
			showNote(target.noteID)
		}
	})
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

// notesView is the list, newest first, in a narrow column, with the picked note open as a page beside it.
// A note's checklist items and "TODO:" lines are to-dos, and a note about an email links back to it.
func notesView() {
	readNotesScreen()
	windowSize := ui.Current().Size()
	isNarrow := func() bool { return windowSize.Get().Width < 860 }
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		pageHeader("Notes", nil, func() {
			button("New note", func() { startNote(nil, "") }, buttonOptions{shortLabel: "Note", icon: "add"})
		})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			ui.ScrollView().Style(s.Width(300), s.NoShrink(true), s.BorderWidth(0, 1, 0, 0), s.BorderColor(colors.border),
				s.When(isNarrow, s.Of(s.Grow(1), s.BorderWidth(0)))).Children(func() {
				ui.Column().Style(s.Gap(2), s.Padding(12, 10, 40, 10)).Children(func() {
					noteSearchField()
					ui.For(func() []core.NoteGroup { return notesScreen.Get().Groups }, wholeKey[core.NoteGroup], func(group core.NoteGroup) {
						ui.Text(group.Title).Role(ui.RoleHeading).Style(textStyle(12, colors.faint), s.FontWeight(s.Medium), s.Padding(16, 10, 4, 10))
						for _, row := range group.Rows {
							noteRowView(row)
						}
					})
					ui.Show(func() bool { return len(notesScreen.Get().Groups) == 0 }, func() {
						ui.Text(func() string {
							if typedNoteSearch.Get() != "" {
								return "No note has these words."
							}
							return "No notes yet. Start one with New note, or from an email."
						}).Style(textStyle(13, colors.mutedForeground), s.TextAlign(s.Center), s.Padding(40, 0))
					})
				})
			})
			ui.Show(func() bool { return !isNarrow() }, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.DynamicOn(func() string {
						if note := shownNote.Get(); note != nil {
							return note.NoteID
						}
						return ""
					}, func(noteID string) {
						if noteID == "" {
							ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(0, 40)).Children(func() {
								icon("note", 26, colors.faint)
								ui.Text("Pick a note").Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
								ui.Text("Checklist items and lines starting with “TODO:” show up in To-do on their own.").Style(
									textStyle(13, colors.mutedForeground), s.TextAlign(s.Center))
							})
							return
						}
						ui.ScrollView().Style(s.Grow(1)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.MaxWidth(740), s.AlignSelf(s.Center), s.Gap(12), s.Padding(28, 32, 40, 32)).Children(func() {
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
								card(noteEditor)
							})
						})
					})
				})
			})
		})
	})
}

func noteSearchField() {
	typed := ui.NewSignal(typedNoteSearch.Peek())
	whenChanged(typed, searchNotes)
	ui.Row().Style(s.MarginBottom(4), s.Height(36), s.Gap(8), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.card), s.Padding(0, 12), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)})).Children(func() {
		icon("search", 16, colors.faint)
		ui.TextInputBase(typed).Placeholder("Search notes").Label("Search notes").Style(s.Height(32), s.Grow(1), s.FontSize(13.5),
			s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint))
	})
}

// draftFollowUpStrip: once the call a note was taken in is over, draft the follow-up to the email it came from.
func draftFollowUpStrip(noteID string, email core.SourceEmail) {
	ui.Row().Style(s.Gap(10), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.card),
		s.Padding(10, 16), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)})).Children(func() {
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

func noteRowView(row core.NoteRow) {
	selected := func() bool { note := shownNote.Get(); return note != nil && note.NoteID == row.NoteID }
	ui.ButtonBase().Label(row.Title).AccessSelected(selected).OnClick(func() { showNote(row.NoteID) }).Style(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(2), s.Radius(radius), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Padding(8, 10),
		s.Hover(s.Background(colors.hover)),
		s.When(selected, s.Of(s.BorderColor(colors.border), s.Background(colors.card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)}))),
	).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text(row.Title).Style(textStyle(13.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1))
			ui.Text(row.TimeLabel).Style(textStyle(12, colors.faint))
		})
		if row.Preview != "" {
			ui.Text(row.Preview).Style(textStyle(12.5, colors.mutedForeground), s.SingleLine(true))
		}
		if row.EmailSender != "" || row.TodosLabel != "" {
			ui.Row().Style(s.Gap(10), s.PaddingTop(2)).Children(func() {
				if row.EmailSender != "" {
					ui.Row().Style(s.Gap(4)).Children(func() {
						icon("mail", 12, colors.primary)
						ui.Text(row.EmailSender).Style(textStyle(12, colors.primarySoftForeground))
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
	var cancelSave func()
	saveNow := func() {
		if cancelSave != nil {
			cancelSave()
			cancelSave = nil
		}
		saveNote(noteID, noteDocument(doc.Text()))
	}
	saveSoon := func() {
		if cancelSave != nil {
			cancelSave()
		}
		cancelSave = ui.Current().After(saveNoteAfter, func() {
			cancelSave = nil
			saveNow()
		})
	}
	ui.OnCleanup(func() {
		if cancelSave != nil {
			saveNow()
		}
	})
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
	ui.Column().Style(s.Gap(12), s.Padding(20, 56, 24, 56)).Children(func() {
		ui.Row().Style(s.AlignSelf(s.End), s.Gap(2), s.Radius(10), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.background), s.Padding(2)).Children(func() {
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
			separator()
			editorButton("Bold", "B", "", s.FontWeight(s.Bold), func() bool { return formatting.Get().Bold == richtext.FormatOn }, run(doc.ToggleBold))
			editorButton("Italic", "I", "", s.Italic(true), func() bool { return formatting.Get().Italic == richtext.FormatOn }, run(doc.ToggleItalic))
			editorButton("Highlight", "H", "", s.Of(s.FontWeight(s.Semibold), s.Background(colors.warnSoft), s.Radius(3), s.Padding(0, 4)),
				func() bool { return formatting.Get().Attributes.Tag == highlightTag }, run(toggleHighlight))
		})
		ui.Dynamic(func() {
			note := shownNote.Get()
			if note == nil || (len(note.Events) == 0 && note.Email == nil) {
				return
			}
			ui.Row().Style(s.Wrap(true), s.GapX(4)).Children(func() {
				for _, event := range note.Events {
					linkedPart("calendar", event.Title+" "+event.Detail, func() { store.openLinked(func() { showEvent(event.ID) }) })
				}
				if email := note.Email; email != nil {
					linkedPart("mail", email.Subject, func() { store.openLinked(func() { store.showConversation(email.ConversationID) }) })
				}
			})
		})
		ui.Box().Style(s.MinHeight(240)).Children(func() {
			richtext.EditorBase(doc, richtext.EditorOptions{Label: "Note", Placeholder: "Write, or start a line with “TODO:”", Font: sansFont,
				FontSize: 14.5, LineHeight: 22.0 / 14.5, Theme: noteEditorTheme(), OnChange: saveSoon,
				OnLink: func(address string) { ui.Current().OpenURL(address) }}).Style(s.PaddingBottom(24)).OnFocusLeave(func() {
				if cancelSave != nil {
					saveNow()
				}
			})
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
	ui.ButtonBase().Label(title).OnClick(onOpen).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Radius(6), s.Padding(2, 4),
		s.Hover(s.Background(colors.hover))).Children(func() {
		icon(iconName, 13, colors.primary)
		ui.Text(title).Style(textStyle(12.5, colors.primary))
	})
}
