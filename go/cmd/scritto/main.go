// Scritto: mail, to-dos, calendar and notes on this computer, in one window.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"scritto/core"
	"scritto/screens"
)

// profileFolder is SCRITTO_PROFILE when set, or the Go app's own folder in Application Support on a Mac
// and in the data folder (XDG_DATA_HOME, ~/.local/share) on Linux.
func profileFolder() string {
	if folder := os.Getenv("SCRITTO_PROFILE"); folder != "" {
		return folder
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "app.scritto.go", "profile")
	}
	dataFolder := os.Getenv("XDG_DATA_HOME")
	if dataFolder == "" {
		dataFolder = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dataFolder, "app.scritto.go", "profile")
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	scritto, err := core.OpenScritto(profileFolder())
	if err != nil {
		log.Fatal(err)
	}
	if keyFile, ok := core.MCPKeyFileLocation(); ok {
		scritto.KeepMCPKeyFileAt(keyFile)
	}
	scritto.ConnectInstalledClaudeCodeAndCodex()
	scritto.UseTheBundleModelFrom(core.BundleModelAddress)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	screens.ShowChosenAppIcon = showAppIcon
	mygo.App.OnSecondInstance(func([]string, string) { screens.BringTheWindowForward() })
	mygo.App.OnNotificationClick(screens.OpenNotification)
	mygo.App.OnOpenURL(func(address string) {
		if strings.HasPrefix(strings.ToLower(address), "mailto:") {
			screens.WriteEmailFromMailtoLink(address)
		}
	})
	mygo.App.WhenReady(func() {
		if err := screens.Setup(); err != nil {
			log.Print(err)
		}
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
