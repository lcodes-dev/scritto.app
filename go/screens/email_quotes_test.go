package screens

import (
	"strings"
	"testing"
)

func TestQuotedMailIsFolded(t *testing.T) {
	cases := []struct{ name, body, shown, folded string }{
		{"gmail", `<div dir="ltr">Sounds good, see you then.</div><br><div class="gmail_quote"><div class="gmail_attr">On Mon, 3 Nov 2026 at 10:00, Anna &lt;anna@example.com&gt; wrote:<br></div><blockquote class="gmail_quote">Lunch on Friday?</blockquote></div>`,
			"Sounds good", "Lunch on Friday?"},
		{"apple", `<div>Perfetto, grazie.</div><div><br><blockquote><div>Il giorno 3 nov 2026, alle ore 10:00, Anna ha scritto:</div><div>Ti mando il preventivo.</div></blockquote></div>`,
			"Perfetto", "Ti mando il preventivo."},
		{"attribution before the blockquote", `<p>Yes.</p><p>On Mon, 3 Nov 2026, Anna wrote:</p><blockquote>Can we meet?</blockquote>`,
			"Yes.", "On Mon, 3 Nov 2026, Anna wrote:"},
		{"outlook", `<p>Ok, procediamo.</p><hr><div style="border-top:solid #E1E1E1 1pt"><p><b>Da:</b> Mario Rossi<br><b>Inviato:</b> lunedì 3 novembre 2026<br><b>Oggetto:</b> Preventivo</p></div><p>Ecco il preventivo.</p>`,
			"Ok, procediamo.", "Ecco il preventivo."},
		{"plain text", `<div style="white-space: pre-wrap">Thanks, that works.

On Mon, 3 Nov 2026 at 10:00, Anna &lt;anna@example.com&gt; wrote:
&gt; Shall we say 11?
&gt; Anna</div>`,
			"Thanks, that works.", "Shall we say 11?"},
	}
	for _, example := range cases {
		folded := withQuotesCollapsed(example.body)
		at := strings.Index(folded, `<details class="scritto-quote">`)
		if at < 0 {
			t.Errorf("%s: nothing folded: %s", example.name, folded)
			continue
		}
		if !strings.Contains(folded[:at], example.shown) || !strings.Contains(folded[at:], example.folded) {
			t.Errorf("%s: folded the wrong part: %s", example.name, folded)
		}
	}
}

func TestEmailsThatAreNotRepliesStayAsTheyAre(t *testing.T) {
	for _, body := range []string{
		`<blockquote>A quote opening a newsletter</blockquote><p>And the rest of it, which is long enough to be the email itself and not a quote of earlier mail at all, as it goes on.</p>`,
		`<div class="gmail_quote">Only forwarded text</div>`,
		`<p>Hello</p><p>> not a quote, just a line</p>`,
		`<div style="white-space: pre-wrap">Ciao,
the meeting is at 10.</div>`,
	} {
		if folded := withQuotesCollapsed(body); strings.Contains(folded, "details") {
			t.Errorf("folded %s", body)
		}
	}
}
