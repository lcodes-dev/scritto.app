package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"scritto/screens"
)

// TestDrawThemeAppIcons draws the Dock pictures of the theme icons again, with SCRITTO_DRAW_ICONS set,
// on a Mac, with WebKit.
func TestDrawThemeAppIcons(t *testing.T) {
	if os.Getenv("SCRITTO_DRAW_ICONS") == "" {
		t.Skip("set SCRITTO_DRAW_ICONS to draw the icons again")
	}
	paper, err := os.ReadFile("icons/icon-paper.svg")
	if err != nil {
		t.Fatal(err)
	}
	drawings := t.TempDir()
	for _, name := range themeAppIconNames() {
		themeID, dark := themeAndLookOf(name)
		drawing := filepath.Join(drawings, name+".svg")
		if err := os.WriteFile(drawing, screens.ThemeAppIconDrawing(paper, themeID, dark), 0o644); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command("swift", "../../tools/draw-svg.swift", drawing, drawing+".png", "512").CombinedOutput(); err != nil {
			t.Fatal(string(output), err)
		}
		picture, err := os.ReadFile(drawing + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("icons", "themes", name+".png"), picture, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// themeAppIconNames are the theme icons, as "sage-dark".
func themeAppIconNames() []string {
	names := []string{}
	for _, themeID := range themeIDs {
		names = append(names, themeID+"-light", themeID+"-dark")
	}
	return names
}
