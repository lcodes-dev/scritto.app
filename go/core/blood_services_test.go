package core

import (
	"bytes"
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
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
		"/user": {{200, `{"login":"me"}`}}, "/repos/studio/kiko-shop/issues/7": {{200, encodeJSON(issue)}},
		"/repos/studio/kiko-shop/issues/7/comments": {{200, encodeJSON(list(4, func() object { return written("created_at") }))}},
		"/repos/studio/kiko-shop/pulls/7":           {{200, encodeJSON(pull)}},
		"/repos/studio/kiko-shop/pulls/7/reviews": {{200, encodeJSON(list(5, func() object {
			review := written("submitted_at")
			review["state"] = pick(random, "APPROVED", "CHANGES_REQUESTED", "COMMENTED", "PENDING")
			return review
		}))}},
		"/repos/studio/kiko-shop/commits/abc/check-runs": {{200, encodeJSON(object{"check_runs": list(4, func() object {
			return object{"status": pick(random, "completed", "completed", "queued"), "conclusion": pick[any](random, "success", "success", "failure", "timed_out", nil)}
		})})}},
		"/repos/studio/kiko-shop": {{200, encodeJSON(repository)}},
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
	return recordedAnswers{"/graphql": {{200, encodeJSON(object{"data": object{"issue": issue}})}}}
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
		// The level of a heading and the first number of a list are left out: Go reads them wrong, see TestAJiraDocument....
		block := object{"type": pick(random, "paragraph", "paragraph", "heading", "bulletList", "orderedList", "taskList", "codeBlock", "blockquote", "panel", "rule", "table", "expand")}
		switch block["type"] {
		case "paragraph", "heading":
			block["content"] = []any{run(), run()}
		case "bulletList", "orderedList":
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
	return recordedAnswers{"/rest/api/3/issue/7": {{200, encodeJSON(object{"key": "KIKO-7", "fields": fields})}}, "/rest/api/3/myself": {{200, `{"accountId":"me"}`}}}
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
		return recordedAnswer{200, encodeJSON(object{"items": list(func(item object) {
			item["title"], item["html_url"], item["number"] = answers.serviceText(), "https://github.com/studio/kiko-shop/issues/7", random.IntN(300)
			item["repository_url"] = "https://api.github.com/repos/studio/kiko-shop"
			answers.maybe(item, "pull_request", object{})
			answers.maybe(item, "milestone", object{"due_on": "2026-12-24T08:00:00Z"}, object{"due_on": nil})
		})})}
	}
	tasks := func(next any) recordedAnswer {
		return recordedAnswer{200, encodeJSON(object{"next_cursor": next, "results": list(func(item object) {
			item["content"], item["project_id"] = answers.serviceText(), pick(random, "inbox", "work", "gone")
			answers.maybe(item, "due", object{"date": "2026-12-24"}, object{"date": "2026-12-24T10:00:00"})
		})})}
	}
	return recordedAnswers{
		"/search/issues": {search(), search(), search()},
		"/rest/api/3/search/jql": {{200, encodeJSON(object{"issues": list(func(item object) {
			item["key"], item["fields"] = "KIKO-7", object{"summary": answers.serviceText(), "duedate": pick[any](random, nil, "2026-12-24")}
		})})}},
		"/graphql": {{200, encodeJSON(object{"data": object{"viewer": object{"assignedIssues": object{"nodes": list(func(item object) {
			item["identifier"], item["title"], item["url"], item["dueDate"] = "ENG-7", answers.serviceText(), "https://linear.app/ENG-7", pick[any](random, nil, "2026-12-24")
		})}}}})}},
		"/api/v1/projects": {{200, `{"results": [{"id": "inbox", "name": "Inbox"}], "next_cursor": "second page/2"}`}, {200, `{"results": [{"id": "work", "name": "Work"}]}`}},
		"/api/v1/tasks":    {tasks("more"), tasks(nil)},
	}
}

func TestBloodAnswersServices(t *testing.T) {
	answers := newAnswers(11)
	made := map[string]func() recordedAnswers{"github": answers.githubAnswers, "linear": answers.linearAnswers, "jira": answers.jiraAnswers}
	problems := []recordedAnswer{{401, ""}, {403, `{"message":"Not yours"}`}, {404, `{"message":"Not Found"}`}, {500, "<html>"}, {400, `{"errorMessages":["Wrong"]}`},
		{400, `{"errors":[{"message":"No","extensions":{"code":"AUTHENTICATION_ERROR"}}]}`}, {200, `{"errors":[{"message":"Too complex"}]}`}}
	for range 200 {
		service, asksForItem := pick(answers.random, "github", "linear", "jira", "todoist"), answers.random.IntN(3) > 0
		recorded := answers.openItemAnswers()
		if asksForItem && service != "todoist" {
			recorded = made[service]()
		} else {
			asksForItem = false
		}
		if answers.random.IntN(6) == 0 {
			for path := range recorded {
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
