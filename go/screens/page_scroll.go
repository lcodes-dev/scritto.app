package screens

import "github.com/egoist/mygo/ui"

// pageScrolls keep how far each page is scrolled while the window is made again for another theme,
// and are forgotten when another page opens.
var pageScrolls map[string]*ui.ScrollState

// keptScroll is the scroll of a page, by its name, for its ScrollView's TrackScroll.
func keptScroll(name string) *ui.ScrollState {
	if pageScrolls == nil {
		pageScrolls = map[string]*ui.ScrollState{}
	}
	if pageScrolls[name] == nil {
		pageScrolls[name] = ui.NewScrollState()
	}
	return pageScrolls[name]
}

func forgetScrollsWhenThePageChanges() {
	ui.Effect(func() {
		store.page.Get()
		store.conversationID.Get()
		pageScrolls = map[string]*ui.ScrollState{}
	})
}
