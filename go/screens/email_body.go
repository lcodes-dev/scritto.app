package screens

// An email's body: its own page, without scripts or remote loads, as tall as the email,
// with the words the list was searched for marked.

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"scritto/core"
)

// searchWords are the words the Inbox was filtered by, which are marked in the emails that have them.
func searchWords() []string {
	words := []string{}
	for _, word := range strings.Fields(store.filters.Get().SearchText) {
		if len([]rune(word)) > 1 {
			words = append(words, strings.ToLower(word))
		}
	}
	return words
}

func hasSearchWords(message core.ConversationMessage) bool {
	text := message.Preview
	if open := openMessage(message.MessageID); open != nil {
		text += " " + open.BodyHTML
	}
	text = strings.ToLower(text)
	for _, word := range searchWords() {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

var tagText = regexp.MustCompile(`>([^<]+)`)

// withSearchWordsMarked marks the searched words in the email's text, leaving its tags alone.
func withSearchWordsMarked(bodyHTML string) string {
	words := searchWords()
	if len(words) == 0 {
		return bodyHTML
	}
	escaped := []string{}
	for _, word := range words {
		escaped = append(escaped, regexp.QuoteMeta(word))
	}
	wordPattern := regexp.MustCompile("(?i)(" + strings.Join(escaped, "|") + ")")
	return tagText.ReplaceAllStringFunc(bodyHTML, func(text string) string {
		return wordPattern.ReplaceAllString(text, `<mark style="background:#f6dfa0;color:inherit;border-radius:3px">$1</mark>`)
	})
}

func bodyHTMLOf(message core.ShownMessage) string {
	if body, ok := bodiesWithImages.Get()[message.MessageID]; ok {
		return body
	}
	return message.BodyHTML
}

func pageForEmailBody(bodyHTML string) string {
	return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
  :root { color-scheme: light dark; }
  html, body { margin: 0; padding: 0; background: transparent; overflow: hidden; }
  #scritto-email { display: flow-root; padding: 2px 0 6px; font: ` + fmt.Sprint(emailTextSize) + `px/1.6 -apple-system, system-ui, sans-serif; overflow-wrap: anywhere; }
  #scritto-email :is(p, div, span, font, td, th, li, dd, dt, blockquote, a, b, i, u, em, strong, small, center, pre, code) {
    font-family: inherit !important; font-size: inherit !important; line-height: inherit !important;
  }
  #scritto-email :is(h1, h2, h3, h4, h5, h6) { font-family: inherit !important; line-height: 1.3 !important; }
  #scritto-email h1 { font-size: 1.45em !important; }
  #scritto-email h2 { font-size: 1.3em !important; }
  #scritto-email :is(h3, h4, h5, h6) { font-size: 1.1em !important; }
  #scritto-email :is(pre, code) { font-family: ui-monospace, Menlo, monospace !important; }
  #scritto-email blockquote { margin: 6px 0 6px 2px; padding-left: 12px; border-left: 2px solid rgba(128,128,128,.35); color: #777; }
  #scritto-email p { margin: 0 0 0.7em; }
  img { max-width: 100%; height: auto; }
  table { max-width: 100%; }
  a { color: #2f6bff; }
</style></head><body><div id="scritto-email">` + bodyHTML + `</div></body></html>`
}

const measureEmailHeight = "Math.ceil(document.getElementById('scritto-email').getBoundingClientRect().bottom)"

// emailBody is the email's own page, as tall as the email: it does not scroll by itself.
func emailBody(bodyHTML string) {
	if MainWindow == nil {
		emailBodyAsText(bodyHTML)
		return
	}
	view, err := MainWindow.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true}, ScrollToContainer: true})
	if err != nil {
		emailBodyAsText(bodyHTML)
		return
	}
	ui.OnCleanup(view.Destroy)
	context := ui.Current()
	// The page is told the card's color and whether the app shows dark: on Linux it sits under the native
	// UI, so a transparent page shows the GTK window's gray, and WebKit follows the system's look, not the app's.
	showAppLook := func(theme *ui.Theme) {
		card := theme.Resolve(colors.card)
		cardColor := fmt.Sprintf("#%02x%02x%02x", card.R, card.G, card.B)
		view.SetBackgroundColor(cardColor)
		colorScheme := "light"
		if theme.Dark {
			colorScheme = "dark"
		}
		go view.Page().Eval(`document.documentElement.style.colorScheme = "` + colorScheme + `"; document.documentElement.style.background = "` + cardColor + `"`)
	}
	ui.Effect(func() { showAppLook(context.Theme()) })
	height := ui.NewSignal(float32(48))
	measure := func() {
		go func() {
			answer, err := view.Page().Eval(measureEmailHeight)
			value, ok := answer.(float64)
			if err != nil || !ok || value <= 0 {
				return
			}
			context.Post(func() {
				if view.IsDestroyed() {
					return
				}
				if difference := float32(value) - height.Peek(); difference > 1 || difference < -1 {
					height.Set(float32(value))
				}
			})
		}()
	}
	view.Page().OnWillNavigate(func(event *mygo.NavigateEvent) {
		if strings.HasPrefix(event.URL, "about:") || strings.HasPrefix(event.URL, "data:") {
			return
		}
		// A click on a link opens it in the browser instead.
		event.PreventDefault()
		if !event.UserInitiated {
			return
		}
		if strings.HasPrefix(event.URL, "mailto:") {
			context.Post(func() { writeEmail(core.NewDraft{Type: "mailto", Link: event.URL}) })
		}
		if strings.HasPrefix(event.URL, "http:") || strings.HasPrefix(event.URL, "https:") {
			context.Post(func() { context.OpenURL(event.URL) })
		}
	})
	view.Page().OnDidFinishLoad(func() {
		context.Post(func() {
			showAppLook(context.Theme())
			measure()
			// Fonts and images can still change its height just after.
			context.After(300*time.Millisecond, measure)
			context.After(1200*time.Millisecond, measure)
		})
	})
	view.Page().LoadHTML(pageForEmailBody(bodyHTML), "")
	element := ui.WebView(view).Style(s.Dynamic(func() s.Attr { return s.Height(height.Get()) }))
	width := float32(0)
	ui.Effect(func() {
		if shownWidth := element.Size().Get().Width; shownWidth-width > 1 || width-shownWidth > 1 {
			width = shownWidth
			measure()
		}
	})
}

// emailBodyAsText shows the email as the editor reads its HTML, where no web view can be made.
func emailBodyAsText(bodyHTML string) {
	theme := editorTheme()
	theme.Link = s.Hex("#2f6bff")
	lineBreaks := regexp.MustCompile(`(?i)<br\s*/?>`)
	richtext.EditorBase(richtext.NewDocument(richtext.ParseHTML(lineBreaks.ReplaceAllString(bodyHTML, "</p><p>"))), richtext.EditorOptions{
		Label: "Email", ReadOnly: true, Font: sansFont, FontSize: emailTextSize, LineHeight: 1.6, NoScrollbar: true, Theme: theme,
		OnLink: func(url string) { ui.Current().OpenURL(url) },
	}).Style(s.Width(s.Fill), s.Padding(2, 0, 6, 0))
}
