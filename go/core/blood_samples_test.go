package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteBloodSamplesCleaned writes each sample email of the Blood port as this app cleans it, to
// samples/cleaned, where the port's tests read them. SCRITTO_BLOOD_SAMPLES is app/emailpage/samples of the main branch.
func TestWriteBloodSamplesCleaned(t *testing.T) {
	folder := os.Getenv("SCRITTO_BLOOD_SAMPLES")
	if folder == "" {
		t.Skip("set SCRITTO_BLOOD_SAMPLES to the folder with the sample emails")
	}
	samples, err := filepath.Glob(filepath.Join(folder, "*.*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range samples {
		if strings.Contains(path, "hostile") {
			continue
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		cleaned := ""
		if strings.HasSuffix(path, ".txt") {
			cleaned = plainTextAsHTML(string(contents))
		} else {
			cleaned = makeHTMLSafeToShow(string(contents))
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".html"
		if err := os.WriteFile(filepath.Join(folder, "cleaned", name), []byte(cleaned), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
