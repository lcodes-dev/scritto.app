package main

import (
	"embed"
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"scritto/screens"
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
	//go:embed icons/icon-paper.svg
	paperDrawing []byte
	//go:embed icons/themes
	themePictures embed.FS
)

var themeIDs = []string{"paper", "night", "sage", "harbour", "clay", "lilac"}

// themeAppIconNames are the theme icons, as "sage-dark".
func themeAppIconNames() []string {
	names := []string{}
	for _, themeID := range themeIDs {
		names = append(names, themeID+"-light", themeID+"-dark")
	}
	return names
}

func themeAndLookOf(name string) (string, bool) {
	themeID, look, _ := strings.Cut(name, "-")
	return themeID, look == "dark"
}

var shownAppIcon string

// showAppIcon shows the icon chosen in Settings: in the Dock while the app runs (Finder keeps the one it
// was built with), or, on Linux, saved in the person's own icon folder under the app's id, which desktops
// look in before the installed icons. The theme icon is the theme's, light or dark as the app shows.
func showAppIcon(appIcon string, themeID string, dark bool) {
	name := appIcon
	if appIcon == "theme" {
		look := "light"
		if dark {
			look = "dark"
		}
		name = themeID + "-" + look
	}
	if name == shownAppIcon {
		return
	}
	shownAppIcon = name
	switch runtime.GOOS {
	case "darwin":
		mygo.App.Dock.SetIcon(appIconPicture(appIcon, name))
	case "linux":
		showLinuxAppIcon(appIconDrawing(appIcon, name))
	}
}

func appIconPicture(appIcon string, name string) []byte {
	switch appIcon {
	case "plum":
		return plumPicture
	case "green":
		return greenPicture
	case "theme":
		picture, err := themePictures.ReadFile("icons/themes/" + name + ".png")
		if err == nil {
			return picture
		}
	}
	return nil
}

func appIconDrawing(appIcon string, name string) []byte {
	switch appIcon {
	case "plum":
		return plumDrawing
	case "green":
		return greenDrawing
	case "theme":
		themeID, dark := themeAndLookOf(name)
		if themeID == "paper" && !dark {
			return nil
		}
		return screens.ThemeAppIconDrawing(paperDrawing, themeID, dark)
	}
	return nil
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
