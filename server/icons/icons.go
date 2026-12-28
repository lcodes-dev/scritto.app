// Package icons gives the views the Heroicons they use (MIT licence in
// svg/LICENSE), and a few drawn to go with them, inlined so they take the text colour.
package icons

import (
	"embed"
	"fmt"
	"html/template"
	"strings"
)

//go:embed svg
var files embed.FS

// Icon returns the icon's SVG. The variant is micro (16 px), mini (20 px),
// outline or solid (24 px), or status for a feature request's (16 px).
func Icon(name, variant string, classes ...string) (template.HTML, error) {
	svg, err := files.ReadFile("svg/" + variant + "/" + name + ".svg")
	if err != nil {
		return "", fmt.Errorf("no %s icon named %q", variant, name)
	}
	if len(classes) > 0 {
		svg = []byte(strings.Replace(string(svg), "<svg ", `<svg class="`+template.HTMLEscapeString(strings.Join(classes, " "))+`" `, 1))
	}
	return template.HTML(svg), nil
}
