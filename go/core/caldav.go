package core

// Talking to CalDAV servers (RFC 4791 on top of WebDAV, RFC 4918): finding
// the person's calendars, reading their events and saving changes.

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
)

const (
	davNamespace            = "DAV:"
	caldavNamespace         = "urn:ietf:params:xml:ns:caldav"
	calendarServerNamespace = "http://calendarserver.org/ns/"
	appleICalNamespace      = "http://apple.com/ns/ical/"
	mostRedirects           = 5
)

// CalendarSignIn is a user name and password, or an access token when AccessToken is set.
type CalendarSignIn struct {
	UserName    string
	Password    string
	AccessToken string
}

type RemoteCalendar struct {
	Address string
	Name    string
	Colour  *string
	// Version changes whenever anything in the calendar changes.
	Version    string
	IsReadOnly bool
}

type RemoteEvent struct {
	Address  string
	ETag     string
	ICalText string
}

// xmlNode is one element of a parsed answer.
type xmlNode struct {
	namespace  string
	name       string
	attributes map[string]string
	children   []*xmlNode
	// text is the element's own text, without its children's.
	text    string
	hasText bool
}

func parseXML(text string) (*xmlNode, error) {
	decoder := xml.NewDecoder(strings.NewReader(text))
	root := &xmlNode{}
	open := []*xmlNode{root}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		parent := open[len(open)-1]
		switch token := token.(type) {
		case xml.StartElement:
			node := &xmlNode{namespace: token.Name.Space, name: token.Name.Local, attributes: map[string]string{}}
			for _, attribute := range token.Attr {
				node.attributes[attribute.Name.Local] = attribute.Value
			}
			parent.children = append(parent.children, node)
			open = append(open, node)
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			if len(parent.children) == 0 {
				parent.text += string(token)
				parent.hasText = true
			}
		}
	}
}

func (node *xmlNode) is(namespace string, name string) bool {
	return node.namespace == namespace && node.name == name
}

func (node *xmlNode) child(namespace string, name string) *xmlNode {
	if node == nil {
		return nil
	}
	for _, child := range node.children {
		if child.is(namespace, name) {
			return child
		}
	}
	return nil
}

// childText is the text of the named child, and whether it has any.
func (node *xmlNode) childText(namespace string, name string) (string, bool) {
	child := node.child(namespace, name)
	if child == nil || !child.hasText {
		return "", false
	}
	return child.text, true
}

func (node *xmlNode) descendants(visit func(*xmlNode)) {
	for _, child := range node.children {
		visit(child)
		child.descendants(visit)
	}
}

func davResponses(document *xmlNode) []*xmlNode {
	var responses []*xmlNode
	document.descendants(func(node *xmlNode) {
		if node.is(davNamespace, "response") {
			responses = append(responses, node)
		}
	})
	return responses
}

// foundProperties are the properties the server found (status 200) in a response.
func foundProperties(response *xmlNode) *xmlNode {
	for _, propstat := range response.children {
		if !propstat.is(davNamespace, "propstat") {
			continue
		}
		status, hasStatus := propstat.childText(davNamespace, "status")
		if !hasStatus || strings.Contains(status, " 200") {
			return propstat.child(davNamespace, "prop")
		}
	}
	return nil
}

// findCalendars finds where the account's calendars are, then the calendars themselves. The
// address can be the server, the person's principal or their calendar home.
func findCalendars(ctx context.Context, startAddress string, signIn CalendarSignIn) ([]RemoteCalendar, error) {
	home, err := findCalendarHome(ctx, startAddress, signIn)
	if err != nil {
		return nil, err
	}
	return calendarsInHome(ctx, home, signIn)
}

// findCalendarHome finds the address that holds the person's calendars, through their principal.
func findCalendarHome(ctx context.Context, startAddress string, signIn CalendarSignIn) (*url.URL, error) {
	start, err := url.Parse(startAddress)
	if err != nil || start.Scheme == "" || start.Host == "" {
		return nil, fmt.Errorf("%s isn't a web address.", startAddress)
	}
	wellKnown := start.ResolveReference(&url.URL{Path: "/.well-known/caldav"})
	var principal *url.URL
	var firstProblem error
	for _, candidate := range []*url.URL{start, wellKnown} {
		found, err := findPropertyAddress(ctx, candidate, signIn, davNamespace, "current-user-principal")
		if err == nil {
			principal = found
			break
		}
		if firstProblem == nil {
			firstProblem = err
		}
	}
	if errors.Is(firstProblem, errCalendarSignInRefused) {
		return nil, firstProblem
	}
	// Google answers at its start address without naming a principal: that address is the principal.
	if principal == nil {
		principal = start
	}
	home, err := findPropertyAddress(ctx, principal, signIn, caldavNamespace, "calendar-home-set")
	if err != nil {
		log.Printf("no calendars found at %s: %v, then %v", startAddress, firstProblem, err)
		return nil, errors.New("No calendars were found for this account.")
	}
	return home, nil
}

// calendarsInHome are the calendars of events kept at the calendar home.
func calendarsInHome(ctx context.Context, home *url.URL, signIn CalendarSignIn) ([]RemoteCalendar, error) {
	body := `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:cs="http://calendarserver.org/ns/" xmlns:a="http://apple.com/ns/ical/">
  <d:prop>
    <d:resourcetype/><d:displayname/><d:sync-token/><cs:getctag/><a:calendar-color/>
    <c:supported-calendar-component-set/><d:current-user-privilege-set/>
  </d:prop>
</d:propfind>`
	address, multistatus, err := sendDav(ctx, "PROPFIND", home, signIn, body, "1")
	if err != nil {
		return nil, err
	}
	document, err := parseXML(multistatus)
	if err != nil {
		return nil, err
	}
	var calendars []RemoteCalendar
	for _, response := range davResponses(document) {
		properties := foundProperties(response)
		if properties == nil {
			continue
		}
		kinds := properties.child(davNamespace, "resourcetype")
		isCalendar := kinds != nil && kinds.child(caldavNamespace, "calendar") != nil
		holdsEvents := true
		if set := properties.child(caldavNamespace, "supported-calendar-component-set"); set != nil {
			holdsEvents = false
			for _, component := range set.children {
				holdsEvents = holdsEvents || component.attributes["name"] == "VEVENT"
			}
		}
		if !isCalendar || !holdsEvents {
			continue
		}
		href, hasHref := response.childText(davNamespace, "href")
		if !hasHref {
			continue
		}
		calendarAddress, err := address.Parse(strings.TrimSpace(href))
		if err != nil {
			return nil, err
		}
		name, hasName := properties.childText(davNamespace, "displayname")
		if !hasName {
			name = lastPathPart(calendarAddress)
		}
		version, hasVersion := properties.childText(calendarServerNamespace, "getctag")
		if !hasVersion {
			version, _ = properties.childText(davNamespace, "sync-token")
		}
		isReadOnly := false
		if privileges := properties.child(davNamespace, "current-user-privilege-set"); privileges != nil {
			canWrite := false
			privileges.descendants(func(privilege *xmlNode) {
				if privilege.namespace == davNamespace {
					switch privilege.name {
					case "write", "write-content", "all", "bind":
						canWrite = true
					}
				}
			})
			isReadOnly = !canWrite
		}
		calendar := RemoteCalendar{Address: calendarAddress.String(), Name: name, Version: version, IsReadOnly: isReadOnly}
		if colour, hasColour := properties.childText(appleICalNamespace, "calendar-color"); hasColour {
			colour = strings.TrimSpace(colour)
			if runes := []rune(colour); len(runes) > 7 {
				colour = string(runes[:7])
			}
			calendar.Colour = &colour
		}
		calendars = append(calendars, calendar)
	}
	return calendars, nil
}

// readRemoteEvents are the events that happen between from and until (Unix seconds), repeating ones included.
func readRemoteEvents(ctx context.Context, calendarAddress string, signIn CalendarSignIn, from int64, until int64) ([]RemoteEvent, error) {
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop><d:getetag/><c:calendar-data/></d:prop>
  <c:filter>
    <c:comp-filter name="VCALENDAR">
      <c:comp-filter name="VEVENT"><c:time-range start="%s" end="%s"/></c:comp-filter>
    </c:comp-filter>
  </c:filter>
</c:calendar-query>`, utcText(from), utcText(until))
	calendar, err := url.Parse(calendarAddress)
	if err != nil {
		return nil, err
	}
	address, multistatus, err := sendDav(ctx, "REPORT", calendar, signIn, body, "1")
	if err != nil {
		return nil, err
	}
	document, err := parseXML(multistatus)
	if err != nil {
		return nil, err
	}
	var events []RemoteEvent
	for _, response := range davResponses(document) {
		href, hasHref := response.childText(davNamespace, "href")
		properties := foundProperties(response)
		if !hasHref || properties == nil {
			continue
		}
		icalText, hasData := properties.childText(caldavNamespace, "calendar-data")
		if !hasData {
			continue
		}
		eventAddress, err := address.Parse(strings.TrimSpace(href))
		if err != nil {
			return nil, err
		}
		etag, _ := properties.childText(davNamespace, "getetag")
		events = append(events, RemoteEvent{Address: eventAddress.String(), ETag: etag, ICalText: icalText})
	}
	return events, nil
}

// eventRefusedError is the calendar server refusing one event; the other events can still go.
type eventRefusedError struct {
	status string
}

func (refused eventRefusedError) Error() string {
	return "The calendar server refused it: " + refused.status
}

// refusalOf is the error for an answer of 400 or above: a refused sign-in is the whole account's
// problem, anything else only this event's.
func refusalOf(response *http.Response) error {
	if response.StatusCode == http.StatusUnauthorized {
		return errors.New("The calendar server didn't accept the sign-in. Check the password.")
	}
	answer, _ := io.ReadAll(io.LimitReader(response.Body, 8192))
	log.Printf("calendar server refused a change: %s %s", response.Status, strings.Join(strings.Fields(string(answer)), " "))
	return eventRefusedError{status: response.Status + calendarServerReason(answer)}
}

// uploadEvent saves an event: over the version Scritto has (etag), or as a new one.
// It returns the server's new version when the server says, or changedOnTheServer
// when someone changed it on the server first: their version wins.
func uploadEvent(ctx context.Context, eventAddress string, icalText string, etag *string, signIn CalendarSignIn) (newETag *string, changedOnTheServer bool, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, eventAddress, strings.NewReader(icalText))
	if err != nil {
		return nil, false, err
	}
	signInRequest(request, signIn)
	request.Header.Set("Content-Type", "text/calendar; charset=utf-8")
	if etag != nil {
		request.Header.Set("If-Match", *etag)
	} else {
		request.Header.Set("If-None-Match", "*")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusPreconditionFailed {
		return nil, true, nil
	}
	if response.StatusCode >= 400 {
		return nil, false, refusalOf(response)
	}
	if value := response.Header.Get("ETag"); value != "" {
		newETag = &value
	}
	return newETag, false, nil
}

// deleteRemoteEvent: an event already gone from the server counts as deleted.
func deleteRemoteEvent(ctx context.Context, eventAddress string, etag *string, signIn CalendarSignIn) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, eventAddress, nil)
	if err != nil {
		return err
	}
	signInRequest(request, signIn)
	if etag != nil {
		request.Header.Set("If-Match", *etag)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone || response.StatusCode == http.StatusPreconditionFailed:
		return nil
	case response.StatusCode >= 400:
		return refusalOf(response)
	}
	return nil
}

// newEventAddress is where a new event of the calendar is saved.
func newEventAddress(calendarAddress string, uid string) (string, error) {
	calendar, err := url.Parse(calendarAddress)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(calendar.Path, "/") {
		calendar.Path += "/"
		calendar.RawPath = ""
	}
	var fileName strings.Builder
	for _, character := range uid {
		if character < 128 && (character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || strings.ContainsRune("-_.", character)) {
			fileName.WriteRune(character)
		} else {
			fileName.WriteRune('-')
		}
	}
	event, err := calendar.Parse(fileName.String() + ".ics")
	if err != nil {
		return "", err
	}
	return event.String(), nil
}

// findPropertyAddress asks for one property holding an address (such as the principal) and returns that address.
func findPropertyAddress(ctx context.Context, address *url.URL, signIn CalendarSignIn, namespace string, property string) (*url.URL, error) {
	prefix := "c"
	if namespace == davNamespace {
		prefix = "d"
	}
	body := `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><` + prefix + ":" + property + `/></d:prop></d:propfind>`
	finalAddress, multistatus, err := sendDav(ctx, "PROPFIND", address, signIn, body, "0")
	if err != nil {
		return nil, err
	}
	document, err := parseXML(multistatus)
	if err != nil {
		return nil, err
	}
	for _, response := range davResponses(document) {
		found := foundProperties(response).child(namespace, property)
		if found == nil {
			continue
		}
		if href, hasHref := found.childText(davNamespace, "href"); hasHref {
			return finalAddress.Parse(strings.TrimSpace(href))
		}
	}
	return nil, fmt.Errorf("%s has no %s", address, property)
}

// sendDav sends a WebDAV request, following redirects with the same method, and
// returns the address that answered with the answer's text.
func sendDav(ctx context.Context, method string, address *url.URL, signIn CalendarSignIn, body string, depth string) (*url.URL, string, error) {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for range mostRedirects {
		request, err := http.NewRequestWithContext(ctx, method, address.String(), strings.NewReader(body))
		if err != nil {
			return nil, "", err
		}
		signInRequest(request, signIn)
		request.Header.Set("Content-Type", "application/xml; charset=utf-8")
		request.Header.Set("Depth", depth)
		response, err := client.Do(request)
		if err != nil {
			return nil, "", err
		}
		text, readError := io.ReadAll(response.Body)
		response.Body.Close()
		if location := response.Header.Get("Location"); response.StatusCode >= 300 && response.StatusCode < 400 && location != "" {
			if address, err = address.Parse(location); err != nil {
				return nil, "", err
			}
			continue
		}
		if response.StatusCode == http.StatusUnauthorized {
			return nil, "", errCalendarSignInRefused
		}
		if response.StatusCode >= 400 {
			return nil, "", fmt.Errorf("The calendar server answered %s%s", response.Status, calendarServerReason(text))
		}
		return address, string(text), readError
	}
	return nil, "", fmt.Errorf("%s sends to other addresses too many times.", address)
}

var errCalendarSignInRefused = errors.New("The calendar server didn't accept the sign-in.")

// calendarServerReason is the message in a server's error answer, as ": message", or "".
func calendarServerReason(answer []byte) string {
	var googleError struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(answer, &googleError) == nil && googleError.Error.Message != "" {
		return ": " + googleError.Error.Message
	}
	return ""
}

func signInRequest(request *http.Request, signIn CalendarSignIn) {
	if signIn.AccessToken != "" {
		request.Header.Set("Authorization", "Bearer "+signIn.AccessToken)
	} else {
		request.SetBasicAuth(signIn.UserName, signIn.Password)
	}
}

func lastPathPart(address *url.URL) string {
	parts := strings.Split(address.Path, "/")
	for index := len(parts) - 1; index >= 0; index-- {
		if parts[index] != "" {
			return parts[index]
		}
	}
	return "Calendar"
}
