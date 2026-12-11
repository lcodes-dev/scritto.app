package screens

import (
	"fmt"
	"strconv"
	"strings"
)

// ThemeAppIconDrawing is the Paper app icon drawn again in a theme's colors, light or dark:
// the background, the cards, the drop cap, the check and the lines take the theme's own.
func ThemeAppIconDrawing(paperDrawing []byte, themeID string, dark bool) []byte {
	theme := themeWithID(themeID)
	tokens := theme.Light
	if dark || themeID == "night" {
		tokens = theme.Dark
	}
	letter := tokens["primary"]
	check := tokens["primary"]
	if strings.EqualFold(tokens["primary"], tokens["foreground"]) {
		check = "#3D5BD6"
		if dark {
			check = "#6E8BFF"
		}
	}
	top, bottom, card := tokens["sidebar"], mixColors(tokens["background"], tokens["foreground"], 0.08), tokens["card"]
	shadow := "#3a2010"
	if dark || themeID == "night" {
		top, bottom = mixColors(tokens["card"], tokens["foreground"], 0.06), tokens["background"]
		card = mixColors(tokens["card"], tokens["foreground"], 0.10)
		shadow = "#000000"
	}
	line := mixColors(card, tokens["foreground"], 0.16)
	softLine := mixColors(card, tokens["foreground"], 0.12)
	replacer := strings.NewReplacer(
		"#F3EEE6", top, "#DDD3C5", bottom, "#FFFDF9", card, "#201D19", letter, "#3D5BD6", check,
		"#DCD2C4", line, "#E3DBCF", softLine, "#3a2010", shadow, "#503719", shadow,
	)
	return []byte(replacer.Replace(string(paperDrawing)))
}

// mixColors is the color part of the way from one hex color to another.
func mixColors(from string, to string, part float64) string {
	channel := func(hex string, index int) float64 {
		value, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#")[index*2:index*2+2], 16, 8)
		return float64(value)
	}
	mixed := "#"
	for index := range 3 {
		mixed += fmt.Sprintf("%02X", int(channel(from, index)*(1-part)+channel(to, index)*part+0.5))
	}
	return mixed
}
