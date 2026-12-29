package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"scritto/core"
)

// TestWriteBloodSamplePages writes the page this app shows for each cleaned sample email of the Blood port,
// light and dark, with its script for the app's colors, and the email with its quotes folded.
// SCRITTO_BLOOD_SAMPLES is app/emailpage/samples of the main branch, and SCRITTO_BLOOD_PAGES a folder for the pages.
func TestWriteBloodSamplePages(t *testing.T) {
	samples, pages := os.Getenv("SCRITTO_BLOOD_SAMPLES"), os.Getenv("SCRITTO_BLOOD_PAGES")
	if samples == "" || pages == "" {
		t.Skip("set SCRITTO_BLOOD_SAMPLES and SCRITTO_BLOOD_PAGES")
	}
	if store == nil {
		store = &appStore{filters: screenSignal(core.InboxFilters{})}
	}
	conversationFind = screenSignal(conversationFinding{})
	useTheme(defaultThemeID)
	light, dark := windowThemes(defaultThemeID)
	cleaned, err := filepath.Glob(filepath.Join(samples, "cleaned", "*.html"))
	if err != nil || len(cleaned) == 0 {
		t.Fatal("no cleaned samples", err)
	}
	write := func(path string, contents string) {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range cleaned {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(path), ".html")
		write(filepath.Join(samples, "folded", name+".html"), withQuotesCollapsed(string(contents)))
		for _, look := range []themeLook{{"light", light}, {"dark", dark}} {
			page := pageForEmailBody(string(contents))
			page = strings.Replace(page, "default-src 'none'; img-src data:;", "default-src 'none'; script-src 'unsafe-inline'; img-src data:;", 1)
			page = strings.Replace(page, "</body>", "<script>document.documentElement.style.colorScheme = '"+look.name+"'; document.documentElement.style.background = '"+
				cssColor(look.theme.Resolve(colors.card))+"';"+emailInAppColors(look.theme)+"</script></body>", 1)
			write(filepath.Join(pages, name+"-"+look.name+".html"), page)
		}
	}
}
