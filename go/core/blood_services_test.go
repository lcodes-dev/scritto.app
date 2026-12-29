package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"scritto/bloodanswers"
)

// What GitHub, Linear, Jira and Todoist may answer, and what comes of it, for the tests of the Blood port.

// recordedAnswers are what a service answers, by path: the first request gets the first answer, and the last one stays.
type recordedAnswers map[string][]recordedAnswer

type recordedAnswer struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
	// Location is where a redirect goes.
	Location string `json:"location,omitempty"`
}

// server answers and keeps each request as "GET /path?query authorization body".
func (recorded recordedAnswers) server(t *testing.T, requests *[]string) *httptest.Server {
	left := maps.Clone(recorded)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if decoded, err := decodeJSONKeepingNumbers(bytes.NewReader(body)); err == nil {
			body = []byte(encodeJSON(decoded))
		}
		*requests = append(*requests, strings.Join([]string{request.Method, request.URL.RequestURI(), request.Header.Get("Authorization"),
			strings.Join(strings.Fields(string(body)), " ")}, " "))
		answers := left[request.URL.Path]
		if len(answers) == 0 {
			response.WriteHeader(404)
			return
		}
		if len(answers) > 1 {
			left[request.URL.Path] = answers[1:]
		}
		if answers[0].Location != "" {
			response.Header().Set("Location", answers[0].Location)
		}
		response.WriteHeader(answers[0].Status)
		io.WriteString(response, answers[0].Body)
	}))
	t.Cleanup(server.Close)
	return server
}

func (answers *answersIn) maybe(object map[string]any, name string, values ...any) {
	if value := pick(answers.random, append(values, nil)...); value != nil {
		object[name] = value
	}
}

type object = map[string]any

func (answers *answersIn) serviceMoment() string {
	return pick(answers.random, "2026-12-10T09:30:00Z", "2026-12-11T15:20:00.123Z", "2026-12-14T09:05:00.000+0100", "2026-12-01T10:00:00+05:30", "soon", "")
}

func (answers *answersIn) serviceText() any {
	return pick[any](answers.random, "Works *for* me.", "  Two\n\nlines \n", "", nil, "è <b>&</b> | \"quoted\"")
}

func (answers *answersIn) githubAnswers() recordedAnswers {
	random := answers.random
	user := func() object { return object{"login": pick(random, "me", "marco", "elena")} }
	written := func(moment string) object {
		return object{"user": user(), moment: answers.serviceMoment(), "body": answers.serviceText()}
	}
	list := func(most int, item func() object) []any {
		items := []any{}
		for range random.IntN(most) {
			items = append(items, item())
		}
		return items
	}
	people := func() []any {
		return pick(random, []any{}, []any{object{"login": "me"}}, []any{object{"login": "marco"}, object{"login": "me"}})
	}
	issue := written("created_at")
	issue["title"], issue["state"] = "Payment page", pick(random, "open", "open", "closed")
	issue["assignees"], issue["labels"] = people(), list(3, func() object { return object{"name": pick(random, "bug", "à faire")} })
	answers.maybe(issue, "pull_request", object{}, object{})
	pull := object{"merged": random.IntN(5) == 0, "draft": random.IntN(5) == 0, "commits": random.IntN(3), "changed_files": 4, "additions": 120, "deletions": 38,
		"review_comments": 2, "requested_reviewers": people(), "user": user(), "base": object{"ref": "main"},
		"head": object{"sha": "abc", "label": "marco:safari", "repo": pick[any](random, nil, object{"full_name": "studio/kiko-shop"}, object{"full_name": "marco/kiko-shop"})}}
	answers.maybe(pull, "mergeable", true, true, false)
	answers.maybe(pull, "mergeable_state", "clean", "blocked", "dirty")
	repository := object{}
	for _, name := range []string{"allow_merge_commit", "allow_squash_merge", "allow_rebase_merge", "delete_branch_on_merge"} {
		answers.maybe(repository, name, true, false)
	}
	return recordedAnswers{
		"/user": {{Status: 200, Body: `{"login":"me"}`}}, "/repos/studio/kiko-shop/issues/7": {{Status: 200, Body: encodeJSON(issue)}},
		"/repos/studio/kiko-shop/issues/7/comments": {{Status: 200, Body: encodeJSON(list(4, func() object { return written("created_at") }))}},
		"/repos/studio/kiko-shop/pulls/7":           {{Status: 200, Body: encodeJSON(pull)}},
		"/repos/studio/kiko-shop/pulls/7/reviews": {{Status: 200, Body: encodeJSON(list(5, func() object {
			review := written("submitted_at")
			review["state"] = pick(random, "APPROVED", "CHANGES_REQUESTED", "COMMENTED", "PENDING")
			return review
		}))}},
		"/repos/studio/kiko-shop/commits/abc/check-runs": {{Status: 200, Body: encodeJSON(object{"check_runs": list(4, func() object {
			return object{"status": pick(random, "completed", "completed", "queued"), "conclusion": pick[any](random, "success", "success", "failure", "timed_out", nil)}
		})})}},
		"/repos/studio/kiko-shop": {{Status: 200, Body: encodeJSON(repository)}},
	}
}

func (answers *answersIn) linearAnswers() recordedAnswers {
	random := answers.random
	person := func() any {
		return pick[any](random, nil, object{"name": "Sara Monti", "isMe": false}, object{"name": "Me", "isMe": true})
	}
	comments := []any{}
	for range random.IntN(4) {
		comments = append(comments, object{"body": answers.serviceText(), "createdAt": answers.serviceMoment(), "user": person()})
	}
	issue := object{"identifier": "ENG-7", "title": "Launch checklist", "description": answers.serviceText(), "url": "https://linear.app/studio/issue/ENG-7",
		"createdAt": answers.serviceMoment(), "priority": random.IntN(3), "priorityLabel": "High", "creator": person(), "team": object{"name": "Studio"},
		"state": object{"name": "In progress", "type": pick(random, "started", "unstarted", "completed", "canceled")}, "comments": object{"nodes": comments}}
	answers.maybe(issue, "dueDate", "2026-12-18", "2027-01-05")
	return recordedAnswers{"/graphql": {{Status: 200, Body: encodeJSON(object{"data": object{"issue": issue}})}}}
}

// jiraDocument is a made-up document: blocks in blocks.
func (answers *answersIn) jiraDocument() any {
	random := answers.random
	run := func() object {
		run := object{"type": pick(random, "text", "text", "text", "hardBreak", "mention", "emoji", "inlineCard", "unknown"), "text": pick(random, "Open ", "a_b*c", "`x`|y", "[è]<\\~"),
			"attrs": object{"text": "@Anna_B", "url": "https://example.com/a_b"}}
		marks := []any{}
		for range random.IntN(3) {
			marks = append(marks, object{"type": pick(random, "strong", "em", "strike", "code", "link", "underline"), "attrs": object{"href": "https://example.com"}})
		}
		run["marks"] = marks
		return run
	}
	var blocks func(depth int) []any
	block := func(depth int) object {
		block := object{"type": pick(random, "paragraph", "paragraph", "heading", "bulletList", "orderedList", "taskList", "codeBlock", "blockquote", "panel", "rule", "table", "expand")}
		switch block["type"] {
		case "paragraph", "heading":
			block["attrs"] = object{"level": 1 + random.IntN(6)}
			block["content"] = []any{run(), run()}
		case "bulletList", "orderedList":
			block["attrs"] = pick(random, object{"order": random.IntN(12)}, object{})
			block["content"] = []any{object{"type": "listItem", "content": blocks(depth + 1)}, object{"type": "listItem", "content": blocks(depth + 1)}}
		case "taskList":
			block["content"] = []any{object{"attrs": object{"state": "DONE"}, "content": []any{run()}}, object{"attrs": object{"state": "TODO"}, "content": []any{run()}}}
		case "codeBlock":
			block["attrs"] = object{"language": pick[any](random, "go", nil)}
			block["content"] = []any{object{"text": "rate := 22\n"}, object{"text": "`x`"}}
		case "table":
			cell := func() object { return object{"content": blocks(depth + 1)} }
			block["content"] = []any{object{"content": []any{cell(), cell()}}, object{"content": []any{cell(), cell()}}}
		case "rule":
		default:
			block["content"] = blocks(depth + 1)
		}
		return block
	}
	blocks = func(depth int) []any {
		if depth == 3 {
			return nil
		}
		made := []any{}
		for range random.IntN(4) {
			made = append(made, block(depth))
		}
		return made
	}
	return pick[any](random, nil, object{"type": "doc", "content": blocks(0)}, object{"type": "doc", "content": blocks(0)}, object{"type": "doc", "content": blocks(0)})
}

func (answers *answersIn) jiraAnswers() recordedAnswers {
	random := answers.random
	person := func() object {
		return pick(random, object{"accountId": "me", "displayName": "Me"}, object{"accountId": "elena", "displayName": "Elena Costa"})
	}
	comments := []any{}
	for range random.IntN(3) {
		comments = append(comments, object{"author": person(), "created": answers.serviceMoment(), "body": answers.jiraDocument()})
	}
	fields := object{"summary": "Update the VAT rules", "status": object{"name": "In progress", "statusCategory": object{"key": pick(random, "indeterminate", "new", "done")}},
		"project": object{"name": "Kiko Shop"}, "created": answers.serviceMoment(), "creator": person(), "description": answers.jiraDocument(), "comment": object{"comments": comments}}
	answers.maybe(fields, "issuetype", object{"name": "Task"})
	answers.maybe(fields, "duedate", "2026-12-18", "someday")
	return recordedAnswers{"/rest/api/3/issue/7": {{Status: 200, Body: encodeJSON(object{"key": "KIKO-7", "fields": fields})}}, "/rest/api/3/myself": {{Status: 200, Body: `{"accountId":"me"}`}}}
}

// openItemAnswers are the lists of open items of every service.
func (answers *answersIn) openItemAnswers() recordedAnswers {
	random := answers.random
	list := func(item func(object)) []any {
		items := []any{}
		for range random.IntN(4) {
			made := object{"id": pick[any](random, 1, 2, 3, 4, "5", 12345678901234567)}
			item(made)
			items = append(items, made)
		}
		return items
	}
	search := func() recordedAnswer {
		return recordedAnswer{Status: 200, Body: encodeJSON(object{"items": list(func(item object) {
			item["title"], item["html_url"], item["number"] = answers.serviceText(), "https://github.com/studio/kiko-shop/issues/7", random.IntN(300)
			item["repository_url"] = "https://api.github.com/repos/studio/kiko-shop"
			answers.maybe(item, "pull_request", object{})
			answers.maybe(item, "milestone", object{"due_on": "2026-12-24T08:00:00Z"}, object{"due_on": nil})
		})})}
	}
	tasks := func(next any) recordedAnswer {
		return recordedAnswer{Status: 200, Body: encodeJSON(object{"next_cursor": next, "results": list(func(item object) {
			item["content"], item["project_id"] = answers.serviceText(), pick(random, "inbox", "work", "gone")
			answers.maybe(item, "due", object{"date": "2026-12-24"}, object{"date": "2026-12-24T10:00:00"})
		})})}
	}
	return recordedAnswers{
		"/search/issues": {search(), search(), search()},
		"/rest/api/3/search/jql": {{Status: 200, Body: encodeJSON(object{"issues": list(func(item object) {
			item["key"], item["fields"] = "KIKO-7", object{"summary": answers.serviceText(), "duedate": pick[any](random, nil, "2026-12-24")}
		})})}},
		"/graphql": {{Status: 200, Body: encodeJSON(object{"data": object{"viewer": object{"assignedIssues": object{"nodes": list(func(item object) {
			item["identifier"], item["title"], item["url"], item["dueDate"] = "ENG-7", answers.serviceText(), "https://linear.app/ENG-7", pick[any](random, nil, "2026-12-24")
		})}}}})}},
		"/api/v1/projects": {{Status: 200, Body: `{"results": [{"id": "inbox", "name": "Inbox"}], "next_cursor": "second page/2"}`}, {Status: 200, Body: `{"results": [{"id": "work", "name": "Work"}]}`}},
		"/api/v1/tasks":    {tasks("more"), tasks(nil)},
	}
}

func TestBloodAnswersServices(t *testing.T) {
	answers := newAnswers(11)
	made := map[string]func() recordedAnswers{"github": answers.githubAnswers, "linear": answers.linearAnswers, "jira": answers.jiraAnswers}
	problems := []recordedAnswer{{Status: 401, Body: ""}, {Status: 403, Body: `{"message":"Not yours"}`}, {Status: 404, Body: `{"message":"Not Found"}`}, {Status: 500, Body: "<html>"}, {Status: 400, Body: `{"errorMessages":["Wrong"]}`},
		{Status: 400, Body: `{"errors":[{"message":"No","extensions":{"code":"AUTHENTICATION_ERROR"}}]}`}, {Status: 200, Body: `{"errors":[{"message":"Too complex"}]}`}}
	for range 200 {
		service, asksForItem := pick(answers.random, "github", "linear", "jira", "todoist"), answers.random.IntN(3) > 0
		recorded := answers.openItemAnswers()
		if asksForItem && service != "todoist" {
			recorded = made[service]()
		} else {
			asksForItem = false
		}
		if answers.random.IntN(6) == 0 {
			for _, path := range slices.Sorted(maps.Keys(recorded)) {
				recorded[path] = []recordedAnswer{pick(answers.random, problems...)}
			}
		}
		requests := []string{}
		server := recorded.server(t, &requests)
		imported := importedTodo{service: service, serverAddress: server.URL, userName: "me@studio.example", importedID: "7", address: "https://github.com/studio/kiko-shop/issues/7"}
		var answer string
		var err error
		if asksForItem {
			var item *WorkItem
			if item, err = fetchWorkItem(context.Background(), imported, "token"); err == nil {
				answer = screenText(t, item)
			}
		} else {
			var items []ImportedItem
			items, err = fetchOpenItems(context.Background(), service, server.URL, "me@studio.example", "token", "2026-12-03")
			for _, item := range items {
				answer += strings.Join([]string{item.ImportedID, item.Title, item.Address, item.Label, item.Kind, optional(item.DueOn)}, "|") + "\n"
			}
		}
		if err != nil {
			answer = err.Error()
		}
		answer = strings.ReplaceAll(answer, server.URL, "https://service.test")
		answers.add([]string{service, map[bool]string{true: "item", false: "items"}[asksForItem], encodeJSON(recorded)}, answer, strings.Join(requests, "\n"))
	}
	bloodanswers.Check(t, "core/services", answers.cases)
}

// davAnswer is a multistatus answer with made-up spelling: other prefixes, line ends, CDATA, properties not found.
func (answers *answersIn) davAnswer(hrefsAndProperties [][2]string) recordedAnswer {
	random := answers.random
	written := &strings.Builder{}
	written.WriteString(pick(random, `<?xml version="1.0"?>`, "<?xml version=\"1.0\" encoding=\"utf-8\"?>\r\n<!-- made up -->\r\n", "") +
		`<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:cs="http://calendarserver.org/ns/" xmlns:a="http://apple.com/ns/ical/">` + pick(random, "", "\r\n  "))
	for _, found := range hrefsAndProperties {
		written.WriteString("<d:response>" + pick(random, "", "\n") + "<d:href>" + pick(random, "", " \n") + found[0] + "</d:href>" +
			pick(random, "", "<d:propstat><d:prop><d:displayname/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat>") +
			"<d:propstat><d:prop>" + found[1] + "</d:prop>" + pick(random, "<d:status>HTTP/1.1 200 OK</d:status>", "") + "</d:propstat></d:response>")
	}
	written.WriteString("</d:multistatus>")
	text := written.String()
	if random.IntN(2) == 0 {
		// The same document with "DAV:" as the namespace without a prefix.
		text = strings.NewReplacer("<d:", "<", "</d:", "</", "xmlns:d=", "xmlns=").Replace(text)
	}
	if random.IntN(12) == 0 {
		text = text[:random.IntN(len(text))]
	}
	return recordedAnswer{Status: 207, Body: text}
}

func (answers *answersIn) calendarServerAnswers() recordedAnswers {
	random := answers.random
	calendars, events := [][2]string{}, [][2]string{}
	for range random.IntN(5) {
		calendars = append(calendars, [2]string{pick(random, "/calendars/me/work/", "https://other.test/calendars/me/a%20b", "holidays/"),
			pick(random, "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype>", "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype>", "<d:resourcetype><d:collection/></d:resourcetype>") +
				pick(random, "<d:displayname>Work &amp; home</d:displayname>", "<d:displayname><![CDATA[A <b>]]> c</d:displayname>", "<d:displayname/>", "") +
				pick(random, "<cs:getctag>12</cs:getctag>", "<d:sync-token>http://sync/1</d:sync-token>", "") +
				pick(random, "<a:calendar-color>#16A34AFF</a:calendar-color>", "<a:calendar-color> #16a34a\n</a:calendar-color>", "<a:calendar-color symbolic-color=\"red\">red</a:calendar-color>", "") +
				pick(random, `<c:supported-calendar-component-set><c:comp name="VTODO"/><c:comp name="VEVENT"/></c:supported-calendar-component-set>`,
					`<c:supported-calendar-component-set><c:comp name="VTODO"/></c:supported-calendar-component-set>`, "", "") +
				pick(random, "<d:current-user-privilege-set><d:privilege><d:read/></d:privilege><d:privilege><d:write-content/></d:privilege></d:current-user-privilege-set>",
					"<d:current-user-privilege-set><d:privilege><d:read/></d:privilege></d:current-user-privilege-set>", "")})
	}
	for range random.IntN(4) {
		events = append(events, [2]string{pick(random, "/calendars/me/work/1.ics", "2.ics", "/a%20b/3.ics?x=1"),
			pick(random, "<d:getetag>&quot;12&quot;</d:getetag>", `<d:getetag>"a"</d:getetag>`, "") +
				pick(random, "<c:calendar-data>BEGIN:VCALENDAR&#13;\r\nSUMMARY:A &lt; B\r\nEND:VCALENDAR\r\n</c:calendar-data>", "<c:calendar-data><![CDATA[BEGIN:VCALENDAR\r\nEND:VCALENDAR]]></c:calendar-data>", "<c:calendar-data/>", "")})
	}
	principal := answers.davAnswer([][2]string{{"/", pick(random, "<d:current-user-principal><d:href>/principals/me/</d:href></d:current-user-principal>",
		"<d:current-user-principal><d:href>/principals/me/</d:href></d:current-user-principal>", "<d:current-user-principal/>", "")}})
	home := answers.davAnswer([][2]string{{"/principals/me/", "<c:calendar-home-set><d:href>/calendars/me/</d:href></c:calendar-home-set>"}})
	recorded := recordedAnswers{"/": {pick(random, principal, principal, home, recordedAnswer{Status: 404})}, "/.well-known/caldav": {principal, home},
		"/principals/me/": {home}, "/calendars/me/": {answers.davAnswer(calendars)}, "/calendars/me/work/": {answers.davAnswer(events)}}
	for _, path := range slices.Sorted(maps.Keys(recorded)) {
		if random.IntN(15) == 0 {
			recorded[path] = []recordedAnswer{pick(random, recordedAnswer{Status: 400}, recordedAnswer{Status: 403, Body: `{"error":{"message":"Calendar usage limits exceeded."}}`},
				recordedAnswer{Status: 500, Body: "<html>"}, recordedAnswer{Status: 301, Location: "/moved/"}, recordedAnswer{Status: 302, Location: path})}
			recorded["/moved/"] = []recordedAnswer{home}
		}
	}
	return recorded
}

func TestBloodAnswersCalendarServers(t *testing.T) {
	answers := newAnswers(12)
	signIn := CalendarSignIn{UserName: "me", Password: "è"}
	for range 120 {
		recorded := answers.calendarServerAnswers()
		requests := []string{}
		server := recorded.server(t, &requests)
		calendars, err := findCalendars(context.Background(), server.URL, signIn)
		found := []string{}
		for _, calendar := range calendars {
			found = append(found, fmt.Sprintf("%s|%s|%s|%s|%v", calendar.Address, calendar.Name, optional(calendar.Colour), calendar.Version, calendar.IsReadOnly))
		}
		if err != nil {
			found = append(found, "failed")
		}
		events, err := readRemoteEvents(context.Background(), server.URL+"/calendars/me/work/", signIn, 0, 1800000000)
		for _, event := range events {
			found = append(found, event.Address+"|"+event.ETag+"|"+event.ICalText)
		}
		if err != nil {
			found = append(found, "failed")
		}
		uid := pick(answers.random, "a-b_c.d@scritto.app", "è/../x y", "1")
		address, _ := newEventAddress(pick(answers.random, server.URL+"/calendars/me/a%20b", server.URL+"/c/"), uid)
		found = append(found, address)
		answers.add([]string{encodeJSON(recorded), strings.TrimPrefix(address[:strings.LastIndex(address, "/")], server.URL), uid},
			strings.ReplaceAll(strings.Join(found, "\n"), server.URL, "https://service.test"), strings.Join(requests, "\n"))
	}
	bloodanswers.Check(t, "core/calendar_servers", answers.cases)
}
