package core

// A small CalDAV server for tests, with a Work calendar and a read-only Holidays calendar.

import (
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const fakeCalendarUserName = "me@example.com"

type fakeCalendarEvent struct {
	etag string
	text string
}

type fakeCalendarServer struct {
	address string

	lock sync.Mutex
	// version goes up with every change, as the calendars' version.
	version int
	// events are by address.
	events map[string]fakeCalendarEvent
	// requests counts what was asked, as "PROPFIND /principals/me/".
	requests []string
	// refusedPaths are the events whose changes the server refuses.
	refusedPaths map[string]bool
}

func startFakeCalendarServer(t *testing.T) *fakeCalendarServer {
	server := &fakeCalendarServer{events: map[string]fakeCalendarEvent{}, refusedPaths: map[string]bool{}}
	httpServer := httptest.NewServer(http.HandlerFunc(server.answer))
	t.Cleanup(httpServer.Close)
	server.address = httpServer.URL + "/"
	return server
}

// putEvent adds or changes an event as another app would.
func (server *fakeCalendarServer) putEvent(path string, icalendarText string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.version++
	server.events[path] = fakeCalendarEvent{etag: fmt.Sprintf(`"%d"`, server.version), text: icalendarText}
}

func (server *fakeCalendarServer) removeEvent(path string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.version++
	delete(server.events, path)
}

func (server *fakeCalendarServer) refuseChangesTo(path string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.refusedPaths[path] = true
}

func (server *fakeCalendarServer) eventText(path string) (string, bool) {
	server.lock.Lock()
	defer server.lock.Unlock()
	event, found := server.events[path]
	return event.text, found
}

func (server *fakeCalendarServer) eventPaths() []string {
	server.lock.Lock()
	defer server.lock.Unlock()
	return slices.Sorted(maps.Keys(server.events))
}

func (server *fakeCalendarServer) requestsSoFar() []string {
	server.lock.Lock()
	defer server.lock.Unlock()
	return slices.Clone(server.requests)
}

func (server *fakeCalendarServer) answer(response http.ResponseWriter, request *http.Request) {
	signIn := "Basic " + base64.StdEncoding.EncodeToString([]byte(fakeCalendarUserName+":"+fakeMailPassword))
	if request.Header.Get("Authorization") != signIn {
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(request.Body)
	server.lock.Lock()
	defer server.lock.Unlock()
	server.requests = append(server.requests, request.Method+" "+request.URL.Path)
	response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	path := request.URL.Path
	switch {
	case request.Method == "PROPFIND" && (path == "/" || path == "/.well-known/caldav"):
		writeMultistatus(response, [][2]string{{"/", "<d:current-user-principal><d:href>/principals/me/</d:href></d:current-user-principal>"}})
	case request.Method == "PROPFIND" && path == "/principals/me/":
		writeMultistatus(response, [][2]string{{"/principals/me/", "<c:calendar-home-set><d:href>/calendars/me/</d:href></c:calendar-home-set>"}})
	case request.Method == "PROPFIND" && path == "/calendars/me/":
		work := fmt.Sprintf(`<d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Work</d:displayname>`+
			`<cs:getctag>%d</cs:getctag><a:calendar-color>#16A34AFF</a:calendar-color>`+
			`<d:current-user-privilege-set><d:privilege><d:all/></d:privilege></d:current-user-privilege-set>`, server.version)
		holidays := `<d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Holidays</d:displayname>` +
			`<cs:getctag>1</cs:getctag><d:current-user-privilege-set><d:privilege><d:read/></d:privilege></d:current-user-privilege-set>`
		writeMultistatus(response, [][2]string{
			{"/calendars/me/", "<d:resourcetype><d:collection/></d:resourcetype>"},
			{"/calendars/me/work/", work},
			{"/calendars/me/holidays/", holidays},
		})
	case request.Method == "REPORT":
		found := [][2]string{}
		for _, eventPath := range slices.Sorted(maps.Keys(server.events)) {
			if strings.HasPrefix(eventPath, path) {
				event := server.events[eventPath]
				found = append(found, [2]string{eventPath, "<d:getetag>" + html.EscapeString(event.etag) +
					"</d:getetag><c:calendar-data>" + html.EscapeString(event.text) + "</c:calendar-data>"})
			}
		}
		writeMultistatus(response, found)
	case request.Method == "PUT" && server.refusedPaths[path]:
		response.WriteHeader(http.StatusForbidden)
	case request.Method == "PUT":
		current, exists := server.events[path]
		ifMatch, ifNoneMatch := request.Header.Get("If-Match"), request.Header.Get("If-None-Match")
		if (ifMatch != "" && (!exists || current.etag != ifMatch)) || (ifMatch == "" && ifNoneMatch == "*" && exists) {
			response.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		server.version++
		etag := fmt.Sprintf(`"%d"`, server.version)
		server.events[path] = fakeCalendarEvent{etag: etag, text: string(body)}
		response.Header().Set("ETag", etag)
		response.WriteHeader(http.StatusCreated)
	case request.Method == "DELETE":
		server.version++
		if _, exists := server.events[path]; !exists {
			response.WriteHeader(http.StatusNotFound)
			return
		}
		delete(server.events, path)
		response.WriteHeader(http.StatusNoContent)
	default:
		response.WriteHeader(http.StatusNotFound)
	}
}

func writeMultistatus(response http.ResponseWriter, hrefsAndProperties [][2]string) {
	response.WriteHeader(http.StatusMultiStatus)
	io.WriteString(response, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" `+
		`xmlns:cs="http://calendarserver.org/ns/" xmlns:a="http://apple.com/ns/ical/">`)
	for _, found := range hrefsAndProperties {
		io.WriteString(response, "<d:response><d:href>"+found[0]+"</d:href><d:propstat><d:prop>"+found[1]+
			"</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>")
	}
	io.WriteString(response, "</d:multistatus>")
}
