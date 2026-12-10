package screens

import (
	"bytes"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"time"

	"net/url"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// scaledDown makes a picture larger than pictureSize on its longer side that size, as a JPEG at 85%
// (a PNG stays a PNG, for its see-through parts); smaller ones stay as they are.
func scaledDown(file emailFile) emailFile {
	picture, _, err := image.Decode(bytes.NewReader(file.data))
	if err != nil {
		return file
	}
	width, height := picture.Bounds().Dx(), picture.Bounds().Dy()
	longer := max(width, height)
	if longer <= pictureSize {
		return file
	}
	scaledWidth, scaledHeight := width*pictureSize/longer, height*pictureSize/longer
	scaled := image.NewRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), picture, picture.Bounds(), draw.Over, nil)
	var encoded bytes.Buffer
	if file.contentType == "image/png" {
		if png.Encode(&encoded, scaled) != nil {
			return file
		}
		return emailFile{name: file.name, contentType: file.contentType, data: encoded.Bytes()}
	}
	if jpeg.Encode(&encoded, scaled, &jpeg.Options{Quality: 85}) != nil {
		return file
	}
	name := strings.TrimSuffix(file.name, filepath.Ext(file.name)) + ".jpg"
	return emailFile{name: name, contentType: "image/jpeg", data: encoded.Bytes()}
}

// pastedFiles are the files on the clipboard: copied in the file manager, or a picture copied from an app.
func pastedFiles() []emailFile {
	clipboard := ui.Current().Clipboard()
	data := clipboard.Data(transfer.FileList, transfer.PNG)
	for _, item := range data.Items() {
		if list, err := item.Read(transfer.FileList); err == nil {
			return readEmailFiles(filePathsOf(string(list)))
		}
		if picture, err := item.Read(transfer.PNG); err == nil {
			return []emailFile{{name: "Pasted picture.png", contentType: "image/png", data: picture}}
		}
	}
	return nil
}

// filePathsOf reads a URI list of local files, one file: URL a line.
func filePathsOf(uriList string) []string {
	paths := []string{}
	for _, line := range strings.Split(uriList, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if path, found := strings.CutPrefix(line, "file://"); found {
			path = strings.TrimPrefix(path, "localhost")
			if unescaped, err := url.PathUnescape(path); err == nil {
				path = unescaped
			}
			paths = append(paths, path)
		} else if strings.HasPrefix(line, "/") {
			paths = append(paths, line)
		}
	}
	return paths
}

// dragState is whether files are being dragged over an email. Moving between the parts inside it sends a
// leave and an enter in either order, so it counts the parts the files are over, and only stops once none
// is left for a moment.
type dragState struct {
	isDragging  *ui.Signal[bool]
	partsOver   int
	cancelLeave func()
}

func newDragState() *dragState {
	return &dragState{isDragging: ui.NewSignal(false)}
}

func (drag *dragState) over(isOver bool) {
	if isOver {
		drag.partsOver++
		drag.stopWaiting()
		if !drag.isDragging.Peek() {
			drag.isDragging.Set(true)
		}
		return
	}
	drag.partsOver = max(0, drag.partsOver-1)
	drag.stopWaiting()
	drag.cancelLeave = ui.Current().After(200*time.Millisecond, func() {
		if drag.partsOver == 0 {
			drag.isDragging.Set(false)
		}
	})
}

func (drag *dragState) end() {
	drag.partsOver = 0
	drag.stopWaiting()
	drag.isDragging.Set(false)
}

func (drag *dragState) stopWaiting() {
	if drag.cancelLeave != nil {
		drag.cancelLeave()
		drag.cancelLeave = nil
	}
}

// attachDropZone is where files go to be attached, pictures too: a strip saying so while files are dragged over the email.
func attachDropZone(drag *dragState, onFiles func([]emailFile)) {
	ui.Show(drag.isDragging.Get, func() {
		isOver := ui.NewSignal(false)
		zone := ui.Row().OnFileDragOver(func(over bool) {
			drag.over(over)
			isOver.Set(over)
		}).OnFileDrop(func(paths []string) {
			isOver.Set(false)
			drag.end()
			onFiles(readEmailFiles(paths))
		})
		zone.Style(s.Height(56), s.Gap(8), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.BorderWidth(1), s.BorderStyle(s.Dashed),
			s.BorderColor(colors.border), s.Background(colors.background),
			s.When(isOver.Get, s.Of(s.BorderColor(colors.primary), s.Background(colors.primarySoft)))).Children(func() {
			ui.Dynamic(func() {
				colour := colors.mutedForeground
				if isOver.Get() {
					colour = colors.primary
				}
				icon("attachment", 15, colour)
			})
			ui.Text("Drop here to attach. Drop pictures on the text to put them in it.").Style(textStyle(12.5, colors.mutedForeground),
				s.When(isOver.Get, s.TextColor(colors.primary)))
		})
	})
}
