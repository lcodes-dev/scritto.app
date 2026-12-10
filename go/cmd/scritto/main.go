// Scritto: mail, to-dos, calendar and notes on this computer, in one window.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"scritto/core"
	"scritto/screens"
)

// profileFolder is SCRITTO_PROFILE when set, or the Go app's own folder in Application Support.
func profileFolder() string {
	if folder := os.Getenv("SCRITTO_PROFILE"); folder != "" {
		return folder
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "app.scritto.go", "profile")
}

func main() {
	scritto, err := core.OpenScritto(profileFolder())
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	screens.ShowChosenAppIcon = showAppIcon
	mygo.App.WhenReady(func() {
		if settings, err := scritto.ReadSettingsScreen(); err == nil {
			showAppIcon(settings.AppIcon)
		}
		screens.MainWindow = mygo.NewWindow(mygo.WindowOptions{
			Title:         "Scritto",
			Width:         1400,
			Height:        940,
			MinWidth:      480,
			MinHeight:     480,
			TitleBarStyle: mygo.TitleBarHidden,
			Content:       ui.View(screens.AppView(ctx, scritto)),
		})
		if err := scritto.StartSyncing(ctx); err != nil {
			log.Print(err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
