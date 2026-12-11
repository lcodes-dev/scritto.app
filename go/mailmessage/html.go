package mailmessage

import (
	"html"
	"strings"
)

// TextToHTML shows plain text as HTML, line breaks kept.
func TextToHTML(text string) string {
	var builder strings.Builder
	builder.WriteString("<html><body>")
	for index, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if index > 0 {
			builder.WriteString("<br/>")
		}
		builder.WriteString(html.EscapeString(line))
	}
	builder.WriteString("</body></html>")
	return builder.String()
}

var blockTags = map[string]bool{
	"p": true, "div": true, "br": true, "tr": true, "li": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "blockquote": true, "table": true, "ul": true, "ol": true, "hr": true,
}

// HTMLToText keeps the text of HTML: tags dropped, blocks on their own lines,
// scripts and styles left out.
func HTMLToText(source string) string {
	var builder strings.Builder
	position := 0
	skipUntil := ""
	for position < len(source) {
		open := strings.IndexByte(source[position:], '<')
		if open < 0 {
			if skipUntil == "" {
				builder.WriteString(source[position:])
			}
			break
		}
		if skipUntil == "" {
			builder.WriteString(source[position : position+open])
		}
		position += open
		if strings.HasPrefix(source[position:], "<!--") {
			end := strings.Index(source[position:], "-->")
			if end < 0 {
				break
			}
			position += end + 3
			continue
		}
		close := strings.IndexByte(source[position:], '>')
		if close < 0 {
			break
		}
		tag := strings.ToLower(strings.TrimSpace(source[position+1 : position+close]))
		position += close + 1
		isClosing := strings.HasPrefix(tag, "/")
		name := strings.TrimPrefix(tag, "/")
		if space := strings.IndexAny(name, " \t\r\n/"); space >= 0 {
			name = name[:space]
		}
		if skipUntil != "" {
			if isClosing && name == skipUntil {
				skipUntil = ""
			}
			continue
		}
		if !isClosing && (name == "script" || name == "style" || name == "head" || name == "title") {
			skipUntil = name
			continue
		}
		if blockTags[name] {
			builder.WriteString("\n")
		}
	}
	text := html.UnescapeString(builder.String())
	text = strings.ReplaceAll(text, " ", " ")
	lines := strings.Split(text, "\n")
	var kept []string
	blankRun := 0
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			blankRun++
			if blankRun > 1 || len(kept) == 0 {
				continue
			}
		} else {
			blankRun = 0
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}
