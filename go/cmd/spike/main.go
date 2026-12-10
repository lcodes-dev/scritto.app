package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const remoteBlock = `[{"trigger":{"url-filter":"^https?://"},"action":{"type":"block"}}]`

const mail = `<html><body style="font-family:-apple-system;padding:16px">
<h2>Hello from WebKit</h2><p>Remote image below should be blocked:</p>
<img src="https://picsum.photos/200" width="200" height="120" style="border:1px solid #ccc">
</body></html>`

type spike struct {
	win      *mygo.Window
	message  *ui.Signal[*mygo.WebView]
	selected *ui.Signal[int]
	listW    *ui.Signal[float32]
	sideW    *ui.Signal[float32]
}

func (app *spike) view() {
	fill := s.Of(s.Width(s.Fill), s.Height(s.Fill))
	ui.Split(app.sideW, func() {
		ui.Column().Style(s.Padding(12), s.Gap(6), s.Background(s.Palette.Surface), s.Height(s.Fill)).Children(func() {
			ui.Text("Inbox")
			ui.Text("Today")
			ui.Text("Calendar")
		})
	}, func() {
		ui.Split(app.listW, func() {
			ui.Column().Style(s.Padding(8), s.Gap(4)).Children(func() {
				for i, subject := range []string{"Welcome", "Invoice", "Newsletter"} {
					ui.Text(subject).Style(s.Padding(6))
					_ = i
				}
			})
		}, func() {
			ui.Dynamic(func() {
				if v := app.message.Get(); v != nil {
					ui.WebView(v).Style(s.Grow(1))
				}
			})
		}).Style(fill)
	}).Style(fill)
}

func main() {
	app := &spike{message: ui.NewSignal[*mygo.WebView](nil), selected: ui.NewSignal(0), listW: ui.NewSignal[float32](300), sideW: ui.NewSignal[float32](200)}
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{Title: "Scritto spike", Width: 1100, Height: 700, Content: ui.View(app.view)})
		rules, err := mygo.CompileContentRules("remote", remoteBlock)
		if err != nil {
			log.Fatal(err)
		}
		v, err := app.win.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true, ContentRules: []*mygo.ContentRules{rules}}})
		if err != nil {
			log.Fatal(err)
		}
		v.Page().LoadHTML(mail, "")
		app.message.Set(v)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
