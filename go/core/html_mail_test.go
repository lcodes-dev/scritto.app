package core

import (
	"strings"
	"testing"
)

func TestScriptsAndEventHandlersAreRemoved(t *testing.T) {
	safe := makeHTMLSafeToShow(`<p onclick="steal()">Hi</p><script>steal()</script><iframe src="https://x.test"></iframe>`)
	expectEqual(t, safe, "<p>Hi</p>")
}

func TestNewsletterLayoutAndStylesAreKept(t *testing.T) {
	safe := makeHTMLSafeToShow(`<style>.a{color:red}</style><table width="600" cellpadding="0"><tr><td class="a" style="padding:8px">Hi</td></tr></table>`)
	for _, kept := range []string{`<style>.a{color:red}</style>`, `<table width="600" cellpadding="0">`, `<td class="a" style="padding:8px">`} {
		if !strings.Contains(safe, kept) {
			t.Errorf("%s is missing from %s", kept, safe)
		}
	}
}

func TestPlainTextKeepsLinesAndLinksWebAddresses(t *testing.T) {
	expectEqual(t, plainTextAsHTML("Hi <you>\nsee https://scritto.app now"),
		"<div style=\"white-space: pre-wrap; word-wrap: break-word\">Hi &lt;you&gt;\nsee <a href=\"https://scritto.app\">https://scritto.app</a> now</div>")
}

func TestLinksToScriptsLoseTheirAddress(t *testing.T) {
	expectEqual(t, makeHTMLSafeToShow(`<a href=" javascript:steal()">Hi</a>`), `<a rel="noopener noreferrer">Hi</a>`)
}
