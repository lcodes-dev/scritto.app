package screens

import (
	_ "embed"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type themeChoice struct {
	ID          string
	Name        string
	Description string
	Swatches    []string
	HeadingFont string
	Light       map[string]string
	Dark        map[string]string
}

// palette holds the theme's colors, each a light and dark pair that follows the appearance.
type palette struct {
	background, foreground, card, muted, mutedForeground, faint, border, input, ring      s.Color
	hover, selected, primary, primaryForeground, primarySoft, primarySoftForeground       s.Color
	ok, okSoft, warn, warnSoft, destructive, toast, toastForeground, confirm, confirmText s.Color
	popover, popoverForeground, control, selection, link                                  s.Color
	sidebar, sidebarForeground, sidebarMuted, sidebarFaint, sidebarBorder                 s.Color
	sidebarHover, sidebarSelected, sidebarSelectedForeground, sidebarControl              s.Color
}

const (
	sansFont       = "Geist"
	radius         = 8
	cardRadius     = 16
	bodyFontSize   = 14
	defaultThemeID = "paper"
)

// colors is the palette of the theme shown; the view is made again when the theme changes.
var colors palette
var headingFont = "Newsreader"

var palettesByTheme = map[string]palette{}

func themeWithID(id string) themeChoice {
	for _, theme := range themes {
		if theme.ID == id {
			return theme
		}
	}
	return themes[0]
}

func useTheme(id string) {
	theme := themeWithID(id)
	headingFont = theme.HeadingFont
	if made, ok := palettesByTheme[theme.ID]; ok {
		colors = made
		return
	}
	pair := func(token string) s.Color {
		return s.LightDark(s.Hex(theme.Light[token]), s.Hex(theme.Dark[token]))
	}
	// Links are in the theme's main colour; where that is the text's own colour, in its warm one.
	linkToken := func(tokens map[string]string) string {
		if strings.EqualFold(tokens["primary"], tokens["foreground"]) {
			return tokens["warn"]
		}
		return tokens["primary"]
	}
	colors = palette{
		background: pair("background"), foreground: pair("foreground"), card: pair("card"),
		muted: pair("muted"), mutedForeground: pair("muted-foreground"), faint: pair("faint"),
		border: pair("border"), input: pair("input"), ring: pair("ring"),
		hover: pair("hover"), selected: pair("selected"), primary: pair("primary"),
		primaryForeground: pair("primary-foreground"), primarySoft: pair("primary-soft"),
		primarySoftForeground: pair("primary-soft-foreground"),
		ok:                    pair("ok"), okSoft: pair("ok-soft"), warn: pair("warn"), warnSoft: pair("warn-soft"),
		destructive: pair("destructive"), toast: pair("toast"), toastForeground: pair("toast-foreground"),
		confirm: pair("confirm"), confirmText: pair("confirm-foreground"),
		popover: pair("popover"), popoverForeground: pair("popover-foreground"), control: pair("control"), selection: pair("selection"),
		link:    s.LightDark(s.Hex(linkToken(theme.Light)), s.Hex(linkToken(theme.Dark))),
		sidebar: pair("sidebar"), sidebarForeground: pair("sidebar-foreground"),
		sidebarMuted: pair("sidebar-muted"), sidebarFaint: pair("sidebar-faint"),
		sidebarBorder: pair("sidebar-border"), sidebarHover: pair("sidebar-hover"),
		sidebarSelected:           pair("sidebar-selected"),
		sidebarSelectedForeground: pair("sidebar-selected-foreground"),
		sidebarControl:            pair("sidebar-control"),
	}
	palettesByTheme[theme.ID] = colors
}

// windowThemes are the theme's light and dark looks for MyGo's own widgets.
func windowThemes(id string) (*ui.Theme, *ui.Theme) {
	theme := themeWithID(id)
	made := func(tokens map[string]string, base *ui.Theme) *ui.Theme {
		look := *base
		look.Background = s.Hex(tokens["background"])
		look.Surface = s.Hex(tokens["card"])
		look.SurfaceHover = s.Hex(tokens["hover"])
		look.SurfacePressed = s.Hex(tokens["selected"])
		look.Border = s.Hex(tokens["border"])
		look.Text = s.Hex(tokens["foreground"])
		look.TextMuted = s.Hex(tokens["muted-foreground"])
		look.Accent = s.Hex(tokens["primary"])
		look.AccentHover = s.Hex(tokens["primary"]).Alpha(0.9)
		look.AccentPressed = s.Hex(tokens["primary"]).Alpha(0.8)
		look.AccentText = s.Hex(tokens["primary-foreground"])
		look.InactiveAccent = s.Hex(tokens["primary"])
		look.Danger = s.Hex(tokens["destructive"])
		look.Warning = s.Hex(tokens["warn"])
		look.Success = s.Hex(tokens["ok"])
		look.Focus = s.Hex(tokens["ring"])
		look.Selection = s.Hex(tokens["selection"])
		look.Inverse = s.Hex(tokens["toast"])
		look.InverseText = s.Hex(tokens["toast-foreground"])
		look.Radius = radius
		look.FontSize = bodyFontSize
		look.Font = sansFont
		return &look
	}
	return made(theme.Light, ui.LightTheme()), made(theme.Dark, ui.DarkTheme())
}

// showLook sets the window to the theme and appearance chosen in Settings.
func showLook(themeID string, appearance string) {
	useTheme(themeID)
	light, dark := windowThemes(themeID)
	c := ui.Current()
	switch appearance {
	case "light":
		c.SetTheme(light)
	case "dark":
		c.SetTheme(dark)
	default:
		c.SetThemes(light, dark)
	}
}

//go:embed fonts/Geist.ttf
var geistFont []byte

//go:embed fonts/Newsreader.ttf
var newsreaderFont []byte

func registerFonts() error {
	if err := ui.RegisterFont(geistFont, "Geist"); err != nil {
		return err
	}
	return ui.RegisterFont(newsreaderFont, "Newsreader")
}

//go:embed appicons/paper.svg
var paperLogo []byte

//go:embed appicons/plum.svg
var plumLogo []byte

//go:embed appicons/green.svg
var greenLogo []byte

var parsedAppLogo *ui.SVG

func appLogo() *ui.SVG {
	if parsedAppLogo == nil {
		parsedAppLogo = ui.MustParseSVG(paperLogo)
	}
	return parsedAppLogo
}
