package screens

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func TestChangingTheThemeOrTheLookKeepsWhereSettingsIsScrolled(t *testing.T) {
	scritto, err := core.OpenScritto(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := scritto.EnterLicence(ctx, testLicenceCode); err != nil {
		t.Fatal(err)
	}
	if err := scritto.AddDemoMailbox(20); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 700, ui.TesterOptions{Now: time.Now()})
	tt.Frame()
	store.goToPage(settingsPage)
	tt.Advance(200 * time.Millisecond)
	tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 900)
	tt.Advance(200 * time.Millisecond)
	scrolled := keptScroll("settings").Y()
	if scrolled < 100 {
		t.Fatalf("settings scrolled only %v", scrolled)
	}
	for _, change := range []func(){
		func() { chooseLook("sage", "light") },
		func() { chooseLook("sage", "dark") },
		func() { chooseAppIcon("green") },
	} {
		change()
		tt.Advance(200 * time.Millisecond)
		if y := keptScroll("settings").Y(); y < scrolled-1 || y > scrolled+1 {
			t.Fatalf("scrolled to %v after a change, was %v", y, scrolled)
		}
	}
}
