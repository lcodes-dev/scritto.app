package core

import (
	"strconv"
	"strings"
)

// jiraMarkdown writes a Jira document (Atlassian's document format) as Markdown, so that it shows
// with its headings, lists, code and links like GitHub's and Linear's Markdown.
func jiraMarkdown(document any) string {
	return strings.TrimSpace(jiraBlocksMarkdown(jsonList(jsonAt(document, "content")), "\n\n"))
}

func jiraBlocksMarkdown(blocks []any, separator string) string {
	written := []string{}
	for _, block := range blocks {
		if markdown := jiraBlockMarkdown(block); markdown != "" {
			written = append(written, markdown)
		}
	}
	return strings.Join(written, separator)
}

func jiraBlockMarkdown(block any) string {
	content := jsonList(jsonAt(block, "content"))
	switch jsonText(jsonAt(block, "type")) {
	case "paragraph":
		return jiraInlineMarkdown(content)
	case "heading":
		level, _ := jsonAt(block, "attrs", "level").(float64)
		return strings.Repeat("#", min(max(int(level), 1), 6)) + " " + jiraInlineMarkdown(content)
	case "bulletList":
		return jiraListMarkdown(content, func(int) string { return "- " })
	case "orderedList":
		first := 1
		if order, isNumber := jsonAt(block, "attrs", "order").(float64); isNumber {
			first = int(order)
		}
		return jiraListMarkdown(content, func(index int) string { return strconv.Itoa(first+index) + ". " })
	case "taskList":
		lines := []string{}
		for _, task := range content {
			box := "- [ ] "
			if jsonText(jsonAt(task, "attrs", "state")) == "DONE" {
				box = "- [x] "
			}
			lines = append(lines, box+jiraInlineMarkdown(jsonList(jsonAt(task, "content"))))
		}
		return strings.Join(lines, "\n")
	case "codeBlock":
		code := strings.Builder{}
		for _, text := range content {
			code.WriteString(jsonText(jsonAt(text, "text")))
		}
		return "```" + jsonText(jsonAt(block, "attrs", "language")) + "\n" + code.String() + "\n```"
	case "blockquote", "panel":
		return "> " + strings.ReplaceAll(jiraBlocksMarkdown(content, "\n\n"), "\n", "\n> ")
	case "rule":
		return "---"
	case "table":
		return jiraTableMarkdown(content)
	}
	return jiraBlocksMarkdown(content, "\n\n")
}

// jiraListMarkdown indents what follows an item's first line under its text, as nested lists need.
func jiraListMarkdown(items []any, marker func(index int) string) string {
	lines := []string{}
	for index, item := range items {
		itemMarker := marker(index)
		text := jiraBlocksMarkdown(jsonList(jsonAt(item, "content")), "\n")
		lines = append(lines, itemMarker+strings.ReplaceAll(text, "\n", "\n"+strings.Repeat(" ", len(itemMarker))))
	}
	return strings.Join(lines, "\n")
}

func jiraTableMarkdown(rows []any) string {
	lines := []string{}
	for index, row := range rows {
		cells := []string{}
		for _, cell := range jsonList(jsonAt(row, "content")) {
			cells = append(cells, strings.ReplaceAll(jiraBlocksMarkdown(jsonList(jsonAt(cell, "content")), " "), "\n", " "))
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if index == 0 {
			lines = append(lines, strings.Repeat("| --- ", len(cells))+"|")
		}
	}
	return strings.Join(lines, "\n")
}

func jiraInlineMarkdown(inlines []any) string {
	written := strings.Builder{}
	for _, inline := range inlines {
		switch jsonText(jsonAt(inline, "type")) {
		case "text":
			written.WriteString(jiraMarkedText(inline))
		case "hardBreak":
			written.WriteString("\\\n")
		case "mention":
			written.WriteString(escapedMarkdown(jsonText(jsonAt(inline, "attrs", "text"))))
		case "emoji":
			written.WriteString(jsonText(jsonAt(inline, "attrs", "text")))
		case "inlineCard":
			written.WriteString("<" + jsonText(jsonAt(inline, "attrs", "url")) + ">")
		}
	}
	return written.String()
}

// jiraMarkedText is a run of text with its marks: bold, italic, struck through, code and links.
func jiraMarkedText(inline any) string {
	text := jsonText(jsonAt(inline, "text"))
	marks := jsonList(jsonAt(inline, "marks"))
	for _, mark := range marks {
		if jsonText(jsonAt(mark, "type")) == "code" {
			return "`" + text + "`"
		}
	}
	text = escapedMarkdown(text)
	for _, mark := range marks {
		switch jsonText(jsonAt(mark, "type")) {
		case "strong":
			text = "**" + text + "**"
		case "em":
			text = "_" + text + "_"
		case "strike":
			text = "~~" + text + "~~"
		case "link":
			text = "[" + text + "](" + jsonText(jsonAt(mark, "attrs", "href")) + ")"
		}
	}
	return text
}

var markdownEscaper = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, "~", `\~`, "|", `\|`)

func escapedMarkdown(text string) string {
	return markdownEscaper.Replace(text)
}
