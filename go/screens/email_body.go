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
	return wordsOf(store.filters.Get().SearchText + " " + conversationFind.Get().text)
}

// inboxSearchWords are only the words searched in the list.
func inboxSearchWords() []string {
	return wordsOf(store.filters.Get().SearchText)
}

func wordsOf(text string) []string {
	words := []string{}
	for _, word := range strings.Fields(text) {
		if len([]rune(word)) > 1 {
			words = append(words, strings.ToLower(word))
		}
	}
	return words
}

func hasSearchWords(message core.ConversationMessage, words []string) bool {
	text := message.Preview
	if open := openMessage(message.MessageID); open != nil {
		text += " " + open.BodyHTML
	}
	text = strings.ToLower(text)
	for _, word := range words {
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
  :root { color-scheme: light dark; --scritto-text: #1f2a24; --scritto-muted: #6b746e; --scritto-link: #2f6bff; --scritto-line: rgba(128,128,128,.3); }
  html, body { margin: 0; padding: 0; background: transparent; overflow: hidden; }
  #scritto-email { display: flow-root; padding: 2px 0 6px; color: var(--scritto-text); font: ` + fmt.Sprint(emailTextSize) + `px/1.6 -apple-system, system-ui, sans-serif; overflow-wrap: anywhere; }
  #scritto-email * { font-family: inherit !important; font-size: inherit !important; line-height: inherit !important; }
  #scritto-email :is(h1, h2, h3, h4, h5, h6) { line-height: 1.3 !important; }
  #scritto-email h1 { font-size: 1.45em !important; }
  #scritto-email h2 { font-size: 1.3em !important; }
  #scritto-email :is(h3, h4, h5, h6) { font-size: 1.1em !important; }
  #scritto-email :is(pre, code, kbd, samp, tt) { font-family: ui-monospace, Menlo, monospace !important; font-size: 0.92em !important; }
  #scritto-email :is(sub, sup) { font-size: 0.75em !important; line-height: 0 !important; }
  #scritto-email blockquote { margin: 6px 0 6px 2px; padding-left: 12px; border-left: 2px solid var(--scritto-line); color: var(--scritto-muted); }
  #scritto-email p { margin: 0 0 0.7em; }
  #scritto-email details.scritto-quote { margin-top: 6px; }
  #scritto-email details.scritto-quote > summary { display: inline-block; list-style: none; cursor: pointer; user-select: none;
    padding: 0 8px; border-radius: 6px; line-height: 18px !important; font-size: 12px !important; letter-spacing: 1px;
    color: var(--scritto-muted); background: var(--scritto-line); }
  #scritto-email details.scritto-quote > summary::-webkit-details-marker { display: none; }
  #scritto-email details.scritto-quote[open] > summary { margin-bottom: 8px; }
  #scritto-email details.scritto-quote.scritto-has-match > summary { background: #f6dfa0; color: #3a2a00; }
  img { max-width: 100%; height: auto; }
  table { max-width: 100%; }
  a { color: var(--scritto-link); }
</style></head><body><div id="scritto-email">` + withQuotesCollapsed(bodyHTML) + `</div></body></html>`
}

// emailInAppColors gives the email the app's text colors on the app's card: backgrounds go, gray and black
// text becomes the app's text or its muted text, and colored text stays, lighter or darker to be read on
// the card. A small colored box (a button, a highlight) keeps its own colors. The email reports each change of
// its size, from a quote opening or the page getting wider, so its height is measured again; a folded quote
// with a searched word is marked, and stays folded.
func emailInAppColors(theme *ui.Theme) string {
	hex := func(color s.Color) string {
		resolved := theme.Resolve(color)
		return fmt.Sprintf("#%02x%02x%02x", resolved.R, resolved.G, resolved.B)
	}
	link := "#2f6bff"
	if theme.Dark {
		link = "#7aa5ff"
	}
	tint := theme.Resolve(colors.selection)
	selection := fmt.Sprintf("rgba(%d,%d,%d,%.2f)", tint.R, tint.G, tint.B, float32(tint.A)/255)
	return fmt.Sprintf(`(function (dark, text, muted, link, card, selection) {
  const root = document.getElementById('scritto-email');
  if (!root) return;
  let selectionStyle = document.getElementById('scritto-selection');
  if (!selectionStyle) {
    selectionStyle = document.createElement('style');
    selectionStyle.id = 'scritto-selection';
    document.head.appendChild(selectionStyle);
    let reportAsked = null;
    document.addEventListener('selectionchange', () => {
      clearTimeout(reportAsked);
      reportAsked = setTimeout(() => { location.href = 'scritto:selection'; }, 200);
    });
  }
  selectionStyle.textContent = '::selection, ::selection:window-inactive { background: ' + selection + '; }';
  const parse = (value) => {
    const numbers = (value.match(/[\d.]+/g) || []).map(Number);
    if (numbers.length < 3) return null;
    return { r: numbers[0], g: numbers[1], b: numbers[2], a: numbers.length > 3 ? numbers[3] : 1 };
  };
  const lightness = (c) => (Math.max(c.r, c.g, c.b) + Math.min(c.r, c.g, c.b)) / 510;
  const isColored = (c) => Math.max(c.r, c.g, c.b) - Math.min(c.r, c.g, c.b) > 40;
  if (!window.scrittoOriginalColors) {
    window.scrittoOriginalColors = [...root.querySelectorAll('*')].map((element) => {
      const style = getComputedStyle(element);
      return { element, inline: element.getAttribute('style'), color: parse(style.color), background: parse(style.backgroundColor), hasImage: style.backgroundImage !== 'none',
        isSmall: element.getBoundingClientRect().height < 120 };
    });
    let measureAsked = false;
    new ResizeObserver(() => {
      if (measureAsked) return;
      measureAsked = true;
      requestAnimationFrame(() => { measureAsked = false; location.href = 'scritto:measure'; });
    }).observe(root);
    for (const quote of root.querySelectorAll('details.scritto-quote')) {
      if (quote.querySelector('mark')) quote.classList.add('scritto-has-match');
    }
  }
  root.style.setProperty('--scritto-text', text);
  root.style.setProperty('--scritto-muted', muted);
  root.style.setProperty('--scritto-link', link);
  const backgroundOf = new Map();
  const inColoredBox = new Set();
  const withLightness = (c, wanted) => {
    const max = Math.max(c.r, c.g, c.b), min = Math.min(c.r, c.g, c.b);
    const l = (max + min) / 510;
    const target = Math.min(Math.max(l, wanted[0]), wanted[1]);
    if (target === l) return 'rgb(' + c.r + ',' + c.g + ',' + c.b + ')';
    const toward = target > l ? 255 : 0;
    const amount = Math.abs(target - l) / Math.abs((toward / 255) - l);
    const mix = (value) => Math.round(value + (toward - value) * amount);
    return 'rgb(' + mix(c.r) + ',' + mix(c.g) + ',' + mix(c.b) + ')';
  };
  for (const original of window.scrittoOriginalColors) {
    const element = original.element;
    const parent = element.parentElement;
    let background = backgroundOf.get(parent) || { r: 255, g: 255, b: 255, a: 1 };
    let keepsOwnColors = inColoredBox.has(parent);
    if (original.inline === null) element.removeAttribute('style'); else element.setAttribute('style', original.inline);
    if (!keepsOwnColors && original.background && original.background.a > 0.05) {
      if (isColored(original.background) && original.isSmall) {
        keepsOwnColors = true;
      } else {
        background = original.background;
        element.style.setProperty('background-color', 'transparent', 'important');
      }
    }
    if (!keepsOwnColors && original.hasImage) element.style.setProperty('background-image', 'none', 'important');
    backgroundOf.set(element, background);
    if (keepsOwnColors) { inColoredBox.add(element); continue; }
    const color = original.color;
    if (!color || element.closest('mark')) continue;
    if (isColored(color)) {
      element.style.setProperty('color', withLightness(color, dark ? [0.6, 0.9] : [0.12, 0.5]), 'important');
    } else if (element.tagName === 'A') {
      element.style.setProperty('color', link, 'important');
    } else {
      const stands = Math.abs(lightness(color) - lightness(background)) >= 0.45;
      element.style.setProperty('color', stands ? text : muted, 'important');
    }
  }
})(%t, %q, %q, %q, %q, %q)`, theme.Dark, hex(colors.foreground), hex(colors.mutedForeground), link, hex(colors.card), selection)
}

const measureEmailHeight = "Math.ceil(document.getElementById('scritto-email').getBoundingClientRect().bottom)"

// emailBody is the email's own page, as tall as the email: it does not scroll by itself.
func emailBody(messageID string, bodyHTML string) {
	if MainWindow == nil {
		emailBodyAsText(messageID, bodyHTML)
		return
	}
	view, err := MainWindow.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true}, ScrollToContainer: true})
	if err != nil {
		emailBodyAsText(messageID, bodyHTML)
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
		go view.Page().Eval(`document.documentElement.style.colorScheme = "` + colorScheme + `"; document.documentElement.style.background = "` + cardColor + `";` + emailInAppColors(theme))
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
	readSelection := func() {
		go func() {
			answer, err := view.Page().Eval("String(window.getSelection() || '')")
			text, ok := answer.(string)
			if err != nil || !ok {
				return
			}
			context.Post(func() { showSelectionInEmail(messageID, text) })
		}()
	}
	ui.OnCleanup(func() { showSelectionInEmail(messageID, "") })
	view.Page().OnWillNavigate(func(event *mygo.NavigateEvent) {
		if event.URL == "scritto:selection" {
			event.PreventDefault()
			readSelection()
			return
		}
		if strings.HasPrefix(event.URL, "scritto:") {
			event.PreventDefault()
			context.Post(measure)
			return
		}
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
func emailBodyAsText(messageID string, bodyHTML string) {
	theme := editorTheme()
	theme.Link = s.Hex("#2f6bff")
	lineBreaks := regexp.MustCompile(`(?i)<br\s*/?>`)
	document := richtext.NewDocument(richtext.ParseHTML(lineBreaks.ReplaceAllString(bodyHTML, "</p><p>")))
	ui.Effect(func() {
		anchor, caret := document.Selection()
		ui.Untrack(func() bool {
			showSelectionInEmail(messageID, document.Text().Slice(min(anchor, caret), max(anchor, caret)).String())
			return true
		})
	})
	ui.OnCleanup(func() { showSelectionInEmail(messageID, "") })
	richtext.EditorBase(document, richtext.EditorOptions{
		Label: "Email", ReadOnly: true, Font: sansFont, FontSize: emailTextSize, LineHeight: 1.6, NoScrollbar: true, Theme: theme,
		OnLink: func(url string) { ui.Current().OpenURL(url) },
	}).Style(s.Width(s.Fill), s.Padding(2, 0, 6, 0))
}
