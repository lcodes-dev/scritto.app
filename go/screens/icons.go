package screens

import "github.com/egoist/mygo/ui"

// Line icons drawn on a 24-unit grid with one stroke weight, as app/src/ui/Icon.tsx has them.
var iconPaths = map[string]string{
	"today":        "M3 11l9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z",
	"inbox":        "M3 13h5l2 3h4l2-3h5M5.5 5h13l2.5 8v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-6z",
	"filter":       "M4 5h16l-6 7.5V19l-4-2v-4.5z",
	"sparkle":      "M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.7 1.8 1.8.7-1.8.7L19 21l-.7-1.8-1.8-.7 1.8-.7z",
	"join":         "M15 10l5-3v10l-5-3M3 7h12v10H3z",
	"search":       "M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4",
	"command":      "M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3",
	"back":         "M15 6l-6 6 6 6",
	"eye":          "M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 12m-2.5 0a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0",
	"tag":          "M3.5 12.5V4.5a1 1 0 0 1 1-1h8l8 8-9 9zM8 8m-1 0a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
	"branch":       "M7 3v12M7 15m-2.5 0a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M17 6m-2.5 0a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M17 8.5c0 5-10 3-10 6.5",
	"merge":        "M7 21V3M7 5.5m-2.5 0a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M17 18.5m-2.5 0a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M7 8c0 6 5 10.5 7.5 10.5",
	"code":         "M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16",
	"priority":     "M5 20v-5M10 20v-9M15 20V7M20 20V3",
	"failed":       "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9 9l6 6M15 9l-6 6",
	"comment":      "M4 5h16v11H9l-5 4z",
	"offline":      "M7 18a4.5 4.5 0 0 1-.6-9 6 6 0 0 1 11.4 1.5A4 4 0 0 1 17.5 18z",
	"done":         "M20 6L9 17l-5-5",
	"unread":       "M12 12m-4 0a4 4 0 1 0 8 0a4 4 0 1 0-8 0",
	"trash":        "M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3",
	"spam":         "M8.5 3h7L21 8.5v7L15.5 21h-7L3 15.5v-7zM12 8v4.5M12 16h.01",
	"attachment":   "M20.5 11.5l-8.6 8.6a5 5 0 0 1-7-7l8.6-8.6a3.3 3.3 0 0 1 4.7 4.7l-8.6 8.6a1.7 1.7 0 0 1-2.4-2.4l8-8",
	"mail":         "M3.5 6.5A1.5 1.5 0 0 1 5 5h14a1.5 1.5 0 0 1 1.5 1.5v11A1.5 1.5 0 0 1 19 19H5a1.5 1.5 0 0 1-1.5-1.5zM4 7l8 6 8-6",
	"close":        "M6 6l12 12M18 6L6 18",
	"image":        "M4 5h16v14H4zM4 16l5-5 4 4 2-2 5 5M15.5 9.5m-1.5 0a1.5 1.5 0 1 0 3 0a1.5 1.5 0 1 0-3 0",
	"add":          "M12 5v14M5 12h14",
	"write":        "M4 20h4L19 9l-4-4L4 16zM14 6l4 4",
	"reply":        "M10 8L5 12l5 4M5 12h9a5 5 0 0 1 5 5v1",
	"forward":      "M14 8l5 4-5 4M19 12h-9a5 5 0 0 0-5 5v1",
	"later":        "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2",
	"warning":      "M12 4L2.5 20h19zM12 10v4M12 17v.5",
	"chevronDown":  "M7 10l5 5 5-5",
	"todo":         "M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9",
	"calendar":     "M4 6h16v14H4zM4 10h16M8 3v4M16 3v4",
	"bell":         "M6 16v-5a6 6 0 0 1 12 0v5l2 2H4zM10 20a2 2 0 0 0 4 0",
	"repeat":       "M17 2l3 3-3 3M4 11V9a4 4 0 0 1 4-4h12M7 22l-3-3 3-3M20 13v2a4 4 0 0 1-4 4H4",
	"place":        "M12 21s-7-6.5-7-12a7 7 0 0 1 14 0c0 5.5-7 12-7 12zM12 9m-2.5 0a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0",
	"list":         "M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01",
	"listNumbered": "M10 6h10M10 12h10M10 18h10M4 4.5h1.5V9M4 14.5c.4-.8 2.6-.9 2.6.6 0 1.2-2.6 2.2-2.6 3.9h2.8",
	"quote":        "M5 5v14M9.5 7H20M9.5 12H20M9.5 17h7",
	"popOut":       "M14 4h6v6M20 4l-8 8M10 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-4",
	"note":         "M5 4h14v16H5zM9 9h6M9 13h6M9 17h4",
	"next":         "M9 6l6 6-6 6",
	"rules":        "M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4",
	"settings":     "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 13.5l1.6 1.2-2 3.4-1.9-.7a7 7 0 0 1-1.7 1l-.3 2h-4l-.3-2a7 7 0 0 1-1.7-1l-1.9.7-2-3.4 1.6-1.2a7 7 0 0 1 0-3l-1.6-1.2 2-3.4 1.9.7a7 7 0 0 1 1.7-1l.3-2h4l.3 2a7 7 0 0 1 1.7 1l1.9-.7 2 3.4-1.6 1.2a7 7 0 0 1 0 3z",
	"newsletter":   "M4 5h13v14H6a2 2 0 0 1-2-2zM17 9h3v8a2 2 0 0 1-2 2M7.5 9h6M7.5 12.5h6M7.5 16h4",
	"leave":        "M15 4h4v16h-4M10 8l-4 4 4 4M6 12h10",
	"person":       "M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8M4 20v-1a4 4 0 0 1 4-4h8a4 4 0 0 1 4 4v1",
	"people":       "M15 19v-1a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v1M8.5 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M19 8v6M22 11h-6",
	"archive":      "M3 4h18v4H3zM5 8v11a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8M10 12h4",
	"more":         "M6 12a1 1 0 1 0-2 0a1 1 0 1 0 2 0M13 12a1 1 0 1 0-2 0a1 1 0 1 0 2 0M20 12a1 1 0 1 0-2 0a1 1 0 1 0 2 0",
	"block":        "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM5.6 5.6l12.8 12.8",
	"arrow":        "M5 12h14M13 6l6 6-6 6",
	"link":         "M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1",
	"sync":         "M20 11a8 8 0 0 0-14.9-3M4 4v4h4M4 13a8 8 0 0 0 14.9 3M20 20v-4h-4",
	"key":          "M15 13a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12.2 11.8L4 20M7 17l2 2M9.5 14.5l2 2",
	"plug":         "M9 3v5M15 3v5M7 8h10v3a5 5 0 0 1-10 0zM12 16v5",
	"terminal":     "M4 5h16v14H4zM7.5 9.5l3 2.5-3 2.5M12.5 15h4",
	"file":         "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5",
	"fileText":     "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M9 13h6M9 17h6M9 9h2",
	"fileImage":    "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M5.5 18l4-4 3 3 1.5-1.5 4 3.5M10 11m-1.3 0a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0-2.6 0",
	"fileSheet":    "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M8.5 12h7v6h-7zM8.5 15h7M12 12v6",
	"fileSlides":   "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M8.5 12h7v5h-7zM12 17v2",
	"fileArchive":  "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M10 5h1M10 7.5h1M10 10h1M9.5 13h2v3h-2z",
	"fileAudio":    "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M11 17.5v-6l4-1v5.5M9.5 17.5m-1.5 0a1.5 1.5 0 1 0 3 0a1.5 1.5 0 1 0-3 0M13.5 16m-1.5 0a1.5 1.5 0 1 0 3 0a1.5 1.5 0 1 0-3 0",
	"fileVideo":    "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M10 12v6l5-3z",
	"fileCode":     "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M10 12l-2 2.5 2 2.5M14 12l2 2.5-2 2.5",
	"verified":     "M12 3l2.4 1.8 3-.2.9 2.9 2.4 1.8-.9 2.9.9 2.9-2.4 1.8-.9 2.9-3-.2L12 21l-2.4-1.8-3 .2-.9-2.9-2.4-1.8.9-2.9-.9-2.9 2.4-1.8.9-2.9 3 .2zM8.5 12l2.5 2.5 4.5-5",
}

var parsedIcons = map[string]*ui.SVG{}

func iconSVG(name string) *ui.SVG {
	if parsed, ok := parsedIcons[name]; ok {
		return parsed
	}
	parsed := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="#000" ` +
		`stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="` + iconPaths[name] + `"/></svg>`))
	parsedIcons[name] = parsed
	return parsed
}
