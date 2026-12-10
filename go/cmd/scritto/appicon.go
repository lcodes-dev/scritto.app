package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// The app is built with Paper; the others replace it on this computer.
var (
	//go:embed icons/icon-plum.png
	plumPicture []byte
	//go:embed icons/icon-green.png
	greenPicture []byte
	//go:embed icons/icon-plum.svg
	plumDrawing []byte
	//go:embed icons/icon-green.svg
	greenDrawing []byte
)

// showAppIcon shows the icon chosen in Settings: in the Dock while the app runs (Finder keeps the one it
// was built with), or, on Linux, saved in the person's own icon folder under the app's id, which desktops
// look in before the installed icons.
func showAppIcon(appIcon string) {
	pictures := map[string][]byte{"plum": plumPicture, "green": greenPicture}
	drawings := map[string][]byte{"plum": plumDrawing, "green": greenDrawing}
	switch runtime.GOOS {
	case "darwin":
		mygo.App.Dock.SetIcon(pictures[appIcon])
	case "linux":
		showLinuxAppIcon(drawings[appIcon])
	}
}

func showLinuxAppIcon(drawing []byte) {
	dataFolder := os.Getenv("XDG_DATA_HOME")
	if dataFolder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dataFolder = filepath.Join(home, ".local", "share")
	}
	iconThemeFolder := filepath.Join(dataFolder, "icons", "hicolor")
	replacement := filepath.Join(iconThemeFolder, "scalable", "apps", "app.scritto.mail.svg")
	if drawing != nil {
		if os.MkdirAll(filepath.Dir(replacement), 0o755) != nil || os.WriteFile(replacement, drawing, 0o644) != nil {
			return
		}
	} else {
		os.Remove(replacement)
	}
	// Icon caches notice a change by the theme folder's modification time.
	now := time.Now()
	os.Chtimes(iconThemeFolder, now, now)
}
