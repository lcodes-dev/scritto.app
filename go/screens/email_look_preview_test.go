package screens

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// TestWriteEmailLookPreview writes a page with an email in each theme, light and dark, to the folder
// SCRITTO_SCREENSHOTS names: its links and the words found in it.
func TestWriteEmailLookPreview(t *testing.T) {
	folder := os.Getenv("SCRITTO_SCREENSHOTS")
	if folder == "" {
		t.Skip("set SCRITTO_SCREENSHOTS to a folder to write the preview")
	}
	body := `<p>Buongiorno,</p><p>in allegato trasmettiamo la lettera ricevuta da Botta S.p.A. Prenota qui:
https://www.google.com/url?q=https://prenota.zerocoda.it/prenotazione/&amp;sa=E</p>
<p>Il programma è su <a href="https://example.com" style="color:#1a0dab">il nostro sito</a> e su www.example.org.</p>
<p>Grazie,<br>Lorenzo</p>
<p>Il giorno 11 dic 2026, Stefania ha scritto:</p><blockquote>in allegato la lettera</blockquote>`
	if store == nil {
		store = &appStore{filters: screenSignal(core.InboxFilters{})}
	}
	conversationFind = screenSignal(conversationFinding{text: "lettera"})
	var frames strings.Builder
	for _, theme := range themes {
		useTheme(theme.ID)
		light, dark := windowThemes(theme.ID)
		for _, look := range []themeLook{{"light", light}, {"dark", dark}} {
			card := look.theme.Resolve(colors.card)
			page := pageForEmailBody(withSearchWordsMarked(body))
			page = strings.Replace(page, `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">`, "", 1)
			page = strings.Replace(page, "</body>", "<script>document.documentElement.style.colorScheme = '"+look.name+"'; document.documentElement.style.background = '"+cssColor(card)+"';"+emailInAppColors(look.theme)+"</script></body>", 1)
			frames.WriteString(`<figure style="margin:0;background:` + cssColor(card) + `;border-radius:12px;padding:12px 18px">` +
				`<figcaption style="font:12px system-ui;color:` + cssColor(look.theme.Resolve(colors.mutedForeground)) + `">` + theme.Name + " " + look.name + `</figcaption>` +
				`<iframe style="border:0;width:100%;height:230px;color-scheme:` + look.name + `" srcdoc="` + html.EscapeString(page) + `"></iframe></figure>`)
		}
	}
	page := `<!doctype html><html><head><meta charset="utf-8"></head><body style="margin:0;padding:16px;background:#888;display:grid;grid-template-columns:1fr 1fr;width:1100px;gap:12px">` + frames.String() + `</body></html>`
	if err := os.WriteFile(filepath.Join(folder, "email-look.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
}

type themeLook struct {
	name  string
	theme *ui.Theme
}
