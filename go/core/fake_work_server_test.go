package core

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	fakeWorkToken = "work-token"
	fakeJiraUser  = "me@studio.example"
)

type openWorkItem struct{ id, title, dueOn string }

// fakeWorkServer answers as GitHub, Jira, Linear and Todoist answer the requests for the
// person's open work, only with the right token.
type fakeWorkServer struct {
	address     string
	lock        sync.Mutex
	openItems   []openWorkItem
	closedItems []openWorkItem
	// writes are the changes asked for, as "POST /path body".
	writes []string
	// isDown: it answers nothing, as when it can't be reached.
	isDown bool
}

func (server *fakeWorkServer) writesAskedFor() []string {
	server.lock.Lock()
	defer server.lock.Unlock()
	return slices.Clone(server.writes)
}

func (server *fakeWorkServer) goDown(isDown bool) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.isDown = isDown
}

func startFakeWorkServer(t *testing.T, openItems ...openWorkItem) *fakeWorkServer {
	server := &fakeWorkServer{openItems: openItems}
	httpServer := httptest.NewServer(http.HandlerFunc(server.answer))
	t.Cleanup(httpServer.Close)
	server.address = httpServer.URL
	return server
}

// close: the item is closed or done in the service.
func (server *fakeWorkServer) close(id string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.openItems = slices.DeleteFunc(server.openItems, func(item openWorkItem) bool {
		if item.id == id {
			server.closedItems = append(server.closedItems, item)
		}
		return item.id == id
	})
}

func (server *fakeWorkServer) reopen(id string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	for _, item := range server.closedItems {
		if item.id == id {
			server.openItems = append(server.openItems, item)
		}
	}
}

func (server *fakeWorkServer) answer(response http.ResponseWriter, request *http.Request) {
	server.lock.Lock()
	items := slices.Clone(server.openItems)
	isDown := server.isDown
	server.lock.Unlock()
	if isDown {
		hijacked, _, err := response.(http.Hijacker).Hijack()
		if err == nil {
			hijacked.Close()
		}
		return
	}
	if server.answerWork(response, request) {
		return
	}
	dueOrNil := func(item openWorkItem, value func(day string) any) any {
		if item.dueOn == "" {
			return nil
		}
		return value(item.dueOn)
	}
	authorization := request.Header.Get("Authorization")
	jiraAuthorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(fakeJiraUser+":"+fakeWorkToken))
	var answer any
	switch {
	case request.URL.Path == "/search/issues" && authorization == "Bearer "+fakeWorkToken:
		query := request.URL.Query().Get("q")
		search := "assignee"
		if strings.Contains(query, "review-requested") {
			search = "review"
		} else if strings.Contains(query, "author:") {
			search = "authored"
		}
		found := []any{}
		for _, item := range items {
			itemSearch := "assignee"
			if strings.HasPrefix(item.id, "review") {
				itemSearch = "review"
			} else if strings.HasPrefix(item.id, "authored") {
				itemSearch = "authored"
			}
			if itemSearch != search {
				continue
			}
			found = append(found, map[string]any{
				"id": item.id, "number": 230 + len(found), "title": item.title,
				"html_url":       "https://github.com/studio/kiko-shop/issues/" + item.id,
				"repository_url": "https://api.github.com/repos/studio/kiko-shop",
				"milestone":      dueOrNil(item, func(day string) any { return map[string]any{"due_on": day + "T08:00:00Z"} }),
			})
		}
		answer = map[string]any{"items": found}
	case strings.HasPrefix(request.URL.Path, "/rest/api/3/search/jql") && authorization == jiraAuthorization:
		issues := []any{}
		for _, item := range items {
			issues = append(issues, map[string]any{"id": item.id, "key": "KIKO-" + item.id,
				"fields": map[string]any{"summary": item.title, "duedate": dueOrNil(item, func(day string) any { return day })}})
		}
		answer = map[string]any{"issues": issues}
	case request.URL.Path == "/graphql" && authorization == fakeWorkToken:
		nodes := []any{}
		for _, item := range items {
			nodes = append(nodes, map[string]any{"id": item.id, "identifier": "ENG-" + item.id, "title": item.title,
				"url": "https://linear.app/studio/issue/ENG-" + item.id, "dueDate": dueOrNil(item, func(day string) any { return day })})
		}
		answer = map[string]any{"data": map[string]any{"viewer": map[string]any{"assignedIssues": map[string]any{"nodes": nodes}}}}
	case request.URL.Path == "/api/v1/tasks" && authorization == "Bearer "+fakeWorkToken:
		tasks := []any{}
		for _, item := range items {
			tasks = append(tasks, map[string]any{"id": item.id, "content": item.title, "project_id": "inbox",
				"due": dueOrNil(item, func(day string) any { return map[string]any{"date": day} })})
		}
		answer = map[string]any{"results": tasks, "next_cursor": nil}
	case request.URL.Path == "/api/v1/projects" && authorization == "Bearer "+fakeWorkToken:
		answer = map[string]any{"results": []any{map[string]any{"id": "inbox", "name": "Inbox"}}, "next_cursor": nil}
	default:
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	json.NewEncoder(response).Encode(answer)
}

// answerWork answers the requests of an item's own page, and the changes made from it.
func (server *fakeWorkServer) answerWork(response http.ResponseWriter, request *http.Request) bool {
	authorization := request.Header.Get("Authorization")
	jiraAuthorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(fakeJiraUser+":"+fakeWorkToken))
	if authorization != "Bearer "+fakeWorkToken && authorization != fakeWorkToken && authorization != jiraAuthorization {
		return false
	}
	path := request.URL.Path
	body, _ := io.ReadAll(request.Body)
	write := func(closes string) {
		server.lock.Lock()
		server.writes = append(server.writes, request.Method+" "+path+" "+strings.TrimSpace(string(body)))
		server.lock.Unlock()
		if closes != "" {
			server.close(closes)
		}
	}
	isPullRequest := func(number string) bool { return strings.HasPrefix(number, "pr") }
	var answer any
	githubIssue := regexp.MustCompile(`^/repos/studio/kiko-shop/(issues|pulls)/([^/]+)(/.*)?$`)
	switch found := githubIssue.FindStringSubmatch(path); {
	case path == "/user":
		answer = map[string]any{"login": "me"}
	case path == "/repos/studio/kiko-shop":
		answer = map[string]any{"allow_merge_commit": true, "allow_squash_merge": true, "allow_rebase_merge": false}
	case strings.HasPrefix(path, "/repos/studio/kiko-shop/commits/"):
		answer = map[string]any{"check_runs": []any{map[string]any{"status": "completed", "conclusion": "success"}}}
	case found != nil && request.Method == "GET" && found[3] == "/comments":
		answer = []any{map[string]any{"user": map[string]any{"login": "elena"}, "created_at": "2026-12-11T16:40:00Z", "body": "Works for me on staging."}}
	case found != nil && request.Method == "GET" && found[3] == "/reviews":
		answer = []any{map[string]any{"user": map[string]any{"login": "tommaso"}, "state": "APPROVED", "submitted_at": "2026-12-14T09:05:00Z", "body": "Looks good."}}
	case found != nil && request.Method == "GET" && found[1] == "pulls":
		answer = map[string]any{"merged": false, "draft": false, "mergeable": true, "mergeable_state": "clean", "commits": 3,
			"changed_files": 4, "additions": 120, "deletions": 38, "review_comments": 2, "requested_reviewers": []any{map[string]any{"login": "me"}},
			"user": map[string]any{"login": "marco"}, "base": map[string]any{"ref": "main"},
			"head": map[string]any{"sha": "abc", "ref": "safari", "label": "marco:safari", "repo": map[string]any{"full_name": "studio/kiko-shop"}}}
	case found != nil && request.Method == "GET":
		issue := map[string]any{"title": "Payment page stays blank", "state": "open", "body": "Safari only.", "created_at": "2026-12-10T17:48:00Z",
			"user": map[string]any{"login": "me"}, "assignees": []any{map[string]any{"login": "me"}}, "labels": []any{map[string]any{"name": "bug"}}}
		if isPullRequest(found[2]) {
			issue["pull_request"] = map[string]any{}
			issue["user"] = map[string]any{"login": "marco"}
		}
		answer = issue
	case found != nil && request.Method == "PATCH":
		write(found[2])
		answer = map[string]any{}
	case found != nil && request.Method == "PUT":
		write(found[2])
		answer = map[string]any{"merged": true}
	case found != nil || strings.HasPrefix(path, "/repos/studio/kiko-shop/git/refs/"):
		write("")
		answer = map[string]any{}
	case path == "/graphql":
		var call struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		json.Unmarshal(body, &call)
		switch {
		case strings.Contains(call.Query, "viewer"):
			return false
		case strings.Contains(call.Query, "commentCreate"):
			write("")
			answer = map[string]any{"data": map[string]any{"commentCreate": map[string]any{"success": true}}}
		case strings.Contains(call.Query, "issueUpdate"):
			write(call.Variables["id"].(string))
			answer = map[string]any{"data": map[string]any{"issueUpdate": map[string]any{"success": true}}}
		case strings.Contains(call.Query, "states("):
			answer = map[string]any{"data": map[string]any{"issue": map[string]any{"team": map[string]any{"states": map[string]any{"nodes": []any{
				map[string]any{"id": "released", "position": 2}, map[string]any{"id": "done", "position": 1}}}}}}}
		default:
			answer = map[string]any{"data": map[string]any{"issue": map[string]any{"identifier": "ENG-7", "title": "Launch checklist",
				"description": "Everything for January.", "url": "https://linear.app/studio/issue/ENG-7", "createdAt": "2026-12-10T09:30:00Z",
				"priority": 2, "priorityLabel": "High", "dueDate": "2026-12-18", "creator": map[string]any{"name": "Sara Monti", "isMe": false},
				"state": map[string]any{"name": "In progress", "type": "started"}, "team": map[string]any{"name": "Studio team"},
				"comments": map[string]any{"nodes": []any{map[string]any{"body": "Safari fix is in review.", "createdAt": "2026-12-11T15:20:00Z",
					"user": map[string]any{"name": "Marco Bassi", "isMe": false}}}}}}}
		}
	case path == "/rest/api/3/myself":
		answer = map[string]any{"accountId": "me"}
	case strings.HasSuffix(path, "/transitions") && request.Method == "GET":
		answer = map[string]any{"transitions": []any{
			map[string]any{"id": "11", "name": "Start", "to": map[string]any{"statusCategory": map[string]any{"key": "indeterminate"}}},
			map[string]any{"id": "31", "name": "Done", "to": map[string]any{"statusCategory": map[string]any{"key": "done"}}},
			map[string]any{"id": "41", "name": "Won't do", "to": map[string]any{"statusCategory": map[string]any{"key": "done"}}}}}
	case strings.HasSuffix(path, "/transitions"):
		write(strings.Split(path, "/")[5])
		answer = map[string]any{}
	case strings.HasSuffix(path, "/comment"):
		write("")
		answer = map[string]any{}
	case strings.HasPrefix(path, "/rest/api/3/issue/"):
		answer = map[string]any{"key": "KIKO-7", "fields": map[string]any{"summary": "Update the VAT rules",
			"status":  map[string]any{"name": "In progress", "statusCategory": map[string]any{"key": "indeterminate"}},
			"project": map[string]any{"name": "Kiko Shop"}, "issuetype": map[string]any{"name": "Task"}, "created": "2026-12-10T09:30:00.000+0000",
			"creator": map[string]any{"accountId": "elena", "displayName": "Elena Costa"},
			"description": map[string]any{"type": "doc", "content": []any{map[string]any{"type": "paragraph", "content": []any{
				map[string]any{"type": "text", "text": "Resellers see prices without VAT."}}}}},
			"comment": map[string]any{"comments": []any{}}}}
	case strings.HasPrefix(path, "/api/v1/tasks/") && request.Method == "POST":
		write("")
		if taskID, isReopen := strings.CutSuffix(strings.TrimPrefix(path, "/api/v1/tasks/"), "/reopen"); isReopen {
			server.reopen(taskID)
		}
		response.WriteHeader(http.StatusNoContent)
		return true
	default:
		return false
	}
	response.Header().Set("Content-Type", "application/json")
	json.NewEncoder(response).Encode(answer)
	return true
}
