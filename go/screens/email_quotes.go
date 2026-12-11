package screens

// Earlier mail quoted at the end of an email is folded away, behind a button that shows it.

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// quoteClasses are the classes mail apps give the earlier mail they quote, or the line introducing it.
var quoteClasses = regexp.MustCompile(`(?i)\b(gmail_quote_container|gmail_quote|moz-cite-prefix|yahoo_quoted|protonmail_quote|OutlookMessageHeader|divRplyFwdMsg|ms-outlook-mobile-reference-message|zmail_extra)\b`)

// attributionLine introduces quoted mail: "On Mon, 3 Nov, Anna wrote:", in the languages Lorenzo's mail comes in.
var attributionLine = regexp.MustCompile(`(?is)^\s*(on\s.{3,250}?\swrote|il giorno\s.{3,250}?\sha scritto|il\s.{3,250}?\sha scritto|le\s.{3,250}?\sa écrit|am\s.{3,250}?\sschrieb.{0,100}?|el\s.{3,250}?\sescribió|op\s.{3,250}?\sschreef)\s*:\s*$`)

// replyHeader is the From and Sent lines Outlook puts above the mail it quotes.
var replyHeader = regexp.MustCompile(`(?is)^\s*(-{2,}\s*(original message|messaggio originale|message d'origine|ursprüngliche nachricht|mensaje original)\s*-{2,}|(from|da|de|von|van|från|fra)\s*:.{1,300}?(sent|inviato|envoyé|gesendet|enviado|date|data|verzonden|skickat)\s*:)`)

// quotedTextStart finds where quoted mail starts in plain text: an attribution line and lines starting with ">".
var quotedTextStart = regexp.MustCompile(`(?im)^(on\s[^\n]{3,250}?(\n[^\n]{0,120}?)?\swrote|il giorno\s[^\n]{3,250}?(\n[^\n]{0,120}?)?\sha scritto|le\s[^\n]{3,250}?\sa écrit|am\s[^\n]{3,250}?\sschrieb[^\n]{0,100}?|el\s[^\n]{3,250}?\sescribió)\s*:[ \t]*\n(\s*\n)*>|^-{2,}\s*(original message|messaggio originale)\s*-{2,}`)

// textAfterAQuoteAllowed: a blockquote with more text than this after it is part of the email, as an answer in between.
const textAfterAQuoteAllowed = 120

// withQuotesCollapsed folds the earlier mail an email quotes into a <details> that shows it when asked;
// an email that is nothing but quotes, or answers in between them, stays as it is.
func withQuotesCollapsed(bodyHTML string) string {
	context := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(bodyHTML), context)
	if err != nil {
		return bodyHTML
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, node := range nodes {
		root.AppendChild(node)
	}
	if !foldQuote(root) {
		return bodyHTML
	}
	var folded strings.Builder
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		html.Render(&folded, child)
	}
	return folded.String()
}

func foldQuote(root *html.Node) bool {
	var found *html.Node
	var walk func(node *html.Node) bool
	walk = func(node *html.Node) bool {
		if node != root && isQuoteStart(root, node) {
			found = node
			return true
		}
		if node.Type == html.TextNode {
			if location := quotedTextStart.FindStringIndex(node.Data); location != nil && hasTextBefore(root, node, node.Data[:location[0]]) {
				rest := &html.Node{Type: html.TextNode, Data: node.Data[location[0]:]}
				node.Data = node.Data[:location[0]]
				node.Parent.InsertBefore(rest, node.NextSibling)
				found = rest
				return true
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if walk(child) {
				return true
			}
		}
		return false
	}
	if !walk(root) {
		return false
	}
	start := found
	if previous := previousElementSibling(start); previous != nil && (previous.Data == "hr" || attributionLine.MatchString(textOf(previous))) {
		start = previous
		if before := previousElementSibling(start); before != nil && before.Data == "hr" {
			start = before
		}
	}
	details := &html.Node{Type: html.ElementNode, Data: "details", DataAtom: atom.Details, Attr: []html.Attribute{{Key: "class", Val: "scritto-quote"}}}
	summary := &html.Node{Type: html.ElementNode, Data: "summary", DataAtom: atom.Summary}
	summary.AppendChild(&html.Node{Type: html.TextNode, Data: "•••"})
	details.AppendChild(summary)
	parent := start.Parent
	parent.InsertBefore(details, start)
	for node := start; node != nil; {
		next := node.NextSibling
		parent.RemoveChild(node)
		details.AppendChild(node)
		node = next
	}
	return true
}

func isQuoteStart(root *html.Node, node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}
	switch {
	case quoteClasses.MatchString(attributeOf(node, "class")):
	case node.DataAtom == atom.Blockquote:
		if len([]rune(strings.TrimSpace(textAfter(root, node)))) > textAfterAQuoteAllowed {
			return false
		}
	case (node.DataAtom == atom.Div || node.DataAtom == atom.P) && replyHeader.MatchString(firstText(node, 400)):
	default:
		return false
	}
	return hasTextBefore(root, node, "")
}

// hasTextBefore: something to read comes before node (and before the start of its own text), so folding leaves an email.
func hasTextBefore(root *html.Node, node *html.Node, ownTextBefore string) bool {
	if strings.TrimSpace(ownTextBefore) != "" {
		return true
	}
	text := strings.Builder{}
	var walk func(current *html.Node) bool
	walk = func(current *html.Node) bool {
		if current == node {
			return true
		}
		if current.Type == html.TextNode {
			text.WriteString(current.Data)
		}
		if current.DataAtom == atom.Img {
			text.WriteString("picture")
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			if walk(child) {
				return true
			}
		}
		return false
	}
	walk(root)
	return strings.TrimSpace(text.String()) != ""
}

// textAfter is the text that comes after node, outside it.
func textAfter(root *html.Node, node *html.Node) string {
	text := strings.Builder{}
	for current := node; current != nil && current != root; current = current.Parent {
		for sibling := current.NextSibling; sibling != nil; sibling = sibling.NextSibling {
			text.WriteString(textOf(sibling))
		}
	}
	return text.String()
}

func textOf(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	text := strings.Builder{}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text.WriteString(textOf(child))
	}
	return text.String()
}

func firstText(node *html.Node, length int) string {
	text := textOf(node)
	if len(text) > length {
		return text[:length]
	}
	return text
}

func previousElementSibling(node *html.Node) *html.Node {
	for previous := node.PrevSibling; previous != nil; previous = previous.PrevSibling {
		if previous.Type == html.ElementNode && previous.DataAtom != atom.Br {
			return previous
		}
		if previous.Type == html.TextNode && strings.TrimSpace(previous.Data) != "" {
			return nil
		}
	}
	return nil
}

func attributeOf(node *html.Node, key string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}
