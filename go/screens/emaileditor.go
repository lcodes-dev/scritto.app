package screens

import (
	"encoding/base64"
	"html"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"scritto/core"
)

// emailFile is a file to put in an email: its name, MIME type and bytes.
type emailFile struct {
	name        string
	contentType string
	data        []byte
}

// emailEditor is the text of an email being written, with its styling and pictures:
// the quick reply and the composer window use the same editor and buttons.
type emailEditor struct {
	doc      *richtext.Document
	onChange func()
}

// newEmailEditor starts with content (plain text, a paragraph a line, or HTML), the caret at its start.
func newEmailEditor(content string, isHTML bool) *emailEditor {
	text := richtext.Text{}
	if content != "" {
		if isHTML {
			text = richtext.ParseHTML(content)
		} else {
			text = richtext.ParseHTML(textAsHTML(content))
		}
	}
	doc := richtext.NewDocument(text)
	doc.SetSelection(0, 0)
	return &emailEditor{doc: doc}
}

func (editor *emailEditor) setText(content string) {
	editor.doc.SetText(richtext.ParseHTML(textAsHTML(content)))
}

func (editor *emailEditor) setHTML(content string) {
	editor.doc.SetText(richtext.ParseHTML(content))
}

func (editor *emailEditor) isEmpty() bool {
	editor.doc.Version()
	return strings.TrimSpace(strings.ReplaceAll(editor.doc.Text().String(), "￼", "x")) == ""
}

func (editor *emailEditor) plainText() string {
	return strings.TrimRight(editor.doc.Text().PlainText(), "\n")
}

func (editor *emailEditor) asHTML() string {
	return editor.doc.Text().HTML()
}

// insertPictures puts pictures in the text at the caret; they go out as inline parts.
func (editor *emailEditor) insertPictures(files []emailFile) {
	for _, file := range files {
		picture, err := ui.DecodeBitmapScaled(file.data, pictureSize)
		if err != nil {
			continue
		}
		editor.doc.InsertAttachment(&richtext.Attachment{
			Image: picture,
			Name:  file.name,
			URL:   "data:" + file.contentType + ";base64," + base64.StdEncoding.EncodeToString(file.data),
		})
	}
	if len(files) > 0 && editor.onChange != nil {
		editor.onChange()
	}
}

// pictureSize: pictures larger than this on their longer side are shown scaled down.
const pictureSize = 1600

var pictureTypes = regexp.MustCompile(`(?i)^image/(png|jpe?g|gif|webp)$`)

func isPicture(file emailFile) bool {
	return pictureTypes.MatchString(file.contentType)
}

func contentTypeOf(name string) string {
	if found := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); found != "" {
		return strings.Split(found, ";")[0]
	}
	return "application/octet-stream"
}

func readEmailFiles(paths []string) []emailFile {
	files := []emailFile{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		files = append(files, emailFile{name: filepath.Base(path), contentType: contentTypeOf(path), data: data})
	}
	return files
}

// pickFiles lets the person pick files, then hands them over on the main thread.
func pickFiles(onlyPictures bool, done func([]emailFile)) {
	options := mygo.OpenDialogOptions{Multiple: true}
	if onlyPictures {
		options.Filters = []mygo.FileFilter{{Name: "Pictures", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp"}}}
	}
	context := ui.Current()
	go func() {
		paths, err := mygo.Dialog.Open(options)
		if err != nil || len(paths) == 0 {
			return
		}
		files := readEmailFiles(paths)
		for index, file := range files {
			if isPicture(file) {
				files[index] = scaledDown(file)
			}
		}
		context.Post(func() { done(files) })
	}()
}

func addFilesToDraft(draftID string, files []emailFile) {
	for _, file := range files {
		if err := store.scritto.AddAttachmentToDraft(draftID, file.name, file.contentType, file.data); err != nil {
			store.showConfirmation(err.Error())
		}
	}
}

func readDraftScreen(draftID string) *core.DraftScreen {
	draft, err := store.scritto.ReadDraftScreen(draftID)
	if err != nil {
		return nil
	}
	return draft
}

func editorTheme() *richtext.Theme {
	theme := richtext.DefaultTheme()
	theme.Text = colors.foreground
	theme.Muted = colors.faint
	theme.Caret = colors.primary
	theme.Selection = colors.selection
	theme.Link = colors.link
	theme.Marker = colors.mutedForeground
	theme.QuoteBar = colors.border
	theme.QuoteText = colors.mutedForeground
	theme.Padding = [2]float32{0, 0}
	return theme
}

// emailTextEditor is the text of an email: pictures dropped on it go in the text, other files to onFiles.
func emailTextEditor(editor *emailEditor, drag *dragState, label string, placeholder func() string, autoFocus bool, minHeight float32, onChange func(), onFiles func([]emailFile)) ui.Element {
	take := func(files []emailFile) {
		pictures, others := []emailFile{}, []emailFile{}
		for _, file := range files {
			if isPicture(file) {
				pictures = append(pictures, file)
			} else {
				others = append(others, file)
			}
		}
		editor.insertPictures(pictures)
		if len(others) > 0 {
			onFiles(others)
		}
	}
	editor.onChange = onChange
	box := ui.Column().OnFileDragOver(drag.over).OnFileDrop(func(paths []string) {
		drag.end()
		take(readEmailFiles(paths))
	})
	pasteFiles := func(name string) bool {
		if name != "paste" {
			return false
		}
		files := pastedFiles()
		if len(files) == 0 {
			return false
		}
		take(files)
		return true
	}
	box.Children(func() {
		ui.DynamicOn(placeholder, func(shownPlaceholder string) {
			element := richtext.EditorBase(editor.doc, richtext.EditorOptions{
				Label: label, Placeholder: shownPlaceholder, Font: sansFont, FontSize: 13.5, LineHeight: 21.0 / 13.5,
				NoMarkdown: true, NoScrollbar: true, Theme: editorTheme(), OnChange: onChange, OnCommand: pasteFiles,
				// Linux and Windows have no Edit menu to send "paste": the key itself comes here.
				OnKey: func(key ui.Key, mods ui.Modifiers) bool {
					return key == ui.KeyV && mods == ui.Cmd && pasteFiles("paste")
				},
			}).Style(s.Width(s.Fill), s.MinHeight(minHeight))
			if autoFocus {
				element.AutoFocus()
			}
		})
	})
	return box
}

// formattingButtons are bold, italic, underline, strikethrough, lists, quote, then a picture and files to attach.
func formattingButtons(editor *emailEditor, onAttach func()) {
	formatting := ui.NewMemoFunc(editor.doc.Formatting, func(one, other richtext.Formatting) bool { return one == other })
	on := func(state func(richtext.Formatting) richtext.FormatState) func() bool {
		return func() bool { return state(formatting.Get()) == richtext.FormatOn }
	}
	list := func(kind richtext.ListKind) func() bool {
		return func() bool { return formatting.Get().Paragraph.List == kind }
	}
	separator := func() {
		ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 4), s.Background(colors.border))
	}
	ui.Row().Style(s.Gap(2)).Children(func() {
		editorButton("Bold (⌘B)", "B", "", s.FontWeight(s.Bold), on(func(f richtext.Formatting) richtext.FormatState { return f.Bold }), editor.doc.ToggleBold)
		editorButton("Italic (⌘I)", "I", "", s.Italic(true), on(func(f richtext.Formatting) richtext.FormatState { return f.Italic }), editor.doc.ToggleItalic)
		editorButton("Underline (⌘U)", "U", "", s.Underline(true), on(func(f richtext.Formatting) richtext.FormatState { return f.Underline }), editor.doc.ToggleUnderline)
		editorButton("Strikethrough", "S", "", s.Strikethrough(true), on(func(f richtext.Formatting) richtext.FormatState { return f.Strikethrough }), editor.doc.ToggleStrikethrough)
		separator()
		editorButton("Bullets", "", "list", s.Of(), list(richtext.Bullets), func() { editor.doc.ToggleList(richtext.Bullets) })
		editorButton("Numbered list", "", "listNumbered", s.Of(), list(richtext.Numbers), func() { editor.doc.ToggleList(richtext.Numbers) })
		editorButton("Quote", "", "quote", s.Of(), func() bool { return formatting.Get().Paragraph.Quote }, editor.doc.ToggleQuote)
		separator()
		editorButton("Insert a picture", "", "fileImage", s.Of(), nil, func() { pickFiles(true, editor.insertPictures) })
		editorButton("Attach files", "", "attachment", s.Of(), nil, onAttach)
	})
}

func editorButton(label string, text string, iconName string, textLook s.Attr, isOn func() bool, onPress func()) ui.Element {
	if isOn == nil {
		isOn = func() bool { return false }
	}
	return ui.ButtonBase().Label(label).Tooltip(label).AccessSelected(isOn).OnClick(onPress).Style(
		s.Height(28), s.MinWidth(28), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Padding(0, 6),
		s.Hover(s.Background(colors.hover)), s.When(isOn, s.Background(colors.selected)),
	).Children(func() {
		if iconName != "" {
			icon(iconName, 15, colors.mutedForeground)
		}
		if text != "" {
			ui.Text(text).Style(textStyle(13, colors.mutedForeground), textLook)
		}
	})
}

// textAsHTML is plain text as HTML paragraphs, a line each, as the editor reads plain text.
func textAsHTML(text string) string {
	paragraphs := []string{}
	for _, line := range strings.Split(text, "\n") {
		paragraphs = append(paragraphs, "<p>"+html.EscapeString(line)+"</p>")
	}
	return strings.Join(paragraphs, "")
}

// writtenPart is what was written in a draft: its body without a reply's signature and quote.
func writtenPart(draft core.DraftScreen) string {
	tail := "\n" + draft.Below
	if draft.Below != "" && strings.HasSuffix(draft.Body, tail) {
		return strings.TrimSuffix(draft.Body, tail)
	}
	return draft.Body
}

// belowAsHTML is a reply's signature and quote as HTML: quoted lines ("> ") in a blockquote
// as mail apps draw them, the rest a paragraph a line.
func belowAsHTML(below string) string {
	if below == "" {
		return ""
	}
	lines := strings.Split(below, "\n")
	written := strings.Builder{}
	for index := 0; index < len(lines); {
		if strings.HasPrefix(lines[index], ">") {
			quoted := []string{}
			for index < len(lines) && strings.HasPrefix(lines[index], ">") {
				quoted = append(quoted, strings.TrimPrefix(strings.TrimPrefix(lines[index], ">"), " "))
				index++
			}
			written.WriteString(`<blockquote style="margin:0 0 0 .8ex;border-left:1px solid #ccc;padding-left:1ex">` + belowAsHTML(strings.Join(quoted, "\n")) + "</blockquote>")
			continue
		}
		if lines[index] != "" {
			written.WriteString("<p>" + html.EscapeString(lines[index]) + "</p>")
		} else {
			written.WriteString("<br>")
		}
		index++
	}
	return written.String()
}

// quotedBelow is a reply's signature and quote, folded behind "•••" as Gmail does:
// they are sent below the text, and can be shown or left out.
func quotedBelow(below func() string, onRemove func()) {
	isOpen := ui.NewSignal(false)
	ui.Show(func() bool { return strings.TrimSpace(below()) != "" }, func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				label := func() string {
					if isOpen.Get() {
						return "Hide the signature and quoted text"
					}
					return "Show the signature and quoted text"
				}
				ui.ButtonBase().Label(label).OnClick(func() { isOpen.Set(!isOpen.Peek()) }).Style(
					s.Height(20), s.Justify(s.Center), s.Radius(6), s.Background(colors.hover), s.Padding(0, 8), s.Hover(s.Background(colors.selected)),
				).Children(func() {
					ui.Text("•••").Style(textStyle(12, colors.mutedForeground), s.FontWeight(s.Bold))
				})
				ui.Show(isOpen.Get, func() {
					ui.ButtonBase().Label("Don’t include").OnClick(onRemove).Style(s.Radius(6), s.Padding(2, 6), s.Hover(s.Background(colors.hover))).Children(func() {
						ui.Text("Don’t include").Style(textStyle(12, colors.mutedForeground))
					})
				})
			})
			ui.Show(isOpen.Get, func() {
				ui.Text(func() string { return strings.TrimLeft(below(), "\n") }).Style(textStyle(13, colors.mutedForeground), s.LineHeight(20.0/13))
			})
		})
	})
}

// draftAttachmentChips are the files attached to an email being written, each with a button to take it off.
func draftAttachmentChips(attachments *ui.Signal[[]core.DraftAttachment], onRemove func(core.DraftAttachment)) {
	ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		ui.For(attachments.Get, func(attachment core.DraftAttachment) string { return attachment.AttachmentID }, func(attachment core.DraftAttachment) {
			ui.Row().Style(s.Height(28), s.Gap(6), s.Radius(6), s.BorderWidth(1), s.BorderColor(colors.border), s.Background(colors.background),
				s.Padding(0, 2, 0, 8), s.Shrink(1), s.MinWidth(0)).Children(func() {
				fileBadge(attachment.FileName, 18)
				ui.Text(attachment.FileName).Style(textStyle(12.5, colors.foreground), s.SingleLine(true), s.Shrink(1))
				ui.Text(attachment.SizeLabel).Style(textStyle(11.5, colors.faint))
				ui.ButtonBase().Label("Remove "+attachment.FileName).Tooltip("Remove").OnClick(func() { onRemove(attachment) }).
					Style(s.Radius(4), s.Padding(4), s.Hover(s.Background(colors.hover))).Children(func() { icon("close", 12, colors.foreground) })
			})
		})
	})
}

// fileKind is a file's kind at a glance: a coloured badge with an icon.
type fileKind struct {
	icon   string
	colour string
	label  string
}

var fileKinds = []struct {
	extensions []string
	kind       fileKind
}{
	{[]string{"pdf"}, fileKind{"fileText", "#E5484D", "PDF"}},
	{[]string{"doc", "docx", "odt", "rtf", "pages"}, fileKind{"fileText", "#2F6BFF", "Document"}},
	{[]string{"xls", "xlsx", "ods", "csv", "numbers"}, fileKind{"fileSheet", "#30A46C", "Spreadsheet"}},
	{[]string{"ppt", "pptx", "odp", "key"}, fileKind{"fileSlides", "#F76B15", "Presentation"}},
	{[]string{"png", "jpg", "jpeg", "gif", "heic", "heif", "webp", "bmp", "tif", "tiff", "svg"}, fileKind{"fileImage", "primary", "Image"}},
	{[]string{"zip", "rar", "7z", "tar", "gz", "tgz"}, fileKind{"fileArchive", "#A18072", "Archive"}},
	{[]string{"mp3", "m4a", "wav", "aac", "ogg", "flac"}, fileKind{"fileAudio", "#D6409F", "Audio"}},
	{[]string{"mp4", "mov", "m4v", "avi", "mkv", "webm"}, fileKind{"fileVideo", "#6E56CF", "Video"}},
	{[]string{"ics"}, fileKind{"calendar", "#0090FF", "Invitation"}},
	{[]string{"eml", "msg"}, fileKind{"mail", "#0090FF", "Email"}},
	{[]string{"txt", "md"}, fileKind{"fileText", "#8B8D98", "Text"}},
	{[]string{"html", "htm", "json", "xml", "js", "ts", "py", "rs", "sh"}, fileKind{"fileCode", "#12A594", "Code"}},
}

func extensionOf(name string) string {
	dot := strings.LastIndex(name, ".")
	if dot <= 0 {
		return ""
	}
	return strings.ToLower(name[dot+1:])
}

func kindOf(name string) fileKind {
	extension := extensionOf(name)
	for _, entry := range fileKinds {
		for _, known := range entry.extensions {
			if known == extension {
				return entry.kind
			}
		}
	}
	return fileKind{"file", "#8B8D98", "File"}
}

func fileBadge(name string, size float32) {
	kind := kindOf(name)
	colour := colors.primary
	if kind.colour != "primary" {
		colour = s.Hex(kind.colour)
	}
	ui.Box().Style(s.NoShrink(true), s.Width(size), s.Height(size), s.Radius(size*0.26), s.Background(colour), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() { icon(kind.icon, float32(int(size*0.58+0.5)), colors.primaryForeground) })
}

func openAttachment(messageID string, index int) {
	home, _ := os.UserHomeDir()
	path, err := store.scritto.OpenAttachment(messageID, index, filepath.Join(home, "Downloads"))
	if err != nil {
		store.showConfirmation(err.Error())
		return
	}
	store.showConfirmation("Opened " + filepath.Base(path) + " from Downloads")
}

func saveAttachmentsAsZip(messageID string) {
	home, _ := os.UserHomeDir()
	path, err := store.scritto.SaveAttachmentsAsZip(messageID, filepath.Join(home, "Downloads"))
	if err != nil {
		store.showConfirmation(err.Error())
		return
	}
	store.showConfirmation("Saved in Downloads: " + filepath.Base(path))
}

// attachmentCard is an open email's attachment: a press saves it in Downloads and opens it.
func attachmentCard(name string, messageID string, index int) {
	ui.ButtonBase().Label("Open "+name).Tooltip("Open (saves it in Downloads)").OnClick(func() { openAttachment(messageID, index) }).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.MaxWidth(260), s.Gap(6), s.Radius(8), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.background), s.Padding(4, 8, 4, 4), s.Hover(s.BorderColor(colors.ring), s.Background(colors.hover)),
	).Children(func() {
		fileBadge(name, 20)
		ui.Text(name).Style(textStyle(12.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true), s.Shrink(1))
		if extension := strings.ToUpper(extensionOf(name)); extension != "" {
			ui.Text(extension).Style(textStyle(11, colors.faint), s.NoShrink(true))
		}
	})
}

// attachmentPills are a folded email's attachments: the first three and how many more.
func attachmentPills(names []string, messageID string) {
	ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
		for index, name := range names {
			if index == 3 {
				ui.Text("+"+itoa(len(names)-3)).Style(textStyle(11.5, colors.mutedForeground), s.FontWeight(s.Medium))
				break
			}
			ui.ButtonBase().Label("Open "+name).Tooltip("Open (saves it in Downloads)").OnClick(func() { openAttachment(messageID, index) }).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.MaxWidth(190), s.Gap(4), s.Radius(999), s.BorderWidth(1), s.BorderColor(colors.border),
				s.Background(colors.background), s.Padding(2, 8, 2, 2), s.Hover(s.BorderColor(colors.ring)),
			).Children(func() {
				fileBadge(name, 15)
				ui.Text(name).Style(textStyle(11.5, colors.foreground), s.FontWeight(s.Medium), s.SingleLine(true), s.Shrink(1))
			})
		}
	})
}
