package core

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Allowed tags and attributes: the ammonia crate's defaults, plus what HTML email layouts use.
var allowedMailTags = []string{
	"a", "abbr", "acronym", "area", "article", "aside", "b", "bdi", "bdo", "blockquote", "br", "caption",
	"center", "cite", "code", "col", "colgroup", "data", "dd", "del", "details", "dfn", "div", "dl", "dt",
	"em", "figcaption", "figure", "font", "footer", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup",
	"hr", "i", "img", "ins", "kbd", "li", "map", "mark", "nav", "ol", "p", "pre", "q", "rp", "rt", "rtc",
	"ruby", "s", "samp", "small", "span", "strike", "strong", "style", "sub", "summary", "sup", "table",
	"tbody", "td", "th", "thead", "time", "tr", "tt", "u", "ul", "var", "wbr",
}

// tagsDroppedWithTheirContent: other tags that aren't allowed leave their content in place.
var tagsDroppedWithTheirContent = []string{"script"}

var allowedMailAttributes = []string{"lang", "title", "style", "class", "align", "valign", "width", "height", "bgcolor", "dir"}

var allowedMailTagAttributes = map[string][]string{
	"a":          {"href", "hreflang"},
	"bdo":        {"dir"},
	"blockquote": {"cite"},
	"col":        {"align", "char", "charoff", "span"},
	"colgroup":   {"align", "char", "charoff", "span"},
	"del":        {"cite", "datetime"},
	"font":       {"color", "face", "size"},
	"hr":         {"align", "size", "width"},
	"img":        {"align", "alt", "height", "src", "width", "border"},
	"ins":        {"cite", "datetime"},
	"ol":         {"start"},
	"q":          {"cite"},
	"table":      {"align", "char", "charoff", "summary", "border", "cellpadding", "cellspacing", "role"},
	"tbody":      {"align", "char", "charoff"},
	"tfoot":      {"align", "char", "charoff"},
	"thead":      {"align", "char", "charoff"},
	"td":         {"align", "char", "charoff", "colspan", "headers", "rowspan", "nowrap"},
	"th":         {"align", "char", "charoff", "colspan", "headers", "rowspan"},
	"tr":         {"align", "char", "charoff"},
}

var allowedURLSchemes = []string{"http", "https", "mailto", "cid", "data"}

var urlScheme = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.\-]*):`)

// makeHTMLSafeToShow keeps the layout and styling of an HTML email and drops everything that
// could run code or reach the network on its own (scripts, forms, frames,
// event handlers). Remote images stay in the markup; the web view's content
// policy decides whether they load.
func makeHTMLSafeToShow(unsafe string) string {
	context := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(unsafe), context)
	if err != nil {
		return ""
	}
	var safe strings.Builder
	for _, node := range nodes {
		for _, kept := range keptNodes(node) {
			html.Render(&safe, kept)
		}
	}
	return safe.String()
}

// keptNodes is node made safe: itself, its safe children in its place, or nothing.
func keptNodes(node *html.Node) []*html.Node {
	switch node.Type {
	case html.TextNode:
		return []*html.Node{{Type: html.TextNode, Data: node.Data}}
	case html.ElementNode:
	default:
		return nil
	}
	if slices.Contains(tagsDroppedWithTheirContent, node.Data) || node.Namespace != "" {
		return nil
	}
	var children []*html.Node
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		children = append(children, keptNodes(child)...)
	}
	if !slices.Contains(allowedMailTags, node.Data) {
		return children
	}
	kept := &html.Node{Type: html.ElementNode, Data: node.Data, DataAtom: node.DataAtom}
	for _, attribute := range node.Attr {
		if attribute.Namespace == "" && isAllowedMailAttribute(node.Data, attribute) {
			kept.Attr = append(kept.Attr, html.Attribute{Key: attribute.Key, Val: attribute.Val})
		}
	}
	if node.Data == "a" {
		kept.Attr = append(kept.Attr, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
	}
	for _, child := range children {
		kept.AppendChild(child)
	}
	return []*html.Node{kept}
}

func isAllowedMailAttribute(tag string, attribute html.Attribute) bool {
	if !slices.Contains(allowedMailAttributes, attribute.Key) && !slices.Contains(allowedMailTagAttributes[tag], attribute.Key) {
		return false
	}
	switch attribute.Key {
	case "href", "src", "cite":
		// Relative addresses stay; absolute ones only with a safe scheme.
		scheme := urlScheme.FindStringSubmatch(strings.TrimSpace(attribute.Val))
		return scheme == nil || slices.Contains(allowedURLSchemes, strings.ToLower(scheme[1]))
	}
	return true
}

// plainTextAsHTML shows a plain-text email as HTML: escaped, line breaks kept, links clickable.
func plainTextAsHTML(text string) string {
	var result strings.Builder
	result.WriteString(`<div style="white-space: pre-wrap; word-wrap: break-word">`)
	for index, line := range textLines(text) {
		if index > 0 {
			result.WriteString("\n")
		}
		result.WriteString(linkWebAddresses(escapeHTML(line)))
	}
	result.WriteString("</div>")
	return result.String()
}

func escapeHTML(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(text)
}

func linkWebAddresses(escapedLine string) string {
	words := strings.Split(escapedLine, " ")
	for index, word := range words {
		if strings.HasPrefix(word, "https://") || strings.HasPrefix(word, "http://") {
			words[index] = `<a href="` + word + `">` + word + `</a>`
		}
	}
	return strings.Join(words, " ")
}
