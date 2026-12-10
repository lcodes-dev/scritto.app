package core

import (
	"os"
	"testing"
	"time"
)

// Needs the downloaded model, in the folder SCRITTO_BUNDLE_MODEL_FOLDER names.
func TestTheModelTellsNewslettersAndNotificationsFromPersonalMailInManyLanguages(t *testing.T) {
	folder := os.Getenv("SCRITTO_BUNDLE_MODEL_FOLDER")
	if folder == "" {
		t.Skip("no model")
	}
	started := time.Now()
	model, err := loadBundleModel(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("loaded in %s", time.Since(started))
	mail := []struct{ bundle, text string }{
		{"newsletters", "This week in Rust: new releases, articles and events"},
		{"newsletters", "Offerte imperdibili solo per questo weekend sul nostro shop"},
		{"newsletters", "Nieuwsbrief december: tips, nieuws en acties"},
		{"notifications", "Security alert: a new device signed in to your Google account"},
		{"notifications", "Bonifico ricevuto: 1.200,00 EUR"},
		{"notifications", "Código de verificação: 731552"},
		{"", "Ciao Lorenzo, domani riesci a passare in studio verso le 11?"},
		{"", "Lieber Lorenzo, vielen Dank für das nette Gespräch gestern"},
		{"", "Hej, kan vi ses på fredag och prata om projektet?"},
	}
	for _, message := range mail {
		started := time.Now()
		bundle, err := model.guessBundle(message.text)
		if err != nil {
			t.Fatal(err)
		}
		if bundle != message.bundle {
			t.Errorf("%q went with %q, not %q", message.text, bundle, message.bundle)
		}
		t.Logf("%s in %s", message.text, time.Since(started))
	}
}
