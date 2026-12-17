package screens

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

const columnWidth = 800

// typingPause is how long typing stops before what was typed is saved.
const typingPause = 400 * time.Millisecond

// saveAfterTypingPauses gives soon, which saves once typing pauses, and now, which saves at
// once when a save is waiting. A save still waiting when the view goes away is made then.
func saveAfterTypingPauses(save func()) (soon func(), now func()) {
	c := ui.Current()
	var cancelWaitingSave func()
	now = func() {
		if cancelWaitingSave == nil {
			return
		}
		cancelWaitingSave()
		cancelWaitingSave = nil
		save()
	}
	soon = func() {
		if cancelWaitingSave != nil {
			cancelWaitingSave()
		}
		cancelWaitingSave = c.After(typingPause, func() {
			cancelWaitingSave = nil
			save()
		})
	}
	ui.OnCleanup(now)
	return soon, now
}

func icon(name string, size float32, color s.Color) ui.Element {
	return ui.Icon(iconSVG(name)).Style(s.Width(size), s.Height(size), s.TextColor(color), s.NoShrink(true))
}

func heading(text any, size float32) s.Attr {
	return s.Of(s.Font(headingFont), s.FontSize(size), s.FontWeight(s.Semibold), s.TextColor(colors.foreground))
}

// shownTitle is a title as lists show it: one pasted with web addresses shows its words and the site.
func shownTitle(title string) string {
	if strings.Contains(title, "://") || strings.Contains(title, "www.") {
		return core.TitleFromPassage(title)
	}
	return title
}

// titleSpans is a title as lists show it, its site styled as a link: "Prenota qui · prenota.zerocoda.it".
func titleSpans(title string) []ui.Span {
	if !strings.Contains(title, "://") && !strings.Contains(title, "www.") {
		return []ui.Span{{Text: title}}
	}
	text, site := core.TitleAndSite(title)
	spans := []ui.Span{}
	if text != "" {
		spans = append(spans, ui.Span{Text: text})
	}
	if site != "" {
		if text != "" {
			spans = append(spans, ui.Span{Text: " · ", Style: s.Of(s.TextColor(colors.faint))})
		}
		spans = append(spans, ui.Span{Text: site, Style: linkStyle()})
	}
	return spans
}

// linkStyle is how a link looks in the app's text: the theme's link colour with a soft underline.
func linkStyle() s.Attr {
	return s.Of(s.TextColor(colors.link), s.Underline(true), s.DecorationColor(colors.link.Alpha(0.45)), s.UnderlineOffset(2))
}

// addressRanges colour the web addresses in a field's text as links.
func addressRanges(text string) []ui.TextRange {
	ranges := []ui.TextRange{}
	for _, place := range core.AddressPlaces(text) {
		ranges = append(ranges, ui.TextRange{Start: place[0], End: place[1], Color: colors.link})
	}
	return ranges
}

// titleSize is smaller for a long title, or one in capitals, so it takes fewer lines.
func titleSize(title string, size float32) float32 {
	length := len([]rune(title))
	if strings.ToUpper(title) == title && strings.ToLower(title) != title {
		length = length * 3 / 2
	}
	switch {
	case length > 110:
		return size * 0.72
	case length > 60:
		return size * 0.82
	}
	return size
}

func textStyle(size float32, color s.Color) s.Attr {
	return s.Of(s.FontSize(size), s.TextColor(color))
}

func dot(size float32, color s.Color) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.Background(color), s.NoShrink(true))
}

type buttonLook string

const (
	bordered buttonLook = "bordered"
	quiet    buttonLook = "quiet"
	soft     buttonLook = "soft"
	primary  buttonLook = "primary"
	danger   buttonLook = "danger"
	confirm  buttonLook = "confirm"
)

func buttonBox(look buttonLook) s.Attr {
	switch look {
	case quiet, danger:
		return s.Of(s.Hover(s.Background(colors.hover)), s.Pressed(s.Background(colors.selected)))
	case soft:
		return s.Of(s.Background(colors.primarySoft), s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.8)))
	case primary, confirm:
		return s.Of(s.Background(colors.primary), s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.8)))
	}
	return s.Of(s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control),
		s.Hover(s.Background(colors.muted)), s.Pressed(s.Background(colors.selected)))
}

func buttonLabelColor(look buttonLook) s.Color {
	switch look {
	case quiet:
		return colors.mutedForeground
	case soft:
		return colors.primarySoftForeground
	case primary, confirm:
		return colors.primaryForeground
	case danger:
		return colors.destructive
	}
	return colors.foreground
}

func buttonIconColor(look buttonLook) s.Color {
	switch look {
	case quiet, bordered:
		return colors.mutedForeground
	}
	return buttonLabelColor(look)
}

type buttonOptions struct {
	look       buttonLook
	icon       string
	hideLabel  bool
	shortLabel string
	hint       string
	// key is a letter that does the same while the pointer is over the row the button is on.
	key ui.Key
}

// button is the app's button: plain and bordered unless a look is given.
func button(label string, onPress func(), options buttonOptions) ui.Element {
	if options.look == "" {
		options.look = bordered
	}
	shown := label
	if options.shortLabel != "" {
		shown = options.shortLabel
	}
	element := ui.ButtonBase().Label(label).OnClick(onPress).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Padding(0, 10),
		s.Radius(radius), buttonBox(options.look),
	).Children(func() {
		if options.icon != "" {
			icon(options.icon, 16, buttonIconColor(options.look))
		}
		if !options.hideLabel {
			weight := s.Medium
			if options.look == soft {
				weight = s.Semibold
			}
			labelColor := buttonLabelColor(options.look)
			hover := s.Of()
			if options.look == quiet {
				hover = s.GroupHover(s.TextColor(colors.foreground))
			}
			ui.Text(shown).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(labelColor), s.NoWrap(true), hover)
		}
	}).Group()
	if options.key != 0 {
		element.KeyShortcuts(0, options.key)
	}
	if options.hideLabel {
		tip := label
		if options.key != 0 {
			tip += "  " + ui.ShortcutText(0, options.key)
		}
		element.Tooltip(tip)
	}
	return element
}

func toolbarDivider() ui.Element {
	return ui.Box().Style(s.Margin(0, 6), s.Height(20), s.Width(1), s.Background(colors.border))
}

// pageHeader is the bar at the top of a page, which is also the window's title bar.
func pageHeader(title any, subtitle any, right func()) ui.Element {
	return ui.Row().DragWindow().Style(
		s.Height(64), s.Gap(6), s.Padding(0, 24, 0, 32), s.NoShrink(true),
	).Children(func() {
		backToPreviousPlace()
		ui.Text(stringValue(title)).Style(heading(nil, 28), s.MarginRight(6), s.SingleLine(true))
		if subtitle != nil {
			ui.Text(stringValue(subtitle)).Style(textStyle(13, colors.mutedForeground), s.MarginRight(8), s.SingleLine(true), s.Grow(1))
		} else {
			ui.Spacer()
		}
		if right != nil {
			right()
		}
	})
}

// stringValue lets a header take a fixed text or one that follows a signal.
func stringValue(value any) func() string {
	switch v := value.(type) {
	case string:
		return func() string { return v }
	case func() string:
		return v
	}
	return func() string { return "" }
}

func backToPreviousPlace() {
	ui.Show(func() bool { return store.previousPlace() != nil }, func() {
		name := func() string {
			if place := store.previousPlace(); place != nil {
				return "Back to " + place.name
			}
			return ""
		}
		ui.ButtonBase().Label(name).Tooltip(name).OnClick(store.goBackToPreviousPlace).Style(
			s.Margin(0, 4, 0, -6), s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(radius), s.Hover(s.Background(colors.hover)),
		).Children(func() { icon("back", 17, colors.foreground) })
	})
}

// pageColumn is the calm centered column pages show their content in.
func pageColumn(content func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(columnWidth+48), s.AlignSelf(s.Center), s.Padding(24, 24, 40, 24)).Children(content)
}

// sectionLabel is the small grey label above a group of rows.
func sectionLabel(text string, count *int, right string) ui.Element {
	return ui.Row().Style(s.Gap(8), s.Padding(24, 4, 8, 4)).Children(func() {
		ui.Text(text).Style(textStyle(13, colors.mutedForeground), s.FontWeight(s.Medium))
		if count != nil {
			ui.Textf("%d", *count).Style(textStyle(12, colors.faint))
		}
		if right != "" {
			ui.Text(right).Style(textStyle(12.5, colors.faint), s.Grow(1), s.TextAlign(s.End))
		}
	})
}

func cardStyle() s.Attr {
	return s.Of(s.Overflow(s.Clip), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.border),
		s.Background(colors.card))
}

func card(content func()) ui.Element {
	return ui.Column().Style(cardStyle()).Children(content)
}

// titledCard is a card with its title in its top bar, and whatever the card puts on the right.
func titledCard(title string, count *int, right func(), content func()) ui.Element {
	return card(func() {
		ui.Row().Style(s.Height(48), s.Gap(8), s.Padding(0, 12, 0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.border)).Children(func() {
			ui.Text(title).Style(textStyle(14.5, colors.foreground), s.FontWeight(s.Semibold))
			countText := ""
			if count != nil {
				countText = itoa(*count)
			}
			ui.Text(countText).Style(textStyle(13, colors.faint), s.Grow(1))
			if right != nil {
				right()
			}
		})
		content()
	})
}

var avatarColors = []string{"#D9480F", "#0C8599", "#7048E8", "#C2255C", "#1C7ED6", "#5C940D", "#E67700", "#2B8A3E"}

// avatar is a sender's initials on a color picked from their name, or their brand's logo.
func avatar(name string, size float32, logo string) ui.Element {
	if logo != "" {
		if image := logoImage(logo); image != nil {
			// A white round under the logo, as BIMI logos are drawn for a light background.
			return ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.Background(s.Hex("#ffffff")), s.Overflow(s.Clip), s.NoShrink(true)).
				Children(func() { ui.Image(func() ui.ImageSource { return image }).Style(s.Width(size), s.Height(size)) })
		}
	}
	initials := ""
	for _, word := range strings.Fields(name) {
		if len([]rune(initials)) == 2 {
			break
		}
		initials += strings.ToUpper(string([]rune(word)[0]))
	}
	sum := 0
	for _, character := range name {
		sum += int(character)
	}
	color := s.Hex(avatarColors[sum%len(avatarColors)])
	return ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.Background(color),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(initials).Style(s.FontSize(size*0.4), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
	})
}

type chipLook string

const (
	chipUnset   chipLook = "unset"
	chipSet     chipLook = "set"
	chipToday   chipLook = "today"
	chipOverdue chipLook = "overdue"
)

func chipBox(look chipLook) s.Attr {
	base := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(6), s.Padding(0, 10), s.Radius(radius), s.BorderWidth(1))
	switch look {
	case chipUnset:
		return s.Of(base, s.BorderStyle(s.Dashed), s.BorderColor(colors.border), s.Hover(s.Background(colors.hover)))
	case chipToday:
		return s.Of(base, s.BorderColor(s.Transparent), s.Background(colors.warnSoft))
	case chipOverdue:
		return s.Of(base, s.BorderColor(s.Transparent), s.Background(colors.destructive.Alpha(0.1)))
	}
	return s.Of(base, s.BorderColor(colors.input), s.Background(colors.control), s.Hover(s.Background(colors.muted)))
}

func chipLabelColor(look chipLook) s.Color {
	switch look {
	case chipUnset:
		return colors.mutedForeground
	case chipToday:
		return colors.warn
	case chipOverdue:
		return colors.destructive
	}
	return colors.foreground
}

func chipContent(label string, iconName string, dotColour string, look chipLook) {
	if dotColour != "" {
		dot(8, s.Hex(dotColour))
	}
	if iconName != "" {
		icon(iconName, 14, colors.mutedForeground)
	}
	ui.Text(label).Style(textStyle(12.5, chipLabelColor(look)), s.FontWeight(s.Medium), s.NoWrap(true))
}

func chipButton(label string, iconName string, dotColour string, look chipLook, onPress func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(onPress).Style(chipBox(look)).Children(func() {
		chipContent(label, iconName, dotColour, look)
	})
}

// field is a labelled one-line text field, as on the sign-in forms.
func field(label string, value *ui.Signal[string], placeholder string, masked bool, onSubmit func()) ui.Element {
	return ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(label).Style(textStyle(12, colors.mutedForeground), s.FontWeight(s.Semibold))
		input := ui.TextInput(value).Placeholder(placeholder).Password(masked).Autocorrect(false)
		if onSubmit != nil {
			input.OnSubmit(onSubmit)
		}
		input.Label(label).Style(textInputStyle())
	})
}

func textInputStyle() s.Attr {
	return s.Of(s.Height(32), s.Radius(radius), s.BorderWidth(1), s.BorderColor(colors.input), s.Background(colors.control),
		s.Padding(0, 10), s.FontSize(13.5), s.TextColor(colors.foreground), s.PlaceholderColor(colors.faint),
		s.Focused(s.BorderColor(colors.ring)))
}

func itoa(number int) string {
	return strconv.Itoa(number)
}

var logoImages = map[string]ui.ImageSource{}

// logoImage is a brand's logo from its data address: an SVG, as BIMI logos are, or a PNG or JPEG.
func logoImage(address string) ui.ImageSource {
	if image, ok := logoImages[address]; ok {
		return image
	}
	var image ui.ImageSource
	if comma := strings.Index(address, ","); strings.HasPrefix(address, "data:") && comma > 0 {
		if data, err := base64.StdEncoding.DecodeString(address[comma+1:]); err == nil {
			if strings.HasPrefix(address, "data:image/svg") {
				if svg, err := ui.ParseSVG(data); err == nil {
					image = svg
				}
			} else if bitmap, err := ui.DecodeBitmap(data); err == nil {
				image = bitmap
			}
		}
	}
	logoImages[address] = image
	return image
}

// emptyState sits on the page's background where a list has nothing in it.
func emptyState(iconName string, title string, detail string) ui.Element {
	return ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Padding(72, 24)).Children(func() {
		ui.Box().Style(s.Width(40), s.Height(40), s.Radius(20), s.BorderWidth(1), s.BorderColor(colors.input), s.MarginBottom(6),
			s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon(iconName, 18, colors.mutedForeground) })
		ui.Text(title).Style(textStyle(14, colors.foreground), s.FontWeight(s.Semibold))
		if detail != "" {
			ui.Text(detail).Style(textStyle(13, colors.mutedForeground), s.TextAlign(s.Center), s.MaxWidth(420))
		}
	})
}
