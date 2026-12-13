package screens

import (
	"encoding/json"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/richtext"

	"scritto/core"
)

// documentNode is one node of a saved note: the document, a block, or a piece of text with its marks.
type documentNode struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []documentNode `json:"content,omitempty"`
	Text    string         `json:"text,omitempty"`
	Marks   []documentMark `json:"marks,omitempty"`
}

type documentMark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// highlightColour is what a highlighted piece of a note is drawn with.
func highlightColour() s.Color { return colors.warnSoft }

const highlightTag = "highlight"

// withAddressesLinked makes the web addresses typed in a note links, which open in the browser.
func withAddressesLinked(text richtext.Text) richtext.Text {
	plain := text.String()
	for _, place := range core.AddressPlaces(plain) {
		if text.AttributesAt(place[0]).Link != "" {
			continue
		}
		address := string([]rune(plain)[place[0]:place[1]])
		if strings.HasPrefix(address, "www.") {
			address = "https://" + address
		}
		text = text.Format(place[0], place[1], func(attributes *richtext.Attributes) { attributes.Link = address })
	}
	return text
}

// noteText turns a saved note into the editor's text: one paragraph per line of the note.
func noteEditorText(document string) richtext.Text {
	var root documentNode
	if json.Unmarshal([]byte(document), &root) != nil {
		return richtext.NewText("")
	}
	paragraphs := []richtext.Paragraph{}
	var addBlocks func(nodes []documentNode, style richtext.ParagraphStyle)
	addBlocks = func(nodes []documentNode, style richtext.ParagraphStyle) {
		for _, node := range nodes {
			switch node.Type {
			case "paragraph", "heading":
				shown := style
				if node.Type == "heading" {
					shown.Heading = intAttribute(node.Attrs, "level", 2)
				}
				paragraphs = append(paragraphs, richtext.Paragraph{Style: shown, Runs: noteRunsOf(node.Content)})
			case "bulletList", "orderedList", "taskList":
				inner := style
				if style.List != richtext.NoList {
					inner.Indent++
				}
				inner.List = map[string]richtext.ListKind{"bulletList": richtext.Bullets, "orderedList": richtext.Numbers, "taskList": richtext.Tasks}[node.Type]
				addBlocks(node.Content, inner)
			case "listItem", "taskItem":
				inner := style
				inner.Checked = node.Attrs["checked"] == true
				addBlocks(node.Content, inner)
			case "blockquote":
				inner := style
				inner.Quote = true
				addBlocks(node.Content, inner)
			default:
				addBlocks(node.Content, style)
			}
		}
	}
	addBlocks(root.Content, richtext.ParagraphStyle{})
	if len(paragraphs) == 0 {
		return richtext.NewText("")
	}
	return withAddressesLinked(richtext.TextOf(paragraphs...))
}

func intAttribute(attributes map[string]any, name string, fallback int) int {
	if number, ok := attributes[name].(float64); ok {
		return int(number)
	}
	return fallback
}

func noteRunsOf(nodes []documentNode) []richtext.Run {
	runs := []richtext.Run{}
	for _, node := range nodes {
		if node.Type == "hardBreak" {
			runs = append(runs, richtext.Run{Text: " "})
			continue
		}
		attributes := richtext.Attributes{}
		for _, mark := range node.Marks {
			switch mark.Type {
			case "bold":
				attributes.Weight = 600
			case "italic":
				attributes.Italic = true
			case "strike":
				attributes.Strikethrough = true
			case "code":
				attributes.Code = true
			case "highlight":
				attributes.Background, attributes.Tag = highlightColour(), highlightTag
			case "link":
				attributes.Link, _ = mark.Attrs["href"].(string)
			}
		}
		runs = append(runs, richtext.Run{Text: node.Text, Attributes: attributes})
	}
	return runs
}

// noteDocument turns the editor's text back into a saved note.
func noteDocument(text richtext.Text) string {
	root := documentNode{Type: "doc"}
	// open lists, outermost first, each with the indent it is at.
	type openList struct {
		node   *documentNode
		indent int
	}
	var lists []openList
	var quote *documentNode
	wasQuote := false
	for _, paragraph := range text.Paragraphs() {
		style := paragraph.Style
		block := documentNode{Type: "paragraph", Content: contentOf(paragraph.Runs)}
		if style.Heading > 0 {
			block = documentNode{Type: "heading", Attrs: map[string]any{"level": style.Heading}, Content: block.Content}
		}
		parent := &root
		if style.Quote != wasQuote {
			lists = nil
		}
		wasQuote = style.Quote
		if style.Quote {
			if quote == nil {
				root.Content = append(root.Content, documentNode{Type: "blockquote"})
				quote = &root.Content[len(root.Content)-1]
			}
			parent = quote
		} else {
			quote = nil
		}
		if style.List == richtext.NoList {
			lists = nil
			parent.Content = append(parent.Content, block)
			continue
		}
		listType := map[richtext.ListKind]string{richtext.Bullets: "bulletList", richtext.Numbers: "orderedList", richtext.Tasks: "taskList"}[style.List]
		itemType := "listItem"
		var itemAttrs map[string]any
		if style.List == richtext.Tasks {
			itemType, itemAttrs = "taskItem", map[string]any{"checked": style.Checked}
		}
		for len(lists) > 0 && (lists[len(lists)-1].indent > style.Indent || (lists[len(lists)-1].indent == style.Indent && lists[len(lists)-1].node.Type != listType)) {
			lists = lists[:len(lists)-1]
		}
		if len(lists) == 0 || lists[len(lists)-1].indent < style.Indent {
			holder := parent
			if len(lists) > 0 {
				items := lists[len(lists)-1].node.Content
				holder = &items[len(items)-1]
			}
			holder.Content = append(holder.Content, documentNode{Type: listType})
			lists = append(lists, openList{node: &holder.Content[len(holder.Content)-1], indent: style.Indent})
		}
		list := lists[len(lists)-1].node
		list.Content = append(list.Content, documentNode{Type: itemType, Attrs: itemAttrs, Content: []documentNode{block}})
	}
	if len(root.Content) == 0 {
		root.Content = []documentNode{{Type: "paragraph"}}
	}
	saved, _ := json.Marshal(root)
	return string(saved)
}

func contentOf(runs []richtext.Run) []documentNode {
	content := []documentNode{}
	for _, run := range runs {
		marks := []documentMark{}
		attributes := run.Attributes
		if attributes.Weight >= 600 {
			marks = append(marks, documentMark{Type: "bold"})
		}
		if attributes.Italic {
			marks = append(marks, documentMark{Type: "italic"})
		}
		if attributes.Strikethrough {
			marks = append(marks, documentMark{Type: "strike"})
		}
		if attributes.Code {
			marks = append(marks, documentMark{Type: "code"})
		}
		if attributes.Tag == highlightTag {
			marks = append(marks, documentMark{Type: "highlight"})
		}
		if attributes.Link != "" {
			marks = append(marks, documentMark{Type: "link", Attrs: map[string]any{"href": attributes.Link}})
		}
		for index, piece := range strings.Split(run.Text, " ") {
			if index > 0 {
				content = append(content, documentNode{Type: "hardBreak"})
			}
			if piece == "" {
				continue
			}
			node := documentNode{Type: "text", Text: piece}
			if len(marks) > 0 {
				node.Marks = marks
			}
			content = append(content, node)
		}
	}
	return content
}
